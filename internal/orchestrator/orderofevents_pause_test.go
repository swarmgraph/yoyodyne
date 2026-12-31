package orchestrator

// The operator's pause coming on between a run's reading of it and the start of
// the call that reading was for, as it joins the order-of-events suite
// (internal/runstate's orderofevents_test.go). One store over the state folder
// is the run's and another places and lifts the pause, and each start of a
// developer or reviewer session is the outside act counted.

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// pauseAtReading places the pause as the run makes its reading numbered at, so
// the readings before it found none.
type pauseAtReading struct {
	mu     sync.Mutex
	run    *runstate.OperatorHoldStore
	other  *runstate.OperatorHoldStore
	at     int
	reads  int
	placed bool
}

func (h *pauseAtReading) Held() (runstate.OperatorHold, bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.reads++
	if h.reads == h.at {
		if _, err := h.other.Hold(baseTime); err != nil {
			return runstate.OperatorHold{}, false, err
		}
		h.placed = true
	}
	return h.run.Held()
}

// askingBackend asks the budget as its session is about to start, as a provider
// adapter does, and counts only the sessions that started.
type askingBackend struct{ *orchestratortest.Backend }

func (b askingBackend) Run(ctx context.Context, request backend.RunRequest) (backend.RunResult, error) {
	if refused := execution.SpendRefused(request.AskBudget(request.AccountAlias), request.AccountAlias); refused != nil {
		return backend.RunResult{LastEvent: request.LastSequence}, refused
	}
	return b.Backend.Run(ctx, request)
}

// Whichever of the run's readings the pause comes on at, the run waits for it to
// lift and then finishes, having started one developer session and one review.
func TestOrderAPauseBetweenTheRunsReadingAndTheCallMakesTheRunWait(t *testing.T) {
	t.Parallel()
	drive := func(t *testing.T, at int) int {
		fixture := newBaselineFixture(t, baselineItem())
		root := t.TempDir()
		open := func() *runstate.OperatorHoldStore {
			store, err := runstate.NewOperatorHoldStore(root)
			if err != nil {
				t.Fatal(err)
			}
			return store
		}
		holds := &pauseAtReading{run: open(), other: open(), at: at}
		provider := askingBackend{orchestratortest.RoleBackend(baselineImplements, approveVerdict)}
		lift := func() {
			if _, _, err := holds.other.Release(); err != nil {
				t.Errorf("Release() error = %v", err)
			}
		}
		clock := &pausingClock{now: baseTime, onSleep: lift}
		pipeline := waiting(fixture.automatic(t, provider, []string{"test -f feature.txt"}), clock, 6*time.Hour, time.Minute)
		pipeline.Holds = holds
		outcome := fixture.invoke(t, "run", pipeline)
		if outcome.RunID == "" {
			// The pause was found before the item was claimed, so nothing started.
			if started := len(provider.RequestsForRole(domain.RoleDeveloper)); started != 0 {
				t.Fatalf("%d developer sessions started with no run", started)
			}
			lift()
			outcome = fixture.invoke(t, "again", pipeline)
		}
		if err := fixture.steps[len(fixture.steps)-1].err; err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		state, err := fixture.store.Load(outcome.RunID)
		if err != nil || state.Status != runstate.StatusSucceeded {
			t.Fatalf("the run ended as %q, %v; want it finished once the pause lifted", state.Status, err)
		}
		if developer, reviewer := len(provider.RequestsForRole(domain.RoleDeveloper)), len(provider.RequestsForRole(domain.RoleReviewer)); developer != 1 || reviewer != 1 {
			t.Fatalf("started %d developer and %d reviewer sessions, want one of each", developer, reviewer)
		}
		if at > 0 && !holds.placed {
			t.Fatalf("the run made fewer than %d readings", at)
		}
		return holds.reads
	}
	readings := drive(t, 0)
	if readings < 6 {
		t.Fatalf("the run read the pause %d times; want it read before each session and again as each starts", readings)
	}
	for at := 1; at <= readings; at++ {
		t.Run(fmt.Sprintf("reading %d", at), func(t *testing.T) {
			t.Parallel()
			drive(t, at)
		})
	}
}
