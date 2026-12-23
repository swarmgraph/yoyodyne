package runrecover

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runinspect"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// carrier is the recovery tool as the work session carries decisions through
// it, its checks run.verify's own.
func (h *harness) carrier() Recoverer {
	recoverer := h.recoverer(h.store)
	recoverer.Verify = runinspect.Inspector{Runs: h.store, Now: func() time.Time { return now }}.VerifyCarried
	return recoverer
}

func decided(state runstate.State, action runstate.RecoveryAction) Carry {
	return Carry{Run: state.RunID, Action: action, DecidedAt: now.Add(-30 * time.Minute), Attempts: 2, Reason: "the failing check is the change's own"}
}

// repairing is a repair act that re-enters the run as the repair loop does,
// adding a repair to the run's record, and counts how often it was called. It
// also records what the run's record said of the carry-out when it was called.
type repairing struct {
	h      *harness
	runID  string
	calls  int
	before runstate.RecoveryOutcome
}

func (r *repairing) act(ctx context.Context) Acted {
	r.calls++
	state, lease, err := r.h.store.AdoptRun(ctx, r.runID)
	if err != nil {
		r.h.t.Fatalf("the repair's AdoptRun() error = %v", err)
	}
	defer lease.Release()
	for _, request := range state.RecoveryRequests {
		if request.Carried {
			r.before = request.Outcome
		}
	}
	state.RepairContinuations = append(state.RepairContinuations, runstate.RepairContinuation{GrantedAttempts: 2, Reason: "repair decided", ContinuedAt: now})
	if err := r.h.store.Save(state); err != nil {
		r.h.t.Fatalf("the repair's Save() error = %v", err)
	}
	return Acted{Taken: true, Granted: 2, Says: "re-entered the repair loop"}
}

// The same decision carried twice acts once: the second is answered from the
// run's record, and the record kept the carry-out as recorded before the act and
// applied after it.
func TestARepeatedCarryOutActsOnce(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	state := stoppedRun(t, h.store)
	repair := &repairing{h: h, runID: state.RunID}
	carry := decided(state, runstate.RecoverRepair)

	first := h.carrier().CarryOut(context.Background(), carry, repair.act)
	if first.Outcome != Applied || first.Repeat || !first.Acted {
		t.Fatalf("first CarryOut() = %+v, want applied and acted", first)
	}
	second := h.carrier().CarryOut(context.Background(), carry, repair.act)
	if second.Outcome != Applied || !second.Repeat || second.Acted {
		t.Fatalf("second CarryOut() = %+v, want the recorded answer without acting", second)
	}
	if repair.calls != 1 {
		t.Fatalf("the repair was taken %d times, want once", repair.calls)
	}
	if repair.before != runstate.RecoveryCarrying {
		t.Fatalf("the run's record said %q of the carry-out when the act was taken, want it recorded as carrying before the act", repair.before)
	}
	entry, found := h.read(state.RunID).RecoveryRequest(carry.RequestID())
	if !found || entry.Outcome != runstate.RecoveryApplied || !entry.Carried || entry.SettledAt == nil || !strings.Contains(entry.Result, "re-entered") {
		t.Fatalf("recorded carry-out = %+v (found %v), want applied after the act with its result", entry, found)
	}
	if entry.By != domain.RoleDevelopmentManager {
		t.Fatalf("recorded by %q, want the development manager, whose decision it is", entry.By)
	}
}

// A repair that applied is checked with run.verify's repair started.
func TestACarriedRepairIsCheckedAfterItApplies(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	state := stoppedRun(t, h.store)
	repair := &repairing{h: h, runID: state.RunID}

	result := h.carrier().CarryOut(context.Background(), decided(state, runstate.RecoverRepair), repair.act)
	if result.Outcome != Applied || result.Verification == nil {
		t.Fatalf("CarryOut() = %+v, want applied and checked", result)
	}
	if result.Verify != runinspect.ExpectRepairStarted || result.Verification.Verdict != runinspect.Met {
		t.Fatalf("checked %q = %+v, want repair started met", result.Verify, result.Verification)
	}

	// An act that says it repaired and left no repair on the record is not met.
	other := stoppedRun(t, h.store)
	claimed := func(context.Context) Acted { return Acted{Taken: true, Says: "said so"} }
	unchecked := h.carrier().CarryOut(context.Background(), decided(other, runstate.RecoverRepair), claimed)
	if unchecked.Verification == nil || unchecked.Verification.Verdict != runinspect.NotMet || !strings.Contains(unchecked.Says, "not met") {
		t.Fatalf("CarryOut() of a repair that left nothing = %+v, want run.verify to answer not met", unchecked)
	}
}

