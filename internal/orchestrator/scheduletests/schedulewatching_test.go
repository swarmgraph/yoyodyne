package scheduletests

// A watching scheduler: the session that stays open, waits out its interval,
// and pulls again. Split from schedule_test.go to keep each file within what a
// reviewer is shown of a new file.

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/directive"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/testharness"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// --- watching ------------------------------------------------------------------

// The whole of what watching is: an empty queue does not end the pass. The
// session waits out its interval, reads the queue again, and starts work that
// was admitted while it was waiting — with nothing between the readings but the
// wait, because nothing about the queue is cached.
func TestWatchingPullsWorkAdmittedWhileItWasWaiting(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness()
	sessions := &testharness.RecordedSessions{}
	harness.OnSleep = func(h *testharness.ScheduleHarness, sleeps int) bool {
		if sleeps == 1 {
			h.Admit(testharness.ReadyItems("yoyodyne-late")...)
		}
		// The second wait is the queue empty again with the late item run, which
		// is where the operator stops the session.
		return sleeps < 2
	}

	scheduler := orchestrator.Scheduler{Open: harness.Open, Watching: true, Sleep: harness.Sleep, Sessions: sessions}
	schedule, err := scheduler.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if len(schedule.Started) != 1 || schedule.Started[0].WorkItemID != "yoyodyne-late" {
		t.Fatalf("started = %#v, want the item admitted between polls pulled", schedule.Started)
	}
	if !schedule.Watched || schedule.Polls != 2 {
		t.Fatalf("schedule = watched %v after %d poll(s), want a session that waited twice", schedule.Watched, schedule.Polls)
	}
	// A drain would have stopped at the first empty queue and said so. The stop
	// reason a watch ends on is the operator, never an empty queue.
	if schedule.Stopped != orchestrator.ScheduleCancelled {
		t.Fatalf("stopped = %q, want the session ended by its operator rather than by an empty queue", schedule.Stopped)
	}
	// Idle is said once and stopping is said at the end, so a session that waited
	// twice over one quiet queue does not write two lines about it.
	want := []runstate.WatchState{runstate.WatchWatching, runstate.WatchIdle, runstate.WatchResumed, runstate.WatchIdle, runstate.WatchStopped}
	if got := sessions.States(); !testharness.SameStates(got, want) {
		t.Fatalf("recorded states = %v, want %v", got, want)
	}
	if reason := sessions.Said(runstate.WatchIdle); !strings.Contains(reason, "backlog is empty") {
		t.Fatalf("idle reason = %q, want it to say what the session found", reason)
	}
}

// The 2026-09-26 stall, replayed: three developer slots, three runs started,
// two of them ending early, and the third going on for over an hour. The pulls
// the two endings woke found nothing they could start at that moment, and the
// session then waited on the third run's completion rather than on its poll
// interval — so work that became ready behind it sat unstarted beside two empty
// slots until the long run ended.
//
// A free slot is refilled at the next poll, whatever else is still in flight:
// the work ready at the first poll after the two endings is started there,
// with the long run still going, and the watch log says how many slots each
// filling poll filled.
func TestAFreedSlotIsRefilledAtTheNextPollWhileAnotherRunIsStillGoing(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-one", "yoyodyne-two", "yoyodyne-three")...)
	harness.Capacity = 3
	sessions := &testharness.RecordedSessions{}
	// hold keeps the long runs going until the last of the refills has started.
	// It carries no bound: a session that waits on the long run's completion
	// never starts the refill, and the binary's own -timeout reports that hang
	// naming this wait. A bound that let the old behaviour fail below instead
	// was one a loaded machine could reach with the new behaviour working.
	hold := make(chan struct{})
	var (
		longRunEnded    bool
		longRunGoing    bool
		releaseLongRuns sync.Once
		ticks           int
	)
	harness.Run = func(h *testharness.ScheduleHarness, id string) (orchestrator.Outcome, error) {
		switch id {
		case "yoyodyne-one", "yoyodyne-two":
			// The two that end early.
			return h.Complete(id), nil
		case "yoyodyne-five":
			h.Mu.Lock()
			longRunGoing = !longRunEnded
			h.Mu.Unlock()
			releaseLongRuns.Do(func() { close(hold) })
			return h.Complete(id), nil
		}
		<-hold
		if id == "yoyodyne-three" {
			h.Mu.Lock()
			longRunEnded = true
			h.Mu.Unlock()
		}
		return h.Complete(id), nil
	}
	// The first interval the session waits on beside the long run is the one work
	// becomes ready in, and it elapses at once. No later interval elapses, so
	// anything else the session does waits on a run ending.
	interval := func(time.Duration) <-chan time.Time {
		ticks++
		if ticks > 1 {
			return nil
		}
		harness.Admit(testharness.ReadyItems("yoyodyne-four", "yoyodyne-five")...)
		elapsed := make(chan time.Time, 1)
		elapsed <- time.Time{}
		return elapsed
	}
	// With nothing of its own going, the session sleeps; the first such sleep is
	// after everything has ended, which is where the operator stops it.
	harness.OnSleep = func(*testharness.ScheduleHarness, int) bool { return false }

	schedule, err := orchestrator.Scheduler{
		Open: harness.Open, Watching: true, Sleep: harness.Sleep, Interval: interval, Sessions: sessions,
	}.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	got := harness.PullOrder()
	slices.Sort(got)
	want := []string{"yoyodyne-five", "yoyodyne-four", "yoyodyne-one", "yoyodyne-three", "yoyodyne-two"}
	if !slices.Equal(got, want) {
		t.Fatalf("pulled %v, want %v: the work ready at the poll after the two endings pulled into the slots they freed", harness.PullOrder(), want)
	}
	if !longRunGoing {
		t.Fatal("the freed slots were refilled only after the long run ended, want them refilled while it was still going")
	}
	if ticks < 1 {
		t.Fatal("the session never waited on its poll interval beside the long run")
	}
	// Every filling poll says how many slots it filled: three at the first, and
	// the two the early endings freed at the poll after the work became ready.
	filled := 0
	var lines []string
	for _, transition := range sessions.Recorded() {
		var count, free int
		if _, err := fmt.Sscanf(transition.Reason, "filled %d of %d", &count, &free); err == nil {
			filled += count
			lines = append(lines, transition.Reason)
		}
	}
	if len(lines) == 0 || !strings.HasPrefix(lines[0], "filled 3 of 3 free developer slots; 3 item(s) pulled") {
		t.Fatalf("filling lines = %q, want the first poll to say it filled all three slots", lines)
	}
	if filled != 5 {
		t.Fatalf("filling lines = %q account for %d slot(s) filled, want 5", lines, filled)
	}
	if !strings.Contains(strings.Join(lines[1:], "\n"), "this session already had in flight") {
		t.Fatalf("filling lines = %q, want the refills said beside the runs already in flight", lines)
	}
	if len(schedule.Started) != 5 {
		t.Fatalf("started = %d run(s), want 5", len(schedule.Started))
	}
}

