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

// developmentManager is the one who may decide a stop.
var developmentManager = StopDecider{Role: domain.RoleDevelopmentManager}

// stoppedListedRun is a run stopped once at its checks, with its record kept
// beside the docket.
func stoppedListedRun(t *testing.T) (*listedRun, time.Time) {
	t.Helper()
	run := newListedRun(t)
	stoppedAt := run.state.StartedAt.Add(time.Hour)
	// A failing check handed back, on a kept branch and worktree: the stop a
	// repair answers.
	run.state.TargetBranch = "main"
	run.state.ProviderSessionID = "session-1"
	run.state.CheckFailure = &CheckFailure{Command: "make test", ExitCode: 2, Output: "FAIL"}
	run.stop(t, stoppedAt, StopChecks)
	return run, stoppedAt
}

func bound(t *testing.T, state State) *StopBinding {
	t.Helper()
	binding, found := BindingOf(state)
	if !found {
		t.Fatalf("run %s keeps no stop to bind a decision to", state.RunID)
	}
	return &binding
}

func checkDecision(run *listedRun, decision string, binding *StopBinding, decider StopDecider) error {
	_, err := run.runs.CheckStopDecision(StopDecisionRequest{
		WorkItemID: run.state.WorkItemID,
		RunID:      run.state.RunID,
		Decision:   decision,
		Binding:    binding,
		Decider:    decider,
	})
	return err
}

// A decision bound to the stop as the entry shows it is accepted, and each way
// the binding can fail to match the record is refused: a stop a later one has
// replaced, a status or step the run has left, a stop not on the record, and
// no stop named at all.
func TestADecisionIsBoundToTheStopItAnswersAndRefusedWhereTheStateMoved(t *testing.T) {
	t.Parallel()
	run, first := stoppedListedRun(t)
	firstBinding := bound(t, run.state)
	if err := checkDecision(run, TriageDecisionRepair, firstBinding, developmentManager); err != nil {
		t.Fatalf("a repair bound to the run's stop as it stands was refused: %v", err)
	}

	// The same decision with no stop named is refused, and says what to copy.
	err := checkDecision(run, TriageDecisionRepair, nil, developmentManager)
	if err == nil || !strings.Contains(err.Error(), firstBinding.JSON()) {
		t.Fatalf("a decision naming no stop = %v, want a refusal naming the stop to copy %s", err, firstBinding.JSON())
	}

	// A status or step that differs is refused saying the state moved.
	wrongStep := *firstBinding
	wrongStep.Step = PhaseReviewing
	var moved StateMovedError
	if err := checkDecision(run, TriageDecisionWait, &wrongStep, developmentManager); !errors.As(err, &moved) || !strings.Contains(err.Error(), "the state moved") {
		t.Fatalf("a decision naming another step = %v, want the state moved", err)
	}
	wrongStatus := *firstBinding
	wrongStatus.Status = StatusCancelled
	if err := checkDecision(run, TriageDecisionWait, &wrongStatus, developmentManager); !errors.As(err, &moved) {
		t.Fatalf("a decision naming another status = %v, want the state moved", err)
	}

	// A stop the record does not keep is refused.
	unknown := *firstBinding
	unknown.StoppedAt = first.Add(-time.Minute)
	var missing StopNotRecordedError
	if err := checkDecision(run, TriageDecisionWait, &unknown, developmentManager); !errors.As(err, &missing) {
		t.Fatalf("a decision naming a stop not on the record = %v, want it refused as not recorded", err)
	}

	// A later stop replaces the first: a decision on the first is refused
	// saying the state moved, and one on the second is accepted.
	run.resume(t)
	run.stop(t, first.Add(2*time.Hour), StopReviewBudget)
	err = checkDecision(run, TriageDecisionRepair, firstBinding, developmentManager)
	if !errors.As(err, &moved) || !strings.Contains(err.Error(), "stopped again since") {
		t.Fatalf("a decision on a replaced stop = %v, want the state moved naming the later stop", err)
	}
	if err := checkDecision(run, TriageDecisionWait, bound(t, run.state), developmentManager); err != nil {
		t.Fatalf("a decision on the later stop was refused: %v", err)
	}
}

