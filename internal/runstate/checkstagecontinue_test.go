package runstate

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func unfinishedAtItsLimit(elapsed, limit int64) State {
	return State{
		RunID: "run-" + strings.Repeat("a", 32), WorkItemID: "yoyodyne-task", Status: StatusTimedOut, Phase: PhaseChecking,
		WorktreePath: "/tmp/w", Branch: "b", BaseCommit: "c", TargetBranch: "main", ProviderSessionID: "session",
		HarnessCommit: "abc", RepairAttempts: 1,
		CheckStage: &CheckStage{StartedAt: time.Now(), BoundSeconds: 10800, Command: "make race",
			CheckStoppedAtLimit: true, CheckLimitSeconds: limit, CheckElapsedSeconds: elapsed},
	}
}

// The time allowance is fixed at three times the limit the check had when it
// first stopped, so a limit the load lengthened afterwards spends it sooner
// rather than buying more: here one rerun under a doubled limit reaches it
// with a rerun still uncounted.
func TestAnUnfinishedCheckStopsAtItsTimeAllowanceBeforeItsRerunCount(t *testing.T) {
	t.Parallel()
	state := unfinishedAtItsLimit(1800, 1800)
	stop, ok := state.UnfinishedCheck()
	if !ok || stop.AllowanceSeconds != 5400 || stop.Commit != "abc" || stop.Attempt != 1 || !stop.CheckLimit {
		t.Fatalf("UnfinishedCheck() = %#v, %t; want make race on attempt 1 at abc with a 90m allowance", stop, ok)
	}
	if !state.HarnessContinuesCheckStage() {
		t.Fatal("a first stop at the check's limit is not run again")
	}
	stop.ContinuedAt, stop.Reason = time.Now(), "rerun"
	state.CheckStageContinuations = []CheckStageContinuation{stop}
	if remaining, bounded := state.CheckRerunRemaining("make race"); !bounded || remaining != time.Hour {
		t.Fatalf("CheckRerunRemaining() = %s, %t; want an hour left", remaining, bounded)
	}
	state.CheckStage.CheckLimitSeconds, state.CheckStage.CheckElapsedSeconds = 3600, 3600
	if state.HarnessContinuesCheckStage() {
		t.Fatal("a check that spent its whole allowance is run again")
	}
	if spent := state.CheckRerunSpent(); !strings.Contains(spent, "allowance of 90m (3 times its 30m limit)") {
		t.Fatalf("CheckRerunSpent() = %q, want the allowance named", spent)
	}
	if says := state.CheckStageStopSays(); !strings.Contains(says, "did not finish") || !strings.Contains(says, "development manager's decision") {
		t.Fatalf("CheckStageStopSays() = %q", says)
	}
}

// Reruns of an earlier candidate do not count against this one, and a rerun
// written before reruns named their candidate counts against whatever
// candidate the run holds, so an upgrade cannot reset a bound.
func TestCheckRerunsCountOnlyAgainstTheirCandidate(t *testing.T) {
	t.Parallel()
	state := unfinishedAtItsLimit(1800, 1800)
	earlier := CheckStageContinuation{Command: "make race", ContinuedAt: time.Now(), Reason: "rerun", Attempt: 0, Commit: "old", ElapsedSeconds: 1800, LimitSeconds: 1800}
	state.CheckStageContinuations = []CheckStageContinuation{earlier, earlier}
	if len(state.CheckReruns()) != 0 || !state.HarnessContinuesCheckStage() {
		t.Fatalf("CheckReruns() = %#v, want none on this candidate", state.CheckReruns())
	}
	if err := state.Validate(); err != nil && strings.Contains(err.Error(), "check reruns") {
		t.Fatalf("Validate() = %v, want reruns of another candidate allowed", err)
	}
	legacy := CheckStageContinuation{Command: "make race", ContinuedAt: time.Now(), Reason: "continued"}
	state.CheckStageContinuations = []CheckStageContinuation{legacy, legacy}
	if len(state.CheckReruns()) != 2 || state.HarnessContinuesCheckStage() {
		t.Fatalf("CheckReruns() = %#v, want unnamed reruns counted against this candidate", state.CheckReruns())
	}
}

