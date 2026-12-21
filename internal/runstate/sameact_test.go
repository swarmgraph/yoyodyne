package runstate

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// failingItem is one item's runs, rerun claims and docket in one test home.
type failingItem struct {
	t      *testing.T
	runs   *Store
	docket *DocketStore
}

func newFailingItem(t *testing.T) *failingItem {
	t.Helper()
	root := t.TempDir()
	runs, err := NewStore(root, "yoyodyne")
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	return &failingItem{t: t, runs: runs, docket: newTestDocketStore(t, root)}
}

// stoppedRun is a run of the item stopped at its checks at a moment, by the
// check command given, as the pipeline stops one.
func (f *failingItem) stoppedRun(at time.Time, command string) State {
	f.t.Helper()
	running := testState(f.t, StatusRunning)
	running.WorkItemTitle = listedRunTitle
	running.Phase = PhaseChecking
	running.Branch = "yoyodyne/task/" + running.RunID
	running.WorktreePath = "/state/worktrees/" + running.RunID
	running.BaseCommit = strings.Repeat("a", 40)
	running.HarnessCommit = strings.Repeat("c", 40)
	running.TargetBranch = "main"
	running.ProviderSessionID = "session-" + running.RunID
	if err := f.runs.Create(running); err != nil {
		f.t.Fatalf("Create() error = %v", err)
	}
	stopped := reload(f.t, f.runs, running.RunID)
	// The output differs every time; the failure is the same.
	stopped.CheckFailure = &CheckFailure{Command: command, ExitCode: 2, Output: "FAIL at " + at.Format(time.RFC3339)}
	if err := f.runs.Save(stopAt(stopped, at, StopChecks)); err != nil {
		f.t.Fatalf("Save() of the stop error = %v", err)
	}
	return reload(f.t, f.runs, running.RunID)
}

// rerun is the harness carrying out a decided rerun of a stopped run: the
// claim on its stop, then the fresh run it started.
func (f *failingItem) rerun(prior State, at time.Time, fresh State) {
	f.t.Helper()
	claimed, err := f.runs.Reruns().Claim(context.Background(), Rerun{
		DocketKey:  triage.Key(triage.ClassStoppedRun, prior.RunID),
		PriorRunID: prior.RunID,
		WorkItemID: prior.WorkItemID,
		Reason:     "re-run decided by the development manager",
		ClaimedAt:  at,
	})
	if err != nil {
		f.t.Fatalf("Claim() error = %v", err)
	}
	if _, err := f.runs.Reruns().Settle(context.Background(), claimed.DocketKey, fresh.RunID, PreservedArtifacts{Disposition: PreservedKept}); err != nil {
		f.t.Fatalf("Settle() error = %v", err)
	}
}

func (f *failingItem) decide(state State, decision string) error {
	_, err := f.runs.CheckStopDecision(StopDecisionRequest{
		WorkItemID: state.WorkItemID,
		RunID:      state.RunID,
		Decision:   decision,
		Binding:    bound(f.t, state),
		Decider:    developmentManager,
	})
	return err
}

// Three runs of one item stop with the same four parts, the first two are
// re-run, and a re-run of the third is refused naming the two earlier stops by
// run and stop time. Nothing is recorded, and the list does not offer it. A
// repair or a wait on the same stop is accepted, and a re-run of a stop of the
// item that failed another way is accepted.
func TestAThirdRerunOnTheSameFailureIsRefusedNamingTheTwoEarlierStops(t *testing.T) {
	t.Parallel()
	item := newFailingItem(t)
	started := testState(t, StatusRunning).StartedAt
	first := item.stoppedRun(started.Add(time.Hour), "make test")
	if err := item.decide(first, TriageDecisionRerun); err != nil {
		t.Fatalf("a first re-run was refused: %v", err)
	}
	second := item.stoppedRun(started.Add(3*time.Hour), "make test")
	item.rerun(first, started.Add(time.Hour+time.Minute), second)
	if err := item.decide(second, TriageDecisionRerun); err != nil {
		t.Fatalf("a second re-run on the same failure was refused: %v", err)
	}
	third := item.stoppedRun(started.Add(5*time.Hour), "make test")
	item.rerun(second, started.Add(3*time.Hour+time.Minute), third)
	firstStop, _ := first.LatestStop()
	thirdStop, _ := third.LatestStop()
	if !SameFailure(firstStop, thirdStop) {
		t.Fatalf("the stops %#v and %#v are not the same failure, want them to be for this test", firstStop.WhatFailed, thirdStop.WhatFailed)
	}

	err := item.decide(third, TriageDecisionRerun)
	var notAccepted NotAcceptedError
	if !errors.As(err, &notAccepted) {
		t.Fatalf("a third re-run on the same failure = %v, want it refused", err)
	}
	for _, want := range []string{
		"carried out twice already on this failure",
		first.RunID, first.CompletedAt.Local().Format("Jan 2, 2006 15:04 MST"),
		second.RunID, second.CompletedAt.Local().Format("Jan 2, 2006 15:04 MST"),
		"nothing was recorded and nothing was spent",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("the refusal %q does not say %q", err, want)
		}
	}
	if strings.Contains(err.Error(), third.RunID+" at") {
		t.Fatalf("the refusal %q names the stop being decided as an earlier one", err)
	}
	if counters, err := item.runs.Triage().Counters(third.WorkItemID); err == nil && len(counters.Decisions) > 0 {
		t.Fatalf("the item's record = %#v, want nothing recorded by the refused check", counters.Decisions)
	}

	accepted, _ := item.runs.DecisionsAccepted(third)
	if slices.Contains(accepted, TriageDecisionRerun) || !slices.Contains(accepted, TriageDecisionRepair) {
		t.Fatalf("the stop accepts %v, want a repair and no re-run", accepted)
	}
	for _, decision := range []string{TriageDecisionRepair, TriageDecisionWait} {
		if err := item.decide(third, decision); err != nil {
			t.Fatalf("a %s on the stop whose re-run is refused = %v, want it accepted", decision, err)
		}
	}

	other := item.stoppedRun(started.Add(6*time.Hour), "make vet")
	if err := item.decide(other, TriageDecisionRerun); err != nil {
		t.Fatalf("a re-run of a stop that failed another way = %v, want it accepted", err)
	}
}

