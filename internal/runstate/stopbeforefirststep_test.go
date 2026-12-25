package runstate

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// stoppedBeforeFirstStep is a run that died before it reached any step, as one
// does when its worktree setup fails: its record saves no phase.
func stoppedBeforeFirstStep(t *testing.T) (*listedRun, time.Time) {
	t.Helper()
	run := newListedRun(t)
	unstarted := run.state
	unstarted.Phase = ""
	if err := run.runs.Save(unstarted); err != nil {
		t.Fatalf("Save() of a run with no step error = %v", err)
	}
	stoppedAt := unstarted.StartedAt.Add(time.Minute)
	run.state = reload(t, run.runs, unstarted.RunID)
	run.stop(t, stoppedAt, StopHarness)
	if run.state.Phase != "" {
		t.Fatalf("the stopped run saved step %q, want none", run.state.Phase)
	}
	return run, stoppedAt
}

// A run that stopped before its first step is listed as having stopped there,
// with a binding naming that step rather than a blank one; every decision its
// entry offers is accepted, and a decision recorded on it is carried out.
func TestAStopBeforeTheFirstStepIsListedDecidedAndCarriedOut(t *testing.T) {
	t.Parallel()
	run, stoppedAt := stoppedBeforeFirstStep(t)

	run.line(t, stoppedAt.Add(time.Minute))
	var entry *triage.Entry
	for _, listed := range run.list(t, stoppedAt.Add(time.Hour)) {
		if listed.RunID == run.state.RunID && listed.Class == triage.ClassStoppedRun {
			entry = &listed
			break
		}
	}
	if entry == nil || entry.Binding == nil || entry.Stop == nil {
		t.Fatalf("the stopped run's entry carries no stop or binding: %+v", entry)
	}
	if entry.Binding.Step != string(StepBeforeFirst) {
		t.Fatalf("the entry's binding names step %q, want %q", entry.Binding.Step, StepBeforeFirst)
	}
	rendered := entry.Render()
	if !strings.Contains(rendered, "before its first step") || strings.Contains(rendered, `"step":""`) || strings.Contains(rendered, "at the  step") {
		t.Fatalf("the entry does not say the run stopped before its first step:\n%s", rendered)
	}

	// Every decision the entry offers is accepted with the binding copied from it.
	binding := &StopBinding{Attempt: entry.Binding.Attempt, StoppedAt: entry.Binding.StoppedAt, Status: Status(entry.Binding.Status), Step: Phase(entry.Binding.Step)}
	if len(entry.Accepts) == 0 || !slices.Contains(entry.Accepts, TriageDecisionRerun) {
		t.Fatalf("the entry accepts %v, want a re-run among its decisions", entry.Accepts)
	}
	for _, decision := range entry.Accepts {
		if err := checkDecision(run, decision, binding, developmentManager); err != nil {
			t.Fatalf("the list offers %q and recording it was refused: %v", decision, err)
		}
	}
	// A binding naming a step the run never reached is still refused.
	wrong := *binding
	wrong.Step = PhaseChecking
	var moved StateMovedError
	if err := checkDecision(run, TriageDecisionRerun, &wrong, developmentManager); !errors.As(err, &moved) || !strings.Contains(err.Error(), string(StepBeforeFirst)) {
		t.Fatalf("a decision naming the checks step = %v, want the state moved naming %s", err, StepBeforeFirst)
	}

	// A re-run is recorded, kept on the run's record naming the step, and stands
	// to be carried out until the harness claims it.
	recorded, written, err := run.runs.RecordStopDecision(context.Background(), StopDecisionRecord{
		StopDecisionRequest: StopDecisionRequest{
			WorkItemID: run.state.WorkItemID,
			RunID:      run.state.RunID,
			Decision:   TriageDecisionRerun,
			Binding:    binding,
			Decider:    developmentManager,
		},
		Reason:       "the run died while its worktree was being set up, before any work; run it again",
		Conversation: "chat-decisions",
		Turn:         7,
		At:           stoppedAt.Add(2 * time.Hour),
	})
	if err != nil || !written {
		t.Fatalf("RecordStopDecision(rerun) = written %v, %v; want it recorded", written, err)
	}
	if recorded.Stop.Step != StepBeforeFirst {
		t.Fatalf("the recorded decision names step %q, want %q", recorded.Stop.Step, StepBeforeFirst)
	}
	run.state = reload(t, run.runs, run.state.RunID)
	standing, decided := standingFor(t, run, stoppedAt.Add(3*time.Hour))
	if !decided || standing.Decision.ID != recorded.ID || !standing.ToCarryOut {
		t.Fatalf("standing = %+v (decided %v), want the re-run standing to be carried out", standing, decided)
	}

	claimed, err := run.runs.Reruns().Claim(context.Background(), Rerun{
		DocketKey:  triage.Key(triage.ClassStoppedRun, run.state.RunID),
		PriorRunID: run.state.RunID,
		WorkItemID: run.state.WorkItemID,
		Reason:     "re-run decided by the development manager",
		ClaimedAt:  stoppedAt.Add(4 * time.Hour),
	})
	if err != nil {
		t.Fatalf("Claim() error = %v", err)
	}
	fresh := testState(t, StatusRunning)
	if _, err := run.runs.Reruns().Settle(context.Background(), claimed.DocketKey, fresh.RunID, PreservedArtifacts{Disposition: PreservedKept}); err != nil {
		t.Fatalf("Settle() error = %v", err)
	}
	if standing, _ := standingFor(t, run, stoppedAt.Add(5*time.Hour)); standing.ToCarryOut {
		t.Fatalf("after the harness started the re-run, standing = %+v, want it carried out", standing)
	}
}

