package runstate

import (
	"errors"
	"os"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// listedStop is the stopped-run entry the docket lists for the run's latest
// stop, failing the test where none is listed.
func listedStop(t *testing.T, run *listedRun, now time.Time) triage.Entry {
	t.Helper()
	latest, _ := run.state.LatestStop()
	for _, entry := range run.list(t, now) {
		if entry.RunID == run.state.RunID && entry.Class == triage.ClassStoppedRun && entry.Stop != nil && entry.Stop.StoppedAt.Equal(latest.StoppedAt) {
			return entry
		}
	}
	t.Fatalf("no stopped-run entry is listed for run %s's latest stop", run.state.RunID)
	return triage.Entry{}
}

// harnessCloses closes an entry in the harness's own name, as its callers in
// the orchestrator do.
func harnessCloses(t *testing.T, run *listedRun, entry triage.Entry, decision string, at time.Time) bool {
	t.Helper()
	took, err := run.docket.Close(triage.Closure{
		SchemaVersion: triage.ClosureSchemaVersion,
		Key:           entry.Key,
		ProductID:     entry.ProductID,
		RunID:         entry.RunID,
		WorkItemID:    entry.WorkItemID,
		Decision:      decision,
		Reason:        "the harness's own closure",
		DecidedBy:     "the harness, reading the run records",
		ClosedAt:      at,
	})
	if err != nil {
		t.Fatalf("Close(%s) error = %v", decision, err)
	}
	return took
}

// A closure the harness makes of a stop of a run that has a run record is
// written on that record, through the harness's own recording, and nothing is
// written to the docket's decision log; the entry is listed closed by it, and
// closing it again changes nothing.
func TestTheHarnessClosesAStopOnItsRunRecordAndNotInTheLog(t *testing.T) {
	t.Parallel()
	run, stoppedAt := stoppedListedRun(t)
	run.line(t, stoppedAt.Add(time.Second))
	entry := listedStop(t, run, stoppedAt.Add(time.Minute))

	if !harnessCloses(t, run, entry, triage.ContinuedStallDecision, stoppedAt.Add(2*time.Minute)) {
		t.Fatalf("the harness's closure was not recorded")
	}
	if _, err := os.Stat(run.docket.ClosurePath()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the decision log = %v, want nothing written to it", err)
	}
	run.state = reload(t, run.runs, run.state.RunID)
	if len(run.state.StopDecisions) != 1 {
		t.Fatalf("run record decisions = %+v, want the harness's closure", run.state.StopDecisions)
	}
	decided := run.state.StopDecisions[0]
	latest, _ := run.state.LatestStop()
	if !decided.Harness || decided.Decision != triage.ContinuedStallDecision || !decided.Answers(latest) {
		t.Fatalf("run record decision = %+v, want the harness's closure of the latest stop", decided)
	}
	if listed := listedStop(t, run, stoppedAt.Add(3*time.Minute)); listed.Closed == nil || listed.Closed.Decision != triage.ContinuedStallDecision {
		t.Fatalf("listed entry closure = %+v, want the closure read back from the run record", listed.Closed)
	}

	if harnessCloses(t, run, entry, triage.ContinuedStallDecision, stoppedAt.Add(4*time.Minute)) {
		t.Fatalf("closing a stop the harness has already taken on recorded a second closure")
	}
	if reloaded := reload(t, run.runs, run.state.RunID); len(reloaded.StopDecisions) != 1 {
		t.Fatalf("run record decisions = %+v, want still the one closure", reloaded.StopDecisions)
	}
}

// A closure written to the docket's decision log before closures moved onto
// run records still settles its entry.
func TestAClosureInTheLogFromBeforeStillSettlesItsEntry(t *testing.T) {
	t.Parallel()
	run, stoppedAt := stoppedListedRun(t)
	run.line(t, stoppedAt.Add(time.Second))
	run.decide(t, triage.SettledDecision, stoppedAt.Add(time.Minute), "the harness, settling the publication in a reconcile sweep", nil)
	if closures, err := run.docket.Closures(); err != nil || len(closures) != 1 {
		t.Fatalf("Closures() = %+v, %v; want the closure an older build wrote", closures, err)
	}
	if listed := listedStop(t, run, stoppedAt.Add(2*time.Minute)); listed.Closed == nil || listed.Closed.Decision != triage.SettledDecision {
		t.Fatalf("listed entry closure = %+v, want the older closure from the log", listed.Closed)
	}
	if len(reload(t, run.runs, run.state.RunID).StopDecisions) != 0 {
		t.Fatalf("reading an older closure wrote to the run record")
	}
}

// A role's decision word sent through Close is not the harness's own closure:
// it stays in the docket's decision log, where roles' decisions are still
// written.
func TestARoleDecisionThroughCloseStaysInTheLog(t *testing.T) {
	t.Parallel()
	run, stoppedAt := stoppedListedRun(t)
	run.line(t, stoppedAt.Add(time.Second))
	entry := listedStop(t, run, stoppedAt.Add(time.Minute))
	if !harnessCloses(t, run, entry, TriageDecisionRescope, stoppedAt.Add(2*time.Minute)) {
		t.Fatalf("the decision was not recorded")
	}
	if closures, err := run.docket.Closures(); err != nil || len(closures[entry.Key]) != 1 {
		t.Fatalf("Closures() = %+v, %v; want the role's decision in the log", closures, err)
	}
	if len(reload(t, run.runs, run.state.RunID).StopDecisions) != 0 {
		t.Fatalf("a role's decision through Close was written to the run record")
	}
}

// A role's decision made after the harness's own closure of the stop, and
// written by a writer that still writes to the older records, is the later
// word: the listing shows it and the one reading of decisions reads it, as both
// did when the harness's closure was in the log too.
func TestARoleDecisionAfterTheHarnessClosureStandsOverIt(t *testing.T) {
	t.Parallel()
	run, stoppedAt := stoppedListedRun(t)
	run.line(t, stoppedAt.Add(time.Second))
	entry := listedStop(t, run, stoppedAt.Add(time.Minute))
	if !harnessCloses(t, run, entry, triage.EscalationReturnedDecision, stoppedAt.Add(2*time.Minute)) {
		t.Fatalf("the harness's closure was not recorded")
	}
	run.state = reload(t, run.runs, run.state.RunID)

	decidedAt := stoppedAt.Add(10 * time.Minute)
	run.decide(t, TriageDecisionRescope, decidedAt, "development manager in conversation chat-before", nil)
	recordOnItem(t, run, TriageDecisionRescope, decidedAt)

	if listed := listedStop(t, run, stoppedAt.Add(20*time.Minute)); listed.Closed == nil || listed.Closed.Decision != TriageDecisionRescope {
		t.Fatalf("listed entry closure = %+v, want the role's later re-scope", listed.Closed)
	}
	standing, decided := standingFor(t, run, stoppedAt.Add(20*time.Minute))
	if !decided || standing.Decision.Decision != TriageDecisionRescope || standing.Source == StopDecisionOnRunRecord {
		t.Fatalf("standing = %+v (decided %v), want the role's later re-scope from the older records", standing, decided)
	}
	counters, err := run.runs.Triage().Counters(run.state.WorkItemID)
	if err != nil {
		t.Fatalf("Counters() error = %v", err)
	}
	if standing, decided := StandingStopDecisionIn(run.state, run.state.Stops[len(run.state.Stops)-1], counters, stoppedAt.Add(20*time.Minute)); !decided || standing.Decision.Decision != TriageDecisionRescope {
		t.Fatalf("standing without the log = %+v (decided %v), want the role's later re-scope", standing, decided)
	}

	// A role's decision made before the harness's closure does not stand over it.
	earlier, at := stoppedListedRun(t)
	earlier.line(t, at.Add(time.Second))
	recordOnItem(t, earlier, TriageDecisionRescope, at.Add(time.Minute))
	if !harnessCloses(t, earlier, listedStop(t, earlier, at.Add(2*time.Minute)), triage.ContinuedStallDecision, at.Add(5*time.Minute)) {
		t.Fatalf("the harness's closure was not recorded")
	}
	earlier.state = reload(t, earlier.runs, earlier.state.RunID)
	if standing, _ := standingFor(t, earlier, at.Add(10*time.Minute)); standing.Source != StopDecisionOnRunRecord || standing.Decision.Decision != triage.ContinuedStallDecision {
		t.Fatalf("standing = %+v, want the harness's later closure on the run record", standing)
	}
}

// The run's holder takes in decisions written onto its run's record while it
// held it, and only those: where anything else changed meanwhile its copy is
// left as it was.
func TestTheHolderTakesInOnlyDecisionsWrittenOnItsRecord(t *testing.T) {
	t.Parallel()
	run, stoppedAt := stoppedListedRun(t)
	run.line(t, stoppedAt.Add(time.Second))
	held := run.state
	held.ReviewSummary = "not saved yet"
	before := reload(t, run.runs, run.state.RunID)
	harnessCloses(t, run, listedStop(t, run, stoppedAt.Add(time.Minute)), triage.ContinuedStallDecision, stoppedAt.Add(2*time.Minute))
	after := reload(t, run.runs, run.state.RunID)

	taken := WithStopDecisionsFrom(held, before, after)
	if taken.Revision != after.Revision || len(taken.StopDecisions) != 1 || taken.ReviewSummary != "not saved yet" {
		t.Fatalf("taken = revision %d, decisions %+v, summary %q; want the stored decisions and revision and its own summary", taken.Revision, taken.StopDecisions, taken.ReviewSummary)
	}

	moved := after
	moved.Blocker = "another writer's update"
	if kept := WithStopDecisionsFrom(held, before, moved); kept.Revision != held.Revision || len(kept.StopDecisions) != 0 {
		t.Fatalf("kept = %+v, want the copy as held where another field changed", kept)
	}
}
