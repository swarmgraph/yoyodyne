package runstate

import (
	"context"
	"errors"
	"testing"
	"time"
)

// recordOnRun records one decision on the run's own record, bound to its
// latest stop as the entry shows it.
func recordOnRun(t *testing.T, run *listedRun, decision, reason string, at time.Time) (RecordedStopDecision, bool) {
	t.Helper()
	recorded, written, err := run.runs.RecordStopDecision(context.Background(), StopDecisionRecord{
		StopDecisionRequest: StopDecisionRequest{
			WorkItemID: run.state.WorkItemID,
			RunID:      run.state.RunID,
			Decision:   decision,
			Binding:    bound(t, run.state),
			Decider:    developmentManager,
		},
		Reason:       reason,
		Conversation: "chat-decisions",
		Turn:         7,
		At:           at,
	})
	if err != nil {
		t.Fatalf("RecordStopDecision(%s) error = %v", decision, err)
	}
	run.state = reload(t, run.runs, run.state.RunID)
	return recorded, written
}

// recordOnItem records one decision about the run on the item's triage record,
// as every decision was written before decisions were kept on run records.
func recordOnItem(t *testing.T, run *listedRun, decision string, at time.Time) {
	t.Helper()
	if _, err := run.runs.RecordTriageDecision(context.Background(), run.state.WorkItemID, TriageDecision{
		Decision:     decision,
		RunID:        run.state.RunID,
		Reason:       "recorded on the item's record as before",
		DecidedBy:    "development-manager",
		Conversation: "chat-before",
		Turn:         3,
		DecidedAt:    at,
	}, at); err != nil {
		t.Fatalf("RecordTriageDecision(%s) error = %v", decision, err)
	}
}

func standingFor(t *testing.T, run *listedRun, at time.Time) (StandingStopDecision, bool) {
	t.Helper()
	stop, found := run.state.LatestStop()
	if !found {
		t.Fatalf("run %s keeps no stop", run.state.RunID)
	}
	standing, decided, err := run.runs.StandingStopDecision(run.state, stop, at)
	if err != nil {
		t.Fatalf("StandingStopDecision() error = %v", err)
	}
	return standing, decided
}

// A decision on the run's own record is the one that stands for the stop,
// whether the item's triage record holds an older decision about the same stop
// or a later one written there by a writer not yet moved.
func TestADecisionOnTheRunRecordIsReadBeforeTheItemRecord(t *testing.T) {
	t.Parallel()
	run, stoppedAt := stoppedListedRun(t)
	recordOnItem(t, run, TriageDecisionRescope, stoppedAt.Add(10*time.Minute))
	recorded, written := recordOnRun(t, run, TriageDecisionWait, "waiting for the tracker to answer", stoppedAt.Add(20*time.Minute))
	if !written {
		t.Fatalf("the first decision on the run's record was not recorded")
	}

	standing, decided := standingFor(t, run, stoppedAt.Add(30*time.Minute))
	if !decided || standing.Source != StopDecisionOnRunRecord || standing.Decision.ID != recorded.ID || standing.Decision.Decision != TriageDecisionWait {
		t.Fatalf("standing = %+v (decided %v), want the wait on the run record", standing, decided)
	}
	if standing.ToCarryOut {
		t.Fatalf("a wait is read as still to be carried out: %+v", standing)
	}

	recordOnItem(t, run, TriageDecisionRescope, stoppedAt.Add(40*time.Minute))
	if standing, _ := standingFor(t, run, stoppedAt.Add(50*time.Minute)); standing.Source != StopDecisionOnRunRecord || standing.Decision.ID != recorded.ID {
		t.Fatalf("with a later decision on the item record, standing = %+v, want the run record's still", standing)
	}
}

