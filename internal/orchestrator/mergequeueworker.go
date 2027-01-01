package orchestrator

// The merge queue's worker, as far as verification: sections 6
// and 7 of docs/designs/merge-queue-design.md up to, and not including,
// landing (section 7.5). The worker holds its queue's worker lease, takes the
// first entry still waiting in admission order, builds a candidate from the
// target branch as it stands and the entry's approved head, records that as a
// generation before anything judges it, and then runs the project's configured
// checks and asks an independent reviewer about exactly that candidate.
//
// What it leaves is evidence and nothing else. It never takes the promotion
// lease — the checks and the review are the long part of the queue, and the
// promotion lease is held only for the short step a promotion takes — and it
// never moves a branch. The promotion (mergequeuepromotion.go) reads the
// generation it leaves and checks its gate again under its own lease.
//
// The target moving while the checks or the review run makes the generation
// one nothing may promote: it is invalidated as drift, which is nobody's
// failure and is charged to nobody, and the entry is built again on the new
// target and verified from nothing. A restarted worker reads what the last one
// recorded before it starts anything: a stage that finished is not run again,
// and a stage that started and never finished is first looked for. Every check
// and every review is started behind its stage's hold (runstate's
// mergequeuehold.go), written down before it may do any work, so a process an
// earlier worker left running keeps the hold taken; while it does, nothing is
// started beside it and its checkout is left alone, and the call reports what
// it is waiting on. Only once it has stopped is the stage written down as
// interrupted, earning nothing, and run again on the candidate restored from
// its commit rather than rebuilt, so what was recorded against it still
// describes it. The checks are recorded one by one as each passes, so a check
// stage cut off part-way — by the watch session restarting onto a new build,
// or by the process working the queue ending — keeps the results of the checks
// that had passed on the same candidate and check list, and runs only the
// others, the one cut off included (keptQueueChecks). A cut-off check is an
// interruption, never a failure, and nothing is charged for it. Before cut-off
// checks are taken up again the target is fetched (fetchBeforeResuming): a
// candidate whose base the target has moved off meanwhile is built again on
// the target as it stands instead, and the pass's record says which was done
// and why (resumedSays).
//
// The protected-path gate is asked of the candidate before anything runs on
// it: it is a string comparison over the paths the candidate changes, and a
// candidate it refuses earns nothing whatever its checks and review would say
// (checkPaths). A check that fails on the candidate is run once more on the
// target at the candidate's base, because a failure is the change's only where
// the target is known to pass the same check there (checkBase). An entry whose
// failing check fails on its base too waits for the target to move and steps
// aside meanwhile for the entries behind it, one of which may be what makes
// the target pass again.
//
// A stage is a spend like a run's, and passes the same doors a run's does
// before it starts: the operator's pause on harness activity holds both
// stages, and the review also waits out a provider nobody can reach, a usage
// limit already known for its account and model, and a provider that is not
// installed or not logged in. A provider that refuses the review for capacity,
// overload, login or reachability made no review, so the attempt earns nothing
// and the call reports a wait rather than a failure.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/budget"
	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/contextbundle"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/invariant"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/review"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/spend"
)

// maxMergeQueueDriftRebuilds bounds how many times one call to Work builds an
// entry again because the target moved under it. Each rebuild is fresh
// verification of a fresh candidate, so a target that moves faster than the
// checks run is answered by stopping and saying so, and the next call starts
// from wherever the target then is.
const maxMergeQueueDriftRebuilds = 3

// maxMergeQueueCheckoutAttempts bounds how many times one build of a candidate
// asks for its checkout when the checkout fails outside the change: stopped at
// its time limit, or refused by Git. Each attempt after the first gets a longer
// limit (gitworktree.WithQueueCheckoutRetry); a checkout that fails all of them
// stops the pass, charged to nothing, and the queue's next round starts over.
const maxMergeQueueCheckoutAttempts = 3

// MergeQueueCandidates is the part of the worktree manager the worker builds
// and reads candidates with. It is satisfied by *gitworktree.Manager.
type MergeQueueCandidates interface {
	TargetCommit(ctx context.Context, branch string) (string, error)
	BuildQueueCandidate(ctx context.Context, request gitworktree.QueueCandidateRequest) (gitworktree.QueueCandidate, error)
	RestoreQueueCandidate(ctx context.Context, entry, commit string) (string, error)
	RemoveQueueCandidate(ctx context.Context, path string) error
	HoldsCommit(ctx context.Context, commit string) (bool, error)
	CandidateChanges(ctx context.Context, baseCommit, candidate string, limits gitworktree.DiffLimits) (gitworktree.BranchChange, error)
	CandidatePaths(ctx context.Context, base, candidate string) ([]string, error)
	CheckoutQueueBase(ctx context.Context, entry, base string) (string, error)
	// CommitTree answers a commit's tree, which is how a candidate's files are
	// told to be identical to the approved head's (mergequeueidentical.go).
	CommitTree(ctx context.Context, commit string) (string, error)
	repositoryReader
}

// MergeQueueRecords is the queue's durable half the worker works from. It is
// satisfied by *runstate.MergeQueueStore.
type MergeQueueRecords interface {
	Entries(key runstate.MergeQueueKey) ([]runstate.MergeQueueEntry, error)
	LeaseWorker(ctx context.Context, key runstate.MergeQueueKey) (*runstate.Lease, bool, error)
	Generations(key runstate.MergeQueueKey, entryID string) ([]runstate.MergeQueueGeneration, error)
	RecordGeneration(worker *runstate.Lease, key runstate.MergeQueueKey, generation runstate.MergeQueueGeneration) error
	HoldStage(worker *runstate.Lease, key runstate.MergeQueueKey, generation runstate.MergeQueueGeneration, stage runstate.MergeQueueStage) (*runstate.MergeQueueStageHold, error)
	StageRunning(key runstate.MergeQueueKey, generation runstate.MergeQueueGeneration, stage runstate.MergeQueueStage) (bool, string, error)
	Landing(key runstate.MergeQueueKey, entryID string) (runstate.MergeQueueLanding, bool, error)
	// RecordHandoff writes the wait from a landing to the next check
	// (mergequeuehandoff.go).
	RecordHandoff(ctx context.Context, key runstate.MergeQueueKey, handoff runstate.MergeQueueHandoff) (bool, error)
	MergeQueueLongWaitRecords
}

// ErrMergeQueueWorkerBusy is a queue another process is already working.
var ErrMergeQueueWorkerBusy = errors.New("another process holds this merge queue's worker lease")

// MergeQueueWorker verifies the first waiting entry of one queue.
type MergeQueueWorker struct {
	// Pipeline supplies everything a check or a review is made with — the
	// configured checks and their runner, the reviewer, the run store the
	// entry's run is read from, the tracker its item is read from, the
	// configuration and its accounts, the repository product intent is read
	// from, and the clock — so the queue's
	// invocations obey the same capacity, spending, permission and evidence
	// rules a run's do.
	Pipeline   *Pipeline
	Queue      MergeQueueRecords
	Candidates MergeQueueCandidates
	// Drafts opens the pull request a candidate is pushed to for GitHub's
	// checks as a draft, and returns it to draft before a new commit is
	// pushed to it (mergequeuedrafts.go). Nil opens it ready for review.
	Drafts MergeQueueCandidateDrafts
	// Events records the event stream of each generation's checks and review.
	Events func(event execution.Event) error
	// Waiting reports whether an admitted entry still waits to be integrated.
	// MergeQueueWaiting answers it from the queue's landing records; nil is
	// every admitted entry waiting.
	Waiting func(entry runstate.MergeQueueEntry) bool
	// UsageLimits is where a provider refusing the review for want of capacity
	// is written down, as a branch review writes it; nil records nothing.
	UsageLimits UsageLimitRecorder
	// CheckAhead has the worker check the next waiting entry's candidate, built
	// on the current entry's candidate, while the current one's checks and
	// review run (mergequeueahead.go). Off checks one entry at a time.
	CheckAhead bool
	// Publish pushes a candidate to its candidate branch on the forge, where
	// the forge's required checks stand in for the full local run
	// (mergequeuequick.go). It is satisfied by *gitworktree.Manager; nil leaves
	// such a candidate unable to reach the forge, which the worker reports.
	Publish MergeQueueCandidatePublisher
	// ForgePoll is how often the forge's required checks are read while the
	// candidate's review runs beside them; zero is defaultForgePoll.
	ForgePoll time.Duration
	// Asker asks GitHub to run a required check again where it never started,
	// was skipped, or was cancelled on the candidate, and Reruns records each
	// request beside the queue (mergequeuecheckstart.go). Nil either runs the
	// full local checks in its place at once, as before.
	Asker  MergeQueueChecksAsker
	Reruns MergeQueueCheckReruns
	// TargetMoved is called every TargetWatch (zero is targetWatchEvery) while
	// an entry's candidate is verified, with the worker lease the call holds and
	// the entry being verified, to look for waiting entries the target has moved
	// into conflict with (mergequeueconflicts.go). Nil looks for none.
	TargetMoved func(ctx context.Context, lease *runstate.Lease, working string)
	TargetWatch time.Duration
	// Fetch brings the local target branch onto the remote's before a
	// candidate's cut-off checks are taken up again (resumeChecks), so a target
	// that moved on the forge meanwhile is seen and the candidate is built
	// again on it instead. It is satisfied by *gitworktree.Manager; nil goes by
	// the local branch alone.
	Fetch MergeQueueTargetFetcher
	// checkingAhead marks the copy of the worker that checks a candidate ahead,
	// and stopAhead, on the copy that works the current one, ends that check
	// (mergequeuemachine.go).
	checkingAhead bool
	stopAhead     func()
}

// MergeQueueTargetFetcher brings a local target branch onto the remote's and
// reports what it found (gitworktree.Manager.FetchTarget). Its caller holds the
// target's promotion lease, because the local branch may move.
type MergeQueueTargetFetcher interface {
	FetchTarget(ctx context.Context, targetBranch string, now time.Time) gitworktree.TargetFetch
}

// mergeQueueWait is a stage the worker did not start, and why: a process an
// earlier worker started still running, the operator's pause, or a provider
// that cannot serve the review now. It is not a failure, and nothing is
// charged for it.
type mergeQueueWait struct{ reason string }

func (w mergeQueueWait) Error() string { return w.reason }

// MergeQueueVerification is what one call to Work found and did.
type MergeQueueVerification struct {
	// Entry is the entry worked, and zero when none was waiting.
	Entry runstate.MergeQueueEntry
	// Generation is the entry's newest generation as the call left it.
	Generation runstate.MergeQueueGeneration
	// Verified is the generation passing its gate; Refusal is why it does not.
	Verified bool
	Refusal  string
	// Drift counts the generations this call invalidated because the target
	// moved. It is reported apart because it is charged to nothing.
	Drift int
	// Choice is why this entry was the one worked: the rule that chose it, the
	// waiting entries it went ahead of, and whether the tracker could not be
	// read when it was chosen.
	Choice MergeQueueChoice
	// Waiting is what the call stopped short of starting a stage for, and
	// empty where it started everything it had to. A later call takes it up.
	Waiting string
	// GitHubWait is set beside Waiting where the push of the candidate for
	// GitHub's checks could not reach GitHub, or its next try is not due yet.
	GitHubWait *runstate.MergeQueueGitHubWait
	// Conflict is the entry's approved head refusing to merge onto the target
	// as it stands, so no candidate could be built. It is a defect of the
	// change, handed back by the promoter (HandBackConflict).
	Conflict *gitworktree.QueueCandidateConflict
	// ConflictEntry is the entry whose head Conflict names: Entry, or another
	// entry the candidate was to carry. Only that entry is handed back, exactly
	// as it would be alone; the next candidate is built without it.
	ConflictEntry runstate.MergeQueueEntry
	// Others are the entries after Entry that the candidate carries, in the
	// order it applied them, and none for a candidate of one entry.
	Others []runstate.MergeQueueEntry
	// UnreadableReview is why the entry is to be handed back because its
	// reviewer answered maxMergeQueueUnreadableReviews times with no verdict that
	// could be read, or because the copy its reviewer would be shown is too large
	// (mergeQueueOversizedReview), or because the machine failed one of its
	// checks with every rerun used (mergeQueueMachineGivenUp), and empty
	// otherwise. The driver hands it back
	// (MergeQueuePromoter.HandBackUnreadableReview) and goes on to the next entry.
	UnreadableReview string
	// CheckoutRetries says each candidate checkout that failed outside the
	// change and was removed and tried again within this call, in order.
	CheckoutRetries []string
	// Resumed says, for a candidate whose checks had been cut off, whether the
	// call took them up again on the same candidate or built a new one because
	// the target had moved, and where the target was read as standing
	// (resumeChecks).
	Resumed []string
	// Ahead is what the call did with the next entry's candidate, checked
	// beside this one's on top of this one's candidate, and nil where it
	// checked none ahead. Nothing it says is charged to that entry or handed
	// back: a candidate checked ahead lands only once the target is its base.
	Ahead *MergeQueueVerification
}

