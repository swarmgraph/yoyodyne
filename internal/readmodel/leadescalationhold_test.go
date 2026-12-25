package readmodel

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// leftNothing is a run that stopped on a blocker and kept no branch and no
// worktree, the shape of run 058c870b, whose escalation to the Lead Product
// Manager held nothing.
func leftNothing(runID, workItemID string, stopped time.Time) runstate.State {
	run := preservedRun(runID, workItemID, stopped)
	run.Branch, run.WorktreePath = "", ""
	return run
}

// An escalation to the Lead Product Manager she has not answered holds the item
// whether or not the stopped run kept anything, so the scheduler neither starts
// a fresh run nor clears the item's blocked status as left over. An escalation
// to the architect, and a stoppage nobody decided about, keep what they did
// before: a run that kept nothing holds nothing.
func TestAnUnansweredEscalationToTheLeadProductManagerHoldsARunThatKeptNothing(t *testing.T) {
	t.Parallel()

	stopped := time.Date(2026, 11, 25, 6, 0, 0, 0, time.UTC)
	escalated := stopped.Add(10 * time.Minute)
	toLead := leftNothing("run-058c870b", "yoyodyne-ifd.428.126.4.39", stopped)
	toArchitect := leftNothing("run-1a2b3c4d", "yoyodyne-ifd.500", stopped)
	undecided := leftNothing("run-5e6f7a8b", "yoyodyne-ifd.501", stopped)
	escalation := func(run runstate.State, to domain.AgentRole) runstate.TriageCounters {
		return runstate.TriageCounters{WorkItemID: run.WorkItemID, Decisions: []runstate.TriageDecision{{
			Decision: runstate.TriageDecisionEscalate, RunID: run.RunID, Reason: "whether the checksums stay is a question of intent",
			DecidedBy: "development-manager", Conversation: "chat-dm", Turn: 3, DecidedAt: escalated, EscalatedTo: to,
		}}}
	}
	record := recordedDecisions{
		toLead.WorkItemID:      escalation(toLead, domain.RoleProductManager),
		toArchitect.WorkItemID: escalation(toArchitect, domain.RoleArchitect),
	}
	held, err := HeldForAPerson(context.Background(), fakeStoppages{runs: []runstate.State{toLead, toArchitect, undecided}}, record, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	reason := heldReason(t, held, toLead.WorkItemID)
	if held.RunID(toLead.WorkItemID) != toLead.RunID || held.Decided(toLead.WorkItemID) ||
		!strings.Contains(reason, "escalated it to the Lead Product Manager") || !strings.Contains(reason, "nothing starts the item until she answers") {
		t.Fatalf("hold names %s for %q (decided %t), want the unanswered escalation of %s to the Lead Product Manager", held.RunID(toLead.WorkItemID), reason, held.Decided(toLead.WorkItemID), toLead.RunID)
	}
	for _, free := range []string{toArchitect.WorkItemID, undecided.WorkItemID} {
		if reason, holds := held.Reason(free); holds {
			t.Fatalf("%s is held for %q, want a run that kept nothing to hold nothing", free, reason)
		}
	}
}

// Once the escalation is handed back to the development manager, the
// escalation no longer holds the item: the stop is hers again, and the harness's
// closure handing it back holds nothing, exactly as before this hold existed.
func TestAnEscalationHandedBackNoLongerHoldsARunThatKeptNothing(t *testing.T) {
	t.Parallel()

	stopped := time.Date(2026, 11, 23, 7, 0, 0, 0, time.UTC)
	escalated := stopped.Add(5 * time.Minute)
	run := leftNothing("run-2kr2a1b2", "yoyodyne-2kr.2", stopped)
	run.Stops = []runstate.RunStop{{Attempt: 1, StoppedAt: stopped}}
	binding := runstate.StopBinding{Attempt: 1, StoppedAt: stopped}
	run.StopDecisions = []runstate.RecordedStopDecision{{
		ID: "decision-1", Stop: binding, Decision: runstate.TriageDecisionEscalate, Reason: "the label rules are hers",
		DecidedBy: "development-manager", Conversation: "chat-dm", Turn: 9, DecidedAt: escalated, EscalatedTo: domain.RoleProductManager,
	}}
	held, err := HeldForAPerson(context.Background(), fakeStoppages{runs: []runstate.State{run}}, recordedDecisions{}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if reason := heldReason(t, held, run.WorkItemID); !strings.Contains(reason, "escalated it to the Lead Product Manager") {
		t.Fatalf("held for %q, want the escalation on the run's own record named", reason)
	}

	run.StopDecisions = append(run.StopDecisions, runstate.RecordedStopDecision{
		ID: "decision-2", Stop: binding, Decision: triage.EscalationReturnedDecision, Harness: true,
		Reason: "the Lead Product Manager added a note to the item", DecidedBy: "the harness", DecidedAt: escalated.Add(time.Hour),
	})
	held, err = HeldForAPerson(context.Background(), fakeStoppages{runs: []runstate.State{run}}, recordedDecisions{}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if reason, holds := held.Reason(run.WorkItemID); holds {
		t.Fatalf("held for %q after the escalation was handed back, want nothing held", reason)
	}
}
