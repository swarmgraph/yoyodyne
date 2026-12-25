package orchestrator

// The merge queue under checks on CI: the quick local checks on this machine,
// and GitHub's required checks on the candidate's own commit for the rest
// ("GitHub's required checks as the queue's full check" in
// docs/designs/merge-queue-landing-through-github.md).
//
// Where the project has checks on CI switched on, a code entry's candidate is
// verified by the checks execution.ci_checks.local names — formatting, vet,
// build and the tests that need macOS in this repository — and, while no
// required check is the race check, the queue's race check narrowed to what the
// candidate touches where the change owes it (quickQueueChecks). The required
// checks are recorded with that configuration (ForgeChecks), so the candidate's
// record says it lands only where they passed on its exact commit, and
// runstate's Gate refuses it otherwise.
//
// As the quick checks start, the candidate is pushed to its candidate branch
// and the pull request that carries it is opened, which is what starts the
// forge's checks on it (pushBesideQuickChecks, pushForForge), so GitHub starts
// them while the quick checks run. Once the quick checks pass, the independent
// review runs beside the wait for the forge's checks; a quick check that fails
// refuses the candidate and no review starts. The forge is read every
// ForgePoll while the review runs, and a required check that fails on the
// candidate stops the review, which earns nothing (reviewBesideForge). The reading is recorded on the candidate,
// with the result of each failed check at the candidate's base, which is what
// says whether the failure is the change's or the target's (recovery reads it,
// ClassifyMergeQueueFailure). A check still running is waited for on a later
// pass of the queue, so no developer slot is held for it.
//
// A required check that never started, was skipped, or was cancelled is asked
// for again once (mergequeuecheckstart.go). One that still ends without
// judging the candidate, one that ends neutral or in another state that is
// neither a pass nor a failure, or one not finished within
// execution.ci_checks.wait_limit of the push or of that request, means the
// forge cannot settle it: the reason is recorded
// (MergeQueueCIEvidence.FellBack), and the entry's next candidate runs the
// full local checks instead, charged to nothing (forgeChecksFellBack).

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// defaultForgePoll is how often the forge is read while a review runs beside
// the wait for its checks.
const defaultForgePoll = 30 * time.Second

// MergeQueueCandidatePublisher puts a candidate on its candidate branch on the
// push remote. It is satisfied by *gitworktree.Manager.
type MergeQueueCandidatePublisher interface {
	QueueCandidateBranchCommit(ctx context.Context, branch string) (string, bool, error)
	PublishQueueCandidate(ctx context.Context, branch, candidate, expected string) error
}

// forgeChecksStandIn reports whether the forge's required checks stand in for
// the full local run of a queue candidate: checks on CI is on, names the checks
// that must pass, the project publishes, so a candidate lands through the
// forge, and there is a forge to push to and read.
func (p *Pipeline) forgeChecksStandIn() bool {
	ci := p.Config.Execution.CIChecks
	return ci.Enabled && len(ci.Required) > 0 && p.Config.Approvals.Publishing == domain.ApprovalAutomatic &&
		p.CIForge != nil && p.Publisher != nil
}

// quickQueueChecks is the checks a code entry's candidate runs on this machine
// where the forge's required checks stand in for the rest: the configured
// checks execution.ci_checks.local names, in the order checks lists them, and
// the queue's race check, told only the packages the change touches, where the
// change owes it and no required check is a race check of the target's own.
func (p *Pipeline) quickQueueChecks(entry runstate.MergeQueueEntry) runstate.MergeQueueCheckConfiguration {
	ci := p.Config.Execution.CIChecks
	quick := shortLocalChecks(p.Config.Checks, ci.Local)
	commands := slices.Clone(quick)
	race := p.Config.MergeQueueRaceCheck
	if race != "" && !slices.Contains(commands, race) && !requiresRaceCheck(ci.Required, race) {
		owed := true
		if p.Store != nil {
			if run, err := p.Store.Load(entry.RunID); err == nil {
				owed = raceOwed(run, entry.Head(), race)
			}
		}
		if owed {
			commands = append(commands, race)
		}
	}
	return runstate.NewMergeQueueForgeConfiguration(commands, quick, ci.Required)
}

