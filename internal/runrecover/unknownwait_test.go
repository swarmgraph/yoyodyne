package runrecover

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/followup"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/runinspect"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// A carry-out whose record on the run could not be read back is unknown, and
// leaves the wait step 4 of the stopped-runs design names: a follow-up owned by
// the development manager, keeping the stop on her list, whose check is the run
// read again. Nothing acts on the run while it is open; once the run reads again
// and the wait ends, the decision is carried out once.
func TestAnUnknownCarryOutLeavesTheDesignsWaitOnTheRun(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	state := stoppedRun(t, h.store)
	waits, err := runstate.NewFollowUpStore(h.root, product)
	if err != nil {
		t.Fatal(err)
	}
	runs := &faultyRuns{Store: h.store, failLoads: 1}
	recoverer := h.recoverer(runs)
	recoverer.Verify = runinspect.Inspector{Runs: h.store, Now: func() time.Time { return now }}.VerifyCarried
	recoverer.Waits = waits
	repair := &repairing{h: h, runID: state.RunID}
	carry := decided(state, runstate.RecoverRepair)

	first := recoverer.CarryOut(context.Background(), carry, repair.act)
	if first.Outcome != Unknown || first.Acted || repair.calls != 0 || !strings.Contains(first.Says, "follow-up") {
		t.Fatalf("CarryOut() with the record unreadable = %+v, want unknown, not acted, naming the wait it left", first)
	}
	kept, err := waits.List()
	if err != nil || len(kept) != 1 {
		t.Fatalf("follow-ups = %+v, %v; want the one wait", kept, err)
	}
	wait := kept[0]
	if wait.State != followup.StateOpen || wait.Check.Name != followup.CheckRunReloaded || wait.Check.Arguments[followup.ArgRun] != state.RunID ||
		wait.Owner != ownership.MoverDevelopmentManager || !wait.KeepsStopListed {
		t.Fatalf("wait = %+v; want an open run-reloaded follow-up on %s, owned by the development manager, keeping the stop listed", wait, state.RunID)
	}

	// The record reads again, but the wait is still open: nothing acts.
	second := recoverer.CarryOut(context.Background(), carry, repair.act)
	if second.Outcome != Unknown || second.Acted || repair.calls != 0 || !strings.Contains(second.Says, wait.ID) {
		t.Fatalf("CarryOut() while the wait is open = %+v, want unknown and not acted", second)
	}
	if again, _ := waits.List(); len(again) != 1 {
		t.Fatalf("follow-ups = %+v; a second unknown answer must not leave a second wait", again)
	}

	// The check the wait carries passes once the run reads, and with the wait
	// ended the decision is carried out once.
	finding := RunReloaded{Runs: h.store}.Evaluate(context.Background(), wait)
	if !finding.Passed || !strings.Contains(finding.Detail, "reads again") {
		t.Fatalf("RunReloaded = %+v, want it passed with what the run holds", finding)
	}
	if _, err := waits.Pass(wait.ID, now, finding.Detail); err != nil {
		t.Fatal(err)
	}
	third := recoverer.CarryOut(context.Background(), carry, repair.act)
	if third.Outcome != Applied || !third.Acted || repair.calls != 1 {
		t.Fatalf("CarryOut() after the wait ended = %+v (acts %d), want it carried out once", third, repair.calls)
	}
}

// The check fails while the run's record still does not read.
func TestRunReloadedDoesNotPassWhileTheRunDoesNotRead(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	state := stoppedRun(t, h.store)
	finding := RunReloaded{Runs: &faultyRuns{Store: h.store, failLoads: 1}}.Evaluate(context.Background(),
		followup.FollowUp{Check: followup.Check{Name: followup.CheckRunReloaded, Arguments: map[string]string{followup.ArgRun: state.RunID}}})
	if finding.Passed || !strings.Contains(finding.Detail, "does not read") {
		t.Fatalf("RunReloaded = %+v, want not passed", finding)
	}
}