// The harness's own closure of a stop before the first step is recorded, as the
// maintenance pass records one, rather than refused for a blank step.
func TestTheHarnessClosesAStopBeforeTheFirstStep(t *testing.T) {
	t.Parallel()
	run, stoppedAt := stoppedBeforeFirstStep(t)
	stop, _ := run.state.LatestStop()
	recorded, written, err := run.runs.RecordHarnessClosure(context.Background(), HarnessStopClosure{
		RunID:     run.state.RunID,
		Attempt:   stop.Attempt,
		StoppedAt: stop.StoppedAt,
		Decision:  triage.ItemClosedDecision,
		Reason:    "the harness closed it",
		DecidedBy: "the harness",
		At:        stoppedAt.Add(time.Hour),
	})
	if err != nil || !written {
		t.Fatalf("RecordHarnessClosure() = written %v, %v; want the closure recorded", written, err)
	}
	if recorded.Stop.Step != StepBeforeFirst {
		t.Fatalf("the closure names step %q, want %q", recorded.Stop.Step, StepBeforeFirst)
	}
}

// A binding's step is the run's phase, or the step before the first where the
// run saved none, and a binding naming no step at all says what to name.
func TestABindingNamesTheStepBeforeTheFirstForARunWithNoStep(t *testing.T) {
	t.Parallel()
	if BoundStep("") != StepBeforeFirst || BoundStep(" ") != StepBeforeFirst || BoundStep(PhaseReviewing) != PhaseReviewing {
		t.Fatalf("BoundStep does not name the step before the first for a blank phase only")
	}
	blank := StopBinding{Attempt: 1, StoppedAt: time.Now(), Status: StatusFailed}
	if err := blank.Validate(); err == nil || !strings.Contains(err.Error(), string(StepBeforeFirst)) {
		t.Fatalf("a binding naming no step = %v, want a refusal naming %q", err, StepBeforeFirst)
	}
	named := blank
	named.Step = StepBeforeFirst
	if err := named.Validate(); err != nil {
		t.Fatalf("a binding naming the step before the first was refused: %v", err)
	}
	if says := named.Says(); !strings.Contains(says, "before its first step") {
		t.Fatalf("Says() = %q, want it to say the run stopped before its first step", says)
	}
}