// Only the development manager records a decision on a stop: a program
// manager, the architect, the Lead Product Manager, and a person acting on a
// role's behalf are each refused, and nothing reaches the item's record.
func TestOnlyTheDevelopmentManagerDecidesAStop(t *testing.T) {
	t.Parallel()
	run, _ := stoppedListedRun(t)
	binding := bound(t, run.state)
	for _, decider := range []StopDecider{
		{Role: domain.RoleProgramManager},
		{Role: domain.RoleArchitect},
		{Role: domain.RoleProductManager},
		{Role: domain.RoleDevelopmentManager, Person: "the operator"},
		{},
	} {
		err := checkDecision(run, TriageDecisionWait, binding, decider)
		if err == nil || !strings.Contains(err.Error(), "only the development manager") {
			t.Fatalf("a decision recorded by %+v = %v, want it refused as not hers", decider, err)
		}
	}
}

// Every decision the list offers for a stop is one recording accepts, and
// every decision answering a stop that it does not offer is refused, so the
// offer and the refusal cannot disagree.
func TestTheListOffersExactlyTheDecisionsRecordingAccepts(t *testing.T) {
	t.Parallel()
	run, stoppedAt := stoppedListedRun(t)
	run.line(t, stoppedAt.Add(time.Minute))
	var entry *triage.Entry
	for _, listed := range run.list(t, stoppedAt.Add(time.Hour)) {
		if listed.RunID == run.state.RunID && listed.Class == triage.ClassStoppedRun {
			entry = &listed
			break
		}
	}
	if entry == nil || entry.Binding == nil {
		t.Fatalf("the stopped run's entry carries no binding: %+v", entry)
	}
	if !strings.Contains(entry.Render(), "Decisions this stop accepts") || !strings.Contains(entry.Render(), entry.Binding.JSON()) {
		t.Fatalf("the entry does not say what it accepts and what to name:\n%s", entry.Render())
	}
	binding := &StopBinding{Attempt: entry.Binding.Attempt, StoppedAt: entry.Binding.StoppedAt, Status: Status(entry.Binding.Status), Step: Phase(entry.Binding.Step)}
	for _, decision := range stopDecisions {
		err := checkDecision(run, decision, binding, developmentManager)
		offered := slices.Contains(entry.Accepts, decision)
		if offered && err != nil {
			t.Fatalf("the list offers %q and recording it was refused: %v", decision, err)
		}
		var notAccepted NotAcceptedError
		if !offered && !errors.As(err, &notAccepted) {
			t.Fatalf("the list does not offer %q and recording it = %v, want it refused as not accepted", decision, err)
		}
	}
	if !slices.Contains(entry.Accepts, TriageDecisionRepair) || slices.Contains(entry.Accepts, TriageDecisionRetireRaise) {
		t.Fatalf("a stopped run's entry accepts %v, want a repair and no retired raise", entry.Accepts)
	}
}

// A re-run recorded on a stop that has already been re-run could never start,
// so it is refused when it is recorded, naming the run to record it on.
func TestARerunOfAStopAlreadyRerunIsRefusedNamingTheRunToRecordItOn(t *testing.T) {
	t.Parallel()
	run, stoppedAt := stoppedListedRun(t)
	binding := bound(t, run.state)
	if err := checkDecision(run, TriageDecisionRerun, binding, developmentManager); err != nil {
		t.Fatalf("a first re-run was refused: %v", err)
	}
	claimed, err := run.runs.Reruns().Claim(context.Background(), Rerun{
		DocketKey:  triage.Key(triage.ClassStoppedRun, run.state.RunID),
		PriorRunID: run.state.RunID,
		WorkItemID: run.state.WorkItemID,
		Reason:     "re-run decided by the development manager",
		ClaimedAt:  stoppedAt.Add(time.Minute),
	})
	if err != nil {
		t.Fatalf("Claim() error = %v", err)
	}
	fresh := testState(t, StatusRunning)
	if _, err := run.runs.Reruns().Settle(context.Background(), claimed.DocketKey, fresh.RunID, PreservedArtifacts{Disposition: PreservedKept}); err != nil {
		t.Fatalf("Settle() error = %v", err)
	}
	err = checkDecision(run, TriageDecisionRerun, binding, developmentManager)
	var notAccepted NotAcceptedError
	if !errors.As(err, &notAccepted) || !strings.Contains(err.Error(), fresh.RunID) {
		t.Fatalf("a second re-run of the same stop = %v, want it refused naming run %s", err, fresh.RunID)
	}
	if err := checkDecision(run, TriageDecisionWait, binding, developmentManager); err != nil {
		t.Fatalf("a wait on the re-run stop was refused: %v", err)
	}
}

