package orchestrator

// A candidate's pull request is a draft until the harness merges it, as the
// merge queue's design says in "A candidate's pull request cannot be merged
// before the harness is done" (merge-queue-landing-through-github.md).
//
//   - It opens as a draft, whether the worker opens it for GitHub's checks
//     (pushForForge) or the promoter does (openPullRequest). GitHub refuses
//     to merge a draft, so nobody can land it early.
//   - The promoter marks it ready only in the step that merges it, under the
//     promotion lease, after the candidate's generation passed its checks and
//     review and GitHub's required checks passed on its commit
//     (draftReadyToMark), and asks for the merge straight after (markReady).
//     A GitHub that cannot be reached for either is waited out like the merge
//     itself, and nothing is handed back or charged for it.
//   - Before a new commit is pushed to the candidate's branch, when an entry
//     is withdrawn, and when main moves off the candidate's base
//     (mergequeuemovedmain.go), the pull request is returned to draft and
//     GitHub is read back until it shows a draft (backToDraft).
//   - A merge the harness did not ask for is noticed where it moves the remote
//     target (fresh) or before the queue builds the entry again
//     (candidateMergedOutside). One the harness had marked ready is confirmed
//     and recorded like its own, as made by the person GitHub names; one it had
//     not marked ready also files a critical report naming the merge and who
//     made it, because nothing then says the landed commit was the one approved.
//
// An entry handed to GitHub's own merge queue is not a candidate the harness
// built, and that queue takes no draft, so none of this applies to it.

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/recovery"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// MergeQueueCandidateDrafts is what keeps a candidate's pull request a draft
// until the harness merges it. It is satisfied by publish.GitHub.
type MergeQueueCandidateDrafts interface {
	EnsureDraft(ctx context.Context, request publish.Request) (publish.PullRequest, error)
	DraftState(ctx context.Context, number int) (publish.DraftState, error)
	MarkReady(ctx context.Context, number int) error
	ReturnToDraft(ctx context.Context, head string) error
}

// mergeQueueReadySettle is how long apart GitHub is asked whether it would
// merge a candidate it was just asked to mark ready, and mergeQueueReadyReads
// how many times: GitHub works the merge state out again after the change.
const (
	mergeQueueReadySettle = 2 * time.Second
	mergeQueueReadyReads  = 5
)

// keepsDrafts reports whether the attempt's candidate pull request is kept a
// draft until the harness merges it.
func (q *queuePromotion) keepsDrafts(attempt runstate.MergeQueuePromotionAttempt) bool {
	return q.p.Drafts != nil && attempt.Path.ThroughForge() && attempt.Path != runstate.MergeQueueLandThroughForgeQueue
}

// backToDraft returns the attempt's candidate pull request to draft and has
// GitHub confirm it. A GitHub that cannot be reached is returned as
// queueGitHubAway, which the queue waits out. The attempt no longer counts as
// marked ready once it is a draft again.
func (q *queuePromotion) backToDraft(ctx context.Context, why string) error {
	attempt := q.attempt()
	if attempt == nil || !q.keepsDrafts(*attempt) {
		return nil
	}
	if err := q.p.Drafts.ReturnToDraft(ctx, attempt.CandidateBranch); err != nil {
		return fmt.Errorf("return the pull request carrying %s to draft %s: %w", attempt.CandidateBranch, why,
			gitHubAway("returning the pull request carrying "+attempt.CandidateBranch+" to draft", err))
	}
	if attempt.MarkedReady != nil {
		attempt.MarkedReady = nil
		return q.save()
	}
	return nil
}

