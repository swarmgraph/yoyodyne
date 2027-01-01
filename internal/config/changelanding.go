package config

import "github.com/mason-bryant/yoyodyne/internal/domain"

// ChangeLanding is how an approved change gets onto its target branch.
type ChangeLanding string

const (
	// HarnessLands is the run putting its approved change on the target branch.
	HarnessLands ChangeLanding = "harness"
	// MergeQueueLands is the approved change joining the merge queue, which
	// lands it.
	MergeQueueLands ChangeLanding = "merge-queue"
	// PersonMergesPullRequest is the harness opening a pull request for the
	// approved change and a person merging it.
	PersonMergesPullRequest ChangeLanding = "person-merges-pull-request"
	// PersonMergesBranch is the approved change staying on its own branch for a
	// person to merge, with no pull request opened.
	PersonMergesBranch ChangeLanding = "person-merges-branch"
)

// ByPerson reports a landing that is a person's act rather than the harness's.
func (l ChangeLanding) ByPerson() bool {
	return l == PersonMergesPullRequest || l == PersonMergesBranch
}

// ChangeLands is how an approved change lands as the settings stand.
// separateIntentRepository says the change is to the project's separate intent
// repository rather than to its own. Neither the merge queue nor pull requests
// serve that repository, so a change there lands from its run or from its
// branch. execution.merge_queue has no effect while approvals.integration is
// not automatic: a change a person merges never reaches the queue.
func (c Config) ChangeLands(separateIntentRepository bool) ChangeLanding {
	switch {
	case c.Approvals.Integration == domain.ApprovalAutomatic && c.Execution.MergeQueue && !separateIntentRepository:
		return MergeQueueLands
	case c.Approvals.Integration == domain.ApprovalAutomatic:
		return HarnessLands
	case c.Approvals.Publishing == domain.ApprovalAutomatic && !separateIntentRepository:
		return PersonMergesPullRequest
	}
	return PersonMergesBranch
}