// A run that stopped while its developer was still working, before any check
// ran, with its change kept, is one a repair answers; one handed a failure, or
// one that kept nothing, is not that case.
func TestAKeptChangeNothingJudgedIsOneARepairAnswers(t *testing.T) {
	t.Parallel()
	state := testState(t, StatusFailed)
	state.Phase = PhaseDeveloping
	state.Branch = "yoyodyne/task/kept"
	state.WorktreePath = "/state/worktrees/kept"
	state.BaseCommit = strings.Repeat("a", 40)
	state.TargetBranch = "main"
	state.Failure = "xcrun: error: You have not agreed to the Xcode license agreements"
	stoppedAt := *state.CompletedAt
	state.Stops = []RunStop{{StoppedAt: stoppedAt, Step: PhaseDeveloping, Kept: true, Reason: StopChecks, Cause: StopCauseOutside}}
	if !state.KeptChangeUnjudged() {
		t.Fatal("a run stopped while developing with its change kept is not read as a kept change nothing judged")
	}
	if says := state.KeptChangeSays(); !strings.Contains(says, "developing") || !strings.Contains(says, "Xcode license") {
		t.Fatalf("KeptChangeSays() = %q, want the step and the reason", says)
	}
	accepted, _ := DecisionsAccepted(state)
	if !slices.Contains(accepted, TriageDecisionRepair) {
		t.Fatalf("a kept change nothing judged accepts %v, want a repair among them", accepted)
	}

	handedBack := state
	handedBack.CheckFailure = &CheckFailure{Command: "make test", ExitCode: 2, Output: "FAIL"}
	if handedBack.KeptChangeUnjudged() {
		t.Fatal("a run handed a failing check is read as a change nothing judged")
	}
	nothingKept := state
	nothingKept.Stops = []RunStop{{StoppedAt: stoppedAt, Step: PhaseDeveloping, Reason: StopChecks, Cause: StopCauseOutside}}
	if nothingKept.KeptChangeUnjudged() {
		t.Fatal("a run that kept nothing is read as a kept change")
	}
}

// A repair of more attempts than the item has left is refused at once, naming
// what is left, and nothing is spent; a grant of what is left takes exactly
// that many attempts.
func TestARepairLargerThanWhatIsLeftIsRefusedNamingWhatIsLeft(t *testing.T) {
	t.Parallel()
	store := newTriageStore(t)
	caps := TriageCaps{ReviewRounds: 4, RepairGrants: 1, Reruns: 1, MergeRearms: 1}
	ctx := context.Background()
	for _, attempt := range []string{"run-a#0", "run-a#1"} {
		if _, err := store.RecordReviewRound(ctx, "yoyodyne-ifd.7", attempt, countingProcess, time.Now()); err != nil {
			t.Fatalf("RecordReviewRound() error = %v", err)
		}
	}
	_, err := store.GrantRepairExactly(ctx, "yoyodyne-ifd.7", triageDecided(TriageDecisionRepair, decidedRunID), 3, time.Now(), caps)
	var past GrantPastBudgetError
	if !errors.As(err, &past) || past.Left != 2 || !strings.Contains(err.Error(), "which is 2 attempt(s)") {
		t.Fatalf("a repair of 3 attempts with 2 left = %v, want it refused naming the 2 left", err)
	}
	counters, err := store.Counters("yoyodyne-ifd.7")
	if err != nil {
		t.Fatalf("Counters() error = %v", err)
	}
	if counters.RepairGrants != 0 || counters.GrantedRounds != 0 || len(counters.Decisions) != 0 {
		t.Fatalf("the refused repair left %+v on the record, want nothing spent or recorded", counters)
	}
	granted, err := store.GrantRepairExactly(ctx, "yoyodyne-ifd.7", triageDecided(TriageDecisionRepair, decidedRunID), 2, time.Now(), caps)
	if err != nil {
		t.Fatalf("a repair of the 2 attempts left was refused: %v", err)
	}
	if granted.Rounds != 2 || granted.Truncated || granted.Counters.GrantedRounds != 2 || granted.Counters.RoundsUncommitted(caps.ReviewRounds) != 0 {
		t.Fatalf("granted = %+v, want exactly the 2 attempts stated, taken from the budget", granted)
	}
}

