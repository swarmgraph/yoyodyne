package mergequeuetests

// A change handed back for a conflict holds the files it changes, and its
// attempt to be brought up to date starts once it holds them, through a real
// run, a real queue and a real run store; it is brought up to date from the
// target as it stands, or rejoins the queue where it merges again.

import (
	"context"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/testharness"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// owedRuns is a run store with changes owed the next free slots.
type owedRuns struct {
	orchestrator.ScheduleRuns
	owed func() int
}

func (r owedRuns) ConflictSlotsAsked(time.Time) ([]runstate.State, error) {
	return make([]runstate.State, r.owed()), nil
}

func TestAFreeSlotIsLeftForAReturnedChangeAheadOfFreshWork(t *testing.T) {
	t.Parallel()

	schedule := func(owed int) orchestrator.Schedule {
		harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-one", "yoyodyne-two")...)
		harness.Capacity = 2
		pass, err := orchestrator.Scheduler{Limit: 2, Open: func(ctx context.Context) (orchestrator.Pull, error) {
			pull, err := harness.Open(ctx)
			pull.Runs = owedRuns{ScheduleRuns: pull.Runs, owed: func() int { return owed }}
			return pull, err
		}}.Schedule(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return pass
	}
	if pass := schedule(2); len(pass.Started) != 0 {
		t.Fatalf("started %d items, want both slots left for the returned changes", len(pass.Started))
	}
	if pass := schedule(0); len(pass.Started) != 2 {
		t.Fatalf("started %d items with nothing owed, want both", len(pass.Started))
	}
}
