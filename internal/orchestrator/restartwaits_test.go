package orchestrator

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// pausedAtChecks is the outcome a hosted run reports once it has stopped
// itself at its checks for the restart, as its pipeline would.
func pausedAtChecks(ctx context.Context, id string) (Outcome, error) {
	var drained RedeployDrain
	if !errors.As(context.Cause(ctx), &drained) {
		return Outcome{WorkItemID: id, Status: runstate.StatusCancelled}, nil
	}
	return Outcome{WorkItemID: id, Status: runstate.StatusRunning, Paused: true, RedeployStop: &runstate.RedeployStop{At: drained.At, Phase: runstate.PhaseChecking, BoundSeconds: int64(drained.Bound / time.Second), SessionID: drained.SessionID}}, nil
}

// waitedOnCheck is the first line the session recorded past its bound that
// names a wait on a running check.
func waitedOnCheck(sessions *recordedSessions) (recordedTransition, bool) {
	for _, transition := range sessions.recorded() {
		if transition.draining != nil && len(transition.draining.CheckWaits) > 0 {
			return transition, true
		}
	}
	return recordedTransition{}, false
}

// A check already running when a build is deployed is not started over
// because of it, however many builds follow: the session's drain bound runs
// out, a second build lands, and the run's 45-minute check goes on past both
// until it ends by itself, inside the ceiling on that wait. The run is then stopped before its next check, at
// its checks, so the session that comes back keeps what it passed. Meanwhile
// the session's own record says what it is waiting on: which run, which check,
// and until when.
func TestARestartLetsACheckRunningAcrossTwoNewBuildsFinish(t *testing.T) {
	t.Parallel()

	const id = "yoyodyne-racing"
	harness := newScheduleHarness(readyItems(id)...)
	harness.drainLimit = 15 * time.Minute
	harness.poll = 5 * time.Millisecond
	deployment := &deployedOver{}
	sessions := &recordedSessions{}
	began := harness.clock()
	launched := began
	const limit = 45 * time.Minute
	running := make(chan context.Context, 1)
	finish := make(chan struct{})
	var builds atomic.Int32
	deploy := func() {
		builds.Add(1)
		deployment.deploy()
	}
	// stage is where the test has got to: 0 the run not yet seen, 1 the clock
	// moved to the bound, 2 a second build deployed and the clock moved well
	// past the bound, 3 the check let finish.
	var stage atomic.Int32
	var pullsPastSecond atomic.Int32
	var hosted context.Context
	harness.onPull = func(h *scheduleHarness, pulls int) {
		if pulls == 0 {
			// The first pull is the one that starts the run.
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
				deploy()
				h.mu.Lock()
				h.now = began.Add(h.drainLimit + redeployCheckWaitCeiling/2)
				h.mu.Unlock()
				stage.Store(2)
			}
		case 2:
			if pullsPastSecond.Add(1) < 5 {
				return
			}
			if hosted.Err() != nil {
				t.Errorf("the running check was stopped before it ended: %v", context.Cause(hosted))
			}
			stage.Store(3)
			close(finish)
		}
	}
	harness.hostedRun = func(ctx context.Context, h *scheduleHarness, id string) (Outcome, error) {
		h.mu.Lock()
		state := h.inFlight[id]
		state.Phase = runstate.PhaseChecking
		state.CheckStage = &runstate.CheckStage{StartedAt: began, BoundSeconds: int64((5 * time.Hour) / time.Second), Command: "make race", CheckLimitSeconds: int64(limit / time.Second), CheckStartedAt: &launched}
		h.inFlight[id] = state
		h.mu.Unlock()
		deploy()
		running <- ctx
		select {
		case <-finish:
		case <-ctx.Done():
			return pausedAtChecks(ctx, id)
		}
		// The check has ended by itself, and the stage is at its next boundary.
		if !yieldBetweenChecks(ctx) {
			t.Error("the run was not asked to stop before its next check")
			return h.complete(id), nil
		}
		if drained, _ := drainedForRedeploy(ctx); drained.WaitedFor != "make race" {
			t.Errorf("the stop names %q as the check waited for, want make race", drained.WaitedFor)
		}
		return pausedAtChecks(ctx, id)
	}

	scheduler := Scheduler{Open: harness.open, Watching: true, Sleep: harness.sleep, Now: harness.clock, Sessions: sessions, SessionID: "watch-drain", Deployment: deployment}
	schedule, err := scheduler.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if builds.Load() != 2 {
		t.Fatalf("builds deployed = %d, want two over the one check", builds.Load())
	}
	if schedule.Stopped != ScheduleRedeployed || !sessions.restarted() {
		t.Fatalf("stopped = %q, want the session restarted once the check ended: %s", schedule.Stopped, schedule.Render())
	}
	if elapsed := harness.clock().Sub(began); elapsed <= harness.drainLimit {
		t.Fatalf("session restarted %s after the deploy, want it to have waited past its %s bound for the check", elapsed, harness.drainLimit)
	}
	if len(schedule.Drain.Stopped) != 0 {
		t.Fatalf("drain stopped = %v, want the run with a check running left to stop itself", schedule.Drain.Stopped)
	}
	if got := schedule.Drain.ChecksWaited; len(got) != 1 || got[0] != id {
		t.Fatalf("checks waited = %v, want the run's check let finish", got)
	}
	started := schedule.Started[0]
	if started.Failure != "" || !started.Outcome.Paused || started.Outcome.RedeployStop == nil || started.Outcome.RedeployStop.Phase != runstate.PhaseChecking {
		t.Fatalf("started = %#v, want the run stopped at its checks for the session that comes back", started)
	}
	waited, said := waitedOnCheck(sessions)
	if !said {
		t.Fatal("no line the session wrote said it was waiting on the running check")
	}
	// The check's own limit is past the ceiling on the wait, so the ceiling is
	// the latest the line says it waits to.
	want := runstate.WatchCheckWait{RunID: "run-" + id, WorkItemID: id, Check: "make race", Until: began.Add(harness.drainLimit + redeployCheckWaitCeiling)}
	if drain := waited.draining; len(drain.CheckWaits) != 1 || drain.CheckWaits[0] != want || drain.Checking != 1 || !drain.ChecksUntil.Equal(want.Until) {
		t.Fatalf("draining = %#v, want the wait on %#v", drain, want)
	}
	for _, words := range []string{"run-" + id, "make race", "not started over"} {
		if !strings.Contains(waited.reason, words) && !strings.Contains(waited.draining.Says(), words) {
			t.Fatalf("the line said %q (%s), want it to name %q", waited.reason, waited.draining.Says(), words)
		}
	}
	if reason := sessions.said(runstate.WatchStopped); !strings.Contains(reason, "let finish rather than started over") || !strings.Contains(reason, id) {
		t.Fatalf("stopped reason = %q, want the run whose check was let finish named", reason)
	}
}