// Two sessions sharing the reservation limit, which the bounded drain makes
// routine: this session's one slot is taken by its own long run and the other
// by a run another process hosts. When that run ends, nothing of this session's
// has ended, so a session waiting only on its own completions left the slot it
// freed empty until its own run finished.
//
// A slot freed by any run is refilled at the next poll: the ready item is
// started there with this session's own run still going, and the filling line
// names the run that freed it and says it was another process's.
func TestASlotAnotherProcessFreesIsRefilledAtTheNextPollWhileTheSessionIsFull(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-one", "yoyodyne-two")...)
	harness.Capacity = 2
	harness.InFlight["yoyodyne-elsewhere"] = runstate.State{
		RunID: "run-elsewhere", WorkItemID: "yoyodyne-elsewhere", Status: runstate.StatusRunning,
	}
	sessions := &testharness.RecordedSessions{}
	// hold keeps this session's own run going until the refill has started. It
	// carries no bound: a session that waits on its own run's completion never
	// starts the refill, and the binary's own -timeout reports that hang naming
	// this wait, rather than a bound a loaded machine could reach first.
	hold := make(chan struct{})
	var (
		ownRunGoing bool
		ownRunEnded bool
		release     sync.Once
		ticks       int
		runs        int
	)
	// The first item started is this session's long run; the second is the
	// refill, whichever of the two the order puts first.
	harness.Run = func(h *testharness.ScheduleHarness, id string) (orchestrator.Outcome, error) {
		h.Mu.Lock()
		runs++
		refilled := runs > 1
		if refilled {
			ownRunGoing = !ownRunEnded
		}
		h.Mu.Unlock()
		if refilled {
			release.Do(func() { close(hold) })
			return h.Complete(id), nil
		}
		<-hold
		h.Mu.Lock()
		ownRunEnded = true
		h.Mu.Unlock()
		return h.Complete(id), nil
	}
	// The first interval the full session waits on is the one the other
	// process's run ends in, and it elapses at once. No later interval elapses.
	interval := func(time.Duration) <-chan time.Time {
		ticks++
		if ticks > 1 {
			return nil
		}
		harness.Mu.Lock()
		delete(harness.InFlight, "yoyodyne-elsewhere")
		harness.Mu.Unlock()
		elapsed := make(chan time.Time, 1)
		elapsed <- time.Time{}
		return elapsed
	}
	harness.OnSleep = func(*testharness.ScheduleHarness, int) bool { return false }

	schedule, err := orchestrator.Scheduler{
		Open: harness.Open, Watching: true, Sleep: harness.Sleep, Interval: interval, Sessions: sessions,
	}.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	got := harness.PullOrder()
	slices.Sort(got)
	if want := []string{"yoyodyne-one", "yoyodyne-two"}; !slices.Equal(got, want) {
		t.Fatalf("pulled %v, want %v", harness.PullOrder(), want)
	}
	if !ownRunGoing {
		t.Fatal("the slot the other process freed was refilled only after this session's own run ended, want it refilled at the next poll")
	}
	if ticks < 1 {
		t.Fatal("the full session never waited on its poll interval beside another process's run")
	}
	var refill string
	for _, transition := range sessions.Recorded() {
		if strings.HasPrefix(transition.Reason, "filled 1 of 1 free developer slot") && strings.Contains(transition.Reason, "freed since the last poll") {
			refill = transition.Reason
		}
	}
	if !strings.Contains(refill, "1 developer slot freed since the last poll: run-elsewhere over yoyodyne-elsewhere, another process's run") {
		t.Fatalf("filling line = %q, want the refill to name the other process's run that freed the slot", refill)
	}
	if len(schedule.Started) != 2 {
		t.Fatalf("started = %d run(s), want 2", len(schedule.Started))
	}
}

// A run that pauses on work its item waits on gives its developer slot back as it
// records the pause, so the next poll fills the slot rather than leaving it held
// by a run with no process behind it. On 2026-09-27 run-3b94404c held the only
// slot this way for nineteen hours beside a ready queue. The paused run is still
// in flight: it is not cancelled, and its item is not started a second time.
func TestARunPausedOnADependencyGivesItsSlotBackAndTheNextPollFillsIt(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-one")...)
	harness.Capacity = 1
	harness.InFlight["yoyodyne-paused"] = runstate.State{
		RunID: "run-paused", WorkItemID: "yoyodyne-paused", Status: runstate.StatusRunning,
	}
	sessions := &testharness.RecordedSessions{}
	// The first poll finds the one slot held, and the wait after it is the one
	// the run pauses in. The session stops at the wait after that.
	harness.OnSleep = func(h *testharness.ScheduleHarness, sleeps int) bool {
		if sleeps > 1 {
			return false
		}
		h.Mu.Lock()
		paused := h.InFlight["yoyodyne-paused"]
		paused.DependencyPause = &runstate.DependencyPause{Blockers: []string{"yoyodyne-blocker"}}
		h.InFlight["yoyodyne-paused"] = paused
		h.Mu.Unlock()
		return true
	}

	schedule, err := orchestrator.Scheduler{
		Open: harness.Open, Watching: true, Sleep: harness.Sleep, Sessions: sessions,
	}.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if harness.Sleeps < 1 {
		t.Fatal("the first poll did not find the slot held by the running run")
	}
	if got := harness.PullOrder(); !slices.Equal(got, []string{"yoyodyne-one"}) {
		t.Fatalf("pulled %v, want the slot the paused run gave back filled with the ready item", got)
	}
	if len(schedule.Started) != 1 || schedule.Started[0].WorkItemID != "yoyodyne-one" {
		t.Fatalf("started = %#v, want the ready item started and the paused one not started again", schedule.Started)
	}
	var refill string
	for _, transition := range sessions.Recorded() {
		if strings.HasPrefix(transition.Reason, "filled 1 of 1 free developer slot") {
			refill = transition.Reason
		}
	}
	if !strings.Contains(refill, "1 developer slot freed since the last poll: run-paused over yoyodyne-paused, another process's run") {
		t.Fatalf("filling line = %q, want it to name the paused run as what freed the slot", refill)
	}
}

