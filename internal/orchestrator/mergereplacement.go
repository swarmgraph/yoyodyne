package orchestrator

// A run recorded as merged whose change never reached the target branch is a
// lost change, and the merge disagreement sweep lists it for the development
// manager (mergedisagreement.go). Some of those changes were not lost: the work
// item was rebuilt, by a later run of the item or of an item filed beneath it,
// and that run's change landed. This file is the part of the sweep that tells
// the two apart. For a run whose disagreement stands and whose item is closed,
// it reads the target branch for a later run's landing commit, and where the
// branch carries one it records the run as replaced by that change
// (runstate.MergeReplacement), which is what stops the run being counted as
// merged and takes it off the development manager's list. Where no such change
// is on the branch, the run stays listed as a lost change.
//
// The evidence is the target branch, read each time, and never a record alone:
// a later run that says it merged is only a candidate until the branch is found
// to carry its commit. An item still open is never read for a replacement,
// because its work is by the tracker's own account not done.

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// maxReplacementReads bounds how many later runs one sweep reads the target
// branch for, for one replaced run. Each read is a fetch of the remote target.
// A run whose replacement lies past it stays listed, and is said to.
const maxReplacementReads = 5

// replacementCandidate reports a run the sweep may record as replaced: one an
// earlier read already found missing from its target branch, that still says
// it succeeded with its change integrated, and that nothing has answered yet.
// It need not still be recorded as merged in every other respect: a run whose
// dropped merge already keeps it from that (runstate.State.MergeDropped) still
// says on its record that its change was integrated, and it is the same false
// claim.
func replacementCandidate(state runstate.State) bool {
	return state.MergeDisagreement != nil && state.MergeReplacement == nil && state.Retirement == nil &&
		state.Status == runstate.StatusSucceeded && state.Integration != nil && state.PullRequest != nil &&
		!state.HarnessAuthored()
}

// replacing reports a later run whose change may have carried replaced's work:
// a run of the same item or of one filed beneath it, started after replaced,
// recorded as merged into the same target branch, and not itself in doubt.
func replacing(replaced, later runstate.State) bool {
	if later.RunID == replaced.RunID || !later.StartedAt.After(replaced.StartedAt) {
		return false
	}
	if later.WorkItemID != replaced.WorkItemID && !strings.HasPrefix(later.WorkItemID, replaced.WorkItemID+".") {
		return false
	}
	return later.RecordedAsMerged() && later.MergeDisagreement == nil && !later.HarnessAuthored() &&
		later.Integration.TargetBranch == replaced.Integration.TargetBranch
}

// landingCommits are the commits a run's landing may be found on the target
// branch by: what its integration recorded, and the merge commit the forge
// named for its pull request.
func landingCommits(state runstate.State) []string {
	commits := []string{state.Integration.TargetCommit}
	if state.PullRequest != nil && state.PullRequest.MergeCommit != "" {
		commits = append(commits, state.PullRequest.MergeCommit)
	}
	return commits
}

