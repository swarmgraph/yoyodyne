package runstate

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

var harnessNow = time.Date(2026, 12, 23, 18, 0, 0, 0, time.UTC)

// endedOutside is an ended run of the item whose one stop is a usage limit,
// outside the work, at its checks with its change kept.
func endedOutside(runID, item string, stoppedAt time.Time) State {
	return State{
		RunID: runID, WorkItemID: item, Status: StatusFailed, Phase: PhaseChecking,
		Stops: []RunStop{{Attempt: 1, StoppedAt: stoppedAt, Step: PhaseChecking, Kept: true, Reason: StopUsagePause, Cause: StopCauseOutside,
			WhatFailed: &StopFailure{Cause: StopUsagePause, Step: PhaseChecking, Kind: FailedNothingNamed, Item: item}}},
	}
}

func harnessInputs(run State, others ...State) HarnessActInputs {
	return HarnessActInputs{Unavailable: true, Run: run, ItemRuns: []State{run}, ProductRuns: append([]State{run}, others...),
		CauseCleared: true, PerHour: 4, Now: harnessNow}
}

// harnessContinued is a run of another item the harness continued on its own
// through run.recover at the given time.
func harnessContinued(index int, at time.Time) State {
	run := endedOutside(fmt.Sprintf("run-other-%d", index), fmt.Sprintf("yoyodyne-o%d", index), at.Add(-time.Minute))
	run.Stops[0].WhatFailed.Cause = StopRedeploy
	run.RecoveryRequests = []RecoveryRequest{{ID: fmt.Sprintf("harness-%d", index), Action: RecoverContinue, Outcome: RecoveryApplied,
		RequestedAt: at, Harness: &HarnessActing{Since: at.Add(-2 * time.Hour)}}}
	return run
}

// While the development manager is available the harness takes no act, and
// while she is not it continues a stop outside the work whose cause cleared.
func TestTheHarnessActsOnlyWhileTheDevelopmentManagerIsUnavailable(t *testing.T) {
	t.Parallel()
	run := endedOutside("run-a", "yoyodyne-a", harnessNow.Add(-time.Hour))
	in := harnessInputs(run)
	if got := ChooseHarnessAct(in); got.Act != HarnessContinue {
		t.Fatalf("ChooseHarnessAct(unavailable) = %+v, want a continue", got)
	}
	in.Unavailable = false
	if got := ChooseHarnessAct(in); got.Act != HarnessNoAct || !strings.Contains(got.Says, "available") {
		t.Fatalf("ChooseHarnessAct(available) = %+v, want no act", got)
	}
}

// A stop about the work, a stop outside the work whose cause has not been
// shown to clear, and one whose change the record no longer keeps each get a
// wait that keeps the stop on her list, never a continue.
func TestTheHarnessKeepsEveryOtherStopListed(t *testing.T) {
	t.Parallel()
	work := endedOutside("run-w", "yoyodyne-w", harnessNow.Add(-time.Hour))
	work.Stops[0].Reason, work.Stops[0].Cause = StopChecks, StopCauseWork
	timeLimit := endedOutside("run-t", "yoyodyne-t", harnessNow.Add(-time.Hour))
	timeLimit.Stops[0].Reason = StopCheckTimeout
	notKept := endedOutside("run-k", "yoyodyne-k", harnessNow.Add(-time.Hour))
	notKept.Stops[0].Kept = false
	for name, run := range map[string]State{"about the work": work, "a check's time limit": timeLimit, "change not kept": notKept} {
		if got := ChooseHarnessAct(harnessInputs(run)); got.Act != HarnessKeepListed {
			t.Errorf("%s: ChooseHarnessAct() = %+v, want a wait that keeps the stop listed", name, got)
		}
	}
	uncleared := harnessInputs(endedOutside("run-u", "yoyodyne-u", harnessNow.Add(-time.Hour)))
	uncleared.CauseCleared = false
	if got := ChooseHarnessAct(uncleared); got.Act != HarnessKeepListed || !strings.Contains(got.Says, "not been shown to have cleared") {
		t.Fatalf("ChooseHarnessAct(cause not cleared) = %+v, want a wait that keeps the stop listed", got)
	}
}

// A merge is finished only where its commit is on the target branch; otherwise
// the stop is kept listed and nothing is promoted.
func TestTheHarnessFinishesOnlyAMergeWhoseCommitIsOnTheTarget(t *testing.T) {
	t.Parallel()
	in := harnessInputs(endedOutside("run-m", "yoyodyne-m", harnessNow.Add(-time.Hour)))
	in.FinishMergeAccepted, in.CommitOnTarget = true, true
	if got := ChooseHarnessAct(in); got.Act != HarnessFinishMerge {
		t.Fatalf("ChooseHarnessAct(commit on target) = %+v, want finish the merge", got)
	}
	in.CommitOnTarget = false
	if got := ChooseHarnessAct(in); got.Act != HarnessKeepListed || !strings.Contains(got.Says, "never promotes") {
		t.Fatalf("ChooseHarnessAct(commit not on target) = %+v, want the stop kept listed", got)
	}
}