// draftReadyToMark reads, for a candidate pull request GitHub reports as a
// draft, whether everything but the draft is done: GitHub's account is of the
// candidate's own commit, no required check failed, is running, or has not
// started, it does not conflict, and no branch rule waits on a review. It says
// why not where it is not. Without a way to read GitHub's account the
// candidate's own gate, already passed, decides.
func (q *queuePromotion) draftReadyToMark(ctx context.Context) (bool, string, error) {
	if q.p.Waits == nil {
		return true, "", nil
	}
	attempt := q.attempt()
	wait, err := q.p.Waits.MergeWait(ctx, attempt.PullRequest)
	if err != nil {
		return false, "", gitHubAway(fmt.Sprintf("asking GitHub whether the checks on draft pull request %d have passed", attempt.PullRequest), err)
	}
	switch {
	case !strings.EqualFold(strings.TrimSpace(wait.HeadCommit), attempt.Candidate):
		return false, fmt.Sprintf("GitHub answered for %s, not the candidate %s", nonEmpty(wait.HeadCommit, "no commit"), attempt.Candidate), nil
	case len(wait.FailedRequired()) > 0, len(wait.PendingRequired()) > 0, len(wait.UnstartedRequired(q.requiredCheckNames())) > 0, wait.Conflicts():
		return false, wait.WaitingOn(), nil
	}
	switch strings.ToUpper(strings.TrimSpace(wait.ReviewDecision)) {
	case "REVIEW_REQUIRED", "CHANGES_REQUESTED":
		return false, wait.WaitingOn(), nil
	}
	return true, "", nil
}

// markReady marks the attempt's candidate pull request ready just before its
// merge is asked for, under the promotion lease. It is written down first, so
// a person's merge after it is one the harness allowed. GitHub is then asked
// until it says it would merge the request; where it still will not, the
// request goes back to draft and the attempt waits for a later pass, with
// nothing requested. It reports whether the merge may be asked for now.
func (q *queuePromotion) markReady(ctx context.Context) (bool, error) {
	attempt := q.attempt()
	if attempt.MarkedReady == nil {
		at := q.now()
		attempt.MarkedReady = &at
		if err := q.save(); err != nil {
			attempt.MarkedReady = nil
			return false, err
		}
	}
	if err := q.p.Drafts.MarkReady(ctx, attempt.PullRequest); err != nil {
		return false, fmt.Errorf("mark pull request %d ready for its merge: %w", attempt.PullRequest,
			gitHubAway(fmt.Sprintf("marking pull request %d ready for its merge", attempt.PullRequest), err))
	}
	if q.p.Mergeable == nil {
		return true, nil
	}
	settle := q.p.ReadySettle
	if settle <= 0 {
		settle = mergeQueueReadySettle
	}
	said := ""
	for read := 0; read < mergeQueueReadyReads; read++ {
		if read > 0 {
			select {
			case <-ctx.Done():
				return false, ctx.Err()
			case <-time.After(settle):
			}
		}
		status, err := q.p.Mergeable.MergeState(ctx, attempt.PullRequest)
		if err == nil && publish.MergeStateReady(status) {
			return true, nil
		}
		said = strings.ToUpper(strings.TrimSpace(status))
		if err != nil {
			said = oneline.Bound(err.Error(), 400)
		}
	}
	if err := q.backToDraft(ctx, "after GitHub would not merge it once it was marked ready"); err != nil {
		return false, err
	}
	q.outcome.Waiting = fmt.Sprintf("GitHub would not merge pull request %d once it was marked ready (%s), so it was returned to draft and no merge was asked for; the next pass reads it again",
		attempt.PullRequest, nonEmpty(said, "no merge state"))
	q.outcome.NotMergeable, q.notMergeable = true, true
	return false, nil
}

