package orchestrator

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// When a re-run is spent, and what the target branch says of a run recorded as
// merged or one that failed while merging (stopped-run recovery slice 6).

// targetAnswer is the remote target branch as a re-run reads it: the commit
// found there, or none, or a read that fails. It keeps what it was asked.
type targetAnswer struct {
	found  string
	err    error
	asked  []string
	target string
}

func (a *targetAnswer) RemoteTargetCarries(_ context.Context, targetBranch string, commits ...string) (gitworktree.TargetReading, error) {
	a.target = targetBranch
	a.asked = append(a.asked, commits...)
	if a.err != nil {
		return gitworktree.TargetReading{}, a.err
	}
	return gitworktree.TargetReading{TargetBranch: targetBranch, Exists: true, Tip: strings.Repeat("e", 40), Found: a.found}, nil
}

// lostClaimRun is a fresh run of the decided re-run that ended, as status,
// before it took the item: no claim time and no worktree.
func lostClaimRun(runID string, status runstate.Status, started time.Time) runstate.State {
	completed := started.Add(35 * time.Second)
	return runstate.State{
		SchemaVersion: runstate.StateSchemaVersion,
		RunID:         runID,
		ProductID:     "yoyodyne",
		RepositoryID:  "yoyodyne",
		WorkItemID:    docketedItem,
		WorkItemTitle: docketedTitle,
		Backend:       "claude-code",
		Status:        status,
		StartedAt:     started,
		UpdatedAt:     completed,
		CompletedAt:   &completed,
		Failure:       "claim the work item: bd update timed out",
		Selection: &runstate.Selection{By: runstate.SelectedByDevelopmentManager, Reason: rerunReasoning,
			At: started, RerunOf: docketedRunID},
	}
}

// A fresh run cancelled before it held the item bought nothing, so the re-run
// is given back and is not counted as carried out: the case of the re-run that
// was cancelled 35 seconds after starting when the write marking the item taken
// failed.
func TestAFreshRunCancelledBeforeItHeldTheItemGivesTheRerunBack(t *testing.T) {
	t.Parallel()

	harness := newRerunHarness(t, stoppedState())
	fresh := lostClaimRun(spentOnRunID, runstate.StatusCancelled, docketedNow.Add(time.Minute))
	fresh.Failure = ""
	if err := harness.runs.Create(fresh); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	harness.outcome = Outcome{RunID: fresh.RunID, WorkItemID: docketedItem, Status: runstate.StatusCancelled}
	result, err := harness.rerunner().Rerun(context.Background(), rerunRequest())
	if err != nil {
		t.Fatalf("Rerun() error = %v", err)
	}
	if !result.ClaimGivenBack || !result.NeverHeldItem {
		t.Fatalf("result = %#v, want the re-run given back for a run that never held the item", result)
	}
	if claimed, err := harness.reruns.Claimed(docketedItem); err != nil || len(claimed) != 0 {
		t.Fatalf("claimed = %#v, %v, want no re-run counted as carried out", claimed, err)
	}
	if len(harness.noted) != 1 || !strings.Contains(harness.noted[0], "never held the item") || !strings.Contains(harness.noted[0], "cancelled") {
		t.Fatalf("notes = %q, want the item told the run never held it and how it ended", harness.noted)
	}
}