// The wait on a running check is bounded by that check's own limit: a check
// still going well past it is stopped at the restart like any other run.
func TestARestartStopsACheckStillRunningPastItsOwnLimit(t *testing.T) {
	t.Parallel()

	const id = "yoyodyne-overdue"
	harness := newScheduleHarness(readyItems(id)...)
	harness.drainLimit = 15 * time.Minute
	harness.poll = 5 * time.Millisecond
	deployment := &deployedOver{}
	sessions := &recordedSessions{}
	began := harness.clock()
	// Launched 44 minutes before the deploy under a 45-minute limit, so by the
	// time the bound runs out the check is past its limit and the grace after.
	launched := began.Add(-44 * time.Minute)
	running := make(chan struct{}, 1)
	harness.onPull = func(h *scheduleHarness, pulls int) {
		if pulls == 0 {
			return
		}
		if pulls == 1 {
			<-running
			return
		}
		h.mu.Lock()
		h.now = began.Add(h.drainLimit)
		h.mu.Unlock()
	}
	harness.hostedRun = func(ctx context.Context, h *scheduleHarness, id string) (Outcome, error) {
		h.mu.Lock()
		state := h.inFlight[id]
		state.Phase = runstate.PhaseChecking
		state.CheckStage = &runstate.CheckStage{StartedAt: launched, BoundSeconds: int64((5 * time.Hour) / time.Second), Command: "make race", CheckLimitSeconds: int64((45 * time.Minute) / time.Second), CheckStartedAt: &launched}
		h.inFlight[id] = state
		h.mu.Unlock()
		deployment.deploy()
		running <- struct{}{}
		<-ctx.Done()
		return pausedAtChecks(ctx, id)
	}

	scheduler := Scheduler{Open: harness.open, Watching: true, Sleep: harness.sleep, Now: harness.clock, Sessions: sessions, SessionID: "watch-drain", Deployment: deployment}
	schedule, err := scheduler.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if schedule.Stopped != ScheduleRedeployed {
		t.Fatalf("stopped = %q, want the session restarted: %s", schedule.Stopped, schedule.Render())
	}
	if got := schedule.Drain.Stopped; len(got) != 1 || got[0] != id {
		t.Fatalf("drain stopped = %v, want the check past its own limit stopped at the bound", got)
	}
	if len(schedule.Drain.ChecksWaited) != 0 {
		t.Fatalf("checks waited = %v, want no wait on a check past its own limit", schedule.Drain.ChecksWaited)
	}
}

// The wait on a running check past the drain bound has a ceiling of its own: a
// 45-minute check still going redeployCheckWaitCeiling past the bound is
// stopped like any other run, so the session restarts rather than holding every
// slot the drain emptied for as long as the check's limit allows.
func TestARestartStopsARunningCheckOnceItsWaitReachesTheCeiling(t *testing.T) {
	t.Parallel()

	const id = "yoyodyne-long-check"
	harness := newScheduleHarness(readyItems(id)...)
	harness.drainLimit = 15 * time.Minute
	harness.poll = 5 * time.Millisecond
	deployment := &deployedOver{}
	sessions := &recordedSessions{}
	began := harness.clock()
	launched := began
	running := make(chan struct{}, 1)
	var waited atomic.Bool
	harness.onPull = func(h *scheduleHarness, pulls int) {
		switch {
		case pulls == 0:
			return
		case pulls == 1:
			<-running
			return
		}
		// The clock only ever moves forward, and a minute past each mark: the
		// bound and the ceiling are reckoned from the moment the session found the
		// deploy, which can be a few polls after began, and a clock set back to
		// exactly began plus the bound at every pull would never reach them.
		h.mu.Lock()
		defer h.mu.Unlock()
		if _, said := waitedOnCheck(sessions); !said {
			h.now = latest(h.now, began.Add(h.drainLimit+time.Minute))
			return
		}
		waited.Store(true)
		h.now = latest(h.now, began.Add(h.drainLimit+redeployCheckWaitCeiling+time.Minute))
	}
	harness.hostedRun = func(ctx context.Context, h *scheduleHarness, id string) (Outcome, error) {
		h.mu.Lock()
		state := h.inFlight[id]
		state.Phase = runstate.PhaseChecking
		state.CheckStage = &runstate.CheckStage{StartedAt: launched, BoundSeconds: int64((5 * time.Hour) / time.Second), Command: "make test", CheckLimitSeconds: int64((45 * time.Minute) / time.Second), CheckStartedAt: &launched}
		h.inFlight[id] = state
		h.mu.Unlock()
		deployment.deploy()
		running <- struct{}{}
		<-ctx.Done()
		return pausedAtChecks(ctx, id)
	}

	scheduler := Scheduler{Open: harness.open, Watching: true, Sleep: harness.sleep, Now: harness.clock, Sessions: sessions, SessionID: "watch-drain", Deployment: deployment}
	schedule, err := scheduler.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if !waited.Load() {
		t.Fatal("the session never said it was waiting on the running check, so the ceiling was never what ended the wait")
	}
	if schedule.Stopped != ScheduleRedeployed || !sessions.restarted() {
		t.Fatalf("stopped = %q, want the session restarted at the ceiling: %s", schedule.Stopped, schedule.Render())
	}
	if got := schedule.Drain.Stopped; len(got) != 1 || got[0] != id {
		t.Fatalf("drain stopped = %v, want the run whose check outlasted the ceiling stopped", got)
	}
	if elapsed := harness.clock().Sub(began); elapsed > harness.drainLimit+redeployCheckWaitCeiling+2*time.Minute {
		t.Fatalf("session restarted %s after the deploy, want it at the ceiling, %s past the bound", elapsed, redeployCheckWaitCeiling)
	}
	started := schedule.Started[0]
	if !started.Outcome.Paused || started.Outcome.RedeployStop == nil || started.Outcome.RedeployStop.Phase != runstate.PhaseChecking {
		t.Fatalf("started = %#v, want the run stopped at its checks and preserved for the session that comes back", started)
	}
}