// Work verifies the first waiting entry of a queue. It refuses with
// ErrMergeQueueWorkerBusy when another process is working the queue. An error
// is a failure to verify — a candidate that would not build, a record that
// would not save, a check runner or reviewer that failed — and leaves what was
// recorded for the next call to reconcile; a candidate that failed its checks
// or was refused by its reviewer is a completed verification, reported with
// Verified false.
func (w MergeQueueWorker) Work(ctx context.Context, key runstate.MergeQueueKey) (result MergeQueueVerification, err error) {
	if err := w.validate(); err != nil {
		return MergeQueueVerification{}, err
	}
	lease, held, err := w.Queue.LeaseWorker(ctx, key)
	if err != nil {
		return MergeQueueVerification{}, err
	}
	if !held {
		return MergeQueueVerification{}, ErrMergeQueueWorkerBusy
	}
	defer func() { _ = lease.Release() }()

	choice, found, err := w.next(ctx, key)
	if err != nil || !found {
		return MergeQueueVerification{}, err
	}
	entry := choice.Entry
	outcome := MergeQueueVerification{Entry: entry, Choice: choice}
	defer w.watchTarget(ctx, lease, entry)()
	run, err := w.Pipeline.Store.Load(entry.RunID)
	if err != nil {
		return outcome, fmt.Errorf("read run %s, which merge queue entry %d was admitted for: %w", entry.RunID, entry.Order, err)
	}
	author := mergeQueueAuthor(run)
	if author.Session == "" {
		return outcome, fmt.Errorf("run %s records no developer session, so no reviewer can be shown to be independent of it", entry.RunID)
	}
	// A candidate checked ahead (mergequeueahead.go) runs beside this entry's
	// stages and uses this call's worker lease, so it is ended and waited for
	// before the call returns and the lease is let go.
	var ahead aheadCheck
	defer func() { result = ahead.collect(result) }()
	for {
		outcome, err = w.verify(ctx, lease, key, entry, run, author, outcome, &ahead)
		var wait mergeQueueWait
		if errors.As(err, &wait) {
			outcome.Waiting = wait.reason
			return outcome, nil
		}
		var gitHub mergeQueueGitHubWaiting
		if errors.As(err, &gitHub) {
			outcome.Waiting = gitHub.wait.Says()
			outcome.GitHubWait = &gitHub.wait
			return outcome, nil
		}
		var conflict *gitworktree.QueueCandidateConflict
		if errors.As(err, &conflict) {
			outcome.Conflict = conflict
			outcome.ConflictEntry = conflictedEntry(entry, outcome.Others, conflict.Head)
			return outcome, nil
		}
		var unreadable mergeQueueUnreadableReview
		if errors.As(err, &unreadable) {
			outcome.UnreadableReview = unreadable.reason
			return outcome, nil
		}
		var givenUp mergeQueueMachineGivenUp
		if errors.As(err, &givenUp) {
			outcome.UnreadableReview = givenUp.reason
			w.reportMachine(entry, fmt.Sprintf("Merge queue entry %s on %s leaves the queue: %s. Its change is kept on its run and was charged nothing.", entry.EntryID, key.TargetBranch, givenUp.reason))
			return outcome, nil
		}
		var oversized mergeQueueOversizedReview
		if errors.As(err, &oversized) {
			outcome.UnreadableReview = oversized.reason
			return outcome, nil
		}
		if err != nil || outcome.Verified || outcome.Refusal != "" {
			return outcome, err
		}
	}
}

// verify takes one generation as far as it goes: to a gate it passes or
// refuses, to a wait, or to the target moving under it, which is reported by
// returning with neither a verdict nor a refusal so the caller builds again.
//
// The checks are chosen again for each candidate (current), because a
// candidate whose forge checks could not settle has the next one run the full
// local checks (mergequeuequick.go).
func (w MergeQueueWorker) verify(ctx context.Context, lease *runstate.Lease, key runstate.MergeQueueKey, entry runstate.MergeQueueEntry, run runstate.State, author mergeQueueAuthors, outcome MergeQueueVerification, ahead *aheadCheck) (MergeQueueVerification, error) {
	// A queue that has waited as long as it may for the machine builds and
	// starts nothing until the machine has room (mergequeuemachine.go).
	if err := w.machineStillShort(ctx, key); err != nil {
		return outcome, err
	}
	generation, configured, err := w.current(ctx, lease, key, entry, author, outcome.Choice, &outcome.Others, &outcome.CheckoutRetries, &outcome.Resumed)
	outcome.Generation = generation
	if err != nil {
		return outcome, err
	}
	generation, err = w.checkPaths(ctx, lease, key, entry, generation)
	outcome.Generation = generation
	if err != nil {
		return outcome, err
	}
	if generation.Paths != nil && len(generation.Paths.Refused) > 0 {
		outcome.Refusal = generation.Gate(configured).Error()
		return outcome, nil
	}
	// Whether the reviewer could be shown the candidate at all is asked before
	// its checks are spent on it (candidateCopyTooLarge).
	if generation.CheckRun == nil {
		if err := w.candidateCopyTooLarge(ctx, key, entry, run, generation); err != nil {
			return outcome, err
		}
	}
	// A candidate whose forge checks stand in for the full check lands through
	// a pull request, where nothing is checked ahead.
	forge := len(generation.Checks.ForgeChecks) > 0
	if w.CheckAhead && !forge && stagesLeft(generation) && !machineWaits(generation) {
		ahead.start(ctx, w, lease, key, entry, generation)
	}
	w.stopAhead = ahead.halt
	if forge {
		// GitHub's checks are started as the quick local checks start, not once
		// they pass (pushBesideQuickChecks); the review still waits for them.
		generation, err = w.pushBesideQuickChecks(ctx, lease, key, entry, generation)
		outcome.Generation = generation
		if err != nil {
			return outcome, err
		}
	}
	generation, moved, err := w.check(ctx, lease, key, generation)
	outcome.Generation = generation
	// A base check that was interrupted, or ended without judging anything,
	// earned nothing and is run again.
	if err == nil && !moved && !generation.BaseCheck.Settled() {
		if failed := failedCheck(generation); failed != "" {
			generation, err = w.checkBase(ctx, lease, key, entry, generation, configured, failed)
			outcome.Generation = generation
		}
	}
	fellBack := false
	if err == nil && !moved && generation.CheckRun != nil && checksPassed(generation) {
		if forge {
			generation, moved, fellBack, err = w.reviewBesideForge(ctx, lease, key, entry, run, generation)
		} else {
			generation, moved, err = w.review(ctx, lease, key, entry, run, generation)
		}
		outcome.Generation = generation
	}
	if fellBack && err == nil && !moved {
		// The next candidate runs the full local checks; the caller builds it.
		return outcome, nil
	}
	if err != nil {
		return outcome, err
	}
	if moved {
		// What was checked ahead stood on the candidate the target just moved
		// out from under, so it is stopped; the rebuilt candidate may start
		// another.
		ahead.halt()
		outcome.Drift++
		if outcome.Drift > maxMergeQueueDriftRebuilds {
			outcome.Refusal = fmt.Sprintf("the target branch moved under %d candidates in a row; the next attempt builds on wherever it then stands", outcome.Drift)
		}
		return outcome, nil
	}
	if gate := generation.Gate(configured); gate != nil {
		outcome.Refusal = gate.Error()
		return outcome, nil
	}
	outcome.Verified = true
	return outcome, nil
}

func (w MergeQueueWorker) validate() error {
	var problems []error
	switch {
	case w.Pipeline == nil:
		problems = append(problems, errors.New("the merge queue worker needs the pipeline its checks and reviews are made with"))
	default:
		if w.Pipeline.Checks == nil || w.Pipeline.Reviewer == nil || w.Pipeline.Store == nil || w.Pipeline.Tracker == nil || w.Pipeline.Holds == nil {
			problems = append(problems, errors.New("the merge queue worker needs a check runner, a reviewer, a run store, a tracker, and the operator's pause on harness activity"))
		}
		if len(w.Pipeline.Config.Checks) == 0 {
			problems = append(problems, errors.New("the project configures no checks, so no merge queue candidate can pass its checks"))
		}
	}
	if w.Queue == nil || w.Candidates == nil {
		problems = append(problems, errors.New("the merge queue worker needs the queue's records and a way to build candidates"))
	}
	if w.Events == nil {
		problems = append(problems, errors.New("the merge queue worker needs somewhere to record its checks' and reviews' events"))
	}
	return errors.Join(problems...)
}

// next is the entry the queue works next, chosen by the order in
// mergequeueorder.go from the entries that still wait. An entry that waits on
// its target being made to pass a check it fails at the candidate's base is
// passed over: nothing about that entry can change until the target moves, and
// the change that moves it may be behind it.
func (w MergeQueueWorker) next(ctx context.Context, key runstate.MergeQueueKey) (MergeQueueChoice, bool, error) {
	return w.chooseNext(ctx, key, "")
}

// chooseNext is next with the entry named by after left out. Where after
// names an entry, the choice is the one the order would make once that entry
// has landed (checking ahead, mergequeueahead.go), so an entry waiting on its
// target to move is not passed over: that landing is what moves it. The
// entries named by carried, which land with after's candidate, are left out
// too.
func (w MergeQueueWorker) chooseNext(ctx context.Context, key runstate.MergeQueueKey, after string, carried ...string) (MergeQueueChoice, bool, error) {
	entries, err := w.Queue.Entries(key)
	if err != nil {
		return MergeQueueChoice{}, false, err
	}
	target := ""
	var waiting []runstate.MergeQueueEntry
	started := map[string]bool{}
	onTarget := targetOnce(ctx, w.Candidates.TargetCommit, key.TargetBranch)
	unlanded := map[string]bool{}
	for _, entry := range entries {
		if w.Waiting == nil || w.Waiting(entry) {
			unlanded[entry.EntryID] = true
		}
	}
	for _, entry := range runstate.MergeQueueWorkOrder(entries) {
		if entry.EntryID == after || !unlanded[entry.EntryID] || slices.Contains(carried, entry.EntryID) {
			continue
		}
		generations, err := w.Queue.Generations(key, entry.EntryID)
		if err != nil {
			return MergeQueueChoice{}, false, err
		}
		if count := len(generations); after == "" && count > 0 && generations[count-1].WaitsOnTarget() {
			if target == "" {
				if target, err = w.Candidates.TargetCommit(ctx, key.TargetBranch); err != nil {
					return MergeQueueChoice{}, false, fmt.Errorf("read where %s stands: %w", key.TargetBranch, err)
				}
			}
			if generations[count-1].TargetBase == target {
				continue
			}
		}
		started[entry.EntryID] = entryInProgress(generations, unlanded, onTarget)
		waiting = append(waiting, entry)
	}
	if len(waiting) == 0 {
		return MergeQueueChoice{}, false, nil
	}
	order := queueOrder{pipeline: w.Pipeline, paths: w.Candidates.CandidatePaths, sizes: w.Candidates.CandidateChanges, now: w.now(), lastLandedDocument: lastLandingWasDocument(w.Queue, key, after), records: w.Queue}
	choice, chosen := order.choose(ctx, waiting, started)
	if after == "" {
		queueChose(ctx, choice)
		w.reportLongWaits(ctx, key, waiting, unlanded, choice)
	}
	return choice, chosen, nil
}

func (w MergeQueueWorker) now() time.Time {
	return w.Pipeline.clock().Now().UTC()
}