// A session whose every slot is held by its own runs has nothing but one of
// those runs ending to wait on, so it waits on that and never on the interval,
// exactly as it did before a slot held elsewhere was read at each poll.
func TestASessionFullOfItsOwnRunsWaitsOnThemRatherThanThePoll(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-one", "yoyodyne-two")...)
	harness.Capacity = 1
	sessions := &testharness.RecordedSessions{}
	ticks := 0
	interval := func(time.Duration) <-chan time.Time {
		ticks++
		return nil
	}
	// A run that reserved carries its identifier back, which is what names it.
	harness.Run = func(h *testharness.ScheduleHarness, id string) (orchestrator.Outcome, error) {
		outcome := h.Complete(id)
		outcome.RunID = "run-" + id
		return outcome, nil
	}
	harness.OnSleep = func(*testharness.ScheduleHarness, int) bool { return false }

	schedule, err := orchestrator.Scheduler{
		Open: harness.Open, Watching: true, Sleep: harness.Sleep, Interval: interval, Sessions: sessions,
	}.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if len(schedule.Started) != 2 {
		t.Fatalf("started = %d run(s), want both items run one after the other", len(schedule.Started))
	}
	if ticks != 0 {
		t.Fatalf("the session waited on its poll interval %d time(s) with every slot its own, want it to wait on its runs", ticks)
	}
	// The second item filled the slot the first run freed, and the line says so.
	var said bool
	for _, transition := range sessions.Recorded() {
		if strings.Contains(transition.Reason, "1 developer slot freed since the last poll: run-yoyodyne-one over yoyodyne-one, this session's run") {
			said = true
		}
	}
	if !said {
		t.Fatalf("filling lines = %+v, want the refill to name this session's run that freed the slot", sessions.Recorded())
	}
}

// The state that misled an operator three times on 2026-09-01, replayed: a
// session idle on one developer slot while a run works on the other, over a
// queue whose only unstarted work is the architect's to carry in conversation.
//
// What it said then was that nothing among the ready items was startable that
// the session had not already tried, and that the next move was the product
// manager's, nothing being chosen until ready work was admitted. Both halves
// were false. The line had not stopped — a run was in flight — and no admission
// would have moved any of the three items, because no run will ever start one.
//
// So the idle line says what the poll actually found: the runs going, the items
// it passed over, and the conversation each of them is carried in.
func TestAnIdleWatchSaysWhatItPassedOverAndWhichConversationCarriesIt(t *testing.T) {
	t.Parallel()

	architects := []beads.WorkItem{
		{ID: "yoyodyne-ifd.212", Title: "Amend the invariants", Status: "open", Priority: 1,
			Executor: domain.ConversationWith(domain.RoleArchitect)},
		{ID: "yoyodyne-ifd.203", Title: "Settle the design", Status: "open", Priority: 2,
			Executor: domain.ConversationWith(domain.RoleArchitect)},
		{ID: "yoyodyne-ifd.162", Title: "Record the decision", Status: "open", Priority: 3,
			Executor: domain.ConversationWith(domain.RoleArchitect)},
	}
	harness := testharness.NewScheduleHarness(architects...)
	harness.Capacity = 2
	// The other slot: a run somebody else's process is carrying, which is what
	// makes the line moving rather than stopped.
	harness.InFlight["yoyodyne-ifd.236"] = runstate.State{
		RunID: "run-236", WorkItemID: "yoyodyne-ifd.236", Status: runstate.StatusRunning,
	}
	sessions := &testharness.RecordedSessions{}
	harness.OnSleep = func(*testharness.ScheduleHarness, int) bool { return false }

	schedule, err := orchestrator.Scheduler{Open: harness.Open, Watching: true, Sleep: harness.Sleep, Sessions: sessions}.
		Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if len(schedule.Started) != 0 {
		t.Fatalf("started = %#v, want nothing started for work no run can carry", schedule.Started)
	}
	idle, recorded := sessions.Entered(runstate.WatchIdle)
	if !recorded {
		t.Fatal("no idle transition was recorded, so nothing said what the session found")
	}
	for _, want := range []string{
		"1 run in flight",
		"3 items passed over, of 3 admitted",
		"carried in conversation (architect: yoyodyne-ifd.212, yoyodyne-ifd.203, yoyodyne-ifd.162)",
	} {
		if !strings.Contains(idle.Reason, want) {
			t.Fatalf("idle reason = %q, want it to say %q", idle.Reason, want)
		}
	}
	// The sentence that was read as a stopped line, gone rather than reworded.
	if strings.Contains(idle.Reason, "this session has not already tried") {
		t.Fatalf("idle reason = %q, want what was found rather than a count of what was not", idle.Reason)
	}
	// The two facts whose move follows is derived from. Without them a reader is
	// back to the clause that named the one person who could do nothing about it.
	if idle.Running != 1 {
		t.Fatalf("idle running = %d, want the run in flight recorded so the line does not read as stopped", idle.Running)
	}
	if want := domain.ConversationWith(domain.RoleArchitect); idle.Executor != want {
		t.Fatalf("idle executor = %q, want %q, the conversation that carries the work passed over", idle.Executor, want)
	}
	// And the same account in classes rather than in prose, which is what a
	// surface that has to answer a question about the queue reads instead of
	// working the answer out from the silence around it.
	want := runstate.PassedOver{Admitted: 3, Groups: []runstate.PassedOverGroup{{
		Class: runstate.PassedOverCarriedInConversation,
		Role:  domain.RoleArchitect,
		Count: 3,
		Items: []string{"yoyodyne-ifd.212", "yoyodyne-ifd.203", "yoyodyne-ifd.162"},
	}}}
	if !reflect.DeepEqual(idle.PassedOver, want) {
		t.Fatalf("idle passed over = %+v, want %+v", idle.PassedOver, want)
	}
	cause, accounted := readmodel.WhyThePollStartedNothing([]runstate.WatchTransition{{
		SchemaVersion: runstate.WatchSchemaVersion,
		ProductID:     "yoyodyne",
		SessionID:     "watch-0123456789abcdef0123456789abcdef",
		State:         runstate.WatchIdle,
		At:            time.Date(2026, 9, 6, 3, 0, 0, 0, time.UTC),
		PassedOver:    idle.PassedOver,
	}}, time.Time{}, time.Date(2026, 9, 6, 3, 0, 0, 0, time.UTC))
	if !accounted || !strings.Contains(cause.Says(), "carried in conversation by the architect") {
		t.Fatalf("the alarm reads %q from what this poll recorded, want the conversation that carries the work", cause.Says())
	}
}

