package runstate

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/triage"
)

var spendCaps = TriageCaps{ReviewRounds: 8, RepairGrants: 3, Reruns: 2, MergeRearms: 1}

// onRun is a decision of hers answering the run's latest stop, to be kept on
// the run's own record.
func onRun(t *testing.T, run *listedRun, decision string) TriageDecision {
	t.Helper()
	decided := triageDecided(decision, run.state.RunID)
	decided.Answer = &StopAnswer{Binding: *bound(t, run.state), Decider: developmentManager}
	return decided
}

func itemRecord(t *testing.T, run *listedRun) TriageCounters {
	t.Helper()
	counters, err := run.runs.Triage().Counters(run.state.WorkItemID)
	if err != nil {
		t.Fatalf("Counters() error = %v", err)
	}
	return counters
}

// standingOnRecord is the decision the run's own record keeps about its latest
// stop.
func standingOnRecord(t *testing.T, run *listedRun) (RecordedStopDecision, bool) {
	t.Helper()
	state := reload(t, run.runs, run.state.RunID)
	stop, _ := state.LatestStop()
	return state.StopDecisionOf(stop)
}

// A decision answering the stop of a run that has a run record is kept on that
// record, and nothing of it reaches the item's list of decisions or the list's
// decision log; the list reads it there and the entry is settled.
func TestADecisionOnAStopIsKeptOnTheRunRecordAlone(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	run, stoppedAt := stoppedListedRun(t)
	run.line(t, stoppedAt.Add(time.Second))

	granted, err := run.runs.Triage().GrantRepairExactly(ctx, run.state.WorkItemID, onRun(t, run, TriageDecisionRepair), 2, stoppedAt.Add(time.Minute), spendCaps)
	if err != nil {
		t.Fatalf("GrantRepairExactly() error = %v", err)
	}
	if granted.Counters.RepairGrants != 1 || granted.Counters.CommittedRounds != 2 || len(granted.Counters.Decisions) != 0 {
		t.Fatalf("item record = %+v, want the grant spent and no decision kept on it", granted.Counters)
	}
	recorded, found := standingOnRecord(t, run)
	if !found || recorded.Decision != TriageDecisionRepair || recorded.Attempts != 2 || recorded.DecidedBy != string(developmentManager.Role) {
		t.Fatalf("run record keeps %+v (%v), want the repair of two attempts", recorded, found)
	}
	closures, err := run.docket.Closures()
	if err != nil {
		t.Fatalf("Closures() error = %v", err)
	}
	if len(closures) != 0 {
		t.Fatalf("decision log = %+v, want nothing written to it", closures)
	}
	listed, err := run.docket.List()
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	for _, entry := range listed {
		if entry.RunID == run.state.RunID && (entry.Closed == nil || entry.Closed.Decision != TriageDecisionRepair) {
			t.Fatalf("entry %s closed by %+v, want the repair on the run's record", entry.Key, entry.Closed)
		}
	}
}