// mergedByAPerson settles an attempt whose candidate pull request GitHub
// reports merged before the harness asked for the merge: a person merged it.
// A merge of a request the harness had not marked ready is reported, once,
// before anything else. The landing is then confirmed exactly as the
// harness's own is, and recorded as the person's (land).
func (q *queuePromotion) mergedByAPerson(ctx context.Context, state publish.DraftState) error {
	attempt := q.attempt()
	if attempt.MarkedReady == nil {
		if err := q.reportUnreadyMergeOnce(state, attempt.Candidate); err != nil {
			return err
		}
	}
	q.personMerge = &state
	// The landing record holds a path's steps in order, so the merge is written
	// down as the attempt's merge step, settled as found rather than asked for.
	if err := q.request(runstate.MergeQueueRequestMerge, attempt.Candidate, ""); err != nil {
		return err
	}
	if err := q.settle(runstate.MergeQueueMutationDone, fmt.Sprintf("pull request %d was merged on GitHub by %s; the harness did not ask for this merge",
		state.Number, mergedByWords(state.MergedBy)), true); err != nil {
		return err
	}
	return q.confirmWith(ctx, state.MergeCommit, state.MergedAt)
}

// personMerged reads, for an attempt whose remote target moved before the
// harness asked for its merge, whether the candidate's own pull request is
// what moved it. A GitHub that cannot be asked says nothing either way.
func (q *queuePromotion) personMerged(ctx context.Context) (publish.DraftState, bool) {
	attempt := q.attempt()
	if !q.keepsDrafts(*attempt) || attempt.PullRequest <= 0 {
		return publish.DraftState{}, false
	}
	state, err := q.p.Drafts.DraftState(ctx, attempt.PullRequest)
	if err != nil || !state.Merged {
		return publish.DraftState{}, false
	}
	return state, true
}

// candidatePullRequest is the entry's candidate pull request, if one was ever
// opened for it on its candidate branch: by a landing attempt, or by the
// worker's push for GitHub's checks. markedReady says the newest attempt
// that opened it marked it ready. Zero is none.
func (q *queuePromotion) candidatePullRequest() (number int, markedReady bool, err error) {
	for _, attempt := range q.landing.Attempts {
		if attempt.PullRequest > 0 && attempt.Path != runstate.MergeQueueLandThroughForgeQueue {
			number = attempt.PullRequest
			markedReady = attempt.MarkedReady != nil
		}
	}
	if number > 0 {
		return number, markedReady, nil
	}
	generations, err := q.p.Queue.Generations(q.key, q.entry.EntryID)
	if err != nil {
		return 0, false, fmt.Errorf("read the generations of merge queue entry %d for its pull request: %w", q.entry.Order, err)
	}
	for _, generation := range generations {
		if generation.ForgePush != nil && generation.ForgePush.PullRequest > 0 {
			number = generation.ForgePush.PullRequest
		}
	}
	return number, false, nil
}

// candidateMergedOutside ends the turn of an entry with no promotion under way
// whose candidate pull request was merged anyway, as landed outside the queue.
// A merge of a request the harness never marked ready is reported, once. It
// reports whether it ended the turn. A GitHub or a record that cannot be read
// holds nothing up.
func (q *queuePromotion) candidateMergedOutside(ctx context.Context) (bool, error) {
	if q.p.Drafts == nil {
		return false, nil
	}
	number, markedReady, err := q.candidatePullRequest()
	if err != nil || number == 0 {
		return false, nil
	}
	state, err := q.p.Drafts.DraftState(ctx, number)
	if err != nil || !state.Merged {
		return false, nil
	}
	how := fmt.Sprintf("the queue's own pull request #%d for this change was merged on GitHub by %s", number, mergedByWords(state.MergedBy))
	if !markedReady {
		how += " before the harness marked it ready"
		if err := q.reportUnreadyMergeOnce(state, state.HeadCommit); err != nil {
			return false, err
		}
	}
	return true, q.landedOutside(ctx, strings.TrimSpace(state.MergeCommit), how)
}

