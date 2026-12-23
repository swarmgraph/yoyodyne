package orchestrator

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// The carry-out of repairs and re-runs, re-run claims, replaced re-runs and
// repair continuation read the decision standing about a stopped run through
// the one reading, runstate.Store.StandingStopDecision: the run's own record
// first, and the older records where the run's record has no decision for the
// stop. Each is driven here by a decision on the run's record and by one held
// only in the item's record.

const (
	// onRunReasoning and onRunConversation are what a decision recorded on the
	// run's own record carries, so a test can tell it from the item record's.
	onRunReasoning    = "recorded on the run's own record: the reviewer's findings are narrow"
	onRunConversation = "chat-on-the-run"
)

// recordOnRunRecord records a decision on the stopped run's own record through
// the one recording function, bound to the run's latest stop as the list shows
// it.
func recordOnRunRecord(t *testing.T, runs *runstate.Store, decision string, at time.Time) runstate.RecordedStopDecision {
	t.Helper()
	state, err := runs.Load(docketedRunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	binding, found := runstate.BindingOf(state)
	if !found {
		t.Fatalf("run %s keeps no stop for a decision to answer", docketedRunID)
	}
	record := runstate.StopDecisionRecord{
		StopDecisionRequest: runstate.StopDecisionRequest{
			WorkItemID: docketedItem,
			RunID:      docketedRunID,
			Decision:   decision,
			Binding:    &binding,
			Decider:    runstate.StopDecider{Role: domain.RoleDevelopmentManager},
		},
		Reason:       onRunReasoning,
		Conversation: onRunConversation,
		Turn:         9,
		At:           at,
	}
	if decision == runstate.TriageDecisionRepair {
		record.Attempts = continueGrantRounds
	}
	if decision == runstate.TriageDecisionWait {
		record.WaitsOn = "yoyodyne-ifd.428.99.31"
	}
	recorded, written, err := runs.RecordStopDecision(context.Background(), record)
	if err != nil || !written {
		t.Fatalf("RecordStopDecision(%s) = written %t, %v; want it recorded", decision, written, err)
	}
	return recorded
}

// A re-run decided on the run's own record is offered by the carry-out with
// its own reasoning and carried out, the re-run claim confirming it is the
// decision that stands; one held only in the item's record is carried out as
// before.
func TestTheCarryOutCarriesOutAReRunReadFromEitherRecord(t *testing.T) {
	t.Parallel()
	for _, onRun := range []bool{false, true} {
		harness := newRerunHarness(t, stoppedState())
		want, cite := rerunReasoning, "conversation "+decidedIn
		if onRun {
			recordOnRunRecord(t, harness.runs, runstate.TriageDecisionRerun, docketedNow.Add(time.Hour))
			want, cite = onRunReasoning, "conversation "+onRunConversation
		}
		carrying := harness.carryOut()
		task := theOneOutstanding(t, carrying)
		if task.Decision != runstate.TriageDecisionRerun || task.Reason != want {
			t.Fatalf("on the run record %t: task = %#v, want the re-run with reason %q", onRun, task, want)
		}
		carried, _, err := carrying.Carry(context.Background(), task)
		if err != nil || !carried.Carried || len(harness.started) != 1 {
			t.Fatalf("on the run record %t: carried = %#v, %v, started %d; want the re-run started once", onRun, carried, err, len(harness.started))
		}
		if reason := harness.started[0].selection.Reason; !strings.Contains(reason, want) || !strings.Contains(reason, cite) {
			t.Fatalf("on the run record %t: selection reason = %q, want it to carry %q and cite %q", onRun, reason, want, cite)
		}
	}
}

// A wait recorded in place of a re-run, on either record, leaves the carry-out
// nothing to offer, and the re-run asked for directly is refused as superseded
// with nothing claimed.
func TestAReRunSupersededOnEitherRecordIsNeitherOfferedNorClaimed(t *testing.T) {
	t.Parallel()
	for _, onRun := range []bool{false, true} {
		harness := newRerunHarness(t, stoppedState())
		if onRun {
			recordOnRunRecord(t, harness.runs, runstate.TriageDecisionWait, docketedNow.Add(time.Hour))
		} else {
			replaceWithWait(t, harness.runs, docketedNow.Add(time.Hour))
		}
		outstanding, err := harness.carryOut().Outstanding()
		if err != nil || len(outstanding) != 0 {
			t.Fatalf("on the run record %t: outstanding = %#v, %v; want nothing offered past the wait", onRun, outstanding, err)
		}
		_, err = harness.rerunner().Rerun(context.Background(), rerunRequest())
		if cause := carryOutCause(err); cause != triage.CarryOutDecisionSuperseded {
			t.Fatalf("on the run record %t: Rerun() cause = %q (%v), want the re-run refused as superseded", onRun, cause, err)
		}
		if len(harness.started) != 0 {
			t.Fatalf("on the run record %t: started = %#v, want nothing started", onRun, harness.started)
		}
		if _, claimed, err := harness.reruns.Find(triage.Key(triage.ClassStoppedRun, docketedRunID)); err != nil || claimed {
			t.Fatalf("on the run record %t: claimed = %t, %v; want no re-run claimed", onRun, claimed, err)
		}
	}
}

// A re-run replaced between the carry-out reading it and taking its claim, by a
// decision on either record, starts nothing: the claim reads both records again
// under the item's triage lock and finds the replacement.
func TestAReRunReplacedOnEitherRecordAsItsRunStartsStartsNothing(t *testing.T) {
	t.Parallel()
	for _, onRun := range []bool{false, true} {
		harness := newRerunHarness(t, stoppedState())
		replace := func() { replaceWithWait(t, harness.runs, docketedNow.Add(time.Hour)) }
		if onRun {
			replace = func() { recordOnRunRecord(t, harness.runs, runstate.TriageDecisionWait, docketedNow.Add(time.Hour)) }
		}
		decisions := &replacingDecisions{RerunDecisions: harness.runs.Triage(), replace: replace}
		rerunner := harness.rerunner()
		rerunner.Decisions = decisions

		result, err := rerunner.Rerun(context.Background(), rerunRequest())
		if cause := carryOutCause(err); cause != triage.CarryOutDecisionSuperseded {
			t.Fatalf("on the run record %t: cause = %q (%v), want the replaced re-run refused as superseded", onRun, cause, err)
		}
		if decisions.locks != 1 || result.Started || len(harness.started) != 0 {
			t.Fatalf("on the run record %t: locks %d, started %t / %#v; want one lock and nothing started", onRun, decisions.locks, result.Started, harness.started)
		}
		if _, claimed, err := harness.reruns.Find(triage.Key(triage.ClassStoppedRun, docketedRunID)); err != nil || claimed {
			t.Fatalf("on the run record %t: claimed = %t, %v; want no re-run claimed", onRun, claimed, err)
		}
	}
}

// A repair decided on the run's own record over the item record's repair is
// the one continued, and its reasoning and citation are what the continuation
// records; the item record's repair alone is continued as before.
func TestARepairContinuesOnTheDecisionReadFromEitherRecord(t *testing.T) {
	t.Parallel()
	for _, onRun := range []bool{false, true} {
		harness := newContinueHarness(t, continuableState())
		want, cite := rerunReasoning, "conversation "+decidedIn
		if onRun {
			recordOnRunRecord(t, harness.runs, runstate.TriageDecisionRepair, docketedNow.Add(time.Hour))
			want, cite = onRunReasoning, "conversation "+onRunConversation
		}
		result, err := harness.continuer().Continue(context.Background(), continueRequest())
		if err != nil || !result.Continued || len(harness.started) != 1 {
			t.Fatalf("on the run record %t: Continue() = continued %t, %v, started %d; want the run continued once", onRun, result.Continued, err, len(harness.started))
		}
		recorded := harness.reload(t).RepairContinuations[0]
		if !strings.Contains(recorded.Reason, want) || !strings.Contains(recorded.Reason, cite) {
			t.Fatalf("on the run record %t: continuation reason = %q, want it to carry %q and cite %q", onRun, recorded.Reason, want, cite)
		}
	}
}

// A re-run recorded in place of a repair, on either record, leaves the repair
// nothing to continue on.
func TestARepairIsRefusedOnceAReRunOnEitherRecordStandsInItsPlace(t *testing.T) {
	t.Parallel()
	for _, onRun := range []bool{false, true} {
		harness := newContinueHarness(t, continuableState())
		if onRun {
			recordOnRunRecord(t, harness.runs, runstate.TriageDecisionRerun, docketedNow.Add(time.Hour))
		} else if _, err := harness.runs.Triage().RecordRerun(context.Background(), docketedItem, triageDecided(runstate.TriageDecisionRerun, docketedRunID), docketedNow.Add(time.Hour), continueCaps); err != nil {
			t.Fatalf("RecordRerun() error = %v", err)
		}
		_, err := harness.continuer().Continue(context.Background(), continueRequest())
		if err == nil || !strings.Contains(err.Error(), `is "rerun" rather than a repair`) {
			t.Fatalf("on the run record %t: Continue() error = %v, want the repair refused for the re-run in its place", onRun, err)
		}
		if len(harness.started) != 0 || harness.tracker.Claimed {
			t.Fatalf("on the run record %t: started = %#v, claimed = %t; want nothing continued", onRun, harness.started, harness.tracker.Claimed)
		}
	}
}

// dueCheckStages is a check stage the bound stopped and the harness owes a
// continuation of; it is asked only whether one is due.
type dueCheckStages struct{ CarryOutCheckStages }

func (dueCheckStages) Due(string) (bool, error) { return true, nil }

// stopAgain takes the stopped run up again and stops it a second time, as a
// continuation that stopped at its checks leaves it.
func stopAgain(t *testing.T, runs *runstate.Store, at time.Time) {
	t.Helper()
	state, err := runs.Load(docketedRunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	state.StopClass, state.CompletedAt, state.Blocker, state.CheckFailure = "", nil, "", nil
	state.Status = runstate.StatusRunning
	if err := runs.ReserveLive(context.Background(), state, 4); err != nil {
		t.Fatalf("ReserveLive() error = %v", err)
	}
	if state, err = runs.Load(docketedRunID); err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	state.Status = runstate.StatusFailed
	state.StopClass = runstate.StopReviewBudget
	state.UpdatedAt = at
	state.CompletedAt = &at
	state.Blocker = "Yoyodyne stopped this item: the check stage stopped under load."
	if err := runs.Save(state); err != nil {
		t.Fatalf("Save() of the second stop error = %v", err)
	}
}

// The harness's own continuation of a stop at its checks is held back by a
// decision about that stop, on either record, and not by a decision the run's
// own record keeps about an earlier stop: a decision about one stop never
// answers a later one.
func TestOnlyADecisionAboutTheCurrentStopHoldsBackTheHarnessContinuationAtItsChecks(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name   string
		decide func(t *testing.T, runs *runstate.Store)
		held   bool
	}{
		{name: "nothing decided"},
		{name: "a wait on the run record about the earlier stop", decide: func(t *testing.T, runs *runstate.Store) {
			recordOnRunRecord(t, runs, runstate.TriageDecisionWait, docketedNow)
			stopAgain(t, runs, docketedNow.Add(time.Hour))
		}},
		{name: "a wait on the run record about this stop", held: true, decide: func(t *testing.T, runs *runstate.Store) {
			stopAgain(t, runs, docketedNow.Add(time.Hour))
			recordOnRunRecord(t, runs, runstate.TriageDecisionWait, docketedNow.Add(2*time.Hour))
		}},
		{name: "a wait held only on the item record", held: true, decide: func(t *testing.T, runs *runstate.Store) {
			replaceWithWait(t, runs, docketedNow)
		}},
	} {
		harness := newDocketedHarness(t, stoppedState())
		if test.decide != nil {
			test.decide(t, harness.runs)
		}
		carrying := harness.carryOut()
		carrying.CheckStages = dueCheckStages{}
		item := carrying.outstandingFor(docketedItem)
		item.standing = carrying.standingReader(docketedNow.Add(3 * time.Hour))
		entry := triage.Entry{Key: triage.Key(triage.ClassStoppedRun, docketedRunID), RunID: docketedRunID, WorkItemID: docketedItem, HarnessContinuesChecks: true}
		task, offered, err := carrying.checkStageTask(entry, item, onceRecorded(harness.runs))
		if err != nil {
			t.Fatalf("%s: checkStageTask() error = %v", test.name, err)
		}
		if offered == test.held {
			t.Fatalf("%s: offered = %t (%#v), want held back %t", test.name, offered, task, test.held)
		}
	}
}

// A wait naming no work, recorded over a repair still to be carried out, is
// written by the development manager's conversation to both older records: the
// item's triage record keeps the repair standing under it, and the docket's
// decision log takes the wait. The carry-out reads the repair from the item's
// record as before, offers it, and carries it out.
func TestABareWaitOverARepairInTheRealDecisionLogLeavesTheRepairToCarryOut(t *testing.T) {
	t.Parallel()
	state := continuableState()
	harness := newContinueHarness(t, state)
	waitAt := docketedNow.Add(time.Hour)
	waited := triageDecided(runstate.TriageDecisionWait, docketedRunID)
	waited.DecidedAt = waitAt
	kept, err := harness.runs.RecordTriageDecision(context.Background(), docketedItem, waited, waitAt)
	if err != nil {
		t.Fatalf("RecordTriageDecision(wait) error = %v", err)
	}
	if standing, _ := kept.DecisionOf(docketedRunID); standing.Decision != runstate.TriageDecisionRepair {
		t.Fatalf("the item record holds %q, want the repair kept standing under the wait", standing.Decision)
	}
	decisionLog, err := runstate.NewDocketStore(harness.root, "yoyodyne")
	if err != nil {
		t.Fatalf("NewDocketStore() error = %v", err)
	}
	// The stop's line, as the docket the harness keeps it on wrote it.
	if _, err := decisionLog.RecordOnce(harness.docket.Entries()[0]); err != nil {
		t.Fatalf("RecordOnce() on the real docket error = %v", err)
	}
	if recorded, err := decisionLog.Decide(triage.Closure{
		SchemaVersion: triage.ClosureSchemaVersion,
		Key:           triage.Key(triage.ClassStoppedRun, docketedRunID),
		ProductID:     "yoyodyne",
		RunID:         docketedRunID,
		WorkItemID:    docketedItem,
		Decision:      runstate.TriageDecisionWait,
		Reason:        "waiting for the tracker to answer",
		DecidedBy:     "the development manager in conversation " + decidedIn,
		ClosedAt:      waitAt,
	}); err != nil || !recorded {
		t.Fatalf("Decide(wait) = recorded %t, %v; want the wait in the decision log", recorded, err)
	}
	if closures, err := decisionLog.Closures(); err != nil || len(closures[triage.Key(triage.ClassStoppedRun, docketedRunID)]) == 0 {
		t.Fatalf("decision log = %v, %v; want the wait written to it", closures, err)
	}

	carrying := harness.carryOut()
	carrying.Repairer = harness.continuer()
	task := theOneOutstanding(t, carrying)
	if task.Decision != runstate.TriageDecisionRepair {
		t.Fatalf("task = %#v, want the repair the item record keeps standing", task)
	}
	carried, _, err := carrying.Carry(context.Background(), task)
	if err != nil || !carried.Carried || len(harness.started) != 1 {
		t.Fatalf("carried = %#v, %v, started %d; want the repair carried out once", carried, err, len(harness.started))
	}
}