// The 2026-09-05 window, replayed from the session's side: a run comes back
// parked on an exhausted usage limit that the provider said lifts at 13:43 UTC, and
// every poll after it starts nothing because the provider will not serve.
//
// What the session said then was that it had passed some items over, which is
// the same thing it says over an empty queue — so the ninety minutes read from
// outside as a line nobody was pulling, the stall watchdog said nothing
// accounted for it, and the operator was paged for a machine doing exactly what
// the provider had told it to. So the window is said, from the first poll made
// inside it, with the time the provider named.
func TestASessionWaitingOutAProvidersWindowSaysSoWithTheResetTime(t *testing.T) {
	t.Parallel()

	lifts := time.Date(2026, 9, 5, 13, 43, 0, 0, time.UTC)
	harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-ifd.290")...)
	harness.Now = time.Date(2026, 9, 5, 12, 13, 0, 0, time.UTC)
	sessions := &testharness.RecordedSessions{}
	// The run the provider refused. It is parked rather than failed: the deadline
	// is in its own durable state, and this is the outcome the session is handed.
	harness.Run = func(*testharness.ScheduleHarness, string) (orchestrator.Outcome, error) {
		return orchestrator.Outcome{
			WorkItemID: "yoyodyne-ifd.290", Status: runstate.StatusRunning,
			Paused: true, PauseCause: runstate.PauseUsageLimit, UsageLimitKind: "five-hour",
			UsageLimitResetsAt: &lifts,
		}, nil
	}
	harness.OnSleep = func(*testharness.ScheduleHarness, int) bool { return false }

	schedule, err := orchestrator.Scheduler{
		Open: harness.Open, Watching: true, Sleep: harness.Sleep, Sessions: sessions, Now: harness.Clock,
	}.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if len(schedule.Started) != 1 {
		t.Fatalf("started = %#v, want the one item started and parked", schedule.Started)
	}
	idle, recorded := sessions.Entered(runstate.WatchIdle)
	if !recorded {
		t.Fatal("no idle transition was recorded, so nothing said the session was inside a window")
	}
	if !idle.Window {
		t.Fatalf("idle = %+v, want the poll marked as one made inside the provider's window", idle)
	}
	if idle.WindowResetsAt == nil || !idle.WindowResetsAt.Equal(lifts) {
		t.Fatalf("idle reset time = %v, want %s, the moment the provider named", idle.WindowResetsAt, lifts)
	}
	// The words a person reads, which lead with the window because it is the whole
	// of why nothing started — and still say what the poll found behind it, because
	// that is what gets pulled when the window lifts.
	if !strings.HasPrefix(idle.Reason, "Paused on the provider's usage limit until "+lifts.Local().Format("2006-01-02 15:04 MST")) {
		t.Fatalf("idle reason = %q, want it to lead with the window and the reset time", idle.Reason)
	}
	if !strings.Contains(idle.Reason, "passed over") {
		t.Fatalf("idle reason = %q, want what the poll found said behind the window", idle.Reason)
	}
}

// A window the provider named accounts for the polls made inside it and for
// nothing after it. Past the deadline the session is choosing nothing for a
// reason nobody recorded, which is exactly the state the watchdog exists to
// catch — so the account goes back to saying what the poll actually found.
func TestAWindowThatHasLiftedStopsBeingWhatTheSessionSays(t *testing.T) {
	t.Parallel()

	lifts := time.Date(2026, 9, 5, 13, 43, 0, 0, time.UTC)
	harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-ifd.290")...)
	harness.Now = time.Date(2026, 9, 5, 13, 40, 0, 0, time.UTC)
	sessions := &testharness.RecordedSessions{}
	harness.Run = func(*testharness.ScheduleHarness, string) (orchestrator.Outcome, error) {
		return orchestrator.Outcome{
			WorkItemID: "yoyodyne-ifd.290", Status: runstate.StatusRunning,
			Paused: true, PauseCause: runstate.PauseUsageLimit, UsageLimitResetsAt: &lifts,
		}, nil
	}
	// The first wait carries the session past the deadline the provider named, and
	// the poll after it is one the window no longer explains.
	harness.OnSleep = func(h *testharness.ScheduleHarness, sleeps int) bool {
		if sleeps == 1 {
			h.Mu.Lock()
			h.Now = lifts.Add(time.Minute)
			h.Mu.Unlock()
			return true
		}
		return false
	}

	if _, err := (orchestrator.Scheduler{
		Open: harness.Open, Watching: true, Sleep: harness.Sleep, Sessions: sessions, Now: harness.Clock,
	}).Schedule(context.Background()); err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	transitions := sessions.Recorded()
	windows := 0
	for _, transition := range transitions {
		if transition.Window {
			windows++
		}
	}
	if windows != 1 {
		t.Fatalf("%d poll(s) were said to be inside the window, want only the one made before it lifted", windows)
	}
	// The last line is the stop; the one before it is the poll made after the
	// window lifted, which is the one under test.
	last := transitions[len(transitions)-2]
	if last.Window || strings.Contains(last.Reason, "usage window") {
		t.Fatalf("the poll after the window lifted still reports one: %+v", last)
	}
}