// A repair the carry-out would refuse for what the run's record already shows
// is neither offered nor accepted: a run that kept no worktree and branch, an
// approved change stopped on its way to the target branch, and a run handed
// nothing back that is no stall and no kept change. Clearing a kept change is
// not offered on a run that opened no pull request.
func TestARepairTheRecordRulesOutIsNeitherOfferedNorAccepted(t *testing.T) {
	t.Parallel()
	kept := testState(t, StatusFailed)
	kept.Phase = PhaseChecking
	kept.Branch, kept.WorktreePath = "yoyodyne/task/kept", "/state/worktrees/kept"
	kept.BaseCommit, kept.TargetBranch = strings.Repeat("a", 40), "main"
	kept.ProviderSessionID = "session-1"
	kept.CheckFailure = &CheckFailure{Command: "make test", ExitCode: 2, Output: "FAIL"}
	if accepted, _ := DecisionsAccepted(kept); !slices.Contains(accepted, TriageDecisionRepair) {
		t.Fatalf("a run handed a failing check on a kept change accepts %v, want a repair", accepted)
	}
	noWorktree := kept
	noWorktree.WorktreePath = ""
	approved := kept
	approved.CheckFailure = nil
	approved.IntegrationStop = &IntegrationStop{}
	nothingHandedBack := kept
	nothingHandedBack.CheckFailure = nil
	for name, state := range map[string]State{"no worktree": noWorktree, "approved and stopped integrating": approved, "nothing handed back": nothingHandedBack} {
		accepted, refused := DecisionsAccepted(state)
		if slices.Contains(accepted, TriageDecisionRepair) || refused[TriageDecisionRepair] == "" {
			t.Fatalf("%s: accepted %v, want a repair neither offered nor accepted, with a reason", name, accepted)
		}
	}
	if accepted, refused := DecisionsAccepted(kept); slices.Contains(accepted, TriageDecisionRetireKeptChange) || refused[TriageDecisionRetireKeptChange] == "" {
		t.Fatalf("a run with no pull request accepts %v, want no clearing of a kept change", accepted)
	}
}

// Clearing a kept change is carried out only once its item is closed, and an
// entry for a stop is listed only while its item is open, so a stopped run with
// a pull request is not offered it, recording it on the open item is refused,
// and recording it once the item is closed is accepted.
func TestClearingAKeptChangeIsNeitherOfferedNorAcceptedWhileItsItemIsOpen(t *testing.T) {
	t.Parallel()
	run := newListedRun(t)
	stoppedAt := run.state.StartedAt.Add(time.Hour)
	run.state.TargetBranch = "main"
	run.state.ProviderSessionID = "session-1"
	run.state.CheckFailure = &CheckFailure{Command: "make test", ExitCode: 2, Output: "FAIL"}
	run.state.PullRequest = &PullRequest{Remote: "origin", Branch: run.state.Branch, Number: 7, URL: "https://example.invalid/pull/7", HeadCommit: strings.Repeat("b", 40)}
	run.stop(t, stoppedAt, StopChecks)
	if accepted, _ := run.runs.DecisionsAccepted(run.state); !slices.Contains(accepted, TriageDecisionRetireKeptChange) {
		t.Fatalf("a run keeping a pull request accepts %v from its record alone, want clearing its kept change among them", accepted)
	}
	run.line(t, stoppedAt.Add(time.Minute))
	var entry *triage.Entry
	for _, listed := range run.list(t, stoppedAt.Add(time.Hour)) {
		if listed.RunID == run.state.RunID && listed.Class == triage.ClassStoppedRun {
			entry = &listed
			break
		}
	}
	if entry == nil || entry.Binding == nil {
		t.Fatalf("the stopped run's entry carries no binding: %+v", entry)
	}
	if slices.Contains(entry.Accepts, TriageDecisionRetireKeptChange) {
		t.Fatalf("the entry of a stop on an open item offers %v, want no clearing of the kept change", entry.Accepts)
	}
	binding := bound(t, run.state)
	request := func(open bool) error {
		_, err := run.runs.CheckStopDecision(StopDecisionRequest{
			WorkItemID: run.state.WorkItemID, RunID: run.state.RunID, Decision: TriageDecisionRetireKeptChange,
			Binding: binding, Decider: developmentManager, ItemOpen: &open,
		})
		return err
	}
	var notAccepted NotAcceptedError
	if err := request(true); !errors.As(err, &notAccepted) || !strings.Contains(err.Error(), "still open") {
		t.Fatalf("clearing the kept change on an open item = %v, want it refused saying the item is still open", err)
	}
	if err := request(false); err != nil {
		t.Fatalf("clearing the kept change once the item is closed was refused: %v", err)
	}
}