// A re-run that applied is checked with run.verify's rerun holds the item,
// read from the fresh run's own record.
func TestACarriedRerunIsCheckedAfterItApplies(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	state := stoppedRun(t, h.store)
	rerun := func(ctx context.Context) Acted {
		fresh, err := runstate.NewRunID()
		if err != nil {
			t.Fatalf("NewRunID() error = %v", err)
		}
		started := now
		if err := h.store.Create(runstate.State{
			SchemaVersion: runstate.StateSchemaVersion, RunID: fresh, ProductID: product, RepositoryID: "yoyodyne",
			WorkItemID: state.WorkItemID, Backend: domain.BackendClaudeCode, Status: runstate.StatusRunning, Phase: runstate.PhaseDeveloping,
			StartedAt: started, UpdatedAt: started, TargetBranch: "main",
		}); err != nil {
			t.Fatalf("Create() of the fresh run error = %v", err)
		}
		return Acted{Taken: true, FreshRun: fresh, Says: "started a fresh run"}
	}

	result := h.carrier().CarryOut(context.Background(), decided(state, runstate.RecoverRerun), rerun)
	if result.Outcome != Applied || result.Verification == nil {
		t.Fatalf("CarryOut() = %+v, want applied and checked", result)
	}
	if result.Verify != runinspect.ExpectRerunHoldsItem || result.Verification.Verdict != runinspect.Met {
		t.Fatalf("checked %q = %+v, want rerun holds the item met", result.Verify, result.Verification)
	}
}

// A decision on a run whose worker is live, or may be, is not acted on beside
// it, and nothing is recorded on the run.
func TestACarryOutIsNotTakenBesideALiveWorker(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	state := stoppedRun(t, h.store)
	_, lease, err := h.store.AdoptRun(context.Background(), state.RunID)
	if err != nil {
		t.Fatalf("AdoptRun() error = %v", err)
	}
	called := false
	act := func(context.Context) Acted { called = true; return Acted{Taken: true} }

	result := h.carrier().CarryOut(context.Background(), decided(state, runstate.RecoverRerun), act)
	lease.Release()
	if result.Outcome != Refused || result.Refusal != RefusedWorkerPresent || called {
		t.Fatalf("CarryOut() beside a held run = %+v (acted %v), want refused for the worker and not acted", result, called)
	}
	if len(h.read(state.RunID).RecoveryRequests) != 0 {
		t.Fatal("a carry-out refused for a live worker wrote onto the run")
	}

	// A run still recorded in flight that nothing holds may have a live worker
	// the sweep has not settled: not acted on either.
	inFlight := h.preserved()
	result = h.carrier().CarryOut(context.Background(), decided(inFlight, runstate.RecoverRepair), act)
	if result.Outcome != Refused || result.Refusal != RefusedWorkerPresent || called {
		t.Fatalf("CarryOut() of a run in flight = %+v (acted %v), want refused for the worker and not acted", result, called)
	}
}

// A refused act changed nothing, so the record says refused and the same
// decision is carried again later.
func TestARefusedCarryOutIsCarriedAgain(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	state := stoppedRun(t, h.store)
	carry := decided(state, runstate.RecoverRerun)
	calls := 0
	refusing := func(context.Context) Acted { calls++; return Acted{Says: "every developer slot is taken"} }

	result := h.carrier().CarryOut(context.Background(), carry, refusing)
	if result.Outcome != Refused || !strings.Contains(result.Says, "developer slot") {
		t.Fatalf("CarryOut() = %+v, want refused with the act's own words", result)
	}
	entry, _ := h.read(state.RunID).RecoveryRequest(carry.RequestID())
	if entry.Outcome != runstate.RecoveryRefused {
		t.Fatalf("recorded %q, want refused", entry.Outcome)
	}
	h.carrier().CarryOut(context.Background(), carry, refusing)
	if calls != 2 {
		t.Fatalf("the act was asked %d times, want again after a refusal", calls)
	}
	if got := len(h.read(state.RunID).RecoveryRequests); got != 1 {
		t.Fatalf("the run keeps %d carry-outs of one decision, want one", got)
	}
}

// A carry-out a process recorded and never finished recording is settled from
// the run's records: a repair found there is not taken again.
func TestACarryOutLeftUnfinishedIsSettledFromTheRecord(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	state := stoppedRun(t, h.store)
	carry := decided(state, runstate.RecoverRepair)
	repair := &repairing{h: h, runID: state.RunID}

	left, lease, err := h.store.AdoptRun(context.Background(), state.RunID)
	if err != nil {
		t.Fatalf("AdoptRun() error = %v", err)
	}
	left.RecoveryRequests = append(left.RecoveryRequests, runstate.RecoveryRequest{ID: carry.RequestID(), Digest: carry.digest(), Action: carry.Action, By: domain.RoleDevelopmentManager,
		Reason: carry.Reason, RequestedAt: now.Add(-time.Minute), Outcome: runstate.RecoveryCarrying, Carried: true})
	left.RepairContinuations = append(left.RepairContinuations, runstate.RepairContinuation{GrantedAttempts: 2, Reason: "repair decided", ContinuedAt: now})
	if err := h.store.Save(left); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	lease.Release()

	result := h.carrier().CarryOut(context.Background(), carry, repair.act)
	if result.Outcome != Applied || !result.Repeat || repair.calls != 0 {
		t.Fatalf("CarryOut() = %+v (acted %d times), want settled from the record without acting", result, repair.calls)
	}
	if entry, _ := h.read(state.RunID).RecoveryRequest(carry.RequestID()); entry.Outcome != runstate.RecoveryApplied {
		t.Fatalf("recorded %q, want applied once settled", entry.Outcome)
	}
}
