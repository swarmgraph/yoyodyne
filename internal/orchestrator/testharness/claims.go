package testharness

import (
	"context"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// Recorded is every run this harness holds, in flight or finished.
func (h *ScheduleHarness) Recorded() ([]runstate.State, error) {
	h.Mu.Lock()
	defer h.Mu.Unlock()
	states := make([]runstate.State, 0, len(h.InFlight)+len(h.Finished))
	for _, state := range h.InFlight {
		states = append(states, state)
	}
	return append(states, h.Finished...), nil
}

// AdoptRun hands over a run the way the store does, with the nil lease a released
// one is.
func (h *ScheduleHarness) AdoptRun(_ context.Context, runID string) (runstate.State, *runstate.Lease, error) {
	h.Mu.Lock()
	defer h.Mu.Unlock()
	for _, state := range h.InFlight {
		if state.RunID == runID {
			return state, nil, nil
		}
	}
	return runstate.State{}, nil, runstate.ErrRunHeld
}

// Save records a run's ending. A terminal record leaves the in-flight set, which
// is the whole of what frees the developer slot it was filling.
func (h *ScheduleHarness) Save(state runstate.State) error {
	h.Mu.Lock()
	defer h.Mu.Unlock()
	if state.Status.Terminal() {
		delete(h.InFlight, state.WorkItemID)
		h.Finished = append(h.Finished, state)
		return nil
	}
	h.InFlight[state.WorkItemID] = state
	return nil
}

type FixedClock struct{ At time.Time }

func (c FixedClock) Now() time.Time { return c.At }
