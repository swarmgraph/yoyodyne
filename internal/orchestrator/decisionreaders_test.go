package orchestrator

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// The closing of list entries and the start check on an item read the decision
// standing about a stopped run through the one reading of decisions
// (runstate.StandingStopDecision and its forms): the run's own record first,
// and the older records where the run's record has no decision for the stop.
// Each is driven here by a decision on the run's record and by one held only in
// the older records.

// A stop listed from the run's record is closed by the decision the run's own
// record keeps about it; one decided only in the docket's decision log is
// closed by that, as before; and where both say something, the run's record is
// what the list shows.
func TestTheListClosesAStopByTheDecisionReadFromEitherRecord(t *testing.T) {
	t.Parallel()
	listed := func(t *testing.T, harness *rerunHarness) triage.Entry {
		t.Helper()
		entries, err := harness.docket.Store().List()
		if err != nil {
			t.Fatalf("List() error = %v", err)
		}
		for _, entry := range entries {
			if entry.RunID == docketedRunID && entry.Class == triage.ClassStoppedRun {
				return entry
			}
		}
		t.Fatalf("List() = %#v, want the stopped run %s listed", entries, docketedRunID)
		return triage.Entry{}
	}
	decideInLog := func(t *testing.T, harness *rerunHarness, entry triage.Entry, reason string) {
		t.Helper()
		if _, err := harness.docket.Store().Decide(triage.Closure{
			SchemaVersion: triage.ClosureSchemaVersion,
			Key:           entry.Key,
			ProductID:     entry.ProductID,
			RunID:         docketedRunID,
			WorkItemID:    docketedItem,
			Decision:      runstate.TriageDecisionEscalate,
			Reason:        reason,
			DecidedBy:     "development manager in conversation " + decidedIn,
			ClosedAt:      entry.RecordedAt.Add(time.Minute),
		}); err != nil {
			t.Fatalf("Decide() error = %v", err)
		}
	}
	const logReason = "recorded in the docket's decision log only"

	t.Run("only in the log", func(t *testing.T) {
		t.Parallel()
		harness := newDocketedHarness(t, stoppedState())
		decideInLog(t, harness, listed(t, harness), logReason)
		entry := listed(t, harness)
		if entry.Closed == nil || entry.Closed.Reason != logReason {
			t.Fatalf("Closed = %#v, want the log's decision", entry.Closed)
		}
	})
	t.Run("on the run record", func(t *testing.T) {
		t.Parallel()
		harness := newDocketedHarness(t, stoppedState())
		if entry := listed(t, harness); entry.Closed != nil {
			t.Fatalf("Closed = %#v before anything was decided, want the stop open", entry.Closed)
		}
		recordOnRunRecord(t, harness.runs, runstate.TriageDecisionEscalate, time.Now())
		entry := listed(t, harness)
		if entry.Closed == nil || entry.Closed.Reason != onRunReasoning || entry.Closed.Decision != runstate.TriageDecisionEscalate ||
			!strings.Contains(entry.Closed.DecidedBy, onRunConversation) || entry.Closed.Validate() != nil {
			t.Fatalf("Closed = %#v, want the run record's escalation as a valid closure", entry.Closed)
		}
	})
	t.Run("in both, the run record first", func(t *testing.T) {
		t.Parallel()
		harness := newDocketedHarness(t, stoppedState())
		decideInLog(t, harness, listed(t, harness), logReason)
		recordOnRunRecord(t, harness.runs, runstate.TriageDecisionEscalate, time.Now())
		if entry := listed(t, harness); entry.Closed == nil || entry.Closed.Reason != onRunReasoning {
			t.Fatalf("Closed = %#v, want the run record's decision ahead of the log's", entry.Closed)
		}
	})
}

// countersOf is an item's triage record read by the start check.
type countersOf map[string]runstate.TriageCounters

func (c countersOf) Counters(workItemID string) (runstate.TriageCounters, error) {
	return c[workItemID], nil
}

// stoppedWithDecision is a stopped run of the item whose own record keeps
// decision, where one is given, about its one stop.
func stoppedWithDecision(runID, workItemID string, stoppedAt time.Time, decision string) runstate.State {
	stop := runstate.RunStop{Attempt: 1, StoppedAt: stoppedAt}
	run := runstate.State{RunID: runID, WorkItemID: workItemID, Status: runstate.StatusFailed, Stops: []runstate.RunStop{stop}}
	if decision != "" {
		run.StopDecisions = []runstate.RecordedStopDecision{{
			ID:           "decision-" + strings.Repeat("a", 32),
			Stop:         runstate.StopBinding{Attempt: stop.Attempt, StoppedAt: stop.StoppedAt},
			Decision:     decision,
			Reason:       onRunReasoning,
			DecidedBy:    "development-manager",
			Conversation: onRunConversation,
			DecidedAt:    stoppedAt.Add(time.Hour),
		}}
	}
	return run
}

// A direct start of an item is refused while a re-run decided about one of its
// stopped runs is still to be carried out, whether that re-run is on the run's
// own record or only on the item's triage record; and a later decision on the
// run's own record that is not a re-run releases it, whatever the item's record
// still says.
func TestTheStartCheckReadsADecidedReRunFromEitherRecord(t *testing.T) {
	t.Parallel()
	stopped := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	onItem := runstate.TriageCounters{Decisions: []runstate.TriageDecision{{
		Decision: runstate.TriageDecisionRerun, RunID: docketedRunID, DecidedAt: stopped.Add(time.Minute),
	}}}
	for _, test := range []struct {
		name     string
		onRun    string
		counters runstate.TriageCounters
		held     bool
	}{
		{name: "only on the item's record", counters: onItem, held: true},
		{name: "on the run's record", onRun: runstate.TriageDecisionRerun, held: true},
		{name: "replaced on the run's record", onRun: runstate.TriageDecisionEscalate, counters: onItem, held: false},
		{name: "nowhere", held: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			check := StartCheck{Decisions: countersOf{docketedItem: test.counters}}
			run := stoppedWithDecision(docketedRunID, docketedItem, stopped, test.onRun)
			refusal, err := check.heldByAStop(docketedItem, []runstate.State{run})
			if err != nil {
				t.Fatalf("heldByAStop() error = %v", err)
			}
			if (refusal != nil) != test.held {
				t.Fatalf("heldByAStop() = %#v, want held %t", refusal, test.held)
			}
			if test.held && !strings.Contains(refusal.Says, "still to be carried out") {
				t.Fatalf("the refusal says %q, want the re-run still to be carried out named", refusal.Says)
			}
		})
	}
}