// requiresRaceCheck reports whether the target requires a race check of its
// own: one of the required checks is named by a word of the queue's race check
// command, as the job "race" is by "make race". The configuration names no
// other link between a forge's job and a local command, so this is the one the
// two share.
func requiresRaceCheck(required []string, race string) bool {
	words := strings.Fields(race)
	for _, name := range required {
		if slices.Contains(words, strings.TrimSpace(name)) {
			return true
		}
	}
	return false
}

// forgeChecksFellBack is why an entry's candidates no longer lean on the
// forge's checks, and empty where none of them found the forge unable to
// settle one.
func forgeChecksFellBack(generations []runstate.MergeQueueGeneration) string {
	for index := len(generations) - 1; index >= 0; index-- {
		if ci := generations[index].CIChecks; ci != nil && ci.FellBack != "" {
			return ci.FellBack
		}
	}
	return ""
}

func (w MergeQueueWorker) forgePoll() time.Duration {
	if w.ForgePoll > 0 {
		return w.ForgePoll
	}
	return defaultForgePoll
}

// reviewBesideForge pushes the candidate for the forge's checks and runs its
// review while they run. A required check that fails on the candidate stops
// the review, or keeps it from starting. It reports moved where the target
// moved under the candidate, and fellBack where the forge cannot settle it and
// the entry's next candidate runs the full local checks; a check still running
// is a wait.
func (w MergeQueueWorker) reviewBesideForge(ctx context.Context, lease *runstate.Lease, key runstate.MergeQueueKey, entry runstate.MergeQueueEntry, run runstate.State, generation runstate.MergeQueueGeneration) (runstate.MergeQueueGeneration, bool, bool, error) {
	generation, err := w.pushForForge(ctx, lease, key, entry, generation)
	if err != nil {
		return generation, false, false, err
	}
	reviewed := generation.Review != nil && generation.Review.FinishedAt != nil && generation.Review.Problem == ""
	if !reviewed && len(w.failedOnForge(ctx, generation)) == 0 {
		generation, err = w.reviewWhileWaiting(ctx, lease, key, entry, run, generation)
		var wait mergeQueueWait
		if err != nil && !errors.As(err, &wait) {
			return generation, false, false, err
		}
		if err != nil {
			// The provider could not make the review now; what the forge says is
			// still recorded, so a failure is not left waiting on the review.
			if settled, _, fellBack, settleErr := w.settleForge(ctx, lease, key, generation); settleErr == nil && (len(settled.CIChecks.FailedOnForge()) > 0 || fellBack) {
				return settled, false, fellBack, nil
			}
			return generation, false, false, err
		}
	}
	generation, moved, err := w.moved(ctx, lease, key, generation)
	if err != nil || moved {
		return generation, moved, false, err
	}
	generation, waiting, fellBack, err := w.settleForge(ctx, lease, key, generation)
	if err != nil || fellBack {
		return generation, false, fellBack, err
	}
	// A review that did not approve refuses the candidate whatever the forge
	// says later, so only an approved one waits for the forge.
	if waiting != "" && reviewApproved(generation) {
		return generation, false, false, mergeQueueWait{reason: waiting}
	}
	return generation, false, false, nil
}

func reviewApproved(generation runstate.MergeQueueGeneration) bool {
	verdict := generation.Review
	return verdict != nil && verdict.FinishedAt != nil && verdict.Problem == "" && verdict.Decision == "approve"
}

// reviewWhileWaiting runs the candidate's review and reads the forge every
// ForgePoll while it runs. A required check failing on the candidate cancels
// the review, and what the review recorded by then is kept as it is: a review
// that never finished earns nothing.
func (w MergeQueueWorker) reviewWhileWaiting(ctx context.Context, lease *runstate.Lease, key runstate.MergeQueueKey, entry runstate.MergeQueueEntry, run runstate.State, generation runstate.MergeQueueGeneration) (runstate.MergeQueueGeneration, error) {
	reviewCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	type reviewed struct {
		generation runstate.MergeQueueGeneration
		err        error
	}
	done := make(chan reviewed, 1)
	go func() {
		// The target moving is read once the review and the wait are both over.
		g, _, err := w.review(reviewCtx, lease, key, entry, run, generation)
		done <- reviewed{generation: g, err: err}
	}()
	poll := time.NewTicker(w.forgePoll())
	defer poll.Stop()
	for {
		select {
		case result := <-done:
			return result.generation, result.err
		case <-poll.C:
			if failed := w.failedOnForge(ctx, generation); len(failed) > 0 {
				cancel()
				result := <-done
				// The review was stopped, not refused: what it says about the
				// stop is not an error of the queue's.
				return result.generation, nil
			}
		}
	}
}

