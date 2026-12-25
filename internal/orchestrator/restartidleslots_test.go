package orchestrator

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// restartCheckRun is a hosted run standing in a 45-minute check, launched as
// the build is deployed, which reports the stop it was given when its context
// ends. It records the cause it was stopped with, so a test can tell a check
// let finish from one cut short.
type restartCheckRun struct {
	began   time.Time
	running chan struct{}
	mu      sync.Mutex
	cause   *RedeployDrain
}

func (r *restartCheckRun) run(ctx context.Context, h *scheduleHarness, id string, deployment *deployedOver) (Outcome, error) {
	launched := r.began
	h.mu.Lock()
	state := h.inFlight[id]
	state.Phase = runstate.PhaseChecking
	state.CheckStage = &runstate.CheckStage{StartedAt: r.began, BoundSeconds: int64((5 * time.Hour) / time.Second), Command: "make race", CheckLimitSeconds: int64((45 * time.Minute) / time.Second), CheckStartedAt: &launched}
	h.inFlight[id] = state
	h.mu.Unlock()
	deployment.deploy()
	r.running <- struct{}{}
	<-ctx.Done()
	if drained, ok := drainedForRedeploy(ctx); ok {
		r.mu.Lock()
		r.cause = &drained
		r.mu.Unlock()
	}
	return pausedAtChecks(ctx, id)
}

func (r *restartCheckRun) stoppedWith() *RedeployDrain {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.cause
}

