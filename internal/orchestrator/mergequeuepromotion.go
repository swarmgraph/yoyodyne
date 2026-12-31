package orchestrator

// The merge queue's promotion: the "Harness-run queue" section of
// docs/designs/merge-queue-design.md, section 7.5, "Landing", and section 9,
// "Failure, withdrawal, recovery and switching off". The worker (mergequeueworker.go)
// leaves a generation whose checks and independent review are bound to one
// candidate; this lands exactly that candidate, or lands nothing.
//
// A promotion holds the queue's worker lease for the whole call, so it is the
// one process landing, verifying, or recording anything for the queue. It
// takes the target's promotion lease only around a mutation of the target —
// moving the local target, asking the forge to merge, and fast-forwarding the
// local target onto what the forge landed — and under it reads everything
// again: the operator's pause, the directives and dependencies of the item,
// the integration approval policy, how the target lands, the generation's
// gate, and where the target stands. Publishing the candidate and opening its
// pull request touch no target and happen outside it; so does every wait on
// the forge, and nothing here runs a check or asks a provider anything.
//
// Every mutation is written down, with the commit it is pinned to and a key
// that names it, before it is requested, and settled once its result is known
// (runstate's mergequeuelanding.go). A call that finds a mutation an earlier
// process requested and never settled observes the target, the candidate
// branch, and the forge before anything else, and settles it from what it
// finds. What observation cannot establish is left standing and reported: it
// is never requested again on a guess. A landing that is confirmed completes
// the entry, the run, and the work item, each recorded as it is made, so a
// call that finds the completion partial makes only what is missing and
// nothing that came before it — no development, check, review, or merge — is
// done twice.
//
// The target moving off the generation's base is drift: the attempt is set
// aside, the generation invalidated, and the entry is verified again from
// nothing on the new target by the worker. Nothing about the run is charged
// for it. A push that ends before the remote answers is left for the next call
// to observe and ask for again, and a push the remote refuses hands that one
// entry back so the entries behind it go on. A merge the forge stopped
// holding, and a remote target that moved after the local one was moved, are
// retained as they are and reported. Withdrawing a queued merge and deciding what a failed candidate
// costs are mergequeuerecovery.go's, and moving an entry between modes is
// mergequeuetransfer.go's. The merge queue's driver (mergequeuedriver.go)
// calls it once the worker has verified an entry.

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/protectedpath"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/queuemode"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// MergeQueueLander is the part of the worktree manager a promotion moves and
// reads the target and the candidate branch with. It is satisfied by
// *gitworktree.Manager.
type MergeQueueLander interface {
	TargetCommit(ctx context.Context, branch string) (string, error)
	TargetHolds(ctx context.Context, branch, commit string) (bool, error)
	// CommitCarries is TargetHolds asked of a commit: the remote target's tip a
	// catch-up fetched but could not move the local branch onto
	// (mergequeuestopped.go).
	CommitCarries(ctx context.Context, tip, commit string) (bool, error)
	// MergeTree merges head onto base in memory; a conflict is a
	// *gitworktree.QueueCandidateConflict (mergequeueconflicts.go).
	MergeTree(ctx context.Context, base, head string) (string, error)
	ValidateReady(ctx context.Context) error
	PromoteQueueCandidate(ctx context.Context, branch, base, candidate string) error
	QueueCandidateBranchCommit(ctx context.Context, branch string) (string, bool, error)
	PublishQueueCandidate(ctx context.Context, branch, candidate, expected string) error
	VerifyRemoteTarget(ctx context.Context, integration gitworktree.Integration) error
	ConfirmRemoteTarget(ctx context.Context, integration gitworktree.Integration, mergeCommit string) (string, error)
	CatchUpTarget(ctx context.Context, targetBranch string) (gitworktree.Catchup, error)
	CandidatePaths(ctx context.Context, base, candidate string) ([]string, error)
	// CheckMergeCommit compares a landed merge with the candidate it merged
	// (mergequeueconfirm.go).
	CheckMergeCommit(ctx context.Context, mergeCommit, recordedBase, candidate string) (gitworktree.MergeCheck, error)
	// CommitTree answers a commit's tree: what a candidate whose review is an
	// earlier approval of identical files is compared by before it lands
	// (mergequeueidentical.go).
	CommitTree(ctx context.Context, commit string) (string, error)
}

// MergeQueueLandingRecords is the queue's durable half a promotion works
// from. It is satisfied by *runstate.MergeQueueStore.
type MergeQueueLandingRecords interface {
	Entries(key runstate.MergeQueueKey) ([]runstate.MergeQueueEntry, error)
	LeaseWorker(ctx context.Context, key runstate.MergeQueueKey) (*runstate.Lease, bool, error)
	Generations(key runstate.MergeQueueKey, entryID string) ([]runstate.MergeQueueGeneration, error)
	RecordGeneration(worker *runstate.Lease, key runstate.MergeQueueKey, generation runstate.MergeQueueGeneration) error
	Landing(key runstate.MergeQueueKey, entryID string) (runstate.MergeQueueLanding, bool, error)
	RecordLanding(worker *runstate.Lease, key runstate.MergeQueueKey, landing runstate.MergeQueueLanding) error
	Transfer(ctx context.Context, key runstate.MergeQueueKey, entryID string, mode runstate.MergeQueueMode, evidence runstate.MergeQueueModeEvidence, at time.Time) (runstate.MergeQueueEntry, bool, error)
	// Admit admits a run's approved change; for a run whose earlier entry left
	// the queue without landing it is the change's next entry, behind
	// everything waiting (ReadmitSetAside).
	Admit(ctx context.Context, admission runstate.MergeQueueAdmission) (runstate.MergeQueueEntry, bool, error)
}

// MergeQueueCompletion records a confirmed landing outside the queue: on the
// run the change was made by, and on its work item. Each is asked only until
// the landing record says it was made, and each must make its record once
// however often it is asked, because a process can die after making it and
// before that is written down.
type MergeQueueCompletion interface {
	// review is the candidate's approving review, given only for an entry with
	// a resolved head, whose run has no approval of its own until then.
	RecordRun(ctx context.Context, entry runstate.MergeQueueEntry, completion runstate.MergeQueueCompletion, review *runstate.MergeQueueReviewEvidence) error
	RecordWorkItem(ctx context.Context, entry runstate.MergeQueueEntry, completion runstate.MergeQueueCompletion) error
}

// MergeQueuePromoter lands the first unfinished entry of one queue.
type MergeQueuePromoter struct {
	// Pipeline supplies what a run's promotion reads and holds: the run store
	// and its promotion lease, the operator's pause, the directives, the
	// tracker, the configuration's approval policies, the forge, and the
	// clock.
	Pipeline *Pipeline
	Queue    MergeQueueLandingRecords
	Lander   MergeQueueLander
	// Forge is asked again, before an entry admitted to the forge's own queue
	// is handed to it, whether that queue still enforces the whole gate; nil
	// hands nothing to it.
	Forge   publish.QueueCapabilityReader
	Harness queuemode.Harness
	// Completion records a landing on the run and the work item.
	Completion MergeQueueCompletion
	// Withdrawer takes back a merge the forge holds queued, before the change
	// is handed to repair (mergequeuerecovery.go); nil withdraws nothing, and
	// a queued merge then stays armed and refuses its hand-back.
	Withdrawer MergeQueueWithdrawer
	// Repair hands a defective candidate's run back to its own repair loop;
	// nil records the decision and leaves the hand-back for a later call.
	Repair MergeQueueRepair
	// Retire closes the landed run's own pull request and deletes the
	// branches the landing left on the remote (mergequeueretire.go); nil
	// leaves them.
	Retire MergeQueueRetirement
	// Checks reads the checks of a candidate whose merge the forge holds. A
	// check that ended without judging the change is run again once, recorded
	// in Reruns (mergequeuecheckrerun.go; nil Reruns runs none again), and a
	// failure only in tests the change does not touch has GitHub's failing job
	// run once more (forgererun.go). Nil reads none: the merge waits until the
	// forge makes or drops it, or triage.stuck_merge_age passes.
	Checks MergeQueueForgeChecks
	Reruns MergeQueueCheckReruns
	// Asker asks GitHub to run a required check again where it has not
	// started one on a merge it holds (mergequeuecheckstart.go); nil asks for
	// nothing, and the merge waits out triage.stuck_merge_age as before.
	Asker MergeQueueChecksAsker
	// WorkItemBound is how long recording a landing on its work item may take
	// before the queue goes on without it; zero is mergeQueueWorkItemBound.
	WorkItemBound time.Duration
	// Waits reads GitHub's account of what a merge it holds is waiting on, and
	// Readings keeps the latest reading per entry (mergequeueforgewait.go). Nil
	// either reads nothing, and a held merge's wait is counted from when the
	// merge was asked for, as it was before.
	Waits    MergeQueueMergeWaits
	Readings MergeQueueForgeReadings
	// Drops reads why GitHub's own merge queue removed a candidate's pull
	// request: the checks it ran on the merge commit it built. A candidate
	// dropped that way only for tests the change does not touch has its merge
	// queued once more (forgererun.go). Nil reads nothing, and a dropped merge
	// is withdrawn as before.
	Drops ReconcileDrops
	// GitHubWaits keeps the queue's wait for GitHub where a step of a pass could
	// not reach it (mergequeuegithubwait.go). Nil keeps none: such a pass still
	// ends waiting rather than stopping, and each wait counts from its first try.
	GitHubWaits MergeQueueGitHubWaits
	// Mergeable reads whether GitHub would merge a candidate's pull request
	// now, under the promotion lease and just before the merge is asked for
	// (mergeReadiness). Nil reads nothing, and GitHub's answer to the merge
	// itself decides.
	Mergeable MergeQueueMergeStates
	// Drafts keeps a candidate's pull request a draft until the harness marks
	// it ready in the step that merges it (mergequeuedrafts.go). Nil opens
	// candidates ready for review, as before drafts were kept.
	Drafts MergeQueueCandidateDrafts
	// ReadySettle is how long apart GitHub is asked again whether it would
	// merge a candidate just marked ready; zero is mergeQueueReadySettle.
	ReadySettle time.Duration
}

// MergeQueueMergeStates reads the forge's own merge state for a pull request,
// in its vocabulary (CLEAN, BLOCKED, BEHIND and the rest). It is satisfied by
// publish.GitHub.
type MergeQueueMergeStates interface {
	MergeState(ctx context.Context, number int) (string, error)
}

// MergeQueueForgeChecks is the forge access a promotion reads a held merge's
// checks with: the pull request's checks, the log of a failing job, and a
// further run of one. It is satisfied by publish.GitHub.
type MergeQueueForgeChecks interface {
	Checks(ctx context.Context, number int, base string) (publish.CheckReading, error)
	ForgeJobLogTail
	ForgeRerunner
}

// MergeQueuePromotion is what one call to Promote found and did. At most one
// of Refusal, Waiting, and Unresolved is set, and none of them is a failure:
// each is a reason nothing more was done this call.
type MergeQueuePromotion struct {
	// Entry is the entry worked, and zero when the queue has none unfinished.
	Entry runstate.MergeQueueEntry
	// Attempt is the entry's newest promotion attempt as the call left it.
	Attempt runstate.MergeQueuePromotionAttempt
	// Landed is the attempt's landing confirmed, by this call or an earlier one.
	Landed bool
	// Completed is every part of the entry's completion recorded.
	Completed bool
	// Drift is the target having moved off the generation's base. The worker
	// verifies the entry again on the new target; nothing is charged for it.
	Drift bool
	// Refusal is why nothing was mutated: evidence that is missing or not the
	// candidate's, a pause, a directive, a dependency, or a policy.
	Refusal string
	// Waiting is a landing the forge holds and has not made yet.
	Waiting string
	// Unresolved is a mutation whose outcome is retained as it stands, because
	// observation did not establish it or it is for later work to settle.
	Unresolved string
	// UnresolvedBy is the error the forge answered with, set beside Unresolved
	// where one is why, so what its type establishes is kept until the pass
	// records it (stopPersonOnly).
	UnresolvedBy error
	// Withdrawn is nothing the queue asked for able to land the change any
	// more: no merge was asked for, or the forge confirmed it withdrawn.
	Withdrawn bool
	// Untidied is what could not be tidied on the forge after a landing: the
	// run's own pull request or a branch left open. It holds nothing up.
	Untidied string
	// Unrecorded is a landing confirmed whose recording on its work item did
	// not finish within mergeQueueWorkItemBound or failed. It holds nothing
	// up: Promote goes on to the entry behind it, and the next call tries the
	// work item again (recordCompletion).
	Unrecorded string
	// Unreported is a difference found between the landed merge and the candidate
	// that was checked, or a check that could not be made, whose report could not
	// be kept. It holds nothing up: the merge has landed.
	Unreported string
	// ForgeHeldSince is when the forge took the merge it holds queued, set
	// beside Waiting on such a merge, or, where NotMergeable is set, when the
	// attempt opened the pull request of a candidate GitHub would not yet merge
	// directly; Dropped is a merge the forge stopped holding without making,
	// set beside Unresolved. Both are what the driver withdraws an entry for.
	ForgeHeldSince *time.Time
	Dropped        bool
	// NotMergeable is set beside Waiting where no merge was asked for because
	// GitHub would not merge the candidate's pull request yet, or could not be
	// read to say (mergeReadiness).
	// The limits a held merge has apply to it the same way: its checks are read
	// (readHeldChecks), and it is withdrawn once it has waited past
	// triage.stuck_merge_age.
	NotMergeable bool
	// CheckFailed is a check that judged the candidate and failed, on its pull
	// request or on the merge commit GitHub's own queue removed it for, whatever
	// the merge is withdrawn for: a drop, a wait past the limit, or a check beside
	// it that never judged the change. The driver withdraws such a merge for the
	// development manager (WithdrawFailedChecks).
	CheckFailed bool
	// Unjudged is set beside Waiting where a check on the candidate's pull
	// request ended without judging the change a second time, or could not be
	// run again, and nothing else is still running there: the forge will never
	// make the merge, and the driver withdraws it at once with this reason
	// rather than waiting out the stuck-merge limit.
	Unjudged string
	// NeverStarted is set beside Waiting where GitHub has still not started a
	// required check after the harness asked it to run the check again
	// (mergequeuecheckstart.go). The driver withdraws such a merge once
	// triage.stuck_merge_age has passed again since the request, as a failure
	// outside the change.
	NeverStarted string
	// RequiredFailed is set beside Waiting where GitHub reports a check its
	// branch rules require ended in failure on the candidate's pull request and
	// no required check is still running: GitHub will never make the merge, and
	// the driver withdraws it at once naming the check (mergequeueforgewait.go).
	RequiredFailed string
	// ForgeSays is the latest reading of what GitHub said the held merge was
	// waiting on, or that it could not be asked, with its time; set beside
	// Waiting where the promoter reads it.
	ForgeSays string
	// ChecksFailed is a held merge whose checks on GitHub failed and will not
	// be run again: why, naming the failing tests and whether the change
	// touched them. The driver withdraws the entry for it at once, rather than
	// waiting out triage.stuck_merge_age on a merge that cannot happen.
	ChecksFailed string
	// Uncovered is set beside Refusal where the refusal is the candidate's own
	// checks not covering the whole check its run left to them
	// (mergequeuewhole.go). Verifying the candidate again does not change that,
	// so the driver stops its pass on it rather than going round.
	Uncovered bool
	// HandedBack is the entry's turn in the queue ended by this call, with its
	// change given back to its run: a push the remote refused, or a person
	// handing it back (HandBack). The driver goes on to the next entry.
	HandedBack *runstate.MergeQueueHandback
	// PassedOver is the development manager's record that the queue goes past
	// the entry, where the entry's record says so (ReleaseHead).
	PassedOver *runstate.MergeQueuePassedOver
	// GitHubWait is set beside Waiting where a step could not reach GitHub, or
	// the queue's wait for it has its next try still to come
	// (mergequeuegithubwait.go). Nothing is handed back or refused for it.
	GitHubWait *runstate.MergeQueueGitHubWait
}

