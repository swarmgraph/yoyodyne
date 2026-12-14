package readmodel

import (
	"maps"
	"slices"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/workref"
)

// deliveredBy is the landing that counts a closed member done because the
// words it was closed with name another work item whose own change is on its
// target branch: the case of an item closed as already delivered by another
// item's landed change, whose work arrived under that item rather than its own.
//
// The words count only as a pointer. What counts the member is a commit the
// harness recorded for one of the named item's own runs being on that run's
// target branch, or a document answering the named item having landed, read
// exactly as for the named item's own membership (finished, documentLanded).
// A named item whose change never reached its branch counts nothing, and so
// does an item the tracker does not hold. Only the named item's own runs and
// documents are read: what its own closing words name is not followed, so two
// items closed naming each other count neither.
//
// at bounds the named item's runs and documents to those started or landed by
// a moment, for an ended epic's members as they stood then; zero reads them all.
func (s *epicStandings) deliveredBy(id string, at time.Time) (EpicLandedCommit, bool, error) {
	reason := s.items[id].CloseReason
	if reason == "" {
		return EpicLandedCommit{}, false, nil
	}
	if s.heldIDs == nil {
		s.heldIDs = workref.NewIndex(slices.Collect(maps.Keys(s.items)), workref.PrefixOf(id))
	}
	found, _ := s.heldIDs.FindFull(reason)
	seen := map[string]bool{id: true}
	for _, ref := range found {
		other := ref.ID
		if seen[other] {
			continue
		}
		seen[other] = true
		if _, held := s.items[other]; !held {
			continue
		}
		runs, err := s.runsOf(other)
		if err != nil {
			return EpicLandedCommit{}, false, err
		}
		for _, run := range runs {
			if !at.IsZero() && run.StartedAt.After(at) {
				continue
			}
			commit, err := s.firstOnTarget(run, deliveringCommits(run))
			if err != nil {
				return EpicLandedCommit{}, false, err
			}
			if commit != "" {
				return EpicLandedCommit{WorkItemID: id, DeliveredBy: other, RunID: run.RunID, Commit: commit, Branch: run.TargetBranch}, true, nil
			}
		}
		landing, landed, err := s.documentLanded(other, at)
		if err != nil {
			return EpicLandedCommit{}, false, err
		}
		if landed {
			landing.WorkItemID, landing.DeliveredBy = id, other
			return landing, true, nil
		}
	}
	return EpicLandedCommit{}, false, nil
}

// deliveringCommits is each commit recorded for a run of the item that
// delivered a member: those recordedCommits names, and the commit its
// promotion recorded landing, which for a change landed through the merge
// queue is the candidate the queue built rather than the head the reviewer
// approved. Each is counted only once it is read on the branch.
func deliveringCommits(run runstate.State) []string {
	commits := recordedCommits(run)
	if run.Integration != nil && run.Integration.TargetCommit != "" && run.Integration.TargetCommit != run.Integration.PreviousTargetCommit &&
		!slices.Contains(commits, run.Integration.TargetCommit) {
		commits = append(commits, run.Integration.TargetCommit)
	}
	return commits
}
