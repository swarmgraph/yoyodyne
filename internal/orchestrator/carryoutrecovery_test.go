package orchestrator

import (
	"context"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/runrecover"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// A decided re-run is carried out through run.recover: the run's record keeps
// the carry-out, applied after the act, and the account says run.verify checked
// the fresh run holding the item.
func TestADecidedRerunIsCarriedOutThroughTheRecoveryTool(t *testing.T) {
	t.Parallel()
	harness := newRerunHarness(t, stoppedState())
	carrying := harness.carryOut()
	task := theOneOutstanding(t, carrying)

	carried, _, err := carrying.Carry(context.Background(), task)
	if err != nil {
		t.Fatalf("Carry() error = %v", err)
	}
	if !carried.Carried || len(harness.started) != 1 {
		t.Fatalf("carried = %#v, started = %d, want the re-run fired once", carried, len(harness.started))
	}
	if !strings.Contains(carried.Recovery, "carried out") {
		t.Fatalf("recovery = %q, want run.recover's account of carrying it out", carried.Recovery)
	}
	stopped, err := harness.runs.Load(docketedRunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	carry := runrecover.Carry{Run: docketedRunID, Action: runstate.RecoverRerun, DecidedAt: task.DecidedAt}
	entry, found := stopped.RecoveryRequest(carry.RequestID())
	if !found || !entry.Carried || entry.Outcome != runstate.RecoveryApplied {
		t.Fatalf("recorded = %+v (found %v), want the carry-out applied on the stopped run's record", entry, found)
	}
}

// A decided re-run of a run whose lease another process holds is not carried
// out beside it: nothing is started, and the carry-out waits.
func TestADecisionOnARunWhoseWorkerIsLiveIsNotActedOnBesideIt(t *testing.T) {
	t.Parallel()
	harness := newRerunHarness(t, stoppedState())
	carrying := harness.carryOut()
	task := theOneOutstanding(t, carrying)
	_, lease, err := harness.runs.AdoptRun(context.Background(), docketedRunID)
	if err != nil {
		t.Fatalf("AdoptRun() error = %v", err)
	}
	defer lease.Release()

	carried, _, err := carrying.Carry(context.Background(), task)
	if err != nil {
		t.Fatalf("Carry() error = %v", err)
	}
	if carried.Carried || len(harness.started) != 0 {
		t.Fatalf("carried = %#v, started = %d, want nothing fired beside a live worker", carried, len(harness.started))
	}
	if !carried.Waiting || !strings.Contains(carried.Problem, "holds run") {
		t.Fatalf("carried = %#v, want a wait naming the process that holds the run", carried)
	}
}