// current is the generation to verify: the standing one, reconciled with what
// a worker before this one left, or a new one built on the target as it stands
// when there is none or the standing one can no longer be promoted.
//
// Each checkout attempt that failed outside the change and was tried again is
// added to retried. Where the standing generation's checks were cut off, what
// was done about them, and why, is added to resumed.
//
// A new candidate carries the further entries the choice chose to share it
// as well as entry: code entries (mergequeueshare.go) or documents
// (mergequeuedocumentbatch.go).
//
// It also answers the checks the candidate is verified by: every check any
// entry it carries would run alone (Pipeline.candidateQueueChecks). The
// entries besides entry that the candidate carries are set in others: the
// standing generation's own where it is kept, and where one is built, those
// candidateOthers gives.
func (w MergeQueueWorker) current(ctx context.Context, lease *runstate.Lease, key runstate.MergeQueueKey, entry runstate.MergeQueueEntry, author mergeQueueAuthors, choice MergeQueueChoice, others *[]runstate.MergeQueueEntry, retried, resumed *[]string) (runstate.MergeQueueGeneration, runstate.MergeQueueCheckConfiguration, error) {
	*others = nil
	generations, err := w.Queue.Generations(key, entry.EntryID)
	if err != nil {
		return runstate.MergeQueueGeneration{}, runstate.MergeQueueCheckConfiguration{}, err
	}
	paths := w.Candidates.CandidatePaths
	configured := w.Pipeline.mergeQueueChecks(ctx, paths, entry, generations)
	var standingOthers []runstate.MergeQueueEntry
	if count := len(generations); count > 0 && generations[count-1].Invalidated == nil {
		standingOthers = listedOthers(generations[count-1])
	}
	*others = standingOthers
	// A stage an earlier worker started and never finished may still be
	// running, and its checkout with it, so it is looked for before anything is
	// started, set aside, rebuilt, or restored.
	if count := len(generations); count > 0 {
		if err := w.awaitUnfinished(key, generations[count-1]); err != nil {
			return generations[count-1], configured, err
		}
	}
	// Checks cut off part-way are taken up again only on a candidate that still
	// stands on the target, and the target may have moved on the forge while
	// they were stopped, which the local branch does not show until it is
	// fetched. So it is fetched first: a candidate whose base is gone is built
	// again on the target as it stands, rather than checked again only to be
	// rebuilt and checked a second time once its checks pass.
	resuming, read := false, ""
	if count := len(generations); count > 0 && checksToResume(generations[count-1]) {
		resuming = true
		if read, err = w.fetchBeforeResuming(ctx, key); err != nil {
			return generations[count-1], configured, err
		}
	}
	target, err := w.Candidates.TargetCommit(ctx, key.TargetBranch)
	if err != nil {
		return runstate.MergeQueueGeneration{}, configured, fmt.Errorf("read where %s stands: %w", key.TargetBranch, err)
	}
	if count := len(generations); count > 0 && generations[count-1].Invalidated == nil {
		standing := generations[count-1]
		var reason runstate.MergeQueueInvalidationReason
		switch {
		case !standing.Checks.Same(configured):
			reason = runstate.MergeQueueChecksChanged
		case standing.TargetBase != target:
			// A candidate built ahead whose entry is now the first to verify
			// stands on a commit the target never became.
			reason = standing.MovedOffReason()
		default:
			held, err := w.Candidates.HoldsCommit(ctx, standing.Candidate)
			if err != nil {
				return standing, configured, err
			}
			if !held {
				reason = runstate.MergeQueueCandidateLost
			}
		}
		// A candidate one of whose further entries left the queue never lands
		// with it: it is built again without that entry, and nothing is charged.
		var left []string
		if reason == "" {
			if left, err = entriesLeft(w.Queue, key, standing, heldEntries(choice)); err != nil {
				return standing, configured, err
			}
			if len(left) > 0 {
				reason = runstate.MergeQueueEntriesRefused
			}
		}
		if reason == "" {
			if resuming {
				*resumed = append(*resumed, resumedSays(key, standing, target, read, reason))
			}
			generation, err := w.reconcile(ctx, lease, key, standing)
			return generation, configured, err
		}
		if len(left) > 0 {
			standing.Invalidated = leftInvalidation(left, w.now())
			if err := w.Queue.RecordGeneration(lease, key, standing); err != nil {
				return standing, configured, fmt.Errorf("set generation %d aside, which carries entries that left the queue (%s): %w", standing.Number, strings.Join(left, ", "), err)
			}
		} else if _, err := w.invalidate(lease, key, standing, reason, target); err != nil {
			return standing, configured, err
		}
		if resuming {
			*resumed = append(*resumed, resumedSays(key, standing, target, read, reason))
		}
	}
	built, err := w.candidateOthers(key, choice, standingOthers)
	if err != nil {
		return runstate.MergeQueueGeneration{}, configured, err
	}
	*others = built
	configured = w.Pipeline.candidateQueueChecks(ctx, paths, entry, built, generations)
	generation, err := w.build(ctx, lease, key, entry, built, author, configured, uint64(len(generations)+1), nil, choice.Selection(), retried)
	return generation, configured, err
}

// candidateOthers is the entries besides the first that a candidate built now
// carries. A candidate whose first entry was already being checked or reviewed
// was chosen with no entries to share it (queueOrder.share), so where the
// candidate it stood on carried others and is built again, after the target
// moved under it, it carries those of them still waiting; any other candidate
// carries those the choice chose to share it.
func (w MergeQueueWorker) candidateOthers(key runstate.MergeQueueKey, choice MergeQueueChoice, standing []runstate.MergeQueueEntry) ([]runstate.MergeQueueEntry, error) {
	if choice.Rule != MergeQueueRuleInProgress || len(standing) == 0 {
		return slices.Clone(choice.SharedWith), nil
	}
	entries, err := w.Queue.Entries(key)
	if err != nil {
		return nil, fmt.Errorf("read the entries the candidate being built again carried: %w", err)
	}
	byID := make(map[string]runstate.MergeQueueEntry, len(entries))
	for _, entry := range entries {
		byID[entry.EntryID] = entry
	}
	held := heldEntries(choice)
	var still []runstate.MergeQueueEntry
	for _, listed := range standing {
		entry, found := byID[listed.EntryID]
		if !found || entry.Head() != listed.ApprovedHead || (w.Waiting != nil && !w.Waiting(entry)) || held[listed.EntryID] {
			continue
		}
		still = append(still, entry)
	}
	return still, nil
}

// conflictedEntry is the entry of a candidate whose head would not merge: the
// first entry, or the one of others applied at head.
func conflictedEntry(first runstate.MergeQueueEntry, others []runstate.MergeQueueEntry, head string) runstate.MergeQueueEntry {
	for _, other := range others {
		if other.Head() == head {
			return other
		}
	}
	return first
}

// checksToResume reports a standing generation whose checks were started and
// earned nothing yet: still recorded as running, ended without judging the
// candidate, or set aside and not yet started again.
func checksToResume(generation runstate.MergeQueueGeneration) bool {
	if generation.Invalidated != nil {
		return false
	}
	if run := generation.CheckRun; run != nil {
		return run.FinishedAt == nil || run.Problem != ""
	}
	return slices.ContainsFunc(generation.Interruptions, func(set runstate.MergeQueueInterruption) bool {
		return set.Stage == runstate.MergeQueueStageChecks
	})
}

// fetchBeforeResuming brings the local target onto the remote's, under the
// target's promotion lease because the local branch may move, and says where
// the reading of the target that follows came from. A remote that cannot be
// read, or a local branch that cannot be moved onto it, leaves the local branch
// as it stood, and the decision goes by that, saying so: the promotion reads
// the target again under its lease before anything lands, so a stale reading
// costs at most the rebuild this fetch is meant to save.
func (w MergeQueueWorker) fetchBeforeResuming(ctx context.Context, key runstate.MergeQueueKey) (string, error) {
	if w.Fetch == nil {
		return "as the local branch has it", nil
	}
	promotion, err := w.Pipeline.Store.LeasePromotion(ctx, key.TargetBranch)
	if err != nil {
		return "", fmt.Errorf("wait for the turn to fetch %s before taking up cut-off checks: %w", key.TargetBranch, err)
	}
	defer func() { _ = promotion.Release() }()
	fetch := w.Fetch.FetchTarget(ctx, key.TargetBranch, w.now())
	switch {
	case fetch.Failure != "":
		return fmt.Sprintf("as the local branch has it, because %s could not be read (%s)", nonEmpty(fetch.Remote, "the remote"), fetch.Failure), nil
	case fetch.Held != "":
		return fmt.Sprintf("as the local branch has it, because it was not moved onto %s's (%s)", fetch.Remote, fetch.Held), nil
	case fetch.Remote == "":
		return "as the local branch has it, the repository having no remote", nil
	}
	return fmt.Sprintf("as read from %s just now", fetch.Remote), nil
}

// resumedSays is what the queue's record says about a generation whose checks
// had been cut off: taken up again on the same candidate, where reason is
// empty, or a new candidate built instead, and why.
func resumedSays(key runstate.MergeQueueKey, standing runstate.MergeQueueGeneration, target, read string, reason runstate.MergeQueueInvalidationReason) string {
	cut := fmt.Sprintf("the checks of generation %d of merge queue entry %d had been cut off", standing.Number, standing.EntryOrder)
	rebuilt := fmt.Sprintf("so a new candidate was built on %s as it stands rather than checking the old one again", key.TargetBranch)
	switch reason {
	case "":
		return fmt.Sprintf("%s; %s still stood at %s, %s, where the candidate was built, so they were taken up again on the same candidate",
			cut, key.TargetBranch, shortCommit(target), read)
	case runstate.MergeQueueTargetMoved:
		return fmt.Sprintf("%s; %s had moved from %s to %s, %s, %s",
			cut, key.TargetBranch, shortCommit(standing.TargetBase), shortCommit(target), read, rebuilt)
	case runstate.MergeQueueBaseNotLanded:
		return fmt.Sprintf("%s; it was built on the candidate %s of the entry ahead, which %s does not stand on (it stands at %s, %s), %s",
			cut, shortCommit(standing.TargetBase), key.TargetBranch, shortCommit(target), read, rebuilt)
	case runstate.MergeQueueChecksChanged:
		return fmt.Sprintf("%s; the project's configured checks have changed since it was built, %s", cut, rebuilt)
	case runstate.MergeQueueCandidateLost:
		return fmt.Sprintf("%s; the repository no longer holds its candidate commit %s, %s", cut, shortCommit(standing.Candidate), rebuilt)
	}
	return fmt.Sprintf("%s; it can no longer be promoted (%s), %s", cut, reason, rebuilt)
}

// build builds the entry's candidate and records it as generation number: on
// the target as it stands, or, for a candidate checked ahead, on the candidate
// of the entry ahead of it. Each checkout attempt that failed outside the
// change and was tried again is added to retried.
//
// with are the entries after entry that the candidate carries, applied in
// order after it (section 6.1, "A candidate of several entries", in
// docs/designs/merge-queue-design.md, and a document candidate of
// several, mergequeuedocumentbatch.go). The generation lists every entry with
// the head applied for it, and the session that wrote each entry's change is
// among those its reviewer must not be.
//
// A head that will not merge is reported as the conflict it is, naming that
// head, and nothing is recorded; for a code candidate the caller hands back
// the entry it belongs to (conflictedEntry). A further document that will not
// merge instead leaves the candidate, which is built again without it.
func (w MergeQueueWorker) build(ctx context.Context, lease *runstate.Lease, key runstate.MergeQueueKey, entry runstate.MergeQueueEntry, with []runstate.MergeQueueEntry, author mergeQueueAuthors, configured runstate.MergeQueueCheckConfiguration, number uint64, ahead *runstate.MergeQueueAhead, selection *runstate.MergeQueueSelection, retried *[]string) (runstate.MergeQueueGeneration, error) {
	for {
		generation, err := w.buildOnce(ctx, lease, key, entry, with, author, configured, number, ahead, selection, retried)
		var conflict *gitworktree.QueueCandidateConflict
		if !errors.As(err, &conflict) || conflict.Head == entry.Head() || selection == nil || !selection.Document {
			return generation, err
		}
		// A further document that does not merge onto the target leaves this
		// candidate, which is built again without it. It waits for a candidate
		// of its own, where its conflict is handed back exactly as it would be
		// alone; the entries of a document candidate change no file in common,
		// so what it conflicts with is the target, not the entries beside it.
		dropped := slices.IndexFunc(with, func(other runstate.MergeQueueEntry) bool { return other.Head() == conflict.Head })
		if dropped < 0 {
			return generation, err
		}
		with, selection = withoutConflicting(with, dropped, selection, conflict)
	}
}

// withoutConflicting is with less the entry at dropped, and the selection
// saying it was left out because it conflicted with the target.
func withoutConflicting(with []runstate.MergeQueueEntry, dropped int, selection *runstate.MergeQueueSelection, conflict *gitworktree.QueueCandidateConflict) ([]runstate.MergeQueueEntry, *runstate.MergeQueueSelection) {
	left := with[dropped]
	with = slices.Delete(slices.Clone(with), dropped, dropped+1)
	if selection == nil {
		return with, nil
	}
	revised := *selection
	revised.SharedWith = slices.DeleteFunc(slices.Clone(selection.SharedWith), func(id string) bool { return id == left.EntryID })
	reason := fmt.Sprintf("it does not merge onto %s at %s (conflicting: %s), so it waits for a candidate of its own", conflict.TargetBranch, shortCommit(conflict.BaseCommit), nonEmpty(strings.Join(conflict.Paths, ", "), "no paths named"))
	revised.NotShared = append(slices.Clone(selection.NotShared), runstate.MergeQueueNotSharedWith{EntryID: left.EntryID, Reason: oneline.Bound(reason, runstate.MaxMergeQueueTextBytes)})
	return with, &revised
}

