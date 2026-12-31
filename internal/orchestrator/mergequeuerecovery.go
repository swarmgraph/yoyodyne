package orchestrator

// The merge queue's withdrawal and failure recovery: section 9,
// "Failure, withdrawal, recovery and switching off", of
// docs/designs/merge-queue-design.md, for the harness's own
// queue.
//
// Withdrawal comes first because everything else depends on it. A merge the
// forge holds queued lands the candidate the moment the forge's own
// requirements are met, so before the change is handed to repair — whose next
// head is a change no reviewer has seen — the merge is taken back with the
// operation every other hand-back uses (DisableAutoMerge: auto-merge off, then
// out of the forge's queue). The withdrawal is written down before the forge
// is asked, and settled only from the pull request's own state afterwards:
// confirmed where the forge answered and the request is still unmerged, landed
// where it merged first. Anything else — a refusal, an answer that does not
// say, a request that cannot be read — leaves the withdrawal standing, and
// while it stands nothing rewrites the change's head, hands it back, or admits
// it again (runstate's MergeQueueLanding.HeadRewriteRefusal). A later call
// reads the pull request before asking again, so a landing that raced the
// withdrawal is completed through the promotion's own confirmed-landing path,
// once, and never replayed as fresh work.
//
// Recovery then reads what the failed candidate says. Its generation keeps its
// base, its heads in order, its binding, its check results and its review, and
// nothing here removes any of them. A failure is the change's own only where
// the evidence is whole: every configured check ran to its own end, or the
// reviewer answered. A check or review that judged nothing is infrastructure;
// a target that moved is drift; a check the target is already known red on —
// an unfinished item a red landing filed for the same check on the same branch
// — is the target's, and the entry waits on that item rather than filing
// another; evidence that cannot be read says nothing either way. None of those
// is charged to the run, and none ends the entry's turn: the worker builds
// again on drift, runs the stage again after an infrastructure failure, and
// promotes nothing on unreadable evidence.
//
// A candidate defect ends the entry's turn with a handback naming the failed
// generation and the run's saved change. The run's own repair counters decide
// what follows, read and never granted: a run with attempts left is handed the
// failure for its repair, the same run with its same branch; one with none
// left is recorded exhausted, with its work kept, for the development manager.
// Either is handed to the run the way a red queued merge's change is
// (MergeQueueRunHandback): the failure and a blocker go on the run and the
// item, and the run goes on the docket, where the existing repair
// continuation carries the repair out on the same run and session.
//
// A merge withdrawn for anything other than a defect — a merge the forge
// dropped or held past triage.stuck_merge_age (the driver asks for that
// withdrawal), an entry moving to the other queue mode — releases the entry
// (release): its turn ends, so it never stands at the head of the queue
// refusing every entry behind it. A transfer admits the change again in the
// other mode; any other release is handed back to its run like a defect's,
// with the change kept: for the development manager where its candidate's checks
// failed, which the withdrawal records as it is intended
// (MergeQueueWithdrawal.NextMover), and otherwise for the harness to resume from
// its kept commit (resumesFromKeptCommit).
// A candidate combining more than one head is not handed to any one of them:
// a forge annotation or log naming one head is evidence, not proof that head
// caused the failure. Restarting changes none of it — the handback is written
// once and read back, and the counters are the run's durable record.
//
// The harness's queue does not run the target's own checks, so a check that
// fails on a candidate is run once more on the target at the candidate's base
// (the worker's checkBase), and the failure is the change's only where the
// base passes it. Where the base fails it too the failure is the target's and
// charges nothing; where the base's result is not known yet the failure is
// read as saying nothing either way until it is.
//
// The forge's own queue builds and checks its own combined commit, and its
// failures are read from the forge's account of that commit; recovering an
// entry admitted there is not done here.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// MergeQueueWithdrawer takes back a merge the forge holds for a pull request:
// auto-merge off, and the request out of the forge's merge queue. It refuses
// rather than reporting done where it cannot tell whether the queue still holds
// the request. It is satisfied by publish.GitHub.
type MergeQueueWithdrawer interface {
	DisableAutoMerge(ctx context.Context, number int) error
}

// MergeQueueRepair hands a defective candidate's run back: the same run, its
// saved change, and the failure as the handback records it, for a repair or,
// where the run's budget is spent, for the development manager to decide on.
// It charges nothing itself — the run's repair loop records its attempt as
// every repair does — and must hand the run back once however often it is
// asked, because a process can stop after handing it back and before that is
// written down. MergeQueueRunHandback is the harness's.
//
// HandBack answers what became of the change, and answers the same when asked
// again. The queue's own step writes that on its record of the entry
// (queuePromotion.handBack); neither function here does.
type MergeQueueRepair interface {
	HandBack(ctx context.Context, entry runstate.MergeQueueEntry, handback runstate.MergeQueueHandback) (runstate.MergeQueueHandbackBecame, error)
	// Report puts a handback no single run can take up — a candidate no one
	// head answers for, or a run that no longer has what a repair continues
	// from — on the development manager's docket, once however often it is
	// asked, so what became of the change is always that she was given it. A
	// handback its run's record refused (IsSetAside) is reported the same way,
	// saying why it was set aside.
	Report(ctx context.Context, entry runstate.MergeQueueEntry, handback runstate.MergeQueueHandback) error
}

// MergeQueueRecovery is what one call to Recover found and did.
type MergeQueueRecovery struct {
	// Entry is the entry recovered, and zero when the queue has none unfinished.
	Entry runstate.MergeQueueEntry
	// Failure is what the entry's newest candidate says, and zero where it has
	// not failed.
	Failure MergeQueueFailure
	// Withdrawal is the withdrawal a candidate defect waited on, as far as it
	// went.
	Withdrawal MergeQueuePromotion
	// Handback is the entry handed back, where it was.
	Handback *runstate.MergeQueueHandback
}

// MergeQueueFailure is a failed candidate read for what it says.
type MergeQueueFailure struct {
	Class runstate.MergeQueueFailureClass
	// Generation is the candidate's generation, and zero where none could be
	// read.
	Generation runstate.MergeQueueGeneration
	// Check is the configured check the failure is about, where it is one.
	Check string
	// Attributed is a defect the evidence ties to the change of a single head.
	Attributed bool
	// WaitsOn is the unfinished item a target failure waits on.
	WaitsOn string
	// Mover is who moves next.
	Mover  ownership.Mover
	Reason string
	// Review is the candidate's review, where its verdict is what failed.
	Review *runstate.ReviewBefore
	// FailedCheck is the check that ran to its end and failed, with its failing
	// tests and the end of its output, where one is what failed and its record
	// keeps them.
	FailedCheck *runstate.MergeQueueFailedCheck
	// BasePassed is a check failure on the candidate whose check passed on the
	// target at the candidate's base (runstate.MergeQueueHandback.BasePassed).
	BasePassed bool
	// RefusedEntries are the entries of a candidate of several that its review
	// refused by name, which are handed back and no other
	// (mergequeuerefusedentries.go). It is empty for every other failure.
	RefusedEntries []runstate.MergeQueueCandidateEntry
}

// MergeQueueFailureEvidence is what a failed candidate is classified from.
type MergeQueueFailureEvidence struct {
	Generations []runstate.MergeQueueGeneration
	// ReadErr is the generations record failing to read.
	ReadErr error
	// Configured is the checks the project configures now.
	Configured runstate.MergeQueueCheckConfiguration
	// SuspectedHeads are heads a forge annotation or log names as the cause.
	// They are recorded in the reason and never attribute the failure.
	SuspectedHeads []string
	// TargetRed answers whether an unfinished item already records the target
	// red on a check, and names it.
	TargetRed func(check string) (string, error)
}