// A repair of an approved change the forge did not merge, with nothing handed
// back, is that change brought up to date onto its target, so it is offered
// only where the record holds what the replay needs, and refused with the
// replay's own reason where it does not: a closed pull request, no standing
// approval, failing forge checks kept with no failing check to hand back, no
// developer session, or the bound on taking the merge up again reached.
func TestARepairOfADroppedMergeIsOfferedOnlyWhereItCanBeReplayed(t *testing.T) {
	t.Parallel()
	dropped := testState(t, StatusFailed)
	dropped.Phase = PhaseIntegrating
	dropped.Branch, dropped.WorktreePath = "yoyodyne/task/kept", "/state/worktrees/kept"
	dropped.BaseCommit, dropped.TargetBranch = strings.Repeat("a", 40), "main"
	dropped.ProviderSessionID = "session-1"
	dropped.ReviewDecision, dropped.ReviewSessionID = ReviewApprove, "review-1"
	dropped.Integration = &Integration{TargetBranch: "main", SourceCommit: strings.Repeat("b", 40), ThroughPullRequest: true}
	dropped.PullRequest = &PullRequest{Remote: "origin", Branch: dropped.Branch, Number: 7, URL: "https://example.invalid/pull/7", HeadCommit: strings.Repeat("b", 40), State: "open"}
	dropped.MergeDrop = &MergeDrop{At: dropped.StartedAt, Reason: "the forge dropped it"}
	if accepted, refused := DecisionsAccepted(dropped); !slices.Contains(accepted, TriageDecisionRepair) {
		t.Fatalf("a replayable dropped merge accepts %v (refused %v), want a repair", accepted, refused[TriageDecisionRepair])
	}

	closed := dropped
	closedRequest := *dropped.PullRequest
	closedRequest.State = "closed"
	closed.PullRequest = &closedRequest
	unapproved := dropped
	unapproved.ReviewDecision = ""
	noSession := dropped
	noSession.ProviderSessionID = ""
	red := dropped
	redRequest := *dropped.PullRequest
	redRequest.Checks = &PullRequestChecks{HeadCommit: redRequest.HeadCommit, ReadAt: dropped.StartedAt, Failing: []FailingCheck{{Name: "test", OnChange: []string{"main.go"}}}}
	red.PullRequest = &redRequest
	resumed := dropped
	for range MaxIntegrationResumptions {
		resumed.IntegrationResumptions = append(resumed.IntegrationResumptions, IntegrationResumption{})
	}
	for name, testCase := range map[string]struct {
		state State
		want  string
	}{
		"closed pull request":  {closed, "is closed"},
		"no standing approval": {unapproved, "no standing approval"},
		"no developer session": {noSession, "no developer session"},
		"failing forge checks": {red, "failing forge checks"},
		"resumptions spent":    {resumed, "resumed"},
	} {
		accepted, refused := DecisionsAccepted(testCase.state)
		if slices.Contains(accepted, TriageDecisionRepair) || !strings.Contains(refused[TriageDecisionRepair], testCase.want) {
			t.Fatalf("%s: accepted %v, refusal %q, want a repair neither offered nor accepted, saying %q", name, accepted, refused[TriageDecisionRepair], testCase.want)
		}
		// What recording refuses is what the list leaves out.
		if state := testCase.state; state.DropReplayRefusal() == "" && !state.MergeWithdrawnOverForgeChecksUnkept() {
			t.Fatalf("%s: the replay's own check finds nothing to refuse, so the carry-out and the list disagree", name)
		}
	}
}

// A re-arm answers a publication's own entry, so the entry for an ordinary stop
// of a run that published a pull request does not offer one, however its
// record reads.
func TestTheEntryForAStopOffersNoRearm(t *testing.T) {
	t.Parallel()
	run := newListedRun(t)
	stoppedAt := run.state.StartedAt.Add(time.Hour)
	head := strings.Repeat("b", 40)
	run.state.TargetBranch = "main"
	run.state.ProviderSessionID = "session-1"
	// An approved change promoted through its pull request, stopped waiting on
	// the forge's merge: the record a re-arm would repeat.
	run.state.Phase = PhaseIntegrating
	run.state.ProviderModel, run.state.ReviewModel = "opus", "opus"
	run.state.ReviewDecision, run.state.ReviewSessionID = ReviewApprove, "review-1"
	run.state.Integration = &Integration{TargetBranch: "main", SourceCommit: head, TargetCommit: head, PreviousTargetCommit: strings.Repeat("a", 40), ThroughPullRequest: true}
	run.state.PullRequest = &PullRequest{Remote: "origin", Branch: run.state.Branch, Number: 7, URL: "https://example.invalid/pull/7", HeadCommit: head, MergeMethod: "squash"}
	run.stop(t, stoppedAt, StopPromotionWait)
	if accepted, refused := run.runs.DecisionsAccepted(run.state); !slices.Contains(accepted, TriageDecisionRearm) {
		t.Fatalf("the run's record alone accepts %v (re-arm refused %q), want a re-arm among them so the entry is what leaves it out", accepted, refused[TriageDecisionRearm])
	}
	run.line(t, stoppedAt.Add(time.Minute))
	for _, listed := range run.list(t, stoppedAt.Add(time.Hour)) {
		if listed.RunID == run.state.RunID && listed.Class == triage.ClassStoppedRun {
			if listed.Binding == nil {
				t.Fatalf("the stopped run's entry carries no binding: %+v", listed)
			}
			if slices.Contains(listed.Accepts, TriageDecisionRearm) {
				t.Fatalf("the entry for a stop offers %v, want no re-arm", listed.Accepts)
			}
			return
		}
	}
	t.Fatal("the stopped run has no entry on the list")
}