func (o MergeQueuePromotion) stopped() bool {
	return o.Drift || o.Refusal != "" || o.Waiting != "" || o.Unresolved != "" || o.HandedBack != nil || o.ChecksFailed != ""
}

// Promote lands the first entry of the queue the queue has not finished with,
// or takes up where an earlier call stopped with it. It refuses with
// ErrMergeQueueWorkerBusy while another process works the queue. An error is a
// failure to promote — a record that would not save, a target or forge that
// would not answer — and leaves what was recorded for the next call to
// observe; a mutation it had begun is never asked for again until that
// observation settles it.
func (p MergeQueuePromoter) Promote(ctx context.Context, key runstate.MergeQueueKey) (MergeQueuePromotion, error) {
	if err := p.validate(); err != nil {
		return MergeQueuePromotion{}, err
	}
	worker, held, err := p.Queue.LeaseWorker(ctx, key)
	if err != nil {
		return MergeQueuePromotion{}, err
	}
	if !held {
		return MergeQueuePromotion{}, ErrMergeQueueWorkerBusy
	}
	defer func() { _ = worker.Release() }()

	// An entry a landed candidate carried is recorded as landed with it before
	// anything is chosen, so it is never chosen to be landed again
	// (mergequeuelandedwith.go).
	entries, err := p.Queue.Entries(key)
	if err != nil {
		return MergeQueuePromotion{}, err
	}
	if err := p.endLandedTurns(worker, key, entries); err != nil {
		return MergeQueuePromotion{}, err
	}

	// An entry that landed and whose work item could not be recorded in time
	// is passed over for the rest of this call, so a slow or failing tracker
	// never holds the entries behind it; the next call tries it again first.
	passedOver := map[string]bool{}
	var unrecorded []string
	for {
		entry, landing, found, err := p.next(ctx, key, passedOver)
		if err != nil || !found {
			return MergeQueuePromotion{Unrecorded: strings.Join(unrecorded, "; ")}, err
		}
		q := &queuePromotion{p: p, worker: worker, key: key, entry: entry, landing: landing}
		q.outcome.Entry = entry
		waiting, err := q.waitingOnGitHub(ctx)
		if err == nil && !waiting {
			err = q.settleAutoMerge(q.settleGitHub(ctx, q.promote(ctx)))
		}
		if attempt, ok := q.landing.Current(); ok {
			q.outcome.Attempt = attempt
			q.outcome.Landed = attempt.Landed != nil
		}
		q.outcome.Completed = q.landing.Completion != nil && q.landing.Completion.Whole()
		if err == nil && q.outcome.Landed && !q.outcome.Completed && q.outcome.Unrecorded != "" {
			unrecorded = append(unrecorded, q.outcome.Unrecorded)
			passedOver[entry.EntryID] = true
			continue
		}
		if q.outcome.Unrecorded != "" {
			unrecorded = append(unrecorded, q.outcome.Unrecorded)
		}
		q.outcome.Unrecorded = strings.Join(unrecorded, "; ")
		return q.outcome, err
	}
}

// mergeQueueWorkItemBound is how long recording a landing on its work item may
// take before the queue goes on without it. The tracker can take minutes to
// answer when its store is large, and the entries behind a landed change wait
// on nothing the work item says, so the queue does not wait on it either.
const mergeQueueWorkItemBound = time.Minute

// MergeQueueWaiting is the worker's Waiting for a queue a promoter lands: an
// entry waits to be verified until a promotion of it is under way or its
// landing or its handback is recorded. An attempt the promoter set aside is no
// longer under way, so the entry waits again, except one whose merge was
// withdrawn: that entry waits for its recovery to be decided instead. A record
// that cannot be read is taken as waiting, because verifying an entry moves
// nothing.
func MergeQueueWaiting(records MergeQueueLandingRecords) func(runstate.MergeQueueEntry) bool {
	return func(entry runstate.MergeQueueEntry) bool {
		landing, found, err := records.Landing(entry.Key(), entry.EntryID)
		if err != nil || !found {
			return true
		}
		attempt, attempted := landing.Current()
		return landing.Waiting() && (!attempted || (attempt.SetAside != nil && !attempt.Withdrawn()))
	}
}

func (p MergeQueuePromoter) validate() error {
	var problems []error
	switch {
	case p.Pipeline == nil:
		problems = append(problems, errors.New("the merge queue promoter needs the pipeline whose leases, holds, and policies it promotes under"))
	case p.Pipeline.Store == nil || p.Pipeline.Tracker == nil || p.Pipeline.Holds == nil || p.Pipeline.Directives == nil:
		problems = append(problems, errors.New("the merge queue promoter needs a run store, a tracker, the operator's pause on harness activity, and the directives"))
	}
	if p.Queue == nil || p.Lander == nil || p.Completion == nil {
		problems = append(problems, errors.New("the merge queue promoter needs the queue's records, a way to move the target, and somewhere to record completion"))
	}
	return errors.Join(problems...)
}

// next is the entry the queue lands next: among the entries whose completion
// is not whole and that were not handed back, the one the queue's order puts
// first (mergequeueorder.go), with its landing record. It is the entry the
// worker verifies, chosen the same way, so what the worker verified is what is
// landed. An entry with nothing under way whose candidate waits on its target
// being made to pass a check (runstate's WaitsOnTarget) is passed over, as the
// worker passes it over, so it holds back none of the entries behind it. An
// entry in passedOver is left out, as the callers that pass over an entry they
// could not finish with ask.
func (p MergeQueuePromoter) next(ctx context.Context, key runstate.MergeQueueKey, passedOver map[string]bool) (runstate.MergeQueueEntry, runstate.MergeQueueLanding, bool, error) {
	entries, err := p.Queue.Entries(key)
	if err != nil {
		return runstate.MergeQueueEntry{}, runstate.MergeQueueLanding{}, false, err
	}
	var waiting []runstate.MergeQueueEntry
	landings := map[string]runstate.MergeQueueLanding{}
	started := map[string]bool{}
	var unfinished []runstate.MergeQueueEntry
	unlanded := map[string]bool{}
	for _, entry := range runstate.MergeQueueWorkOrder(entries) {
		if passedOver[entry.EntryID] {
			continue
		}
		landing, found, err := p.Queue.Landing(key, entry.EntryID)
		if err != nil {
			return entry, runstate.MergeQueueLanding{}, false, err
		}
		if !found {
			landing = runstate.NewMergeQueueLanding(entry)
		}
		if landing.Handback != nil || landing.LandedWith != nil || landing.PassedOver != nil || (landing.Completion != nil && landing.Completion.Whole()) {
			continue
		}
		landings[entry.EntryID] = landing
		unlanded[entry.EntryID] = true
		unfinished = append(unfinished, entry)
	}
	onTarget := targetOnce(ctx, p.Lander.TargetCommit, key.TargetBranch)
	for _, entry := range unfinished {
		landing := landings[entry.EntryID]
		generations, generationsErr := p.Queue.Generations(key, entry.EntryID)
		if attempt, attempted := landing.Current(); !attempted || attempt.SetAside != nil {
			// A candidate record that cannot be read steps nothing aside: it is
			// evidence that says nothing either way, which Recover reads it as.
			if count := len(generations); generationsErr == nil && count > 0 && generations[count-1].WaitsOnTarget() {
				continue
			}
		}
		// A promotion already under way is as little stopped for a later entry
		// as a check already running.
		attempt, attempted := landing.Current()
		started[entry.EntryID] = attempted && attempt.SetAside == nil
		if generationsErr == nil && !started[entry.EntryID] {
			started[entry.EntryID] = entryInProgress(generations, unlanded, onTarget)
		}
		waiting = append(waiting, entry)
	}
	if len(waiting) == 0 {
		return runstate.MergeQueueEntry{}, runstate.MergeQueueLanding{}, false, nil
	}
	order := queueOrder{pipeline: p.Pipeline, paths: p.Lander.CandidatePaths, now: p.Pipeline.clock().Now().UTC(), lastLandedDocument: lastLandingWasDocument(p.Queue, key, ""), records: p.Queue}
	choice, chosen := order.choose(ctx, waiting, started)
	queueChose(ctx, choice)
	if !chosen {
		return runstate.MergeQueueEntry{}, runstate.MergeQueueLanding{}, false, nil
	}
	entry := choice.Entry
	return entry, landings[entry.EntryID], true, nil
}

// queuePromotion is one call's work on one entry.
type queuePromotion struct {
	p       MergeQueuePromoter
	worker  *runstate.Lease
	key     runstate.MergeQueueKey
	entry   runstate.MergeQueueEntry
	landing runstate.MergeQueueLanding
	outcome MergeQueuePromotion
	// gitHubWait is the queue's wait for GitHub on this entry as this call
	// read or wrote it, and nil where there is none.
	gitHubWait *runstate.MergeQueueGitHubWait
	// notMergeable is GitHub found not ready to merge the candidate's pull
	// request under the promotion lease (mergeReadiness): its checks and what
	// it is waiting on are read once the lease is given back (awaitMergeable).
	notMergeable bool
	// personMerge is a merge of the candidate's pull request that a person
	// made rather than the harness, found this call, which the landing then
	// records as theirs (mergequeuedrafts.go).
	personMerge *publish.DraftState
}

func (q *queuePromotion) now() time.Time {
	return q.p.Pipeline.clock().Now().UTC()
}

// save writes the landing record whole. Nothing is requested on the strength
// of a write that did not save: an error here returns before the request.
func (q *queuePromotion) save() error {
	if err := q.p.Queue.RecordLanding(q.worker, q.key, q.landing); err != nil {
		return fmt.Errorf("record the landing of merge queue entry %d: %w", q.entry.Order, err)
	}
	return nil
}

func (q *queuePromotion) attempt() *runstate.MergeQueuePromotionAttempt {
	if len(q.landing.Attempts) == 0 {
		return nil
	}
	return &q.landing.Attempts[len(q.landing.Attempts)-1]
}

// maxMergeQueueBegins bounds the attempts one call intends: the first, and one
// more where the newest was set aside because an earlier process stopped
// before it asked for anything.
const maxMergeQueueBegins = 2

func (q *queuePromotion) promote(ctx context.Context) error {
	begun := 0
	for {
		attempt := q.attempt()
		if attempt != nil && attempt.Withdrawal != nil && attempt.Withdrawal.Settled == nil {
			// A withdrawal that was asked for is finished before anything else:
			// the merge it takes back is what decides whether the attempt lands.
			if err := q.withdrawQueued(ctx); err != nil || q.outcome.stopped() || q.outcome.Withdrawn {
				return err
			}
			continue
		}
		if attempt != nil && attempt.Withdrawn() {
			q.outcome.Refusal = fmt.Sprintf("the merge of promotion attempt %d was withdrawn (%s), and nothing is asked for again until the entry's recovery is decided",
				attempt.Number, attempt.Withdrawal.Reason)
			return nil
		}
		if attempt == nil || attempt.SetAside != nil {
			if begun == maxMergeQueueBegins {
				return nil
			}
			begun++
			if err := q.begin(ctx); err != nil || q.outcome.stopped() {
				return err
			}
			continue
		}
		var err error
		if record, unsettled := attempt.Unsettled(); unsettled {
			err = q.observe(ctx, record)
		} else if attempt.Landed != nil {
			return q.recordCompletion(ctx)
		} else {
			err = q.proceed(ctx)
		}
		if err != nil || q.outcome.stopped() {
			return err
		}
	}
}