// ClassifyMergeQueueFailure reads the newest generation for what its failure
// says, and reports false where it has not failed: no candidate yet, one still
// being verified, or one that earned its gate.
func ClassifyMergeQueueFailure(evidence MergeQueueFailureEvidence) (MergeQueueFailure, bool, error) {
	if evidence.ReadErr != nil {
		return MergeQueueFailure{
			Class: runstate.MergeQueueUnreadableEvidence, Mover: ownership.MoverHarness,
			Reason: fmt.Sprintf("the candidate's evidence could not be read, so it says nothing either way and nothing is promoted on it: %v", evidence.ReadErr),
		}, true, nil
	}
	if len(evidence.Generations) == 0 {
		return MergeQueueFailure{}, false, nil
	}
	generation := evidence.Generations[len(evidence.Generations)-1]
	failure := MergeQueueFailure{Generation: generation, Mover: ownership.MoverHarness}
	switch invalidated := generation.Invalidated; {
	case invalidated != nil && invalidated.Reason == runstate.MergeQueueTargetMoved:
		failure.Class = runstate.MergeQueueTargetDrift
		failure.Reason = fmt.Sprintf("%s moved off generation %d's base %s to %s; the entry is built again on it and verified from nothing, and nothing is charged for it",
			generation.TargetBranch, generation.Number, generation.TargetBase, nonEmpty(invalidated.ObservedTarget, "a commit not recorded"))
		return failure, true, nil
	case invalidated != nil && invalidated.Reason == runstate.MergeQueueBaseNotLanded:
		failure.Class = runstate.MergeQueueTargetDrift
		failure.Reason = fmt.Sprintf("generation %d was built ahead on %s, the candidate of the entry before it, and %s is at %s instead, so it can never land; the entry is built again on the target and verified from nothing, and nothing is charged for it",
			generation.Number, generation.TargetBase, generation.TargetBranch, nonEmpty(invalidated.ObservedTarget, "a commit not recorded"))
		return failure, true, nil
	case invalidated != nil:
		// A changed check configuration or a lost candidate commit says nothing
		// about the change: the entry is verified again on a fresh candidate.
		failure.Class = runstate.MergeQueueInfrastructureFailure
		failure.Reason = fmt.Sprintf("generation %d stopped being promotable (%s), which says nothing about the change; the entry is built again and verified from nothing, and nothing is charged for it", generation.Number, invalidated.Reason)
		return failure, true, nil
	case !generation.Checks.Same(evidence.Configured):
		failure.Class = runstate.MergeQueueInfrastructureFailure
		failure.Reason = fmt.Sprintf("generation %d was verified by checks the project no longer configures, which says nothing about the change; it is verified again under the checks configured now, and nothing is charged for it", generation.Number)
		return failure, true, nil
	}
	if generation.Gate(evidence.Configured) == nil {
		return MergeQueueFailure{}, false, nil
	}
	// A candidate the protected-path gate refuses is the change's: it touches
	// paths its work item does not grant, as a run's own refused change does.
	if paths := generation.Paths; paths != nil && paths.Binding == generation.Binding() && len(paths.Refused) > 0 {
		failure.Reason = fmt.Sprintf("generation %d's candidate changes protected paths its work item does not grant (%s)", generation.Number, strings.Join(paths.Refused, ", "))
		return defect(failure, generation, evidence.SuspectedHeads), true, nil
	}
	checksRun := generation.CheckRun
	switch {
	case checksRun == nil || checksRun.FinishedAt == nil:
		return MergeQueueFailure{}, false, nil
	case checksRun.Binding != generation.Binding() || len(checksRun.Results) > len(generation.Checks.Commands):
		failure.Class = runstate.MergeQueueUnreadableEvidence
		failure.Reason = fmt.Sprintf("generation %d's check record is not whole for its candidate, so it says nothing either way", generation.Number)
		return failure, true, nil
	case checksRun.Problem != "":
		failure.Class = runstate.MergeQueueInfrastructureFailure
		failure.Reason = fmt.Sprintf("generation %d's checks judged nothing (%s); the checks that had not passed are run again on the same candidate, and nothing is charged for it", generation.Number, checksRun.Problem)
		return failure, true, nil
	}
	for index, result := range checksRun.Results {
		switch {
		case result.Command != generation.Checks.Commands[index]:
			failure.Class = runstate.MergeQueueUnreadableEvidence
			failure.Reason = fmt.Sprintf("generation %d records %q where %q is configured, so its checks say nothing either way", generation.Number, result.Command, generation.Checks.Commands[index])
			return failure, true, nil
		case result.CouldNotRun != "":
			failure.Class, failure.Check = runstate.MergeQueueInfrastructureFailure, result.Command
			failure.Reason = fmt.Sprintf("%s could not run on generation %d's candidate (%s), so it judged nothing; it is run again, and nothing is charged for it", result.Command, generation.Number, result.CouldNotRun)
			return failure, true, nil
		case result.Passed:
			continue
		}
		failure.Check = result.Command
		if evidence.TargetRed != nil {
			item, err := evidence.TargetRed(result.Command)
			if err != nil {
				return MergeQueueFailure{}, false, fmt.Errorf("read whether %s is already known red on %s: %w", result.Command, generation.TargetBranch, err)
			}
			if item != "" {
				failure.Class, failure.WaitsOn = runstate.MergeQueueTargetFailure, item
				failure.Reason = fmt.Sprintf("%s fails on generation %d's candidate, and %s already records %s red on that check; the entry waits on that item, is built again once the target moves, and nothing is charged for it",
					result.Command, generation.Number, item, generation.TargetBranch)
				return failure, true, nil
			}
		}
		// A check that ran to its own end and failed is the change's only where
		// the target is known to pass the same check at the candidate's base: the
		// harness's queue runs no checks of the target's own, so a target already
		// red fails every candidate built on it.
		base := generation.BaseCheck
		about := base.Settled() && base.Command == result.Command && base.Base == generation.TargetBase && base.Binding == generation.Binding()
		switch {
		case !about:
			failure.Class = runstate.MergeQueueUnreadableEvidence
			failure.Reason = fmt.Sprintf("%s failed on generation %d's candidate, and whether %s passes it at the candidate's base %s is not known yet; nothing is charged until it is",
				result.Command, generation.Number, generation.TargetBranch, generation.TargetBase)
			return failure, true, nil
		case !base.Passed:
			failure.Class, failure.WaitsOn = runstate.MergeQueueTargetFailure, base.RedItem
			failure.Reason = fmt.Sprintf("%s fails on generation %d's candidate and on %s at its base %s too, so the failure is the target's; the entry waits on the target moving%s, and nothing is charged for it",
				result.Command, generation.Number, generation.TargetBranch, generation.TargetBase, waitsOnItem(base.RedItem))
			return failure, true, nil
		}
		failure.Reason = fmt.Sprintf("%s failed on generation %d's candidate, %s at %s with %s merged onto it, and passes on %s at that base",
			result.Command, generation.Number, generation.TargetBranch, generation.TargetBase, strings.Join(generation.Heads, ", "), generation.TargetBranch)
		failure.BasePassed = true
		// The failing tests the project's reading named go with it, each with
		// its directory and whether the change touches it, so whoever the change
		// is handed back to is told which tests failed rather than only which
		// check; the check's details, its output included, go whole on the
		// hand-back (decide).
		tests := result.FailingTests
		if result.Failure != nil {
			failure.FailedCheck = result.Failure
			if described := result.Failure.DescribeTests(); described != "" {
				tests = described
			}
		}
		if tests != "" {
			failure.Reason += ". " + strings.TrimSuffix(tests, ".")
		}
		return defect(failure, generation, evidence.SuspectedHeads), true, nil
	}
	if len(checksRun.Results) != len(generation.Checks.Commands) {
		failure.Class = runstate.MergeQueueUnreadableEvidence
		failure.Reason = fmt.Sprintf("%d of generation %d's %d configured checks have a result, and none of them failed, so the checks say nothing either way",
			len(checksRun.Results), generation.Number, len(generation.Checks.Commands))
		return failure, true, nil
	}
	if failure, failed := forgeFailure(failure, generation, evidence.SuspectedHeads); failed {
		return failure, true, nil
	}
	verdict := generation.Review
	switch {
	case verdict == nil || verdict.FinishedAt == nil:
		return MergeQueueFailure{}, false, nil
	case len(generation.Checks.ForgeChecks) > 0 && verdict.Problem == "" && verdict.Decision == "approve":
		// Approved, with the forge's checks still to finish: it has not failed.
		return MergeQueueFailure{}, false, nil
	case verdict.Binding != generation.Binding():
		failure.Class = runstate.MergeQueueUnreadableEvidence
		failure.Reason = fmt.Sprintf("generation %d's review was recorded against another candidate, so it says nothing either way", generation.Number)
		return failure, true, nil
	case verdict.Problem != "":
		failure.Class = runstate.MergeQueueInfrastructureFailure
		failure.Reason = fmt.Sprintf("generation %d's review reached no verdict (%s); it is asked again, and nothing is charged for it", generation.Number, verdict.Problem)
		return failure, true, nil
	case verdict.Decision == "" || strings.TrimSpace(verdict.SessionID) == "" || generation.AuthoredBy(verdict.SessionID):
		failure.Class = runstate.MergeQueueUnreadableEvidence
		failure.Reason = fmt.Sprintf("generation %d's review is not an independent verdict a failure can be read from", generation.Number)
		return failure, true, nil
	}
	failure.Reason = fmt.Sprintf("the independent reviewer decided %q on generation %d's candidate, %s at %s with %s merged onto it: %s",
		verdict.Decision, generation.Number, generation.TargetBranch, generation.TargetBase, strings.Join(generation.Heads, ", "), nonEmpty(verdict.Summary, "no summary was given"))
	failure.Review = &runstate.ReviewBefore{Decision: verdict.Decision, Summary: verdict.Summary, ReviewedCommit: generation.Candidate, Findings: verdict.Findings}
	// A review that refused named entries of a candidate of several says which
	// changes failed, so the failure is theirs alone.
	refused, err := generation.RefusedCandidateEntries()
	if err != nil {
		failure.Class, failure.Review = runstate.MergeQueueUnreadableEvidence, nil
		failure.Reason = fmt.Sprintf("generation %d's review refuses entries that cannot be read against its candidate (%v), so it says nothing either way", generation.Number, err)
		return failure, true, nil
	}
	if len(refused) > 0 {
		failure.Class, failure.Attributed, failure.Mover = runstate.MergeQueueCandidateDefect, true, ownership.MoverOf(domain.RoleDeveloper)
		failure.RefusedEntries = refused
		failure.Reason = fmt.Sprintf("the independent reviewer refused %d of the %d changes in generation %d's candidate by name, %s; %s: %s",
			len(refused), len(generation.Entries), generation.Number, runstate.DescribeCandidateEntries(refused), generation.CandidateSays(), nonEmpty(verdict.Summary, "no summary was given"))
		return failure, true, nil
	}
	return defect(failure, generation, evidence.SuspectedHeads), true, nil
}

func waitsOnItem(item string) string {
	if item == "" {
		return ""
	}
	return ", recorded as " + item
}

// defect finishes a failure the evidence shows is the candidate's. A
// candidate of one head is that head on that base, so the failure is the
// change's; one combining several is the combination's, and a head an
// annotation or a log names is recorded as suspected and attributes nothing.
func defect(failure MergeQueueFailure, generation runstate.MergeQueueGeneration, suspected []string) MergeQueueFailure {
	failure.Class = runstate.MergeQueueCandidateDefect
	failure.Attributed = len(generation.Heads) == 1
	failure.Mover = ownership.MoverOf(domain.RoleDeveloper)
	if !failure.Attributed {
		failure.Mover = ownership.MoverDevelopmentManager
		failure.Reason += "; the candidate combines more than one head, and nothing attributes the failure to one of them"
		if says := generation.CandidateSays(); says != "" {
			failure.Reason += "; " + says
		}
	}
	if len(suspected) > 0 {
		failure.Reason += fmt.Sprintf("; the forge's account names %s, which is evidence of where to look and not proof of the cause", strings.Join(suspected, ", "))
	}
	return failure
}

// Withdraw takes back whatever the queue asked the forge for on an entry's
// behalf, so the change can be handed to repair, have its head rewritten, or
// move to another mode without the old request landing it. It reports
// Withdrawn once nothing can land the change; Landed where the merge landed
// first, which is completed exactly as any confirmed landing is; and
// Unresolved, with the withdrawal left standing, where the forge's answer did
// not settle it. It refuses an entry whose local target was already moved,
// because no withdrawal takes that back.
func (p MergeQueuePromoter) Withdraw(ctx context.Context, key runstate.MergeQueueKey, entryID, reason string) (MergeQueuePromotion, error) {
	return p.withdrawAndRelease(ctx, key, entryID, reason, ownership.MoverHarness)
}

// WithdrawFailedChecks is Withdraw for a merge whose checks on the candidate
// failed. A failing check may be the change's own, so the entry is released
// naming the development manager as the one who moves next, and its run is
// stopped for her decision rather than resumed by itself from its kept commit
// (resumesFromKeptCommit).
func (p MergeQueuePromoter) WithdrawFailedChecks(ctx context.Context, key runstate.MergeQueueKey, entryID, reason string) (MergeQueuePromotion, error) {
	return p.withdrawAndRelease(ctx, key, entryID, reason, ownership.MoverDevelopmentManager)
}

// withdrawAndRelease withdraws the entry's merge and releases the entry,
// naming mover as who moves next.
func (p MergeQueuePromoter) withdrawAndRelease(ctx context.Context, key runstate.MergeQueueKey, entryID, reason string, mover ownership.Mover) (MergeQueuePromotion, error) {
	if err := p.validate(); err != nil {
		return MergeQueuePromotion{}, err
	}
	if strings.TrimSpace(reason) == "" {
		return MergeQueuePromotion{}, errors.New("a withdrawal says why it is made")
	}
	worker, held, err := p.Queue.LeaseWorker(ctx, key)
	if err != nil {
		return MergeQueuePromotion{}, err
	}
	if !held {
		return MergeQueuePromotion{}, ErrMergeQueueWorkerBusy
	}
	defer func() { _ = worker.Release() }()
	entry, landing, err := p.entry(key, entryID)
	if err != nil {
		return MergeQueuePromotion{}, err
	}
	q := &queuePromotion{p: p, worker: worker, key: key, entry: entry, landing: landing}
	q.outcome.Entry = entry
	if waiting, err := q.waitingOnGitHub(ctx); err != nil || waiting {
		return q.result(), err
	}
	what := "its queued merge was withdrawn: "
	if attempt := q.attempt(); attempt != nil && attempt.SetAside == nil {
		if _, asked := attempt.Mutation(runstate.MergeQueueRequestMerge); !asked {
			// A candidate GitHub would not merge directly had no merge asked for
			// (mergeReadiness), so there was nothing queued to take back.
			what = withdrawnUnaskedLead
		}
	}
	if err := q.settleGitHub(ctx, q.withdraw(ctx, reason, mover)); err != nil || !q.outcome.Withdrawn {
		return q.result(), err
	}
	return q.result(), q.release(what+reason, "", mover)
}