// A run not yet ended is owed a continuation rather than a fresh run, so a
// re-run is neither offered nor accepted on it, as the step that carries a
// re-run out refuses it.
func TestARerunIsNotOfferedOnARunNotYetEnded(t *testing.T) {
	t.Parallel()
	running := testState(t, StatusRunning)
	accepted, refused := DecisionsAccepted(running)
	if slices.Contains(accepted, TriageDecisionRerun) || !strings.Contains(refused[TriageDecisionRerun], "rather than ended") {
		t.Fatalf("a run in flight accepts %v (re-run refusal %q), want no re-run", accepted, refused[TriageDecisionRerun])
	}
	if accepted, _ := DecisionsAccepted(testState(t, StatusFailed)); !slices.Contains(accepted, TriageDecisionRerun) {
		t.Fatalf("an ended run accepts %v, want a re-run", accepted)
	}
}

// A stop listed from its docket line alone, of a run whose record is gone, is
// still decided: only who decides is checked, and a decision naming no stop is
// accepted, as it was recorded before decisions were bound to stops.
func TestADecisionOnARunWhoseRecordIsGoneIsCheckedOnlyForWhoDecides(t *testing.T) {
	t.Parallel()
	run := newListedRun(t)
	request := StopDecisionRequest{WorkItemID: run.state.WorkItemID, RunID: "run-fedcba9876543210fedcba9876543210", Decision: TriageDecisionWait, Decider: developmentManager}
	if _, err := run.runs.CheckStopDecision(request); err != nil {
		t.Fatalf("a decision on a run with no record left was refused: %v", err)
	}
	request.Decider = StopDecider{Role: domain.RoleProgramManager}
	if _, err := run.runs.CheckStopDecision(request); err == nil || !strings.Contains(err.Error(), "only the development manager") {
		t.Fatalf("a program manager's decision on a run with no record left = %v, want it refused as not hers", err)
	}
}

// A decision the run's record alone shows will be refused when it is carried
// out is refused when it is recorded, naming the decisions that would be
// accepted: a repair of a run that kept no worktree to continue in is refused,
// naming the re-run, and nothing is recorded.
func TestADecisionCertainToBeRefusedIsRefusedWhenRecorded(t *testing.T) {
	t.Parallel()
	run := newListedRun(t)
	stoppedAt := run.state.StartedAt.Add(time.Hour)
	run.state.TargetBranch = "main"
	run.state.ProviderSessionID = "session-1"
	run.state.CheckFailure = &CheckFailure{Command: "make test", ExitCode: 2, Output: "FAIL"}
	run.state.WorktreePath, run.state.Branch, run.state.BaseCommit, run.state.HarnessCommit = "", "", "", ""
	run.stop(t, stoppedAt, StopChecks)

	err := checkDecision(run, TriageDecisionRepair, bound(t, run.state), developmentManager)
	var refused NotAcceptedError
	if !errors.As(err, &refused) {
		t.Fatalf("CheckStopDecision(repair) = %v, want it refused as not accepted", err)
	}
	if !slices.Contains(refused.Accepted, TriageDecisionRerun) || !strings.Contains(err.Error(), "a re-run is what it needs") {
		t.Fatalf("refusal = %v (accepted %v), want it to name the re-run that would be accepted", err, refused.Accepted)
	}
	if after := reload(t, run.runs, run.state.RunID); len(after.StopDecisions) != 0 {
		t.Fatalf("decisions on the run = %+v, want nothing recorded", after.StopDecisions)
	}
}