// failedOnForge is the required checks the forge reports failed on the
// candidate commit now. A forge that cannot be read says nothing here; the
// reading recorded after the review says it.
func (w MergeQueueWorker) failedOnForge(ctx context.Context, generation runstate.MergeQueueGeneration) []string {
	reading, err := w.Pipeline.CIForge.RequiredChecks(ctx, generation.Candidate, generation.Checks.ForgeChecks)
	if err != nil || reading.Commit != generation.Candidate {
		return nil
	}
	var failed []string
	for _, check := range reading.Checks {
		if check.Result == publish.CheckFailed && check.Commit == generation.Candidate {
			failed = append(failed, check.Name)
		}
	}
	return failed
}

// pushBesideQuickChecks pushes the candidate for the forge's checks just as its
// quick local checks start, so the minutes GitHub takes to start its checks
// pass while the quick checks run rather than after them (section 7.2 of
// docs/designs/merge-queue-design.md). Only the push moves: the review still
// starts once the quick checks pass (verify), a failing quick check refuses the
// candidate at its gate exactly as before, and nothing lands on GitHub's checks
// alone, so an early push gives up no check the candidate owes.
//
// The push is made before the checks rather than beside them because both write
// the generation's record, and two writers of one record would each overwrite
// what the other added; the push takes seconds, against the minutes it saves.
// Nothing is pushed where the checks have already finished on this candidate —
// a failed candidate is never pushed, and a passed one is pushed by
// reviewBesideForge as before — or while the operator's pause would keep the
// checks from starting. A push the remote did not answer is left for
// reviewBesideForge to make again once the checks pass, so it never holds the
// quick checks back.
func (w MergeQueueWorker) pushBesideQuickChecks(ctx context.Context, lease *runstate.Lease, key runstate.MergeQueueKey, entry runstate.MergeQueueEntry, generation runstate.MergeQueueGeneration) (runstate.MergeQueueGeneration, error) {
	if run := generation.CheckRun; run != nil && run.FinishedAt != nil && run.Problem == "" {
		return generation, nil
	}
	if w.paused(runstate.MergeQueueStageChecks) != nil {
		return generation, nil
	}
	// A push that could not reach GitHub here records no wait: it is left to
	// reviewBesideForge, whose push after the quick checks is the one that
	// waits, and a wait already recorded and not yet due asks GitHub nothing.
	pushed, err := w.pushForGitHub(ctx, lease, key, entry, generation, false)
	var wait mergeQueueWait
	var gitHub mergeQueueGitHubWaiting
	if errors.As(err, &wait) || errors.As(err, &gitHub) {
		return pushed, nil
	}
	return pushed, err
}

// pushForForge puts the candidate on its candidate branch on the forge and
// opens the pull request that carries it, so the forge runs its required
// checks on exactly that commit. A candidate already pushed is not pushed
// again. The promotion pushes the same commit to the same branch and finds the
// same pull request, so neither is done twice.
//
// A step of it that cannot reach GitHub is waited out on the queue's paced
// intervals, as the landing's steps are (mergequeuegithubwait.go): the wait is
// recorded on the candidate (ForgePushWait) and returned as
// mergeQueueGitHubWaiting, which ends the worker's call waiting, and a try not
// yet due asks GitHub nothing.
// A push the remote refuses is an answer about the change and is returned as
// it always was.
func (w MergeQueueWorker) pushForForge(ctx context.Context, lease *runstate.Lease, key runstate.MergeQueueKey, entry runstate.MergeQueueEntry, generation runstate.MergeQueueGeneration) (runstate.MergeQueueGeneration, error) {
	return w.pushForGitHub(ctx, lease, key, entry, generation, true)
}