// A stop whose run record carries no decision is read from the older records:
// the item's triage record, and the docket's decision log where nothing else
// answers it. A decision made about an earlier stop answers no later one.
func TestAStopDecidedOnlyInTheOldRecordsIsReadFromThem(t *testing.T) {
	t.Parallel()
	run, stoppedAt := stoppedListedRun(t)
	if _, decided := standingFor(t, run, stoppedAt.Add(time.Minute)); decided {
		t.Fatalf("a stop nobody decided reads as decided")
	}
	recordOnItem(t, run, TriageDecisionRescope, stoppedAt.Add(10*time.Minute))
	standing, decided := standingFor(t, run, stoppedAt.Add(20*time.Minute))
	if !decided || standing.Source != StopDecisionOnItemRecord || standing.Decision.Decision != TriageDecisionRescope || standing.Decision.Conversation != "chat-before" {
		t.Fatalf("standing = %+v (decided %v), want the re-scope on the item record", standing, decided)
	}

	// The run stops again: the re-scope was about the first stop and the second
	// is undecided until the decision log answers it.
	run.resume(t)
	second := stoppedAt.Add(time.Hour)
	run.stop(t, second, StopReviewBudget)
	if standing, decided := standingFor(t, run, second.Add(time.Minute)); decided {
		t.Fatalf("a decision about the first stop answers the second: %+v", standing)
	}
	run.line(t, second.Add(time.Minute))
	run.decide(t, TriageDecisionEscalate, second.Add(5*time.Minute), "development manager in conversation chat-log", nil)
	standing, decided = standingFor(t, run, second.Add(10*time.Minute))
	if !decided || standing.Source != StopDecisionInDecisionLog || standing.Decision.Decision != TriageDecisionEscalate || !standing.Holds {
		t.Fatalf("standing = %+v (decided %v), want the escalation in the decision log", standing, decided)
	}
}

// Each decision recorded on a run record carries an identifier of its own; the
// same decision recorded again says nothing new and records nothing; and a
// whole save of the run keeps every recorded decision whatever its copy says.
func TestEachRecordedDecisionHasItsOwnIdentifier(t *testing.T) {
	t.Parallel()
	run, stoppedAt := stoppedListedRun(t)
	first, _ := recordOnRun(t, run, TriageDecisionWait, "waiting for the tracker", stoppedAt.Add(time.Minute))
	again, written := recordOnRun(t, run, TriageDecisionWait, "waiting for the tracker", stoppedAt.Add(2*time.Minute))
	if written || again.ID != first.ID {
		t.Fatalf("the same decision recorded again = %+v (written %v), want the first left standing", again, written)
	}
	second, written := recordOnRun(t, run, TriageDecisionRerun, "start it again from the target branch", stoppedAt.Add(3*time.Minute))
	if !written {
		t.Fatalf("a re-run over a wait was not recorded")
	}
	if first.ID == second.ID || !stopDecisionIDPattern.MatchString(first.ID) || !stopDecisionIDPattern.MatchString(second.ID) {
		t.Fatalf("identifiers %q and %q, want two distinct decision identifiers", first.ID, second.ID)
	}
	if got := len(run.state.StopDecisions); got != 2 {
		t.Fatalf("the record keeps %d decisions, want 2", got)
	}
	standing, _ := standingFor(t, run, stoppedAt.Add(4*time.Minute))
	if standing.Decision.ID != second.ID || !standing.ToCarryOut {
		t.Fatalf("standing = %+v, want the re-run, still to be carried out", standing)
	}

	// A wait naming no work does not replace the re-run still to be carried out.
	if kept, written := recordOnRun(t, run, TriageDecisionWait, "nothing to do yet", stoppedAt.Add(5*time.Minute)); written || kept.ID != second.ID {
		t.Fatalf("a bare wait over the re-run = %+v (written %v), want the re-run left standing", kept, written)
	}

	saved := run.state
	saved.StopDecisions = nil
	saved.Blocker = "a note written by the run's own worker"
	if err := run.runs.Save(saved); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	if got := reload(t, run.runs, run.state.RunID).StopDecisions; len(got) != 2 || got[0].ID != first.ID || got[1].ID != second.ID {
		t.Fatalf("after a whole save the record keeps %+v, want both decisions as recorded", got)
	}
}