// buildOnce is one attempt of build with the entries it is given.
func (w MergeQueueWorker) buildOnce(ctx context.Context, lease *runstate.Lease, key runstate.MergeQueueKey, entry runstate.MergeQueueEntry, with []runstate.MergeQueueEntry, author mergeQueueAuthors, configured runstate.MergeQueueCheckConfiguration, number uint64, ahead *runstate.MergeQueueAhead, selection *runstate.MergeQueueSelection, retried *[]string) (runstate.MergeQueueGeneration, error) {
	carried := append([]runstate.MergeQueueEntry{entry}, with...)
	heads := make([]string, 0, len(carried))
	for _, one := range carried {
		heads = append(heads, one.Head())
	}
	authors, err := w.candidateAuthors(author, with)
	if err != nil {
		return runstate.MergeQueueGeneration{}, err
	}
	request := gitworktree.QueueCandidateRequest{
		Entry:        entry.EntryID,
		TargetBranch: key.TargetBranch,
		Heads:        heads,
		Message:      candidateMessage(carried),
	}
	if ahead != nil {
		request.Base = ahead.Candidate
		request.Message += fmt.Sprintf("Built ahead on: %s, the candidate of entry %s generation %d\n", ahead.Candidate, ahead.EntryID, ahead.Generation)
	}
	// A checkout that failed outside the change — stopped at its time limit on a
	// busy machine, or refused by Git — has already been removed, so it is asked
	// for again here, with a longer limit, rather than left for the queue's next
	// round. Each attempt that failed is said on the call's outcome; none is
	// charged to the change, because nothing about the change was judged.
	var candidate gitworktree.QueueCandidate
	for attempt := 1; ; attempt++ {
		candidate, err = w.Candidates.BuildQueueCandidate(gitworktree.WithQueueCheckoutRetry(ctx, attempt-1), request)
		if err == nil || !gitworktree.QueueCheckoutRetryable(err) || attempt >= maxMergeQueueCheckoutAttempts || ctx.Err() != nil {
			break
		}
		*retried = append(*retried, fmt.Sprintf("the checkout for merge queue entry %d failed on attempt %d of %d and was removed and tried again at once: %v",
			entry.Order, attempt, maxMergeQueueCheckoutAttempts, err))
	}
	var conflict *gitworktree.QueueCandidateConflict
	if errors.As(err, &conflict) {
		return runstate.MergeQueueGeneration{}, conflict
	}
	if err != nil {
		if gitworktree.QueueCheckoutRetryable(err) && len(*retried) > 0 {
			return runstate.MergeQueueGeneration{}, fmt.Errorf("build the candidate for merge queue entry %d: its checkout failed on all %d attempts, each removed before the next; the last: %w",
				entry.Order, len(*retried)+1, err)
		}
		return runstate.MergeQueueGeneration{}, fmt.Errorf("build the candidate for merge queue entry %d: %w", entry.Order, err)
	}
	generation := runstate.MergeQueueGeneration{
		Number:        number,
		EntryID:       entry.EntryID,
		EntryOrder:    entry.Order,
		TargetBranch:  key.TargetBranch,
		TargetBase:    candidate.BaseCommit,
		Heads:         candidate.Heads,
		Candidate:     candidate.Commit,
		Content:       candidate.Tree,
		Checks:        configured,
		AuthorSession: authors.Session,
		OtherAuthors:  authors.Others,
		CreatedAt:     w.now(),
		BuiltAhead:    ahead,
		Selection:     selection,
		Checkout:      candidate.Path,
	}
	// The list names every entry with the head merged for it, in the order
	// they were merged (mergequeuecandidateentries.go in runstate).
	if len(candidate.Heads) != len(carried) {
		return runstate.MergeQueueGeneration{}, fmt.Errorf("build the candidate for merge queue entry %d: it merged %d heads for %d entries", entry.Order, len(candidate.Heads), len(carried))
	}
	for index, one := range carried {
		generation.Entries = append(generation.Entries, runstate.NewMergeQueueCandidateEntry(one, candidate.Heads[index]))
	}
	// The candidate's calls are recorded under its first entry's run.
	generation.CallsRecordedUnder = entry.RunID
	// The generation is on the record before anything judges it, so whatever
	// is recorded against it later names a candidate a reader can find. A save
	// that may not have landed is reported rather than worked past: the next
	// call reads which it was.
	if err := w.Queue.RecordGeneration(lease, key, generation); err != nil {
		return generation, fmt.Errorf("record generation %d of merge queue entry %d: %w", generation.Number, entry.Order, err)
	}
	return generation, nil
}

// candidateAuthors is who wrote the changes a candidate carries: the first
// entry's author, with the developer session of every other entry's run among
// the others, so no reviewer of the candidate wrote any change it carries.
func (w MergeQueueWorker) candidateAuthors(first mergeQueueAuthors, others []runstate.MergeQueueEntry) (mergeQueueAuthors, error) {
	authors := mergeQueueAuthors{Session: first.Session, Others: slices.Clone(first.Others)}
	add := func(session string) {
		if session != "" && session != authors.Session && !slices.Contains(authors.Others, session) {
			authors.Others = append(authors.Others, session)
		}
	}
	for _, other := range others {
		run, err := w.Pipeline.Store.Load(other.RunID)
		if err != nil {
			return authors, fmt.Errorf("read run %s, which merge queue entry %d was admitted for: %w", other.RunID, other.Order, err)
		}
		author := mergeQueueAuthor(run)
		if author.Session == "" {
			return authors, fmt.Errorf("run %s records no session that wrote its change, so no reviewer can be shown to be independent of it", other.RunID)
		}
		add(author.Session)
		for _, session := range author.Others {
			add(session)
		}
	}
	return authors, nil
}

// candidateMessage is the candidate commit's message: the first entry's work
// item, and every entry the candidate carries with its run and head.
func candidateMessage(carried []runstate.MergeQueueEntry) string {
	first := carried[0]
	message := fmt.Sprintf("yoyodyne: merge queue candidate for %s %s\n\n", first.WorkItemID, first.WorkItemTitle)
	if len(carried) == 1 {
		return message + fmt.Sprintf("Entry: %s (order %d)\nRun: %s\n%s", first.EntryID, first.Order, first.RunID, headLines(first))
	}
	message += fmt.Sprintf("It carries %d changes, landed together:\n", len(carried))
	for _, one := range carried {
		message += fmt.Sprintf("\nEntry: %s (order %d)\nWork item: %s %s\nRun: %s\n%s", one.EntryID, one.Order, one.WorkItemID, one.WorkItemTitle, one.RunID, headLines(one))
	}
	return message
}

// awaitUnfinished reports a wait where a stage of the generation was started
// and never finished and a process it started may still be running.
func (w MergeQueueWorker) awaitUnfinished(key runstate.MergeQueueKey, generation runstate.MergeQueueGeneration) error {
	for _, stage := range []struct {
		stage   runstate.MergeQueueStage
		started bool
	}{
		{runstate.MergeQueueStageChecks, generation.CheckRun != nil && generation.CheckRun.FinishedAt == nil},
		{runstate.MergeQueueStageReview, generation.Review != nil && generation.Review.FinishedAt == nil},
		{runstate.MergeQueueStageBase, generation.BaseCheck != nil && generation.BaseCheck.FinishedAt == nil},
	} {
		if !stage.started {
			continue
		}
		running, reason, err := w.Queue.StageRunning(key, generation, stage.stage)
		if err != nil {
			return err
		}
		if running {
			return mergeQueueWait{reason: runstate.MergeQueueStageRunningError{Generation: generation.Number, Stage: stage.stage, Reason: reason}.Error()}
		}
	}
	return nil
}

// paused reports the operator's pause on harness activity as a wait, and a
// pause that cannot be read as an error, as everywhere else it is read.
func (w MergeQueueWorker) paused(stage runstate.MergeQueueStage) error {
	hold, held, err := w.Pipeline.operatorHold()
	if err != nil {
		return err
	}
	if held {
		return mergeQueueWait{reason: fmt.Sprintf("the operator has paused harness activity since %s, so the %s is not started until the pause is lifted",
			hold.HeldAt.Local().Format("2006-01-02 15:04 MST"), stage)}
	}
	return nil
}

// reviewerReady is the doors a run's review passes before its provider is
// asked, applied to the candidate's review: a provider recorded as answering
// nobody, a usage limit already known for the account and the reviewer's
// model, and a provider that is not installed or not logged in.
func (w MergeQueueWorker) reviewerReady(ctx context.Context, entry runstate.MergeQueueEntry, run runstate.State) error {
	p := w.Pipeline
	if p.ProviderOutages != nil {
		outage, standing, err := p.ProviderOutages.Standing()
		if err != nil {
			return fmt.Errorf("read whether the provider is answering: %w", err)
		}
		if standing {
			return mergeQueueWait{reason: "the review is not asked for while " + outage.Says()}
		}
	}
	if p.EndpointLimits != nil {
		limit, limited, err := p.EndpointLimits.KnownLimited(run.AccountAlias, p.reviewer().Model, p.clock().Now())
		if err != nil {
			return fmt.Errorf("read whether the reviewer's account is out of capacity: %w", err)
		}
		if limited {
			reason := "the reviewer's account and model are out of capacity: " + limit.Says
			if limit.ResetsAt != nil {
				reason += fmt.Sprintf("; the limit resets at %s", limit.ResetsAt.Local().Format("2006-01-02 15:04 MST"))
			}
			return mergeQueueWait{reason: reason}
		}
	}
	return w.reviewerReadyOn(ctx, entry, p.reviewer().Backend)
}

// reviewerReadyOn is the part of reviewerReady that asks whether the provider
// the review will be made on is installed and logged in.
func (w MergeQueueWorker) reviewerReadyOn(ctx context.Context, entry runstate.MergeQueueEntry, named domain.Backend) error {
	p := w.Pipeline
	if p.ProviderOutages != nil {
		outage, standing, err := p.ProviderOutages.Standing()
		if err != nil {
			return fmt.Errorf("read whether the provider is answering: %w", err)
		}
		if standing {
			return mergeQueueWait{reason: "the review is not asked for while " + outage.Says()}
		}
	}
	provider, ok := p.adapterFor(named)
	if !ok {
		return fmt.Errorf("the reviewer runs on %s, which this harness cannot check is ready", named)
	}
	if err := p.requireBackendReady(ctx, entry.WorkItemID, provider, named); err != nil {
		var outage ProviderOutageError
		if errors.As(err, &outage) {
			return mergeQueueWait{reason: outage.Error()}
		}
		return err
	}
	return nil
}

// launches writes each process a stage starts onto the generation before the
// process may do any work, and hands it the stage's hold.
type launches struct {
	worker     MergeQueueWorker
	lease      *runstate.Lease
	key        runstate.MergeQueueKey
	generation *runstate.MergeQueueGeneration
	hold       *runstate.MergeQueueStageHold
	stage      runstate.MergeQueueStage
	// recording, where set, serialises the launch records of processes a stage
	// starts side by side, such as a review and its shadow
	// (mergequeueshadow.go), which write onto the one generation.
	recording *sync.Mutex
}

func (l launches) gate(command string) (*execution.LaunchGate, error) {
	inherited, err := l.hold.Inherited()
	if err != nil || inherited == nil {
		return nil, err
	}
	host, err := os.Hostname()
	if err != nil {
		inherited.Close()
		return nil, fmt.Errorf("name this host for the launch record: %w", err)
	}
	return &execution.LaunchGate{Hold: inherited, Register: func(process execution.StartedProcess) error {
		if l.recording != nil {
			l.recording.Lock()
			defer l.recording.Unlock()
		}
		recorded := *l.generation
		recorded.Launches = append(append([]runstate.MergeQueueLaunch(nil), recorded.Launches...), runstate.MergeQueueLaunch{
			Stage: l.stage, Command: command, Host: host,
			PID: process.PID, ProcessGroup: process.ProcessGroup, StartedAt: process.StartedAt.UTC(),
		})
		if err := l.worker.Queue.RecordGeneration(l.lease, l.key, recorded); err != nil {
			return fmt.Errorf("record the process the %s of generation %d was started as: %w", l.stage, recorded.Number, err)
		}
		*l.generation = recorded
		return nil
	}}, nil
}

// holdStage takes a stage's hold, reporting a hold still taken as a wait.
func (w MergeQueueWorker) holdStage(lease *runstate.Lease, key runstate.MergeQueueKey, generation runstate.MergeQueueGeneration, stage runstate.MergeQueueStage) (*runstate.MergeQueueStageHold, error) {
	hold, err := w.Queue.HoldStage(lease, key, generation, stage)
	var running runstate.MergeQueueStageRunningError
	if errors.As(err, &running) {
		return nil, mergeQueueWait{reason: running.Error()}
	}
	return hold, err
}