// failedStop is a stop recorded on a run in memory, failing the check given.
func failedStop(at time.Time, command string) RunStop {
	return RunStop{Attempt: 1, StoppedAt: at, Step: PhaseChecking, WhatFailed: &StopFailure{
		Cause: StopChecks, Step: PhaseChecking, Kind: FailedCheck, Check: command, Item: "yoyodyne-test",
	}}
}

func recoveryRequest(id string, at time.Time, outcome RecoveryOutcome) RecoveryRequest {
	return RecoveryRequest{ID: id, Digest: "digest-" + id, Action: RecoverContinue, Observation: "health-1", By: domain.RoleDevelopmentManager,
		Reason: "continue it", RequestedAt: at, Outcome: outcome}
}

// Only acts carried out count toward the two: a continue whose write could not
// be read back, a repair the pipeline has not accepted, and a re-run claim
// given back do not. A continue the harness made itself counts beside one the
// development manager decided, and the refusal says which was which.
func TestOnlyActsCarriedOutCountTowardTheTwo(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	run := State{RunID: "run-a", WorkItemID: "yoyodyne-test", Stops: []RunStop{failedStop(start, "make test")}}
	current := failedStop(start.Add(4*time.Hour), "make test")

	run.RecoveryRequests = []RecoveryRequest{
		recoveryRequest("one", start.Add(time.Minute), RecoveryApplied),
		recoveryRequest("two", start.Add(2*time.Minute), RecoveryPending),
	}
	run.RepairContinuations = []RepairContinuation{{GrantedAttempts: 1, ContinuedAt: start.Add(3 * time.Minute), DispatchPending: true}}
	claims := []Rerun{
		{PriorRunID: "run-a", ClaimedAt: start.Add(4 * time.Minute), GivenBack: &RerunGivenBack{}},
		{PriorRunID: "run-a", ClaimedAt: start.Add(5 * time.Minute), GivenBack: &RerunGivenBack{}},
	}
	for _, action := range []RecoveryAction{RecoverContinue, RecoverRepair, RecoverRerun} {
		if err := SameActRefusal("yoyodyne-test", []State{run}, claims, action, current); err != nil {
			t.Fatalf("a %s counted acts that were not carried out: %v", action, err)
		}
	}

	run.RepairContinuations = append(run.RepairContinuations, RepairContinuation{ContinuedAt: start.Add(6 * time.Minute), Stall: true, ByHarness: true})
	err := SameActRefusal("yoyodyne-test", []State{run}, claims, RecoverContinue, current)
	var twice SameActTwiceError
	if !errors.As(err, &twice) || len(twice.Earlier) != 2 || !strings.Contains(err.Error(), "by the harness on its own") ||
		!strings.Contains(err.Error(), "on the development manager's decision") {
		t.Fatalf("a third continue after one decided and one by the harness = %v, want it refused naming both", err)
	}
	if err := SameActRefusal("yoyodyne-test", []State{run}, claims, RecoverRepair, current); err != nil {
		t.Fatalf("a repair after two continues = %v, want another kind of act accepted", err)
	}
	if err := SameActRefusal("yoyodyne-test", []State{run}, claims, RecoverContinue, failedStop(start.Add(4*time.Hour), "make vet")); err != nil {
		t.Fatalf("a continue on another failure = %v, want it accepted", err)
	}
	if err := SameActRefusal("yoyodyne-test", []State{run}, claims, RecoverContinue, RunStop{StoppedAt: start.Add(4 * time.Hour)}); err != nil {
		t.Fatalf("a continue on a stop recording no failure = %v, want it accepted", err)
	}
}

// Each act answers the run's latest stop recorded at or before it, so two acts
// on two different failures of one run are counted apart.
func TestAnActAnswersTheLatestStopBeforeIt(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	run := State{RunID: "run-a", WorkItemID: "yoyodyne-test", Stops: []RunStop{
		failedStop(start, "make test"),
		failedStop(start.Add(time.Hour), "make vet"),
	}}
	run.RepairContinuations = []RepairContinuation{
		{GrantedAttempts: 1, ContinuedAt: start.Add(time.Minute)},
		{GrantedAttempts: 1, ContinuedAt: start.Add(time.Hour + time.Minute)},
	}
	acts := ActsOnStops([]State{run}, nil)
	if len(acts) != 2 || acts[0].Action != RecoverRepair || !acts[0].StoppedAt.Equal(start) || !acts[1].StoppedAt.Equal(start.Add(time.Hour)) {
		t.Fatalf("acts = %#v, want one repair on each stop", acts)
	}
	if err := SameActRefusal("yoyodyne-test", []State{run}, nil, RecoverRepair, failedStop(start.Add(2*time.Hour), "make test")); err != nil {
		t.Fatalf("a second repair on the failing tests = %v, want it accepted", err)
	}
}