// Recording refuses a decision bound to a stop the run has moved on from, and
// refuses anyone but the development manager, writing nothing either way.
func TestRecordingOnTheRunRecordIsHeldToTheStopDecisionCheck(t *testing.T) {
	t.Parallel()
	run, stoppedAt := stoppedListedRun(t)
	stale := bound(t, run.state)
	run.resume(t)
	run.stop(t, stoppedAt.Add(time.Hour), StopReviewBudget)
	_, _, err := run.runs.RecordStopDecision(context.Background(), StopDecisionRecord{
		StopDecisionRequest: StopDecisionRequest{WorkItemID: run.state.WorkItemID, RunID: run.state.RunID, Decision: TriageDecisionWait, Binding: stale, Decider: developmentManager},
		Reason:              "about the first stop", Conversation: "chat-decisions", At: stoppedAt.Add(2 * time.Hour),
	})
	var moved StateMovedError
	if !errors.As(err, &moved) {
		t.Fatalf("a decision on a replaced stop = %v, want the state moved", err)
	}
	_, _, err = run.runs.RecordStopDecision(context.Background(), StopDecisionRecord{
		StopDecisionRequest: StopDecisionRequest{WorkItemID: run.state.WorkItemID, RunID: run.state.RunID, Decision: TriageDecisionWait, Binding: bound(t, run.state), Decider: StopDecider{Role: "architect"}},
		Reason:              "not hers", Conversation: "chat-decisions", At: stoppedAt.Add(2 * time.Hour),
	})
	if err == nil {
		t.Fatalf("a decision recorded by the architect was accepted")
	}
	if got := reload(t, run.runs, run.state.RunID).StopDecisions; len(got) != 0 {
		t.Fatalf("refused decisions left %+v on the record", got)
	}
}

// counters is the item's triage record as the carry-out holds it.
func counters(t *testing.T, run *listedRun) TriageCounters {
	t.Helper()
	read, err := run.runs.Triage().Counters(run.state.WorkItemID)
	if err != nil {
		t.Fatalf("Counters() error = %v", err)
	}
	return read
}

// The carry-out's reading takes a decision on the run's own record before one
// on the item's triage record, and reads a run whose record keeps none exactly
// as the item's record answers it: a decision there about an earlier stop
// included, which the readers' own guards then find carried out.
func TestTheCarryOutReadsTheRunRecordFirstAndTheItemRecordAsBefore(t *testing.T) {
	t.Parallel()
	run, stoppedAt := stoppedListedRun(t)
	if _, decided := DecisionAboutRun(run.state, counters(t, run)); decided {
		t.Fatalf("a run nobody decided about reads as decided")
	}

	recordOnItem(t, run, TriageDecisionRescope, stoppedAt.Add(10*time.Minute))
	held := counters(t, run)
	want, _ := held.DecisionOf(run.state.RunID)
	read, decided := DecisionAboutRun(run.state, held)
	if !decided || read.OnRunRecord() || read.TriageDecision != want {
		t.Fatalf("read = %+v (decided %v), want the item record's decision exactly", read, decided)
	}

	recorded, _ := recordOnRun(t, run, TriageDecisionWait, "waiting for the tracker to answer", stoppedAt.Add(20*time.Minute))
	recordOnItem(t, run, TriageDecisionEscalate, stoppedAt.Add(30*time.Minute))
	read, decided = DecisionAboutRun(run.state, counters(t, run))
	if !decided || !read.OnRunRecord() || read.ID != recorded.ID || read.Decision != TriageDecisionWait ||
		read.RunID != run.state.RunID || read.Conversation != "chat-decisions" || !read.DecidedAt.Equal(recorded.DecidedAt) {
		t.Fatalf("read = %+v (decided %v), want the wait on the run's record", read, decided)
	}

	// The run stops again. The run's record keeps a decision only about the first
	// stop, and it is later than the item record's re-scope but earlier than its
	// escalation, so the escalation is the latest about the run.
	run.resume(t)
	second := stoppedAt.Add(time.Hour)
	run.stop(t, second, StopReviewBudget)
	run.state = reload(t, run.runs, run.state.RunID)
	read, decided = DecisionAboutRun(run.state, counters(t, run))
	if !decided || read.OnRunRecord() || read.Decision != TriageDecisionEscalate {
		t.Fatalf("after a second stop, read = %+v (decided %v), want the item record's later escalation", read, decided)
	}
	// Against an item record holding only the earlier re-scope, the run record's
	// wait about the first stop is the latest about the run.
	read, decided = DecisionAboutRun(run.state, held)
	if !decided || !read.OnRunRecord() || read.ID != recorded.ID {
		t.Fatalf("read = %+v (decided %v), want the run record's wait over the older re-scope", read, decided)
	}
}