// One decision has its claim given back for fresh runs that never took the item
// at most MaxLostRerunClaims times. The last is given back too, and the decision
// is then refused for good, so a tracker that keeps refusing the claim does not
// start a short run at every pull.
func TestRepeatedLostClaimsOfOneDecisionStopAtTheBound(t *testing.T) {
	t.Parallel()

	harness := newRerunHarness(t, stoppedState())
	// Before the decision: not counted against it.
	if err := harness.runs.Create(lostClaimRun("run-00000000000000000000000000000001", runstate.StatusFailed, docketedNow.Add(-time.Hour))); err != nil {
		t.Fatal(err)
	}
	ids := []string{"run-00000000000000000000000000000002", "run-00000000000000000000000000000003", "run-00000000000000000000000000000004"}
	for index, id := range ids {
		fresh := lostClaimRun(id, runstate.StatusFailed, docketedNow.Add(time.Duration(index+1)*time.Minute))
		if err := harness.runs.Create(fresh); err != nil {
			t.Fatal(err)
		}
		harness.outcome = Outcome{RunID: id, WorkItemID: docketedItem, Status: runstate.StatusFailed}
		harness.failure = errors.New(fresh.Failure)
		result, err := harness.rerunner().Rerun(context.Background(), rerunRequest())
		if !result.ClaimGivenBack {
			t.Fatalf("attempt %d: result = %#v, want every claim given back", index+1, result)
		}
		if index < MaxLostRerunClaims-1 {
			if carryOutCause(err) != "" || !result.Started {
				t.Fatalf("attempt %d: error = %v, started = %t, want the decision left to be carried out again", index+1, err, result.Started)
			}
			continue
		}
		if carryOutCause(err) != triage.CarryOutClaimLostRepeatedly || result.Started {
			t.Fatalf("attempt %d: error = %v (cause %q), want the decision refused for good", index+1, err, carryOutCause(err))
		}
		if gate, clears := carryOutGate(err); gate != runstate.TriageGateHarness || !strings.Contains(clears, "new decision") {
			t.Fatalf("gate = %q, clears = %q, want a new decision named", gate, clears)
		}
	}
	if claimed, _ := harness.reruns.Claimed(docketedItem); len(claimed) != 0 {
		t.Fatalf("claimed = %#v, want no re-run counted as carried out", claimed)
	}
	last := harness.noted[len(harness.noted)-1]
	if !strings.Contains(last, "stops carrying it out") {
		t.Fatalf("last note = %q, want it to say the harness stops", last)
	}
}

// recordedAsMerged is a run the record says landed through its pull request,
// whose item is still open.
func recordedAsMerged() runstate.State {
	state := publishedState(time.Hour)
	commit := state.PullRequest.HeadCommit
	state.TargetBranch = "main"
	state.Integration = &runstate.Integration{TargetBranch: "main", SourceCommit: commit, TargetCommit: commit,
		PreviousTargetCommit: strings.Repeat("a", 40), ThroughPullRequest: true}
	state.PullRequest.Merged = true
	state.PullRequest.State = "MERGED"
	state.WorktreeRemoved, state.BranchRemoved = true, true
	return state
}

// failedMerging is a run that failed after its change was promoted and handed
// to the forge to merge.
func failedMerging() runstate.State {
	state := recordedAsMerged()
	state.Status = runstate.StatusFailed
	state.Phase = runstate.PhaseIntegrating
	state.PullRequest.Merged = false
	state.PullRequest.State = "OPEN"
	state.Failure = "merge pull request 42: could not reach github.com"
	state.WorktreeRemoved, state.BranchRemoved = false, false
	return state
}

// A run recorded as merged whose commit is on the target branch is finished:
// the re-run is refused for good and names the escalation that settles it, never asking
// the forge to merge again, and nothing is claimed or started.
func TestARerunOfARunRecordedAsMergedWhoseCommitLandedIsRefusedAsFinished(t *testing.T) {
	t.Parallel()

	for name, stopped := range map[string]runstate.State{"recorded as merged": recordedAsMerged(), "failed while merging": failedMerging()} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			harness := newRerunHarness(t, stopped)
			target := &targetAnswer{found: stopped.Integration.TargetCommit}
			rerunner := harness.rerunner()
			rerunner.Target = target
			result, err := rerunner.Rerun(context.Background(), rerunRequest())
			if carryOutCause(err) != triage.CarryOutMergeLanded {
				t.Fatalf("Rerun() error = %v, want it refused as finished", err)
			}
			// Finishing the merge of a promoted run is not built yet, and the recovery
			// tool refuses this run, so the refusal must not send her to it: it names
			// the escalation that works now, and never a re-arm.
			if RecoveryFinishable(stopped) == nil {
				t.Fatal("the recovery tool accepts finishing this run's merge; the refusal should name it again")
			}
			for _, words := range []string{err.Error(), func() string { _, clears := carryOutGate(err); return clears }()} {
				if !strings.Contains(words, "escalat") || !strings.Contains(words, "Lead Product Manager") ||
					strings.Contains(words, "recovery tool") || strings.Contains(words, "rearm") || strings.Contains(words, "re-arm") {
					t.Fatalf("refusal says %q, want the escalation named and neither the recovery tool nor a re-arm", words)
				}
			}
			if result.Started || len(harness.started) != 0 {
				t.Fatalf("started = %#v, want nothing started", harness.started)
			}
			if _, claimed, _ := harness.reruns.Find(triage.Key(triage.ClassStoppedRun, docketedRunID)); claimed {
				t.Fatal("a refused re-run spent its claim")
			}
			if target.target != "main" || len(target.asked) == 0 {
				t.Fatalf("read %q for %v, want main read for the run's commits", target.target, target.asked)
			}
		})
	}
}