// A decision replacing a repair kept on the run's record gives back the rounds
// the repair reserved and drops the harness's finding about it, as replacing
// one kept on the item's record did.
func TestReplacingARepairOnTheRunRecordReleasesItsRoundsAndDropsItsFinding(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	run, stoppedAt := stoppedListedRun(t)
	decidedAt := stoppedAt.Add(time.Minute)
	if _, err := run.runs.Triage().GrantRepairExactly(ctx, run.state.WorkItemID, onRun(t, run, TriageDecisionRepair), 2, decidedAt, spendCaps); err != nil {
		t.Fatalf("GrantRepairExactly() error = %v", err)
	}
	refusal := TriageCarryOut{
		RunID: run.state.RunID, Decision: TriageDecisionRepair, DecidedAt: decidedAt,
		Gate: TriageGateCapacity, Refusal: "every developer slot is occupied", Clears: "a developer slot freeing", Waiting: true,
	}
	if _, err := run.runs.Triage().RecordCarryOutRefusal(ctx, run.state.WorkItemID, refusal, decidedAt.Add(time.Minute)); err != nil {
		t.Fatalf("RecordCarryOutRefusal() error = %v", err)
	}
	if _, found := itemRecord(t, run).CarryOutOf(run.state.RunID); !found {
		t.Fatal("the finding about the repair was not kept")
	}

	waited := onRun(t, run, TriageDecisionWait)
	waited.WaitsOn = "yoyodyne-ifd.900"
	counters, err := run.runs.RecordTriageDecision(ctx, run.state.WorkItemID, waited, decidedAt.Add(time.Hour))
	if err != nil {
		t.Fatalf("RecordTriageDecision() error = %v", err)
	}
	if counters.CommittedRounds != 0 || counters.Replaced == nil || counters.Replaced.Decision != TriageDecisionRepair {
		t.Fatalf("item record = %+v, want the repair's two rounds given back and the repair named as replaced", counters)
	}
	if _, found := itemRecord(t, run).CarryOutOf(run.state.RunID); found {
		t.Fatal("the finding about the replaced repair was kept beside the wait")
	}
	if recorded, _ := standingOnRecord(t, run); recorded.Decision != TriageDecisionWait || recorded.WaitsOn != "yoyodyne-ifd.900" {
		t.Fatalf("run record keeps %+v, want the wait", recorded)
	}
}

// A repair decided again over a repair on the run's record carries the rounds
// the first reserved, so a decision replacing it later releases both.
func TestARepairOverARepairOnTheRunRecordCarriesItsRounds(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	run, stoppedAt := stoppedListedRun(t)
	for index, at := range []time.Time{stoppedAt.Add(time.Minute), stoppedAt.Add(2 * time.Minute)} {
		repair := onRun(t, run, TriageDecisionRepair)
		repair.Reason += string(rune('a' + index))
		if _, err := run.runs.Triage().GrantRepairExactly(ctx, run.state.WorkItemID, repair, 2, at, spendCaps); err != nil {
			t.Fatalf("GrantRepairExactly() error = %v", err)
		}
	}
	if recorded, _ := standingOnRecord(t, run); recorded.Attempts != 4 {
		t.Fatalf("second repair reserves %d rounds, want both grants' four", recorded.Attempts)
	}
	rescoped := onRun(t, run, TriageDecisionRescope)
	counters, err := run.runs.RecordTriageDecision(ctx, run.state.WorkItemID, rescoped, stoppedAt.Add(time.Hour))
	if err != nil {
		t.Fatalf("RecordTriageDecision() error = %v", err)
	}
	if counters.CommittedRounds != 0 {
		t.Fatalf("committed = %d, want every reserved round given back", counters.CommittedRounds)
	}
}