// pushForGitHub is pushForForge, recording the wait for GitHub only where
// waits is set. Without it, a try that could not reach GitHub leaves the
// candidate's wait as it was and is returned as mergeQueueWait.
func (w MergeQueueWorker) pushForGitHub(ctx context.Context, lease *runstate.Lease, key runstate.MergeQueueKey, entry runstate.MergeQueueEntry, generation runstate.MergeQueueGeneration, waits bool) (runstate.MergeQueueGeneration, error) {
	if push := generation.ForgePush; push != nil && push.Binding == generation.Binding() && push.PullRequest != 0 {
		return generation, nil
	}
	if w.Publish == nil {
		return generation, errors.New("the forge's required checks stand in for this candidate's full check, and the merge queue worker has no way to push the candidate to the forge")
	}
	prior := generation.ForgePushWait
	if prior != nil && w.now().Before(prior.Wait.NextTryAt) {
		return generation, mergeQueueGitHubWaiting{wait: *prior}
	}
	// The try goes ahead with the wait off the candidate, so every record it
	// makes of the push says GitHub answered.
	generation.ForgePushWait = nil
	generation, err := w.pushForForgeOnce(ctx, lease, key, entry, generation)
	var away queueGitHubAway
	if errors.As(err, &away) && !waits {
		generation.ForgePushWait = prior
		return generation, mergeQueueWait{reason: away.Error()}
	}
	if errors.As(err, &away) {
		return w.waitForGitHubToPush(lease, key, entry, generation, prior, away)
	}
	if err != nil && prior != nil {
		// GitHub answered with a refusal before anything was recorded: the
		// wait comes off all the same, and the refusal is what is returned.
		if recordErr := w.Queue.RecordGeneration(lease, key, generation); recordErr != nil {
			return generation, fmt.Errorf("%w; and the end of the wait for GitHub could not be recorded: %v", err, recordErr)
		}
	}
	return generation, err
}

// pushForForgeOnce is one try of pushForForge, with each failure that could
// not reach GitHub wrapped as queueGitHubAway.
func (w MergeQueueWorker) pushForForgeOnce(ctx context.Context, lease *runstate.Lease, key runstate.MergeQueueKey, entry runstate.MergeQueueEntry, generation runstate.MergeQueueGeneration) (runstate.MergeQueueGeneration, error) {
	p := w.Pipeline
	branch := runstate.MergeQueueCandidateBranch(entry.EntryID)
	published, exists, err := w.Publish.QueueCandidateBranchCommit(ctx, branch)
	if err != nil {
		return generation, fmt.Errorf("read where %s stands before pushing the candidate for the forge's checks: %w", branch,
			gitHubAway("reading where "+branch+" stands on GitHub, to push the candidate for GitHub's checks", err))
	}
	expected := ""
	if exists {
		expected = published
		// A pull request ready for review is returned to draft before the
		// branch it carries changes (mergequeuedrafts.go).
		if w.Drafts != nil && published != generation.Candidate {
			if err := draftPushWait(branch, w.Drafts.ReturnToDraft(ctx, branch)); err != nil {
				return generation, err
			}
		}
	}
	err = w.Publish.PublishQueueCandidate(ctx, branch, generation.Candidate, expected)
	pushing := "pushing the candidate to " + branch + " for GitHub's checks"
	switch {
	case errors.Is(err, gitworktree.ErrRemotePushInterrupted):
		// Whether the push arrived is not known; the next try reads the branch
		// first and pushes over what it finds, as the landing's push does.
		return generation, queueGitHubAway{step: pushing, cause: err}
	case errors.Is(err, gitworktree.ErrRemotePushRejected):
		return generation, fmt.Errorf("push candidate %s to %s for the forge's checks: %w", generation.Candidate, branch, err)
	case err != nil:
		return generation, fmt.Errorf("push candidate %s to %s for the forge's checks: %w", generation.Candidate, branch, gitHubAway(pushing, err))
	}
	pushedAt := w.now()
	if push := generation.ForgePush; push != nil && push.Binding == generation.Binding() {
		pushedAt = push.PushedAt
	}
	generation.ForgePush = &runstate.MergeQueueForgePush{Binding: generation.Binding(), Branch: branch, Commit: generation.Candidate, PushedAt: pushedAt}
	if err := w.Queue.RecordGeneration(lease, key, generation); err != nil {
		return generation, fmt.Errorf("record the push of generation %d's candidate for the forge's checks: %w", generation.Number, err)
	}
	carried, err := carriedEntries(w.Queue, key, generation, entry)
	if err != nil {
		return generation, err
	}
	ensure := p.Publisher.Ensure
	if w.Drafts != nil {
		ensure = w.Drafts.EnsureDraft
	}
	opened, err := ensure(ctx, publish.Request{
		Head:  branch,
		Base:  key.TargetBranch,
		Title: candidatePullRequestTitle(carried),
		Body: candidatePullRequestItems(carried) + fmt.Sprintf("Merge queue candidate %s for %s: %s at %s with %s merged onto it, generation %d of entry %s. GitHub's required checks (%s) run on it beside its quick local checks, and an independent review once the quick checks pass; it is merged only once all of them pass.\n\nRun: %s\n",
			generation.Candidate, entry.WorkItemID, key.TargetBranch, generation.TargetBase, headNamed(entry), generation.Number, entry.EntryID,
			strings.Join(generation.Checks.ForgeChecks, ", "), entry.RunID) + nonEmptyLine(p.factoryLine(ctx)),
		Mark: forgeMark(ctx, p.Factory, entry.ProductID, p.Config.Product.ID),
	})
	if err != nil {
		return generation, fmt.Errorf("open the pull request that carries %s for the forge's checks: %w", branch,
			gitHubAway("opening the pull request that carries "+branch+" for GitHub's checks", err))
	}
	generation.ForgePush.PullRequest, generation.ForgePush.URL = opened.Number, opened.URL
	if err := w.Queue.RecordGeneration(lease, key, generation); err != nil {
		return generation, fmt.Errorf("record the pull request that carries generation %d's candidate: %w", generation.Number, err)
	}
	return generation, nil
}

