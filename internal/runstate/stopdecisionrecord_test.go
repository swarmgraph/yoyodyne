package runstate

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/triage"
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

// A stop whose run record carries no decision is read from the older records.
// A run whose own record keeps no decision at all is read from them as every
// reader read them before decisions were kept on run records: the item's
// latest decision about the run stands wherever that record holds one, after a
// later stop and beside a later decision in the docket's log, and the log is
// read only where the item's record holds none
// (TestADecisionAboutAnEarlierStopAnswersNoLaterOneOnceTheRunRecordKeepsOne is
// the run whose record does keep one).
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

	// The run stops again, and the log takes a later escalation. Its own record
	// keeps no decision, so the item record's re-scope is read as before.
	run.resume(t)
	second := stoppedAt.Add(time.Hour)
	run.stop(t, second, StopReviewBudget)
	run.line(t, second.Add(time.Minute))
	run.decide(t, TriageDecisionEscalate, second.Add(5*time.Minute), "development manager in conversation chat-log", nil)
	if standing, decided := standingFor(t, run, second.Add(10*time.Minute)); !decided || standing.Source != StopDecisionOnItemRecord || standing.Decision.Decision != TriageDecisionRescope {
		t.Fatalf("after a second stop, standing = %+v (decided %v), want the item record's re-scope read as before", standing, decided)
	}

	// A run whose item record holds no decision about it is read from the log.
	logged, loggedAt := stoppedListedRun(t)
	logged.line(t, loggedAt.Add(time.Minute))
	logged.decide(t, TriageDecisionEscalate, loggedAt.Add(5*time.Minute), "development manager in conversation chat-log", nil)
	standing, decided = standingFor(t, logged, loggedAt.Add(10*time.Minute))
	if !decided || standing.Source != StopDecisionInDecisionLog || standing.Decision.Decision != TriageDecisionEscalate || !standing.Holds {
		t.Fatalf("standing = %+v (decided %v), want the escalation in the decision log", standing, decided)
	}
}

// A wait naming no work, recorded over a repair still to be carried out, leaves
// the repair standing on the item's record while the docket's log takes the
// wait, as the development manager's conversation records it. Read as before,
// the repair is what stands and is still to be carried out.
func TestABareWaitInTheLogLeavesTheItemRecordsRepairStanding(t *testing.T) {
	t.Parallel()
	run, stoppedAt := stoppedListedRun(t)
	ctx := context.Background()
	repairAt := stoppedAt.Add(10 * time.Minute)
	if _, err := run.runs.Triage().GrantRepair(ctx, run.state.WorkItemID, TriageDecision{
		Decision: TriageDecisionRepair, RunID: run.state.RunID, Reason: "the findings are narrow",
		DecidedBy: "development-manager", Conversation: "chat-before", Turn: 3,
	}, 2, repairAt, TriageCaps{ReviewRounds: 6, RepairGrants: 1, Reruns: 1, MergeRearms: 2}); err != nil {
		t.Fatalf("GrantRepair() error = %v", err)
	}
	waitAt := stoppedAt.Add(20 * time.Minute)
	kept, err := run.runs.RecordTriageDecision(ctx, run.state.WorkItemID, TriageDecision{
		Decision: TriageDecisionWait, RunID: run.state.RunID, Reason: "waiting for the tracker to answer",
		DecidedBy: "development-manager", Conversation: "chat-before", Turn: 4, DecidedAt: waitAt,
	}, waitAt)
	if err != nil {
		t.Fatalf("RecordTriageDecision(wait) error = %v", err)
	}
	if standing, _ := kept.DecisionOf(run.state.RunID); standing.Decision != TriageDecisionRepair {
		t.Fatalf("the item record holds %q, want the repair kept standing under the wait", standing.Decision)
	}
	run.line(t, stoppedAt.Add(time.Minute))
	run.decide(t, TriageDecisionWait, waitAt, "development manager in conversation chat-before", nil)

	standing, decided := standingFor(t, run, stoppedAt.Add(30*time.Minute))
	if !decided || standing.Source != StopDecisionOnItemRecord || standing.Decision.Decision != TriageDecisionRepair || !standing.ToCarryOut {
		t.Fatalf("standing = %+v (decided %v), want the item record's repair, still to be carried out", standing, decided)
	}
}