// begin intends a new attempt: the candidate it lands, the base it lands on,
// and how. Nothing is requested here; the attempt is written down first.
func (q *queuePromotion) begin(ctx context.Context) error {
	target, err := q.p.Lander.TargetCommit(ctx, q.key.TargetBranch)
	if err != nil {
		return fmt.Errorf("read where %s stands: %w", q.key.TargetBranch, err)
	}
	attempt := runstate.MergeQueuePromotionAttempt{Number: uint64(len(q.landing.Attempts) + 1), TargetBase: target, IntendedAt: q.now()}
	if q.entry.Mode == runstate.MergeQueueForge {
		if refusal, err := q.forgeQueueQualifies(ctx); err != nil || refusal != "" {
			q.outcome.Refusal = refusal
			return err
		}
		run, err := q.p.Pipeline.Store.Load(q.entry.RunID)
		if err != nil {
			return fmt.Errorf("read run %s, whose branch the forge's queue is handed: %w", q.entry.RunID, err)
		}
		if strings.TrimSpace(run.Branch) == "" {
			q.outcome.Refusal = fmt.Sprintf("run %s records no branch for the forge's queue to take the change from", q.entry.RunID)
			return nil
		}
		if refusal := mergeQueueStandsIn(run, q.entry.Mode, runstate.MergeQueueGeneration{}, q.p.Pipeline.Config.PathChecks, q.p.Pipeline.declaration(q.entry), nil); refusal != "" {
			q.outcome.Refusal, q.outcome.Uncovered = refusal, true
			return nil
		}
		attempt.Path, attempt.Candidate, attempt.CandidateBranch = runstate.MergeQueueLandThroughForgeQueue, q.entry.Head(), run.Branch
	} else {
		generation, refusal, err := q.verified(ctx, target)
		if err != nil || refusal != "" {
			q.outcome.Refusal = refusal
			return err
		}
		if q.outcome.Drift {
			return nil
		}
		// An entry the candidate carries that left the queue since it was
		// verified is never landed with it: the candidate is set aside, and the
		// worker builds the entry again without it, charging nothing.
		left, err := entriesLeft(q.p.Queue, q.key, generation, nil)
		if err != nil {
			return err
		}
		if len(left) > 0 {
			generation.Invalidated = leftInvalidation(left, q.now())
			if err := q.p.Queue.RecordGeneration(q.worker, q.key, generation); err != nil {
				return fmt.Errorf("set generation %d aside, which carries entries that left the queue (%s): %w", generation.Number, strings.Join(left, ", "), err)
			}
			q.outcome.Drift = true
			return nil
		}
		if waiting := q.forgeQueueRequired(ctx); waiting != "" {
			q.outcome.Waiting = waiting
			return nil
		}
		// A change whose run left checking it whole to this queue lands only
		// where the queue's own check of the candidate covered it
		// (mergequeuewhole.go).
		run, err := q.p.Pipeline.Store.Load(q.entry.RunID)
		if err != nil {
			return fmt.Errorf("read run %s, whose checks the candidate's checks may stand in for: %w", q.entry.RunID, err)
		}
		if refusal := mergeQueueStandsIn(run, q.entry.Mode, generation, q.p.Pipeline.Config.PathChecks, q.p.Pipeline.declaration(q.entry), q.p.Pipeline.entryDocumentChecks(ctx, q.p.candidatePaths(), q.entry)); refusal != "" {
			q.outcome.Refusal, q.outcome.Uncovered = refusal, true
			return nil
		}
		// Every other entry the candidate carries lands on the same check, so
		// each one's run is held to it as the first entry's is.
		for _, other := range listedOthers(generation) {
			run, err := q.p.Pipeline.Store.Load(other.RunID)
			if err != nil {
				return fmt.Errorf("read run %s, whose checks the candidate's checks may stand in for: %w", other.RunID, err)
			}
			if refusal := mergeQueueStandsIn(run, q.entry.Mode, generation, q.p.Pipeline.Config.PathChecks, q.p.Pipeline.declaration(other), q.p.Pipeline.entryDocumentChecks(ctx, q.p.candidatePaths(), other)); refusal != "" {
				q.outcome.Refusal, q.outcome.Uncovered = fmt.Sprintf("for entry %s, which the candidate carries: %s", other.EntryID, refusal), true
				return nil
			}
		}
		path, err := q.path(ctx)
		if err != nil {
			return err
		}
		attempt.Path, attempt.Generation, attempt.Binding, attempt.Candidate = path, generation.Number, generation.Binding(), generation.Candidate
		if path.ThroughForge() {
			attempt.CandidateBranch = runstate.MergeQueueCandidateBranch(q.entry.EntryID)
		}
	}
	attempt.Key = runstate.MergeQueuePromotionKey(q.entry.EntryID, attempt.Number, attempt.Path, attempt.Binding, attempt.Candidate)
	q.landing.Attempts = append(q.landing.Attempts, attempt)
	return q.save()
}

// verified is the entry's newest generation where it earned its gate under the
// checks configured now and stands on target. A generation that stands on
// some other base is invalidated as drift, and anything else short of a
// verified generation is a refusal: missing, unfinished, invalidated, or
// unreadable evidence lands nothing.
func (q *queuePromotion) verified(ctx context.Context, target string) (runstate.MergeQueueGeneration, string, error) {
	generations, err := q.p.Queue.Generations(q.key, q.entry.EntryID)
	if err != nil {
		return runstate.MergeQueueGeneration{}, fmt.Sprintf("the candidate's evidence could not be read, so nothing is promoted on it: %v", err), nil
	}
	if len(generations) == 0 {
		return runstate.MergeQueueGeneration{}, "no candidate has been built and verified for this entry yet", nil
	}
	generation := generations[len(generations)-1]
	if err := generation.Gate(q.p.Pipeline.mergeQueueChecks(ctx, q.p.candidatePaths(), q.entry, generations)); err != nil {
		return generation, err.Error(), nil
	}
	if generation.TargetBase != target {
		return generation, "", q.drift(ctx, generation, target, nil)
	}
	return generation, "", nil
}

// path is how the target lands as the project and the forge stand now.
func (q *queuePromotion) path(ctx context.Context) (runstate.MergeQueueLandingPath, error) {
	publishing, _, err := q.p.Pipeline.resolvePublishing(ctx)
	if errors.Is(err, publish.ErrLoginUnanswered) {
		// A login check that failed without saying the tool is not logged in is
		// GitHub, or the way to it, not answering: the queue waits for it like
		// any step that could not reach GitHub, and nobody is asked to log in.
		return "", queueGitHubAway{step: "checking that the GitHub command line tool is logged in", cause: err}
	}
	if err != nil {
		return "", fmt.Errorf("resolve whether the project publishes: %w", err)
	}
	if !publishing {
		return runstate.MergeQueueLandLocally, nil
	}
	// A forge that cannot say is read as protecting the target, for the reason
	// a run's promotion reads it so (landsThroughPullRequest): the other
	// reading would move a branch the forge may refuse.
	protection, err := q.p.Pipeline.Publisher.Protection(ctx, q.key.TargetBranch)
	if err != nil || protection.Protected {
		return runstate.MergeQueueLandThroughPullRequest, nil
	}
	return runstate.MergeQueueLandLocallyThenPullRequest, nil
}

// forgeQueueRequired is why a verified candidate in the harness's queue waits
// rather than landing, and empty where it may land: a target that has come to
// require the forge's own merge queue, or whose protection cannot be read to
// say, lands nothing the harness checked and reviewed, so nothing is asked of
// it. The candidate keeps its gate while it waits, and a target that moves in
// the meantime is drift like any other ("GitHub's own merge queue" in the
// design). Nothing is intended or recorded for the wait, so the first reading
// that finds the requirement gone lands the candidate.
func (q *queuePromotion) forgeQueueRequired(ctx context.Context) string {
	if q.p.Forge == nil {
		return ""
	}
	observed, err := q.p.Forge.QueueCapabilities(ctx, q.key.TargetBranch)
	switch {
	case err != nil:
		return fmt.Sprintf("the protection of %s could not be read, so whether it requires the forge's own merge queue is not known, and the verified candidate waits with its checks and review kept: %v", q.key.TargetBranch, err)
	case observed.QueueRequired:
		return fmt.Sprintf("%s requires the forge's own merge queue, which would land a commit of its own rather than the candidate the harness checked and reviewed, so the verified candidate waits with its checks and review kept until a person removes that requirement from the branch's protection rules", q.key.TargetBranch)
	}
	return ""
}

// forgeQueueQualifies asks the forge again whether its queue enforces the
// whole gate on the exact combined commit it lands, and is a refusal where it
// no longer does. Pull-request-head approval is never enough
// (queuemode.Select).
func (q *queuePromotion) forgeQueueQualifies(ctx context.Context) (string, error) {
	if q.p.Forge == nil {
		return "the entry was admitted to the forge's own merge queue, and nothing here can ask the forge whether that queue still enforces the checks and the independent review", nil
	}
	observed, err := q.p.Forge.QueueCapabilities(ctx, q.key.TargetBranch)
	if err != nil {
		return "", fmt.Errorf("ask the forge what its merge queue for %s establishes: %w", q.key.TargetBranch,
			gitHubAway("asking GitHub what its merge queue for "+q.key.TargetBranch+" establishes", err))
	}
	selection, err := queuemode.Select(q.key.TargetBranch, observed, q.p.Harness, q.now())
	if err != nil {
		return "", err
	}
	if selection.Mode != runstate.MergeQueueForge {
		return "the forge's merge queue no longer enforces everything the entry was admitted to it for: " + selection.Evidence.Explanation, nil
	}
	return "", nil
}

// drift invalidates a generation the target moved off and, where an attempt
// was intended for it and has moved nothing, sets that attempt aside. It is
// charged to nothing. An attempt whose candidate was sent to GitHub has its
// pull request returned to draft, and any merging when ready turned off, before
// anything is written down (withdrawSent), so a GitHub that cannot be reached
// leaves the attempt standing for the next pass to withdraw again.
func (q *queuePromotion) drift(ctx context.Context, generation runstate.MergeQueueGeneration, target string, attempt *runstate.MergeQueuePromotionAttempt) error {
	if attempt != nil {
		if err := q.withdrawSent(ctx, *attempt); err != nil {
			return err
		}
	}
	q.outcome.Drift = true
	if generation.Invalidated == nil {
		// A candidate built ahead on another entry's candidate is off its base
		// because that candidate did not land as itself (mergequeueahead.go).
		generation.Invalidated = &runstate.MergeQueueInvalidation{Reason: generation.MovedOffReason(), ObservedTarget: target, At: q.now()}
		if err := q.p.Queue.RecordGeneration(q.worker, q.key, generation); err != nil {
			return fmt.Errorf("invalidate generation %d, which %s moved off: %w", generation.Number, q.key.TargetBranch, err)
		}
	}
	if attempt != nil {
		return q.setAside(attempt, fmt.Sprintf("%s moved to %s, off the base %s the candidate was built on", q.key.TargetBranch, target, attempt.TargetBase), true)
	}
	return nil
}

// reviewedFilesDiffer sets aside a candidate whose earlier approval no longer
// answers for its files, as drift sets aside one the target moved off: the
// generation can never land, the entry is built again and earns its own
// review, and nothing is charged to the change.
func (q *queuePromotion) reviewedFilesDiffer(generation runstate.MergeQueueGeneration, attempt *runstate.MergeQueuePromotionAttempt, why string) error {
	q.outcome.Drift = true
	if generation.Invalidated == nil {
		generation.Invalidated = &runstate.MergeQueueInvalidation{Reason: runstate.MergeQueueReviewedFilesDiffer, At: q.now()}
		if err := q.p.Queue.RecordGeneration(q.worker, q.key, generation); err != nil {
			return fmt.Errorf("set aside generation %d, whose files are not the approved head's: %w", generation.Number, err)
		}
	}
	return q.setAside(attempt, why, true)
}

func (q *queuePromotion) setAside(attempt *runstate.MergeQueuePromotionAttempt, reason string, drift bool) error {
	attempt.SetAside = &runstate.MergeQueueSetAside{At: q.now(), Reason: oneline.Fold(reason, 1500), Drift: drift}
	return q.save()
}

// proceed takes the attempt one step on from mutations that have all settled.
func (q *queuePromotion) proceed(ctx context.Context) error {
	attempt := q.attempt()
	if count := len(attempt.Mutations); count > 0 {
		last := attempt.Mutations[count-1]
		switch {
		case last.Settled.Result == runstate.MergeQueueMutationNotMade:
			return q.notMade(ctx, last)
		case last.Mutation == runstate.MergeQueueRequestMerge && last.Settled.Result == runstate.MergeQueueMutationQueued:
			return q.awaitForge(ctx)
		case last.Mutation == runstate.MergeQueueRequestMerge || (last.Mutation == runstate.MergeQueueMoveTarget && attempt.Path == runstate.MergeQueueLandLocally):
			// The landing mutation settled done and the record lacks only the
			// landing itself, which a save that failed in between leaves.
			return q.confirm(ctx)
		}
	}
	switch mutation := attempt.Next(); mutation {
	case runstate.MergeQueuePushCandidate:
		return q.pushCandidate(ctx)
	case runstate.MergeQueueOpenPullRequest:
		return q.openPullRequest(ctx)
	case runstate.MergeQueueMoveTarget, runstate.MergeQueueRequestMerge:
		if err := q.mutateTarget(ctx, mutation); err != nil || !q.notMergeable {
			return err
		}
		return q.awaitMergeable(ctx)
	default:
		return fmt.Errorf("promotion attempt %d of merge queue entry %d has made every mutation and records no landing", attempt.Number, q.entry.Order)
	}
}

// request writes a mutation down, before it is asked for.
func (q *queuePromotion) request(mutation runstate.MergeQueueMutation, commit, expected string) error {
	attempt := q.attempt()
	attempt.Mutations = append(attempt.Mutations, runstate.MergeQueueMutationRecord{
		Mutation: mutation, Key: attempt.MutationKey(mutation), Commit: commit, Expected: expected, RequestedAt: q.now(),
	})
	return q.save()
}