// A document landing run is never stopped for a restart, at whatever step it
// is: here its review is still going past the drain bound, and the session
// waits for it, says so, and restarts once it has landed.
func TestARestartWaitsForADocumentLandingRunAtItsReview(t *testing.T) {
	t.Parallel()

	const id = "yoyodyne-document"
	harness := newScheduleHarness(readyItems(id)...)
	harness.drainLimit = 15 * time.Minute
	harness.poll = 5 * time.Millisecond
	deployment := &deployedOver{}
	sessions := &recordedSessions{}
	began := harness.clock()
	running := make(chan context.Context, 1)
	finish := make(chan struct{})
	var hosted context.Context
	var pullsPastBound atomic.Int32
	harness.onPull = func(h *scheduleHarness, pulls int) {
		switch {
		case pulls == 0:
		case pulls == 1:
			hosted = <-running
		case pulls == 2:
			h.mu.Lock()
			h.now = began.Add(h.drainLimit)
			h.mu.Unlock()
		case pullsPastBound.Add(1) == 5:
			if hosted.Err() != nil {
				t.Errorf("the document landing run was stopped: %v", context.Cause(hosted))
			}
			close(finish)
		}
	}
	harness.hostedRun = func(ctx context.Context, h *scheduleHarness, id string) (Outcome, error) {
		h.mu.Lock()
		state := h.inFlight[id]
		state.Phase = runstate.PhaseReviewing
		document := waitingDesign("write-1").Document
		state.Document = &document
		h.inFlight[id] = state
		h.mu.Unlock()
		deployment.deploy()
		running <- ctx
		select {
		case <-finish:
		case <-ctx.Done():
			return Outcome{WorkItemID: id, Status: runstate.StatusCancelled}, nil
		}
		return h.complete(id), nil
	}

	scheduler := Scheduler{Open: harness.open, Watching: true, Sleep: harness.sleep, Now: harness.clock, Sessions: sessions, SessionID: "watch-drain", Deployment: deployment}
	schedule, err := scheduler.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if schedule.Stopped != ScheduleRedeployed || !sessions.restarted() {
		t.Fatalf("stopped = %q, want the session restarted once the document landed: %s", schedule.Stopped, schedule.Render())
	}
	if len(schedule.Drain.Stopped) != 0 {
		t.Fatalf("drain stopped = %v, want the document landing run left to finish", schedule.Drain.Stopped)
	}
	if started := schedule.Started[0]; started.Outcome.Status != runstate.StatusSucceeded {
		t.Fatalf("started = %#v, want the document landing run to have finished", started)
	}
	publishing := false
	for _, transition := range sessions.recorded() {
		if transition.draining != nil && transition.draining.BoundReached && transition.draining.Publishing == 1 &&
			strings.Contains(transition.draining.Says(), "document landing run(s) to finish") {
			publishing = true
		}
	}
	if !publishing {
		t.Fatal("no line the session wrote said it was waiting for the document landing run")
	}
}

// Past the bound a recurring pass starts no new document landing run, and one
// already going is counted until it ends; outside a pass nothing is counted.
func TestPassPublicationsStartNoNewDocumentLandingOnceClosed(t *testing.T) {
	t.Parallel()

	var outside *passPublications
	if !outside.begin(false) || outside.active() != 0 {
		t.Fatal("a document landing outside any pass was refused or counted")
	}
	publications := &passPublications{}
	if !publications.begin(false) || publications.active() != 1 {
		t.Fatalf("a new document landing in an open pass was refused, active = %d", publications.active())
	}
	publications.close()
	if publications.begin(false) {
		t.Fatal("a new document landing started after the bound ran out")
	}
	if !publications.begin(true) || publications.active() != 2 {
		t.Fatalf("a recorded document landing was not continued after the bound, active = %d", publications.active())
	}
	publications.end()
	publications.end()
	if publications.active() != 0 {
		t.Fatalf("active = %d after both ended, want none", publications.active())
	}
}

// A yield nobody asked for stops nothing; one asked stops the run with the
// restart as the cause, and asking again keeps the first moment.
func TestACheckYieldStopsTheRunOnlyWhenAsked(t *testing.T) {
	t.Parallel()

	if yieldBetweenChecks(context.Background()) {
		t.Fatal("a run hosted with no yield stopped")
	}
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	ctx, yield := withCheckYield(ctx, cancel)
	if yieldBetweenChecks(ctx) || ctx.Err() != nil {
		t.Fatal("a run nobody asked to stop stopped")
	}
	first := RedeployDrain{At: time.Date(2026, 10, 16, 9, 47, 0, 0, time.UTC), Bound: 15 * time.Minute, SessionID: "watch-1"}
	yield.ask(first)
	yield.ask(RedeployDrain{At: first.At.Add(time.Minute), Bound: 15 * time.Minute, SessionID: "watch-1"})
	if !yieldBetweenChecks(ctx) {
		t.Fatal("a run asked to stop did not")
	}
	if drained, ok := drainedForRedeploy(ctx); !ok || drained != first {
		t.Fatalf("cause = %v, want the first ask %+v", context.Cause(ctx), first)
	}
}