// withdrawnUnaskedLead opens the reason an entry is released with where GitHub
// would not merge its candidate directly and no merge was asked for, which is
// how releasedAfterWithdrawal tells it from an entry nothing withdrew.
const withdrawnUnaskedLead = "it was withdrawn before any merge was asked for: "

// release ends the turn of an entry whose merge was withdrawn for something
// other than a defect, so it neither stands at the head of the queue refusing
// every later entry nor is asked for again. Whatever
// asked for the withdrawal — a head to rewrite, a move to the other queue
// mode, a merge the forge could not make — admits the change again. An entry already handed
// back keeps what it was given. mover is who moves next: the harness for a
// release that says nothing about the change, which its run then resumes from
// its kept commit by itself (resumesFromKeptCommit), and the development
// manager for one whose candidate's checks failed. A withdrawal that recorded
// the development manager as who decides next is released to her whatever the
// caller names, since the caller may be a later call that only finished it.
func (q *queuePromotion) release(why string, transferTo runstate.MergeQueueMode, mover ownership.Mover) error {
	if !q.landing.Waiting() {
		return nil
	}
	if refusal := q.landing.HeadRewriteRefusal(); refusal != "" {
		return fmt.Errorf("merge queue entry %d cannot be released: %s", q.entry.Order, refusal)
	}
	if attempt := q.attempt(); transferTo == "" && attempt != nil && attempt.Withdrawal != nil && attempt.Withdrawal.NextMover != "" {
		mover = attempt.Withdrawal.NextMover
	}
	follows := "; the entry leaves the queue, and its change goes back to its run, kept"
	switch {
	case transferTo != "":
		follows = fmt.Sprintf("; the entry leaves this queue to be admitted to the %s queue", modeName(transferTo))
	case mover == ownership.MoverDevelopmentManager:
		follows += " for the development manager to decide on"
	}
	q.landing.Handback = &runstate.MergeQueueHandback{
		At: q.now(), Continuation: runstate.MergeQueueReleased, Mover: mover,
		Reason:       oneline.Fold(why+follows, 1500),
		ApprovedHead: q.entry.ApprovedHead, ResolvedHead: q.entry.ResolvedHead, TransferTo: transferTo,
	}
	if err := q.save(); err != nil {
		q.landing.Handback = nil
		return err
	}
	return nil
}

// withdrawalMover is what a withdrawal records of who moves next: the
// development manager, or nothing where the harness does.
func withdrawalMover(mover ownership.Mover) ownership.Mover {
	if mover == ownership.MoverDevelopmentManager {
		return mover
	}
	return ""
}

// entry is one admitted entry and its landing record.
func (p MergeQueuePromoter) entry(key runstate.MergeQueueKey, entryID string) (runstate.MergeQueueEntry, runstate.MergeQueueLanding, error) {
	entries, err := p.Queue.Entries(key)
	if err != nil {
		return runstate.MergeQueueEntry{}, runstate.MergeQueueLanding{}, err
	}
	for _, entry := range entries {
		if entry.EntryID != entryID {
			continue
		}
		landing, found, err := p.Queue.Landing(key, entryID)
		if err != nil {
			return entry, runstate.MergeQueueLanding{}, err
		}
		if !found {
			landing = runstate.NewMergeQueueLanding(entry)
		}
		return entry, landing, nil
	}
	return runstate.MergeQueueEntry{}, runstate.MergeQueueLanding{}, fmt.Errorf("the merge queue for %s admits no entry %s", key.TargetBranch, entryID)
}

func (q *queuePromotion) result() MergeQueuePromotion {
	if attempt, ok := q.landing.Current(); ok {
		q.outcome.Attempt = attempt
		q.outcome.Landed = attempt.Landed != nil
	}
	q.outcome.Completed = q.landing.Completion != nil && q.landing.Completion.Whole()
	q.outcome.PassedOver = q.landing.PassedOver
	return q.outcome
}

// maxMergeQueueWithdrawSteps bounds the steps one withdrawal takes: an
// unsettled mutation observed, the merge withdrawn or found landed, and the
// landing completed.
const maxMergeQueueWithdrawSteps = 6

// withdraw's mover is who moves next once the merge is withdrawn, and is written
// on the withdrawal as it is intended, so a release recorded by a later call
// names the same one (release).
func (q *queuePromotion) withdraw(ctx context.Context, reason string, mover ownership.Mover) error {
	for step := 0; step < maxMergeQueueWithdrawSteps; step++ {
		if q.landing.Completion != nil {
			return q.recordCompletion(ctx)
		}
		attempt := q.attempt()
		if attempt == nil || attempt.SetAside != nil {
			// A pull request the worker opened for GitHub's checks, or one an
			// attempt set aside left, goes back to draft too (mergequeuedrafts.go).
			ready, err := q.entryBackToDraft(ctx)
			if err != nil || !ready {
				return err
			}
			q.outcome.Withdrawn = true
			return nil
		}
		if attempt.Landed != nil {
			if err := q.recordCompletion(ctx); err != nil {
				return err
			}
			continue
		}
		// A request whose answer was never written down is settled from what
		// the target and the forge show before anything is asked of them.
		if record, unsettled := attempt.Unsettled(); unsettled {
			if err := q.observe(ctx, record); err != nil || q.outcome.stopped() {
				return err
			}
			continue
		}
		if w := attempt.Withdrawal; w != nil {
			var err error
			switch {
			case w.Settled == nil:
				// A failure found while the withdrawal stood unsettled, asked for
				// first for something else, is the development manager's too.
				if next := withdrawalMover(mover); next != "" && w.NextMover == "" {
					w.NextMover = next
					if err := q.save(); err != nil {
						w.NextMover = ""
						return err
					}
				}
				err = q.withdrawQueued(ctx)
			case w.Settled.Result == runstate.MergeQueueWithdrawalConfirmed:
				// Confirmed and written down, and the process stopped before the
				// attempt was set aside: nothing is asked of the forge again.
				err = q.withdrawnAside(ctx, "its merge was withdrawn: "+w.Reason)
			default:
				// Found landed and written down, and the landing itself not yet:
				// it is confirmed through the promotion's own path.
				err = q.confirm(ctx)
			}
			if err != nil || q.outcome.stopped() || q.outcome.Withdrawn {
				return err
			}
			continue
		}
		moved, _ := attempt.Mutation(runstate.MergeQueueMoveTarget)
		requested, asked := attempt.Mutation(runstate.MergeQueueRequestMerge)
		switch {
		case moved.Settled != nil && moved.Settled.Result == runstate.MergeQueueMutationDone:
			q.outcome.Refusal = fmt.Sprintf("%s was already moved onto the candidate by promotion attempt %d, and no withdrawal takes that back; the attempt is finished as a landing", q.key.TargetBranch, attempt.Number)
			return nil
		case asked && requested.Settled.Result == runstate.MergeQueueMutationDone:
			// The forge said it merged, and the record lacks only the landing.
			if err := q.confirm(ctx); err != nil || q.outcome.stopped() {
				return err
			}
		case asked && requested.Settled.Result == runstate.MergeQueueMutationQueued:
			if q.p.Withdrawer == nil {
				q.outcome.Unresolved = fmt.Sprintf("the forge holds the merge of pull request %d queued, and nothing here can withdraw it, so the change is not handed back", attempt.PullRequest)
				return nil
			}
			// The intent is on the record before the forge is asked, so a process
			// that stops after asking leaves a withdrawal the next call settles.
			attempt.Withdrawal = &runstate.MergeQueueWithdrawal{
				Key: attempt.MergeQueueWithdrawalKey(), PullRequest: attempt.PullRequest, Pinned: attempt.Candidate,
				Reason: oneline.Fold(reason, 1500), IntendedAt: q.now(), NextMover: withdrawalMover(mover),
			}
			if err := q.save(); err != nil {
				attempt.Withdrawal = nil
				return err
			}
		default:
			// Nothing that could land the change was asked for: a pushed branch
			// and an open pull request with no merge requested land nothing.
			return q.withdrawnAside(ctx, "withdrawn before any merge was asked for: "+reason)
		}
	}
	return nil
}

// withdrawnAside sets the withdrawn attempt aside once its candidate pull
// request is a draft again and GitHub says so (mergequeuedrafts.go). A GitHub
// that cannot be reached is waited out; one that will not show a draft leaves
// the attempt standing and says why, and a later call asks again.
func (q *queuePromotion) withdrawnAside(ctx context.Context, why string) error {
	if err := q.backToDraft(ctx, "as its entry is withdrawn"); err != nil {
		var away queueGitHubAway
		if errors.As(err, &away) {
			return err
		}
		q.outcome.Unresolved = fmt.Sprintf("the entry is being withdrawn and its pull request could not be returned to draft, so it is not handed back yet: %v", err)
		q.outcome.UnresolvedBy = err
		return nil
	}
	if err := q.setAside(q.attempt(), why, false); err != nil {
		return err
	}
	q.outcome.Withdrawn = true
	return nil
}