func nonEmptyLine(line string) string {
	if line == "" {
		return ""
	}
	return line + "\n"
}

// settleForge reads the forge's required checks on the candidate and records
// the reading (readCIChecks). Where one failed, its result at the candidate's
// base is read and recorded beside it. It returns why it is still waiting, and
// fellBack where the forge cannot settle the candidate, which is then recorded.
func (w MergeQueueWorker) settleForge(ctx context.Context, lease *runstate.Lease, key runstate.MergeQueueKey, generation runstate.MergeQueueGeneration) (runstate.MergeQueueGeneration, string, bool, error) {
	ci := w.Pipeline.Config.Execution.CIChecks
	asking := w.Asker != nil && w.Reruns != nil
	asked := map[string]runstate.MergeQueueCheckRerun{}
	if asking {
		reruns, err := w.Reruns.CheckReruns(key, generation.EntryID)
		if err != nil {
			return generation, "", false, fmt.Errorf("read the checks the queue asked GitHub for on entry %d: %w", generation.EntryOrder, err)
		}
		asked = askedOnCandidate(reruns, generation.Candidate)
	}
	// The wait limit counts from the push, and again from the last time the
	// queue asked GitHub for a check (mergequeuecheckstart.go).
	var since time.Time
	if generation.ForgePush != nil {
		since = generation.ForgePush.PushedAt
	}
	if last := latestAsk(asked); last.After(since) {
		since = last
	}
	overdue := !since.IsZero() && w.now().Sub(since) > ci.WaitLimitInForce()
	prior := generation.CIChecks
	read, err := w.readCIChecks(ctx, lease, key, generation)
	if err != nil {
		if !overdue {
			return generation, "", false, mergeQueueWait{reason: fmt.Sprintf("the forge's required checks on candidate %s could not be read (%v); the next pass reads them again", generation.Candidate, err)}
		}
		generation, err = w.fallBack(lease, key, generation, read.CIChecks, fmt.Sprintf("the forge's required checks on candidate %s could not be read within execution.ci_checks.wait_limit (%s) of the push: %v", generation.Candidate, ci.WaitLimitInForce(), err))
		return generation, "", err == nil, err
	}
	generation = read
	evidence := generation.CIChecks
	if evidence == nil {
		return generation, "", false, nil
	}
	if failed := evidence.FailedOnForge(); len(failed) > 0 {
		// What GitHub's log of each failed job says goes on the record, so the
		// hand-back names the failing tests and carries the end of the log
		// (mergequeueforgefailure.go).
		revised := w.readForgeFailures(ctx, generation, *evidence, prior, failed)
		if base, err := w.Pipeline.CIForge.RequiredChecks(ctx, generation.TargetBase, failed); err == nil && base.Commit == generation.TargetBase {
			for _, check := range base.Checks {
				revised.AtBase = append(revised.AtBase, runstate.CICheckEvidence{Name: check.Name, Result: string(check.Result), Commit: check.Commit})
			}
		}
		generation.CIChecks = &revised
		if err := w.Queue.RecordGeneration(lease, key, generation); err != nil {
			return generation, "", false, fmt.Errorf("record the forge's failed checks on generation %d's candidate and its base: %w", generation.Number, err)
		}
		return generation, "", false, nil
	}
	// A check never started, skipped, or cancelled is asked for again once
	// before the full local checks are run in its place: one not started
	// once checkStartLimit has passed since the push, the others at once. A
	// check skipped or cancelled again after that request is given
	// checkStartLimit for GitHub to list the run it was asked for.
	var unfinished []string
	var askFor []runstate.CICheckEvidence
	for _, check := range evidence.Checks {
		result := publish.CheckResult(check.Result)
		rerun, wasAsked := asked[check.Name]
		switch {
		case result == publish.CheckPassed:
		case result == publish.CheckPending:
			unfinished = append(unfinished, check.Name)
		case result != publish.CheckNotStarted && result != publish.CheckSkipped && result != publish.CheckCancelled,
			!asking && result != publish.CheckNotStarted:
			generation, err = w.fallBack(lease, key, generation, evidence, fmt.Sprintf("%s ended %s on the forge for candidate %s, which judged nothing about it", check.Name, check.Result, generation.Candidate))
			return generation, "", err == nil, err
		case !wasAsked && asking && (result != publish.CheckNotStarted || generation.ForgePush == nil || w.now().Sub(generation.ForgePush.PushedAt) > startLimit(ci.WaitLimitInForce())):
			askFor = append(askFor, check)
		case wasAsked && result != publish.CheckNotStarted && w.now().Sub(rerun.At) > checkStartLimit:
			generation, err = w.fallBack(lease, key, generation, evidence, fmt.Sprintf("%s ended %s on the forge for candidate %s again after the queue asked GitHub to run it again at %s, which judged nothing about it",
				check.Name, check.Result, generation.Candidate, rerun.At.Local().Format("2006-01-02 15:04 MST")))
			return generation, "", err == nil, err
		default:
			unfinished = append(unfinished, check.Name)
		}
	}
	if len(askFor) > 0 {
		said, refused, err := w.askOnForge(ctx, key, generation, askFor)
		if err != nil {
			return generation, "", false, err
		}
		if said == "" {
			generation, err = w.fallBack(lease, key, generation, evidence, fmt.Sprintf("%s on the forge for candidate %s judged nothing about it, and %s", strings.Join(names(askFor), ", "), generation.Candidate, refused))
			return generation, "", err == nil, err
		}
		if refused != "" {
			said += "; " + refused
		}
		return generation, said, false, nil
	}
	if len(unfinished) == 0 {
		return generation, "", false, nil
	}
	if overdue {
		from := "the push"
		if last := latestAsk(asked); !last.IsZero() && last.Equal(since) {
			from = "the queue asking GitHub to run it again at " + last.Local().Format("2006-01-02 15:04 MST")
		}
		generation, err = w.fallBack(lease, key, generation, evidence, fmt.Sprintf("%s had not finished on the forge for candidate %s within execution.ci_checks.wait_limit (%s) of %s", strings.Join(unfinished, ", "), generation.Candidate, ci.WaitLimitInForce(), from))
		return generation, "", err == nil, err
	}
	return generation, fmt.Sprintf("waiting for the forge's required checks on candidate %s: %s not finished yet", generation.Candidate, strings.Join(unfinished, ", ")), false, nil
}