// At most one act of its own on a stop: a continue already recorded through
// run.recover, or the harness's own continue after a silent session answering
// the same stop, leaves no act. A hold that keeps the stop listed is not that
// act: once the cause clears the continue still follows, and while it has not
// cleared no second hold is recorded.
func TestTheHarnessTakesAtMostOneActOnAStop(t *testing.T) {
	t.Parallel()
	stoppedAt := harnessNow.Add(-time.Hour)
	held := endedOutside("run-h", "yoyodyne-h", stoppedAt)
	held.RecoveryRequests = []RecoveryRequest{{ID: "harness-hold", Action: RecoverHold, Outcome: RecoveryApplied, RequestedAt: stoppedAt.Add(time.Minute),
		Harness: &HarnessActing{Since: stoppedAt}}}
	if got := ChooseHarnessAct(harnessInputs(held)); got.Act != HarnessContinue {
		t.Fatalf("ChooseHarnessAct(after its hold, cause cleared) = %+v, want the continue", got)
	}
	uncleared := harnessInputs(held)
	uncleared.CauseCleared = false
	if got := ChooseHarnessAct(uncleared); got.Act != HarnessNoAct || !strings.Contains(got.Says, "already recorded") {
		t.Fatalf("ChooseHarnessAct(after its hold, cause standing) = %+v, want no second hold", got)
	}
	continued := endedOutside("run-c", "yoyodyne-c", stoppedAt)
	continued.RecoveryRequests = []RecoveryRequest{{ID: "harness-continue", Action: RecoverContinue, Outcome: RecoveryApplied, RequestedAt: stoppedAt.Add(time.Minute),
		Harness: &HarnessActing{Since: stoppedAt}}}
	if got := ChooseHarnessAct(harnessInputs(continued)); got.Act != HarnessNoAct || !strings.Contains(got.Says, "one act") {
		t.Fatalf("ChooseHarnessAct(after its continue) = %+v, want no second act", got)
	}
	stalled := endedOutside("run-s", "yoyodyne-s", stoppedAt)
	stalled.RepairContinuations = []RepairContinuation{{ContinuedAt: stoppedAt.Add(time.Minute), Stall: true, ByHarness: true}}
	if got := ChooseHarnessAct(harnessInputs(stalled)); got.Act != HarnessNoAct || !strings.Contains(got.Says, "one act") {
		t.Fatalf("ChooseHarnessAct(after its stall continue) = %+v, want no second act", got)
	}
}

// An automatic continue that stops again with the same failure is not
// continued automatically again.
func TestNoSecondAutomaticContinueAfterTheSameFailure(t *testing.T) {
	t.Parallel()
	first := harnessNow.Add(-3 * time.Hour)
	run := endedOutside("run-r", "yoyodyne-r", first)
	run.RecoveryRequests = []RecoveryRequest{{ID: "harness-continue", Action: RecoverContinue, Outcome: RecoveryApplied, RequestedAt: first.Add(time.Minute),
		Harness: &HarnessActing{Since: first}}}
	again := run.Stops[0]
	again.Attempt, again.StoppedAt = 2, harnessNow.Add(-time.Hour)
	run.Stops = append(run.Stops, again)
	if got := ChooseHarnessAct(harnessInputs(run)); got.Act != HarnessKeepListed || !strings.Contains(got.Says, "same failure") {
		t.Fatalf("ChooseHarnessAct(same failure again) = %+v, want the stop kept listed", got)
	}
	run.Stops[1].WhatFailed = &StopFailure{Cause: StopRedeploy, Step: PhaseChecking, Kind: FailedNothingNamed, Item: "yoyodyne-r"}
	run.Stops[1].Reason = StopRedeploy
	if got := ChooseHarnessAct(harnessInputs(run)); got.Act != HarnessContinue {
		t.Fatalf("ChooseHarnessAct(a different failure) = %+v, want a continue", got)
	}
}

// At most execution.harness_recovery_per_hour continues an hour across the
// product; one an hour ago or older no longer counts.
func TestTheHarnessContinuesAtMostItsLimitInAnHour(t *testing.T) {
	t.Parallel()
	run := endedOutside("run-p", "yoyodyne-p", harnessNow.Add(-time.Hour))
	var others []State
	for index := range 4 {
		others = append(others, harnessContinued(index, harnessNow.Add(-time.Duration(10*(index+1))*time.Minute)))
	}
	if got := ChooseHarnessAct(harnessInputs(run, others...)); got.Act != HarnessKeepListed || !strings.Contains(got.Says, "harness_recovery_per_hour allows 4") {
		t.Fatalf("ChooseHarnessAct(four this hour) = %+v, want the stop kept listed", got)
	}
	others[3] = harnessContinued(3, harnessNow.Add(-61*time.Minute))
	if got := ChooseHarnessAct(harnessInputs(run, others...)); got.Act != HarnessContinue {
		t.Fatalf("ChooseHarnessAct(three this hour) = %+v, want a continue", got)
	}
}

