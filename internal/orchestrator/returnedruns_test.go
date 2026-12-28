package orchestrator

import (
	"context"
	"fmt"
	"slices"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// checksByItem is GitHub as a pull reads it for the runs waiting on its checks:
// nothing has passed until the test says so, and the run of the item still
// named here is never decided.
type checksByItem struct {
	passed  *atomic.Bool
	running string
}

func (g checksByItem) Decided(_ context.Context, state runstate.State) (bool, string, error) {
	if !g.passed.Load() || state.WorkItemID == g.running {
		return false, "the required checks are still running", nil
	}
	return true, ciAllPassed, nil
}

// Every look here fills a developer slot, so the session never waits between
// two of them, while four runs it started wait on GitHub's checks. All four are
// taken off its count at the look after they hand back. The look after three of
// them pass takes those three up into the three free slots, ahead of ready
// fresh work, and leaves the fourth, whose checks are still running, where it
// is. A run still working is never taken back.
//
// The test runs in a bubble so that each look can wait until every run that is
// going to hand back is handing back, with nothing left to timing.
func TestRunsWhoseChecksPassedAreTakenUpBeforeFreshWorkWhenEveryLookFillsASlot(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		passing := []string{"passes-1", "passes-2", "passes-3"}
		const undecided = "still-checking"
		parking := append(slices.Clone(passing), undecided)
		early := []string{"early-1", "early-2"}
		late := []string{"late-1", "late-2", "late-3"}

		harness := newScheduleHarness(readyItems(slices.Concat(parking, early, late)...)...)
		harness.capacity = 5
		harness.poll = time.Minute
		for _, id := range slices.Concat(early, late) {
			delete(harness.ReadyItems, id)
		}
		runs := parkedRuns{scheduleHarness: harness, parked: map[string]runstate.State{}}
		forge := checksByItem{passed: &atomic.Bool{}, running: undecided}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		// secondLook lets the four hand back only once the second look is under
		// way, past the point where it collects what has been handed back.
		secondLook := make(chan struct{})

		// The first start of each of the four pushes its change and hands back
		// waiting; every other start works until the session ends.
		harness.hostedRun = func(ctx context.Context, h *scheduleHarness, id string) (Outcome, error) {
			h.mu.Lock()
			_, continued := runs.parked[id]
			if continued || !slices.Contains(parking, id) {
				delete(runs.parked, id)
				h.mu.Unlock()
				<-ctx.Done()
				return Outcome{WorkItemID: id}, ctx.Err()
			}
			delete(h.ReadyItems, id)
			waiting := h.inFlight[id]
			waiting.WorktreePath, waiting.Branch, waiting.BaseCommit = "/worktrees/"+id, "yoyodyne/"+id, "base"
			waiting.CIWait = &runstate.CIWait{Commit: "c0ffee", Branch: waiting.Branch, PushedAt: h.now, Required: []string{"test", "race"}}
			runs.parked[id] = waiting
			h.mu.Unlock()
			<-secondLook
			return Outcome{WorkItemID: id, RunID: waiting.RunID, Status: runstate.StatusRunning, Paused: true, PausedByCIWait: waiting.CIWait}, nil
		}

		// collected is how many endings the session has taken in, as each
		// look opens its pull, after its top has run.
		var collected atomic.Int64
		var collectedAt []int64
		var orderAt [][]string
		harness.onPull = func(h *scheduleHarness, pulls int) {
			if pulls == 1 {
				close(secondLook)
			}
			synctest.Wait()
			collectedAt = append(collectedAt, collected.Load())
			orderAt = append(orderAt, h.pullOrder())
			h.mu.Lock()
			defer h.mu.Unlock()
			switch pulls {
			case 0:
			case 1, 2:
				h.ReadyItems[early[pulls-1]] = true
			case 3:
				forge.passed.Store(true)
				for _, id := range late {
					h.ReadyItems[id] = true
				}
			default:
				cancel()
			}
		}
		open := func(ctx context.Context) (Pull, error) {
			pull, err := harness.open(ctx)
			pull.Runs, pull.CIWaits, pull.Continuations = runs, forge, waitingContinuations{}
			return pull, err
		}
		_, _ = Scheduler{
			Open: open, Watching: true, Sleep: harness.sleep, Now: harness.clock, Sessions: &recordedSessions{},
			Ended: func() { collected.Add(1) },
		}.Schedule(ctx)

		if len(orderAt) < 5 || harness.sleeps != 0 {
			t.Fatalf("made %d looks and slept %d times, want five looks with no wait between them; started %v", len(orderAt), harness.sleeps, harness.pullOrder())
		}
		// The four hand back during the second look, and are taken in together at
		// the top of the third. Nothing else has handed back.
		if got, want := fmt.Sprint(collectedAt[:5]), "[0 0 4 4 4]"; got != want {
			t.Fatalf("endings taken in by the start of each look = %s, want %s", got, want)
		}
		if got := orderAt[3][len(parking):]; !slices.Equal(got, early) {
			t.Fatalf("started %v while the checks ran, want only the fresh work %v and no waiting run taken up early", got, early)
		}
		took := slices.Clone(orderAt[4][len(parking)+len(early):])
		slices.Sort(took)
		if !slices.Equal(took, passing) {
			t.Fatalf("the look after the checks passed started %v, want exactly %v, ahead of the ready fresh work and without %s", took, passing, undecided)
		}
	})
}
