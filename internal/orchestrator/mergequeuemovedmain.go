package orchestrator

// Watching for a moved main: "When main moves after a candidate was sent to
// GitHub" in docs/designs/merge-queue-landing-through-github.md.
//
// A candidate the queue pushed to GitHub and has not landed stands on the
// commit main was at when it was built. Once main moves off that commit, by the
// harness's own merge or a person's, the candidate was checked and reviewed
// against a main that is no longer there. The merge step already refuses it
// (fresh reads main again under the promotion lease), but only once the entry
// reaches that step; until then its pull request sits on GitHub where a person
// could merge it. So on every pass of the queue (withdrawMovedCandidates), and
// whenever the worker's look at a moved target runs while it verifies an entry
// (withdrawMovedUnder, from the driver's TargetMoved), every such candidate
// whose base is no longer main's tip is withdrawn:
//
//   - its pull request is returned to draft, and any merging when ready turned
//     off, first (withdrawSent), so a GitHub that cannot be reached leaves it
//     to be withdrawn again on a later pass, and so does a GitHub that will
//     not turn merging when ready off for a reason not read as nothing to turn
//     off (autoMergeNotTurnedOff), which ends the pass waiting with GitHub's
//     words rather than stopping it;
//   - its candidate can then never land: a promotion attempt carrying it is set
//     aside as drift and its generation invalidated (queuePromotion.drift), or
//     a generation pushed only for GitHub's checks is invalidated, each naming
//     the commit main moved to;
//   - the worker builds the entry again on main as it stands, and its checks
//     and review are earned again. Nothing is charged to the change: no run is
//     written to and nothing is handed back.
//
// Main's tip is the local target branch, brought onto the remote's under the
// promotion lease where the remote is found moved off a candidate's base by
// the same reading the merge step makes (VerifyRemoteTarget), which reads a
// forge merge commit carrying the same files as not moved. A candidate whose
// own pull request GitHub reports merged is left alone: that is its landing,
// which the queue records as a person's (mergequeuedrafts.go). Where the local
// branch cannot follow the remote, for somebody's work in the checkout, the
// candidate is left as it is and the pass says so, because one built again on
// the same base would be the same candidate.