// A re-run on the run's record that the harness has not started gives its
// allowance back when a decision replaces it; a re-run decided again over it
// stands on what the first spent; and once it is claimed, a replacement keeps
// the allowance spent.
func TestAReRunOnTheRunRecordReplacedBeforeItStartedGivesItsAllowanceBack(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	run, stoppedAt := stoppedListedRun(t)
	decidedAt := stoppedAt.Add(time.Minute)
	if counters, err := run.runs.Triage().RecordRerun(ctx, run.state.WorkItemID, onRun(t, run, TriageDecisionRerun), decidedAt, spendCaps); err != nil || counters.Reruns != 1 {
		t.Fatalf("RecordRerun() = %d re-run(s), %v", counters.Reruns, err)
	}
	again := onRun(t, run, TriageDecisionRerun)
	again.Reason = "the same re-run, said again"
	counters, err := run.runs.Triage().RecordRerun(ctx, run.state.WorkItemID, again, decidedAt.Add(time.Minute), spendCaps)
	if err != nil || counters.Reruns != 1 {
		t.Fatalf("RecordRerun() again = %d re-run(s), %v; want it to stand on the first one's", counters.Reruns, err)
	}
	if recorded, _ := standingOnRecord(t, run); recorded.Replaces == nil || recorded.Replaces.Allowance != RerunAllowanceCarriedOver {
		t.Fatalf("run record keeps %+v, want the re-run naming the one it carried over", recorded)
	}

	escalated := onRun(t, run, TriageDecisionEscalate)
	escalated.EscalatedTo = "architect"
	counters, err = run.runs.RecordTriageDecision(ctx, run.state.WorkItemID, escalated, decidedAt.Add(time.Hour))
	if err != nil {
		t.Fatalf("RecordTriageDecision() error = %v", err)
	}
	recorded, _ := standingOnRecord(t, run)
	if counters.Reruns != 0 || recorded.Replaces == nil || recorded.Replaces.Allowance != RerunAllowanceGivenBack || recorded.EscalatedTo != "architect" {
		t.Fatalf("re-runs = %d, run record %+v; want the allowance given back and the escalation naming the re-run it replaced", counters.Reruns, recorded)
	}

	if _, err := run.runs.Triage().RecordRerun(ctx, run.state.WorkItemID, onRun(t, run, TriageDecisionRerun), decidedAt.Add(2*time.Hour), spendCaps); err != nil {
		t.Fatalf("RecordRerun() error = %v", err)
	}
	if _, err := run.runs.Reruns().Claim(ctx, Rerun{
		DocketKey: triage.Key(triage.ClassStoppedRun, run.state.RunID), PriorRunID: run.state.RunID,
		WorkItemID: run.state.WorkItemID, Reason: "claimed", ClaimedAt: decidedAt.Add(3 * time.Hour),
	}); err != nil {
		t.Fatalf("Claim() error = %v", err)
	}
	waited := onRun(t, run, TriageDecisionWait)
	waited.WaitsOn = "yoyodyne-ifd.900"
	counters, err = run.runs.RecordTriageDecision(ctx, run.state.WorkItemID, waited, decidedAt.Add(4*time.Hour))
	if err != nil {
		t.Fatalf("RecordTriageDecision() error = %v", err)
	}
	if recorded, _ := standingOnRecord(t, run); counters.Reruns != 1 || recorded.Replaces != nil {
		t.Fatalf("re-runs = %d, run record %+v; want the claimed re-run's allowance kept", counters.Reruns, recorded)
	}
}

// A wait naming nothing over a repair still to be carried out leaves the repair
// standing on the run's record and says so; once the repair has been carried
// out, the same wait replaces it.
func TestAWaitNamingNothingLeavesARepairOnTheRunRecordStanding(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	run, stoppedAt := stoppedListedRun(t)
	if _, err := run.runs.Triage().GrantRepairExactly(ctx, run.state.WorkItemID, onRun(t, run, TriageDecisionRepair), 1, stoppedAt.Add(time.Minute), spendCaps); err != nil {
		t.Fatalf("GrantRepairExactly() error = %v", err)
	}
	waited := onRun(t, run, TriageDecisionWait)
	waited.Answer.RevisitAfter = stoppedAt.Add(48 * time.Hour)
	counters, err := run.runs.RecordTriageDecision(ctx, run.state.WorkItemID, waited, stoppedAt.Add(time.Hour))
	if err != nil {
		t.Fatalf("RecordTriageDecision() error = %v", err)
	}
	if counters.StandingOnRun == nil || counters.StandingOnRun.Decision != TriageDecisionRepair || counters.CommittedRounds != 1 {
		t.Fatalf("item record = %+v, want the repair said to stand and its round still reserved", counters)
	}
	if recorded, _ := standingOnRecord(t, run); recorded.Decision != TriageDecisionRepair {
		t.Fatalf("run record keeps %+v, want the repair", recorded)
	}
}