// A run whose hosting session asks it to stop for a restart while a check is
// running finishes that check, launches none after it, and stops at its
// checks with what it passed kept; the run picked up after the restart runs
// only the check that had not started, so nothing is run twice.
func TestARunAskedToStopForARestartFinishesItsRunningCheckAndStartsNoOther(t *testing.T) {
	t.Parallel()

	repository, worktreeRoot, store := restartableFixture(t)
	tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Task", Status: "open"}}
	dir := t.TempDir()
	at := func(name string) string { return "'" + filepath.Join(dir, name) + "'" }
	counted := keptChecksFixture{dir: dir}
	// The second check says it is running and then runs until it is released,
	// for at most a minute.
	commands := []string{
		"printf x >> " + at("first"),
		"printf x >> " + at("second") + " && touch " + at("running") + " && i=0 && while [ ! -f " + at("release") + " ] && [ $i -lt 1200 ]; do sleep 0.05; i=$((i+1)); done",
		"printf x >> " + at("third"),
	}
	develop := func(request backend.RunRequest) error {
		return os.WriteFile(filepath.Join(request.WorkingDirectory, "feature.txt"), []byte("implemented\n"), 0o600)
	}
	first := orchestratortest.RoleBackend(develop, approveVerdict)
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	ctx, yield := withCheckYield(ctx, cancel)
	asked := RedeployDrain{At: time.Date(2026, 10, 16, 9, 47, 0, 0, time.UTC), Bound: 15 * time.Minute, SessionID: "watch-before"}
	go func() {
		for {
			if _, err := os.Stat(filepath.Join(dir, "running")); err == nil {
				yield.ask(asked)
				// The check goes on after the ask, and is let end by itself.
				time.Sleep(100 * time.Millisecond)
				if ctx.Err() != nil {
					t.Errorf("the running check was stopped by the ask: %v", context.Cause(ctx))
				}
				_ = os.WriteFile(filepath.Join(dir, "release"), nil, 0o600)
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(10 * time.Millisecond):
			}
		}
	}()
	paused, err := automatic(newSharedPipeline(t, repository, worktreeRoot, store, tracker, first, commands), first).Run(ctx, tracker.Item.ID)
	if err != nil {
		t.Fatalf("Run() error = %v, want a run stopped for a restart reported as a pause", err)
	}
	if !paused.Paused || paused.RedeployStop == nil || paused.RedeployStop.Phase != runstate.PhaseChecking {
		t.Fatalf("outcome = %#v, want a run paused at its checks", paused)
	}
	if got := []int{counted.runs(t, "first"), counted.runs(t, "second"), counted.runs(t, "third")}; !slices.Equal(got, []int{1, 1, 0}) {
		t.Fatalf("runs of each check = %v, want [1 1 0]: the running check finished and none launched after it", got)
	}
	stopped, err := store.Load(paused.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if stopped.KeptChecks == nil || len(stopped.KeptChecks.Checks) != 2 || stopped.KeptChecks.Checks[1].Command != commands[1] {
		t.Fatalf("kept checks at the stop = %#v, want the first two, which passed", stopped.KeptChecks)
	}

	second := orchestratortest.RoleBackend(develop, approveVerdict)
	outcome, err := automatic(newSharedPipeline(t, repository, worktreeRoot, store, tracker, second, commands), second).Run(context.Background(), tracker.Item.ID)
	if err != nil {
		t.Fatalf("resumed Run() error = %v", err)
	}
	if outcome.RunID != paused.RunID || outcome.Integration == nil || !tracker.Closed {
		t.Fatalf("the picked-up run did not finish the same change: %#v", outcome)
	}
	if got := []int{counted.runs(t, "first"), counted.runs(t, "second"), counted.runs(t, "third")}; !slices.Equal(got, []int{1, 1, 1}) {
		t.Fatalf("runs of each check = %v, want [1 1 1]: no check run twice", got)
	}
	if outcome.CheckStage == nil || !slices.Equal(outcome.CheckStage.Kept, commands[:2]) || !slices.Equal(outcome.CheckStage.Ran, commands[2:]) {
		t.Fatalf("check stage = %#v, want the first two kept and only the third run", outcome.CheckStage)
	}
}

// askedAtCheck runs the pipeline under a hosting session's check yield and
// asks it to stop for a restart, naming the check it waits for, as soon as
// the check that touches marker says it is running; that check is then
// released and let end by itself.
func askedAtCheck(t *testing.T, pipeline Pipeline, itemID, dir, marker, check string) Outcome {
	t.Helper()
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	ctx, yield := withCheckYield(ctx, cancel)
	asked := RedeployDrain{At: time.Date(2026, 10, 17, 7, 2, 12, 0, time.UTC), Bound: 15 * time.Minute, SessionID: "watch-" + marker, WaitedFor: check}
	go func() {
		for {
			if _, err := os.Stat(filepath.Join(dir, marker)); err == nil {
				yield.ask(asked)
				time.Sleep(100 * time.Millisecond)
				if ctx.Err() != nil {
					t.Errorf("the running check was stopped by the ask: %v", context.Cause(ctx))
				}
				_ = os.WriteFile(filepath.Join(dir, "release-"+marker), nil, 0o600)
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(10 * time.Millisecond):
			}
		}
	}()
	paused, err := pipeline.Run(ctx, itemID)
	if err != nil {
		t.Fatalf("Run() error = %v, want a run stopped for a restart reported as a pause", err)
	}
	if !paused.Paused || paused.RedeployStop == nil || paused.RedeployStop.Phase != runstate.PhaseChecking {
		t.Fatalf("outcome = %#v, want a run paused at its checks", paused)
	}
	return paused
}

// A run picked back up at its checks after one restart, with a long check
// running when a second new build arrives, finishes that check rather than
// starting it over: each build stops the run before its next check, so every
// check runs exactly once across both restarts. The item's notes say which
// check each restart waited for and which checks had not started, rather than
// calling the unstarted ones checks that run again.
func TestARunPickedUpAtItsChecksLetsItsRunningCheckFinishAcrossASecondRestart(t *testing.T) {
	t.Parallel()

	repository, worktreeRoot, store := restartableFixture(t)
	tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-resume", Title: "Task", Status: "open"}}
	dir := t.TempDir()
	at := func(name string) string { return "'" + filepath.Join(dir, name) + "'" }
	counted := keptChecksFixture{dir: dir}
	// The second and third checks are the long ones: each says it is running
	// and then runs until it is released, for at most a minute.
	long := func(name string) string {
		return "printf x >> " + at(name) + " && touch " + at("running-"+name) + " && i=0 && while [ ! -f " + at("release-running-"+name) + " ] && [ $i -lt 1200 ]; do sleep 0.05; i=$((i+1)); done"
	}
	commands := []string{"printf x >> " + at("first"), long("second"), long("third"), "printf x >> " + at("fourth")}
	develop := func(request backend.RunRequest) error {
		return os.WriteFile(filepath.Join(request.WorkingDirectory, "feature.txt"), []byte("implemented\n"), 0o600)
	}
	runs := func() []int {
		return []int{counted.runs(t, "first"), counted.runs(t, "second"), counted.runs(t, "third"), counted.runs(t, "fourth")}
	}

	// The first new build arrives while the second check runs.
	first := orchestratortest.RoleBackend(develop, approveVerdict)
	askedAtCheck(t, automatic(newSharedPipeline(t, repository, worktreeRoot, store, tracker, first, commands), first), tracker.Item.ID, dir, "running-second", commands[1])
	if got := runs(); !slices.Equal(got, []int{1, 1, 0, 0}) {
		t.Fatalf("runs of each check after the first restart = %v, want [1 1 0 0]", got)
	}

	// The run is picked back up at its checks, and the second new build arrives
	// while its next long check, the third, runs.
	second := orchestratortest.RoleBackend(develop, approveVerdict)
	paused := askedAtCheck(t, automatic(newSharedPipeline(t, repository, worktreeRoot, store, tracker, second, commands), second), tracker.Item.ID, dir, "running-third", commands[2])
	if got := runs(); !slices.Equal(got, []int{1, 1, 1, 0}) {
		t.Fatalf("runs of each check after the second restart = %v, want [1 1 1 0]: the third check finished and was not started over", got)
	}
	stopped, err := store.Load(paused.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if stopped.Readopted == nil || stopped.Readopted.Phase != runstate.PhaseChecking {
		t.Fatalf("readopted = %#v, want the run picked up at its checks before the second restart", stopped.Readopted)
	}
	if got := stopped.RedeployStop.Checks; got == nil || got.WaitedFor != commands[2] || got.CutShort != "" {
		t.Fatalf("the second stop's checks = %#v, want the third check waited for and none cut short", got)
	}

	third := orchestratortest.RoleBackend(develop, approveVerdict)
	outcome, err := automatic(newSharedPipeline(t, repository, worktreeRoot, store, tracker, third, commands), third).Run(context.Background(), tracker.Item.ID)
	if err != nil {
		t.Fatalf("resumed Run() error = %v", err)
	}
	if outcome.RunID != paused.RunID || outcome.Integration == nil || !tracker.Closed {
		t.Fatalf("the picked-up run did not finish the same change: %#v", outcome)
	}
	if got := runs(); !slices.Equal(got, []int{1, 1, 1, 1}) {
		t.Fatalf("runs of each check = %v, want [1 1 1 1]: no check run twice across two restarts", got)
	}
	if outcome.CheckStage == nil || !slices.Equal(outcome.CheckStage.Kept, commands[:3]) || !slices.Equal(outcome.CheckStage.Ran, commands[3:]) {
		t.Fatalf("check stage = %#v, want the first three kept and only the fourth run", outcome.CheckStage)
	}
	for _, want := range []string{
		commands[1] + " was running when the bound ran out, so the session let it finish rather than start it over",
		commands[2] + " was running when the bound ran out, so the session let it finish rather than start it over",
		"The restart waited for " + commands[1] + ", which was running when the new build arrived, to finish rather than start it over.",
		"Not started before the restart, so running now for the first time on this change: " + commands[2] + ", " + commands[3] + ".",
		"The restart waited for " + commands[2] + ", which was running when the new build arrived, to finish rather than start it over.",
		"Not started before the restart, so running now for the first time on this change: " + commands[3] + ".",
	} {
		if !strings.Contains(tracker.Notes, want) {
			t.Fatalf("the item's notes do not say %q:\n%s", want, tracker.Notes)
		}
	}
	for _, wrong := range []string{"Running again", "rather than waited out"} {
		if strings.Contains(tracker.Notes, wrong) {
			t.Fatalf("the item's notes say %q of a run whose checks were waited for:\n%s", wrong, tracker.Notes)
		}
	}
}

// A pass of a session whose drain bound has run out starts no new document
// landing run: its role's confirmed design is left waiting, with no run
// recorded, for the session that comes back, whose first pull starts it and
// lands it through its reviewed run without the design being written again.
func TestAPassPastTheRestartBoundLeavesItsDocumentForTheSessionThatComesBack(t *testing.T) {
	repository, _, provider, pipeline, store := documentPipeline(t)
	options, _ := publicationConversation(t, pipeline, provider)
	session, err := chat.Open(options)
	if err != nil {
		t.Fatal(err)
	}
	publications := &passPublications{}
	publications.close()
	if _, err := session.Send(withPassPublications(context.Background(), publications), "Write the design."); err != nil {
		t.Fatal(err)
	}
	recorded, err := store.Recorded()
	if err != nil {
		t.Fatal(err)
	}
	for _, state := range recorded {
		if state.Document != nil {
			t.Fatalf("run %s was started for the document past the restart bound", state.RunID)
		}
	}
	waits, err := store.DocumentWaits()
	if err != nil || len(waits) != 1 {
		t.Fatalf("waits = %+v, %v; want the design left waiting for the next session", waits, err)
	}
	if publications.active() != 0 {
		t.Fatalf("active = %d, want nothing counted for a document that did not start", publications.active())
	}

	outcome, err := pipeline.PublishWaitingDocument(context.Background(), waits[0].Document)
	if err != nil {
		t.Fatalf("PublishWaitingDocument() error = %v", err)
	}
	landed, err := store.Load(outcome.RunID)
	if err != nil || landed.Status != runstate.StatusSucceeded || landed.Integration == nil {
		t.Fatalf("run = %+v, %v; want the design landed by the next session", landed, err)
	}
	if content := publicationGit(t, repository, "show", "main:docs/designs/recovery-design.md"); content != strings.TrimSpace(landed.Document.Candidate.Content) {
		t.Fatalf("published different bytes: %s", content)
	}
	if waits, err := store.DocumentWaits(); err != nil || len(waits) != 0 {
		t.Fatalf("waits = %+v, %v; want nothing left waiting", waits, err)
	}
}

// restartQueues is two merge queues for a restart to find: one whose
// candidate's checks are running, and one whose pass is at its review.
type restartQueues struct {
	checking, reviewing runstate.MergeQueueKey
	started             chan struct{}
	release             chan struct{}
	checkStopped        atomic.Bool
	reviewStopped       atomic.Bool
	passes              atomic.Int32
	at                  func() time.Time
}

func (q *restartQueues) Pending() ([]runstate.MergeQueueKey, error) {
	if q.passes.Load() >= 2 {
		return nil, nil
	}
	return []runstate.MergeQueueKey{q.checking, q.reviewing}, nil
}

func (q *restartQueues) Pass(ctx context.Context, key runstate.MergeQueueKey) runstate.MergeQueuePass {
	q.passes.Add(1)
	if key == q.reviewing {
		<-ctx.Done()
		q.reviewStopped.Store(true)
		return runstate.MergeQueuePass{Outcome: runstate.MergeQueuePassWaiting, Says: "stopped at its review"}
	}
	stages := queueCheckStagesOf(ctx)
	if !stages.begin(key, 3, q.at()) {
		return runstate.MergeQueuePass{Outcome: runstate.MergeQueuePassWaiting, Says: "no check stage started"}
	}
	defer stages.end(key)
	stages.started(key, "make race", q.at())
	stages.launched(key, 45*time.Minute, q.at())
	close(q.started)
	select {
	case <-q.release:
		return runstate.MergeQueuePass{Outcome: runstate.MergeQueuePassLanded, Says: "the candidate's checks passed and it landed"}
	case <-ctx.Done():
		q.checkStopped.Store(true)
		return runstate.MergeQueuePass{Outcome: runstate.MergeQueuePassWaiting, Says: "stopped in its checks"}
	}
}

func (q *restartQueues) TakeHeld(context.Context) MergeQueueHeldPass { return MergeQueueHeldPass{} }

// A merge queue candidate whose checks are running when the restart limit runs
// out is let finish them rather than having every check run again on the new
// build: the session waits for that pass, says which queue's check it is
// waiting on, and restarts once it has ended. A queue pass that is not in its
// checks is given a short grace at the restart to end its step and stopped
// after it, and no queue starts a new check stage past the limit.
func TestARestartLetsAMergeQueueCandidatesChecksFinish(t *testing.T) {
	t.Parallel()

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
	// With no work item ready the session sleeps between pulls; it goes on
	// watching through every sleep.
	harness.onSleep = func(*scheduleHarness, int) bool { return true }
	var stage atomic.Int32
	var pullsPastBound atomic.Int32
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
			h.now = began.Add(h.drainLimit)
			h.mu.Unlock()
			stage.Store(2)
		case 2:
			if pullsPastBound.Add(1) < 5 {
				return
			}
			if queues.checkStopped.Load() {
				t.Error("the candidate's checks were stopped at the restart limit")
			}
			stage.Store(3)
			close(queues.release)
		}
	}
	open := func(ctx context.Context) (Pull, error) {
		pull, err := harness.open(ctx)
		pull.MergeQueues = queues
		return pull, err
	}
	// The pass at its review never ends on its own here, so it is stopped once
	// the grace the restart gives a pass to end its step has run out, which the
	// test makes short.
	scheduler := Scheduler{Open: open, Watching: true, Sleep: harness.sleep, Now: harness.clock, Sessions: sessions, SessionID: "watch-drain", Deployment: deployment, queueStepGrace: 20 * time.Millisecond}
	schedule, err := scheduler.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if schedule.Stopped != ScheduleRedeployed || !sessions.restarted() {
		t.Fatalf("stopped = %q, want the session restarted once the candidate's checks ended: %s", schedule.Stopped, schedule.Render())
	}
	if queues.checkStopped.Load() {
		t.Fatal("the candidate's checks were stopped, so they would run again on the new build")
	}
	if !queues.reviewStopped.Load() {
		t.Fatal("the queue pass at its review was not stopped once its grace at the restart ran out")
	}
	if got := schedule.Drain.QueueChecksWaited; len(got) != 1 || got[0] != "main" {
		t.Fatalf("queue checks waited = %v, want the main queue's candidate", got)
	}
	said := false
	for _, transition := range sessions.recorded() {
		if drain := transition.draining; drain != nil && len(drain.CheckWaits) == 1 && drain.CheckWaits[0].Queue == "main" &&
			drain.CheckWaits[0].Generation == 3 && drain.CheckWaits[0].Check == "make race" &&
			strings.Contains(drain.Says(), "the merge queue for main, checking build 3 of the queued change, to finish make race") {
			said = true
			// The line carries the latest moment the session waits on the
			// candidate: the running check's own limit, with no ceiling past the
			// bound, because a move never cuts a queue check off.
			if want := drain.CheckWaits[0].Until; !drain.QueueChecksUntil.Equal(want) || !want.After(drain.Until.Add(redeployCheckWaitCeiling)) {
				t.Fatalf("queue checks until = %v, want %v, the latest moment the session waits on the candidate", drain.QueueChecksUntil, want)
			}
		}
	}
	if !said {
		t.Fatal("no line the session wrote said it was waiting on the merge queue's running check")
	}
	if stages := (&queueCheckStages{}); !stages.begin(queues.checking, 4, began) {
		t.Fatal("a fresh record refused a check stage")
	}
	closed := &queueCheckStages{}
	closed.close()
	if closed.begin(queues.checking, 4, began) {
		t.Fatal("a check stage started past the restart limit")
	}
	due := &queueCheckStages{}
	due.moveDue()
	if due.begin(queues.checking, 4, began) || due.startsChecks() {
		t.Fatal("a check stage, or a check ahead, could start while a move was due")
	}
	if !due.accepting() {
		t.Fatal("a move falling due closed the queue to everything, not only to new checks")
	}
}