// A build move past its wait limit, with one developer slot free and work
// ready for it while a check runs inside one of the session's own runs, fills
// that slot rather than leaving it empty for up to ten minutes: the old build
// starts the ready item, leaves it working until the check ends, and then
// pauses it with the others for the restart, keeping its work. The check is
// let finish rather than cut short, no run is ended, and the session that
// comes back continues the run started meanwhile.
func TestARestartPastItsBoundFillsAFreeSlotWhileACheckInOneOfItsRunsFinishes(t *testing.T) {
	t.Parallel()

	const checking, next = "yoyodyne-racing", "yoyodyne-next"
	harness := newScheduleHarness(readyItems(checking, next)...)
	harness.capacity = 2
	// The second item is not ready until the bound has run out, so the free
	// slot is empty when the wait on the check begins.
	harness.ReadyItems[next] = false
	harness.drainLimit = 15 * time.Minute
	harness.poll = 5 * time.Millisecond
	deployment := &deployedOver{}
	sessions := &recordedSessions{}
	began := harness.clock()
	launched := began
	running := make(chan context.Context, 1)
	finish := make(chan struct{})
	filled := &hostedDeveloperRun{signal: make(chan struct{}, 1)}
	var stage atomic.Int32
	var checkEnded, filledStoppedEarly atomic.Bool
	var secondSession atomic.Bool
	var checkRun context.Context
	harness.onPull = func(h *scheduleHarness, pulls int) {
		if pulls == 0 || secondSession.Load() {
			return
		}
		switch stage.Load() {
		case 0:
			checkRun = <-running
			stage.Store(1)
		case 1:
			h.mu.Lock()
			h.now = began.Add(h.drainLimit)
			h.mu.Unlock()
			if _, said := waitedOnCheck(sessions); said {
				h.mu.Lock()
				h.ReadyItems[next] = true
				h.mu.Unlock()
				stage.Store(2)
			}
		case 2:
			select {
			case <-filled.signal:
			default:
				return
			}
			if checkRun.Err() != nil {
				t.Errorf("the running check was stopped while the free slot was filled: %v", context.Cause(checkRun))
			}
			// The check ends a few minutes past the bound, inside the ceiling.
			h.mu.Lock()
			h.now = began.Add(h.drainLimit + 3*time.Minute)
			h.mu.Unlock()
			checkEnded.Store(true)
			stage.Store(3)
			close(finish)
		}
	}
	harness.hostedRun = func(ctx context.Context, h *scheduleHarness, id string) (Outcome, error) {
		if secondSession.Load() {
			return h.complete(id), nil
		}
		if id == next {
			outcome, err := filled.run(ctx, h, id)
			if !checkEnded.Load() {
				filledStoppedEarly.Store(true)
			}
			return outcome, err
		}
		h.mu.Lock()
		state := h.inFlight[id]
		state.Phase = runstate.PhaseChecking
		state.CheckStage = &runstate.CheckStage{StartedAt: began, BoundSeconds: int64((5 * time.Hour) / time.Second), Command: "make race", CheckLimitSeconds: int64((45 * time.Minute) / time.Second), CheckStartedAt: &launched}
		h.inFlight[id] = state
		h.mu.Unlock()
		deployment.deploy()
		running <- ctx
		select {
		case <-finish:
		case <-ctx.Done():
			return pausedAtChecks(ctx, id)
		}
		if !yieldBetweenChecks(ctx) {
			t.Error("the run was not asked to stop before its next check")
			return h.complete(id), nil
		}
		return pausedAtChecks(ctx, id)
	}

	scheduler := Scheduler{Open: harness.open, Watching: true, Sleep: harness.sleep, Now: harness.clock, Sessions: sessions, SessionID: "watch-drain", Deployment: deployment}
	schedule, err := scheduleWithin(scheduler, time.Minute)
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if schedule.Stopped != ScheduleRedeployed || !sessions.restarted() {
		t.Fatalf("stopped = %q at stage %d, want the session restarted: %s", schedule.Stopped, stage.Load(), schedule.Render())
	}
	if order := harness.pullOrder(); !slices.Equal(order, []string{checking, next}) {
		t.Fatalf("started = %v, want the ready item started into the free slot by the old build", order)
	}
	if filledStoppedEarly.Load() {
		t.Fatal("the run started into the free slot was stopped before the check it was waiting beside had ended")
	}
	if got := schedule.Drain.ChecksCut; len(got) != 0 {
		t.Fatalf("checks cut = %v, want none: the free slot was filled, so the check was let finish", got)
	}
	if got := schedule.Drain.ChecksWaited; !slices.Equal(got, []string{checking}) {
		t.Fatalf("checks waited = %v, want the check let finish", got)
	}
	if !slices.Contains(schedule.Drain.Stopped, next) {
		t.Fatalf("drain stopped = %v, want the run started meanwhile paused for the session that comes back", schedule.Drain.Stopped)
	}
	cause, ended := filled.endedWith()
	var drained RedeployDrain
	if !ended || !errors.As(cause, &drained) {
		t.Fatalf("the run started into the free slot ended with %v, want it paused for the move, not cancelled", cause)
	}
	for _, started := range schedule.Started {
		if started.Outcome.Status != runstate.StatusRunning || !started.Outcome.Paused || started.Outcome.RedeployStop == nil {
			t.Fatalf("%s = %#v, want every run paused with its work kept, none ended", started.WorkItemID, started.Outcome)
		}
	}
	harness.mu.Lock()
	left := harness.inFlight[next]
	harness.mu.Unlock()
	if left.Status != runstate.StatusRunning || left.RedeployStop == nil || left.RedeployStop.Phase != runstate.PhaseDeveloping || left.ProviderSessionID == "" {
		t.Fatalf("%s left as %#v, want it in flight carrying its stop at the developer attempt and its developer session", next, left)
	}

	// The session that comes back, on the build deployed over the last one,
	// continues both runs rather than starting either afresh.
	secondSession.Store(true)
	harness.mu.Lock()
	harness.order = nil
	harness.onSleep = func(*scheduleHarness, int) bool { return false }
	harness.mu.Unlock()
	second := Scheduler{Open: harness.open, Watching: true, Sleep: harness.sleep, Now: harness.clock, SessionID: "watch-after"}
	after, err := scheduleWithin(second, time.Minute)
	if err != nil {
		t.Fatalf("second Schedule() error = %v", err)
	}
	readopted := map[string]bool{}
	for _, started := range after.Started {
		if started.Readopted != "" {
			readopted[started.WorkItemID] = true
		}
	}
	if !readopted[next] || !readopted[checking] {
		t.Fatalf("started = %#v, want both paused runs continued by the session that comes back", after.Started)
	}
}

