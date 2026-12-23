package runstate

import (
	"context"
	"strings"
	"testing"
	"time"
)

// A re-run the development manager decided that nothing has carried out,
// refused or left a wait for is skipped once DecisionEndingGrace has passed,
// and reported then; within the grace it is not yet skipped.
func TestADecisionNothingReachedIsUnendedAfterTheGrace(t *testing.T) {
	t.Parallel()
	run, stoppedAt := stoppedListedRun(t)
	decidedAt := stoppedAt.Add(10 * time.Minute)
	recordOnRun(t, run, TriageDecisionRerun, "start it again from the target branch", decidedAt)

	if early, err := run.runs.UnendedDecisions(decidedAt.Add(DecisionEndingGrace / 2)); err != nil || len(early) != 0 {
		t.Fatalf("UnendedDecisions() within the grace = %+v, %v; want none", early, err)
	}
	later := decidedAt.Add(DecisionEndingGrace + time.Minute)
	unended, err := run.runs.UnendedDecisions(later)
	if err != nil || len(unended) != 1 {
		t.Fatalf("UnendedDecisions() past the grace = %+v, %v; want the one skipped re-run", unended, err)
	}
	got := unended[0]
	if got.RunID != run.state.RunID || got.Decision != TriageDecisionRerun || !got.DecidedAt.Equal(decidedAt.UTC()) {
		t.Fatalf("unended = %+v, want the re-run of %s decided at %s", got, run.state.RunID, decidedAt)
	}
	if says := got.Says(later); !strings.Contains(says, "has not been carried out, refused or left waiting") {
		t.Fatalf("Says() = %q, want it to say nothing ended the decision", says)
	}
}

// Each ending takes the decision off: a carry-out recorded on the run, and a
// finding about the decision on the item's record.
func TestADecisionWithAnEndingIsNotUnended(t *testing.T) {
	t.Parallel()
	for name, end := range map[string]func(t *testing.T, run *listedRun, decidedAt time.Time){
		"carried out on the run": func(t *testing.T, run *listedRun, decidedAt time.Time) {
			settledAt := decidedAt.Add(2 * time.Minute)
			entry := RecoveryRequest{ID: "carry-rerun-test", Digest: "digest", Action: RecoverRerun, By: "development-manager",
				Reason: "start it again", RequestedAt: decidedAt.Add(time.Minute), Outcome: RecoveryApplied, SettledAt: &settledAt, Carried: true}
			if _, err := run.runs.Update(context.Background(), run.state.RunID, RecordCarriedRecovery{Entry: entry}); err != nil {
				t.Fatalf("Update() error = %v", err)
			}
		},
		"refused on the item": func(t *testing.T, run *listedRun, decidedAt time.Time) {
			if _, err := run.runs.Triage().RecordCarryOutRefusal(context.Background(), run.state.WorkItemID, TriageCarryOut{
				RunID: run.state.RunID, Decision: TriageDecisionRerun, DecidedAt: decidedAt, Gate: TriageGateHarness,
				Refusal: "a worker of the run was live", Clears: "the worker ending",
			}, decidedAt.Add(time.Minute)); err != nil {
				t.Fatalf("RecordCarryOutRefusal() error = %v", err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			run, stoppedAt := stoppedListedRun(t)
			decidedAt := stoppedAt.Add(10 * time.Minute)
			recordOnRun(t, run, TriageDecisionRerun, "start it again from the target branch", decidedAt)
			end(t, run, decidedAt)
			if unended, err := run.runs.UnendedDecisions(decidedAt.Add(time.Hour)); err != nil || len(unended) != 0 {
				t.Fatalf("UnendedDecisions() = %+v, %v; want none once the decision has an ending", unended, err)
			}
		})
	}
}