// withdrawQueued settles the attempt's standing withdrawal: it reads the pull
// request first, asks the forge to withdraw the merge, and reads the request
// again, and only those readings settle it.
func (q *queuePromotion) withdrawQueued(ctx context.Context) error {
	attempt := q.attempt()
	w := attempt.Withdrawal
	if q.p.Withdrawer == nil {
		q.outcome.Unresolved = fmt.Sprintf("the withdrawal of pull request %d's merge is not confirmed, and nothing here can ask the forge for it", w.PullRequest)
		return nil
	}
	// The request is read before the forge is asked again, so a merge that
	// landed while the withdrawal stood is completed rather than asked about.
	if before, err := q.p.Pipeline.Publisher.State(ctx, attempt.CandidateBranch); err == nil && before.Merged {
		return q.withdrawalLanded(ctx, before)
	}
	asked := q.p.Withdrawer.DisableAutoMerge(ctx, w.PullRequest)
	state, readErr := q.p.Pipeline.Publisher.State(ctx, attempt.CandidateBranch)
	// GitHub not answering the withdrawal, or the read that confirms it, is
	// waited out: the withdrawal stands, unsettled, and is asked again on the
	// next try. It is not added to the answers, which are GitHub's own.
	// A merge the read finds made is completed whatever the withdrawal met.
	if landed := readErr == nil && state.Merged; !landed {
		if away, ok := gitHubAwayOK(fmt.Sprintf("asking GitHub to withdraw the merge of pull request %d", w.PullRequest), asked); ok {
			return away
		}
		if away, ok := gitHubAwayOK(fmt.Sprintf("reading pull request %d to confirm its merge was withdrawn", w.PullRequest), readErr); ok {
			return away
		}
	}
	switch {
	case readErr == nil && state.Merged:
		return q.withdrawalLanded(ctx, state)
	case readErr == nil && state.Number != w.PullRequest:
		q.outcome.Unresolved = fmt.Sprintf("%s is carried by pull request %d, not %d whose merge was asked for, so the withdrawal is not confirmed", attempt.CandidateBranch, state.Number, w.PullRequest)
		return nil
	case asked == nil && readErr == nil:
		w.Settled = &runstate.MergeQueueWithdrawalSettlement{
			Result: runstate.MergeQueueWithdrawalConfirmed, At: q.now(),
			Detail: fmt.Sprintf("the forge withdrew the merge and pull request %d reads %s, unmerged", w.PullRequest, strings.ToLower(nonEmpty(state.State, "unreported"))),
		}
		if err := q.save(); err != nil {
			return err
		}
		return q.withdrawnAside(ctx, "its merge was withdrawn: "+w.Reason)
	}
	answer := runstate.MergeQueueWithdrawalAnswer{At: q.now()}
	if asked != nil {
		answer.Rejected = errors.Is(asked, publish.ErrForgeAccessRefused)
		answer.Detail = runstate.BoundedMergeQueueText(asked.Error())
	} else {
		answer.Detail = runstate.BoundedMergeQueueText(fmt.Sprintf("the forge withdrew the merge, and pull request %d could not be read to confirm it had not landed first: %v", w.PullRequest, readErr))
	}
	if len(w.Answers) < runstate.MaxMergeQueueWithdrawalAnswers {
		w.Answers = append(w.Answers, answer)
		if err := q.save(); err != nil {
			return err
		}
	}
	verb := "did not say whether it withdrew"
	if answer.Rejected {
		verb = "refused to withdraw"
	}
	q.outcome.Unresolved = fmt.Sprintf("the forge %s the merge of pull request %d (%s); it may still land, so the change is not handed back or rewritten until a later call confirms the withdrawal",
		verb, w.PullRequest, answer.Detail)
	q.outcome.UnresolvedBy = errors.Join(asked, readErr)
	return nil
}

// withdrawalLanded settles a withdrawal the forge's merge got to first, and
// confirms the landing through the promotion's own path.
func (q *queuePromotion) withdrawalLanded(ctx context.Context, state publish.PullRequest) error {
	w := q.attempt().Withdrawal
	w.Settled = &runstate.MergeQueueWithdrawalSettlement{
		Result: runstate.MergeQueueWithdrawalLanded, At: q.now(),
		Detail: fmt.Sprintf("the forge merged pull request %d before the withdrawal reached it", w.PullRequest),
	}
	if err := q.save(); err != nil {
		return err
	}
	return q.confirmWith(ctx, state.MergeCommit, state.MergedAt)
}

// Recover reads the first unfinished entry of a queue for what its newest
// candidate's failure says, and acts on a candidate defect: the queued merge
// is withdrawn, and the entry is handed back for its run's repair or recorded
// exhausted, as the run's own repair counters say. Every other class is
// reported and charges nothing. An entry already handed back is the same
// handback read again, and is given to its run where it has not been yet.
func (p MergeQueuePromoter) Recover(ctx context.Context, key runstate.MergeQueueKey) (MergeQueueRecovery, error) {
	return p.recover(ctx, key, nil)
}

// recover is Recover, passing over the owed handbacks of the entries in
// passedOver: ones this pass already failed to give, which are tried again on
// the next pass rather than at every step of this one.
func (p MergeQueuePromoter) recover(ctx context.Context, key runstate.MergeQueueKey, passedOver map[string]bool) (MergeQueueRecovery, error) {
	if err := p.validate(); err != nil {
		return MergeQueueRecovery{}, err
	}
	worker, held, err := p.Queue.LeaseWorker(ctx, key)
	if err != nil {
		return MergeQueueRecovery{}, err
	}
	if !held {
		return MergeQueueRecovery{}, ErrMergeQueueWorkerBusy
	}
	defer func() { _ = worker.Release() }()

	if pending, found, err := p.pendingHandback(key, passedOver); err != nil || found {
		if err != nil {
			return MergeQueueRecovery{}, err
		}
		q := &queuePromotion{p: p, worker: worker, key: key, entry: pending.entry, landing: pending.landing}
		recovered := MergeQueueRecovery{Entry: pending.entry, Handback: q.landing.Handback}
		return recovered, q.handBack(ctx)
	}
	// An entry that has landed has nothing to recover, though its completion
	// may still wait on the tracker, so it is passed over for the one behind it.
	landedOver := map[string]bool{}
	entry, landing, found, err := p.next(ctx, key, landedOver)
	for err == nil && found {
		if attempt, ok := landing.Current(); !ok || attempt.Landed == nil {
			break
		}
		landedOver[entry.EntryID] = true
		entry, landing, found, err = p.next(ctx, key, landedOver)
	}
	if err != nil || !found {
		return MergeQueueRecovery{}, err
	}
	recovered := MergeQueueRecovery{Entry: entry}
	// An entry whose merge was withdrawn and that nothing has handed back or
	// released yet — a Withdraw or a promotion that stopped short of recording
	// what followed — is decided here and never left refusing the entries
	// behind it: handed back where its candidate is a defect, released
	// otherwise. The promotion cannot tell the two apart, so it is decided here.
	releaseIfWithdrawn := func(why string) (MergeQueueRecovery, error) {
		attempt, ok := landing.Current()
		if !ok || !attempt.Withdrawn() || landing.Handback != nil {
			return recovered, nil
		}
		q := &queuePromotion{p: p, worker: worker, key: key, entry: entry, landing: landing}
		if err := q.release("its queued merge was withdrawn ("+attempt.Withdrawal.Reason+") and "+why, "", ownership.MoverHarness); err != nil {
			return recovered, err
		}
		recovered.Handback = q.landing.Handback
		return recovered, nil
	}
	if entry.Mode != runstate.MergeQueueHarness {
		return releaseIfWithdrawn("the entry was in the forge's own queue, whose failures are not read here")
	}
	generations, readErr := p.Queue.Generations(key, entry.EntryID)
	if readErr == nil {
		if err := p.settleBuiltAhead(ctx, worker, key, generations); err != nil {
			return recovered, err
		}
	}
	failure, failed, err := ClassifyMergeQueueFailure(MergeQueueFailureEvidence{
		Generations: generations, ReadErr: readErr,
		Configured: p.Pipeline.mergeQueueChecks(ctx, p.candidatePaths(), entry, generations),
		TargetRed:  p.targetRed(ctx, key.TargetBranch),
	})
	if err != nil {
		return recovered, err
	}
	if !failed {
		return releaseIfWithdrawn("its candidate has not failed")
	}
	recovered.Failure = failure
	q := &queuePromotion{p: p, worker: worker, key: key, entry: entry, landing: landing}
	q.outcome.Entry = entry
	if failure.Class != runstate.MergeQueueCandidateDefect {
		// A merge withdrawn by a recovery that stopped before it recorded the
		// handback, on evidence that no longer reads as a defect, is released
		// rather than left refusing every entry behind it.
		if attempt, ok := landing.Current(); ok && attempt.Withdrawn() {
			if err := q.release("its queued merge was withdrawn for a defect its evidence no longer shows ("+failure.Reason+")", "", ownership.MoverHarness); err != nil {
				return recovered, err
			}
			recovered.Handback = q.landing.Handback
		}
		return recovered, nil
	}
	// A withdrawal that cannot reach GitHub waits for it, as every step of the
	// queue's landing does (mergequeuegithubwait.go).
	waiting, err := q.waitingOnGitHub(ctx)
	if err == nil && !waiting {
		err = q.settleGitHub(ctx, q.withdraw(ctx, "generation "+fmt.Sprint(failure.Generation.Number)+" is defective: "+failure.Reason, ownership.MoverDevelopmentManager))
	}
	recovered.Withdrawal = q.result()
	if err != nil || !q.outcome.Withdrawn {
		return recovered, err
	}
	if refusal := q.landing.HeadRewriteRefusal(); refusal != "" {
		return recovered, fmt.Errorf("merge queue entry %d is withdrawn and still refuses its hand-back: %s", entry.Order, refusal)
	}
	if len(failure.RefusedEntries) > 0 {
		return recovered, p.handBackRefused(ctx, q, failure, &recovered)
	}
	if splitsDocumentCandidate(failure) {
		return recovered, p.splitDocumentCandidate(q, failure)
	}
	if splitsCodeCandidate(failure) {
		return recovered, p.splitCodeCandidate(q, failure)
	}
	q.landing.Handback = q.decide(failure)
	if err := q.save(); err != nil {
		q.landing.Handback = nil
		return recovered, err
	}
	recovered.Handback = q.landing.Handback
	return recovered, q.handBack(ctx)
}

// settleBuiltAhead invalidates the newest of an entry's generations where it
// was built ahead on another entry's candidate (mergequeueahead.go) and the
// target is not that candidate. Recovery reads only the first unfinished
// entry, so nothing ahead of it is still to land: its base never will, and
// whatever its checks or review found was found on a commit that can never be
// the target. That says nothing about the change, so it is never read as a
// defect and never charged. The generations are updated in place.
func (p MergeQueuePromoter) settleBuiltAhead(ctx context.Context, worker *runstate.Lease, key runstate.MergeQueueKey, generations []runstate.MergeQueueGeneration) error {
	count := len(generations)
	if count == 0 || generations[count-1].BuiltAhead == nil || generations[count-1].Invalidated != nil {
		return nil
	}
	newest := generations[count-1]
	target, err := p.Lander.TargetCommit(ctx, key.TargetBranch)
	if err != nil {
		return fmt.Errorf("read where %s stands: %w", key.TargetBranch, err)
	}
	if target == newest.TargetBase {
		return nil
	}
	newest.Invalidated = &runstate.MergeQueueInvalidation{Reason: runstate.MergeQueueBaseNotLanded, ObservedTarget: target, At: p.Pipeline.clock().Now().UTC()}
	if err := p.Queue.RecordGeneration(worker, key, newest); err != nil {
		return fmt.Errorf("invalidate generation %d, whose base did not land: %w", newest.Number, err)
	}
	generations[count-1] = newest
	return nil
}

type pendingHandback struct {
	entry   runstate.MergeQueueEntry
	landing runstate.MergeQueueLanding
}