// forgeFailure reads a candidate whose quick checks passed for a required
// check the forge failed on its commit. As with a local check, the failure is
// the change's only where the forge passed the same check at the candidate's
// base; failed there too, it is the target's, and not read there, nothing is
// charged until it is. A candidate with no forge failure reports false.
func forgeFailure(failure MergeQueueFailure, generation runstate.MergeQueueGeneration, suspected []string) (MergeQueueFailure, bool) {
	evidence := generation.CIChecks
	if len(generation.Checks.ForgeChecks) == 0 || evidence == nil || evidence.Binding != generation.Binding() || evidence.Commit != generation.Candidate {
		return failure, false
	}
	failed := evidence.FailedOnForge()
	if len(failed) == 0 {
		return failure, false
	}
	check := failed[0]
	failure.Check = check
	result, read := evidence.ResultAtBase(check)
	// A failing test in a directory the change touches is the change's,
	// whatever the check did at the base: the target failing the same check in
	// some other test does not explain it, and waiting for the target to move
	// would keep the entry first in the order on every pass.
	touched := evidence.FailureTouchesChange(check)
	switch {
	case touched && result != string(publish.CheckPassed):
		failure.Reason = fmt.Sprintf("the forge's required check %s failed on generation %d's candidate %s, %s at %s with %s merged onto it, in a test in a directory the change touches, so the failure is the change's whatever the check did at that base",
			check, generation.Number, generation.Candidate, generation.TargetBranch, generation.TargetBase, strings.Join(generation.Heads, ", "))
		if read {
			failure.Reason += fmt.Sprintf(" (it ended %s there)", result)
		}
		failure.FailedCheck = evidence.FailureOf(check)
		failure.Reason += ". " + strings.TrimSuffix(failure.FailedCheck.DescribeTests(), ".")
		return defect(failure, generation, suspected), true
	case !read:
		failure.Class = runstate.MergeQueueUnreadableEvidence
		failure.Reason = fmt.Sprintf("the forge's required check %s failed on generation %d's candidate %s, and whether it passes at the candidate's base %s is not known yet; nothing is charged until it is",
			check, generation.Number, generation.Candidate, generation.TargetBase)
		return failure, true
	case result == string(publish.CheckFailed):
		failure.Class = runstate.MergeQueueTargetFailure
		failure.Reason = fmt.Sprintf("the forge's required check %s fails on generation %d's candidate and on %s at its base %s too, so the failure is the target's; the entry steps aside for the entries behind it until the target moves, and nothing is charged for it",
			check, generation.Number, generation.TargetBranch, generation.TargetBase)
		return failure, true
	case result != string(publish.CheckPassed):
		failure.Class = runstate.MergeQueueUnreadableEvidence
		failure.Reason = fmt.Sprintf("the forge's required check %s failed on generation %d's candidate, and ended %s at the candidate's base %s, so whether the failure is the change's is not known; nothing is charged for it",
			check, generation.Number, result, generation.TargetBase)
		return failure, true
	}
	failure.Reason = fmt.Sprintf("the forge's required check %s failed on generation %d's candidate %s, %s at %s with %s merged onto it, and passes on %s at that base; the review was stopped when it failed",
		check, generation.Number, generation.Candidate, generation.TargetBranch, generation.TargetBase, strings.Join(generation.Heads, ", "), generation.TargetBranch)
	failure.BasePassed = true
	// What GitHub's log of the failed job says goes with it, as a local check's
	// failing tests do (ClassifyMergeQueueFailure): the tests, each with its
	// package and whether the change touches it, or why the log was not read.
	if read := evidence.FailureOf(check); read != nil {
		failure.FailedCheck = read
		failure.Reason += ". " + strings.TrimSuffix(read.DescribeTests(), ".")
	} else {
		failure.Reason += ". GitHub's log of the failed job was not read for this candidate, so its failing tests are not named here"
	}
	return defect(failure, generation, suspected), true
}

// fallBack records why the forge cannot settle a candidate, which has the
// entry's next candidate run the full local checks. evidence is the reading
// to record it on, or nil where none could be made.
func (w MergeQueueWorker) fallBack(lease *runstate.Lease, key runstate.MergeQueueKey, generation runstate.MergeQueueGeneration, evidence *runstate.MergeQueueCIEvidence, why string) (runstate.MergeQueueGeneration, error) {
	var revised runstate.MergeQueueCIEvidence
	if evidence != nil {
		revised = *evidence
	} else {
		revised = runstate.MergeQueueCIEvidence{
			Binding: generation.Binding(), ReadAt: w.now(), Commit: generation.Candidate, Base: generation.TargetBase,
			TargetAtRead: generation.TargetBase, Required: slices.Clone(generation.Checks.ForgeChecks),
		}
	}
	revised.FellBack = boundedEvidence(why + "; the entry's next candidate runs the full local checks instead, and nothing is charged for it")
	generation.CIChecks = &revised
	if err := w.Queue.RecordGeneration(lease, key, generation); err != nil {
		return generation, fmt.Errorf("record that the forge cannot settle generation %d's candidate: %w", generation.Number, err)
	}
	return generation, nil
}
