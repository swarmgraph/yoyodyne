package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// replacingDecisions is the item's triage record with a decision recorded about
// the stopped run just before the re-run takes the item's triage lock: after the
// re-run has read its decision and before it claims, which is the moment a
// replacement used to slip through.
type replacingDecisions struct {
	RerunDecisions
	replace func()
	locks   int
}

func (d *replacingDecisions) LockCounters(ctx context.Context, workItemID string) (runstate.TriageCounters, func(), error) {
	d.locks++
	if d.replace != nil {
		d.replace()
		d.replace = nil
	}
	return d.RerunDecisions.LockCounters(ctx, workItemID)
}

// replaceWithWait records a wait on other work about the stopped run, which
// replaces the re-run decided about it.
func replaceWithWait(t *testing.T, runs *runstate.Store, at time.Time) {
	t.Helper()
	waited := triageDecided(runstate.TriageDecisionWait, docketedRunID)
	waited.WaitsOn = "yoyodyne-ifd.428.99.31"
	if _, err := runs.RecordTriageDecision(context.Background(), docketedItem, waited, at); err != nil {
		t.Fatalf("RecordTriageDecision() error = %v", err)
	}
}

// A re-run decision replaced at the moment its re-run starts starts nothing: the
// re-run confirms under the item's triage lock that its decision still stands,
// finds the replacement, and claims nothing. The replacement gave the re-run's
// allowance back once, and nothing gives it back again.
func TestAReRunDecisionReplacedAsItsRunStartsStartsNothing(t *testing.T) {
	t.Parallel()

	harness := newRerunHarness(t, stoppedState())
	decisions := &replacingDecisions{
		RerunDecisions: harness.runs.Triage(),
		replace:        func() { replaceWithWait(t, harness.runs, docketedNow.Add(time.Hour)) },
	}
	rerunner := harness.rerunner()
	rerunner.Decisions = decisions

	result, err := rerunner.Rerun(context.Background(), rerunRequest())
	if err == nil {
		t.Fatal("Rerun() error = nil, want the replaced decision refused")
	}
	if cause := carryOutCause(err); cause != triage.CarryOutDecisionSuperseded {
		t.Fatalf("cause = %q (%v), want the decision recorded as superseded", cause, err)
	}
	if decisions.locks != 1 {
		t.Fatalf("triage lock taken %d time(s), want once before the claim", decisions.locks)
	}
	if result.Started || len(harness.started) != 0 {
		t.Fatalf("started = %t / %#v, want no run started on a replaced decision", result.Started, harness.started)
	}
	if _, claimed, err := harness.reruns.Find(triage.Key(triage.ClassStoppedRun, docketedRunID)); err != nil || claimed {
		t.Fatalf("claimed = %t, error = %v, want no re-run claimed and none given back", claimed, err)
	}

	counters, err := harness.runs.Triage().Counters(docketedItem)
	if err != nil {
		t.Fatalf("Counters() error = %v", err)
	}
	if counters.Reruns != 0 {
		t.Fatalf("re-runs = %d, want the replaced re-run's one allowance given back exactly once", counters.Reruns)
	}
	standing, _ := counters.DecisionOf(docketedRunID)
	if standing.Decision != runstate.TriageDecisionWait || standing.Replaces == nil ||
		standing.Replaces.Allowance != runstate.RerunAllowanceGivenBack {
		t.Fatalf("standing = %#v, want the wait naming the re-run it replaced and its allowance given back", standing)
	}

	// With the allowance back, the re-run decided again spends one and is not
	// refused by the cap of one: it was given back once, not twice and not never.
	again, err := harness.runs.Triage().RecordRerun(context.Background(), docketedItem,
		triageDecided(runstate.TriageDecisionRerun, docketedRunID), docketedNow.Add(2*time.Hour), rerunCaps)
	if err != nil || again.Reruns != 1 {
		t.Fatalf("RecordRerun() = %d re-run(s), %v; want the re-run decided again within the cap", again.Reruns, err)
	}
}