// settle records how the attempt's last mutation turned out.
func (q *queuePromotion) settle(result runstate.MergeQueueMutationResult, detail string, observed bool) error {
	attempt := q.attempt()
	record := &attempt.Mutations[len(attempt.Mutations)-1]
	record.Settled = &runstate.MergeQueueSettlement{Result: result, At: q.now(), Observed: observed, Detail: runstate.BoundedMergeQueueText(detail)}
	return q.save()
}

// pushCandidate publishes the candidate on the entry's candidate branch, over
// whatever the queue last put there.
func (q *queuePromotion) pushCandidate(ctx context.Context) error {
	attempt := q.attempt()
	published, exists, err := q.p.Lander.QueueCandidateBranchCommit(ctx, attempt.CandidateBranch)
	if err != nil {
		return fmt.Errorf("read where %s stands: %w", attempt.CandidateBranch,
			gitHubAway("reading where "+attempt.CandidateBranch+" stands on GitHub", err))
	}
	expected := ""
	if exists {
		expected = published
		// A pull request ready for review is returned to draft before the
		// branch it carries changes (mergequeuedrafts.go).
		if published != attempt.Candidate {
			if err := q.backToDraft(ctx, "before the candidate is pushed to it"); err != nil {
				return err
			}
		}
	}
	if err := q.request(runstate.MergeQueuePushCandidate, attempt.Candidate, expected); err != nil {
		return err
	}
	err = q.p.Lander.PublishQueueCandidate(ctx, attempt.CandidateBranch, attempt.Candidate, expected)
	switch {
	case errors.Is(err, gitworktree.ErrRemotePushInterrupted):
		// Whether the push arrived is not known, so it is left unsettled: the
		// next call looks at the candidate branch first (observe), records the
		// push made where it arrived, and asks for it again where it did not. A
		// session stopping for a restart onto a new build ends a push this way,
		// and so does GitHub not being reachable, which the queue waits out
		// (mergequeuegithubwait.go).
		return queueGitHubAway{step: "pushing the candidate to " + attempt.CandidateBranch, cause: err}
	case errors.Is(err, gitworktree.ErrRemotePushRejected):
		if err := q.settle(runstate.MergeQueueMutationNotMade, err.Error(), false); err != nil {
			return err
		}
		return q.refusedPush(ctx, err.Error())
	case err != nil:
		return fmt.Errorf("publish the candidate on %s: %w", attempt.CandidateBranch,
			gitHubAway("pushing the candidate to "+attempt.CandidateBranch, err))
	}
	return q.settle(runstate.MergeQueueMutationDone, "", false)
}

// refusedPush hands back the one entry whose candidate the remote refused, so
// the entries behind it go on. An attempt that already moved the local target
// cannot be handed back, because nothing takes that move back, so it is kept as
// it is and reported.
func (q *queuePromotion) refusedPush(ctx context.Context, detail string) error {
	attempt := q.attempt()
	why := fmt.Sprintf("the remote refused the push of candidate %s to %s, so it cannot land: %s", attempt.Candidate, attempt.CandidateBranch, detail)
	if refusal := q.landing.HeadRewriteRefusal(); refusal != "" {
		q.outcome.Unresolved = why + "; it is not handed back, because " + refusal
		return nil
	}
	return q.handBackEntry(ctx, why)
}

// handBackEntry ends an entry's turn in the queue with its change kept on its
// run for the development manager, and gives the run the reason. Its caller
// has made sure nothing the queue asked for can still land the change
// (HeadRewriteRefusal). An entry already handed back keeps what it was given.
func (q *queuePromotion) handBackEntry(ctx context.Context, why string) error {
	if !q.landing.Waiting() {
		return nil
	}
	// The attempt is set aside in the same write, because an entry is handed
	// back only once no attempt of it stands.
	attempt := q.attempt()
	if attempt != nil && attempt.SetAside == nil {
		attempt.SetAside = &runstate.MergeQueueSetAside{At: q.now(), Reason: oneline.Fold(why, 1500)}
		defer func() {
			if q.landing.Handback == nil {
				attempt.SetAside = nil
			}
		}()
	}
	q.landing.Handback = &runstate.MergeQueueHandback{
		At: q.now(), Continuation: runstate.MergeQueueReleased, Mover: ownership.MoverDevelopmentManager,
		Reason:       oneline.Fold(why+"; the entry leaves the queue so the entries behind it go on, and its change is kept on its run for the development manager to decide on", 1500),
		ApprovedHead: q.entry.ApprovedHead, ResolvedHead: q.entry.ResolvedHead,
	}
	if err := q.save(); err != nil {
		q.landing.Handback = nil
		return err
	}
	q.outcome.HandedBack = q.landing.Handback
	return q.handBack(ctx)
}

// openPullRequest opens, or finds open, the pull request that carries the
// candidate.
func (q *queuePromotion) openPullRequest(ctx context.Context) error {
	attempt := q.attempt()
	if err := q.request(runstate.MergeQueueOpenPullRequest, attempt.Candidate, ""); err != nil {
		return err
	}
	carried, err := q.carried(attempt.Generation)
	if err != nil {
		return err
	}
	request := publish.Request{
		Head:  attempt.CandidateBranch,
		Base:  q.key.TargetBranch,
		Title: candidatePullRequestTitle(carried),
		Body:  q.pullRequestBody(ctx, *attempt, carried),
		Mark:  forgeMark(ctx, q.p.Pipeline.Factory, q.entry.ProductID, q.p.Pipeline.Config.Product.ID),
	}
	ensure := q.p.Pipeline.Publisher.Ensure
	if q.keepsDrafts(*attempt) {
		// The candidate's pull request opens as a draft, which GitHub will not
		// merge until the harness marks it ready (mergequeuedrafts.go).
		ensure = q.p.Drafts.EnsureDraft
	}
	opened, err := ensure(ctx, request)
	if err != nil {
		return fmt.Errorf("open the pull request that carries %s: %w", attempt.CandidateBranch,
			gitHubAway("opening the pull request that carries "+attempt.CandidateBranch, err))
	}
	attempt = q.attempt()
	attempt.PullRequest, attempt.PullRequestURL = opened.Number, opened.URL
	return q.settle(runstate.MergeQueueMutationDone, "", false)
}

// pullRequestBody describes the candidate's pull request, ending on the line
// that names the factory that opened it (Pipeline.factoryLine).
// carried is every entry generation number's candidate carries, the
// promotion's own entry first (carriedEntries). A generation not on the
// entry's record carries the entry alone.
func (q *queuePromotion) carried(number uint64) ([]runstate.MergeQueueEntry, error) {
	generations, err := q.p.Queue.Generations(q.key, q.entry.EntryID)
	if err != nil {
		return nil, fmt.Errorf("read the generations of merge queue entry %d: %w", q.entry.Order, err)
	}
	for _, generation := range generations {
		if generation.Number == number {
			return carriedEntries(q.p.Queue, q.key, generation, q.entry)
		}
	}
	return []runstate.MergeQueueEntry{q.entry}, nil
}

// pullRequestBody's carried are the entries the candidate carries, the
// promotion's own first, each of which a candidate of several names.
func (q *queuePromotion) pullRequestBody(ctx context.Context, attempt runstate.MergeQueuePromotionAttempt, carried []runstate.MergeQueueEntry) string {
	opener := q.p.Pipeline.factoryLine(ctx)
	if opener != "" {
		opener += "\n"
	}
	if attempt.Path == runstate.MergeQueueLandThroughForgeQueue {
		return fmt.Sprintf("The change for %s, approved at %s and admitted to the forge's merge queue for %s.\n\nRun: %s\n",
			q.entry.WorkItemID, q.entry.Head(), q.key.TargetBranch, q.entry.RunID) + opener
	}
	body := fmt.Sprintf("Merge queue candidate %s for %s: %s at %s with %s merged onto it. Its configured checks passed and an independent reviewer approved it, both bound to generation %d of entry %s.\n\nRun: %s\n",
		attempt.Candidate, q.entry.WorkItemID, q.key.TargetBranch, attempt.TargetBase, headNamed(q.entry), attempt.Generation, q.entry.EntryID, q.entry.RunID)
	if len(carried) > 1 {
		body = fmt.Sprintf("Merge queue candidate %s: %s at %s with %d changes merged onto it. Its configured checks passed and an independent reviewer approved it, both bound to generation %d of entry %s.\n\n",
			attempt.Candidate, q.key.TargetBranch, attempt.TargetBase, len(carried), attempt.Generation, q.entry.EntryID) + candidatePullRequestItems(carried)
	}
	if q.entry.Publication != "" {
		body += "Approved as: " + q.entry.Publication + "\n"
	}
	return body + opener
}

// mutateTarget moves the local target or asks the forge to merge, under the
// target's promotion lease and after reading everything that may stop it
// again.
func (q *queuePromotion) mutateTarget(ctx context.Context, mutation runstate.MergeQueueMutation) error {
	p := q.p.Pipeline
	lease, err := p.Store.LeasePromotion(ctx, q.key.TargetBranch)
	if err != nil {
		return fmt.Errorf("wait for the turn to promote into %s: %w", q.key.TargetBranch, err)
	}
	// Releasing lets the next promotion in; the operating system does it anyway
	// when the process exits, so a close that failed says nothing about the
	// mutation below.
	defer func() { _ = lease.Release() }()
	if ready, err := q.fresh(ctx, mutation); err != nil || !ready {
		return err
	}
	attempt := q.attempt()
	if mutation == runstate.MergeQueueMoveTarget {
		if err := q.request(mutation, attempt.Candidate, attempt.TargetBase); err != nil {
			return err
		}
		err := q.p.Lander.PromoteQueueCandidate(ctx, q.key.TargetBranch, attempt.TargetBase, attempt.Candidate)
		if errors.Is(err, gitworktree.ErrTargetDrift) || errors.Is(err, gitworktree.ErrNotFastForward) {
			// The swap refused: the target moved between the read above and the
			// move, and nothing was moved.
			if settleErr := q.settle(runstate.MergeQueueMutationNotMade, err.Error(), false); settleErr != nil {
				return settleErr
			}
			return q.driftFrom(ctx)
		}
		if err != nil {
			return fmt.Errorf("move %s onto the candidate: %w", q.key.TargetBranch, err)
		}
		if err := q.settle(runstate.MergeQueueMutationDone, "", false); err != nil {
			return err
		}
		if attempt.Path == runstate.MergeQueueLandLocally {
			return q.confirm(ctx)
		}
		return nil
	}
	if q.keepsDrafts(*attempt) {
		// The draft is marked ready in the same step as its merge, under the
		// lease, once everything above has passed (mergequeuedrafts.go).
		if ready, err := q.markReady(ctx); err != nil || !ready {
			return err
		}
	}
	if err := q.request(mutation, attempt.Candidate, ""); err != nil {
		return err
	}
	// A candidate's merge is asked for directly, never with merging when
	// ready, so it can only happen now, while the lease is held and just after
	// the remote target was read at the candidate's base (fresh). A merge GitHub
	// held for later would land whenever its requirements were met, on whatever
	// the target had become by then. Only an entry admitted to GitHub's own
	// merge queue is handed to it the queued way, because that queue accepts no
	// direct merge.
	direct := attempt.Path != runstate.MergeQueueLandThroughForgeQueue
	result, err := p.Publisher.Merge(ctx, publish.MergeRequest{Number: attempt.PullRequest, HeadCommit: attempt.Candidate, Method: mergeMethod, Directly: direct})
	var refused publish.MergeRefused
	var unavailable publish.AutoMergeUnavailable
	if errors.As(err, &refused) || errors.As(err, &unavailable) {
		if settleErr := q.settle(runstate.MergeQueueMutationNotMade, err.Error(), false); settleErr != nil {
			return settleErr
		}
		isRefused := errors.As(err, &refused)
		if direct && isRefused && !attempt.Path.MovesLocalTargetFirst() && (refused.Behind || (!refused.QueueRequired && q.remoteMovedOff(ctx))) {
			// GitHub refusing a head behind the target is the target having moved
			// between the read above and the merge, and so is any other refusal,
			// a conflict among them, where the remote target is found off the
			// candidate's base: the candidate is built again on the target as it
			// stands, charged to nothing.
			return q.driftFrom(ctx)
		}
		return nil
	}
	if err != nil {
		// Whether the forge took the request is not known, so it is left
		// standing for the next call to ask the forge about.
		return fmt.Errorf("ask the forge to merge pull request %d: %w", attempt.PullRequest,
			gitHubAway(fmt.Sprintf("asking GitHub to merge pull request %d", attempt.PullRequest), err))
	}
	if result.Queued {
		return q.settle(runstate.MergeQueueMutationQueued, "", false)
	}
	if err := q.settle(runstate.MergeQueueMutationDone, "", false); err != nil {
		return err
	}
	return q.confirm(ctx)
}