// The idle line names items and counts runs, and it is said again when either
// changes — so what it must not do is say itself again when neither has. A
// session polling an unchanged queue writes one line however many polls it
// makes, which is what the reporting promises a reader for a quiet night.
func TestAnUnchangedIdlePollSaysItselfOnce(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness(beads.WorkItem{
		ID: "yoyodyne-ifd.212", Title: "Amend the invariants", Status: "open", Priority: 1,
		Executor: domain.ConversationWith(domain.RoleArchitect),
	})
	sessions := &testharness.RecordedSessions{}
	// Four polls over a queue nothing touches between them.
	harness.OnSleep = func(*testharness.ScheduleHarness, int) bool { return harness.Sleeps < 4 }

	if _, err := (orchestrator.Scheduler{Open: harness.Open, Watching: true, Sleep: harness.Sleep, Sessions: sessions}).
		Schedule(context.Background()); err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	idles := 0
	for _, state := range sessions.States() {
		if state == runstate.WatchIdle {
			idles++
		}
	}
	if idles != 1 {
		t.Fatalf("recorded %d idle transitions across %d polls, want the unchanged account said once", idles, harness.Sleeps)
	}
}

// The other side of the same line: a poll with nothing going and nothing
// anybody carries says so, and names nobody it should not. The conversation and
// the runs are what displace the admission clause, so a session that has neither
// leaves it where it was.
func TestAnIdleWatchOverAnEmptyBacklogNamesNoConversationAndNoRun(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness()
	sessions := &testharness.RecordedSessions{}
	harness.OnSleep = func(*testharness.ScheduleHarness, int) bool { return false }

	if _, err := (orchestrator.Scheduler{Open: harness.Open, Watching: true, Sleep: harness.Sleep, Sessions: sessions}).
		Schedule(context.Background()); err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	idle, recorded := sessions.Entered(runstate.WatchIdle)
	if !recorded {
		t.Fatal("no idle transition was recorded over an empty backlog")
	}
	if idle.Reason != "the backlog is empty" {
		t.Fatalf("idle reason = %q, want the empty backlog said as itself", idle.Reason)
	}
	if idle.Running != 0 || idle.Executor != "" {
		t.Fatalf("idle = %d run(s), executor %q, want neither over a queue with nothing in it", idle.Running, idle.Executor)
	}
}

// The intake hold is a brake rather than a stop for a session that is watching:
// it polls, chooses nothing, and resumes in place when the operator releases it.
// A drain still returns, because a drain is a command somebody is waiting on.
func TestWatchingBrakesOnHeldIntakeAndResumesWhenItIsReleased(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-one")...)
	harness.IntakeHold = &runstate.IntakeHold{
		SchemaVersion: runstate.IntakeHoldSchemaVersion,
		ProductID:     "yoyodyne",
		HeldAt:        time.Now().UTC(),
		HeldBy:        runstate.IntakeHolderOperator,
		Reason:        "the queue is being reordered",
	}
	sessions := &testharness.RecordedSessions{}
	harness.OnSleep = func(h *testharness.ScheduleHarness, sleeps int) bool {
		if sleeps == 1 {
			h.Release()
		}
		return sleeps < 2
	}

	scheduler := orchestrator.Scheduler{Open: harness.Open, Watching: true, Sleep: harness.Sleep, Sessions: sessions}
	schedule, err := scheduler.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if len(schedule.Started) != 1 || schedule.Started[0].WorkItemID != "yoyodyne-one" {
		t.Fatalf("started = %#v, want the released session to pull the item that was waiting", schedule.Started)
	}
	want := []runstate.WatchState{runstate.WatchWatching, runstate.WatchBraked, runstate.WatchResumed, runstate.WatchIdle, runstate.WatchStopped}
	if got := sessions.States(); !testharness.SameStates(got, want) {
		t.Fatalf("recorded states = %v, want %v", got, want)
	}
	if reason := sessions.Said(runstate.WatchBraked); !strings.Contains(reason, "the operator placed it — the queue is being reordered") {
		t.Fatalf("braked reason = %q, want the operator named as the holder with their own reason", reason)
	}
}

// The misattribution from the other side. A session whose own brake trips while
// the operator is already holding intake must not report its brake as what
// stopped the line: the hold in force is theirs, and what an operator does about
// a stopped queue depends entirely on which of the two placed it.
func TestWatchingReportsTheOperatorsHoldWhenItsOwnBrakeTripsUnderOne(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-one", "yoyodyne-two", "yoyodyne-three")...)
	harness.BlockedRuns = 3
	harness.Run = func(h *testharness.ScheduleHarness, id string) (orchestrator.Outcome, error) {
		h.Retire(id)
		// The operator holds intake while the third run is blocking, so the storm
		// is complete and the hold is already in force when the brake reaches for
		// it.
		if id == "yoyodyne-three" {
			h.Mu.Lock()
			h.IntakeHold = &runstate.IntakeHold{
				SchemaVersion: runstate.IntakeHoldSchemaVersion,
				ProductID:     "yoyodyne",
				HeldAt:        time.Date(2026, 8, 20, 9, 0, 0, 0, time.UTC),
				HeldBy:        runstate.IntakeHolderOperator,
				Reason:        "something about these runs looks wrong",
			}
			h.Mu.Unlock()
		}
		return orchestrator.Outcome{WorkItemID: id, Status: runstate.StatusFailed, Blocked: true}, nil
	}
	sessions := &testharness.RecordedSessions{}
	harness.OnSleep = func(*testharness.ScheduleHarness, int) bool { return false }

	scheduler := orchestrator.Scheduler{Open: harness.Open, Watching: true, Sleep: harness.Sleep, Sessions: sessions}
	schedule, err := scheduler.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if schedule.Braked != nil {
		t.Fatalf("schedule braked on %#v, want a hold this session did not place reported as somebody else's", schedule.Braked)
	}
	reason := sessions.Said(runstate.WatchBraked)
	if !strings.Contains(reason, "the operator placed it — something about these runs looks wrong") {
		t.Fatalf("braked reason = %q, want the operator's hold reported as theirs", reason)
	}
	if strings.Contains(reason, "brake") {
		t.Fatalf("braked reason = %q, want nothing claiming the session's own brake stopped the line", reason)
	}
	if rendered := schedule.Render(); strings.Contains(rendered, "this session's own brake held intake") {
		t.Fatalf("rendered = %q, want the operator's hold never rendered as the session's own", rendered)
	}
}

