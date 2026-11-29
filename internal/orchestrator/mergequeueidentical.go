package orchestrator

// A merge queue candidate whose files are identical to the head its run's
// review approved is not reviewed again. The candidate's tree is what a
// promotion would put on the target, and where it is the approved head's tree,
// the reviewer already judged exactly that content: a second review session
// would be paid for and would read the same files. So the run's approval is
// recorded as the candidate's review, naming the run, the head and the
// reviewer session that approved it (runstate.MergeQueueIdenticalApproval),
// and no provider is asked.
//
// Any difference in the files — one the target brought in when the head was
// merged onto it included — is reviewed in full, as is every candidate whose
// approval the run's record does not tie to the head the entry carries: a
// resolution confined to the conflicting files, which no reviewer has seen,
// a run whose record holds no approval, or one of another head, and a
// candidate of several entries, whose files no single approval judged.
//
// The trees are compared from Git when the candidate's review is due, and
// again under the promotion lease immediately before the target is changed
// (reviewedFilesStillIdentical): a candidate whose files differ then is set
// aside and built again, and the rebuilt candidate earns its own review.

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// identicalToApproved reports whether the generation's candidate carries
// exactly the files its run's review approved, and the review evidence that
// approval is recorded as where it does.
func (w MergeQueueWorker) identicalToApproved(ctx context.Context, entry runstate.MergeQueueEntry, run runstate.State, generation runstate.MergeQueueGeneration) (*runstate.MergeQueueReviewEvidence, bool, error) {
	// Heads holds one head for each entry the candidate carries.
	if len(generation.Heads) != 1 || generation.Heads[0] != entry.ApprovedHead || !approvalOfHead(entry, run) {
		return nil, false, nil
	}
	tree, err := w.Candidates.CommitTree(ctx, entry.ApprovedHead)
	if err != nil {
		return nil, false, fmt.Errorf("read the files of approved head %s, to learn whether generation %d's candidate differs from them: %w", entry.ApprovedHead, generation.Number, err)
	}
	if tree != generation.Content {
		return nil, false, nil
	}
	candidateTree, err := w.Candidates.CommitTree(ctx, generation.Candidate)
	if err != nil {
		return nil, false, fmt.Errorf("read the files of generation %d's candidate %s, to learn whether they are the approved head's: %w", generation.Number, generation.Candidate, err)
	}
	if candidateTree != tree {
		return nil, false, nil
	}
	now := w.now()
	evidence := &runstate.MergeQueueReviewEvidence{
		Binding:       generation.Binding(),
		StartedAt:     now,
		FinishedAt:    &now,
		Decision:      runstate.ReviewApprove,
		SessionID:     run.ReviewSessionID,
		Model:         run.ReviewModel,
		ResolvedModel: run.ReviewResolvedModel,
		Summary:       boundedReviewSummary(run.ReviewSummary),
		Findings:      slices.Clone(run.ReviewFindingDetails),
		Identical: &runstate.MergeQueueIdenticalApproval{
			RunID:        run.RunID,
			ApprovedHead: entry.ApprovedHead,
			ApprovedTree: tree,
			Candidate:    generation.Candidate,
			// The recorded tree, which the binding covers and Git has just
			// answered the same for.
			CandidateTree: generation.Content,
		},
	}
	return evidence, true, nil
}

// approvalOfHead reports a run whose record holds the approval the entry was
// admitted on: an approval with its reviewer session and model, of the head
// the entry carries as itself, committed by the harness from what was approved
// or read by the reviewer as it stands. A resolved head was never approved by
// the run's review, so it never qualifies.
func approvalOfHead(entry runstate.MergeQueueEntry, run runstate.State) bool {
	switch {
	case entry.ResolvedHead != "" || entry.Resolution != nil:
		return false
	case run.RunID != entry.RunID || run.ReviewDecision != runstate.ReviewApprove:
		return false
	case strings.TrimSpace(run.ReviewSessionID) == "" || strings.TrimSpace(run.ReviewModel) == "":
		return false
	}
	return entry.ApprovedHead != "" && (run.HarnessCommit == entry.ApprovedHead || run.ReviewHeadCommit == entry.ApprovedHead)
}

// reviewedFilesStillIdentical is asked under the promotion lease, immediately
// before the target is changed, of a candidate whose review is an earlier
// approval of identical files. It reads the candidate's tree and the approved
// head's from Git again and reports false, with why, where they now differ,
// so the candidate does not land on an approval of other files.
func reviewedFilesStillIdentical(ctx context.Context, trees interface {
	CommitTree(ctx context.Context, commit string) (string, error)
}, generation runstate.MergeQueueGeneration) (bool, string, error) {
	if generation.Review == nil || generation.Review.Identical == nil {
		return true, "", nil
	}
	identical := generation.Review.Identical
	candidate, err := trees.CommitTree(ctx, generation.Candidate)
	if err != nil {
		return false, "", fmt.Errorf("read the files of generation %d's candidate %s before landing it: %w", generation.Number, generation.Candidate, err)
	}
	approved, err := trees.CommitTree(ctx, identical.ApprovedHead)
	if err != nil {
		return false, "", fmt.Errorf("read the files of approved head %s before landing generation %d on its approval: %w", identical.ApprovedHead, generation.Number, err)
	}
	if candidate == approved && candidate == identical.CandidateTree {
		return true, "", nil
	}
	return false, fmt.Sprintf("generation %d's review is the approval of %s by run %s's review, and just before landing Git reads the candidate's files as %s and the approved head's as %s, so that approval does not answer for it; the entry is built again and its candidate is reviewed itself, and nothing is charged for it",
		generation.Number, shortCommit(identical.ApprovedHead), identical.RunID, shortCommit(candidate), shortCommit(approved)), nil
}