// A re-run decided again in place of the one being carried out is a different
// decision, and the carry-out that read the first starts nothing; the next one
// carries out the decision that stands.
func TestAReRunDecidedAgainAsItsRunStartsLeavesTheNewDecisionToCarryOut(t *testing.T) {
	t.Parallel()

	harness := newRerunHarness(t, stoppedState())
	rerunner := harness.rerunner()
	rerunner.Decisions = &replacingDecisions{
		RerunDecisions: harness.runs.Triage(),
		replace: func() {
			if _, err := harness.runs.Triage().RecordRerun(context.Background(), docketedItem,
				triageDecided(runstate.TriageDecisionRerun, docketedRunID), docketedNow.Add(time.Hour), rerunCaps); err != nil {
				t.Fatalf("RecordRerun() error = %v", err)
			}
		},
	}

	if _, err := rerunner.Rerun(context.Background(), rerunRequest()); carryOutCause(err) != triage.CarryOutDecisionSuperseded {
		t.Fatalf("Rerun() error = %v, want the earlier decision refused as superseded", err)
	}
	if len(harness.started) != 0 {
		t.Fatalf("started = %#v, want nothing started on the decision that was replaced", harness.started)
	}

	result, err := rerunner.Rerun(context.Background(), rerunRequest())
	if err != nil || !result.Started || len(harness.started) != 1 {
		t.Fatalf("Rerun() = started %t, %v; want the decision that stands carried out", result.Started, err)
	}
	counters, err := harness.runs.Triage().Counters(docketedItem)
	if err != nil || counters.Reruns != 1 {
		t.Fatalf("re-runs = %d, %v; want one re-run spent for the one run started", counters.Reruns, err)
	}
}

// A decision recorded once the re-run has claimed finds the claim and leaves the
// allowance spent, because the re-run it replaces did start.
func TestADecisionRecordedAfterTheReRunClaimedKeepsTheAllowanceSpent(t *testing.T) {
	t.Parallel()

	harness := newRerunHarness(t, stoppedState())
	rerunner := harness.rerunner()
	start := rerunner.Start
	rerunner.Start = func(ctx context.Context, workItemID string, selection runstate.Selection) (Outcome, error) {
		replaceWithWait(t, harness.runs, docketedNow.Add(time.Hour))
		return start(ctx, workItemID, selection)
	}

	result, err := rerunner.Rerun(context.Background(), rerunRequest())
	if err != nil || !result.Started || len(harness.started) != 1 {
		t.Fatalf("Rerun() = started %t, %v; want the re-run started", result.Started, err)
	}
	counters, err := harness.runs.Triage().Counters(docketedItem)
	if err != nil {
		t.Fatalf("Counters() error = %v", err)
	}
	if standing, _ := counters.DecisionOf(docketedRunID); counters.Reruns != 1 || standing.Replaces != nil {
		t.Fatalf("re-runs = %d, replaces = %#v; want the started re-run's allowance kept", counters.Reruns, standing.Replaces)
	}
}

// A decision nothing replaced is carried out as before: the lock is taken once,
// the claim is taken under it, and the run starts.
func TestAReRunDecisionUnchangedAsItsRunStartsStartsTheRun(t *testing.T) {
	t.Parallel()

	harness := newRerunHarness(t, stoppedState())
	decisions := &replacingDecisions{RerunDecisions: harness.runs.Triage()}
	rerunner := harness.rerunner()
	rerunner.Decisions = decisions

	result, err := rerunner.Rerun(context.Background(), rerunRequest())
	if err != nil {
		t.Fatalf("Rerun() error = %v", err)
	}
	if decisions.locks != 1 || !result.Started || len(harness.started) != 1 || harness.started[0].workItemID != docketedItem {
		t.Fatalf("locks = %d, started = %t / %#v; want the decision confirmed once and the item run", decisions.locks, result.Started, harness.started)
	}
	if _, claimed, err := harness.reruns.Find(triage.Key(triage.ClassStoppedRun, docketedRunID)); err != nil || !claimed {
		t.Fatalf("claimed = %t, error = %v, want the stoppage's re-run claimed", claimed, err)
	}
	counters, err := harness.runs.Triage().Counters(docketedItem)
	if err != nil || counters.Reruns != 1 {
		t.Fatalf("re-runs = %d, %v; want the one re-run spent", counters.Reruns, err)
	}
}