// A slot still held by a run an earlier session stopped for the move is as
// idle as a free one: nothing runs in it, and only the new build can continue
// that run. So a wait on a running check counts it, unless something else
// still holds the restart back.
func TestAWaitOnACheckCountsASlotHeldByARunAnEarlierSessionStopped(t *testing.T) {
	t.Parallel()

	stopped := runstate.State{RunID: "run-stopped", WorkItemID: "yoyodyne-stopped", Status: runstate.StatusRunning, Phase: runstate.PhaseDeveloping, RedeployStop: &runstate.RedeployStop{Phase: runstate.PhaseDeveloping, BoundSeconds: 900, SessionID: "watch-before"}}
	occupied := map[string]runstate.State{"yoyodyne-stopped": stopped, "yoyodyne-racing": {RunID: "run-racing", WorkItemID: "yoyodyne-racing", Status: runstate.StatusRunning, Phase: runstate.PhaseChecking}}
	mine := map[string]int{"yoyodyne-racing": 0}
	hosted := map[int]context.CancelCauseFunc{0: func(error) {}}
	waiting := []runstate.WatchCheckWait{{RunID: "run-racing", WorkItemID: "yoyodyne-racing", Check: "make race"}}
	ask := func(drain redeployDrain, occupied map[string]runstate.State, hosted map[int]context.CancelCauseFunc) int {
		drain.checkWaits = waiting
		return Scheduler{}.idleBesideCheckWaits(&drain, occupied, map[string]bool{}, mine, hosted)
	}

	if got := ask(redeployDrain{}, occupied, hosted); got != 1 {
		t.Fatalf("idle slots = %d, want the stopped run's slot counted", got)
	}
	if got := ask(redeployDrain{unstoppable: 1}, occupied, hosted); got != 0 {
		t.Fatalf("idle slots = %d, want none while a promotion holds the restart", got)
	}
	if got := ask(redeployDrain{unready: 1}, occupied, hosted); got != 0 {
		t.Fatalf("idle slots = %d, want none while a hosted run cannot be stopped yet", got)
	}
	if got := ask(redeployDrain{}, map[string]runstate.State{"yoyodyne-racing": occupied["yoyodyne-racing"]}, hosted); got != 0 {
		t.Fatalf("idle slots = %d, want none when no slot is held by a stopped run", got)
	}
	live := map[int]context.CancelCauseFunc{0: func(error) {}, 1: func(error) {}}
	both := map[string]int{"yoyodyne-racing": 0, "yoyodyne-stopped": 1}
	drain := redeployDrain{checkWaits: waiting}
	if got := (Scheduler{}).idleBesideCheckWaits(&drain, occupied, map[string]bool{}, both, live); got != 0 {
		t.Fatalf("idle slots = %d, want none for a stopped run this session hosts again", got)
	}
}