// The guard the day's own history asked for. A run that fails before it starts
// leaves the item exactly as ready as it was, so a loop with no memory would
// pull it again every interval forever. It is left alone until something about
// the item changes, and tried again as soon as something does.
func TestWatchingLeavesAFailedStartAloneUntilTheItemChanges(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-preflight")...)
	// The brake is out of the way here: what this is about is one item failing
	// repeatedly, which is exactly the case the brake is not for.
	harness.BlockedRuns = 0
	harness.Run = func(h *testharness.ScheduleHarness, id string) (orchestrator.Outcome, error) {
		// Nothing is claimed and nothing is recorded: the item is left where it
		// was, which is what makes it ready again at the next reading.
		return orchestrator.Outcome{WorkItemID: id}, errors.New("validate work item context: acceptance criteria are required")
	}
	harness.OnSleep = func(h *testharness.ScheduleHarness, sleeps int) bool {
		switch sleeps {
		case 3:
			// Three quiet polls in, the development manager rewrites the item.
			h.Amend("yoyodyne-preflight", "now with acceptance criteria")
		case 6:
			return false
		}
		return true
	}

	scheduler := orchestrator.Scheduler{Open: harness.Open, Watching: true, Sleep: harness.Sleep}
	schedule, err := scheduler.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if starts := len(harness.PullOrder()); starts != 2 {
		t.Fatalf("the item was started %d time(s) over six polls, want once before it was amended and once after: %v",
			starts, harness.PullOrder())
	}
	if len(schedule.Started) != 2 {
		t.Fatalf("started = %#v, want the two attempts accounted for", schedule.Started)
	}
	for _, started := range schedule.Started {
		if started.Failure == "" {
			t.Fatalf("%s = %#v, want the failed start recorded as failed", started.WorkItemID, started)
		}
	}
}

// What pauses an item for a directive is a person, and the whole point of a
// session that outlives them answering is that it notices. The directive is
// re-read at every pull, so an item deferred all night is pulled at the poll
// after it is resolved — and named once in the report rather than once a minute.
func TestWatchingPullsAnItemOnceItsDirectiveIsResolved(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-directed")...)
	harness.PausingDirectives["yoyodyne-directed"] = []directive.Directive{{
		ID:         "directive-1",
		Kind:       directive.KindArtifact,
		Text:       "the goal is being rewritten",
		Unresolved: "which goal this item now serves",
	}}
	harness.OnSleep = func(h *testharness.ScheduleHarness, sleeps int) bool {
		if sleeps == 2 {
			h.Mu.Lock()
			delete(h.PausingDirectives, "yoyodyne-directed")
			h.Mu.Unlock()
		}
		return sleeps < 4
	}

	scheduler := orchestrator.Scheduler{Open: harness.Open, Watching: true, Sleep: harness.Sleep}
	schedule, err := scheduler.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if len(schedule.Started) != 1 || schedule.Started[0].WorkItemID != "yoyodyne-directed" {
		t.Fatalf("started = %#v, want the item pulled once its directive was resolved", schedule.Started)
	}
	// Deferred is a report rather than a decision, and an item paused across four
	// polls is one line in it.
	if len(schedule.Deferred) != 1 {
		t.Fatalf("deferred = %#v, want the pause said once rather than once per poll", schedule.Deferred)
	}
}

// A drain is unchanged by any of this: it tries an item once and stops when
// nothing is left, whatever the item does afterwards.
func TestDrainingStillStopsWhenNothingMoreIsReady(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-one")...)
	harness.Run = func(h *testharness.ScheduleHarness, id string) (orchestrator.Outcome, error) {
		// The item stays ready, which is what would make a watch look at it
		// again. A drain never does.
		return orchestrator.Outcome{WorkItemID: id}, errors.New("the run could not be started")
	}

	schedule, err := orchestrator.Scheduler{Open: harness.Open}.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if schedule.Stopped != orchestrator.ScheduleDrained {
		t.Fatalf("stopped = %q, want a drain to end on an empty queue", schedule.Stopped)
	}
	if starts := len(harness.PullOrder()); starts != 1 {
		t.Fatalf("the item was started %d time(s), want a drain to try it once", starts)
	}
	if schedule.Watched || schedule.Polls != 0 {
		t.Fatalf("schedule = watched %v after %d poll(s), want a drain that waited for nothing", schedule.Watched, schedule.Polls)
	}
}