// fresh reads, under the promotion lease, everything that decides whether the
// mutation may happen now, and reports false with the outcome saying why where
// it may not. Nothing is written down as requested before this has passed.
func (q *queuePromotion) fresh(ctx context.Context, mutation runstate.MergeQueueMutation) (bool, error) {
	p := q.p.Pipeline
	attempt := q.attempt()
	refuse := func(reason string) (bool, error) {
		q.outcome.Refusal = reason
		return false, nil
	}
	hold, held, err := p.operatorHold()
	if err != nil {
		return false, err
	}
	if held {
		return refuse(fmt.Sprintf("the operator has paused harness activity since %s", hold.HeldAt.Local().Format("2006-01-02 15:04 MST")))
	}
	landing, landingHeld, err := standingLandingHold(p.LandingHolds, q.key.TargetBranch, p.clock().Now())
	if err != nil {
		return false, fmt.Errorf("read whether landing on %s is held: %w", q.key.TargetBranch, err)
	}
	if landingHeld {
		return refuse(landing.Says())
	}
	pausing, err := p.pausingDirectives(q.entry.WorkItemID)
	if err != nil {
		return false, err
	}
	if len(pausing) > 0 {
		return refuse("an unresolved directive stops this work: " + pausing[0].Summary())
	}
	item, err := p.Tracker.Show(ctx, q.entry.WorkItemID)
	if err != nil {
		return false, fmt.Errorf("read what %s waits on: %w", q.entry.WorkItemID, err)
	}
	if blockers := blockingDependencies(p.releaseTeamMerged(ctx, item, "")); len(blockers) > 0 {
		return refuse(fmt.Sprintf("%s now waits on %s", q.entry.WorkItemID, strings.Join(blockers, ", ")))
	}
	if !p.automatic() || q.entry.IntegrationPolicy != string(p.Config.Approvals.Integration) {
		return refuse(fmt.Sprintf("the change was admitted under %s integration, and integration is now %s, so the queue lands nothing by itself",
			q.entry.IntegrationPolicy, p.Config.Approvals.Integration))
	}
	// The protected-path gate is the third thing a landing needs evidence of,
	// beside the checks and the review, and it is asked of exactly what lands:
	// the candidate, whose merge onto the target is a revision no run's own gate
	// ever saw. An attempt that already moved the local target asked it then.
	if !(attempt.Path.MovesLocalTargetFirst() && mutation == runstate.MergeQueueRequestMerge) {
		refused, err := q.refusedPaths(ctx, item, *attempt)
		if err != nil {
			return false, err
		}
		if len(refused) > 0 {
			return refuse(fmt.Sprintf("the candidate changes protected paths %s does not grant (%s), so it lands nothing",
				q.grantingItems(), strings.Join(refused, ", ")))
		}
	}
	if attempt.Path == runstate.MergeQueueLandThroughForgeQueue {
		refusal, err := q.forgeQueueQualifies(ctx)
		if err != nil || refusal == "" {
			return err == nil, err
		}
		if err := q.setAside(attempt, refusal, false); err != nil {
			return false, err
		}
		return refuse(refusal)
	}
	// Everything below is about the generation and the target, which an
	// attempt that already moved the local target has settled for itself.
	moved := attempt.Path.MovesLocalTargetFirst() && mutation == runstate.MergeQueueRequestMerge
	if !moved {
		path, err := q.path(ctx)
		if err != nil {
			return false, err
		}
		if path != attempt.Path {
			reason := fmt.Sprintf("%s lands by %s now, not %s as the attempt was intended", q.key.TargetBranch, path, attempt.Path)
			if err := q.setAside(attempt, reason, false); err != nil {
				return false, err
			}
			return refuse(reason)
		}
		target, err := q.p.Lander.TargetCommit(ctx, q.key.TargetBranch)
		if err != nil {
			return false, fmt.Errorf("read where %s stands: %w", q.key.TargetBranch, err)
		}
		generation, refusal, err := q.standing(ctx, attempt)
		if err != nil || refusal != "" {
			if err == nil {
				err = q.setAside(attempt, refusal, false)
			}
			q.outcome.Refusal = refusal
			return false, err
		}
		if target != attempt.TargetBase {
			return false, q.drift(ctx, generation, target, attempt)
		}
		// A review that is an earlier approval of identical files answers for
		// the candidate only while Git still reads the two trees as one, so they
		// are read again here, under the lease (mergequeueidentical.go).
		if same, why, err := reviewedFilesStillIdentical(ctx, q.p.Lander, generation); err != nil || !same {
			if err != nil {
				return false, err
			}
			return false, q.reviewedFilesDiffer(generation, attempt, why)
		}
		// A primary checkout that cannot take the move refuses it before it is
		// written down, so a checkout holding somebody's work stops the queue
		// rather than spending an attempt on every call.
		if mutation == runstate.MergeQueueMoveTarget {
			if err := q.p.Lander.ValidateReady(ctx); err != nil {
				return refuse(fmt.Sprintf("the primary checkout is not ready for %s to move: %v", q.key.TargetBranch, err))
			}
		}
	}
	if mutation == runstate.MergeQueueRequestMerge {
		// The forge would reconcile a moved remote target itself, merging the
		// candidate onto something it was never checked or reviewed on.
		err := q.p.Lander.VerifyRemoteTarget(ctx, gitworktree.Integration{
			TargetBranch: q.key.TargetBranch, TargetCommit: attempt.TargetBase, PreviousTargetCommit: attempt.TargetBase,
		})
		if errors.Is(err, gitworktree.ErrRemoteTargetDrift) {
			// The candidate's own pull request, merged by a person, moves the
			// remote target too; that is a landing, not a moved target.
			if state, merged := q.personMerged(ctx); merged {
				return false, q.mergedByAPerson(ctx, state)
			}
			if moved {
				q.outcome.Unresolved = fmt.Sprintf("%s was moved onto the candidate here, and the remote %s has since moved off its base: %v", q.key.TargetBranch, q.key.TargetBranch, err)
				return false, nil
			}
			return false, q.driftFrom(ctx)
		}
		if err != nil {
			return false, fmt.Errorf("check the remote %s before asking for the merge: %w", q.key.TargetBranch,
				gitHubAway("checking where "+q.key.TargetBranch+" stands on GitHub before asking for the merge", err))
		}
		return q.mergeReadiness(ctx, moved)
	}
	return true, nil
}

// mergeReadiness asks GitHub, under the promotion lease and after the remote
// target was read at the candidate's base, whether it would merge the
// candidate's pull request now. The merge is asked for directly, so a pull
// request GitHub is not ready to merge would only be refused: one whose
// required checks are still running, or whose mergeability GitHub has not
// worked out yet, waits for a later pass with nothing written down, and one
// GitHub reads as behind the target is the target having moved. A state that
// cannot be read never reads as ready: GitHub out of reach is waited out like
// any other step that meets it (gitHubAway), a session being stopped ends the
// step, and any other failure, or an empty answer, waits for a later pass, all
// with nothing written down. Only a state GitHub merges at, or a conflict,
// leaves the decision to GitHub's answer to the merge itself.
func (q *queuePromotion) mergeReadiness(ctx context.Context, moved bool) (bool, error) {
	attempt := q.attempt()
	if q.p.Mergeable == nil {
		return true, nil
	}
	status, err := q.p.Mergeable.MergeState(ctx, attempt.PullRequest)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return false, ctxErr
	}
	says := strings.ToUpper(strings.TrimSpace(status))
	if err != nil || says == "" {
		if away, ok := gitHubAwayOK(fmt.Sprintf("asking GitHub whether it would merge pull request %d now", attempt.PullRequest), err); ok {
			return false, away
		}
		unread := "GitHub reported no merge state"
		if err != nil {
			unread = oneline.Bound(err.Error(), 400)
		}
		q.outcome.Waiting = fmt.Sprintf("whether GitHub would merge pull request %d now could not be read (%s), so no merge is asked for; the next pass reads %s and the pull request again",
			attempt.PullRequest, unread, q.key.TargetBranch)
		q.outcome.NotMergeable, q.notMergeable = true, true
		return false, nil
	}
	if says == "DRAFT" && q.keepsDrafts(*attempt) {
		// GitHub's merge state for a draft says only that it is a draft, so
		// whether its required checks passed is read from GitHub's account of
		// them; it is marked ready only once they have (mergequeuedrafts.go).
		ready, why, err := q.draftReadyToMark(ctx)
		if err != nil || ready {
			return ready, err
		}
		q.outcome.Waiting = fmt.Sprintf("pull request %d stays a draft until GitHub's required checks on the candidate pass, and GitHub says %s; the next pass reads it again",
			attempt.PullRequest, why)
		q.outcome.NotMergeable, q.notMergeable = true, true
		return false, nil
	}
	switch {
	case publish.MergeStateReady(status):
		return true, nil
	case publish.MergeStateBehind(status):
		if moved {
			// The local target already moved onto the candidate, and nothing here
			// takes that move back.
			q.outcome.Unresolved = fmt.Sprintf("%s was moved onto the candidate here, and GitHub reads pull request %d as behind the remote %s", q.key.TargetBranch, attempt.PullRequest, q.key.TargetBranch)
			return false, nil
		}
		return false, q.driftFrom(ctx)
	case strings.EqualFold(strings.TrimSpace(status), "DIRTY"):
		// The candidate was built on the base the remote target was just read
		// at, so GitHub reading it as conflicting is the target having moved
		// since, with a change the candidate conflicts with: that is drift, as a
		// pull request behind the target is. Where the target still stands at
		// the base, a conflict is not something a later pass waits out: the
		// merge is asked for and GitHub's refusal is recorded and reported.
		if !moved && q.remoteMovedOff(ctx) {
			return false, q.driftFrom(ctx)
		}
		return true, nil
	}
	q.outcome.Waiting = fmt.Sprintf("GitHub would not merge pull request %d yet (%s), so no merge is asked for; the next pass reads %s and the pull request again",
		attempt.PullRequest, says, q.key.TargetBranch)
	q.outcome.NotMergeable, q.notMergeable = true, true
	return false, nil
}

// awaitMergeable gives a candidate GitHub would not yet merge directly the
// limits a merge GitHub holds has (awaitForge), once the promotion lease is
// given back: GitHub is asked what the pull request is waiting on, its checks
// are read (readHeldChecks) — a check that ended without judging the change is
// run again once, a failure only in tests the change does not touch has the
// failing job run once more, and any other failure is ChecksFailed, which the
// driver withdraws at once — a required check GitHub has not started is asked
// for again once (answerUnstartedChecks), and the wait is counted toward
// triage.stuck_merge_age from when the attempt opened the pull request, or from
// that request. An
// attempt is begun only for the entry at the head of the queue, so the time an
// entry waited behind others never counts.
func (q *queuePromotion) awaitMergeable(ctx context.Context) error {
	attempt := q.attempt()
	reading, read, err := q.readMergeWait(ctx)
	if err != nil {
		return err
	}
	// A pass that could not ask GitHub what it is waiting on does not count
	// toward the limit, as for a held merge (mergequeueforgewait.go).
	if opened, asked := attempt.Mutation(runstate.MergeQueueOpenPullRequest); asked && opened.Settled != nil && (!read || reading.Unread == "") {
		since := opened.Settled.At.Add(reading.UnreadFor)
		q.outcome.ForgeHeldSince = &since
	}
	if err := q.readHeldChecks(ctx); err != nil {
		return err
	}
	if read && reading.Unread == "" {
		if err := q.answerUnstartedChecks(ctx, reading); err != nil {
			return err
		}
	}
	if read {
		q.outcome.ForgeSays = reading.Says()
		if q.outcome.Waiting != "" {
			q.outcome.Waiting += "; " + q.outcome.ForgeSays
		}
	}
	return nil
}

// refusedPaths is every path the attempt's candidate changes that the
// protected-path gate refuses for its work item, as a run's own gate decides
// it (gateProtectedPaths): the configured homes and held exports, less what
// the item grants. A list that cannot be read is an error, so nothing is
// mutated on a gate nobody could ask.
func (q *queuePromotion) refusedPaths(ctx context.Context, item beads.WorkItem, attempt runstate.MergeQueuePromotionAttempt) ([]string, error) {
	p := q.p.Pipeline
	changed, err := q.p.Lander.CandidatePaths(ctx, attempt.TargetBase, attempt.Candidate)
	if err != nil {
		return nil, fmt.Errorf("list the paths the candidate changes: %w", err)
	}
	var exports []string
	if p.Worktrees != nil {
		exports = p.Worktrees.CurrentExports()
	}
	protect := protectedpath.Protect(p.Config, exports...)
	generations, err := q.p.Queue.Generations(q.key, q.entry.EntryID)
	if err != nil {
		return nil, fmt.Errorf("read the generations of merge queue entry %d: %w", q.entry.Order, err)
	}
	// A candidate of several entries has each entry's paths judged by its own
	// work item's grants, as the worker judged them.
	for _, generation := range generations {
		if generation.Number == attempt.Generation && len(generation.Entries) > 1 {
			return p.refusedEach(ctx, q.p.Lander.CandidatePaths, protect, generation, changed, item)
		}
	}
	return protect.Refused(changed, protectedpath.Grants(grantEvidence(item)...)), nil
}

// grantingItems names the work item, or for a candidate of several the work
// items, whose grants the candidate's paths were judged by.
func (q *queuePromotion) grantingItems() string {
	attempt := q.attempt()
	if attempt == nil {
		return q.entry.WorkItemID
	}
	carried, err := q.carried(attempt.Generation)
	if err != nil || len(carried) < 2 {
		return q.entry.WorkItemID
	}
	ids := make([]string, 0, len(carried))
	for _, entry := range carried {
		ids = append(ids, entry.WorkItemID)
	}
	return "the work item of the entry changing each of them (" + strings.Join(ids, ", ") + ")"
}

// standing is the attempt's generation as it is recorded now, and a refusal
// where it no longer earns its gate.
func (q *queuePromotion) standing(ctx context.Context, attempt *runstate.MergeQueuePromotionAttempt) (runstate.MergeQueueGeneration, string, error) {
	generations, err := q.p.Queue.Generations(q.key, q.entry.EntryID)
	if err != nil {
		return runstate.MergeQueueGeneration{}, fmt.Sprintf("the candidate's evidence could not be read again, so nothing is promoted on it: %v", err), nil
	}
	if attempt.Generation == 0 || int(attempt.Generation) != len(generations) {
		return runstate.MergeQueueGeneration{}, fmt.Sprintf("generation %d is not the entry's newest generation any more", attempt.Generation), nil
	}
	generation := generations[attempt.Generation-1]
	if generation.Binding() != attempt.Binding {
		return generation, fmt.Sprintf("generation %d is not the candidate the attempt was intended for", attempt.Generation), nil
	}
	if err := generation.Gate(q.p.Pipeline.mergeQueueChecks(ctx, q.p.candidatePaths(), q.entry, generations)); err != nil {
		return generation, err.Error(), nil
	}
	return generation, "", nil
}

