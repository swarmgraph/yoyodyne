package scheduletests

// Readings of the harness that fail, and a session redeploying itself. Split
// from schedule_test.go to keep each file within what a reviewer is shown of a
// new file.

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/testharness"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// --- readings of the harness that fail ------------------------------------------

// contendedStore is the reading that ended a session on 2026-09-01: the tracker
// refusing a listing while something else was writing to the same store, which
// succeeded again minutes later.
const contendedStore = "bd list failed with status cancelled and exit code -1"

// The observed sequence, replayed: one tracker reading fails and the next one
// succeeds. The session used to exit on the first of those and leave the queue
// to an external job; it now waits, reads again, pulls the work, and says that
// it did.
func TestWatchingReadsTheHarnessAgainAfterAReadingThatFails(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-one")...)
	sessions := &testharness.RecordedSessions{}
	harness.FailList = func(_ *testharness.ScheduleHarness, lists int) error {
		if lists == 1 {
			return errors.New(contendedStore)
		}
		return nil
	}
	// The first wait is the retry and the session carries on; the second is the
	// drained queue after the item ran, which is where the operator stops it.
	harness.OnSleep = func(_ *testharness.ScheduleHarness, sleeps int) bool { return sleeps < 2 }

	scheduler := orchestrator.Scheduler{Open: harness.Open, Watching: true, Sleep: harness.Sleep, Sessions: sessions, Now: harness.Clock}
	schedule, err := scheduler.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v, want a contended reading ridden through", err)
	}
	if schedule.Stopped != orchestrator.ScheduleCancelled {
		t.Fatalf("stopped = %q, want the session ended by its operator rather than by one failed reading", schedule.Stopped)
	}
	if len(schedule.Started) != 1 || schedule.Started[0].WorkItemID != "yoyodyne-one" {
		t.Fatalf("started = %#v, want the work pulled at the reading that succeeded", schedule.Started)
	}
	if schedule.ReadsRetried != 1 || !strings.Contains(schedule.ReadProblem, contendedStore) {
		t.Fatalf("schedule = %d retried, problem %q, want the one failed reading counted and named", schedule.ReadsRetried, schedule.ReadProblem)
	}
	if rendered := schedule.Render(); !strings.Contains(rendered, "1 reading(s) of the harness failed and were made again") {
		t.Fatalf("rendered = %q, want the reading it rode through reported", rendered)
	}
	// The session says it while it is happening, not only in the report it
	// returns when it is over: a session nobody is sitting at is read from the
	// watch log or not at all.
	if said := sessions.Said(runstate.WatchIdle); !strings.Contains(said, contendedStore) || !strings.Contains(said, "read again") {
		t.Fatalf("the session said %q while it retried, want the failed reading and that it is being made again", said)
	}
	// And it says so as a reading that failed rather than as a queue it read and
	// found nothing in. Nothing anybody admits reaches a store that will not
	// answer, so this is the mark that keeps the message off the admission clause.
	idle, recorded := sessions.Entered(runstate.WatchIdle)
	if !recorded || !idle.Unreadable {
		t.Fatalf("idle transition = %#v, want the poll marked as a reading that failed", idle)
	}
}

// A reading that fails while this session has a run of its own going. The line
// is moving and the store is not answering, and both have to be said: the runs
// are what stop it reading as a stopped machine, and the failed reading is what
// stops it reading as a queue somebody has to admit work to.
func TestAReadingThatFailsBesideARunSaysBothRatherThanNeither(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-held")...)
	harness.Capacity = 2
	sessions := &testharness.RecordedSessions{}
	// The run is held open across the pull whose reading fails, so the session
	// genuinely has one going when it records the outage.
	holding := make(chan struct{})
	harness.Run = func(h *testharness.ScheduleHarness, id string) (orchestrator.Outcome, error) {
		<-holding
		return h.Complete(id), nil
	}
	// Which pull is being made, so the reading that fails is the one after the
	// run started rather than a listing counted by hand.
	pulls := 0
	harness.OnPull = func(_ *testharness.ScheduleHarness, made int) { pulls = made }
	harness.FailList = func(*testharness.ScheduleHarness, int) error {
		if pulls == 1 {
			return errors.New(contendedStore)
		}
		return nil
	}
	harness.OnSleep = func(_ *testharness.ScheduleHarness, sleeps int) bool {
		if sleeps == 1 {
			close(holding)
		}
		return sleeps < 3
	}

	scheduler := orchestrator.Scheduler{Open: harness.Open, Watching: true, Sleep: harness.Sleep, Sessions: sessions, Now: harness.Clock}
	if _, err := scheduler.Schedule(context.Background()); err != nil {
		t.Fatalf("Schedule() error = %v, want a contended reading ridden through", err)
	}
	idle, recorded := sessions.Entered(runstate.WatchIdle)
	if !recorded {
		t.Fatal("no idle transition was recorded while the reading failed")
	}
	if !strings.Contains(idle.Reason, "1 run in flight") || !strings.Contains(idle.Reason, contendedStore) {
		t.Fatalf("idle reason = %q, want the run it had going and the reading that failed", idle.Reason)
	}
	if idle.Running != 1 || !idle.Unreadable {
		t.Fatalf("idle transition = %#v, want %d run(s) and the reading marked as failed", idle, 1)
	}
}