// A run recorded as merged whose commit is not on the target branch has the
// disagreement written on its record, and the re-run goes ahead.
func TestARerunOfARunRecordedAsMergedWhoseCommitIsAbsentRecordsItAndGoesAhead(t *testing.T) {
	t.Parallel()

	harness := newRerunHarness(t, recordedAsMerged())
	rerunner := harness.rerunner()
	rerunner.Target = &targetAnswer{}
	result, err := rerunner.Rerun(context.Background(), rerunRequest())
	if err != nil || !result.Started || len(harness.started) != 1 {
		t.Fatalf("Rerun() = %#v, %v, want the fresh run started", result, err)
	}
	if !strings.Contains(result.MergeNotLanded, "recorded as merged") || !strings.Contains(result.Render(), "goes ahead") {
		t.Fatalf("result says %q, want what main showed", result.MergeNotLanded)
	}
	stopped, err := harness.runs.Load(docketedRunID)
	if err != nil {
		t.Fatal(err)
	}
	if stopped.MergeDisagreement == nil || stopped.MergeDisagreement.TargetBranch != "main" {
		t.Fatalf("disagreement = %#v, want it written on the stopped run", stopped.MergeDisagreement)
	}
}

// A run that failed while merging goes ahead once the target branch has been
// read and found not to carry its commit; nothing is written on it, since its
// record does not claim a merge.
func TestARerunOfARunThatFailedWhileMergingGoesAheadOnceTheCommitIsFoundAbsent(t *testing.T) {
	t.Parallel()

	harness := newRerunHarness(t, failedMerging())
	target := &targetAnswer{}
	rerunner := harness.rerunner()
	rerunner.Target = target
	result, err := rerunner.Rerun(context.Background(), rerunRequest())
	if err != nil || !result.Started {
		t.Fatalf("Rerun() = %#v, %v, want the fresh run started", result, err)
	}
	if len(target.asked) == 0 || !strings.Contains(result.MergeNotLanded, "failed while merging") {
		t.Fatalf("asked %v, result says %q, want the target read first", target.asked, result.MergeNotLanded)
	}
	stopped, _ := harness.runs.Load(docketedRunID)
	if stopped.MergeDisagreement != nil {
		t.Fatalf("disagreement = %#v, want none on a run not recorded as merged", stopped.MergeDisagreement)
	}
}

// A target branch that cannot be read, or a harness wired without the read,
// starts nothing and spends nothing: a re-run started on a guess may do landed
// work again.
func TestARerunOfAMergingRunWhoseTargetCannotBeReadSpendsNothing(t *testing.T) {
	t.Parallel()

	for name, target := range map[string]MergeDisagreementReader{"read fails": &targetAnswer{err: errors.New("fetch origin: connection reset")}, "not wired": nil} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			harness := newRerunHarness(t, failedMerging())
			rerunner := harness.rerunner()
			rerunner.Target = target
			_, err := rerunner.Rerun(context.Background(), rerunRequest())
			if err == nil || carryOutCause(err) != "" || !strings.Contains(err.Error(), "nothing was claimed") {
				t.Fatalf("Rerun() error = %v, want a refusal that spends nothing and may be asked again", err)
			}
			if len(harness.started) != 0 {
				t.Fatal("a fresh run was started without knowing whether the change landed")
			}
		})
	}
}