// The failure-storm brake: runs blocking one after another with nothing landing
// between them holds intake, and it stays held. What it places is the operator's
// own switch, so what an operator arriving at a stopped line finds is one thing
// to understand and one thing to lift.
func TestWatchingHoldsIntakeWhenRunsKeepBlocking(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-one", "yoyodyne-two", "yoyodyne-three", "yoyodyne-four")...)
	harness.BlockedRuns = 3
	harness.Run = func(h *testharness.ScheduleHarness, id string) (orchestrator.Outcome, error) {
		// A blocked run leaves the tracker with the item blocked, which is what
		// takes it out of the ready queue.
		h.Retire(id)
		return orchestrator.Outcome{WorkItemID: id, Status: runstate.StatusFailed, Blocked: true}, nil
	}
	sessions := &testharness.RecordedSessions{}
	harness.OnSleep = func(*testharness.ScheduleHarness, int) bool { return false }

	scheduler := orchestrator.Scheduler{Open: harness.Open, Watching: true, Sleep: harness.Sleep, Sessions: sessions}
	schedule, err := scheduler.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if schedule.Braked == nil {
		t.Fatalf("schedule = %#v, want the brake to have held intake", schedule)
	}
	if schedule.BlockedInARow < 3 {
		t.Fatalf("blocked in a row = %d, want the storm that tripped the brake counted", schedule.BlockedInARow)
	}
	// The fourth item is what says the line actually stopped: three runs blocked,
	// and the brake held intake before the queue got to it.
	if len(schedule.Started) != 3 {
		t.Fatalf("started = %d run(s), want the brake to have stopped the line at three: %s", len(schedule.Started), schedule.Render())
	}
	if _, held, _ := harness.Held(); !held {
		t.Fatal("intake is not held, want the brake to have placed the operator's own switch")
	}
	// The session says who stopped it and what caused it, in one sentence and
	// without naming the operator for a hold they did not place.
	reason := sessions.Said(runstate.WatchBraked)
	if !strings.Contains(reason, "the harness's own brake placed it after 3 run(s) blocked in a row") {
		t.Fatalf("braked reason = %q, want the brake named as the holder and the storm as the cause", reason)
	}
	if strings.Contains(reason, "the operator") {
		t.Fatalf("braked reason = %q, want a hold the brake placed never attributed to the operator", reason)
	}
}

// One item failing is not a storm. A run that blocks between runs that land
// leaves the count where it started, because what the brake is for is a broken
// machine rather than a broken item.
func TestWatchingDoesNotBrakeOnBlockedRunsThatAreNotConsecutive(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-one", "yoyodyne-two", "yoyodyne-three")...)
	harness.BlockedRuns = 2
	harness.Run = func(h *testharness.ScheduleHarness, id string) (orchestrator.Outcome, error) {
		h.Retire(id)
		if id == "yoyodyne-two" {
			return orchestrator.Outcome{WorkItemID: id, Status: runstate.StatusSucceeded, WorkItemClosed: true}, nil
		}
		return orchestrator.Outcome{WorkItemID: id, Status: runstate.StatusFailed, Blocked: true}, nil
	}
	harness.OnSleep = func(*testharness.ScheduleHarness, int) bool { return false }

	scheduler := orchestrator.Scheduler{Open: harness.Open, Watching: true, Sleep: harness.Sleep}
	schedule, err := scheduler.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if schedule.Braked != nil {
		t.Fatalf("schedule braked on %#v, want a run that landed to have cleared the count", schedule.Braked)
	}
	if len(schedule.Started) != 3 {
		t.Fatalf("started = %d run(s), want every item pulled: %s", len(schedule.Started), schedule.Render())
	}
}

// A session given a budget stops when the runs it started have spent it. Nothing
// in flight is interrupted for money: the spend is already made, and what
// stopping a run would lose is the work it bought.
func TestASessionStopsWhenItHasSpentItsBudget(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-one", "yoyodyne-two", "yoyodyne-three")...)
	harness.Prices["yoyodyne-one"] = 1.25
	harness.Prices["yoyodyne-two"] = 1.25
	harness.Run = func(h *testharness.ScheduleHarness, id string) (orchestrator.Outcome, error) {
		h.Close(id)
		return orchestrator.Outcome{RunID: "run-" + id, WorkItemID: id, Status: runstate.StatusSucceeded, WorkItemClosed: true}, nil
	}
	harness.OnSleep = func(*testharness.ScheduleHarness, int) bool { return false }

	scheduler := orchestrator.Scheduler{Open: harness.Open, Watching: true, Sleep: harness.Sleep, Budget: 2}
	schedule, err := scheduler.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if schedule.Stopped != orchestrator.ScheduleBudgetSpent {
		t.Fatalf("stopped = %q, want the session ended on its budget: %s", schedule.Stopped, schedule.Render())
	}
	if len(schedule.Started) != 2 {
		t.Fatalf("started = %d run(s), want the third left unstarted once the budget was spent", len(schedule.Started))
	}
	if schedule.SpentUSD != 2.5 || schedule.Budget != 2 {
		t.Fatalf("spent $%.2f of $%.2f, want what the two runs actually cost against what the session was given", schedule.SpentUSD, schedule.Budget)
	}
}

// A bounded session that cannot tell what it spent stops, rather than carrying
// on inside a bound it has lost the ability to hold. It is the difference
// between a budget and the appearance of one: an unpriceable run left running is
// a session spending against a number nothing is comparing anything to, and the
// operator would find that out from a schedule this session does not return
// until it is over.
func TestABoundedSessionStopsWhenItCannotTellWhatItSpent(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-one", "yoyodyne-two", "yoyodyne-three")...)
	harness.Run = func(h *testharness.ScheduleHarness, id string) (orchestrator.Outcome, error) {
		h.Close(id)
		// A run whose price is not among the recorded runs of its item is
		// evidence that went missing rather than a run that was free.
		return orchestrator.Outcome{RunID: "run-elsewhere", WorkItemID: id, Status: runstate.StatusSucceeded, WorkItemClosed: true}, nil
	}
	harness.Prices["yoyodyne-one"] = 1
	sessions := &testharness.RecordedSessions{}
	harness.OnSleep = func(*testharness.ScheduleHarness, int) bool { return false }

	scheduler := orchestrator.Scheduler{Open: harness.Open, Watching: true, Sleep: harness.Sleep, Sessions: sessions, Budget: 100}
	schedule, err := scheduler.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if schedule.Stopped != orchestrator.ScheduleSpendUnreadable {
		t.Fatalf("stopped = %q, want the session stopped rather than left unbounded: %s", schedule.Stopped, schedule.Render())
	}
	// The budget is nowhere near spent, so nothing but the unreadable evidence
	// could have stopped this, and it stopped before the queue was drained.
	if len(schedule.Started) != 1 {
		t.Fatalf("started = %d run(s), want the session to stop at the first run it could not price", len(schedule.Started))
	}
	if !strings.Contains(schedule.SpendProblem, "run-elsewhere") {
		t.Fatalf("spend problem = %q, want the unpriceable run named", schedule.SpendProblem)
	}
	// And it says so where somebody who is not at this terminal reads it, which
	// is the whole reason a session that stops has to stop loudly.
	said := sessions.Said(runstate.WatchStopped)
	if !strings.Contains(said, "budget") || !strings.Contains(said, "run-elsewhere") {
		t.Fatalf("recorded stop = %q, want the budget and the run it could not price both carried into it", said)
	}
}