// dueMoveQueues is a stand-in merge queue with one candidate whose check is
// running when a move onto a new build falls due, and a second queue that only
// has work once the move is due, so it asks to start a candidate check while
// the move waits.
type dueMoveQueues struct {
	checking, later runstate.MergeQueueKey
	started         chan struct{}
	release         chan struct{}
	deployed        atomic.Bool
	landed          atomic.Bool
	checkStopped    atomic.Bool
	laterAsked      atomic.Int32
	laterBegun      atomic.Bool
	at              func() time.Time
}

func (q *dueMoveQueues) Pending() ([]runstate.MergeQueueKey, error) {
	var keys []runstate.MergeQueueKey
	if !q.landed.Load() {
		keys = append(keys, q.checking)
	}
	if q.deployed.Load() && !q.laterBegun.Load() {
		keys = append(keys, q.later)
	}
	return keys, nil
}

func (q *dueMoveQueues) Pass(ctx context.Context, key runstate.MergeQueueKey) runstate.MergeQueuePass {
	stages := queueCheckStagesOf(ctx)
	if key == q.later {
		q.laterAsked.Add(1)
		if !stages.begin(key, 1, q.at()) {
			return runstate.MergeQueuePass{Outcome: runstate.MergeQueuePassWaiting, Says: "no check stage started while a move is due"}
		}
		q.laterBegun.Store(true)
		stages.end(key)
		return runstate.MergeQueuePass{Outcome: runstate.MergeQueuePassLanded, Says: "a candidate check started while a move was due"}
	}
	if !stages.begin(key, 3, q.at()) {
		return runstate.MergeQueuePass{Outcome: runstate.MergeQueuePassWaiting, Says: "no check stage started"}
	}
	defer stages.end(key)
	stages.started(key, "make test", q.at())
	stages.launched(key, 45*time.Minute, q.at())
	close(q.started)
	select {
	case <-q.release:
		q.landed.Store(true)
		return runstate.MergeQueuePass{Outcome: runstate.MergeQueuePassLanded, Says: "the candidate's checks passed and it landed"}
	case <-ctx.Done():
		q.checkStopped.Store(true)
		return runstate.MergeQueuePass{Outcome: runstate.MergeQueuePassWaiting, Says: "stopped in its checks"}
	}
}