// driftUnderLease is driftFrom for a caller that does not hold the target's
// promotion lease: it takes the lease first, because driftFrom may catch the
// local target up onto the remote, and nothing moves a target without it.
func (q *queuePromotion) driftUnderLease(ctx context.Context) error {
	lease, err := q.p.Pipeline.Store.LeasePromotion(ctx, q.key.TargetBranch)
	if err != nil {
		return fmt.Errorf("wait for the turn to read where %s went: %w", q.key.TargetBranch, err)
	}
	defer func() { _ = lease.Release() }()
	return q.driftFrom(ctx)
}

// driftFrom reads where the target went and records the drift. Its caller
// holds the target's promotion lease, because it may move the local target
// (driftUnderLease is for one that does not).
func (q *queuePromotion) driftFrom(ctx context.Context) error {
	attempt := q.attempt()
	target, err := q.p.Lander.TargetCommit(ctx, q.key.TargetBranch)
	if err != nil {
		return fmt.Errorf("read where %s stands: %w", q.key.TargetBranch, err)
	}
	if attempt.Path.ThroughForge() && target == attempt.TargetBase {
		// The remote moved and the local target has not followed. It is caught
		// up first, so the generation the worker builds next stands on what the
		// remote has; a catch-up held for somebody's work changes nothing here.
		if catchup, err := q.p.Lander.CatchUpTarget(ctx, q.key.TargetBranch); err == nil && catchup.Advanced {
			target = catchup.RemoteCommit
		}
	}
	generations, err := q.p.Queue.Generations(q.key, q.entry.EntryID)
	if err != nil {
		return fmt.Errorf("read the generation %s moved off: %w", q.key.TargetBranch, err)
	}
	if attempt.Generation == 0 || int(attempt.Generation) > len(generations) {
		q.outcome.Drift = true
		return q.setAside(attempt, fmt.Sprintf("%s moved off the base %s", q.key.TargetBranch, attempt.TargetBase), true)
	}
	return q.drift(ctx, generations[attempt.Generation-1], target, attempt)
}

// awaitForge asks the forge once about a merge it holds queued. The wait is
// the forge's and happens between calls, outside every lease but the worker's.
func (q *queuePromotion) awaitForge(ctx context.Context) error {
	attempt := q.attempt()
	state, err := q.p.Pipeline.Publisher.State(ctx, attempt.CandidateBranch)
	if err != nil {
		if away, ok := gitHubAwayOK(fmt.Sprintf("asking GitHub about the merge of pull request %d it holds queued", attempt.PullRequest), err); ok {
			return away
		}
		q.outcome.Waiting = fmt.Sprintf("the forge holds the merge of pull request %d queued, and could not be asked about it now: %v", attempt.PullRequest, err)
		return nil
	}
	switch {
	case state.Merged:
		return q.confirmWith(ctx, state.MergeCommit, state.MergedAt)
	case strings.EqualFold(state.State, "OPEN") && state.AutoMerge:
		q.outcome.Waiting = fmt.Sprintf("the forge holds the merge of pull request %d queued until its own requirements are met", attempt.PullRequest)
		reading, read, err := q.readMergeWait(ctx)
		if err != nil {
			return err
		}
		// A pass that could not ask GitHub what it is waiting on does not count
		// toward the limit on a held merge's wait, and neither does the time
		// until GitHub could be asked again (mergequeueforgewait.go).
		if requested, asked := attempt.Mutation(runstate.MergeQueueRequestMerge); asked && requested.Settled != nil && (!read || reading.Unread == "") {
			since := requested.Settled.At.Add(reading.UnreadFor)
			q.outcome.ForgeHeldSince = &since
		}
		if err := q.readHeldChecks(ctx); err != nil {
			return err
		}
		if read && reading.Unread == "" {
			if err := q.answerUnstartedChecks(ctx, reading); err != nil {
				return err
			}
		}
		if read {
			q.outcome.ForgeSays = reading.Says()
			if q.outcome.Waiting != "" {
				q.outcome.Waiting += "; " + q.outcome.ForgeSays
			}
		}
		return nil
	default:
		says := ""
		if strings.EqualFold(state.State, "OPEN") {
			requeued, said, err := q.requeueUntouchedDrop(ctx)
			if err != nil || requeued {
				return err
			}
			says = said
		}
		q.outcome.Unresolved = fmt.Sprintf("the forge no longer holds the merge of pull request %d and has not made it (it reads %s); it is kept as it is and not asked for again.%s",
			attempt.PullRequest, strings.ToLower(nonEmpty(state.State, "unreported")), says)
		q.outcome.Dropped = true
	}
	return nil
}

// requeueUntouchedDrop asks for the candidate's merge once more where GitHub's
// own merge queue dropped it because its checks on the queue's merge commit
// failed only in tests the change does not touch: GitHub builds a fresh merge
// commit and runs its checks again. The further run is recorded on the attempt
// before the merge is asked for, and the request is the attempt's own merge
// mutation, made under the target's promotion lease after everything is read
// again (mutateTarget). A candidate is given one; any other drop returns the
// sentence its withdrawal carries.
func (q *queuePromotion) requeueUntouchedDrop(ctx context.Context) (requeued bool, says string, err error) {
	attempt := q.attempt()
	if q.p.Drops == nil || q.p.Checks == nil {
		return false, "", nil
	}
	changed, cerr := q.p.Lander.CandidatePaths(ctx, attempt.TargetBase, attempt.Candidate)
	unknown := ""
	if cerr != nil {
		unknown = "the paths the candidate changes could not be listed (" + oneline.Bound(cerr.Error(), 200) + ")"
	} else if len(changed) == 0 {
		unknown = "the candidate changes no path"
	}
	drop := readQueueDrop(ctx, q.p.Drops, q.p.Checks, attempt.PullRequest, changed, unknown, q.now())
	earlier := attempt.ForgeRerun
	says = queueDropSays(drop, earlier, attempt.Candidate)
	if !drop.Removed || !drop.Untouched || earlier != nil {
		// Removed is set only with a failed check read on the merge commit.
		q.outcome.CheckFailed = drop.Removed
		return false, says, nil
	}
	rerun := newQueueRerun(attempt.Candidate, drop, q.now())
	attempt.ForgeRerun = &rerun
	if err := q.save(); err != nil {
		attempt.ForgeRerun = nil
		return false, "", err
	}
	asked := len(q.attempt().Mutations)
	if err := q.mutateTarget(ctx, runstate.MergeQueueRequestMerge); err != nil {
		return true, "", err
	}
	attempt = q.attempt()
	settled := *attempt.ForgeRerun
	refused := ""
	switch {
	case len(attempt.Mutations) == asked:
		refused = nonEmpty(q.outcome.Refusal, q.outcome.Waiting, "the merge could not be asked for again")
	case attempt.Mutations[len(attempt.Mutations)-1].Settled == nil:
		refused = "GitHub's answer was not recorded"
	case attempt.Mutations[len(attempt.Mutations)-1].Settled.Result == runstate.MergeQueueMutationNotMade:
		refused = "GitHub would not take the merge again: " + attempt.Mutations[len(attempt.Mutations)-1].Settled.Detail
	}
	settleUntouchedRerun(&settled, oneline.Bound(refused, 400), q.now())
	attempt.ForgeRerun = &settled
	if err := q.save(); err != nil {
		return true, "", err
	}
	if q.outcome.Landed || q.attempt().Landed != nil {
		return true, "", nil
	}
	if refused != "" {
		q.outcome.Refusal, q.outcome.Waiting = "", ""
		q.outcome.CheckFailed = true
		return false, queueDropSays(drop, &settled, attempt.Candidate), nil
	}
	q.outcome.Waiting = fmt.Sprintf("GitHub's merge queue dropped pull request %d because its checks on the queue's merge commit failed only in tests the change does not touch (%s), so the harness queued the merge once more and GitHub runs its checks again on a fresh merge commit",
		attempt.PullRequest, drop.Checks.Tests.Describe())
	return true, "", nil
}

// readHeldChecks reads the checks of a merge the forge holds. A check that
// ended without judging the change is answered first (answerUnjudgedChecks);
// where that leaves the merge for the driver to withdraw, nothing more is
// read, and otherwise only the checks that did judge the change are weighed
// below. A failure confined to tests the change does not touch has the
// failing jobs run once more on the candidate, recorded on the attempt before
// GitHub is asked; any other failure, or one that fails again, is
// ChecksFailed, for the driver to withdraw at once. Checks that pass or are
// still running leave the merge waiting, and a reading that cannot be taken
// says nothing against it. A reading GitHub reports for any head but the
// candidate's commit, or for no head, is no evidence about the candidate: it
// runs nothing again and marks nothing failed, and the pass says it was
// ignored (otherHeadIgnored).
func (q *queuePromotion) readHeldChecks(ctx context.Context) error {
	if q.p.Checks == nil {
		return nil
	}
	attempt := q.attempt()
	reading, err := q.p.Checks.Checks(ctx, attempt.PullRequest, q.key.TargetBranch)
	if err != nil {
		q.outcome.Waiting += fmt.Sprintf("; its checks could not be read now (%s)", oneline.Bound(err.Error(), 300))
		return nil
	}
	if reading.HeadCommit != attempt.Candidate {
		q.outcome.Waiting += "; " + otherHeadIgnored(reading.HeadCommit, attempt.Candidate)
		return nil
	}
	if len(judgedOnly(reading).Failing) > 0 {
		q.outcome.CheckFailed = true
	}
	if err := q.answerUnjudgedChecks(ctx, reading); err != nil || q.outcome.Unjudged != "" {
		return err
	}
	reading = judgedOnly(reading)
	checks := recordedChecks(reading, q.now())
	if !checks.Red() {
		return nil
	}
	if checks.ChangeFails() {
		q.outcome.Waiting, q.outcome.ForgeHeldSince = "", nil
		q.outcome.ChecksFailed = fmt.Sprintf("GitHub's checks on pull request %d failed: %s.%s",
			attempt.PullRequest, checks.Describe(q.key.TargetBranch), forgeFailureWhose(checks))
		return nil
	}
	if rerun := attempt.ForgeRerun; rerun != nil && rerun.Awaiting(checks.HeadCommit, checks.FailingCheckRuns()) {
		q.outcome.Waiting = fmt.Sprintf("GitHub's checks on pull request %d failed only in tests the change does not touch, and GitHub is running the failing job once more on the candidate; the merge stays queued until that run ends", attempt.PullRequest)
		// GitHub reads the required check as failed until the run it was asked
		// for starts, and that failure is the one being run again.
		q.outcome.RequiredFailed = ""
		return nil
	}
	changed, err := q.p.Lander.CandidatePaths(ctx, attempt.TargetBase, attempt.Candidate)
	unknown := ""
	if err != nil {
		unknown = "the paths the candidate changes could not be listed (" + oneline.Bound(err.Error(), 200) + ")"
	} else if len(changed) == 0 {
		unknown = "the candidate changes no path"
	}
	judgment := judgeForgeTests(ctx, q.p.Checks, checks.Failing, changed, unknown)
	checks.Tests = &judgment
	if attempt.ForgeRerun != nil {
		rerun := *attempt.ForgeRerun
		checks.UntouchedRerun = &rerun
	}
	if untouchedRerunDue(checks, judgment) {
		rerun := newUntouchedRerun(checks, judgment, q.now())
		attempt.ForgeRerun = &rerun
		if err := q.save(); err != nil {
			attempt.ForgeRerun = nil
			return err
		}
		settled := rerun
		settleUntouchedRerun(&settled, askForgeRerun(ctx, q.p.Checks, checks), q.now())
		attempt = q.attempt()
		attempt.ForgeRerun = &settled
		if err := q.save(); err != nil {
			return err
		}
		checks.UntouchedRerun = &settled
		if settled.Asked() {
			q.outcome.Waiting = fmt.Sprintf("GitHub's checks on pull request %d failed only in tests the change does not touch (%s), so the harness asked GitHub to run the failing job once more on the candidate; the merge stays queued, and lands if that run passes",
				attempt.PullRequest, judgment.Describe())
			q.outcome.RequiredFailed = ""
			return nil
		}
	}
	q.outcome.Waiting, q.outcome.ForgeHeldSince = "", nil
	q.outcome.ChecksFailed = fmt.Sprintf("GitHub's checks on pull request %d failed: %s.%s",
		attempt.PullRequest, checks.Describe(q.key.TargetBranch), forgeFailureWhose(checks))
	return nil
}

// confirm establishes the landing the attempt's last mutation made. A merge
// asked of the forge is a landing only once the forge itself reports the pull
// request merged and the remote target holds it (confirmWith): the forge taking
// the request is not the merge. Until it reports that, nothing is recorded as
// landed and the next pass reads the pull request again.
func (q *queuePromotion) confirm(ctx context.Context) error {
	attempt := q.attempt()
	if !attempt.Path.ThroughForge() {
		held, err := q.p.Lander.TargetHolds(ctx, q.key.TargetBranch, attempt.Candidate)
		if err != nil {
			return fmt.Errorf("read whether %s holds the candidate: %w", q.key.TargetBranch, err)
		}
		if !held {
			q.outcome.Unresolved = fmt.Sprintf("%s was moved onto the candidate %s and no longer holds it", q.key.TargetBranch, attempt.Candidate)
			return nil
		}
		return q.land("", time.Time{})
	}
	state, err := q.p.Pipeline.Publisher.State(ctx, attempt.CandidateBranch)
	if err != nil {
		return fmt.Errorf("read pull request %d after its merge: %w", attempt.PullRequest,
			gitHubAway(fmt.Sprintf("reading pull request %d after its merge", attempt.PullRequest), err))
	}
	if !state.Merged {
		if strings.EqualFold(state.State, "CLOSED") {
			q.outcome.Unresolved = fmt.Sprintf("pull request %d was closed and GitHub does not report it merged, although its merge was asked for and accepted; nothing is recorded as landed", attempt.PullRequest)
			return nil
		}
		q.outcome.Waiting = fmt.Sprintf("GitHub accepted the merge of pull request %d and does not report it merged yet (it reads %s), so nothing is recorded as landed; the next pass reads it again",
			attempt.PullRequest, strings.ToLower(nonEmpty(state.State, "unreported")))
		return nil
	}
	return q.confirmWith(ctx, state.MergeCommit, state.MergedAt)
}