// An unbounded pass is unaffected by the same evidence: nothing there was
// spending against a number, so the unpriceable run costs the report a sentence
// and the pass nothing at all.
func TestAnUnboundedPassReportsSpendItCouldNotReadAndCarriesOn(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-one", "yoyodyne-two")...)
	harness.Run = func(h *testharness.ScheduleHarness, id string) (orchestrator.Outcome, error) {
		h.Close(id)
		return orchestrator.Outcome{RunID: "run-elsewhere", WorkItemID: id, Status: runstate.StatusSucceeded, WorkItemClosed: true}, nil
	}

	schedule, err := orchestrator.Scheduler{Open: harness.Open}.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if len(schedule.Started) != 2 || schedule.Stopped != orchestrator.ScheduleDrained {
		t.Fatalf("schedule = %s, want every item run and the pass drained", schedule.Render())
	}
	if !strings.Contains(schedule.SpendProblem, "run-elsewhere") {
		t.Fatalf("spend problem = %q, want the unpriceable run named", schedule.SpendProblem)
	}
}

// A budget with nothing to measure it against is refused before anything is
// started. The operator asked for a bound; a pass that ran anyway would be
// reporting one it never had.
func TestASessionGivenABudgetIsRefusedWithNoWayToPriceItself(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-one")...)
	unpriced := func(ctx context.Context) (orchestrator.Pull, error) {
		pull, err := harness.Open(ctx)
		pull.Spend = nil
		return pull, err
	}

	schedule, err := (orchestrator.Scheduler{Open: unpriced, Budget: 20}).Schedule(context.Background())
	if err == nil || !strings.Contains(err.Error(), "price what it has spent") {
		t.Fatalf("Schedule() error = %v, want a budget nothing can measure refused", err)
	}
	if schedule.Stopped != orchestrator.ScheduleUnreadable {
		t.Fatalf("stopped = %q, want the unusable pull named", schedule.Stopped)
	}
	if len(schedule.Started) != 0 {
		t.Fatalf("started = %#v, want nothing run under a bound that was never held", schedule.Started)
	}
	// The same pull is fine unbounded: nothing there is spending against a
	// number, so nothing needs to price it.
	if _, err := (orchestrator.Scheduler{Open: unpriced}).Schedule(context.Background()); err != nil {
		t.Fatalf("Schedule() error = %v, want an unbounded pass unaffected", err)
	}
}

// The ordinary recovery a development manager makes: a run stops on a blocker,
// they release the item without editing anything else, and the session pulls it
// again. The blocker the harness wrote into the item's notes is what says the
// item is not the one this session already tried.
func TestWatchingPullsAnItemAgainAfterItsBlockerIsReleased(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-blocked")...)
	harness.BlockedRuns = 0
	harness.Run = func(h *testharness.ScheduleHarness, id string) (orchestrator.Outcome, error) {
		// What a blocked run does to the tracker: the item leaves the ready
		// queue, and the blocker is appended to its notes.
		h.Block(id, "the replay conflicted and was left for a person")
		return orchestrator.Outcome{RunID: "run-" + id, WorkItemID: id, Status: runstate.StatusFailed, Blocked: true}, nil
	}
	harness.OnSleep = func(h *testharness.ScheduleHarness, sleeps int) bool {
		if sleeps == 2 {
			// The development manager unblocks it and changes nothing else.
			h.Unblock("yoyodyne-blocked")
		}
		return sleeps < 4
	}

	scheduler := orchestrator.Scheduler{Open: harness.Open, Watching: true, Sleep: harness.Sleep}
	schedule, err := scheduler.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if starts := len(harness.PullOrder()); starts != 2 {
		t.Fatalf("the item was started %d time(s), want it pulled again once somebody released it: %v", starts, harness.PullOrder())
	}
	if len(schedule.Started) != 2 {
		t.Fatalf("started = %#v, want both attempts accounted for", schedule.Started)
	}
}

// A session nobody can read the state of still does its work, and says that
// nobody can read it. The alternative is a session that stops working because
// it could not be observed, which is the wrong way round.
func TestASessionThatCannotRecordItselfStillWorks(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-one")...)
	sessions := &testharness.RecordedSessions{Failure: errors.New("the watch log is not writable")}
	harness.OnSleep = func(*testharness.ScheduleHarness, int) bool { return false }

	scheduler := orchestrator.Scheduler{Open: harness.Open, Watching: true, Sleep: harness.Sleep, Sessions: sessions}
	schedule, err := scheduler.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if len(schedule.Started) != 1 {
		t.Fatalf("started = %#v, want the work done anyway", schedule.Started)
	}
	if !strings.Contains(schedule.SessionProblem, "the watch log is not writable") {
		t.Fatalf("session problem = %q, want the unwritable log reported", schedule.SessionProblem)
	}
}

// A watching pull with no interval is refused rather than read again as fast as
// the machine allows.
func TestWatchingRefusesAPullWithNoInterval(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-one")...)
	open := func(ctx context.Context) (orchestrator.Pull, error) {
		pull, err := harness.Open(ctx)
		pull.Poll = 0
		return pull, err
	}
	schedule, err := (orchestrator.Scheduler{Open: open, Watching: true, Sleep: harness.Sleep}).Schedule(context.Background())
	if err == nil {
		t.Fatal("Schedule() error = nil, want a watch with no interval refused")
	}
	if schedule.Stopped != orchestrator.ScheduleUnreadable {
		t.Fatalf("stopped = %q, want the unusable pull named", schedule.Stopped)
	}
	// The same pull drains perfectly well: a pass that never waits never reads
	// the interval.
	if _, err := (orchestrator.Scheduler{Open: open}).Schedule(context.Background()); err != nil {
		t.Fatalf("Schedule() error = %v, want a drain unaffected by an interval it never uses", err)
	}
}