// pendingHandback is the first entry handed back for repair whose run has not
// been given it yet: a process that stopped between the two writes, or a
// handback that could not be given. Entries in passedOver are skipped.
func (p MergeQueuePromoter) pendingHandback(key runstate.MergeQueueKey, passedOver map[string]bool) (pendingHandback, bool, error) {
	entries, err := p.Queue.Entries(key)
	if err != nil {
		return pendingHandback{}, false, err
	}
	for _, entry := range entries {
		if passedOver[entry.EntryID] {
			continue
		}
		landing, found, err := p.Queue.Landing(key, entry.EntryID)
		if err != nil {
			return pendingHandback{}, false, err
		}
		// A landing outside the queue is recorded by the queue itself; every
		// other handback waits for something to give it to.
		if found && landing.PassedOver == nil && landing.Handback != nil && handbackOwed(*landing.Handback) &&
			(p.Repair != nil || landing.Handback.Continuation == runstate.MergeQueueLandedOutside) {
			return pendingHandback{entry: entry, landing: landing}, true, nil
		}
	}
	return pendingHandback{}, false, nil
}

// targetRed looks for the unfinished item a red landing filed for a check on
// the target, which is the record existing triage keeps of a target known red.
func (p MergeQueuePromoter) targetRed(ctx context.Context, target string) func(string) (string, error) {
	if p.Pipeline.Filer == nil {
		return nil
	}
	return func(check string) (string, error) {
		return openItemMarked(ctx, p.Pipeline.Filer, redLandingMarker(target, check))
	}
}

// decide is the handback for a defective candidate, from the run's durable
// record as it stands. Nothing here grants an attempt: the counters are read.
func (q *queuePromotion) decide(failure MergeQueueFailure) *runstate.MergeQueueHandback {
	generation := failure.Generation
	handback := &runstate.MergeQueueHandback{
		At: q.now(), Class: failure.Class, Reason: handbackReason(failure, queueReviewReadAt(q.entry.WorkItemID, q.entry.RunID), ""), Review: failure.Review, FailedCheck: failure.FailedCheck, BasePassed: failure.BasePassed,
		Generation: generation.Number, Binding: generation.Binding(), TargetBase: generation.TargetBase,
		Heads: append([]string(nil), generation.Heads...), Candidate: generation.Candidate,
		ApprovedHead: q.entry.ApprovedHead, ResolvedHead: q.entry.ResolvedHead,
	}
	missing := func(why string) *runstate.MergeQueueHandback {
		handback.Continuation, handback.Mover = runstate.MergeQueueMissingPrerequisite, ownership.MoverDevelopmentManager
		handback.Reason = handbackReason(failure, queueRecordReadAt(q.entry), "; "+why+", so it is kept where it is for the development manager")
		return handback
	}
	if !failure.Attributed {
		handback.Continuation, handback.Mover = runstate.MergeQueueUnattributed, ownership.MoverDevelopmentManager
		handback.Reason = handbackReason(failure, queueRecordReadAt(q.entry), "")
		return handback
	}
	run, err := q.p.Pipeline.Store.Load(q.entry.RunID)
	if err != nil {
		return missing(fmt.Sprintf("run %s's record could not be read (%v)", q.entry.RunID, err))
	}
	handback.Branch = run.Branch
	handback.RepairAttempts = run.RepairAttempts
	handback.RepairBudget = run.RepairBudget(q.p.Pipeline.Config.Execution.RepairAttemptsBeforeReplan)
	if run.HarnessAuthored() && strings.TrimSpace(run.Branch) != "" {
		// A run that brings a file in, or lands a document, has no developer to
		// repair anything: the hand-back ends the run with its reason on the item
		// it is for, and the harness starts a fresh run from the record at a
		// later pull, or the document goes back to its owner
		// (outsidefilequeue.go).
		handback.Continuation, handback.Mover = runstate.MergeQueueContinueRepair, ownership.MoverHarness
		return handback
	}
	switch {
	case strings.TrimSpace(run.Branch) == "":
		return missing(fmt.Sprintf("run %s records no branch holding its change", q.entry.RunID))
	case strings.TrimSpace(run.ProviderSessionID) == "":
		return missing(fmt.Sprintf("run %s records no developer session to repair its change in", q.entry.RunID))
	case run.RepairAttempts >= handback.RepairBudget:
		handback.Continuation, handback.Mover = runstate.MergeQueueBudgetExhausted, ownership.MoverDevelopmentManager
		handback.Reason = handbackReason(failure, queueReviewReadAt(q.entry.WorkItemID, q.entry.RunID), fmt.Sprintf("; run %s has spent %d of its %d repair attempts, so its change is kept on %s for the development manager",
			q.entry.RunID, run.RepairAttempts, handback.RepairBudget, run.Branch))
		return handback
	}
	handback.Continuation, handback.Mover = runstate.MergeQueueContinueRepair, failure.Mover
	return handback
}

// handbackOwed reports a handback not yet given to whoever takes it up: its
// run, or the development manager's docket where no single run can. One its
// run's record refused is set aside and owed to nobody further. One the
// development manager set aside is owed her list of stopped runs until it is
// on it, and never its run.
func handbackOwed(handback runstate.MergeQueueHandback) bool {
	return ((handback.GoesToRun() || handback.Continuation == runstate.MergeQueueLandedOutside) && handback.HandedBackAt == nil && !handback.IsSetAside()) ||
		(handback.Continuation.Reported() && handback.ReportedAt == nil) ||
		(handback.DecidedSetAside() && handback.DocketedAt == nil)
}

// MergeQueueHandbackUndelivered is a handback the queue has recorded, so its
// entry has left the line, but could not give to its run or to the development
// manager's docket. It is tried again on every later pass. It holds up nothing
// behind it: the driver passes over that entry for the rest of the pass and
// says so in the pass's account (mergequeuedriver.go).
type MergeQueueHandbackUndelivered struct {
	Entry runstate.MergeQueueEntry
	Err   error
}

func (e MergeQueueHandbackUndelivered) Error() string { return e.Err.Error() }
func (e MergeQueueHandbackUndelivered) Unwrap() error { return e.Err }

// MergeQueueHandbackRefusedError is a hand-back its run's own record refused:
// the run store would not save what it writes (runstate.RefusedStateError), so
// writing it again is refused again. Nothing has been written to the run or its
// item.
type MergeQueueHandbackRefusedError struct {
	RunID   string
	Problem error
}

func (e MergeQueueHandbackRefusedError) Error() string {
	return fmt.Sprintf("run %s's record refuses the hand-back: %v", e.RunID, e.Problem)
}

func (e MergeQueueHandbackRefusedError) Unwrap() error { return e.Problem }

// handBack gives a handback to whoever takes it up, once, and writes down that
// it was given and what became of the change, in one save: a repair or an
// exhausted budget to the run, and a handback no single run can take up to the
// development manager's docket, so no failure the queue meets is written only
// to the queue's own record.
//
// The same change, at the same approved head, whose queued merge was already
// withdrawn from an earlier entry is not handed back to be admitted again in a
// loop: its second withdrawal is set aside and put on the development
// manager's docket (earlierWithdrawals).
//
// A hand-back the run's record refuses never stops the queue: the entry is set
// aside with the refusal on the landing, put on the development manager's
// docket with its change kept, and the entries behind it go on. Any other
// failure — a tracker or a store that could not be reached — is returned, and
// the next pass tries the same hand-back again.
func (q *queuePromotion) handBack(ctx context.Context) error {
	handback := q.landing.Handback
	if handback == nil || !handbackOwed(*handback) {
		return nil
	}
	if handback.Continuation == runstate.MergeQueueLandedOutside {
		return q.recordLandedOutside(ctx)
	}
	if q.p.Repair == nil {
		return nil
	}
	at := q.now()
	toDevelopmentManager := &runstate.MergeQueueHandbackBecame{Answer: runstate.HandbackToDevelopmentManager}
	if handback.DecidedSetAside() {
		// Set aside by a decision: the run is put on the development manager's
		// list as it stands, and nothing is written to its record.
		if err := q.p.Repair.Report(ctx, q.entry, *handback); err != nil {
			return MergeQueueHandbackUndelivered{Entry: q.entry, Err: fmt.Errorf("put the run of merge queue entry %d, which was set aside, on the development manager's list: %w", q.entry.Order, err)}
		}
		handback.DocketedAt, handback.Became = &at, toDevelopmentManager
		return q.save()
	}
	if handback.Continuation.Reported() {
		if err := q.p.Repair.Report(ctx, q.entry, *handback); err != nil {
			return MergeQueueHandbackUndelivered{Entry: q.entry, Err: fmt.Errorf("put merge queue entry %d on the development manager's docket: %w", q.entry.Order, err)}
		}
		handback.ReportedAt, handback.Became = &at, toDevelopmentManager
		return q.save()
	}
	if earlier, err := q.earlierWithdrawals(); err != nil {
		return err
	} else if earlier > 0 && handback.Continuation == runstate.MergeQueueReleased {
		// The same change withdrawn from the queue before is not handed back
		// to be admitted again in a loop: its second withdrawal is set aside
		// for the development manager, with its change kept.
		handback.SetAside = oneline.Fold(fmt.Sprintf("the merge queue has now withdrawn this change, at the same approved head, %d times, so rather than handing it back to run %s to be admitted again, the queue keeps the change on its branch for the development manager to decide what happens to it, and the entries behind it go on",
			earlier+1, q.entry.RunID), 1500)
		handback.SetAsideAt = &at
		if err := q.p.Repair.Report(ctx, q.entry, *handback); err != nil {
			handback.SetAside, handback.SetAsideAt = "", nil
			return MergeQueueHandbackUndelivered{Entry: q.entry, Err: fmt.Errorf("put merge queue entry %d, withdrawn %d times, on the development manager's docket: %w", q.entry.Order, earlier+1, err)}
		}
		handback.Became = toDevelopmentManager
		return q.save()
	}
	became, err := q.p.Repair.HandBack(ctx, q.entry, *handback)
	var refused MergeQueueHandbackRefusedError
	switch {
	case errors.As(err, &refused):
		handback.SetAside = oneline.Fold(fmt.Sprintf("the merge queue could not hand this change back to run %s, because its record would not take what the hand-back writes (%v); the change is kept on its branch for the development manager, and the entries behind it go on",
			q.entry.RunID, refused.Problem), 1500)
		handback.SetAsideAt = &at
		if err := q.p.Repair.Report(ctx, q.entry, *handback); err != nil {
			handback.SetAside, handback.SetAsideAt = "", nil
			return MergeQueueHandbackUndelivered{Entry: q.entry, Err: fmt.Errorf("put merge queue entry %d, which its run's record refused, on the development manager's docket: %w", q.entry.Order, err)}
		}
		handback.Became = toDevelopmentManager
		return q.save()
	case err != nil:
		return MergeQueueHandbackUndelivered{Entry: q.entry, Err: fmt.Errorf("hand merge queue entry %d back to run %s for repair: %w", q.entry.Order, q.entry.RunID, err)}
	}
	handback.HandedBackAt, handback.Became = &at, &became
	return q.save()
}