// A store that stays unreadable is not contention, and the session stops on it —
// saying how long it went on failing, which is the whole of what tells an
// operator which of the two they are looking at.
func TestWatchingStopsOnceTheHarnessGoesOnBeingUnreadable(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-one")...)
	sessions := &testharness.RecordedSessions{}
	harness.FailList = func(*testharness.ScheduleHarness, int) error { return errors.New(contendedStore) }
	// The operator never stops this one: what ends it is the window, and a session
	// that did not have one would back off here forever.
	harness.OnSleep = func(_ *testharness.ScheduleHarness, sleeps int) bool { return sleeps < 100 }

	scheduler := orchestrator.Scheduler{Open: harness.Open, Watching: true, Sleep: harness.Sleep, Sessions: sessions, Now: harness.Clock}
	schedule, err := scheduler.Schedule(context.Background())
	if err == nil || !strings.Contains(err.Error(), contendedStore) {
		t.Fatalf("Schedule() error = %v, want the store that would not be read reported", err)
	}
	if schedule.Stopped != orchestrator.ScheduleUnreadable {
		t.Fatalf("stopped = %q, want the unreadable harness named", schedule.Stopped)
	}
	if !strings.Contains(err.Error(), "5m0s") {
		t.Fatalf("Schedule() error = %v, want it to say how long the session tried", err)
	}
	if schedule.ReadsRetried < 2 {
		t.Fatalf("retried = %d, want a session that tried again rather than stopping on the first reading", schedule.ReadsRetried)
	}
	if len(schedule.Started) != 0 {
		t.Fatalf("started = %#v, want nothing pulled from a queue that was never read", schedule.Started)
	}
	// The duration travels with the stop into the log, because the reader who has
	// to tell a broken store from one bad minute is not at this terminal.
	if said := sessions.Said(runstate.WatchStopped); !strings.Contains(said, "5m0s") {
		t.Fatalf("the session stopped saying %q, want how long it tried", said)
	}
	if !strings.Contains(schedule.ReadFailure, "5m0s") {
		t.Fatalf("read failure = %q, want the reading the session stopped on carried apart from the ones it rode through", schedule.ReadFailure)
	}
}

// A session stops as unreadable for a second reason — a pull that assembles and
// is unusable — and what it says about that stop is about that stop. A contended
// reading it rode through earlier is a different fact about a different moment,
// and reporting it as why the session ended would put a store outage in front of
// an operator whose capacity is misconfigured.
func TestAReadingRiddenThroughIsNotWhyASessionStoppedForSomethingElse(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-one")...)
	sessions := &testharness.RecordedSessions{}
	harness.FailList = func(_ *testharness.ScheduleHarness, lists int) error {
		if lists == 1 {
			return errors.New(contendedStore)
		}
		return nil
	}
	// The configuration is edited to something no pass can be made from between
	// the reading that failed and the one that would have succeeded.
	harness.OnPull = func(h *testharness.ScheduleHarness, pulls int) {
		if pulls == 1 {
			h.Mu.Lock()
			h.Capacity = 0
			h.Mu.Unlock()
		}
	}
	harness.OnSleep = func(_ *testharness.ScheduleHarness, sleeps int) bool { return sleeps < 100 }

	scheduler := orchestrator.Scheduler{Open: harness.Open, Watching: true, Sleep: harness.Sleep, Sessions: sessions, Now: harness.Clock}
	schedule, err := scheduler.Schedule(context.Background())
	if err == nil || !strings.Contains(err.Error(), "developer capacity is 0") {
		t.Fatalf("Schedule() error = %v, want the unusable pull reported", err)
	}
	if schedule.Stopped != orchestrator.ScheduleUnreadable || schedule.ReadFailure != "" {
		t.Fatalf("schedule = stopped %q on read failure %q, want a stop that was not a reading that failed", schedule.Stopped, schedule.ReadFailure)
	}
	if schedule.ReadsRetried != 1 || !strings.Contains(schedule.ReadProblem, contendedStore) {
		t.Fatalf("schedule = %d retried, problem %q, want the earlier reading still accounted for", schedule.ReadsRetried, schedule.ReadProblem)
	}
	// The line the session ends on is the whole of what a reader away from this
	// terminal gets, so a contended reading from before must not be in it.
	if said := sessions.Said(runstate.WatchStopped); said != orchestrator.ScheduleUnreadable {
		t.Fatalf("the session stopped saying %q, want %q and nothing about a reading it rode through", said, orchestrator.ScheduleUnreadable)
	}
	if rendered := schedule.Render(); !strings.Contains(rendered, "the last of them: ") || !strings.Contains(rendered, contendedStore) {
		t.Fatalf("rendered = %q, want the reading it rode through still named", rendered)
	}
}