// reconcile takes up a standing generation a worker before this one left: its
// checkout is put back at the recorded candidate, and a stage it started and
// never finished is written down as interrupted and cleared, so it is run
// again and earns only what the new run earns.
func (w MergeQueueWorker) reconcile(ctx context.Context, lease *runstate.Lease, key runstate.MergeQueueKey, generation runstate.MergeQueueGeneration) (runstate.MergeQueueGeneration, error) {
	path, err := w.Candidates.RestoreQueueCandidate(ctx, generation.EntryID, generation.Candidate)
	if err != nil {
		return generation, fmt.Errorf("restore the checkout of generation %d: %w", generation.Number, err)
	}
	revised := generation
	revised.Checkout = path
	if revised.CheckRun != nil && revised.CheckRun.FinishedAt == nil {
		revised = setAside(revised, runstate.MergeQueueStageChecks, revised.CheckRun.StartedAt, "", w.now())
	}
	if revised.Review != nil && revised.Review.FinishedAt == nil {
		revised = setAside(revised, runstate.MergeQueueStageReview, revised.Review.StartedAt, "", w.now())
	}
	if revised.Checkout == generation.Checkout && len(revised.Interruptions) == len(generation.Interruptions) {
		return generation, nil
	}
	if err := w.Queue.RecordGeneration(lease, key, revised); err != nil {
		return generation, fmt.Errorf("record what was found of generation %d: %w", generation.Number, err)
	}
	return revised, nil
}

func (w MergeQueueWorker) invalidate(lease *runstate.Lease, key runstate.MergeQueueKey, generation runstate.MergeQueueGeneration, reason runstate.MergeQueueInvalidationReason, target string) (runstate.MergeQueueGeneration, error) {
	generation.Invalidated = &runstate.MergeQueueInvalidation{Reason: reason, At: w.now()}
	if reason == runstate.MergeQueueTargetMoved || reason == runstate.MergeQueueBaseNotLanded {
		generation.Invalidated.ObservedTarget = target
	}
	if err := w.Queue.RecordGeneration(lease, key, generation); err != nil {
		return generation, fmt.Errorf("invalidate generation %d (%s): %w", generation.Number, reason, err)
	}
	return generation, nil
}

// moved reads the target again after a stage and invalidates the generation
// where it no longer stands on the generation's base. The stage's own record
// is already saved by then, so the evidence stays on the generation it was
// earned on.
func (w MergeQueueWorker) moved(ctx context.Context, lease *runstate.Lease, key runstate.MergeQueueKey, generation runstate.MergeQueueGeneration) (runstate.MergeQueueGeneration, bool, error) {
	target, err := w.Candidates.TargetCommit(ctx, key.TargetBranch)
	if err != nil {
		return generation, false, fmt.Errorf("read where %s stands: %w", key.TargetBranch, err)
	}
	if target == generation.TargetBase {
		return generation, false, nil
	}
	if ahead := generation.BuiltAhead; ahead != nil && target == ahead.OnTarget {
		// The candidate it was built ahead on has not landed yet, and still may.
		return generation, false, nil
	}
	generation, err = w.invalidate(lease, key, generation, generation.MovedOffReason(), target)
	return generation, err == nil, err
}

// check runs the configured checks over the generation's candidate, unless
// they already finished on it.
func (w MergeQueueWorker) check(ctx context.Context, lease *runstate.Lease, key runstate.MergeQueueKey, generation runstate.MergeQueueGeneration) (runstate.MergeQueueGeneration, bool, error) {
	if generation.CheckRun != nil && generation.CheckRun.FinishedAt != nil {
		if generation.CheckRun.Problem == "" {
			return w.moved(ctx, lease, key, generation)
		}
		if err := machineGaveUp(generation, generation.Candidate); err != nil {
			return generation, false, err
		}
		generation = setAside(generation, runstate.MergeQueueStageChecks, generation.CheckRun.StartedAt, generation.CheckRun.Problem, w.now())
	}
	p := w.Pipeline
	if err := w.paused(runstate.MergeQueueStageChecks); err != nil {
		return generation, false, err
	}
	// A session with a move onto a new build due starts no check stage, so the
	// move's wait for the stages already going always ends: the session that
	// comes back runs it. One already going is left to finish, each check to its
	// own limit, so it is noted while it goes (queueCheckStages).
	stages := queueCheckStagesOf(ctx)
	if !stages.begin(key, generation.Number, w.now()) {
		return generation, false, mergeQueueWait{reason: "the watch session working this queue has a move onto a new build due, so the candidate's checks are run by the session that comes back"}
	}
	defer stages.end(key)
	hold, err := w.holdStage(lease, key, generation, runstate.MergeQueueStageChecks)
	if err != nil {
		return generation, false, err
	}
	defer hold.Close()
	queueMoving(ctx, w.now())
	// Checks that passed on this same generation before an earlier attempt was
	// set aside keep their results, and only the others run (keptQueueChecks).
	kept, runWhole := keptQueueChecks(generation)
	remaining := make([]string, 0, len(generation.Checks.Commands))
	keptNames := make([]string, 0, len(kept))
	for _, result := range kept {
		keptNames = append(keptNames, result.Command)
	}
	for _, command := range generation.Checks.Commands {
		if !slices.Contains(keptNames, command) {
			remaining = append(remaining, command)
		}
	}
	generation.CheckRun = &runstate.MergeQueueCheckEvidence{
		Binding: generation.Binding(), StartedAt: w.now(),
		Results: slices.Clone(kept), RunWhole: runWhole,
	}
	if len(keptNames) > 0 {
		generation.CheckRun.Kept = keptNames
	}
	if err := w.Queue.RecordGeneration(lease, key, generation); err != nil {
		return generation, false, fmt.Errorf("record that generation %d's checks began: %w", generation.Number, err)
	}
	w.recordHandoff(ctx, key, generation, generation.CheckRun.StartedAt)
	if len(remaining) == 0 {
		// Every check had passed before the attempt was cut off; only its
		// record was lost.
		finished := w.now()
		evidence := *generation.CheckRun
		evidence.FinishedAt = &finished
		evidence.Results = orderedQueueResults(generation.Checks.Commands, kept, nil, nil, false)
		generation.CheckRun = &evidence
		if err := w.Queue.RecordGeneration(lease, key, generation); err != nil {
			return generation, false, fmt.Errorf("record generation %d's checks: %w", generation.Number, err)
		}
		return w.moved(ctx, lease, key, generation)
	}
	launched := launches{worker: w, lease: lease, key: key, generation: &generation, hold: hold, stage: runstate.MergeQueueStageChecks}
	// The project's dependencies are put in the candidate's checkout first where
	// they are not what its inputs ask for (mergequeueinstall.go). Where they
	// cannot be, the checks never ran and earned nothing.
	problem, err := w.installWhereDue(ctx, lease, key, &generation, generation.Checkout, "before the merge queue candidate's checks", launched.gate)
	if err != nil {
		return generation, false, err
	}
	if problem != "" {
		finished := w.now()
		evidence := *generation.CheckRun
		evidence.FinishedAt, evidence.Problem = &finished, problem
		generation.CheckRun = &evidence
		if err := w.Queue.RecordGeneration(lease, key, generation); err != nil {
			return generation, false, fmt.Errorf("record generation %d's checks: %w", generation.Number, err)
		}
		return generation, false, nil
	}
	// The race check the queue adds for a change that owes one (config.
	// MergeQueueRaceCheck) is the one check not run whole: it is told only the
	// Go packages the change touches, after the declared list has passed.
	raceCheck := w.addedRaceCheck(generation, remaining)
	wholeCommands := remaining
	if raceCheck != "" {
		wholeCommands = slices.DeleteFunc(slices.Clone(remaining), func(command string) bool { return command == raceCheck })
	}
	request := checks.Request{
		RunID:        generation.EventStream(),
		Directory:    generation.Checkout,
		Commands:     wholeCommands,
		LastSequence: generation.LastSequence,
		// The candidate is checked whole: it is what would land, and nothing
		// narrows what a landing has to answer for.
		Narrowing: &checks.Narrowing{Whole: true, Reason: "a merge queue candidate is checked whole"},
		Gate:      launched.gate,
		// Which check the stage is on, and when it launched under what limit,
		// are what a restart waits for the stage by.
		Started: func(command string, _ time.Duration) { stages.started(key, command, w.now()) },
		CheckBound: func(string) time.Duration {
			stages.launched(key, p.checkTimeout(), w.now())
			return 0
		},
		// Each check that passes goes on the record as it passes, so a stage
		// cut off after it does not cost it. The save is best effort: one that
		// does not land costs the next attempt this one check, and the stage
		// writes its whole record when it ends either way.
		Finished: func(result checks.Result) {
			if !result.Passed || result.CouldNotRun != "" || generation.CheckRun == nil {
				return
			}
			evidence := *generation.CheckRun
			evidence.Results = append(slices.Clone(evidence.Results), queueCheckResult(result))
			generation.CheckRun = &evidence
			_ = w.Queue.RecordGeneration(lease, key, generation)
		},
		// A candidate is checked for a landing, so its heavy checks are let
		// start ahead of every run's gate (heavychecks.go).
		Permit: checks.PermitRequest{Priority: domain.HeavyCheckForLanding},
	}
	var results []checks.Result
	var lastSequence uint64
	var runErr error
	if len(wholeCommands) > 0 {
		results, lastSequence, runErr = p.runChecks(ctx, request, w.Events, w.machineLedger(lease, key, &generation, generation.Candidate, stages))
	} else {
		lastSequence = generation.LastSequence
	}
	if raceCheck != "" && runErr == nil && allPassedOver(results, wholeCommands) {
		narrowing, narrowErr := w.raceNarrowing(ctx, generation)
		if narrowErr != nil {
			runErr = narrowErr
		} else {
			request.Commands, request.Narrowing, request.LastSequence = []string{raceCheck}, &narrowing, lastSequence
			var raced []checks.Result
			raced, lastSequence, runErr = p.runChecks(ctx, request, w.Events, w.machineLedger(lease, key, &generation, generation.Candidate, stages))
			results = append(results, raced...)
		}
	}
	finished := w.now()
	if lastSequence > generation.LastSequence {
		generation.LastSequence = lastSequence
	}
	evidence := *generation.CheckRun
	evidence.FinishedAt = &finished
	ran := make([]runstate.MergeQueueCheckResult, 0, len(results))
	for _, result := range results {
		ran = append(ran, queueCheckResult(result))
		// A check stopped on time or cancelled judged nothing about the
		// candidate, so the run of them is incomplete rather than failed.
		switch {
		case result.Process.Status == execution.ProcessTimedOut:
			evidence.Problem = boundedEvidence(checkStopSays(result, "execution.check_timeout", runstate.CheckStage{}) + ", and judged nothing")
		case (result.Process.Status == execution.ProcessCancelled || result.Process.Status == execution.ProcessStalled) && stages.restarting():
			evidence.Problem = boundedEvidence(fmt.Sprintf("%s was cut off by the restart of the watch session working this queue, and judged nothing; the checks that had passed keep their results", result.Command))
		case result.Process.Status == execution.ProcessCancelled || result.Process.Status == execution.ProcessStalled:
			evidence.Problem = boundedEvidence(fmt.Sprintf("%s was %s and judged nothing", result.Command, result.Process.Status))
		}
	}
	if runErr != nil {
		evidence.Problem = boundedEvidence("the checks could not be run: " + runErr.Error())
	}
	var short machineCouldNotStart
	if errors.As(runErr, &short) {
		evidence.Problem = boundedEvidence(short.Error())
	}
	if evidence.Problem == "" {
		w.recordFailedChecks(ctx, generation, results, ran)
	}
	// A record that judged the candidate answers its checks in their order and
	// stops at the first without a result, which is what the gate and recovery
	// read by position. One that judged nothing keeps every passed result,
	// gaps and all, for the attempt after it.
	evidence.Results = orderedQueueResults(generation.Checks.Commands, kept, remaining, ran, evidence.Problem != "")
	generation.CheckRun = &evidence
	if err := w.Queue.RecordGeneration(lease, key, generation); err != nil {
		return generation, false, fmt.Errorf("record generation %d's checks: %w", generation.Number, err)
	}
	if short.wait.Command != "" {
		err := w.stopForMachine(ctx, lease, key, &generation, short)
		return generation, false, err
	}
	if runErr != nil {
		return generation, false, fmt.Errorf("run the checks of generation %d: %w", generation.Number, runErr)
	}
	return w.moved(ctx, lease, key, generation)
}