// A restart neither resets a check's reruns nor its time allowance: both are on
// the run's record, which the session that comes back reads as it was saved,
// and taking the run up again clears its stop and nothing else.
func TestARestartResetsNeitherACheckRerunsNorItsAllowance(t *testing.T) {
	t.Parallel()
	state := unfinishedAtItsLimit(1800, 1800)
	stop, _ := state.UnfinishedCheck()
	stop.ContinuedAt, stop.Reason = time.Now().UTC(), "rerun"
	state.CheckStageContinuations = []CheckStageContinuation{stop, stop}
	state.Status = StatusRunning
	state.RedeployStop = &RedeployStop{Phase: PhaseChecking, At: time.Now().UTC()}

	saved, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	var restarted State
	if err := json.Unmarshal(saved, &restarted); err != nil {
		t.Fatal(err)
	}
	// What taking the run up again does to the stop (the pipeline's resumeRun).
	readopted := *restarted.RedeployStop
	restarted.Readopted, restarted.RedeployStop = &readopted, nil
	restarted.Status = StatusTimedOut
	if reruns := len(restarted.CheckReruns()); reruns != 2 {
		t.Fatalf("CheckReruns() after a restart = %d, want the 2 recorded before it", reruns)
	}
	if spent := restarted.CheckRerunSpent(); !strings.Contains(spent, "run again 2 times on this candidate") {
		t.Fatalf("CheckRerunSpent() after a restart = %q, want the bound still spent", spent)
	}
	if restarted.HarnessContinuesCheckStage() {
		t.Fatal("a restart gave a check whose reruns were spent another one")
	}
}

// An approved change whose merge candidate was checked over the whole module,
// and passed, before the merge queue held it stands at its approved step,
// even recorded at its checks: its approval and that evidence are both bound
// to the commit it holds. A narrowed pass, another commit or another attempt is
// not that, and earns its checks and review again.
func TestAnApprovedChangeCheckedWholeBeforeTheQueueHeldItStandsAtItsPromotion(t *testing.T) {
	t.Parallel()
	held := State{
		RunID: "run-" + strings.Repeat("b", 32), WorkItemID: "yoyodyne-task", Status: StatusFailed, Phase: PhaseChecking,
		WorktreePath: "/tmp/w", Branch: "b", BaseCommit: "c", TargetBranch: "main", ProviderSessionID: "session",
		HarnessCommit: "abc", RepairAttempts: 1,
		ReviewDecision: ReviewApprove, ReviewSessionID: "reviewer", ReviewHeadCommit: "abc",
		ChecksPassed:    &ChecksPassed{Content: "content", Attempt: 1, Commit: "abc", Commands: []string{"make test"}, At: time.Now().UTC()},
		IntegrationStop: &IntegrationStop{Cause: CauseMergeQueueHeld, Phase: PhaseChecking, RecordedAt: time.Now().UTC()},
	}
	if !held.CheckedWholeSinceApproval() || !held.ApprovedAwaitingIntegration() || !held.ResumableIntegration() {
		t.Fatalf("a held change checked whole since its approval: checked whole %t, approved awaiting %t, resumable %t; want all true",
			held.CheckedWholeSinceApproval(), held.ApprovedAwaitingIntegration(), held.ResumableIntegration())
	}
	for name, change := range map[string]func(*State){
		"narrowed evidence":           func(s *State) { s.ChecksPassed.Narrowed = "the packages the change touches" },
		"evidence for a commit since": func(s *State) { s.HarnessCommit = "def" },
		"an approval of another head": func(s *State) { s.ReviewHeadCommit = "old" },
		"evidence on another attempt": func(s *State) { s.ChecksPassed.Attempt = 0 },
		"no approval":                 func(s *State) { s.ReviewDecision = "" },
		"no evidence":                 func(s *State) { s.ChecksPassed = nil },
		"a landed change":             func(s *State) { s.Integration = &Integration{} },
	} {
		run := held
		passed := *held.ChecksPassed
		run.ChecksPassed = &passed
		change(&run)
		if run.CheckedWholeSinceApproval() || run.ApprovedAwaitingIntegration() {
			t.Errorf("%s: checked whole %t, approved awaiting %t; want neither", name, run.CheckedWholeSinceApproval(), run.ApprovedAwaitingIntegration())
		}
	}
}