// A free slot with nothing ready for it is not kept empty by the wait, so the
// session goes on letting the running check finish rather than starting it
// over on the new build.
func TestARestartPastItsBoundStillLetsACheckFinishWhenTheFreeSlotHasNoWork(t *testing.T) {
	t.Parallel()

	const checking = "yoyodyne-racing"
	harness := newScheduleHarness(readyItems(checking)...)
	harness.capacity = 2
	harness.drainLimit = 15 * time.Minute
	harness.poll = 5 * time.Millisecond
	deployment := &deployedOver{}
	sessions := &recordedSessions{}
	began := harness.clock()
	launched := began
	running := make(chan context.Context, 1)
	finish := make(chan struct{})
	var stage atomic.Int32
	var pullsPast atomic.Int32
	var hosted context.Context
	harness.onPull = func(h *scheduleHarness, pulls int) {
		if pulls == 0 {
			return
		}
		switch stage.Load() {
		case 0:
			hosted = <-running
			stage.Store(1)
		case 1:
			h.mu.Lock()
			h.now = began.Add(h.drainLimit)
			h.mu.Unlock()
			if _, said := waitedOnCheck(sessions); said {
				stage.Store(2)
			}
		case 2:
			if pullsPast.Add(1) < 5 {
				return
			}
			if hosted.Err() != nil {
				t.Errorf("the running check was stopped with a free slot and nothing ready: %v", context.Cause(hosted))
			}
			stage.Store(3)
			close(finish)
		}
	}
	harness.hostedRun = func(ctx context.Context, h *scheduleHarness, id string) (Outcome, error) {
		h.mu.Lock()
		state := h.inFlight[id]
		state.Phase = runstate.PhaseChecking
		state.CheckStage = &runstate.CheckStage{StartedAt: began, BoundSeconds: int64((5 * time.Hour) / time.Second), Command: "make race", CheckLimitSeconds: int64((45 * time.Minute) / time.Second), CheckStartedAt: &launched}
		h.inFlight[id] = state
		h.mu.Unlock()
		deployment.deploy()
		running <- ctx
		select {
		case <-finish:
		case <-ctx.Done():
			return pausedAtChecks(ctx, id)
		}
		if !yieldBetweenChecks(ctx) {
			t.Error("the run was not asked to stop before its next check")
			return h.complete(id), nil
		}
		return pausedAtChecks(ctx, id)
	}

	scheduler := Scheduler{Open: harness.open, Watching: true, Sleep: harness.sleep, Now: harness.clock, Sessions: sessions, SessionID: "watch-drain", Deployment: deployment}
	schedule, err := scheduler.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if schedule.Stopped != ScheduleRedeployed {
		t.Fatalf("stopped = %q, want the session restarted once the check ended: %s", schedule.Stopped, schedule.Render())
	}
	if len(schedule.Drain.ChecksCut) != 0 {
		t.Fatalf("checks cut = %v, want none with nothing ready for the free slot", schedule.Drain.ChecksCut)
	}
	if got := schedule.Drain.ChecksWaited; !slices.Equal(got, []string{checking}) {
		t.Fatalf("checks waited = %v, want the check let finish", got)
	}
}

// scheduleWithin runs a pass that should restart on its own, under a deadline
// of its own: a session that goes on waiting for the check is cancelled at the
// deadline and reports that instead of a restart, so the test fails in a
// minute rather than at the test binary's own timeout.
func scheduleWithin(scheduler Scheduler, deadline time.Duration) (Schedule, error) {
	ctx, cancel := context.WithTimeout(context.Background(), deadline)
	defer cancel()
	return scheduler.Schedule(ctx)
}

