package orchestrator

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

// Every run the session started tells Ended when it ends, which is what makes the
// status picture the scheduler keeps between pulls be built again (cli's
// keptstanding.go). A session that stopped telling it would read epic events
// from a picture older than the run that changed them.
func TestEveryRunTheSessionStartedTellsEndedWhenItEnds(t *testing.T) {
	t.Parallel()

	harness := newScheduleHarness(readyItems("yoyodyne-one", "yoyodyne-two", "yoyodyne-three")...)
	harness.capacity = 1
	var ended atomic.Int64
	schedule, err := Scheduler{Open: harness.open, Ended: func() { ended.Add(1) }}.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if len(schedule.Started) != 3 {
		t.Fatalf("started = %d, want every item run: %s", len(schedule.Started), schedule.Render())
	}
	if got := ended.Load(); got != 3 {
		t.Fatalf("Ended was told %d times, want once for each of the 3 runs that ended", got)
	}
}

// A recurring pass, and a turn taken beside the pull, tell Ended when they are
// collected, for the same reason a run does.
func TestEveryPassTheSessionTookTellsEndedWhenItIsCollected(t *testing.T) {
	t.Parallel()

	var ended atomic.Int64
	scheduler := Scheduler{Ended: func() { ended.Add(1) }}
	firings := newRecurringFirings(context.Background())
	now := func() time.Time { return time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC) }
	firings.launch(StartedFiring{Task: "lead-sweep", Conversation: "lead"}, now)
	firings.launchTurn(StartedFiring{Task: epicChecksTask, Conversation: epicChecksTask},
		func(context.Context) func(*Schedule) { return nil }, now)
	var schedule Schedule
	scheduler.collectFirings(&schedule, firings, &recurringWatch{}, true)
	if got := ended.Load(); got != 2 {
		t.Fatalf("Ended was told %d times, want once for the pass and once for the turn beside it", got)
	}
}
