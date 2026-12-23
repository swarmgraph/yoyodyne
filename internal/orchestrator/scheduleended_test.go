package orchestrator

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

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