// While a move waits past its bound for a merge queue candidate's check, the
// restart cannot come before that check ends and the move never cuts it off,
// so developer runs go on starting into free seats as usual: here an item
// admitted while the check runs is started by the old build. The hold on new
// starts begins only with the restart itself, once the check has ended, so
// the moment the restart line records the hold beginning is no earlier than
// the check's end, and the time held covers only the restart.
func TestARestartWaitingForAQueueCandidatesCheckGoesOnStartingDeveloperRuns(t *testing.T) {
	t.Parallel()

	const next = "yoyodyne-next"
	// The item is admitted only once the bound has run out, so the free slot
	// is empty when the wait on the candidate's checks begins.
	harness := newScheduleHarness()
	harness.drainLimit = 15 * time.Minute
	harness.poll = 5 * time.Millisecond
	deployment := &deployedOver{}
	sessions := &recordedSessions{}
	began := harness.clock()
	queues := &restartQueues{
		checking:  runstate.MergeQueueKey{Repository: "yoyodyne", TargetBranch: "main"},
		reviewing: runstate.MergeQueueKey{Repository: "yoyodyne", TargetBranch: "release"},
		started:   make(chan struct{}),
		release:   make(chan struct{}),
		at:        harness.clock,
	}
	harness.onSleep = func(*scheduleHarness, int) bool { return true }
	var stage atomic.Int32
	var nextStarted atomic.Bool
	var checkEnded time.Time
	harness.onPull = func(h *scheduleHarness, pulls int) {
		switch stage.Load() {
		case 0:
			if pulls == 0 {
				return
			}
			<-queues.started
			deployment.deploy()
			stage.Store(1)
		case 1:
			h.mu.Lock()
			// A second past the bound, which the drain began a poll or two after.
			h.now = began.Add(h.drainLimit + time.Second)
			h.mu.Unlock()
			if _, said := waitedOnCheck(sessions); said {
				h.admit(readyItems(next)...)
				stage.Store(2)
			}
		case 2:
			if !nextStarted.Load() {
				return
			}
			if queues.checkStopped.Load() {
				t.Error("the candidate's checks were stopped while the move waited for them")
			}
			// The check ends five minutes later; the restart begins after it.
			h.mu.Lock()
			h.now = began.Add(h.drainLimit + 5*time.Minute)
			checkEnded = h.now
			h.mu.Unlock()
			stage.Store(3)
			close(queues.release)
		}
	}
	harness.hostedRun = func(ctx context.Context, h *scheduleHarness, id string) (Outcome, error) {
		h.mu.Lock()
		state := h.inFlight[id]
		state.Phase = runstate.PhaseDeveloping
		state.ProviderSessionID = "developer-session"
		h.inFlight[id] = state
		h.mu.Unlock()
		nextStarted.Store(true)
		<-ctx.Done()
		outcome, err := pausedAtChecks(ctx, id)
		if outcome.RedeployStop != nil {
			outcome.RedeployStop.Phase = runstate.PhaseDeveloping
		}
		return outcome, err
	}
	open := func(ctx context.Context) (Pull, error) {
		pull, err := harness.open(ctx)
		pull.MergeQueues = queues
		return pull, err
	}
	scheduler := Scheduler{Open: open, Watching: true, Sleep: harness.sleep, Now: harness.clock, Sessions: sessions, SessionID: "watch-drain", Deployment: deployment, queueStepGrace: 20 * time.Millisecond}
	schedule, err := scheduleWithin(scheduler, time.Minute)
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if schedule.Stopped != ScheduleRedeployed || !sessions.restarted() {
		var said []string
		for _, transition := range sessions.recorded() {
			said = append(said, transition.reason)
		}
		t.Fatalf("stopped = %q at stage %d, want the session restarted: %s\nthe session said:\n%s", schedule.Stopped, stage.Load(), schedule.Render(), strings.Join(said, "\n"))
	}
	if order := harness.pullOrder(); !slices.Equal(order, []string{next}) {
		t.Fatalf("started = %v, want the item started by the old build while the move waited for the queue's check", order)
	}
	if queues.checkStopped.Load() {
		t.Fatal("the candidate's checks were stopped, want them let finish")
	}
	if got := schedule.Drain.QueueChecksWaited; !slices.Equal(got, []string{"main"}) {
		t.Fatalf("queue checks waited = %v, want the main queue's candidate", got)
	}
	if !slices.Contains(schedule.Drain.Stopped, next) {
		t.Fatalf("drain stopped = %v, want the run started meanwhile stopped for the session that comes back", schedule.Drain.Stopped)
	}
	var last recordedTransition
	for _, transition := range sessions.recorded() {
		if transition.state == runstate.WatchStopped && transition.restarting {
			last = transition
		}
	}
	if last.draining == nil || last.draining.PausedSince.IsZero() {
		t.Fatalf("the restart line carries no moment the hold began: %+v", last.draining)
	}
	if last.draining.PausedSince.Before(checkEnded) {
		t.Fatalf("the hold is recorded from %s, before the queue's check ended at %s: the wait for the check is counted as time held",
			last.draining.PausedSince, checkEnded)
	}
}

