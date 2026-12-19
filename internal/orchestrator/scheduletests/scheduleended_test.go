package scheduletests

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/testharness"
)

// Every run the session started tells Ended when it ends, which is what makes the
// status picture the scheduler keeps between pulls be built again (cli's
// keptstanding.go). A session that stopped telling it would read epic events
// from a picture older than the run that changed them.
func TestEveryRunTheSessionStartedTellsEndedWhenItEnds(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-one", "yoyodyne-two", "yoyodyne-three")...)
	harness.Capacity = 1
	var ended atomic.Int64
	schedule, err := orchestrator.Scheduler{Open: harness.Open, Ended: func() { ended.Add(1) }}.Schedule(context.Background())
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