func (q *dueMoveQueues) TakeHeld(context.Context) MergeQueueHeldPass { return MergeQueueHeldPass{} }

// A merge queue check running when a move onto a new build falls due runs to
// its own end, however far past the drain bound and the ceiling on waiting for
// a run's check that is, and the move never cuts it off; while the move is due
// no queue starts a new candidate check, so the wait always ends, and the
// session restarts once the running check has finished
// (docs/designs/management-and-supervision.md, part 2 of the ruling on moves
// onto a new build). A run is in progress throughout, because a session
// winding down with no run going starts no queue pass at all, so only with one
// does a second queue get to ask for a new check while the move is due.
func TestADueMoveLetsARunningQueueCheckFinishAndStartsNoNewOne(t *testing.T) {
	t.Parallel()

	const id = "yoyodyne-developing"
	harness := newScheduleHarness(readyItems(id)...)
	harness.drainLimit = 15 * time.Minute
	harness.poll = 5 * time.Millisecond
	deployment := &deployedOver{}
	sessions := &recordedSessions{}
	began := harness.clock()
	queues := &dueMoveQueues{
		checking: runstate.MergeQueueKey{Repository: "yoyodyne", TargetBranch: "main"},
		later:    runstate.MergeQueueKey{Repository: "yoyodyne", TargetBranch: "release"},
		started:  make(chan struct{}),
		release:  make(chan struct{}),
		at:       harness.clock,
	}
	var seated atomic.Bool
	var stage atomic.Int32
	var pullsPast atomic.Int32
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
			// The session reads whether a build was installed over it before it
			// opens each pull, so by this pull the move is due. Only now does the
			// second queue have work: inside the bound, with the run going, it
			// asks to start its candidate's check and is refused.
			queues.deployed.Store(true)
			if !seated.Load() || queues.laterAsked.Load() == 0 {
				return
			}
			// Then a minute past the bound and the ceiling a run's check is held
			// to, with the queue's check still inside its own limit.
			h.mu.Lock()
			h.now = latest(h.now, began.Add(h.drainLimit+redeployCheckWaitCeiling+time.Minute))
			h.mu.Unlock()
			stage.Store(2)
		case 2:
			if pullsPast.Add(1) < 5 {
				return
			}
			if queues.checkStopped.Load() {
				t.Error("the running queue check was cut off by the move")
			}
			stage.Store(3)
			close(queues.release)
		}
	}
	harness.hostedRun = func(ctx context.Context, h *scheduleHarness, id string) (Outcome, error) {
		h.mu.Lock()
		state := h.inFlight[id]
		state.Phase = runstate.PhaseDeveloping
		h.inFlight[id] = state
		h.mu.Unlock()
		seated.Store(true)
		<-ctx.Done()
		var drained RedeployDrain
		if !errors.As(context.Cause(ctx), &drained) {
			return Outcome{WorkItemID: id, Status: runstate.StatusCancelled}, nil
		}
		return Outcome{WorkItemID: id, Status: runstate.StatusRunning, Paused: true, RedeployStop: &runstate.RedeployStop{At: drained.At, Phase: runstate.PhaseDeveloping, BoundSeconds: int64(drained.Bound / time.Second), SessionID: drained.SessionID}}, nil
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
		t.Fatalf("stopped = %q at stage %d, want the session restarted once the queue check ended: %s", schedule.Stopped, stage.Load(), schedule.Render())
	}
	if stage.Load() != 3 {
		t.Fatalf("the session restarted before the running queue check ended (stage %d, second queue asked %d times)", stage.Load(), queues.laterAsked.Load())
	}
	if queues.checkStopped.Load() || !queues.landed.Load() {
		t.Fatal("the queue check running when the move fell due did not finish")
	}
	if queues.laterBegun.Load() {
		t.Fatal("a new candidate check started while the move was due")
	}
	if got := schedule.Drain.QueueChecksWaited; !slices.Equal(got, []string{"main"}) {
		t.Fatalf("queue checks waited = %v, want the main queue's candidate", got)
	}
}