// entryBackToDraft returns the candidate pull request of an entry with no
// landing attempt standing to draft, and has GitHub confirm it, as the entry
// is withdrawn: the worker may have opened it for GitHub's checks, and a
// person may have marked it ready since. It reports whether the entry may be
// called withdrawn; where it may not, the outcome says why.
func (q *queuePromotion) entryBackToDraft(ctx context.Context) (bool, error) {
	if q.p.Drafts == nil {
		return true, nil
	}
	number, _, err := q.candidatePullRequest()
	if err != nil {
		return false, err
	}
	if number == 0 {
		return true, nil
	}
	branch := runstate.MergeQueueCandidateBranch(q.entry.EntryID)
	if err := q.p.Drafts.ReturnToDraft(ctx, branch); err != nil {
		if away, ok := gitHubAwayOK("returning the pull request carrying "+branch+" to draft", err); ok {
			return false, away
		}
		q.outcome.Unresolved = fmt.Sprintf("the entry is being withdrawn and its pull request #%d could not be returned to draft, so it is not handed back yet: %v", number, err)
		q.outcome.UnresolvedBy = err
		return false, nil
	}
	return true, nil
}

// reportUnreadyMergeOnce files the critical report on a merge the harness had
// not marked ready, unless the entry's landing record says one was filed, and
// writes down that it was. A report that could not be kept is said on the
// outcome and tried again by a later pass that meets the merge.
func (q *queuePromotion) reportUnreadyMergeOnce(state publish.DraftState, candidate string) error {
	if q.landing.UnreadyMergeReported != nil {
		return nil
	}
	if !q.reportUnreadyMerge(state, candidate) {
		q.outcome.Unreported = fmt.Sprintf("pull request %d was merged by %s before the harness marked it ready, and the critical report saying so could not be kept",
			state.Number, mergedByWords(state.MergedBy))
		return nil
	}
	at := q.now()
	q.landing.UnreadyMergeReported = &at
	if err := q.save(); err != nil {
		q.landing.UnreadyMergeReported = nil
		return err
	}
	return nil
}

// reportUnreadyMerge files the critical report on a candidate pull request
// merged before the harness marked it ready, for the development manager,
// and reports whether it was kept.
func (q *queuePromotion) reportUnreadyMerge(state publish.DraftState, candidate string) bool {
	p := q.p.Pipeline
	if p.Reports == nil {
		return false
	}
	message := fmt.Sprintf("Merge queue pull request #%d for %s on %s was merged on GitHub by %s as merge commit %s, before the harness marked it ready. The harness marks a candidate ready only once its checks and independent review have passed, so the commit that landed (%s) may not be the one that was approved: compare it with candidate %s and decide whether the landing needs a fix.",
		state.Number, q.entry.WorkItemID, q.key.TargetBranch, mergedByWords(state.MergedBy), nonEmpty(state.MergeCommit, "(GitHub named none)"),
		nonEmpty(state.HeadCommit, "not named"), nonEmpty(candidate, "not recorded"))
	collected, err := report.Collect([]report.Entry{{
		Severity: report.SeverityCritical, For: domain.RoleDevelopmentManager,
		Message: oneline.Fold(message, report.MaxMessageBytes),
	}}, report.Attribution{
		Role: report.HarnessReporter, RunID: q.entry.RunID, WorkItemID: q.entry.WorkItemID, Build: p.Build,
		ProductID: p.Config.Product.ID, RepositoryID: string(p.Config.Product.RepositoryID),
	}, q.now())
	if err != nil {
		return false
	}
	kept := false
	for _, reported := range collected {
		if p.Reports.Append(reported) == nil {
			kept = true
		}
	}
	return kept
}

func mergedByWords(login string) string {
	if login = strings.TrimSpace(login); login != "" {
		return login
	}
	return "someone GitHub did not name"
}

// draftPushWait is how the worker reads a failure to return a candidate pull
// request to draft before it pushes: GitHub out of reach is waited for, and
// anything else is an error.
func draftPushWait(branch string, err error) error {
	if err == nil {
		return nil
	}
	if recovery.Recoverable(err) {
		return mergeQueueWait{reason: fmt.Sprintf("the pull request carrying %s could not be returned to draft before the push, because GitHub could not be reached (%v); the next pass tries again", branch, err)}
	}
	return fmt.Errorf("return the pull request carrying %s to draft before pushing to it: %w", branch, err)
}