// Each decision recorded on a run record carries an identifier of its own; the
// same decision recorded again says nothing new and records nothing, except a
// wait, which a renewal moves (TestARenewedWaitMovesTheTimeTheListShows); and a
// whole save of the run keeps every recorded decision whatever its copy says.
func TestEachRecordedDecisionHasItsOwnIdentifier(t *testing.T) {
	t.Parallel()
	run, stoppedAt := stoppedListedRun(t)
	first, _ := recordOnRun(t, run, TriageDecisionRescope, "split out what was out of scope", stoppedAt.Add(time.Minute))
	again, written := recordOnRun(t, run, TriageDecisionRescope, "split out what was out of scope", stoppedAt.Add(2*time.Minute))
	if written || again.ID != first.ID {
		t.Fatalf("the same decision recorded again = %+v (written %v), want the first left standing", again, written)
	}
	second, written := recordOnRun(t, run, TriageDecisionRerun, "start it again from the target branch", stoppedAt.Add(3*time.Minute))
	if !written {
		t.Fatalf("a re-run over a rescope was not recorded")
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

// A decision held only in the item's triage record is read whole, exactly as
// that record keeps it, whatever its word: a decision about a run in flight,
// which answers no stop, included.
func TestADecisionHeldOnlyOnTheItemRecordIsReadWholeAsBefore(t *testing.T) {
	t.Parallel()
	run, stoppedAt := stoppedListedRun(t)
	for _, word := range []string{TriageDecisionRescope, TriageDecisionStop} {
		at := stoppedAt.Add(10 * time.Minute)
		if word == TriageDecisionStop {
			at = stoppedAt.Add(20 * time.Minute)
		}
		recordOnItem(t, run, word, at)
		held, err := run.runs.Triage().Counters(run.state.WorkItemID)
		if err != nil {
			t.Fatalf("Counters() error = %v", err)
		}
		want, _ := held.DecisionOf(run.state.RunID)
		standing, decided := standingFor(t, run, at.Add(time.Minute))
		if !decided || standing.Source != StopDecisionOnItemRecord || standing.TriageDecision() != want {
			t.Fatalf("%s: standing = %+v (decided %v), want the item record's decision %+v whole", word, standing.TriageDecision(), decided, want)
		}
	}
}

// Once the run's own record keeps a decision, a decision answers only the stop
// it was made about: the run record's wait about the first stop answers none
// after it, nor does the item record's re-scope made before the second stop;
// one made on the item record after the second stop does.
func TestADecisionAboutAnEarlierStopAnswersNoLaterOneOnceTheRunRecordKeepsOne(t *testing.T) {
	t.Parallel()
	run, stoppedAt := stoppedListedRun(t)
	recordOnItem(t, run, TriageDecisionRescope, stoppedAt.Add(10*time.Minute))
	recorded, _ := recordOnRun(t, run, TriageDecisionWait, "waiting for the tracker to answer", stoppedAt.Add(20*time.Minute))
	standing, decided := standingFor(t, run, stoppedAt.Add(30*time.Minute))
	if !decided || standing.Source != StopDecisionOnRunRecord || standing.Decision.ID != recorded.ID {
		t.Fatalf("standing = %+v (decided %v), want the wait on the run's record", standing, decided)
	}
	if got := standing.TriageDecision(); got.RunID != run.state.RunID || got.Decision != TriageDecisionWait || got.Conversation != "chat-decisions" || !got.DecidedAt.Equal(recorded.DecidedAt) {
		t.Fatalf("TriageDecision() = %+v, want the wait in the item record's shape", got)
	}

	run.resume(t)
	second := stoppedAt.Add(time.Hour)
	run.stop(t, second, StopReviewBudget)
	run.state = reload(t, run.runs, run.state.RunID)
	if standing, decided := standingFor(t, run, second.Add(time.Minute)); decided {
		t.Fatalf("a decision about the first stop answers the second: %+v", standing)
	}
	recordOnItem(t, run, TriageDecisionEscalate, second.Add(5*time.Minute))
	standing, decided = standingFor(t, run, second.Add(10*time.Minute))
	if !decided || standing.Source != StopDecisionOnItemRecord || standing.Decision.Decision != TriageDecisionEscalate {
		t.Fatalf("standing = %+v (decided %v), want the item record's escalation made after the second stop", standing, decided)
	}
}

// Read as before, a closure the harness wrote to the decision log about the
// stop does not stand in place of the item record's decision: the readers that
// act on a decision never read the harness's closures as one.
func TestAHarnessClosureInTheLogDoesNotReplaceTheItemRecordsDecision(t *testing.T) {
	t.Parallel()
	run, stoppedAt := stoppedListedRun(t)
	recordOnItem(t, run, TriageDecisionRescope, stoppedAt.Add(10*time.Minute))
	run.line(t, stoppedAt.Add(time.Minute))
	run.decide(t, triage.SupersededByLaterRunDecision, stoppedAt.Add(20*time.Minute), "the harness", nil)
	standing, decided := standingFor(t, run, stoppedAt.Add(30*time.Minute))
	if !decided || standing.Source != StopDecisionOnItemRecord || standing.Decision.Decision != TriageDecisionRescope {
		t.Fatalf("standing = %+v (decided %v), want the item record's re-scope", standing, decided)
	}
}

// A wait recorded again over the same wait renews it: the wait standing for the
// stop is the later one, so the time the list shows moves rather than the
// renewal being dropped.
func TestARenewedWaitMovesTheTimeTheListShows(t *testing.T) {
	t.Parallel()
	run, stoppedAt := stoppedListedRun(t)
	first, written := recordOnRun(t, run, TriageDecisionWait, "waiting for the tracker to answer", stoppedAt.Add(10*time.Minute))
	if !written {
		t.Fatal("the first wait was not recorded")
	}
	renewed, written := recordOnRun(t, run, TriageDecisionWait, "waiting for the tracker to answer", stoppedAt.Add(40*time.Minute))
	if !written {
		t.Fatal("the renewed wait was dropped with nothing said")
	}
	standing, decided := standingFor(t, run, stoppedAt.Add(45*time.Minute))
	if !decided || standing.Decision.ID != renewed.ID || standing.Decision.ID == first.ID ||
		!standing.Decision.DecidedAt.Equal(stoppedAt.Add(40*time.Minute).UTC()) {
		t.Fatalf("standing = %+v (decided %v), want the renewed wait, dated when it was renewed", standing, decided)
	}
}