// latest is the later of two moments, so a test moves its clock only forward.
func latest(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// Past the drain bound, while a merge queue candidate's check is still running
// and the restart waits for it, a run the session hosts is left working rather
// than stopped to sit idle in its seat: the restart cannot come sooner, so
// stopping it then would only cost it the wait. Once the check has ended the
// run is stopped and preserved and the session restarts, and its last line
// says when it first held work back for the move, which is what the move is
// reckoned to have cost from.
func TestARestartKeepsARunWorkingWhileItWaitsForAMergeQueueCheck(t *testing.T) {
	t.Parallel()

	const id = "yoyodyne-developing"
	harness := newScheduleHarness(readyItems(id)...)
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
	hostedRun := make(chan context.Context, 1)
	var stage atomic.Int32
	var pullsPastBound atomic.Int32
	var releasedAt atomic.Int64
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
			// The clock goes past the bound only once the run is in its seat.
			// Past the bound an empty seat is declined and counted as work held
			// back, so a run that started a pull late would date the move's
			// cost from the bound rather than from the stop this test is about.
			if len(hostedRun) == 0 {
				return
			}
			h.mu.Lock()
			h.now = latest(h.now, began.Add(h.drainLimit+time.Minute))
			h.mu.Unlock()
			stage.Store(2)
		case 2:
			if pullsPastBound.Add(1) < 5 {
				return
			}
			// The harness's sleep moves its clock without waiting, so these pulls
			// come back to back, and the run's own goroutine may not have reported
			// in yet on a loaded machine. It is waited for in real time, as the
			// first stage waits for the queue's check, rather than looked for once.
			select {
			case hosted := <-hostedRun:
				if hosted.Err() != nil {
					t.Errorf("the run was stopped while the restart was still waiting on the queue's check: %v", context.Cause(hosted))
				}
			case <-time.After(10 * time.Second):
				t.Error("the run never started")
			}
			h.mu.Lock()
			h.now = h.now.Add(2 * time.Minute)
			releasedAt.Store(h.now.UnixNano())
			h.mu.Unlock()
			stage.Store(3)
			close(queues.release)
		}
	}
	harness.hostedRun = func(ctx context.Context, h *scheduleHarness, id string) (Outcome, error) {
		h.mu.Lock()
		state := h.inFlight[id]
		state.Phase = runstate.PhaseDeveloping
		h.inFlight[id] = state
		h.mu.Unlock()
		hostedRun <- ctx
		<-ctx.Done()
		var drained RedeployDrain
		if !errors.As(context.Cause(ctx), &drained) {
			return Outcome{WorkItemID: id, Status: runstate.StatusCancelled}, nil
		}
		return Outcome{WorkItemID: id, Status: runstate.StatusRunning, Paused: true, RedeployStop: &runstate.RedeployStop{At: drained.At, Phase: runstate.PhaseDeveloping, BoundSeconds: int64(drained.Bound / time.Second), SessionID: drained.SessionID}}, nil
	}
	open := func(ctx context.Context) (Pull, error) {
		pull, err := harness.open(ctx)
		pull.MergeQueues = queues
		return pull, err
	}
	scheduler := Scheduler{Open: open, Watching: true, Sleep: harness.sleep, Now: harness.clock, Sessions: sessions, SessionID: "watch-drain", Deployment: deployment, queueStepGrace: 20 * time.Millisecond}
	schedule, err := scheduler.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if schedule.Stopped != ScheduleRedeployed || !sessions.restarted() {
		t.Fatalf("stopped = %q, want the session restarted once the queue's check ended: %s", schedule.Stopped, schedule.Render())
	}
	if queues.checkStopped.Load() {
		t.Fatal("the candidate's check was stopped, so it would run again on the new build")
	}
	if got := schedule.Drain.Stopped; len(got) != 1 || got[0] != id {
		t.Fatalf("drain stopped = %v, want the run stopped and preserved once the check ended", got)
	}
	keptGoing := false
	var last recordedTransition
	for _, transition := range sessions.recorded() {
		if drain := transition.draining; drain != nil {
			if drain.KeptGoing == 1 && strings.Contains(drain.Says(), "go on working meanwhile") {
				keptGoing = true
			}
			last = transition
		}
	}
	if !keptGoing {
		t.Fatal("no line the session wrote said the run was kept working while the queue's check was waited for")
	}
	// Nothing was held back before the run was stopped: no seat was free and
	// the run kept the recurring passes going. So the move is reckoned from
	// the stop, after the check ended.
	if paused := last.draining.PausedSince; paused.IsZero() || paused.Before(time.Unix(0, releasedAt.Load())) {
		t.Fatalf("the last drain says work was first held back at %s, want it once the check had ended, at or after %s", paused, time.Unix(0, releasedAt.Load()))
	}
}