// confirmWith establishes on the remote target that the candidate itself
// landed, and names the forge's merge commit and merge time where it made one.
func (q *queuePromotion) confirmWith(ctx context.Context, mergeCommit string, mergedAt time.Time) error {
	attempt := q.attempt()
	remoteMerge, err := q.p.Lander.ConfirmRemoteTarget(ctx, gitworktree.Integration{
		TargetBranch: q.key.TargetBranch, TargetCommit: attempt.Candidate, PreviousTargetCommit: attempt.TargetBase,
	}, mergeCommit)
	if errors.Is(err, gitworktree.ErrRemoteTargetUnread) {
		// A fetch of the target that failed or was cut short says nothing about
		// whether the merge holds the candidate. It is waited out like any step
		// that could not reach GitHub where it is one, and otherwise the pass ends
		// waiting and the next one reads the target again; it is never a stop.
		step := fmt.Sprintf("fetching the remote %s to confirm it holds the candidate of pull request %d, which the forge reports merged", q.key.TargetBranch, attempt.PullRequest)
		if away, ok := gitHubAwayOK(step, err); ok {
			return away
		}
		q.outcome.Waiting, q.outcome.ForgeHeldSince = fmt.Sprintf("the forge reports pull request %d merged, and the remote %s could not be fetched to confirm it holds the candidate %s, so the next pass fetches it again: %v",
			attempt.PullRequest, q.key.TargetBranch, attempt.Candidate, err), nil
		return nil
	}
	if errors.Is(err, gitworktree.ErrRemoteTargetMismatch) {
		q.outcome.Unresolved = fmt.Sprintf("the forge reports pull request %d merged, and the remote %s, fetched and read, does not hold the candidate %s: %v",
			attempt.PullRequest, q.key.TargetBranch, attempt.Candidate, err)
		return nil
	}
	if err != nil {
		return fmt.Errorf("confirm the candidate reached the remote %s: %w", q.key.TargetBranch,
			gitHubAway("confirming the candidate reached "+q.key.TargetBranch+" on GitHub", err))
	}
	// The forge's own queue checks and has reviewed a combined commit of its
	// own making, and that commit — not the head handed to it — is what
	// landed. A landing the forge does not name is not recorded as one.
	if attempt.Path == runstate.MergeQueueLandThroughForgeQueue && remoteMerge == "" {
		q.outcome.Unresolved = fmt.Sprintf("the remote %s holds the change from pull request %d, and nothing names the combined commit the forge's merge queue landed it in; the landing is recorded once that commit is known",
			q.key.TargetBranch, attempt.PullRequest)
		return nil
	}
	if attempt.Path.ThroughForge() && attempt.Path != runstate.MergeQueueLandThroughForgeQueue && attempt.Landed == nil {
		// The merge is the one this attempt's candidate landed in; where the
		// forge left the candidate itself as the target's tip there is no
		// separate merge commit and the candidate is what is compared.
		merge := nonEmpty(remoteMerge, attempt.Candidate)
		_, _, filed := q.p.Pipeline.confirmMergeCommit(ctx, q.p.Lander, q.entry.WorkItemID, merge, attempt.TargetBase, attempt.Candidate, attempt.PullRequest)
		if filed != nil {
			q.outcome.Unreported = filed.Error()
		}
	}
	return q.land(remoteMerge, mergedAt)
}

// land records the confirmed landing: the attempt's own candidate, or, in the
// forge's queue, the combined commit the forge landed, with the forge's merge
// time where it gave one.
func (q *queuePromotion) land(remoteMerge string, mergedAt time.Time) error {
	attempt := q.attempt()
	landed := attempt.Candidate
	if attempt.Path == runstate.MergeQueueLandThroughForgeQueue {
		landed = remoteMerge
	}
	confirmed := q.now()
	if mergedAt.After(confirmed) {
		// A forge clock ahead of this machine's is not a merge in the future.
		mergedAt = confirmed
	}
	if !mergedAt.IsZero() {
		mergedAt = mergedAt.UTC()
	}
	attempt.Landed = &runstate.MergeQueueLanded{Commit: landed, RemoteMerge: remoteMerge, ConfirmedAt: confirmed, MergedAt: mergedAt}
	if person := q.personMerge; person != nil {
		attempt.Landed.ByPerson, attempt.Landed.MergedBy = true, strings.TrimSpace(person.MergedBy)
		attempt.Landed.NotMarkedReady = attempt.MarkedReady == nil
	}
	return q.save()
}

// observe settles a mutation an earlier process requested and never settled,
// from what the target, the candidate branch, and the forge show now. A
// result observation cannot establish leaves the mutation standing.
func (q *queuePromotion) observe(ctx context.Context, record runstate.MergeQueueMutationRecord) error {
	attempt := q.attempt()
	var result runstate.MergeQueueMutationResult
	var found string
	switch record.Mutation {
	case runstate.MergeQueueMoveTarget:
		target, err := q.p.Lander.TargetCommit(ctx, q.key.TargetBranch)
		if err != nil {
			return fmt.Errorf("read where %s stands: %w", q.key.TargetBranch, err)
		}
		held, err := q.p.Lander.TargetHolds(ctx, q.key.TargetBranch, attempt.Candidate)
		if err != nil {
			return fmt.Errorf("read whether %s holds the candidate: %w", q.key.TargetBranch, err)
		}
		if held {
			result, found = runstate.MergeQueueMutationDone, fmt.Sprintf("%s holds the candidate", q.key.TargetBranch)
		} else {
			result, found = runstate.MergeQueueMutationNotMade, fmt.Sprintf("%s is at %s and does not hold the candidate", q.key.TargetBranch, target)
		}
	case runstate.MergeQueuePushCandidate:
		published, exists, err := q.p.Lander.QueueCandidateBranchCommit(ctx, attempt.CandidateBranch)
		if err != nil {
			return fmt.Errorf("read where %s stands: %w", attempt.CandidateBranch,
				gitHubAway("reading whether the push to "+attempt.CandidateBranch+" arrived", err))
		}
		switch {
		case exists && published == attempt.Candidate:
			result, found = runstate.MergeQueueMutationDone, attempt.CandidateBranch+" carries the candidate"
		case (!exists && record.Expected == "") || (exists && published == record.Expected):
			// The branch is where it was before the push, so the push never
			// arrived; it is made again under its own compare-and-swap.
			result, found = runstate.MergeQueueMutationNotMade, attempt.CandidateBranch+" is where it was before the push"
		default:
			q.outcome.Unresolved = fmt.Sprintf("%s is at %q, which is neither the candidate nor what it held before the push", attempt.CandidateBranch, published)
			return nil
		}
	case runstate.MergeQueueOpenPullRequest:
		state, err := q.p.Pipeline.Publisher.State(ctx, attempt.CandidateBranch)
		if away, ok := gitHubAwayOK("reading whether the pull request for "+attempt.CandidateBranch+" was opened", err); ok {
			return away
		}
		if err != nil || state.Number == 0 {
			// Opening is asked again: the forge opens one request per branch and
			// finds the one it has, so asking twice opens nothing twice.
			result, found = runstate.MergeQueueMutationNotMade, "no pull request could be found for "+attempt.CandidateBranch
			break
		}
		attempt.PullRequest, attempt.PullRequestURL = state.Number, state.URL
		result, found = runstate.MergeQueueMutationDone, fmt.Sprintf("pull request %d carries %s", state.Number, attempt.CandidateBranch)
	case runstate.MergeQueueRequestMerge:
		state, err := q.p.Pipeline.Publisher.State(ctx, attempt.CandidateBranch)
		if away, ok := gitHubAwayOK(fmt.Sprintf("asking GitHub whether it merged pull request %d, whose merge was asked for and its answer never recorded", attempt.PullRequest), err); ok {
			return away
		}
		if err != nil {
			q.outcome.Unresolved = fmt.Sprintf("the merge of pull request %d was asked for and its answer never recorded, and the forge could not be asked what it did: %v", attempt.PullRequest, err)
			q.outcome.UnresolvedBy = err
			return nil
		}
		switch {
		case state.Merged:
			result, found = runstate.MergeQueueMutationDone, fmt.Sprintf("the forge merged pull request %d", attempt.PullRequest)
		case strings.EqualFold(state.State, "OPEN") && state.AutoMerge:
			result, found = runstate.MergeQueueMutationQueued, fmt.Sprintf("the forge holds the merge of pull request %d queued", attempt.PullRequest)
		default:
			result, found = runstate.MergeQueueMutationNotMade, fmt.Sprintf("pull request %d reads %s, neither merged nor queued", attempt.PullRequest, strings.ToLower(nonEmpty(state.State, "unreported")))
		}
	case runstate.MergeQueueFollowTarget:
		held, err := q.p.Lander.TargetHolds(ctx, q.key.TargetBranch, attempt.Candidate)
		if err != nil {
			return fmt.Errorf("read whether %s holds the candidate: %w", q.key.TargetBranch, err)
		}
		if held {
			result, found = runstate.MergeQueueMutationDone, q.key.TargetBranch+" holds the landed candidate"
		} else {
			result, found = runstate.MergeQueueMutationNotMade, q.key.TargetBranch+" has not followed the landing yet"
		}
	default:
		return fmt.Errorf("promotion attempt %d records a %s this build does not make", attempt.Number, record.Mutation)
	}
	q.landing.Recoveries = append(q.landing.Recoveries, runstate.MergeQueueRecovery{
		At: q.now(), Attempt: attempt.Number, Mutation: record.Mutation,
		Found: oneline.Fold(fmt.Sprintf("requested at %s and never settled: %s", record.RequestedAt.Format(time.RFC3339), found), 1500),
	})
	return q.settle(result, found, true)
}

// notMade decides what follows a mutation that was not made. One a process
// stopped before it reached anything is asked for again where that is the
// same request under the same key — a push under its compare-and-swap, a pull
// request the forge opens once per branch — and an attempt that has changed nothing yet is set aside
// instead, so the next is intended afresh under everything read again. A
// local move observed not made is drift where the target moved and an
// interruption where it did not. A push the remote refused is handed back as
// it is refused (refusedPush), so one found recorded not made and not handed
// back is either a push cut off before the remote answered, which an earlier
// build recorded as a refusal, or a refusal whose hand-back was never written
// down: it is asked for again once, and a refusal of that push is handed back.
// Asking again cannot push twice, because a candidate branch that already
// carries the candidate is not pushed to. Everything else — a merge neither
// made nor held, a push refused after the local target moved — is kept as it
// is and reported: deciding what it costs belongs to later work, and asking
// again here would be deciding it. The exception is a request that went
// unanswered while the queue was waiting for GitHub on this entry
// (mergequeuegithubwait.go): GitHub not being reachable is why, so it is asked
// for again, a direct merge by a fresh attempt and anything else in place. A
// merge asked for after the local target moved is asked for again in place.
func (q *queuePromotion) notMade(ctx context.Context, last runstate.MergeQueueMutationRecord) error {
	attempt := q.attempt()
	interrupted := last.Settled.Observed
	switch {
	case interrupted && q.gitHubWait != nil && last.Mutation == runstate.MergeQueuePushCandidate:
		// The queue was waiting for GitHub on this entry, which is why the
		// request went unanswered: now that GitHub answers and shows it not made,
		// it is asked for again in place (mergequeuegithubwait.go). A push is a
		// compare-and-swap, a pull request is opened once per branch, and a merge
		// names the candidate, so none of them is made twice.
		return q.pushCandidate(ctx)
	case interrupted && q.gitHubWait != nil && last.Mutation == runstate.MergeQueueOpenPullRequest:
		return q.openPullRequest(ctx)
	case interrupted && last.Mutation == runstate.MergeQueueRequestMerge && attempt.Path.MovesLocalTargetFirst():
		// The local target was moved and nothing takes that back, so the merge
		// is asked for in place, on this pass or a later one, with the limits a
		// candidate GitHub would not merge yet has.
		if err := q.mutateTarget(ctx, runstate.MergeQueueRequestMerge); err != nil || !q.notMergeable {
			return err
		}
		return q.awaitMergeable(ctx)
	case interrupted && q.gitHubWait != nil && last.Mutation == runstate.MergeQueueRequestMerge && attempt.Path == runstate.MergeQueueLandThroughPullRequest:
		// Set aside before anything is read again: the wait for GitHub ends with
		// this call whatever it meets, such as GitHub not being ready to merge
		// yet or the session being stopped, and the fresh attempt it leaves is
		// taken up by any later pass. It finds the candidate pushed and its pull
		// request open.
		return q.setAside(attempt, fmt.Sprintf("the merge asked for while GitHub could not be reached was not made (%s), so it is asked for again by a fresh attempt on the same candidate", last.Settled.Detail), false)
	case interrupted && q.gitHubWait != nil && last.Mutation == runstate.MergeQueueRequestMerge:
		return q.mutateTarget(ctx, runstate.MergeQueueRequestMerge)
	case !interrupted && last.Mutation == runstate.MergeQueuePushCandidate && attempt.Requests(runstate.MergeQueuePushCandidate) == 1:
		if !attempt.MovedTarget() {
			return q.setAside(attempt, fmt.Sprintf("the push of the candidate was recorded as not made (%s), which a push cut off before the remote answered also reads as, so it is asked for again",
				nonEmpty(last.Settled.Detail, "no reason was given")), false)
		}
		return q.pushCandidate(ctx)
	case interrupted && last.Mutation == runstate.MergeQueueMoveTarget:
		target, err := q.p.Lander.TargetCommit(ctx, q.key.TargetBranch)
		if err != nil {
			return fmt.Errorf("read where %s stands: %w", q.key.TargetBranch, err)
		}
		if target == attempt.TargetBase {
			return q.setAside(attempt, "the process that moved the target stopped before the target moved", false)
		}
		return q.driftUnderLease(ctx)
	case !interrupted && last.Mutation == runstate.MergeQueueMoveTarget:
		return q.driftUnderLease(ctx)
	case !interrupted && last.Mutation == runstate.MergeQueueRequestMerge && attempt.Path == runstate.MergeQueueLandThroughPullRequest && q.remoteMovedOff(ctx):
		// A direct merge GitHub refused, such as for a conflict, with the remote
		// target since found off the candidate's base: the target moved, and the
		// candidate is built again on it rather than kept for somebody to retry.
		return q.driftUnderLease(ctx)
	case interrupted && (last.Mutation == runstate.MergeQueuePushCandidate || last.Mutation == runstate.MergeQueueOpenPullRequest):
		if !attempt.MovedTarget() {
			return q.setAside(attempt, fmt.Sprintf("the process that asked for the %s stopped before it was made", last.Mutation), false)
		}
		if last.Mutation == runstate.MergeQueuePushCandidate {
			return q.pushCandidate(ctx)
		}
		return q.openPullRequest(ctx)
	}
	q.outcome.Unresolved = fmt.Sprintf("the %s of promotion attempt %d was not made (%s); it is kept as it is and not asked for again",
		last.Mutation, attempt.Number, nonEmpty(last.Settled.Detail, "no reason was given"))
	return nil
}