// While a promotion is still going past the wait limit, the restart cannot
// happen however many checks are stopped, so a running check is not cut for
// nothing: it is let run, and the free slot with work for it is filled by the
// old build instead. Once the promotion ends no slot sits empty — the run
// started there keeps working beside the check — so the check is waited for
// up to the ceiling past the bound, and then both runs are stopped and the
// restart follows.
func TestARestartPastItsBoundFillsAFreeSlotRatherThanCuttingACheckWhileAPromotionRuns(t *testing.T) {
	t.Parallel()

	const promoting, checking, next = "yoyodyne-promoting", "yoyodyne-racing", "yoyodyne-next"
	harness := newScheduleHarness(readyItems(promoting, checking, next)...)
	harness.capacity = 3
	harness.ReadyItems[next] = false
	harness.drainLimit = 15 * time.Minute
	harness.poll = 5 * time.Millisecond
	deployment := &deployedOver{}
	sessions := &recordedSessions{}
	began := harness.clock()
	run := &restartCheckRun{began: began, running: make(chan struct{}, 2)}
	promoted := make(chan struct{})
	var promotionDone, nextStarted, nextStoppedEarly atomic.Bool
	var stage atomic.Int32
	harness.onPull = func(h *scheduleHarness, pulls int) {
		if pulls == 0 {
			return
		}
		switch stage.Load() {
		case 0:
			<-run.running
			<-run.running
			stage.Store(1)
		case 1:
			h.mu.Lock()
			h.now = began.Add(h.drainLimit)
			h.mu.Unlock()
			if _, said := waitedOnCheck(sessions); said {
				h.mu.Lock()
				h.ReadyItems[next] = true
				h.mu.Unlock()
				stage.Store(2)
			}
		case 2:
			if nextStarted.Load() {
				if stopped := run.stoppedWith(); stopped != nil {
					t.Errorf("the check was stopped with %+v while the promotion was still going", stopped)
				}
				stage.Store(3)
				close(promoted)
			}
		case 3:
			if promotionDone.Load() {
				h.mu.Lock()
				h.now = began.Add(h.drainLimit + redeployCheckWaitCeiling + time.Minute)
				h.mu.Unlock()
			}
		}
	}
	harness.hostedRun = func(ctx context.Context, h *scheduleHarness, id string) (Outcome, error) {
		switch id {
		case checking:
			return run.run(ctx, h, id, deployment)
		case promoting:
			h.mu.Lock()
			state := h.inFlight[id]
			state.Phase = runstate.PhaseIntegrating
			h.inFlight[id] = state
			h.mu.Unlock()
			run.running <- struct{}{}
			select {
			case <-promoted:
				promotionDone.Store(true)
				return h.complete(id), nil
			case <-ctx.Done():
				t.Errorf("the run at its promotion was stopped: %v", context.Cause(ctx))
				return Outcome{WorkItemID: id, Status: runstate.StatusCancelled}, nil
			}
		default:
			// Started past the bound by the old build, at its developer attempt.
			nextStarted.Store(true)
			<-ctx.Done()
			if !promotionDone.Load() {
				nextStoppedEarly.Store(true)
			}
			outcome, err := pausedAtChecks(ctx, id)
			if outcome.RedeployStop != nil {
				outcome.RedeployStop.Phase = runstate.PhaseDeveloping
			}
			return outcome, err
		}
	}

	scheduler := Scheduler{Open: harness.open, Watching: true, Sleep: harness.sleep, Now: harness.clock, Sessions: sessions, SessionID: "watch-drain", Deployment: deployment}
	schedule, err := scheduleWithin(scheduler, time.Minute)
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if schedule.Stopped != ScheduleRedeployed || !sessions.restarted() {
		t.Fatalf("stopped = %q, want the session restarted: %s", schedule.Stopped, schedule.Render())
	}
	if !nextStarted.Load() {
		t.Fatal("the free slot was not filled while the promotion was waited out")
	}
	if nextStoppedEarly.Load() {
		t.Fatal("the run started beside the promotion was stopped while the promotion was still going")
	}
	if got := schedule.Drain.ChecksCut; len(got) != 0 {
		t.Fatalf("checks cut = %v, want none: the free slot was filled, so nothing sat empty", got)
	}
	if got := schedule.Drain.Stopped; !slices.Equal(got, []string{next, checking}) {
		t.Fatalf("drain stopped = %v, want the run started beside the promotion and the checking run stopped", got)
	}
	if order := harness.pullOrder(); !slices.Contains(order, next) {
		t.Fatalf("started = %v, want the ready item started by the old build", order)
	}
}