// earlierWithdrawals counts the times this same change was withdrawn from the
// queue before: earlier entries of the same run that carried the same approved
// head, whose queued merge the forge confirmed withdrawn, or whose
// candidate GitHub would not merge directly and the queue withdrew, and that were
// released back to the run rather than moved to the other queue mode. A
// repaired change carries a new approved head, so a change handed back for a
// repair and withdrawn again is not counted; and an entry that left the queue
// without a merge withdrawn — a pull request closed outside the queue, or a
// hand-back by hand — is not a withdrawal. This entry is counted against only
// where it was itself released after its merge was withdrawn; any other is
// reported as having none.
func (q *queuePromotion) earlierWithdrawals() (int, error) {
	if !releasedAfterWithdrawal(q.landing) {
		return 0, nil
	}
	entries, err := q.p.Queue.Entries(q.key)
	if err != nil {
		return 0, fmt.Errorf("read the merge queue for %s to count the times entry %d's change was withdrawn: %w", q.key.TargetBranch, q.entry.Order, err)
	}
	count := 0
	for _, entry := range entries {
		if entry.RunID != q.entry.RunID || entry.Head() != q.entry.Head() || entry.EntryID == q.entry.EntryID || entry.Order >= q.entry.Order {
			continue
		}
		landing, found, err := q.p.Queue.Landing(q.key, entry.EntryID)
		if err != nil {
			return 0, fmt.Errorf("read merge queue entry %d's landing to count the times its change was withdrawn: %w", entry.Order, err)
		}
		if found && releasedAfterWithdrawal(landing) {
			count++
		}
	}
	return count, nil
}

// releasedAfterWithdrawal reports a landing whose entry was released back to
// its run, not moved to the other queue mode, after the forge confirmed one of
// its queued merges withdrawn, or after the queue withdrew a candidate GitHub
// would not merge directly (withdrawnUnaskedLead).
func releasedAfterWithdrawal(landing runstate.MergeQueueLanding) bool {
	handback := landing.Handback
	if handback == nil || handback.Continuation != runstate.MergeQueueReleased || handback.TransferTo != "" {
		return false
	}
	if strings.HasPrefix(handback.Reason, withdrawnUnaskedLead) {
		return true
	}
	for _, attempt := range landing.Attempts {
		if w := attempt.Withdrawal; w != nil && w.Settled != nil && w.Settled.Result == runstate.MergeQueueWithdrawalConfirmed {
			return true
		}
	}
	return false
}

// HandBackConflict hands back an entry whose approved head would not merge
// onto the target, so no candidate could be built: a defect of the change,
// decided from its run's repair counters as a failed candidate's is. The run
// is given the conflict the way a run's own replay conflict is recorded, so
// the existing repair continuation moves the change onto the target and asks
// its developer to reconcile it.
func (p MergeQueuePromoter) HandBackConflict(ctx context.Context, key runstate.MergeQueueKey, entryID string, conflict gitworktree.QueueCandidateConflict) (MergeQueueRecovery, error) {
	if err := p.validate(); err != nil {
		return MergeQueueRecovery{}, err
	}
	worker, held, err := p.Queue.LeaseWorker(ctx, key)
	if err != nil {
		return MergeQueueRecovery{}, err
	}
	if !held {
		return MergeQueueRecovery{}, ErrMergeQueueWorkerBusy
	}
	defer func() { _ = worker.Release() }()
	entry, landing, err := p.entry(key, entryID)
	if err != nil {
		return MergeQueueRecovery{}, err
	}
	q := &queuePromotion{p: p, worker: worker, key: key, entry: entry, landing: landing}
	err = q.handBackConflict(ctx, conflict)
	return MergeQueueRecovery{Entry: entry, Handback: q.landing.Handback}, err
}

// handBackConflict is HandBackConflict for the promotion's entry, under the
// worker lease it already holds.
func (q *queuePromotion) handBackConflict(ctx context.Context, conflict gitworktree.QueueCandidateConflict) error {
	entry := q.entry
	if q.landing.Handback != nil {
		return q.handBack(ctx)
	}
	if q.landing.Completion != nil {
		return fmt.Errorf("merge queue entry %d has landed and is not handed back", entry.Order)
	}
	if refusal := q.landing.HeadRewriteRefusal(); refusal != "" {
		return fmt.Errorf("merge queue entry %d cannot be handed back: %s", entry.Order, refusal)
	}
	paths, omitted := runstate.BoundConflictPaths(conflict.Paths)
	failure := MergeQueueFailure{
		Class: runstate.MergeQueueCandidateDefect, Attributed: true, Mover: ownership.MoverOf(domain.RoleDeveloper),
		Reason: conflictReason(entry, conflict.BaseCommit, paths, omitted),
	}
	handback := q.decide(failure)
	handback.Generation, handback.Binding, handback.Candidate = 0, "", ""
	handback.TargetBase, handback.Heads = conflict.BaseCommit, []string{entry.Head()}
	handback.Conflict = &runstate.MergeQueueConflict{
		TargetBase: conflict.BaseCommit, Paths: paths, Omitted: omitted,
		Lines: conflict.Lines.Lines, LinesUnknown: oneline.Fold(conflict.Lines.Unknown, runstate.MaxConflictLinesUnknownBytes),
		Detail: runstate.BoundedMergeQueueText(conflict.Error()),
	}
	q.landing.Handback = handback
	if err := q.save(); err != nil {
		q.landing.Handback = nil
		return err
	}
	return q.handBack(ctx)
}

// conflictReason says an entry's head would not merge onto the target.
func conflictReason(entry runstate.MergeQueueEntry, base string, paths []string, omitted int) string {
	return fmt.Sprintf("%s does not merge onto %s at %s, so no candidate could be built (conflicting: %s)",
		headNamed(entry), entry.TargetBranch, base, nonEmpty(conflictPathsSay(paths, omitted), "no paths named"))
}

// HandBackUnreadableReview hands back an entry whose candidate's reviewer
// answered maxMergeQueueUnreadableReviews times with no verdict that could be
// read, or whose candidate is too large for its reviewer to be shown
// (mergeQueueOversizedReview). Nothing about the change was judged, so it is not a defect of the
// change and charges the run no repair: the entry leaves the queue so the
// entries behind it go on, and its change is kept on its run for the
// development manager, who decides whether to admit it again, as an entry the
// remote refused is (handBackEntry).
func (p MergeQueuePromoter) HandBackUnreadableReview(ctx context.Context, key runstate.MergeQueueKey, entryID, why string) (MergeQueueRecovery, error) {
	if err := p.validate(); err != nil {
		return MergeQueueRecovery{}, err
	}
	if strings.TrimSpace(why) == "" {
		return MergeQueueRecovery{}, errors.New("a hand-back for unreadable reviews says why it is made")
	}
	worker, held, err := p.Queue.LeaseWorker(ctx, key)
	if err != nil {
		return MergeQueueRecovery{}, err
	}
	if !held {
		return MergeQueueRecovery{}, ErrMergeQueueWorkerBusy
	}
	defer func() { _ = worker.Release() }()
	entry, landing, err := p.entry(key, entryID)
	if err != nil {
		return MergeQueueRecovery{}, err
	}
	q := &queuePromotion{p: p, worker: worker, key: key, entry: entry, landing: landing}
	recovered := MergeQueueRecovery{Entry: entry}
	if landing.Handback != nil {
		recovered.Handback = landing.Handback
		return recovered, q.handBack(ctx)
	}
	if landing.Completion != nil {
		return recovered, fmt.Errorf("merge queue entry %d has landed and is not handed back", entry.Order)
	}
	if refusal := landing.HeadRewriteRefusal(); refusal != "" {
		return recovered, fmt.Errorf("merge queue entry %d cannot be handed back: %s", entry.Order, refusal)
	}
	err = q.handBackEntry(ctx, why)
	recovered.Handback = q.landing.Handback
	return recovered, err
}

// MergeQueueRunHandback hands a defective candidate's run back the way a red
// queued merge's change is handed back (handBackFailedChange): the failure is
// recorded on the run as the check that failed, the work item is blocked on
// it, and the stopped run goes on the docket. From there it is the existing
// repair continuation that carries the repair out on the same run, branch, and
// developer session, under the item's existing grants and the run's existing
// repair count; nothing here grants an attempt or invokes a developer.
type MergeQueueRunHandback struct {
	Store   StateStore
	Tracker WorkTracker
	// Docket is where the stopped run is put for the development manager;
	// nil dockets nothing.
	Docket *Docketer
	// Now is the clock; nil is time.Now.
	Now func() time.Time
	// CatchUp and Capacity are what give a change handed back only because its
	// target moved under it its run's one attempt to catch up, in place of a
	// stop (mergequeuecatchup.go); Capacity is
	// execution.max_concurrent_developers. Nil, or a capacity below one, gives
	// every such hand-back the stop instead.
	CatchUp  MergeQueueCatchUpRuns
	Capacity int
	// SlotPairs resolves each developer slot's endpoint pair from the
	// configuration, handed to the store with the run a catch-up makes live, so
	// a run keeping its slot's pair whose slot another run holds takes a free
	// slot, pinned to that slot's own pair, ahead of fresh work (SlotPairsFor).
	// Without it such a run waits for its own slot.
	SlotPairs runstate.SlotPairs
	// Checkout is the main checkout, asked immediately before the run is made
	// live and takes its developer slot (checkoutReadyToTakeUp). Optional:
	// without it nothing is asked here.
	Checkout CheckoutReadiness
	// Checkouts rebuilds the checkout of a run the sweep cleared while its
	// change waited, so the catch-up is still given; nil gives such a run the
	// stop instead.
	Checkouts MergeQueueCatchUpCheckouts
	// Returns is the queue as a returned change asks about it before its
	// attempt (mergequeueconflictwait.go); nil waits for nothing and never
	// rejoins a change that merges again.
	Returns *MergeQueueReturns
	// MayStart is the decision on what may start under the named epics, asked
	// before a catch-up is made. See StartDecision.
	MayStart StartDecision
}

var _ MergeQueueRepair = MergeQueueRunHandback{}

// failedCheckOutputTitle opens the end of a failed check's output where a
// hand-back writes it, on the run's failed check and on the item.
const failedCheckOutputTitle = "End of the failed check's output, secrets removed:\n"

// maxHandbackNoteOutputBytes bounds the end of a failed check's output a
// hand-back writes on the item and the blocker; the run's own failed check
// keeps more of it.
const maxHandbackNoteOutputBytes = 2 << 10

// mergeQueueHandbackMarker is the line a hand-back writes on the run's failure
// and blocker, which is how a second hand-back of the same candidate finds the
// first already made.
func mergeQueueHandbackMarker(entry runstate.MergeQueueEntry, handback runstate.MergeQueueHandback) string {
	return fmt.Sprintf("Merge queue entry %s, generation %d (%s)", entry.EntryID, handback.Generation, handback.Candidate)
}