// recordCompletion follows a confirmed landing onto the local target and
// records the completion part by part.
func (q *queuePromotion) recordCompletion(ctx context.Context) error {
	attempt := q.attempt()
	if attempt.Path.ThroughForge() {
		// A follow observed not made is asked for again: it is a fast-forward
		// onto a landing already confirmed, so asking twice moves nothing twice.
		followed, recorded := attempt.Mutation(runstate.MergeQueueFollowTarget)
		if !recorded || followed.Settled.Result == runstate.MergeQueueMutationNotMade {
			if err := q.follow(ctx); err != nil {
				return err
			}
		}
	}
	attempt = q.attempt()
	// The landing is recorded on this record first, naming every entry the
	// candidate carried; then each other entry's turn in the queue is ended;
	// then each entry's run, and last each work item. They are separate writes,
	// and a later call makes only the parts still missing
	// (mergequeuelandedwith.go).
	if q.landing.Completion == nil {
		with, err := q.landedWith(attempt.Generation)
		if err != nil {
			return fmt.Errorf("read the entries the landed candidate of entry %d carried: %w", q.entry.Order, err)
		}
		q.landing.Completion = &runstate.MergeQueueCompletion{
			Attempt: attempt.Number, Path: attempt.Path, Generation: attempt.Generation, Binding: attempt.Binding,
			TargetBase: attempt.TargetBase, Landed: attempt.Landed.Commit, RemoteMerge: attempt.Landed.RemoteMerge,
			PullRequest: attempt.PullRequestURL, QueueAt: q.now(), With: with,
		}
		if err := q.save(); err != nil {
			return err
		}
	}
	completion := q.landing.Completion
	others, err := q.otherEntries(*completion)
	if err != nil {
		return err
	}
	if err := q.endOtherTurns(*completion, others); err != nil {
		return err
	}
	if completion.RunAt == nil {
		if err := q.recordRun(ctx, q.entry, *completion); err != nil {
			return err
		}
		at := q.now()
		completion.RunAt = &at
		if err := q.save(); err != nil {
			return err
		}
	}
	for index := range completion.With {
		other := &completion.With[index]
		if other.RunAt != nil {
			continue
		}
		if err := q.recordRun(ctx, others[other.EntryID], completionFor(*completion, q.entry, other.EntryID)); err != nil {
			return err
		}
		at := q.now()
		other.RunAt = &at
		if err := q.save(); err != nil {
			return err
		}
	}
	if completion.WorkItemAt == nil {
		// The work item is the one part of a completion read from the tracker,
		// so it is bounded, and one not recorded in time is said and left to
		// the next call rather than holding the queue (Promote). The other
		// entries' items are recorded first, so this entry's part is made last
		// and says every item was.
		for index := range completion.With {
			other := &completion.With[index]
			if other.WorkItemAt != nil {
				continue
			}
			if recorded, err := q.recordWorkItem(ctx, others[other.EntryID], completionFor(*completion, q.entry, other.EntryID), others); err != nil || !recorded {
				return err
			}
			at := q.now()
			other.WorkItemAt = &at
			if err := q.save(); err != nil {
				return err
			}
		}
		if recorded, err := q.recordWorkItem(ctx, q.entry, *completion, others); err != nil || !recorded {
			return err
		}
		// The forge is tidied before the completion is written whole, so a
		// process that stops between the two tidies again rather than never.
		if q.p.Retire != nil {
			if err := q.p.Retire.Retire(ctx, q.entry, *completion, *attempt); err != nil {
				q.outcome.Untidied = fmt.Sprintf("the change landed, and the forge was not tidied after it: %v", err)
			}
		}
		at := q.now()
		completion.WorkItemAt = &at
		if err := q.save(); err != nil {
			return err
		}
	}
	return nil
}

// follow fast-forwards the local target onto what the forge landed, under the
// promotion lease, because it moves the target. A checkout holding somebody's
// unsaved work holds the follow rather than losing the work; the landing
// stands, and reconciliation catches the target up later.
func (q *queuePromotion) follow(ctx context.Context) error {
	lease, err := q.p.Pipeline.Store.LeasePromotion(ctx, q.key.TargetBranch)
	if err != nil {
		return fmt.Errorf("wait for the turn to move %s onto the landing: %w", q.key.TargetBranch, err)
	}
	defer func() { _ = lease.Release() }()
	if err := q.request(runstate.MergeQueueFollowTarget, q.attempt().Candidate, ""); err != nil {
		return err
	}
	catchup, err := q.p.Lander.CatchUpTarget(ctx, q.key.TargetBranch)
	if err != nil {
		return fmt.Errorf("move %s onto what the forge landed: %w", q.key.TargetBranch,
			gitHubAway("fetching what GitHub landed on "+q.key.TargetBranch, err))
	}
	if catchup.Held != "" {
		return q.settle(runstate.MergeQueueMutationHeld, catchup.Held, false)
	}
	return q.settle(runstate.MergeQueueMutationDone, "", false)
}

// MergeQueueRunCompletion records a landing on the run and the work item the
// way a run's own promotion leaves them: the run carries its integration, and
// the item is settled as the run's landing claim and its approval say. Each
// asks first whether its record is already made, so asking again makes
// nothing twice.
type MergeQueueRunCompletion struct {
	Store   StateStore
	Tracker WorkTracker
	// ChildLinks writes a follow-up for each child its parent does not link to
	// once a document run's entry lands (childlinks.go). Nil writes none.
	ChildLinks *ChildLinkFollowUps
	// Now is the clock; nil is time.Now.
	Now func() time.Time
}

var _ MergeQueueCompletion = MergeQueueRunCompletion{}

func (c MergeQueueRunCompletion) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

// RecordRun writes the landing onto the run as its integration: the target
// moved from the candidate's base onto the commit that landed — the harness's
// candidate, or the forge queue's combined commit — and that commit is both
// the integration's source and its target, as a run's own fast-forward is. The
// run's approved head is inside it, which is what lets the run's branch and
// worktree be cleaned up on the proof a landed run's are.
func (c MergeQueueRunCompletion) RecordRun(ctx context.Context, entry runstate.MergeQueueEntry, completion runstate.MergeQueueCompletion, review *runstate.MergeQueueReviewEvidence) error {
	state, err := c.Store.Load(entry.RunID)
	if err != nil {
		return err
	}
	if state.Integration != nil && state.Integration.TargetCommit == completion.Landed &&
		(state.ChecksPassed == nil || !state.ChecksPassed.WholeLeftToQueue || state.ChecksPassed.WholeBy != "" || mergeQueueWholeBy(entry, completion) == "") {
		return nil
	}
	// The landing is confirmed on the target by the time this is recorded, and
	// the local target has followed it, so nothing about the run's integration
	// waits on a forge: it is recorded as settled, which is what leaves the
	// run's branch and worktree to the cleanup a landed run is owed. It is a
	// narrow update, so it keeps whatever else is on the run as stored.
	//
	// A run that left checking its change whole to the queue is told which of
	// the queue's checks stood in for it (mergequeuewhole.go); the update writes
	// it only onto such a run.
	// A change that landed in one candidate with others names them, so its run
	// says what else the same merge carried.
	var landedWith []runstate.IntegrationLandedWith
	for _, other := range completion.With {
		landedWith = append(landedWith, runstate.IntegrationLandedWith{EntryID: other.EntryID, RunID: other.RunID, WorkItemID: other.WorkItemID})
	}
	recorded, err := c.Store.Update(ctx, entry.RunID, runstate.IntegrationRecorded{
		Integration: runstate.Integration{
			TargetBranch:         entry.TargetBranch,
			SourceCommit:         completion.Landed,
			TargetCommit:         completion.Landed,
			PreviousTargetCommit: completion.TargetBase,
			LandedWith:           landedWith,
		},
		WholeBy:         mergeQueueWholeBy(entry, completion),
		CandidateReview: review,
		At:              c.now(),
	})
	if err != nil {
		return err
	}
	// A document's landing writes a follow-up for each child a parent does not
	// link to. It never stops the landing: what could not be written is noted on
	// the document's work item (childlinks.go).
	c.ChildLinks.documentLandedNoting(ctx, c.Tracker, recorded)
	return nil
}

// resolvedApproval is the review that approved the landed candidate for an
// entry with a resolved head, which is that resolution's only review, and nil
// for every other entry. The candidate's generations are on the record of the
// entry whose landing this call makes, which entry may have landed with.
func (q *queuePromotion) resolvedApproval(entry runstate.MergeQueueEntry, completion runstate.MergeQueueCompletion) (*runstate.MergeQueueReviewEvidence, error) {
	if entry.ResolvedHead == "" {
		return nil, nil
	}
	generations, err := q.p.Queue.Generations(q.key, q.entry.EntryID)
	if err != nil {
		return nil, err
	}
	for _, generation := range generations {
		if generation.Number != completion.Generation {
			continue
		}
		if review := generation.Review; review != nil && review.FinishedAt != nil && review.Decision == runstate.ReviewApprove && review.Problem == "" {
			approval := *review
			return &approval, nil
		}
	}
	return nil, fmt.Errorf("no approving review of generation %d is recorded for entry %s, whose resolved head %s has no other review", completion.Generation, entry.EntryID, entry.ResolvedHead)
}

// RecordWorkItem settles the item on the landing as a run's own settlement
// does: it is closed only where the change discharges it — the developer's
// landing claim and the reviewer's approval of the change both saying so, read
// from the run's durable record — and is otherwise put back as the claim
// says. The candidate's own review authorized the landing; it says nothing
// about whether the change finishes the item. An item already where the run
// calls for is left alone.
func (c MergeQueueRunCompletion) RecordWorkItem(ctx context.Context, entry runstate.MergeQueueEntry, completion runstate.MergeQueueCompletion) error {
	reason := fmt.Sprintf("Reviewed by Yoyodyne run %s and landed on %s through the merge queue as %s, the candidate whose checks and independent review authorized it.",
		entry.RunID, entry.TargetBranch, completion.Landed)
	if completion.Path == runstate.MergeQueueLandThroughForgeQueue {
		reason = fmt.Sprintf("Reviewed by Yoyodyne run %s at %s and landed on %s by the forge's merge queue as %s, the combined commit that queue required the project's checks and an independent approval of before landing it.",
			entry.RunID, entry.Head(), entry.TargetBranch, completion.Landed)
	}
	reason += landedWithSentence(completion.With)
	return c.settleLandedItem(ctx, entry, completion.Landed, reason)
}

// settleLandedItem settles the item of a change that landed as landed, and
// closes it with reason, where the run's landing claim and approval discharge
// it (RecordWorkItem).
func (c MergeQueueRunCompletion) settleLandedItem(ctx context.Context, entry runstate.MergeQueueEntry, landed, reason string) error {
	state, err := c.Store.Load(entry.RunID)
	if err != nil {
		return err
	}
	item, err := c.Tracker.Show(ctx, entry.WorkItemID)
	if err != nil {
		return err
	}
	if itemSettled(state, item.Status) {
		return nil
	}
	if !state.Discharges() {
		settled, err := settleUndischarged(ctx, c.Tracker, state)
		if err != nil {
			return fmt.Errorf("put back the work item run %s did not discharge: %w", entry.RunID, err)
		}
		if reflect.DeepEqual(settled, state) {
			return nil
		}
		settled.UpdatedAt = c.now()
		return c.Store.Save(settled)
	}
	if awaitsTeamMerge(state) {
		// Landed on the target branch, not yet on the team's: the item stays
		// claimed and the run records the wait (teammerge.go).
		if err := recordTeamMergeWait(ctx, c.Tracker, &state, landed, c.now()); err != nil {
			return err
		}
		if state.TeamMerge == nil {
			return nil
		}
		_, err := c.Store.Update(ctx, entry.RunID, runstate.TeamMergeAwaited{Wait: *state.TeamMerge, At: c.now()})
		return err
	}
	_, err = c.Tracker.Complete(ctx, entry.WorkItemID, reason)
	return err
}