// setAside clears an attempt at a stage that earned nothing, keeping it among
// the generation's interruptions, so the stage runs again. An attempt at the
// checks keeps on its interruption the checks that had passed on it, and the
// next attempt on the same generation runs only the others (keptQueueChecks).
func setAside(generation runstate.MergeQueueGeneration, stage runstate.MergeQueueStage, started time.Time, problem string, found time.Time) runstate.MergeQueueGeneration {
	interruption := runstate.MergeQueueInterruption{Stage: stage, StartedAt: started, FoundAt: found, Problem: problem}
	if stage == runstate.MergeQueueStageReview && generation.Review != nil {
		interruption.Unreadable = generation.Review.Unreadable
	}
	if stage == runstate.MergeQueueStageChecks && generation.CheckRun != nil {
		interruption.Binding = generation.CheckRun.Binding
		for _, result := range generation.CheckRun.Results {
			if result.Passed && result.CouldNotRun == "" && slices.Contains(generation.Checks.Commands, result.Command) &&
				!slices.ContainsFunc(interruption.Passed, func(kept runstate.MergeQueueCheckResult) bool { return kept.Command == result.Command }) {
				interruption.Passed = append(interruption.Passed, result)
			}
		}
	}
	generation.Interruptions = append(append([]runstate.MergeQueueInterruption(nil), generation.Interruptions...), interruption)
	if stage == runstate.MergeQueueStageChecks {
		generation.CheckRun = nil
	} else {
		generation.Review = nil
	}
	return generation
}

// keptQueueChecks is the results an attempt at a generation's checks keeps
// from the attempt set aside before it, in the order the checks are
// configured, or why it keeps none although an attempt was set aside.
//
// A result is kept only where the record of the attempt it passed on names
// this generation — its exact candidate and check list, which is what the
// binding covers — and names only checks this generation configures. A
// generation whose candidate or checks changed is a new generation and keeps
// nothing (current). A check that said it could not run, or failed, is never
// kept, so it runs again.
func keptQueueChecks(generation runstate.MergeQueueGeneration) ([]runstate.MergeQueueCheckResult, string) {
	var last *runstate.MergeQueueInterruption
	for index := len(generation.Interruptions) - 1; index >= 0; index-- {
		if generation.Interruptions[index].Stage == runstate.MergeQueueStageChecks {
			last = &generation.Interruptions[index]
			break
		}
	}
	if last == nil {
		return nil, ""
	}
	cut := last.StartedAt.Local().Format("2006-01-02 15:04 MST")
	switch {
	case last.Binding == "":
		return nil, fmt.Sprintf("the record of the attempt begun %s does not say which checks had passed on it, so every check runs again", cut)
	case last.Binding != generation.Binding():
		return nil, fmt.Sprintf("the record of the attempt begun %s names another candidate or check list, so none of its results is kept and every check runs again", cut)
	}
	passed := map[string]runstate.MergeQueueCheckResult{}
	for _, result := range last.Passed {
		if !slices.Contains(generation.Checks.Commands, result.Command) || !result.Passed || result.CouldNotRun != "" {
			return nil, fmt.Sprintf("the record of the attempt begun %s keeps a result for %q that this candidate's checks cannot use, so every check runs again", cut, result.Command)
		}
		passed[result.Command] = result
	}
	var kept []runstate.MergeQueueCheckResult
	for _, command := range generation.Checks.Commands {
		if result, ok := passed[command]; ok {
			kept = append(kept, result)
			delete(passed, command)
		}
	}
	return kept, ""
}

// queueCheckResult is one check's result as a candidate's record keeps it.
func queueCheckResult(result checks.Result) runstate.MergeQueueCheckResult {
	queued := runstate.MergeQueueCheckResult{
		Command:     result.Command,
		Passed:      result.Passed,
		ExitCode:    result.Process.ExitCode,
		Status:      string(result.Process.Status),
		CouldNotRun: boundedEvidence(result.CouldNotRun),
	}
	if result.FailingTests != nil {
		queued.FailingTests = boundedEvidence(result.FailingTests.Describe())
	}
	return queued
}

// recordFailedChecks puts on each result of a check that ran to its own end
// and failed what its hand-back carries (runstate.MergeQueueFailedCheck): its
// failing tests judged against the paths the candidate changes, and the end of
// its output with secrets removed. ran answers results position by position.
// The candidate's paths are listed once, and only where a failing test needs
// judging; where they cannot be, every test is judged with that said, and the
// check's failure is recorded all the same.
func (w MergeQueueWorker) recordFailedChecks(ctx context.Context, generation runstate.MergeQueueGeneration, results []checks.Result, ran []runstate.MergeQueueCheckResult) {
	var changed []string
	listed, unknown := false, ""
	for index, result := range results {
		if index >= len(ran) || result.Passed || result.CouldNotRun != "" || result.Process.Status != execution.ProcessFailed {
			continue
		}
		failed := &runstate.MergeQueueFailedCheck{Command: result.Command, Output: queueCheckOutput(result)}
		if result.FailingTests != nil {
			if !listed {
				listed = true
				var err error
				if changed, err = w.candidatePaths(ctx, generation); err != nil {
					unknown = err.Error()
				}
			}
			tests := *result.FailingTests
			judged := checks.JudgeTouched(tests, changed, unknown, nil)
			failed.Tests, failed.Touched = &tests, &judged
		}
		ran[index].Failure = failed
	}
}

// candidatePaths is every path the generation's candidate changes against its
// base, which for a candidate of one head is exactly the change.
func (w MergeQueueWorker) candidatePaths(ctx context.Context, generation runstate.MergeQueueGeneration) ([]string, error) {
	if w.Candidates == nil {
		return nil, errors.New("the merge queue has no way to list the candidate's paths")
	}
	paths, err := w.Candidates.CandidatePaths(ctx, generation.TargetBase, generation.Candidate)
	if err != nil {
		return nil, fmt.Errorf("the paths generation %d's candidate changes could not be listed: %v", generation.Number, err)
	}
	return paths, nil
}

// queueCheckOutput is the end of what a failed check printed, as a candidate's
// record keeps it: the runner's bounded failure output (checks.FailureOutput),
// already redacted of the values the runner was given, with every secret
// recognized by its shape removed too, cut to its last
// runstate.MaxMergeQueueCheckOutputBytes.
func queueCheckOutput(result checks.Result) string {
	output := execution.NewRedactor().WithSecretShapes().Redact(strings.TrimSpace(checks.FailureOutput(result)))
	return boundedTail(output, runstate.MaxMergeQueueCheckOutputBytes)
}

// orderedQueueResults puts the kept results and those of the checks run now
// in the order the checks are configured. ran answers remaining position by
// position, and may stop short of it where the stage did. Without gaps the
// results stop at the first check that has none, so a result never sits at
// the position of a check it does not answer.
func orderedQueueResults(commands []string, kept []runstate.MergeQueueCheckResult, remaining []string, ran []runstate.MergeQueueCheckResult, gaps bool) []runstate.MergeQueueCheckResult {
	results := make([]runstate.MergeQueueCheckResult, 0, len(commands))
	next := 0
	for _, command := range commands {
		if index := slices.IndexFunc(kept, func(result runstate.MergeQueueCheckResult) bool { return result.Command == command }); index >= 0 {
			results = append(results, kept[index])
			continue
		}
		answered := next < len(remaining) && remaining[next] == command && next < len(ran)
		if answered {
			results = append(results, ran[next])
		}
		if next < len(remaining) && remaining[next] == command {
			next++
		}
		if !answered && !gaps {
			break
		}
	}
	return results
}

func checksPassed(generation runstate.MergeQueueGeneration) bool {
	run := generation.CheckRun
	if run == nil || run.FinishedAt == nil || run.Problem != "" || len(run.Results) != len(generation.Checks.Commands) {
		return false
	}
	for _, result := range run.Results {
		if !result.Passed || result.CouldNotRun != "" {
			return false
		}
	}
	return true
}

// review asks an independent reviewer about the generation's candidate,
// unless one already answered about it. The review is made the way a run's is
// — the same reviewer, under the run's account, charged to the run and its
// item as review spend; or, where the reviewer enables fallback, on the
// reviewer's endpoint pair (mergequeuereviewrouting.go) — and it judges the candidate as a whole against the
// item it was approved for: the original approval was of the head alone, and
// it does not answer for what the head became on this target.
//
// A reply no verdict could be read from is recorded as such and asked for again
// at once, in the reviewer's own session and told what was wrong with it
// (review.Reask), rather than ending the pass: that review was never made, and
// stopping on it held every entry behind this one. The asking is bounded by
// maxMergeQueueUnreadableReviews on the candidate, and past it the entry is
// handed back (mergeQueueUnreadableReview) so the queue goes on.
//
// A candidate whose files are identical to the approved head is not reviewed
// again: the run's approval is recorded as its review (mergequeueidentical.go).
func (w MergeQueueWorker) review(ctx context.Context, lease *runstate.Lease, key runstate.MergeQueueKey, entry runstate.MergeQueueEntry, run runstate.State, generation runstate.MergeQueueGeneration) (runstate.MergeQueueGeneration, bool, error) {
	if generation.Review == nil {
		carried, identical, err := w.identicalToApproved(ctx, entry, run, generation)
		if err != nil {
			return generation, false, err
		}
		if identical {
			generation.Review = carried
			if err := w.Queue.RecordGeneration(lease, key, generation); err != nil {
				return generation, false, fmt.Errorf("record that generation %d's review stands on the approval of its identical head: %w", generation.Number, err)
			}
			return w.moved(ctx, lease, key, generation)
		}
	}
	for {
		var moved, again bool
		var err error
		generation, moved, again, err = w.reviewOnce(ctx, lease, key, entry, run, generation)
		// Each asking again follows one more unreadable reply recorded on the
		// generation, and the count stops it, so this ends.
		if err != nil || !again {
			return generation, moved, err
		}
	}
}

// candidateReviewRequest is what a candidate's reviewer is shown of it, apart
// from everything that says how the review is made: every entry's work item and
// the product intent, the invariants, the developer's account, the review that
// approved the change, the candidate's change and its checks. It is the one
// builder of that evidence, so the size check made before the candidate's
// checks (candidateCopyTooLarge) measures the copy its reviewer is then shown.
func (w MergeQueueWorker) candidateReviewRequest(ctx context.Context, key runstate.MergeQueueKey, entry runstate.MergeQueueEntry, run runstate.State, generation runstate.MergeQueueGeneration) (review.Request, error) {
	p := w.Pipeline
	item, err := p.Tracker.Show(ctx, entry.WorkItemID)
	if err != nil {
		return review.Request{}, fmt.Errorf("read work item %s for the candidate's review: %w", entry.WorkItemID, err)
	}
	change, err := w.Candidates.CandidateChanges(ctx, generation.TargetBase, generation.Candidate, p.reviewDiffLimits())
	if err != nil {
		return review.Request{}, fmt.Errorf("describe generation %d's candidate: %w", generation.Number, err)
	}
	invariants, err := invariant.Store{RepositoryRoot: p.Repository, Directory: p.Config.Product.Invariants}.Load()
	if err != nil {
		return review.Request{}, fmt.Errorf("load architectural invariants: %w", err)
	}
	// A candidate of several entries is reviewed with every entry's work item
	// (mergequeuecandidatereview.go); one of one entry has none listed here.
	items, err := w.candidateItems(ctx, key, generation, item)
	if err != nil {
		return review.Request{}, err
	}
	reviewContext := candidateReviewContext(entry, generation, item.Title, item.Description, item.Design, item.AcceptanceCriteria)
	itemTexts := []string{item.Title, item.Description, item.Design, item.AcceptanceCriteria}
	if len(items) > 1 {
		reviewContext, itemTexts = severalCandidateReviewContext(items, generation), candidateItemTexts(items)
	}
	selected := invariants.Select(append(itemTexts, change.Changes.Status, change.Changes.DiffStat)...)
	// The message each item was started from follows every entry's context,
	// after the invariants are chosen, so text from outside cannot change what
	// else the reviewer is shown (mergequeuecandidatereview.go).
	reviewContext += p.candidateIntakeMessages(item, items)
	revision := reviewedRevision(ctx, w.Candidates, generation.TargetBase)
	revision.CandidateDirectory = reviewedRevision(ctx, w.Candidates, generation.Candidate).ListDirectory
	intentRevision, _, err := p.intentRevision(ctx, "")
	if err != nil {
		return review.Request{}, fmt.Errorf("assemble product intent for the candidate's review: %w", err)
	}
	intent, err := contextbundle.AssembleIntent(p.Repository, p.Config.Product.IntentRoot(p.Repository), p.Config.Product.Specifications, revision, intentRevision, p.Config.Intake.RulesPaths())
	if err != nil {
		return review.Request{}, fmt.Errorf("assemble product intent for the candidate's review: %w", err)
	}
	developerSummary, summaryContext := candidateDeveloperSummary(run)
	return review.Request{
		RunID: generation.EventStream(),
		// What the reviewer is sent is kept with the run whose change this
		// candidate carries, since the generation's stream is no run.
		InvocationRunID:  entry.RunID,
		InvocationCommit: generation.Candidate,
		WorkItemID:       entry.WorkItemID,
		Context:          reviewContext + intent,
		CandidateEntries: reviewCandidateEntries(items),
		Invariants:       selected.Text(),
		WholeSuites:      p.wholeSuitesForReview(run),
		// A queued publication of the architect's own invariant is reviewed as
		// one here too, said from the run's record.
		ArchitectInvariant: architectInvariant(run),
		// What the run's record holds of the developer's account and of the
		// review that approved it, or that it holds none
		// (mergequeuesummaries.go).
		DeveloperSummary:                 developerSummary,
		DeveloperSummaryContext:          summaryContext,
		EarlierDeveloperSummaries:        recordedEarlierSummaries(run),
		EarlierDeveloperSummariesDropped: run.EarlierDeveloperSummariesDropped,
		ApprovingReview:                  candidateApprovingReview(entry, run),
		WorktreePath:                     generation.Checkout,
		Changes:                          change.Changes,
		Repository:                       reviewedRepository(ctx, w.Candidates, generation.Candidate, item, change.Changes),
		Checks:                           candidateCheckResults(generation),
		RedactValues:                     p.RedactValues,
	}, nil
}