// A give-back of a re-run whose fresh run took the item and worked on it is
// refused, whether the claim names that run or, because the carry-out died
// before writing it, names none: giving it back would start the work twice.
func TestAGiveBackOfARerunAFreshRunWorkedOnIsRefused(t *testing.T) {
	t.Parallel()

	for _, named := range []bool{true, false} {
		t.Run(map[bool]string{true: "claim names the run", false: "claim names no run"}[named], func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			harness := newRerunHarness(t, stoppedState())
			key := triage.Key(triage.ClassStoppedRun, docketedRunID)
			claim, err := harness.reruns.Claim(ctx, runstate.Rerun{DocketKey: key, PriorRunID: docketedRunID,
				WorkItemID: docketedItem, Reason: rerunReasoning, ClaimedAt: docketedNow})
			if err != nil {
				t.Fatal(err)
			}
			worked := lostClaimRun(spentOnRunID, runstate.StatusSucceeded, docketedNow.Add(time.Minute))
			claimedAt := worked.StartedAt
			worked.WorkItemClaimedAt = &claimedAt
			worked.WorktreePath, worked.Branch, worked.BaseCommit = "/state/worktrees/fresh", "yoyodyne/task/fresh", strings.Repeat("a", 40)
			worked.Phase = runstate.PhaseDeveloping
			worked.ProviderSessionID = "developer-session"
			worked.Failure = ""
			if err := harness.runs.Create(worked); err != nil {
				t.Fatal(err)
			}
			if named {
				if _, err := harness.reruns.Settle(ctx, key, worked.RunID, claim.Preserved); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := harness.reruns.DecideClaim(ctx, key, runstate.RerunClaimDecision{
				Decision: runstate.RerunClaimGiveBack, Reason: "it bought nothing",
				DecidedBy: "development manager", Conversation: decidedIn, Turn: decidedOnTurn,
			}); err != nil {
				t.Fatal(err)
			}
			giver := ClaimGiver{Claims: harness.reruns, Runs: harness.runs, Clock: docketClock{}}
			ask := worked.RunID
			if !named {
				ask = docketedRunID
			}
			if _, err := giver.GiveBack(ctx, ask, "someone"); err == nil || !strings.Contains(err.Error(), "worked on it") {
				t.Fatalf("GiveBack() error = %v, want it refused because the fresh run worked on the item", err)
			}
			if claimed, _ := harness.reruns.Claimed(docketedItem); len(claimed) != 1 {
				t.Fatalf("claimed = %d, want the re-run still spent", len(claimed))
			}
		})
	}
}

// A re-run refused because the stopped run's change is already on the target
// branch keeps holding its item, though that run left no branch or worktree:
// releasing it would let an ordinary pull start the finished work again. The
// refusal names the escalation, not a fresh pull.
func TestACarryOutRefusedAsMergeLandedReleasesNoHold(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	harness := newRerunHarness(t, recordedAsMerged())
	carrying := harness.carryOut()
	rerunner := harness.rerunner()
	rerunner.Target = &targetAnswer{found: recordedAsMerged().Integration.TargetCommit}
	carrying.Rerunner = rerunner
	task := theOneOutstanding(t, carrying)
	carried, _, err := carrying.Carry(ctx, task)
	if err != nil {
		t.Fatalf("Carry() error = %v", err)
	}
	if carried.Carried || len(harness.started) != 0 || carried.Cause != triage.CarryOutMergeLanded {
		t.Fatalf("carried = %#v, want the re-run refused as merge-landed", carried)
	}
	if carried.ReleasedHold {
		t.Fatalf("carried = %#v, want no hold released for a change already landed", carried)
	}
	counters, err := harness.runs.Triage().Counters(docketedItem)
	if err != nil {
		t.Fatal(err)
	}
	for _, note := range counters.PendingCarryOutNotes {
		if strings.Contains(note, "next pull may start it") || strings.Contains(note, "records a re-run") {
			t.Fatalf("note = %q, want no fresh pull offered for finished work", note)
		}
	}
	held, err := readmodel.HeldForAPerson(ctx, harness.runs, harness.runs.Triage(), nil, nil)
	if err != nil {
		t.Fatalf("HeldForAPerson() error = %v", err)
	}
	if _, isHeld := held.Reason(docketedItem); !isHeld {
		t.Fatal("the item was released for a fresh pull although its change is on the target branch")
	}
}