// HandBack gives the change back and answers what became of it. The answer is
// read from the run as the hand-back left it (becameOf), so a call that finds
// the hand-back already on the run answers what the first call did.
func (h MergeQueueRunHandback) HandBack(ctx context.Context, entry runstate.MergeQueueEntry, handback runstate.MergeQueueHandback) (runstate.MergeQueueHandbackBecame, error) {
	var none runstate.MergeQueueHandbackBecame
	if h.Store == nil || h.Tracker == nil {
		return none, errors.New("handing a merge queue entry back needs the run store and the tracker")
	}
	state, err := h.Store.Load(entry.RunID)
	if err != nil {
		return none, fmt.Errorf("read run %s: %w", entry.RunID, err)
	}
	marker := mergeQueueHandbackMarker(entry, handback)
	// A head that would not merge only because the target moved under it is
	// first given the run's one attempt to catch up, in place of this stop; a
	// hand-back already made for this candidate is only finished below.
	var notCaught string
	if !h.handedBack(state, marker) {
		if since, answer := takenUpSince(state, marker); since {
			return answer, nil
		}
		var caught *runstate.MergeQueueHandbackBecame
		caught, notCaught, err = h.catchUp(ctx, entry, handback, state, marker)
		if err != nil {
			return none, err
		}
		if caught != nil {
			return *caught, nil
		}
	}
	// A release that says nothing about the change is resumed from the kept
	// commit by the harness rather than stopped for a decision.
	resumes := releasedForResumption(state, marker) || resumesFromKeptCommit(state, handback)
	notes := fmt.Sprintf("The merge queue handed this change back. %s\n%s\nRun %s keeps its branch %s and its %s.",
		handback.Reason, marker, entry.RunID, nonEmpty(handback.Branch, "(none recorded)"), entry.HeadSays())
	if resumes {
		notes = keptCommitNotes(entry, handback, state, marker)
	}
	if notCaught != "" {
		notes += fmt.Sprintf(" It was not given an attempt to bring the change up to date with %s by itself, because %s.", entry.TargetBranch, notCaught)
	}
	if handback.Continuation == runstate.MergeQueueBudgetExhausted {
		notes += fmt.Sprintf(" It has spent %d of its %d repair attempts, so what follows is the development manager's decision.", handback.RepairAttempts, handback.RepairBudget)
	}
	// The reason holds at most the start of the reviewer's summary, so the
	// findings themselves go on the item. Where they do not all fit, the note
	// names the run's record, which keeps them whole once the hand-back is
	// written on it. The run's blocker, which the development manager's list
	// shows beside the findings it lists from that record, only says so.
	closedNotes, blocker := notes, notes
	if review := handback.Review; review != nil && !resumes {
		notes += queueReviewNotes(*review, handback.Reason, queueReviewReadAt(entry.WorkItemID, entry.RunID))
		closedNotes += queueReviewNotes(*review, handback.Reason, queueRecordReadAt(entry))
		blocker += fmt.Sprintf("\nThe reviewer's %d finding(s) are written whole on the work item's note; %s.\n", len(review.Findings), queueReviewReadAt(entry.WorkItemID, entry.RunID))
	}
	if failed := handback.FailedCheck; failed != nil && failed.Output != "" && !resumes {
		// The end of what the failed check printed goes on the item and the
		// blocker too, so whoever decides between a repair and a fresh run reads
		// the failure itself rather than running the check again to find it.
		said := "\n" + failedCheckOutputTitle + boundedTail(failed.Output, maxHandbackNoteOutputBytes)
		notes += said
		closedNotes += said
		blocker += said
	}
	// The item is read before the run's record changes, because a harness
	// run's item takes its status from that record (HarnessRunItems). The run's
	// record is written first and the item's note after it, so a record that is
	// refused leaves no note behind, and a hand-back already on the run only
	// writes the note a stop between the two left unwritten.
	item, err := h.Tracker.Show(ctx, entry.WorkItemID)
	if err != nil {
		return none, fmt.Errorf("read %s: %w", entry.WorkItemID, err)
	}
	if item.Status == "closed" {
		// An item that is closed stays closed: one closed because its change
		// merged is never reopened (docs/product/operating-rules.md), and nothing
		// here can tell that closure from another. The hand-back is said on the
		// item as a note, once, and neither the run nor the docket is changed.
		// A run that was handed back before its item closed went where its
		// record says.
		became := runstate.MergeQueueHandbackBecame{Answer: runstate.HandbackItemClosed}
		if h.handedBack(state, marker) {
			became = becameOf(state, marker)
		}
		if strings.Contains(item.Notes, marker) {
			return became, nil
		}
		// Nothing is written on the run here, so the findings are pointed to where
		// the queue keeps them.
		if _, err := h.Tracker.RecordOutcome(ctx, entry.WorkItemID, closedNotes+" The item was already closed, so it is left closed."); err != nil {
			return none, fmt.Errorf("note the merge queue's hand-back on the closed %s: %w", entry.WorkItemID, err)
		}
		return became, nil
	}
	if h.handedBack(state, marker) {
		return becameOf(state, marker), h.noteAndDocket(ctx, entry, item, state, marker, notes)
	}
	command := queueReviewCommand
	if handback.Continuation == runstate.MergeQueueReleased {
		command = "the merge queue's landing"
	}
	if check := strings.TrimSpace(handbackCheck(handback.Reason)); check != "" {
		command = check
	}
	if resumes {
		// Nothing failed, so nothing is handed to a developer and the checks the
		// approved commit passed stand: the run stops at its promotion with its
		// approval, as an approved change the environment stopped does, and the
		// harness resumes it from there by itself (runstate.CauseMergeQueueReleased).
		state = state.ReleasedByMergeQueue(singleLine(marker+": "+handback.Reason, runstate.MaxEnvironmentalDetailBytes), h.now().UTC())
	} else if conflict := handback.Conflict; conflict != nil {
		// A head that would not merge is the replay conflict a run's own
		// promotion meets, recorded the same way so the repair continuation
		// moves the change onto the target and hands its developer the conflict.
		state.ReplayConflict = &runstate.ReplayConflict{
			TargetBranch: entry.TargetBranch, TargetCommit: conflict.TargetBase, Paths: conflict.Paths, Omitted: conflict.Omitted,
			Detail: boundedTail(marker+"\n"+conflict.Detail, runstate.MaxConflictDetailBytes),
			Phase:  runstate.PhaseIntegrating, RecordedAt: h.now().UTC(),
			Handback: state.RecordConflictHandback(queueConflictHandback(entry, *conflict, handback.At)),
		}
	} else if outsideFailure(handback.Reason) {
		// GitHub never started the check, so nothing judged the change: the
		// checks it passed still stand, and no check failure is written against
		// it (mergequeuecheckstart.go).
	} else {
		// The failure is the answer for the current attempt now, whoever wrote
		// the change and whatever handed it back, so the checks it passed before
		// it was queued no longer are: a run's record never says both, and a
		// repair earns its checks again, as a red queued merge's does
		// (handBackRedMergeWithCheck).
		failure := handbackCheckFailure(handback, marker, command)
		state.CheckFailure = &failure
		state.ChecksPassed = nil
		// A resolution admitted on the approval of the head it resolves had the
		// candidate's review as its only one; where that review refused it, every
		// later resolution of this run is reviewed before it rejoins
		// (confinedresolution.go).
		if entry.ResolvedHead != "" && handback.Review != nil && state.ConfinedRefused == "" {
			state.ConfinedRefused = oneline.Fold(fmt.Sprintf("the merge queue's review of the candidate carrying resolved head %s refused it", entry.ResolvedHead), runstate.MaxMergeQueueTextBytes)
		}
		// A candidate's review that refused a resolution nothing reviewed
		// before it rejoined is that resolution's first review, for the trial
		// of resolving small conflicts on the cheaper model (conflictmodel.go).
		if handback.Review != nil {
			state.NoteConflictModelQueueReview(handback.Review.Decision)
		}
	}
	state.Blocker = runstate.RecordBlocker(blocker)
	if state.HarnessAuthored() {
		// Nothing repairs this run's change, so the checks it passed describe
		// an attempt that has ended rather than one a repair continues from.
		state.ChecksPassed = nil
	}
	if state.Document != nil && state.StopClass == "" {
		// The combined change's checks or review judged the document, or it
		// would not merge onto the target as it now stands: either way it goes
		// back to its owner rather than being tried again unchanged
		// (runstate.State.DocumentJudged).
		state.StopClass = runstate.StopChecks
		if handback.Conflict != nil {
			state.StopClass = runstate.StopIntegration
		} else if strings.Contains(command, "review") && handbackCheck(handback.Reason) == "" {
			state.StopClass = runstate.StopReview
		}
	}
	if handback.Continuation == runstate.MergeQueueReleased && state.StopClass == "" {
		// A released entry left the queue without its change landing, which is
		// the stop a lost queue entry records too (runstate.MergeQueueEntryLost); left
		// empty, the run would read as stopped by something its record does not
		// name. The reason beside it says why the change did not land.
		state.StopClass = runstate.StopIntegration
	}
	now := h.now()
	// A run admitted to the queue ended succeeded once its change was approved;
	// the change has not landed, so it is a stopped run now, failed as a run the
	// harness stops is, which is the status the docket and the repair
	// continuation take a stoppage from. A cancelled run keeps its own account.
	if !state.Status.Terminal() || state.Status == runstate.StatusSucceeded {
		state.Status = runstate.StatusFailed
		state.CompletedAt = &now
	} else if stopsAfresh(state) {
		// A run that had already ended failed or cancelled keeps the status it
		// recorded. Where the stop it ended on is not on the development
		// manager's list, the blocker is recorded as a fresh stop, dated now, so
		// the store marks it (stopsAfresh; docs/designs/stopped-runs-list.md, how
		// the list finds a stopped run, point 7).
		state.CompletedAt = &now
	}
	if strings.TrimSpace(state.Failure) == "" {
		state.Failure = runstate.RecordFailure("the merge queue handed the change back: " + handback.Reason)
	}
	state.UpdatedAt = now
	if err := h.Store.Save(state); err != nil {
		var refused runstate.RefusedStateError
		if errors.As(err, &refused) {
			return none, MergeQueueHandbackRefusedError{RunID: entry.RunID, Problem: err}
		}
		return none, fmt.Errorf("record the hand-back on run %s: %w", entry.RunID, err)
	}
	return becameOf(state, marker), h.noteAndDocket(ctx, entry, item, state, marker, notes)
}

// becameOf is what became of a change whose hand-back is on its run's record,
// asked of the functions that already decide it: the harness resumes a run
// released from its kept commit and makes a weekly header landing that no
// longer merges again; the development manager has a stop that goes on her list;
// the owner has a document that was judged; and every other run has no
// developer, and the harness makes its change again.
//
// A weekly header landing handed back for any other reason is on the
// development manager's list like any stopped run.
func becameOf(state runstate.State, marker string) runstate.MergeQueueHandbackBecame {
	switch {
	case releasedForResumption(state, marker) || state.HeaderLandingNoLongerMerged():
		return runstate.MergeQueueHandbackBecame{Answer: runstate.HandbackTakenUpByHarness}
	case goesOnTheList(state):
		return runstate.MergeQueueHandbackBecame{Answer: runstate.HandbackToDevelopmentManager}
	case state.Document != nil && state.DocumentJudged():
		return runstate.MergeQueueHandbackBecame{Answer: runstate.HandbackToDocumentOwner, Owner: state.Document.Owner}
	}
	return runstate.MergeQueueHandbackBecame{Answer: runstate.HandbackTakenUpByHarness}
}