// findReplacement reads, for one run whose disagreement stands and whose item is
// closed, whether its own change has reached the target branch since, and if
// not, whether a later run's change that carried its work is there. It records
// a replacement it finds, and closes the run's entry on the development
// manager's list; one it does not find leaves the run listed as a lost change.
func (r Reconciler) findReplacement(ctx context.Context, reader MergeDisagreementReader, recorded runstate.State, every []runstate.State) MergeDisagreementFinding {
	published := *recorded.PullRequest
	finding := MergeDisagreementFinding{RunID: recorded.RunID, WorkItemID: recorded.WorkItemID, Number: published.Number,
		ForgeState: recorded.MergeDisagreement.ForgeState}
	target := recorded.Integration.TargetBranch
	own, err := reader.RemoteTargetCarries(ctx, target, recorded.Integration.TargetCommit, published.MergeCommit)
	if err != nil {
		finding.Failure = fmt.Errorf("read %s for run %s: %w", target, recorded.RunID, err).Error()
		return finding
	}
	if own.Found != "" {
		finding.OnTarget = true
		if r.Docket != nil {
			settled, err := r.Docket.SettlePublication(recorded,
				fmt.Sprintf("%s now carries %s, so the change run %s was recorded as merging is on its target branch", target, own.Found, recorded.RunID))
			if err != nil {
				finding.Failure = fmt.Errorf("close the merge disagreement of run %s, whose change is now on %s: %w", recorded.RunID, target, err).Error()
			}
			finding.Settled = settled > 0
		}
		return finding
	}
	var later []runstate.State
	for _, state := range every {
		if replacing(recorded, state) {
			later = append(later, state)
		}
	}
	// The earliest landing is read first: it is the one that first carried the
	// work, and a later one only built on it.
	sort.SliceStable(later, func(i, j int) bool { return later[i].StartedAt.Before(later[j].StartedAt) })
	for index, state := range later {
		if index == maxReplacementReads {
			finding.Detail = fmt.Sprintf("%d later runs of %s are recorded as merged and only the first %d were read for its work; the next sweep reads them again",
				len(later), recorded.WorkItemID, maxReplacementReads)
			return finding
		}
		reading, err := reader.RemoteTargetCarries(ctx, target, landingCommits(state)...)
		if err != nil {
			finding.Failure = fmt.Errorf("read %s for run %s, which may have carried the work of run %s: %w", target, state.RunID, recorded.RunID, err).Error()
			return finding
		}
		if reading.Found == "" {
			continue
		}
		return r.recordReplacement(ctx, recorded, state, reading.Found, finding)
	}
	finding.Detail = fmt.Sprintf("%s is closed, and no later run of it or of an item filed beneath it has a change %s carries, so run %s is still a lost change",
		recorded.WorkItemID, target, recorded.RunID)
	return finding
}

// recordReplacement writes on the replaced run, through the run store's narrow
// update, the later run whose landing commit the target branch was found to
// carry, and closes the run's entry on the development manager's list.
func (r Reconciler) recordReplacement(ctx context.Context, replaced, by runstate.State, commit string, finding MergeDisagreementFinding) MergeDisagreementFinding {
	now := r.clock().Now()
	replacement := runstate.MergeReplacement{
		FoundAt:      now,
		TargetBranch: replaced.Integration.TargetBranch,
		RunID:        by.RunID,
		WorkItemID:   by.WorkItemID,
		Commit:       commit,
	}
	if by.PullRequest != nil {
		replacement.PullRequest = by.PullRequest.Number
	}
	replacement.Detail = fmt.Sprintf("run %s is recorded as merged at %s, which %s does not carry; its work item %s is closed, and %s carries %s from run %s of %s, so run %s is %s",
		replaced.RunID, replaced.Integration.TargetCommit, replacement.TargetBranch, replaced.WorkItemID,
		replacement.TargetBranch, commit, by.RunID, by.WorkItemID, replaced.RunID, replacement.Says())
	updated, err := r.Store.Update(ctx, replaced.RunID, runstate.MergeReplacementFound{Replacement: replacement, At: now})
	if err != nil {
		finding.Failure = fmt.Errorf("record on run %s that run %s carried its work onto %s: %w", replaced.RunID, by.RunID, replacement.TargetBranch, err).Error()
		return finding
	}
	if updated.MergeReplacement == nil {
		finding.Kept = fmt.Sprintf("run %s changed while %s was read, so what it records now is what changed it", replaced.RunID, replacement.TargetBranch)
		return finding
	}
	finding.Replaced = true
	finding.ReplacedBy = updated.MergeReplacement.Says()
	finding.Detail = updated.MergeReplacement.Detail
	if r.Docket != nil {
		if _, err := r.Docket.SettlePublication(updated, "run "+replaced.RunID+" was "+updated.MergeReplacement.Says()); err != nil {
			finding.Failure = fmt.Errorf("close the merge disagreement of run %s, whose work run %s carried: %w", replaced.RunID, by.RunID, err).Error()
		}
	}
	return finding
}
