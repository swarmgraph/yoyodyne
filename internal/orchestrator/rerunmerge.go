package orchestrator

// Two things a re-run settles before it spends anything, beside the gates in
// rerun.go: whether the stopped run's change is already on its target branch,
// and how often one decision may have its claim given back for fresh runs that
// never took the item (docs/designs/stopped-runs-design.md, section 8, rerun).
//
// A run recorded as merged, or one that failed while merging, may have landed
// its change whatever its record says, and a fresh run of it would do the work
// a second time. So the remote target branch is read first. Where the change is
// there, the re-run is refused for good, naming finishing the merge as the
// decision to take; it never suggests asking the forge to merge again, because
// the forge already has. Where it is not there, a run recorded as merged has the
// disagreement written on its record, as the merge disagreement sweep writes it,
// and the re-run goes ahead.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// MaxLostRerunClaims is how many fresh runs one re-run decision may start that
// end before taking the item. Each of them has its claim given back, because
// it bought nothing; the one that reaches this bound has its claim given back
// as well, and the harness then stops carrying the decision out, so a tracker
// that keeps refusing the claim does not produce a short run at every pull. A
// new decision by the development manager starts the count again.
const MaxLostRerunClaims = 3

// failedWhileMerging reports a run that ended without succeeding after its
// change was handed to be merged: promoted, its merge dropped, or stopped on
// its way to the merge with a pull request open.
func failedWhileMerging(state runstate.State) bool {
	if !state.Status.Terminal() || state.Status == runstate.StatusSucceeded || state.PullRequest == nil {
		return false
	}
	return state.Integration != nil || state.MergeDropped() || state.IntegrationStop != nil
}

// mergeCommitsOf is the target branch a run's change would be on and the
// commits that would show it there: the promoted commit, the pull request's
// head, and the merge commit the forge named.
func mergeCommitsOf(state runstate.State) (string, []string) {
	target := strings.TrimSpace(state.TargetBranch)
	var commits []string
	add := func(commit string) {
		if commit = strings.TrimSpace(commit); commit != "" {
			commits = append(commits, commit)
		}
	}
	if state.Integration != nil {
		if branch := strings.TrimSpace(state.Integration.TargetBranch); branch != "" {
			target = branch
		}
		add(state.Integration.TargetCommit)
	}
	if state.PullRequest != nil {
		add(state.PullRequest.HeadCommit)
		add(state.PullRequest.MergeCommit)
	}
	return target, commits
}

// mergeNotLanded reads the target branch for a run recorded as merged or one
// that failed while merging, and says what it found where the change is not
// there. It returns empty for every other run, which it does not read for.
//
// A change found on the target refuses the re-run for good (merge-landed). A
// branch that could not be read refuses it for now, spending nothing, because a
// re-run started on a guess may do landed work again. A run recorded as merged
// whose change is not there has the disagreement written on its record before
// the re-run goes ahead.
func (r Rerunner) mergeNotLanded(ctx context.Context, prior runstate.State) (string, error) {
	recordedMerged := disagreementCandidate(prior)
	if !recordedMerged && !failedWhileMerging(prior) {
		return "", nil
	}
	target, commits := mergeCommitsOf(prior)
	if target == "" || len(commits) == 0 {
		return fmt.Sprintf("run %s records no target branch and commit to look for, so nothing of its change can be on a target branch", prior.RunID), nil
	}
	how := "failed while merging"
	if recordedMerged {
		how = "is recorded as merged"
	}
	if r.Target == nil {
		return "", unspentRefusal(fmt.Errorf("run %s %s, and this harness was wired without a way to read %s, so whether its change already landed is not known and no fresh run is started on a guess", prior.RunID, how, target))
	}
	reading, err := r.Target.RemoteTargetCarries(ctx, target, commits...)
	if err != nil {
		return "", unspentRefusal(fmt.Errorf("run %s %s, and %s could not be read to find whether its change already landed: %w", prior.RunID, how, target, err))
	}
	if reading.Found != "" {
		return "", permanentCarryOut(triage.CarryOutMergeLanded, fmt.Errorf(
			"run %s %s, and %s carries %s, so its change has landed and a fresh run would do the work again: the re-run is refused as finished, and the decision to take is finishing the merge (finish-merge), which confirms the commit, closes the item and brings the local target branch up to date",
			prior.RunID, how, target, reading.Found))
	}
	found := describeReading(reading, commits[0], strings.Join(commits[1:], ", "))
	if recordedMerged {
		if err := r.recordDisagreement(ctx, prior, reading, found); err != nil {
			return "", unspentRefusal(err)
		}
	}
	return fmt.Sprintf("run %s %s, but %s, so the re-run goes ahead", prior.RunID, how, found), nil
}

// recordDisagreement writes on the stopped run's record that its target branch
// does not carry the change it is recorded as merging, under the run's own
// lease. A disagreement already on the record is left as it stands.
func (r Rerunner) recordDisagreement(ctx context.Context, prior runstate.State, reading gitworktree.TargetReading, found string) error {
	state, lease, err := r.Runs.AdoptRun(ctx, prior.RunID)
	if errors.Is(err, runstate.ErrRunHeld) {
		return fmt.Errorf("a live process holds run %s, so what its target branch shows is that process's to record", prior.RunID)
	}
	if err != nil {
		return fmt.Errorf("take run %s to record that its target branch does not carry its change: %w", prior.RunID, err)
	}
	defer lease.Release()
	if state.MergeDisagreement != nil || !disagreementCandidate(state) {
		return nil
	}
	state.MergeDisagreement = newMergeDisagreement(state, reading, state.PullRequest.State,
		fmt.Sprintf("run %s is recorded as merged and a re-run of it was decided, but %s", state.RunID, found), r.now())
	state.UpdatedAt = r.now()
	if err := r.Runs.Save(state); err != nil {
		return fmt.Errorf("record on run %s that its target branch does not carry its change: %w", state.RunID, err)
	}
	return nil
}

// lostClaimsSince counts the fresh runs of this stoppage, started at or after
// the decision was made, that ended before taking the item. A listing that
// cannot be read counts as nothing lost, which is the give-back the harness
// made before the bound existed.
func (r Rerunner) lostClaimsSince(entry triage.Entry, decidedAt time.Time) int {
	runs, err := r.Runs.Runs(entry.WorkItemID)
	if err != nil {
		return 0
	}
	lost := 0
	for _, state := range runs {
		if state.Selection == nil || state.Selection.RerunOf != entry.RunID || state.StartedAt.Before(decidedAt) {
			continue
		}
		if state.EndedBeforeClaiming() {
			lost++
		}
	}
	return lost
}