// takenUpSince reports a run that was stopped with the hand-back the marker
// names and has been taken up again since, and what became of the change then.
// Going on clears the run's blocker, so what it went on from is read instead.
func takenUpSince(state runstate.State, marker string) (bool, runstate.MergeQueueHandbackBecame) {
	for _, repair := range state.RepairContinuations {
		if strings.Contains(repair.SupersededBlocker, marker) {
			return true, runstate.MergeQueueHandbackBecame{Answer: runstate.HandbackToDevelopmentManager}
		}
	}
	for _, resumed := range state.IntegrationResumptions {
		if strings.Contains(resumed.SupersededBlocker, marker) {
			answer := runstate.HandbackToDevelopmentManager
			if resumed.Cause == runstate.CauseMergeQueueReleased {
				answer = runstate.HandbackTakenUpByHarness
			}
			return true, runstate.MergeQueueHandbackBecame{Answer: answer}
		}
	}
	return false, runstate.MergeQueueHandbackBecame{}
}

// handedBack reports a run that already carries the hand-back the marker names.
func (h MergeQueueRunHandback) handedBack(state runstate.State, marker string) bool {
	if strings.TrimSpace(state.Blocker) == "" {
		return false
	}
	// A check GitHub never started leaves no failure on the run, so there the
	// blocker alone carries the marker.
	if strings.Contains(state.Blocker, marker) {
		return true
	}
	if failure := state.CheckFailure; failure != nil && strings.Contains(failure.Output, marker) {
		return true
	}
	conflict := state.ReplayConflict
	return (conflict != nil && strings.Contains(conflict.Detail, marker)) || releasedForResumption(state, marker)
}

// releasedForResumption reports a run that already carries the stop
// resumesFromKeptCommit's hand-back the marker names writes.
func releasedForResumption(state runstate.State, marker string) bool {
	stop := state.IntegrationStop
	return stop != nil && stop.Cause == runstate.CauseMergeQueueReleased && strings.Contains(stop.Detail, marker)
}

// resumesFromKeptCommit reports a hand-back the run takes up again from its
// kept commit by itself, ahead of fresh work, rather than stopping for the
// development manager: an entry released for something that says nothing about
// the change — a merge the forge held past triage.stuck_merge_age, dropped, or
// could not run a check on, with no check found failed on it — whose run is a developer's, is waiting on the
// queue with the commit the queue held, and has everything a resumed promotion
// needs (runstate.State.HarnessResumesIntegration). A release whose candidate's
// checks failed, on its pull request or in GitHub's own merge queue, names the development manager as who moves next
// (WithdrawFailedChecks), as does every hand-back the queue makes for her, and
// so does not count; nor does a release for a move to the other queue mode,
// which is admitted again where it moved to.
//
// The run is then stopped at its promotion with cause
// runstate.CauseMergeQueueReleased, and the carry-out's harness resumption
// (transportresume.go) resumes it there through IntegrationResumer, which
// admits the kept commit to the queue again. Until then the run holds the item:
// a fresh run of it is refused (refuseFreshOverKeptApproval in pipeline.go).
func resumesFromKeptCommit(state runstate.State, handback runstate.MergeQueueHandback) bool {
	if handback.Continuation != runstate.MergeQueueReleased || handback.TransferTo != "" || handback.Conflict != nil || handback.Mover != ownership.MoverHarness {
		return false
	}
	if state.HarnessAuthored() || state.Document != nil || state.Status != runstate.StatusSucceeded || state.ChecksPassed == nil {
		return false
	}
	if strings.TrimSpace(state.ProviderSessionID) == "" || strings.TrimSpace(handback.ApprovedHead) == "" || handback.ApprovedHead != state.HarnessCommit {
		return false
	}
	// A succeeded run has ended, so what is asked about is the stop HandBack
	// writes.
	return state.ReleasedByMergeQueue("", time.Now().UTC()).HarnessResumesIntegration()
}

// keptCommitNotes is what the item is told when its approved change comes back
// from the queue to be resumed from its kept commit.
func keptCommitNotes(entry runstate.MergeQueueEntry, handback runstate.MergeQueueHandback, state runstate.State, marker string) string {
	return strings.Join([]string{
		fmt.Sprintf("The merge queue let this approved change go without landing it: %s.", strings.TrimSuffix(strings.TrimSpace(handback.Reason), ".")),
		fmt.Sprintf("Nothing about the change itself failed, so run %s keeps it on its branch %s at its approved commit %s, and the harness takes it up again from that commit by itself, in the next free developer slot and ahead of fresh work: the run is resumed at its promotion with its approval standing and admitted to the merge queue for %s again, where its candidate is built on %s as it then stands, checked, and reviewed. No repair attempt and no fresh run is spent, and no fresh run of this item is started meanwhile.",
			entry.RunID, nonEmpty(state.Branch, "(none recorded)"), shortCommit(handback.ApprovedHead), entry.TargetBranch, entry.TargetBranch),
		marker,
	}, "\n")
}

// noteAndDocket says on the item, as it was read before the run changed, that
// the change was handed back, unless its notes already carry this hand-back's
// marker, and dockets the stopped run. It runs only once the hand-back is
// saved on the run.
func (h MergeQueueRunHandback) noteAndDocket(ctx context.Context, entry runstate.MergeQueueEntry, item beads.WorkItem, state runstate.State, marker, notes string) error {
	var err error
	if !strings.Contains(item.Notes, marker) {
		if item.Status == "blocked" {
			_, err = h.Tracker.RecordOutcome(ctx, entry.WorkItemID, notes)
		} else {
			_, err = h.Tracker.Block(ctx, entry.WorkItemID, notes)
		}
		if err != nil {
			return fmt.Errorf("block %s on the merge queue's hand-back: %w", entry.WorkItemID, err)
		}
	}
	return h.docket(state)
}

// Report puts a handback no single run can take up on the development
// manager's docket, and says on the item what the queue did with its change.
// The docket keys the entry on the failure, so asking twice dockets it once.
func (h MergeQueueRunHandback) Report(ctx context.Context, entry runstate.MergeQueueEntry, handback runstate.MergeQueueHandback) error {
	if h.Tracker == nil {
		return errors.New("reporting a merge queue handback needs the tracker")
	}
	if handback.DecidedSetAside() {
		return h.reportSetAside(ctx, entry, handback)
	}
	failure := fmt.Sprintf("The merge queue handed this change back and no single run can take it up (%s): %s", handback.Continuation, handback.Reason)
	if handback.IsSetAside() {
		failure = fmt.Sprintf("The merge queue set this change aside: %s. It had come back from the queue because %s", handback.SetAside, handback.Reason)
	}
	if review := handback.Review; review != nil {
		// No run takes this hand-back up, so the queue's record is where the
		// findings are kept whole.
		failure += queueReviewNotes(*review, handback.Reason, queueRecordReadAt(entry))
	}
	if failed := handback.FailedCheck; failed != nil && failed.Output != "" {
		failure += "\n" + failedCheckOutputTitle + boundedTail(failed.Output, maxHandbackNoteOutputBytes)
	}
	if h.Docket != nil {
		if _, err := h.Docket.RecordUnstartedAttempt(UnstartedAttempt{
			WorkItemID: entry.WorkItemID, WorkItemTitle: entry.WorkItemTitle,
			SelectedBecause: fmt.Sprintf("its change was admitted to the merge queue for %s as entry %d by run %s", entry.TargetBranch, entry.Order, entry.RunID),
			Failure:         failure,
		}); err != nil {
			return fmt.Errorf("docket merge queue entry %d: %w", entry.Order, err)
		}
	}
	return h.noteOnce(ctx, entry, failure, mergeQueueHandbackMarker(entry, handback))
}

// noteOnce says on the item what became of a change the development manager
// was given, unless its notes already carry this hand-back's marker.
func (h MergeQueueRunHandback) noteOnce(ctx context.Context, entry runstate.MergeQueueEntry, said, marker string) error {
	item, err := h.Tracker.Show(ctx, entry.WorkItemID)
	if err != nil {
		return fmt.Errorf("read %s: %w", entry.WorkItemID, err)
	}
	if strings.Contains(item.Notes, marker) {
		return nil
	}
	_, err = h.Tracker.RecordOutcome(ctx, entry.WorkItemID, said+" "+marker+".")
	return err
}

// reportSetAside puts the run of an entry somebody set aside on the
// development manager's list of stopped runs, read as its record stands and
// never written, and says on the item who set it aside and why. The docket
// keys the entry on the run and the item's note carries the hand-back marker,
// so asking twice writes each once.
func (h MergeQueueRunHandback) reportSetAside(ctx context.Context, entry runstate.MergeQueueEntry, handback runstate.MergeQueueHandback) error {
	if h.Docket != nil {
		if h.Store == nil {
			return errors.New("putting the run of an entry that was set aside on the development manager's list needs the run store")
		}
		state, err := h.Store.Load(entry.RunID)
		if err != nil {
			return fmt.Errorf("read run %s: %w", entry.RunID, err)
		}
		if _, err := h.Docket.RecordSetAsideRun(state, entry, handback); err != nil {
			return fmt.Errorf("put run %s on the development manager's list: %w", entry.RunID, err)
		}
	}
	return h.noteOnce(ctx, entry, runstate.SetAsideSays(entry, handback), mergeQueueHandbackMarker(entry, handback))
}

func (h MergeQueueRunHandback) docket(state runstate.State) error {
	if h.Docket == nil {
		return nil
	}
	if _, err := h.Docket.RecordStoppedRun(state); err != nil {
		return fmt.Errorf("docket the stopped run %s: %w", state.RunID, err)
	}
	return nil
}

func (h MergeQueueRunHandback) now() time.Time {
	if h.Now != nil {
		return h.Now()
	}
	return time.Now()
}

// handbackCheckFailure is the run's failed check a hand-back records, with
// command the check its reason names: the marker and the reason the hand-back
// is found by, and where the queue kept the check that failed, its failing
// tests, each judged against the change, and the end of what it printed, as a
// run's own failed check is recorded.
func handbackCheckFailure(handback runstate.MergeQueueHandback, marker, command string) runstate.CheckFailure {
	failure := runstate.CheckFailure{Command: command, ExitCode: 1, Output: boundedTail(marker+"\n"+handback.Reason, runstate.MaxCheckOutputBytes), QueueReview: handback.Review}
	failed := handback.FailedCheck
	if failed == nil {
		return failure
	}
	// A required check GitHub ran keeps the command the reason names it by,
	// which says it ran on the forge.
	if failed.ForgeTests == nil && failed.Unread == "" {
		failure.Command = failed.Command
	}
	failure.FailingTests, failure.TouchedTests = failed.Tests, failed.Touched
	if failed.Output != "" {
		failure.Output = marker + "\n" + handback.Reason + "\n" + failedCheckOutputTitle + boundedTail(failed.Output, runstate.MaxCheckOutputBytes-len(marker)-len(handback.Reason)-len(failedCheckOutputTitle)-2)
	}
	return failure
}

// handbackCheck is the configured check a handback's reason names as failing,
// which every check failure's reason opens with; a reviewer's verdict names
// none.
func handbackCheck(reason string) string {
	if command, _, found := strings.Cut(reason, " failed on generation "); found {
		return command
	}
	return ""
}