// mergeQueueOversizedReview is a candidate whose reviewer's copy would be too
// large once its checks had run, found before they run. Nothing about the change
// was judged and it charges the run no repair: the entry is handed back with the
// sizes, its change kept for the development manager, and the queue goes on to
// the next entry (MergeQueuePromoter.HandBackUnreadableReview, which hands back
// any entry its review could not be made for).
type mergeQueueOversizedReview struct{ reason string }

func (e mergeQueueOversizedReview) Error() string { return e.reason }

// candidateCopyTooLarge measures the copy a candidate's reviewer would be shown,
// by the code that builds it for the review, before the candidate's checks are
// spent on it. A candidate whose review stands on the approval of its identical
// head is reviewed by nobody, and is not measured.
func (w MergeQueueWorker) candidateCopyTooLarge(ctx context.Context, key runstate.MergeQueueKey, entry runstate.MergeQueueEntry, run runstate.State, generation runstate.MergeQueueGeneration) error {
	if generation.Review != nil {
		return nil
	}
	if _, identical, err := w.identicalToApproved(ctx, entry, run, generation); err != nil || identical {
		return err
	}
	request, err := w.candidateReviewRequest(ctx, key, entry, run, generation)
	if err != nil {
		return err
	}
	reviewer, _ := w.Pipeline.reviewerForChange(isDocumentReview(run))
	size := measureCopy(reviewer, request)
	if !size.TooLarge() {
		return nil
	}
	return mergeQueueOversizedReview{reason: fmt.Sprintf("generation %d's candidate is too large for its reviewer: %s; the largest parts that do not come from the change: %s; nothing was checked or reviewed, and the queue hands the entry back",
		generation.Number, size.Describe(), size.Largest(maxReviewCopyPartsNamed))}
}

// maxMergeQueueUnreadableReviews is how many replies to one candidate's review
// may come back with no verdict that can be read before the entry is handed
// back: the first, and the one further review that is told what was wrong
// with it. A reviewer that cannot write a readable verdict when told how is
// not going to on a third asking, and every asking is paid for.
const maxMergeQueueUnreadableReviews = 2

// unreadableReplyProblem opens the problem recorded for a reply no verdict
// could be read from, and is what is taken off it again when the reviewer is
// told what was wrong.
const unreadableReplyProblem = "the reviewer answered, but no verdict could be read from its reply: "

// mergeQueueUnreadableReview is a candidate whose reviewer has answered
// maxMergeQueueUnreadableReviews times with no verdict that could be read. It
// is not a failure of the queue: the entry is handed back with the reason, its
// change kept for the development manager, and the queue goes on to the next
// entry (MergeQueuePromoter.HandBackUnreadableReview).
type mergeQueueUnreadableReview struct{ reason string }

func (e mergeQueueUnreadableReview) Error() string { return e.reason }

// unreadableReviewReason says why an entry is handed back for its reviewer's
// unreadable replies, ending on what the last of them was.
func unreadableReviewReason(generation runstate.MergeQueueGeneration) mergeQueueUnreadableReview {
	last := ""
	if generation.Review != nil {
		last = strings.TrimPrefix(generation.Review.Problem, unreadableReplyProblem)
	}
	return mergeQueueUnreadableReview{reason: fmt.Sprintf("the reviewer of generation %d's candidate answered %d times with no verdict that could be read, the last time after being told what was wrong, so the queue stopped asking; the last reply: %s",
		generation.Number, generation.UnreadableReviews(), nonEmpty(last, "not recorded"))}
}

// reviewOnce asks for the review once, or once more where the provider would
// not resume the reviewer's session for a second asking. It reports again where
// the reply could not be read and the reviewer is to be asked again.
func (w MergeQueueWorker) reviewOnce(ctx context.Context, lease *runstate.Lease, key runstate.MergeQueueKey, entry runstate.MergeQueueEntry, run runstate.State, generation runstate.MergeQueueGeneration) (runstate.MergeQueueGeneration, bool, bool, error) {
	var reask *review.Reask
	if generation.Review != nil && generation.Review.FinishedAt != nil {
		if generation.Review.Problem == "" {
			generation, moved, err := w.moved(ctx, lease, key, generation)
			return generation, moved, false, err
		}
		if generation.UnreadableReviews() >= maxMergeQueueUnreadableReviews {
			return generation, false, false, unreadableReviewReason(generation)
		}
		if previous := generation.Review; previous.Unreadable {
			reask = &review.Reask{SessionID: previous.SessionID, Problem: strings.TrimPrefix(previous.Problem, unreadableReplyProblem),
				Backend: previous.Provider, AccountAlias: previous.AccountAlias}
		}
		generation = setAside(generation, runstate.MergeQueueStageReview, generation.Review.StartedAt, generation.Review.Problem, w.now())
	}
	generation, moved, err := w.ask(ctx, lease, key, entry, run, generation, reask)
	again := err == nil && !moved && generation.Review != nil && generation.Review.Unreadable
	return generation, moved, again, err
}

// candidateSpendsForConflict is what the cost line of a candidate's review says
// of conflicts. The first candidate of a change brought up to date after a
// conflict is reviewed because of that conflict, which its run's record says.
// Where an earlier candidate of the same approved head was already put to
// review, this one is reviewed again for something else — the target moved, the
// checks changed, or the change was admitted again — so it is not told apart.
func (w MergeQueueWorker) candidateSpendsForConflict(key runstate.MergeQueueKey, entry runstate.MergeQueueEntry, run runstate.State, generation runstate.MergeQueueGeneration) (runstate.SpendConflict, string, error) {
	conflict, handback := run.SpendsForConflict()
	if conflict != runstate.SpendConflictHandback {
		return conflict, handback, nil
	}
	entries, err := w.Queue.Entries(key)
	if err != nil {
		return "", "", fmt.Errorf("read the merge queue for the earlier reviews of entry %d's change: %w", entry.Order, err)
	}
	for _, other := range entries {
		if other.RunID != entry.RunID || other.Head() != entry.Head() || other.Order > entry.Order {
			continue
		}
		generations, err := w.Queue.Generations(key, other.EntryID)
		if err != nil {
			return "", "", fmt.Errorf("read the earlier candidates of merge queue entry %d: %w", other.Order, err)
		}
		for _, earlier := range generations {
			if (other.EntryID != entry.EntryID || earlier.Number < generation.Number) && reviewStarted(earlier) {
				return runstate.SpendConflictUnclear, handback, nil
			}
		}
	}
	return conflict, handback, nil
}

// reviewStarted reports a candidate put to review at least once, whatever came
// of it.
func reviewStarted(generation runstate.MergeQueueGeneration) bool {
	return generation.Review != nil || slices.ContainsFunc(generation.Interruptions, func(set runstate.MergeQueueInterruption) bool {
		return set.Stage == runstate.MergeQueueStageReview
	})
}