// A decision written to the item's record before decisions moved is still the
// one a decision on the run's record replaces: its reserved rounds go back.
func TestADecisionOnTheRunRecordReplacesOneKeptOnTheItemRecordBefore(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	run, stoppedAt := stoppedListedRun(t)
	old := triageDecided(TriageDecisionRepair, run.state.RunID)
	if _, err := run.runs.Triage().GrantRepairExactly(ctx, run.state.WorkItemID, old, 2, stoppedAt.Add(time.Minute), spendCaps); err != nil {
		t.Fatalf("GrantRepairExactly() error = %v", err)
	}
	counters, err := run.runs.RecordTriageDecision(ctx, run.state.WorkItemID, onRun(t, run, TriageDecisionRescope), stoppedAt.Add(time.Hour))
	if err != nil {
		t.Fatalf("RecordTriageDecision() error = %v", err)
	}
	if counters.CommittedRounds != 0 || counters.Replaced == nil {
		t.Fatalf("item record = %+v, want the earlier repair's rounds given back", counters)
	}
	standing, found, err := run.runs.StandingAboutRun(reload(t, run.runs, run.state.RunID), stoppedAt.Add(2*time.Hour))
	if err != nil || !found || standing.Source != StopDecisionOnRunRecord || standing.Decision.Decision != TriageDecisionRescope {
		t.Fatalf("standing = %+v, %v, %v; want the re-scope read from the run's record", standing, found, err)
	}
}

// A decision refused by the one check spends nothing and writes nothing.
func TestADecisionTheCheckRefusesSpendsNothing(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	run, stoppedAt := stoppedListedRun(t)
	repair := onRun(t, run, TriageDecisionRepair)
	repair.Answer.Binding.Step = PhaseReviewing
	var moved StateMovedError
	if _, err := run.runs.Triage().GrantRepairExactly(ctx, run.state.WorkItemID, repair, 2, stoppedAt.Add(time.Minute), spendCaps); !errors.As(err, &moved) {
		t.Fatalf("GrantRepairExactly() = %v, want the state moved", err)
	}
	if counters := itemRecord(t, run); counters.RepairGrants != 0 || counters.CommittedRounds != 0 {
		t.Fatalf("item record = %+v, want nothing spent", counters)
	}
	if _, found := standingOnRecord(t, run); found {
		t.Fatal("a refused decision was kept on the run's record")
	}
}

// A decision replacing a re-run and the harness claiming that re-run, run at
// the same moment, never both stand: either the claim is taken on the re-run
// and the replacement keeps its allowance spent, or the replacement lands first
// and the claim finds the re-run replaced and takes nothing. The claim is taken
// as the carry-out takes it (orchestrator Rerunner.claimStanding): under the
// item's triage lock, after reading the decision standing again.
func TestAReplacementAndAReRunClaimNeverBothStand(t *testing.T) {
	t.Parallel()
	for attempt := 0; attempt < 8; attempt++ {
		ctx := context.Background()
		run, stoppedAt := stoppedListedRun(t)
		decidedAt := stoppedAt.Add(time.Minute)
		if _, err := run.runs.Triage().RecordRerun(ctx, run.state.WorkItemID, onRun(t, run, TriageDecisionRerun), decidedAt, spendCaps); err != nil {
			t.Fatalf("RecordRerun() error = %v", err)
		}
		waited := onRun(t, run, TriageDecisionWait)
		waited.WaitsOn = "yoyodyne-ifd.900"

		var group sync.WaitGroup
		var claimed bool
		var claimErr, replaceErr error
		group.Add(2)
		go func() {
			defer group.Done()
			_, release, err := run.runs.Triage().LockCounters(ctx, run.state.WorkItemID)
			if err != nil {
				claimErr = err
				return
			}
			defer release()
			prior, err := run.runs.Load(run.state.RunID)
			if err != nil {
				claimErr = err
				return
			}
			standing, found, err := run.runs.StandingAboutRun(prior, decidedAt.Add(time.Hour))
			if err != nil {
				claimErr = err
				return
			}
			if !found || standing.Decision.Decision != TriageDecisionRerun {
				return
			}
			_, claimErr = run.runs.Reruns().Claim(ctx, Rerun{
				DocketKey: triage.Key(triage.ClassStoppedRun, run.state.RunID), PriorRunID: run.state.RunID,
				WorkItemID: run.state.WorkItemID, Reason: "claimed", ClaimedAt: decidedAt.Add(time.Second),
			})
			claimed = claimErr == nil
		}()
		go func() {
			defer group.Done()
			_, replaceErr = run.runs.RecordTriageDecision(ctx, run.state.WorkItemID, waited, decidedAt.Add(2*time.Second))
		}()
		group.Wait()
		if claimErr != nil || replaceErr != nil {
			t.Fatalf("claim error = %v, replacement error = %v", claimErr, replaceErr)
		}
		counters := itemRecord(t, run)
		recorded, _ := standingOnRecord(t, run)
		if recorded.Decision != TriageDecisionWait {
			t.Fatalf("run record keeps %+v, want the replacing wait", recorded)
		}
		if claimed && (counters.Reruns != 1 || recorded.Replaces != nil) {
			t.Fatalf("the re-run was claimed and its allowance given back (%d re-runs, replaces %+v)", counters.Reruns, recorded.Replaces)
		}
		if !claimed && (counters.Reruns != 0 || recorded.Replaces == nil) {
			t.Fatalf("the re-run was replaced unclaimed and its allowance kept (%d re-runs, replaces %+v)", counters.Reruns, recorded.Replaces)
		}
	}
}

