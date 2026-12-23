package orchestrator

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// decideRerunOnTheDocket records on the docket the re-run the harness's item
// record already carries, as her decision on the list writes it, so the
// stopped run's entry carries the decision.
func decideRerunOnTheDocket(t *testing.T, harness *rerunHarness) {
	t.Helper()
	if _, err := harness.docket.Store().Decide(triage.Closure{
		SchemaVersion: triage.ClosureSchemaVersion,
		Key:           triage.Key(triage.ClassStoppedRun, docketedRunID),
		ProductID:     "yoyodyne",
		RunID:         docketedRunID,
		WorkItemID:    docketedItem,
		Decision:      runstate.TriageDecisionRerun,
		Reason:        "start it again from the target branch",
		DecidedBy:     "development manager in conversation chat-carrying",
		ClosedAt:      docketedNow,
	}); err != nil {
		t.Fatalf("Decide() error = %v", err)
	}
}

// A decided re-run the harness has not yet carried out stays on the development
// manager's list, marked as being carried out and not among the questions she
// has to answer; once it is carried out and checked it leaves the list.
func TestADecidedRerunIsListedAsBeingCarriedOutUntilItIsCarriedOut(t *testing.T) {
	t.Parallel()
	harness := newRerunHarness(t, stoppedState())
	decideRerunOnTheDocket(t, harness)

	built, err := docketerDeciding(nil, harness.docket, harness.runs.Triage(), harness.reruns).Build()
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	if len(built.Entries) != 0 || len(built.CarryingOut) != 1 || !built.CarryingOut[0].CarryingOut || built.CarryingOut[0].RunID != docketedRunID {
		t.Fatalf("built = %+v, carrying out %+v; want the decided re-run listed as being carried out", built.Entries, built.CarryingOut)
	}
	if listed := built.Listed(); len(listed) != 1 || !listed[0].CarryingOut {
		t.Fatalf("Listed() = %+v, want the decision being carried out handed to her docket", listed)
	}

	carrying := harness.carryOut()
	carried, _, err := carrying.Carry(context.Background(), theOneOutstanding(t, carrying))
	if err != nil || !carried.Carried {
		t.Fatalf("Carry() = %+v, %v; want the re-run carried out", carried, err)
	}
	after, err := docketerDeciding(nil, harness.docket, harness.runs.Triage(), harness.reruns).Build()
	if err != nil {
		t.Fatalf("Build() after the carry-out error = %v", err)
	}
	if len(after.CarryingOut) != 0 {
		t.Fatalf("carrying out = %+v, want the carried-out re-run off the list", after.CarryingOut)
	}
}

// A decision on a run whose worker stays live is waited on for a few tries and
// then written as refused on the entry, handed back to the development manager
// with nothing started beside the worker.
func TestADecisionOnARunWhoseWorkerStaysLiveIsRefusedOnTheEntry(t *testing.T) {
	t.Parallel()
	harness := newRerunHarness(t, stoppedState())
	_, lease, err := harness.runs.AdoptRun(context.Background(), docketedRunID)
	if err != nil {
		t.Fatalf("AdoptRun() error = %v", err)
	}
	defer lease.Release()

	for try := 1; try < MaxWorkerPresentTries; try++ {
		watch := harness.carryOutAt(time.Duration(try) * time.Minute)
		carried, _, err := watch.Carry(context.Background(), theOneOutstanding(t, watch))
		if err != nil || carried.Carried || !carried.Waiting {
			t.Fatalf("try %d: Carry() = %+v, %v; want a wait while the worker is live", try, carried, err)
		}
	}
	watch := harness.carryOutAt(time.Duration(MaxWorkerPresentTries) * time.Minute)
	last, _, err := watch.Carry(context.Background(), theOneOutstanding(t, watch))
	if err != nil || last.Carried || last.Waiting || !strings.Contains(last.Problem, "tries in a row") {
		t.Fatalf("last Carry() = %+v, %v; want the decision refused after %d tries", last, err, MaxWorkerPresentTries)
	}
	if len(harness.started) != 0 {
		t.Fatalf("started = %+v; nothing may start beside a live worker", harness.started)
	}
	counters, err := harness.runs.Triage().Counters(docketedItem)
	if err != nil {
		t.Fatal(err)
	}
	if refused, found := counters.RefusedCarryOut(docketedRunID); !found || refused.Waiting {
		t.Fatalf("RefusedCarryOut() = %+v, %v; want the refusal standing", refused, found)
	}
	built, err := docketerDeciding(nil, harness.docket, harness.runs.Triage(), harness.reruns).Build()
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	if len(built.Entries) != 1 || built.Entries[0].CarryOut == nil || built.Entries[0].CarryOut.Waiting || len(built.CarryingOut) != 0 {
		t.Fatalf("built = %+v (carrying out %+v); want the entry back on her list carrying the refusal", built.Entries, built.CarryingOut)
	}
}