import (
	"context"
	"errors"
	"fmt"

	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/recovery"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// sentCandidate is one candidate the queue pushed to GitHub that has not
// landed: carried by the entry's standing promotion attempt, or by its newest
// generation's push for GitHub's checks.
type sentCandidate struct {
	entry       runstate.MergeQueueEntry
	landing     runstate.MergeQueueLanding
	generation  runstate.MergeQueueGeneration
	base        string
	candidate   string
	branch      string
	pullRequest int
	// attempt says the entry's standing promotion attempt carries it.
	attempt bool
}

// withdrawMovedCandidates looks, once in a pass, for candidates sent to GitHub
// that main has moved off, and withdraws each. It reports one sentence for each
// it withdrew or had to leave, for the pass's account. Another process working
// the queue looks for itself, so nothing is done while it does.
func (p MergeQueuePromoter) withdrawMovedCandidates(ctx context.Context, key runstate.MergeQueueKey) ([]string, error) {
	worker, held, err := p.Queue.LeaseWorker(ctx, key)
	if err != nil {
		return nil, err
	}
	if !held {
		return nil, nil
	}
	defer func() { _ = worker.Release() }()
	return p.withdrawMovedUnder(ctx, worker, key, "")
}

// withdrawMovedUnder is withdrawMovedCandidates for a caller that holds the
// queue's worker lease, leaving out the entry named by skip, which the caller
// is verifying itself.
func (p MergeQueuePromoter) withdrawMovedUnder(ctx context.Context, worker *runstate.Lease, key runstate.MergeQueueKey, skip string) ([]string, error) {
	sent, err := p.sentCandidates(key, skip)
	if err != nil || len(sent) == 0 {
		return nil, err
	}
	target, err := p.Lander.TargetCommit(ctx, key.TargetBranch)
	if err != nil {
		return nil, fmt.Errorf("read where %s stands: %w", key.TargetBranch, err)
	}
	var says []string
	if p.remoteMovedFrom(ctx, key, target, sent) {
		followed, held, err := p.followRemote(ctx, key)
		if err != nil {
			return nil, err
		}
		if followed == target {
			says = append(says, fmt.Sprintf("%s has moved on GitHub off %s, which candidates sent to GitHub stand on, and the local %s could not follow it (%s), so they are left as they are until it can",
				key.TargetBranch, shortCommit(target), key.TargetBranch, nonEmpty(held, "the remote could not be read")))
			return says, nil
		}
		target = followed
	}
	for _, sent := range sent {
		if sent.base == target || p.mergedOnGitHub(ctx, sent.pullRequest) {
			continue
		}
		said, err := p.withdrawMoved(ctx, worker, key, sent, target)
		if err != nil {
			if away, ok := gitHubAwayOK("withdrawing a candidate main moved off", err); ok {
				says = append(says, fmt.Sprintf("entry %d's candidate stands on %s, which %s has moved off, and could not be withdrawn from GitHub now (%v); the next pass tries again",
					sent.entry.Order, shortCommit(sent.base), key.TargetBranch, away))
				continue
			}
			var refused autoMergeNotTurnedOff
			if errors.As(err, &refused) {
				says = append(says, fmt.Sprintf("entry %d's candidate stands on %s, which %s has moved off, and was not withdrawn: %s",
					sent.entry.Order, shortCommit(sent.base), key.TargetBranch, refused.waiting()))
				continue
			}
			return says, err
		}
		says = append(says, said)
	}
	return says, nil
}

// sentCandidates is every unfinished entry's candidate that is on GitHub and
// can still be withdrawn: an attempt to land through the target's pull request
// that has pushed its candidate and asked for no merge, or, with no attempt
// standing, a newest generation pushed for GitHub's checks. A record that
// cannot be read leaves its entry out: the merge step reads it again before it
// lands anything.
func (p MergeQueuePromoter) sentCandidates(key runstate.MergeQueueKey, skip string) ([]sentCandidate, error) {
	entries, err := p.Queue.Entries(key)
	if err != nil {
		return nil, err
	}
	var sent []sentCandidate
	for _, entry := range entries {
		if entry.EntryID == skip || entry.Mode == runstate.MergeQueueForge {
			continue
		}
		landing, found, err := p.Queue.Landing(key, entry.EntryID)
		if err != nil {
			continue
		}
		if !found {
			landing = runstate.NewMergeQueueLanding(entry)
		}
		if landing.Handback != nil || landing.LandedWith != nil || landing.PassedOver != nil || landing.Completion != nil {
			continue
		}
		generations, err := p.Queue.Generations(key, entry.EntryID)
		if err != nil || len(generations) == 0 {
			continue
		}
		if attempt, ok := landing.Current(); ok && attempt.SetAside == nil {
			if candidate, ok := attemptSent(attempt, generations); ok {
				candidate.entry, candidate.landing = entry, landing
				sent = append(sent, candidate)
			}
			continue
		}
		newest := generations[len(generations)-1]
		if newest.Invalidated != nil || newest.ForgePush == nil || newest.BuiltAhead != nil {
			continue
		}
		sent = append(sent, sentCandidate{
			entry: entry, landing: landing, generation: newest, base: newest.TargetBase, candidate: newest.Candidate,
			branch: newest.ForgePush.Branch, pullRequest: newest.ForgePush.PullRequest,
		})
	}
	return sent, nil
}

// attemptSent is the candidate a standing promotion attempt has on GitHub, and
// false where it has none that can be withdrawn: one landing any other way,
// one not pushed yet, one with a mutation still to be settled or a merge asked
// for, which the promotion's own observation settles, and one being withdrawn
// or already landed.
func attemptSent(attempt runstate.MergeQueuePromotionAttempt, generations []runstate.MergeQueueGeneration) (sentCandidate, bool) {
	if attempt.Path != runstate.MergeQueueLandThroughPullRequest || attempt.Landed != nil || attempt.Withdrawal != nil {
		return sentCandidate{}, false
	}
	if _, unsettled := attempt.Unsettled(); unsettled {
		return sentCandidate{}, false
	}
	if _, asked := attempt.Mutation(runstate.MergeQueueRequestMerge); asked {
		return sentCandidate{}, false
	}
	push, pushed := attempt.Mutation(runstate.MergeQueuePushCandidate)
	if !pushed || push.Settled == nil || push.Settled.Result != runstate.MergeQueueMutationDone {
		return sentCandidate{}, false
	}
	if attempt.Generation == 0 || int(attempt.Generation) > len(generations) {
		return sentCandidate{}, false
	}
	return sentCandidate{
		generation: generations[attempt.Generation-1], base: attempt.TargetBase, candidate: attempt.Candidate,
		branch: attempt.CandidateBranch, pullRequest: attempt.PullRequest, attempt: true,
	}, true
}

// remoteMovedFrom reports whether the remote target has moved off target, read
// the way the merge step reads it, where some candidate on GitHub stands on
// target. A reading that fails says nothing either way.
func (p MergeQueuePromoter) remoteMovedFrom(ctx context.Context, key runstate.MergeQueueKey, target string, sent []sentCandidate) bool {
	for _, candidate := range sent {
		if candidate.base != target {
			continue
		}
		err := p.Lander.VerifyRemoteTarget(ctx, gitworktree.Integration{TargetBranch: key.TargetBranch, TargetCommit: target, PreviousTargetCommit: target})
		return errors.Is(err, gitworktree.ErrRemoteTargetDrift)
	}
	return false
}

// followRemote brings the local target onto the remote's, under the target's
// promotion lease, and answers where the local target then stands and, where
// it did not move, why.
func (p MergeQueuePromoter) followRemote(ctx context.Context, key runstate.MergeQueueKey) (string, string, error) {
	lease, err := p.Pipeline.Store.LeasePromotion(ctx, key.TargetBranch)
	if err != nil {
		return "", "", fmt.Errorf("wait for the turn to bring %s onto GitHub's: %w", key.TargetBranch, err)
	}
	defer func() { _ = lease.Release() }()
	catchup, caughtErr := p.Lander.CatchUpTarget(ctx, key.TargetBranch)
	target, err := p.Lander.TargetCommit(ctx, key.TargetBranch)
	if err != nil {
		return "", "", fmt.Errorf("read where %s stands: %w", key.TargetBranch, err)
	}
	held := catchup.Held
	if caughtErr != nil {
		held = caughtErr.Error()
	}
	return target, held, nil
}

// mergedOnGitHub reports whether GitHub says the pull request was merged. A
// GitHub that cannot be asked, or no way to ask it, says not.
func (p MergeQueuePromoter) mergedOnGitHub(ctx context.Context, number int) bool {
	if p.Drafts == nil || number <= 0 {
		return false
	}
	state, err := p.Drafts.DraftState(ctx, number)
	return err == nil && state.Merged
}

// withdrawMoved withdraws one candidate main has moved off to target, and says
// what it did.
func (p MergeQueuePromoter) withdrawMoved(ctx context.Context, worker *runstate.Lease, key runstate.MergeQueueKey, sent sentCandidate, target string) (string, error) {
	q := &queuePromotion{p: p, worker: worker, key: key, entry: sent.entry, landing: sent.landing}
	said := fmt.Sprintf("entry %d's candidate %s, sent to GitHub", sent.entry.Order, shortCommit(sent.candidate))
	if sent.pullRequest > 0 {
		said += fmt.Sprintf(" as pull request #%d", sent.pullRequest)
	}
	said += fmt.Sprintf(", stood on %s and %s has moved to %s, so its pull request was returned to draft and the entry is built again on %s as it stands, its checks and review earned again and nothing charged to the change",
		shortCommit(sent.base), key.TargetBranch, shortCommit(target), key.TargetBranch)
	if sent.attempt {
		return said, q.drift(ctx, sent.generation, target, q.attempt())
	}
	if err := q.withdrawFromGitHub(ctx, sent.pullRequest, sent.branch); err != nil {
		return "", err
	}
	generation := sent.generation
	generation.Invalidated = &runstate.MergeQueueInvalidation{Reason: runstate.MergeQueueTargetMoved, ObservedTarget: target, At: q.now()}
	if err := p.Queue.RecordGeneration(worker, key, generation); err != nil {
		return "", fmt.Errorf("invalidate generation %d of merge queue entry %d, which %s moved off: %w", generation.Number, sent.entry.Order, key.TargetBranch, err)
	}
	return said, nil
}

// withdrawSent takes an attempt's candidate off GitHub's way to a merge, where
// it lands through the target's pull request and has one open: returned to
// draft, and any merging when ready turned off.
func (q *queuePromotion) withdrawSent(ctx context.Context, attempt runstate.MergeQueuePromotionAttempt) error {
	if attempt.Path != runstate.MergeQueueLandThroughPullRequest || attempt.PullRequest <= 0 {
		return nil
	}
	if err := q.backToDraft(ctx, "as main moved off its candidate's base"); err != nil {
		return err
	}
	return q.disableAutoMerge(ctx, attempt.PullRequest)
}

// withdrawFromGitHub is withdrawSent for a candidate pushed only for GitHub's
// checks, which no attempt carries.
func (q *queuePromotion) withdrawFromGitHub(ctx context.Context, number int, branch string) error {
	if q.p.Drafts != nil && branch != "" {
		if err := q.p.Drafts.ReturnToDraft(ctx, branch); err != nil {
			return fmt.Errorf("return the pull request carrying %s to draft as main moved off its candidate's base: %w", branch,
				gitHubAway("returning the pull request carrying "+branch+" to draft", err))
		}
	}
	return q.disableAutoMerge(ctx, number)
}

// disableAutoMerge turns off merging when ready on a candidate's pull request.
// The harness never turns it on, but a person may have. A GitHub that cannot
// be reached is waited out (gitHubAway), and one refusing the harness's login
// or token is a stop only a person can clear, as everywhere else. Any other
// refusal is autoMergeNotTurnedOff: nothing about the withdrawal is written,
// so the next pass asks again, and the pass goes on rather than stopping.
func (q *queuePromotion) disableAutoMerge(ctx context.Context, number int) error {
	if q.p.Withdrawer == nil || number <= 0 {
		return nil
	}
	if err := q.p.Withdrawer.DisableAutoMerge(ctx, number); err != nil {
		if !recovery.Recoverable(err) && !errors.Is(err, publish.ErrForgeAccessRefused) {
			return autoMergeNotTurnedOff{number: number, cause: err}
		}
		return fmt.Errorf("turn off merging when ready on pull request %d as main moved off its candidate's base: %w", number,
			gitHubAway(fmt.Sprintf("turning off merging when ready on pull request %d", number), err))
	}
	return nil
}

// autoMergeNotTurnedOff is GitHub answering, for a reason the harness does not
// read as nothing to turn off, that it would not turn off merging when ready
// on a candidate's pull request main moved off. cause carries GitHub's words.
type autoMergeNotTurnedOff struct {
	number int
	cause  error
}

func (e autoMergeNotTurnedOff) Error() string {
	return fmt.Sprintf("GitHub would not turn off merging when ready on pull request %d: %v", e.number, e.cause)
}

func (e autoMergeNotTurnedOff) Unwrap() error { return e.cause }

// waiting is what the pass says while the candidate is left as it is.
func (e autoMergeNotTurnedOff) waiting() string {
	return e.Error() + "; the candidate main moved off is left as it is and the next pass asks GitHub again"
}

// settleAutoMerge turns a promotion step that GitHub would not let turn off
// merging when ready into a wait for the next pass, so the queue is not
// stopped on it. Every other error is returned as it is.
func (q *queuePromotion) settleAutoMerge(err error) error {
	var refused autoMergeNotTurnedOff
	if !errors.As(err, &refused) {
		return err
	}
	q.outcome.Refusal, q.outcome.Unresolved, q.outcome.UnresolvedBy = "", "", nil
	q.outcome.Waiting = refused.waiting()
	return nil
}

// remoteMovedOff reports whether the remote target has moved off the attempt's
// recorded base, by the reading the merge step makes before it asks for a
// merge (fresh). A move made by merging the candidate's own pull request is
// its landing, not a moved target, and a reading that fails says nothing
// either way.
func (q *queuePromotion) remoteMovedOff(ctx context.Context) bool {
	attempt := q.attempt()
	err := q.p.Lander.VerifyRemoteTarget(ctx, gitworktree.Integration{
		TargetBranch: q.key.TargetBranch, TargetCommit: attempt.TargetBase, PreviousTargetCommit: attempt.TargetBase,
	})
	if !errors.Is(err, gitworktree.ErrRemoteTargetDrift) {
		return false
	}
	_, merged := q.personMerged(ctx)
	return !merged
}