// An unfinished publication's entry is closed by her decision on the run's
// latest stop where she made it no earlier than the entry, and not by a
// decision made before the entry nor by the harness's own closure of the stop:
// those settle the stop's entry alone.
func TestHerDecisionOnTheRunRecordSettlesTheRunsUnfinishedPublication(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ended := time.Date(2026, 8, 19, 9, 0, 0, 0, time.UTC)
	decide := func(t *testing.T, run *publicationRun, at time.Time) {
		t.Helper()
		binding, found := BindingOf(run.state)
		if !found {
			t.Fatalf("run %s keeps no stop to decide", run.state.RunID)
		}
		if _, recorded, err := run.runs.RecordStopDecision(ctx, StopDecisionRecord{
			StopDecisionRequest: StopDecisionRequest{
				WorkItemID: run.state.WorkItemID, RunID: run.state.RunID, Decision: TriageDecisionWait,
				Binding: &binding, Decider: developmentManager,
			},
			Reason: "the forge is looking at its checks again", Conversation: "chat-0123456789abcdef", Turn: 4,
			At: at, WaitsOn: "yoyodyne-ifd.900",
		}); err != nil || !recorded {
			t.Fatalf("RecordStopDecision() = %v, %v; want the wait recorded", recorded, err)
		}
	}
	publicationOf := func(t *testing.T, run *publicationRun) triage.Entry {
		t.Helper()
		listed := run.publications(t, ended.Add(3*time.Hour))
		if len(listed) != 1 {
			t.Fatalf("publication entries = %+v, want the one the record makes", listed)
		}
		return listed[0]
	}

	after := newPublishedRun(t, ended, stuck)
	decide(t, after, ended.Add(time.Hour))
	if entry := publicationOf(t, after); entry.Closed == nil || entry.Closed.Decision != TriageDecisionWait || entry.Closed.WaitsOn != "yoyodyne-ifd.900" {
		t.Fatalf("publication closed by %+v, want her wait on the run's record", entry.Closed)
	}

	before := newPublishedRun(t, ended, stuck)
	decide(t, before, ended.Add(-time.Hour))
	if entry := publicationOf(t, before); entry.Closed != nil {
		t.Fatalf("publication closed by %+v, want a decision made before it was listed to leave it open", entry.Closed)
	}

	harness := newPublishedRun(t, ended, stuck)
	stop, _ := harness.state.LatestStop()
	if _, recorded, err := harness.runs.RecordHarnessClosure(ctx, HarnessStopClosure{
		RunID: harness.state.RunID, Attempt: stop.Attempt, StoppedAt: stop.StoppedAt,
		Decision: triage.ResumedDecision, Reason: "the harness took the integration up again", DecidedBy: "the harness", At: ended.Add(time.Hour),
	}); err != nil || !recorded {
		t.Fatalf("RecordHarnessClosure() = %v, %v; want the closure recorded", recorded, err)
	}
	if entry := publicationOf(t, harness); entry.Closed != nil {
		t.Fatalf("publication closed by %+v, want the harness's closure of the stop to leave it open", entry.Closed)
	}
}