// No act at all on a failure that, matching on everything but the item, is
// shown on three items within a day; two items, or a third a day ago, still
// allow one.
func TestNoActOnAFailureSharedAcrossThreeItems(t *testing.T) {
	t.Parallel()
	run := endedOutside("run-x", "yoyodyne-x", harnessNow.Add(-time.Hour))
	second := endedOutside("run-y", "yoyodyne-y", harnessNow.Add(-2*time.Hour))
	third := endedOutside("run-z", "yoyodyne-z", harnessNow.Add(-23*time.Hour))
	if got := ChooseHarnessAct(harnessInputs(run, second, third)); got.Act != HarnessNoAct || !strings.Contains(got.Says, "3 items") {
		t.Fatalf("ChooseHarnessAct(three items) = %+v, want no act", got)
	}
	third.Stops[0].StoppedAt = harnessNow.Add(-25 * time.Hour)
	if got := ChooseHarnessAct(harnessInputs(run, second, third)); got.Act != HarnessContinue {
		t.Fatalf("ChooseHarnessAct(third a day ago) = %+v, want a continue", got)
	}
}

// The acts listed at her next completed pass are those after its start, with
// the stop each answered.
func TestHarnessActsSinceListsTheActsWithTheirStops(t *testing.T) {
	t.Parallel()
	early := harnessContinued(1, harnessNow.Add(-3*time.Hour))
	late := harnessContinued(2, harnessNow.Add(-time.Hour))
	acts := HarnessActsSince([]State{early, late}, harnessNow.Add(-2*time.Hour))
	if len(acts) != 1 || acts[0].RunID != late.RunID || !acts[0].Stop.StoppedAt.Equal(late.Stops[0].StoppedAt) {
		t.Fatalf("HarnessActsSince() = %+v, want only the later act with its stop", acts)
	}
	if says := acts[0].Request.Harness.Says(); !strings.HasPrefix(says, "the development manager has been unavailable since ") {
		t.Fatalf("Says() = %q", says)
	}
}

// A wait the harness recorded on a stop is not its one act, but the continue
// that follows it once the cause clears is still bound: past
// execution.harness_recovery_per_hour, or after the same failure was continued
// once already, no continue is made and no second wait is recorded.
func TestAContinueAfterTheHarnesssOwnWaitIsStillBounded(t *testing.T) {
	t.Parallel()
	held := func(run State) State {
		stop := run.Stops[len(run.Stops)-1]
		run.RecoveryRequests = append(run.RecoveryRequests, RecoveryRequest{ID: "harness-hold", Action: RecoverHold, Outcome: RecoveryApplied,
			RequestedAt: stop.StoppedAt.Add(time.Minute), Harness: &HarnessActing{Since: stop.StoppedAt}})
		return run
	}

	run := held(endedOutside("run-w", "yoyodyne-w", harnessNow.Add(-time.Hour)))
	var others []State
	for index := range 4 {
		others = append(others, harnessContinued(index, harnessNow.Add(-time.Duration(10*(index+1))*time.Minute)))
	}
	if got := ChooseHarnessAct(harnessInputs(run, others...)); got.Act != HarnessNoAct || !strings.Contains(got.Says, "harness_recovery_per_hour allows 4") || !strings.Contains(got.Says, "already recorded") {
		t.Fatalf("ChooseHarnessAct(after its wait, four this hour) = %+v, want no continue and no second wait", got)
	}
	if got := ChooseHarnessAct(harnessInputs(run, others[:3]...)); got.Act != HarnessContinue {
		t.Fatalf("ChooseHarnessAct(after its wait, three this hour) = %+v, want the continue", got)
	}

	first := harnessNow.Add(-3 * time.Hour)
	again := endedOutside("run-s", "yoyodyne-s", first)
	again.RecoveryRequests = []RecoveryRequest{{ID: "harness-continue", Action: RecoverContinue, Outcome: RecoveryApplied, RequestedAt: first.Add(time.Minute),
		Harness: &HarnessActing{Since: first}}}
	second := again.Stops[0]
	second.Attempt, second.StoppedAt = 2, harnessNow.Add(-time.Hour)
	again.Stops = append(again.Stops, second)
	again = held(again)
	if got := ChooseHarnessAct(harnessInputs(again)); got.Act != HarnessNoAct || !strings.Contains(got.Says, "same failure") {
		t.Fatalf("ChooseHarnessAct(after its wait, same failure continued before) = %+v, want no continue", got)
	}
}