// ask makes one asking of the candidate's review, told what was wrong with the
// reply before it where reask is set.
func (w MergeQueueWorker) ask(ctx context.Context, lease *runstate.Lease, key runstate.MergeQueueKey, entry runstate.MergeQueueEntry, run runstate.State, generation runstate.MergeQueueGeneration, reask *review.Reask) (runstate.MergeQueueGeneration, bool, error) {
	p := w.Pipeline
	if err := w.paused(runstate.MergeQueueStageReview); err != nil {
		return generation, false, err
	}
	// A session about to restart onto a new build starts no review either: a
	// review it started would be cut off by the restart and asked for again, so
	// the pass ends here, waiting, and the session that comes back asks for it.
	if !queueCheckStagesOf(ctx).accepting() {
		return generation, false, mergeQueueWait{reason: "the watch session working this queue is about to restart onto a new build, so the candidate's review is asked for by the session that comes back"}
	}
	// A project whose reviewer enables fallback reviews the candidate on the
	// reviewer's own endpoint pair (mergequeuereviewrouting.go); any other project
	// asks the configured reviewer under the run's account, as it always did.
	pairing, routed, err := w.queueReviewPair(run, w.now())
	if err != nil {
		return generation, false, err
	}
	var endpoint runstate.RoutedEndpoint
	if routed {
		if endpoint, err = w.chooseQueueReviewEndpoint(ctx, lease, key, &generation, pairing); err != nil {
			return generation, false, err
		}
		err = w.reviewerReadyOn(ctx, entry, endpoint.Provider)
	} else {
		err = w.reviewerReady(ctx, entry, run)
	}
	if err != nil {
		return generation, false, err
	}
	request, err := w.candidateReviewRequest(ctx, key, entry, run, generation)
	if err != nil {
		return generation, false, err
	}

	conflict, conflictHandback, err := w.candidateSpendsForConflict(key, entry, run, generation)
	if err != nil {
		return generation, false, err
	}
	hold, err := w.holdStage(lease, key, generation, runstate.MergeQueueStageReview)
	if err != nil {
		return generation, false, err
	}
	defer hold.Close()
	queueMoving(ctx, w.now())
	generation.Review = &runstate.MergeQueueReviewEvidence{Binding: generation.Binding(), StartedAt: w.now()}
	if err := w.Queue.RecordGeneration(lease, key, generation); err != nil {
		return generation, false, fmt.Errorf("record that generation %d's review began: %w", generation.Number, err)
	}
	launched := launches{worker: w, lease: lease, key: key, generation: &generation, hold: hold, stage: runstate.MergeQueueStageReview, recording: &sync.Mutex{}}
	// The review is one line of the cost log, recorded under the first entry's
	// run; a candidate of several entries lists every entry's run on it with a
	// share of one over their number (spendshares.go in runstate).
	shares, err := generation.CallShares()
	if err != nil {
		return generation, false, fmt.Errorf("share what generation %d's review costs among its entries: %w", generation.Number, err)
	}
	account := p.accountFor(run.AccountAlias)
	// The model is chosen by kind of change, documents or code
	// (reviewermodel.go).
	reviewer, reviewModel := p.reviewerForChange(isDocumentReview(run))
	reviewBackend, billingAlias := p.reviewer().Backend, run.AccountAlias
	if routed {
		built, ok := p.ReviewerFor(endpoint)
		if !ok || built == nil {
			return generation, false, fmt.Errorf("this harness cannot start %s to review generation %d on", describeEndpoint(endpoint), generation.Number)
		}
		reviewer, reviewBackend, reviewModel, billingAlias = built, endpoint.Provider, requestedModel(endpoint), endpoint.AccountAlias
		account = p.accountFor(endpoint.AccountAlias)
	}
	// A reply recorded without a pair names no provider or account of its own:
	// it was made on the configured reviewer under the run's account, which is
	// where this asking is made too, so its session can be resumed here.
	if reask != nil && reask.Backend == "" && !routed {
		reask.Backend, reask.AccountAlias = reviewBackend, account.Alias
	}
	request.LastSequence = generation.LastSequence
	request.EventSink = w.Events
	request.Spend = spend.Attribution{
		ProductID:      p.Config.Product.ID,
		Agent:          p.Config.AgentNameForRole(domain.RoleReviewer),
		Phase:          runstate.SpendPhaseReview,
		AccountAlias:   billingAlias,
		ConfigRevision: run.ConfigRevision,
		Backend:        reviewBackend,
		RunID:          entry.RunID,
		WorkItemID:     entry.WorkItemID,
		Shares:         shares,
		Billing:        p.Config.AccountBilling(billingAlias),

		Conflict:         conflict,
		ConflictHandback: conflictHandback,
	}
	request.AccountAlias, request.AccountConfigDir = account.Alias, account.Directory
	// The shadow review, where the trial is on, starts beside the counting one
	// and is settled before anything is read from the generation again, since
	// both write their launches onto it (mergequeueshadow.go).
	shadow := w.beginShadowReview(ctx, launched, generation, reviewer, reviewModel, reviewBackend, account.Alias, request)
	var result review.Result
	var reviewErr error
	for {
		var gate *execution.LaunchGate
		if gate, err = launched.gate(""); err != nil {
			shadow.settle(false)
			return generation, false, err
		}
		request.LaunchGate, request.Reask = gate, reask
		// The budget is asked before each asking, for the account the review's
		// route chose, so a candidate is never reviewed on an account budgeted
		// at zero: a refused review is not asked for at all, and the adapter
		// asks again as the process starts.
		request.AskBudget = p.askBudget()
		if refused := execution.SpendRefused(p.spendPermission(account.Alias), account.Alias); refused != nil {
			if gate != nil && gate.Hold != nil {
				_ = gate.Hold.Close()
			}
			result, reviewErr = review.Result{RequestedModel: reviewModel}, runstate.StopError{Class: runstate.StopReviewAccount,
				Cause: fmt.Errorf("the reviewer was not started on account %q: %w", account.Alias, refused)}
			break
		}
		result, reviewErr = reviewer.Review(ctx, request)
		if gate != nil && gate.Hold != nil {
			// The gate closes its copy once the provider has started; one the
			// provider never started is closed here, and closing twice is harmless.
			_ = gate.Hold.Close()
		}
		// A second asking whose resume the provider refused got no reply from the
		// reviewer at all, so it is made once more in a fresh reviewer session with
		// the evidence given whole and the problem said after it, as a run's own
		// second asking is (review.ResumeRefusedError).
		var refused review.ResumeRefusedError
		if reask != nil && reask.FreshBecause == "" && errors.As(reviewErr, &refused) {
			fresh := *reask
			fresh.FreshBecause = refused.Error()
			reask = &fresh
			continue
		}
		break
	}
	if shadow != nil {
		generation.ShadowReview = shadow.settle(reviewErr == nil && result.Decision.Valid() && result.RequestedModel == reviewModel)
	}
	finished := w.now()
	if result.LastSequence > generation.LastSequence {
		generation.LastSequence = result.LastSequence
	}
	evidence := *generation.Review
	evidence.FinishedAt = &finished
	evidence.SessionID = result.SessionID
	evidence.Model = result.RequestedModel
	evidence.ResolvedModel = result.ResolvedModel
	evidence.Summary = boundedReviewSummary(result.Verdict.Summary)
	// Kept whole: a verdict is bounded as it is read, and a change sent back is
	// handed every finding of it (mergequeuefindings.go).
	evidence.Findings = durableFindings(result.Verdict.Findings)
	if result.Decision.Valid() {
		evidence.Decision = string(result.Decision)
	}
	// Only the review of a candidate of several entries can name the entries it
	// refuses, and the reviewer checked them against the candidate's list.
	if result.Decision == review.DecisionRepair {
		evidence.RefusedEntries = append([]string(nil), result.Verdict.Refuses...)
	}
	if routed {
		evidence.Provider, evidence.AccountAlias, evidence.Choice = endpoint.Provider, endpoint.AccountAlias, generation.ReviewRouting.Selected
	}
	refusedOn, refusedModel := "", ""
	if routed {
		refusedOn, refusedModel = endpoint.AccountAlias, requestedModel(endpoint)
	}
	refusal := w.refusedReview(entry, result, reviewErr, reviewBackend, refusedOn, refusedModel)
	unreadable, isUnreadable := unsettledReply(reviewErr)
	if refusal != "" || isUnreadable || reviewErr != nil || result.RequestedModel != reviewModel {
		evidence.RefusedEntries = nil
	}
	switch {
	case refusal != "":
		evidence.Decision = ""
		evidence.Problem = boundedEvidence("the provider made no review: " + refusal)
	case isUnreadable:
		// The reviewer answered, and nothing in the answer settles a verdict. It
		// is recorded as that, so the reviewer is asked again told what was wrong
		// and the replies are counted (review), rather than ending the pass.
		evidence.Decision = ""
		evidence.Problem = boundedEvidence(unreadableReplyProblem + unreadable)
		evidence.Unreadable = true
	case reviewErr != nil:
		evidence.Decision = ""
		evidence.Problem = boundedEvidence("the review failed: " + reviewErr.Error())
	case result.RequestedModel != reviewModel:
		// The reviewer reports the selector it ran with, and a verdict from a
		// reviewer other than the configured one is no verdict, as it is for a
		// run.
		evidence.Decision = ""
		evidence.Problem = boundedEvidence(fmt.Sprintf("the reviewer ran with model %q, and the configured reviewer model is %q", result.RequestedModel, reviewModel))
	}
	generation.Review = &evidence
	if err := w.Queue.RecordGeneration(lease, key, generation); err != nil {
		return generation, false, fmt.Errorf("record generation %d's review: %w", generation.Number, err)
	}
	if refusal != "" {
		reason := fmt.Sprintf("the provider made no review of generation %d: %s; it is asked again on a later pass", generation.Number, refusal)
		if _, limited := refusedReviewForUsageLimit(result.UsageLimit, reviewErr); limited && routed {
			// A review refused for its usage limit moves to the alternate once, when
			// the alternate can serve. The refused attempt is on the record above and
			// is set aside by the pass that asks again, on the alternate.
			said := fmt.Sprintf("the review of generation %d on %s was refused for its usage limit", generation.Number, describeEndpoint(endpoint))
			moved, why, moveErr := w.moveQueueReview(ctx, lease, key, &generation, pairing, runstate.SwitchUsageLimit, said)
			if moveErr != nil {
				return generation, false, moveErr
			}
			if moved {
				reason = fmt.Sprintf("the provider made no review of generation %d on %s; it moved to %s and is asked again on a later pass", generation.Number, describeEndpoint(endpoint), describeEndpoint(*pairing.Alternate))
			} else {
				reason += "; it stays on " + describeEndpoint(endpoint) + " because " + why
				if recordErr := w.waitedQueueReview(lease, key, &generation, reason); recordErr != nil {
					return generation, false, recordErr
				}
			}
		}
		return generation, false, mergeQueueWait{reason: reason}
	}
	if isUnreadable {
		// The provider answered, so it is serving; the caller asks again or hands
		// the entry back.
		if err := p.noticeProviderServedBy(reviewBackend); err != nil {
			return generation, false, err
		}
		if err := p.noticeReadingGuardServed(reviewBackend); err != nil {
			return generation, false, err
		}
		return generation, false, nil
	}
	if reviewErr != nil {
		return generation, false, fmt.Errorf("the review of generation %d did not finish: %w", generation.Number, reviewErr)
	}
	if err := p.noticeProviderServedBy(reviewBackend); err != nil {
		return generation, false, err
	}
	if err := p.noticeReadingGuardServed(reviewBackend); err != nil {
		return generation, false, err
	}
	return w.moved(ctx, lease, key, generation)
}

// refusedReview names a review the provider never made — refused for
// capacity, overloaded, not logged in or unreachable, or killed by something
// that judged nothing — and records what a run's review records of the same
// refusal. It is empty for a review the provider answered.
func (w MergeQueueWorker) refusedReview(entry runstate.MergeQueueEntry, result review.Result, reviewErr error, provider domain.Backend, account, model string) string {
	p := w.Pipeline
	what := fmt.Sprintf("the merge queue review of %s for run %s", entry.WorkItemID, entry.RunID)
	if paused := budget.PausedBy(reviewErr); paused != nil {
		return paused.Error()
	}
	if limit, refused := refusedReviewForUsageLimit(result.UsageLimit, reviewErr); refused {
		_ = recordUsageLimitOn(w.UsageLimits, p.Config.Product.ID, p.clock().Now(), what, &limit, account, model)
		return "the provider's usage limit was reached"
	}
	if _, refused := refusedReviewForServerOverload(result.ServerOverload, reviewErr); refused {
		return "the provider's servers were overloaded"
	}
	if outage := result.ProviderOutage; outage != nil && reviewErr != nil {
		_ = p.noticeProviderOutage(outage.Cause, outage.Channel, outage.Detail, what, "")
		return fmt.Sprintf("the provider is not answering (%s)", outage.Cause)
	}
	if transient := result.TransientFailure; transient != nil && reviewErr != nil {
		return "the provider's invocation died before it judged anything"
	}
	// A reviewer the adapter did not start because its guard was not in force
	// holds reviews on that provider once for the product (readingguard.go).
	if found, on, refused := p.readingGuardRefused(reviewErr, provider); refused {
		_ = p.noticeReadingGuardOff(on, found, what)
		return fmt.Sprintf("the installed %s CLI would not run the guard in front of the reviewer's tools", on)
	}
	return ""
}

// candidateReviewContext is what the harness knows about the candidate, and
// the item as it was approved.
func candidateReviewContext(entry runstate.MergeQueueEntry, generation runstate.MergeQueueGeneration, title, description, design, acceptance string) string {
	lines := []string{
		fmt.Sprintf("# Merge queue candidate for %s: %s", entry.WorkItemID, title),
		"",
		candidateAdmittedSays(entry, generation),
		"",
		"The earlier approval was of the head on the base it was written against. It does not answer for this candidate: the target has other work in it now, and what you are asked is whether the change, combined with that work, still does what the item asks and breaks nothing. The configured checks have already run on this candidate, and their results are below.",
	}
	if ahead := generation.BuiltAhead; ahead != nil {
		lines = append(lines, "",
			fmt.Sprintf("This candidate was built ahead: its base `%s` is the candidate of the change before it in the queue, which has not landed yet, so the target is at `%s` for now. It lands only if the target becomes exactly `%s`; otherwise this review is set aside and the change is built and reviewed again.",
				ahead.Candidate, ahead.OnTarget, ahead.Candidate))
	}
	lines = append(lines,
		"",
		"## Description",
		"",
		strings.TrimSpace(description),
	)
	if strings.TrimSpace(design) != "" {
		lines = append(lines, "", "## Design guidance", "", strings.TrimSpace(design))
	}
	if strings.TrimSpace(acceptance) != "" {
		lines = append(lines, "", "## Acceptance criteria", "", strings.TrimSpace(acceptance))
	}
	return strings.Join(lines, "\n") + "\n\n"
}

// candidateCheckResults is the generation's checks as the reviewer is shown
// them. Only the outcome is kept on the generation, so the output is not.
func candidateCheckResults(generation runstate.MergeQueueGeneration) []checks.Result {
	if generation.CheckRun == nil {
		return nil
	}
	results := make([]checks.Result, 0, len(generation.CheckRun.Results))
	for _, result := range generation.CheckRun.Results {
		results = append(results, checks.Result{
			Command:     result.Command,
			Passed:      result.Passed,
			CouldNotRun: result.CouldNotRun,
			Process:     execution.ProcessResult{ExitCode: result.ExitCode, Status: execution.ProcessStatus(result.Status)},
		})
	}
	return results
}

// boundedEvidence cuts free text to what a generation's evidence carries.
func boundedEvidence(text string) string {
	const bound = 4 << 10
	if len(text) <= bound {
		return text
	}
	cut := bound
	for cut > 0 && (text[cut]&0xC0) == 0x80 {
		cut--
	}
	return text[:cut]
}

// addedRaceCheck is the race check this candidate's run adds to the project's
// declared list, among the checks still to run, and empty where it adds none:
// the project declares a list, and the configured race check is on the
// candidate's list without being on the declared one (mergequeuedeclared.go).
func (w MergeQueueWorker) addedRaceCheck(generation runstate.MergeQueueGeneration, remaining []string) string {
	race := w.Pipeline.Config.MergeQueueRaceCheck
	declared := generation.Checks.Declared
	if race == "" || declared == nil || slices.Contains(declared.Commands, race) || !slices.Contains(remaining, race) {
		return ""
	}
	return race
}

// raceNarrowing is the Go packages the candidate's change touches, which the
// race check the queue adds is told in place of the whole module. It names no
// importers, as a run's checks before review do (Narrowing.WithImporters):
// the queue's own checks of the candidate already run the whole module. Where the
// paths cannot be listed the check is told the whole module, which is slower
// and never narrower than the change.
func (w MergeQueueWorker) raceNarrowing(ctx context.Context, generation runstate.MergeQueueGeneration) (checks.Narrowing, error) {
	changed, err := w.Candidates.CandidatePaths(ctx, generation.TargetBase, generation.Candidate)
	if err != nil {
		return checks.Narrowing{Whole: true, Reason: "the paths the candidate changes could not be listed"}, nil
	}
	return checks.NarrowGoPackages(generation.Checkout, changed), nil
}

// allPassedOver reports that every command has a result, and every one ran and
// passed.
func allPassedOver(results []checks.Result, commands []string) bool {
	if len(results) != len(commands) {
		return false
	}
	for _, result := range results {
		if !result.Passed || result.CouldNotRun != "" {
			return false
		}
	}
	return true
}