// A drain does not wait any of that out. It is a command somebody is waiting on
// the return of, and one that slept through an outage would be one that hung.
func TestADrainStopsOnTheFirstReadingThatFails(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-one")...)
	harness.FailList = func(*testharness.ScheduleHarness, int) error { return errors.New(contendedStore) }

	schedule, err := (orchestrator.Scheduler{Open: harness.Open, Sleep: harness.Sleep, Now: harness.Clock}).Schedule(context.Background())
	if err == nil || !strings.Contains(err.Error(), contendedStore) {
		t.Fatalf("Schedule() error = %v, want the failed reading reported at once", err)
	}
	if schedule.Stopped != orchestrator.ScheduleUnreadable || schedule.ReadsRetried != 0 {
		t.Fatalf("schedule = stopped %q after %d retried reading(s), want a drain that did not wait", schedule.Stopped, schedule.ReadsRetried)
	}
	if harness.Sleeps != 0 {
		t.Fatalf("the drain waited %d time(s), want none", harness.Sleeps)
	}
}

// --- redeploying ---------------------------------------------------------------

// The whole of what a session redeploying itself is: a build lands over the one
// it is executing, and it stops choosing and stops, so the caller can restart it
// into what was deployed. The item still queued proves it stopped choosing
// rather than merely finishing.
func TestAWatchingSessionStopsToTakeUpTheBuildDeployedOverIt(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-one", "yoyodyne-two")...)
	sessions := &testharness.RecordedSessions{}
	deployment := &testharness.DeployedOver{}
	// The build lands while the first item is running, which is the ordinary case:
	// nobody deploys into an idle machine on purpose.
	harness.Run = func(h *testharness.ScheduleHarness, id string) (orchestrator.Outcome, error) {
		deployment.Deploy()
		return h.Complete(id), nil
	}

	scheduler := orchestrator.Scheduler{Open: harness.Open, Watching: true, Sleep: harness.Sleep, Sessions: sessions, Deployment: deployment}
	schedule, err := scheduler.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if !schedule.Redeploying() || schedule.Stopped != orchestrator.ScheduleRedeployed {
		t.Fatalf("stopped = %q, want the session stopped to be restarted into what was deployed", schedule.Stopped)
	}
	if len(schedule.Started) != 1 || schedule.Started[0].WorkItemID != "yoyodyne-one" {
		t.Fatalf("started = %#v, want the session to have claimed nothing after the deploy landed", schedule.Started)
	}
	// Nothing waited: a session with a build to take up does not spend a poll
	// interval first, because every interval it waits is an interval the machine
	// dispatches from the build somebody replaced.
	if schedule.Polls != 0 {
		t.Fatalf("polls = %d, want a session that stopped rather than waited", schedule.Polls)
	}
	if reason := sessions.Said(runstate.WatchStopped); !strings.Contains(reason, "restarting into it") {
		t.Fatalf("stopped reason = %q, want the restart said where somebody who is not at the terminal reads it", reason)
	}
	// And the stop is marked as a restart rather than left to read as an ending.
	// Every surface takes whose move follows from that mark: a session that ended
	// is waiting on somebody to start another, and this one is waiting on nothing,
	// which is the whole difference between ending the operator's chore and
	// reproducing it once per deploy.
	if !sessions.Restarted() {
		t.Fatal("the session recorded its stop as an ending, which tells every reader to start a session that is already coming back")
	}
}
