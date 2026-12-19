package testharness

import (
	"context"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// Outstanding and Carry stand in for the two halves of a carry-out: the reading
// that costs no slot, and the firing that takes one. They are separate here for
// the reason they are separate in the interface — the pass has to know there is
// something to fire before it spends a slot on finding out.
func (h *ScheduleHarness) Outstanding() ([]orchestrator.CarryOutTask, error) {
	h.Mu.Lock()
	outstanding := h.OutstandingFunc
	h.Mu.Unlock()
	return outstanding(h)
}

func (h *ScheduleHarness) Carry(_ context.Context, task orchestrator.CarryOutTask) (orchestrator.CarriedOut, orchestrator.Outcome, error) {
	h.Mu.Lock()
	h.Carried = append(h.Carried, task)
	carry := h.CarryFunc
	h.Mu.Unlock()
	return carry(h, task)
}

// RecordUnattempted keeps what each pull said it passed over, and writes
// nothing: what the real one writes is exercised against the real record.
func (h *ScheduleHarness) RecordUnattempted(_ context.Context, _ time.Duration, passed map[string]string) ([]orchestrator.CarriedOut, error) {
	h.Mu.Lock()
	defer h.Mu.Unlock()
	copied := make(map[string]string, len(passed))
	for run, why := range passed {
		copied[run] = why
	}
	h.PassedOver = append(h.PassedOver, copied)
	// A pull never waits on a test that has stopped listening: the first
	// account is the one a test waits for, and a buffer of one holds it.
	select {
	case h.Unattempted <- struct{}{}:
	default:
	}
	return nil, nil
}

// HarnessPause is the operator's pause as the pull reads it, over the harness's
// own switch.
type HarnessPause struct{ H *ScheduleHarness }

func (p HarnessPause) Held() (runstate.OperatorHold, bool, error) {
	p.H.Mu.Lock()
	defer p.H.Mu.Unlock()
	if !p.H.Paused {
		return runstate.OperatorHold{}, false, nil
	}
	return runstate.OperatorHold{HeldAt: p.H.Now}, true, nil
}
