package orchestrator

// A queued merge is read with its checks.
//
// Until yoyodyne-ifd.429.16 a merge the forge had queued was read for one thing
// only — whether it was still queued — and the record never carried whether it
// could land. Pull request 609 sat queued 33 hours against a red build; 713 sat
// 31 commits behind main failing two tests its change never touched, and the
// development manager waited on it because the record said the merge was
// queued; on 2026-09-25 four requests sat that way past every later merge, and
// each cost a person a look at the forge. A merge the forge is holding for
// checks that will never pass is not a merge that is going to happen.
//
// So every sweep that finds a merge still queued reads the head's checks too,
// writes them onto the publication, and decides on them:
//
//   - Checks passing or still running: the merge stays queued, with the
//     reading beside it.
//   - A head behind its target whose failing checks name no file the change
//     touches: the failure is one the change met rather than brought, and the
//     remedy is the one a promotion that lost its race takes. The queued merge
//     is withdrawn and the run is put back at its promotion, where the target
//     is found moved and the change is replayed onto it, checked and reviewed
//     again, and queued again — under the same integration-retry budget a
//     replay spends, and hosted by the sweep that hosts runs.
//   - Jobs the forge ended itself — cancelled, timed out, or never started,
//     naming no file — are run again on the same head, up to
//     runstate.MaxCheckReruns times, and the merge stays queued: nothing in the
//     tree decided them. A step that failed ("failure") is not re-run, even
//     where its only annotation is the forge's own on .github, because that is
//     also what a genuine red test looks like. On 2026-09-28 two merges on heads
//     level with main were handed to a person with a failing check annotated
//     only on .github — adoption at 04:15Z, build at 06:08Z — and the record
//     kept neither check's conclusion, so which of the two those were is only
//     in the forge's logs of those runs; the conclusion is kept now.
//   - A head level with its target whose failing checks name no file the change
//     touches: nothing but the change differs from the target, so the failure
//     is the target's own. It is filed as the target's, one p0 item per target
//     branch and check as a red landing files its own, and the queued merge is
//     withdrawn and waits on those items with the harness as its next mover
//     rather than being handed to a person (redtarget.go, yoyodyne-m5p). It is
//     filed only once it is confirmed: the same check red on the target's own
//     head, or, where the forge cannot say, nothing the change adds or modifies
//     named in the check's log. A check that passes on the target's head, or
//     whose log names a file or directory of the change, is the change's own
//     failure and is handed back as the next case is (yoyodyne-c02).
//   - Before any of the cases below, a failure confined to tests the change
//     does not touch has the failing jobs run once more on the same head, the
//     request recorded on the publication first and made at most once per head
//     (forgererun.go). A pass lets the forge make the merge; a second failure
//     is decided by the cases below, and their account names the failing tests
//     and whether the change touched them.
//   - A failing check naming a file the change touches is the change's own
//     failure. The queued merge is withdrawn and the item is handed back with
//     a failing check for repair in its preserved developer session. The red
//     revision cannot be re-armed.

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/buildinfo"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// ReconcileChecks is the forge access reading a queued merge's checks needs:
// the checks themselves, and withdrawing the queued merge before the request is
// handed back or its head rewritten. A merge left armed across either would be
// landed by the forge the moment its checks turned green — for a rewritten head,
// a change no reviewer has seen.
//
// RerunCheck runs a job the forge ended itself again on the same head.
//
// It is satisfied by publish.GitHub.
type ReconcileChecks interface {
	Checks(ctx context.Context, number int, base string) (publish.CheckReading, error)
	DisableAutoMerge(ctx context.Context, number int) error
	RerunCheck(ctx context.Context, checkRun int64) error
}

// ActionUpdating reports a queued merge whose head fell behind its target and
// failed checks the change does not touch, which the sweep withdrew and put back
// at its promotion to be replayed onto the target and queued again. The run is
// live again and is hosted by ContinueUpdates.
const ActionUpdating ReconcileAction = "updating"

// settleStillQueued is the reading of a merge the forge still holds: its checks
// are read, written onto the publication, and decided on.
//
// A reconciler wired without check access reads the merge as it always did. A
// reading that fails leaves the merge queued and records the failed read:
// a check state nobody could read is not a red one.
func (r Reconciler) settleStillQueued(ctx context.Context, state runstate.State) (Reconciliation, error) {
	published := *state.PullRequest
	target := state.Integration.TargetBranch
	result := reconciliationOf(state, ActionQueued)
	result.Detail = fmt.Sprintf("the forge still has the merge of pull request %d into %s queued", published.Number, target)
	if r.Checks == nil {
		return result, nil
	}
	reading, err := r.Checks.Checks(ctx, published.Number, target)
	if err != nil {
		// Unread checks cannot tell whether an update is due.
		r.updateNotDue(maystart.UpdateQueued, state)
		result.Detail += fmt.Sprintf("; its checks could not be read (%v), so it is left queued and the next sweep reads them again", err)
		return result, r.recordUnreadChecks(state, err)
	}
	checks := recordedChecks(reading, r.clock().Now())
	checks.CarryFrom(published.Checks)
	// A failure confined to tests the change does not touch has the failing
	// jobs run once more on the same head before anything is withdrawn
	// (forgererun.go). The request is saved before it is made, so a sweep that
	// stops in between leaves it recorded and it is never made twice.
	untouchedAsked, untouchedAwaiting := false, false
	// A failure GitHub's own annotations put on a file the change touches is
	// the change's without reading any log.
	if checks.Red() && !checks.FailedInTheJob() && !checks.ChangeFails() && r.JobLogs != nil {
		if prior := checks.UntouchedRerun; prior != nil && prior.Awaiting(checks.HeadCommit, checks.FailingCheckRuns()) {
			untouchedAwaiting = true
		} else {
			judgment := judgeForgeTests(ctx, r.JobLogs, checks.Failing, reading.Files, listedChangeUnknown(reading.Files))
			checks.Tests = &judgment
			if untouchedRerunDue(checks, judgment) {
				rerun := newUntouchedRerun(checks, judgment, r.clock().Now())
				checks.UntouchedRerun = &rerun
				published.Checks = &checks
				state.PullRequest = &published
				state.UpdatedAt = r.clock().Now()
				if err := r.Store.Save(state); err != nil {
					return reconciliationOf(state, ActionUnsettled), fmt.Errorf("record the further run of the checks of pull request %d on run %s: %w", published.Number, state.RunID, err)
				}
				settleUntouchedRerun(&rerun, askForgeRerun(ctx, r.Checks, checks), r.clock().Now())
				checks.UntouchedRerun = &rerun
				untouchedAsked = rerun.Asked()
			}
		}
	}
	// A job the forge ended is run again before anything is decided on it, and
	// the merge stays armed meanwhile: the re-run's result is the head's reading
	// from then on, so a pass lets the forge land it and a second ending is read
	// by the next sweep. A reading still naming only the check runs already sent
	// back was taken before the re-run began, and spends nothing.
	rerun, awaiting, rerunRefused := false, checks.AwaitingRerun(), ""
	if !awaiting && checks.FailedInTheJob() && checks.Reruns < runstate.MaxCheckReruns {
		if rerunRefused = r.rerunFailedJobs(ctx, checks); rerunRefused == "" {
			checks.RecordRerun()
			rerun = true
		}
	}
	published.Checks = &checks
	state.PullRequest = &published
	state.UpdatedAt = r.clock().Now()
	if err := r.Store.Save(state); err != nil {
		return reconciliationOf(state, ActionUnsettled), fmt.Errorf("record the checks of pull request %d on run %s: %w", published.Number, state.RunID, err)
	}
	result = reconciliationOf(state, ActionQueued)
	result.Detail = fmt.Sprintf("the forge still has the merge of pull request %d into %s queued; %s", published.Number, target, checks.Describe(target))
	// Every outcome but bringing the head up to date finds no update due, and
	// takes away a refused update of this run; updateQueuedHead keeps or takes
	// it away itself.
	updateDue := false
	defer func() {
		if !updateDue {
			r.updateNotDue(maystart.UpdateQueued, state)
		}
	}()
	switch {
	case !checks.Red():
		// Checks that are not red say nothing against the merge, and a merge that
		// has waited past its limit anyway is asked about and handed on
		// (stuckmerge.go).
		if waited, past := r.queuedPastLimit(state); past {
			return r.settleStuckMerge(ctx, state, waited, true, "")
		}
		return result, nil
	case untouchedAsked:
		result.Detail += "; the failure is confined to tests this change does not touch, so the harness asked GitHub to run the failing job once more on the same commit and left the merge queued: a pass lets GitHub make it, and a second failure is read by the next sweep"
		return result, nil
	case untouchedAwaiting:
		if waited, past := r.queuedPastLimit(state); past {
			return r.settleStuckMerge(ctx, state, waited, true, "GitHub had not finished the second run of the failing job the harness asked for")
		}
		result.Detail += "; GitHub has not yet started the second run of the failing job the harness asked for, so the merge is left queued for the next sweep"
		return result, nil
	case rerun:
		result.Detail += fmt.Sprintf("; the forge ended the failed jobs before any step failed, so the harness asked it to run them again (%d of %d on this head) and left the merge queued",
			checks.Reruns, runstate.MaxCheckReruns)
		return result, nil
	case awaiting:
		result.Detail += "; the forge has not yet started the re-run the harness asked for, so the merge is left queued for the next sweep"
		return result, nil
	case checks.BehindBy > 0 && !checks.ChangeFails():
		updateDue = true
		return r.updateQueuedHead(ctx, state, result, false)
	case checks.ChangeFails():
		return r.handBackFailedChange(ctx, state, fmt.Sprintf(
			"the forge's checks on pull request %d fail on this change: %s.%s The harness withdrew the queued merge rather than leave a red change queued, and the pull request needs its change repaired",
			published.Number, checks.Describe(target), forgeFailureWhose(checks)))
	case checks.FailedInTheJob():
		why := fmt.Sprintf("were ended by the forge before any step failed, and ended that way again on each of %d re-run(s) of this head", checks.Reruns)
		if rerunRefused != "" {
			why = fmt.Sprintf("were ended by the forge before any step failed, and the forge would not run them again (%s)", rerunRefused)
		}
		return r.handBackRedMerge(ctx, state, fmt.Sprintf(
			"the forge's checks on pull request %d %s: %s. The forge's account of each, read under the harness's forge access, is in this item's notes. The harness withdrew the queued merge rather than leave a red change queued, and "+developmentManagerMovesNext,
			published.Number, why, checks.Describe(target)))
	default:
		// A head level with its target, failing on no file its change touches:
		// the target's own failure, filed as the target's (redtarget.go).
		return r.waitOnRedTarget(ctx, state, checks, reading.Files, false)
	}
}

// recordUnreadChecks keeps a failed read on the publication, including a
// failure before the forge could name the head. Re-run accounting survives a
// failed read and is carried forward only if the next read names the same head.
func (r Reconciler) recordUnreadChecks(state runstate.State, problem error) error {
	published := *state.PullRequest
	var checks runstate.PullRequestChecks
	if published.Checks != nil {
		checks = *published.Checks
	}
	checks.ReadAt = r.clock().Now().UTC()
	checks.ReadError = problem.Error()
	published.Checks = &checks
	state.PullRequest = &published
	state.UpdatedAt = checks.ReadAt
	if err := r.Store.Save(state); err != nil {
		return fmt.Errorf("record the unread checks of pull request %d on run %s: %w", published.Number, state.RunID, err)
	}
	return nil
}

// rerunFailedJobs asks the forge to run every failed check of a reading again,
// and says what it refused if it refused any. A check with no check run to name
// cannot be run again, which is a refusal as well.
func (r Reconciler) rerunFailedJobs(ctx context.Context, checks runstate.PullRequestChecks) string {
	return askForgeRerun(ctx, r.Checks, checks)
}

// recordedChecks is the forge's reading as the record keeps it: each failing
// check with the files its annotations named, and which of those the change
// itself touches.
func recordedChecks(reading publish.CheckReading, now time.Time) runstate.PullRequestChecks {
	touched := make(map[string]bool, len(reading.Files))
	for _, file := range reading.Files {
		touched[file] = true
	}
	checks := runstate.PullRequestChecks{
		HeadCommit: reading.HeadCommit,
		ReadAt:     now.UTC(),
		Pending:    len(reading.Pending),
		Passing:    reading.Passing,
		BehindBy:   reading.BehindBy,
	}
	for _, failed := range reading.Failing {
		if len(checks.Failing) == runstate.MaxRecordedFailingChecks {
			break
		}
		failing := runstate.FailingCheck{Name: boundedCheckName(failed.Name), CheckRun: failed.ID, Conclusion: oneline.Bound(failed.Conclusion, 200)}
		if len(failed.URL) <= 400 {
			failing.URL = failed.URL
		}
		for _, annotation := range failed.Annotations {
			if len(failing.Annotations) == runstate.MaxRecordedCheckAnnotations {
				break
			}
			failing.Annotations = append(failing.Annotations, runstate.CheckAnnotation{
				Path:    oneline.Bound(annotation.Path, runstate.MaxCheckAnnotationBytes),
				Line:    max(annotation.Line, 0),
				Level:   oneline.Bound(annotation.Level, 200),
				Message: oneline.Bound(annotation.Message, runstate.MaxCheckAnnotationBytes),
			})
		}
		for _, path := range failed.Paths {
			if touched[path] && len(failing.OnChange) < runstate.MaxRecordedCheckPaths {
				failing.OnChange = append(failing.OnChange, path)
			}
			if len(failing.Paths) < runstate.MaxRecordedCheckPaths {
				failing.Paths = append(failing.Paths, path)
			}
		}
		sort.Strings(failing.OnChange)
		checks.Failing = append(checks.Failing, failing)
	}
	return checks
}

func boundedCheckName(name string) string {
	if name = oneline.Bound(name, 200); name == "" {
		return "an unnamed check"
	}
	return name
}

// handBackRedMerge withdraws a red queued merge and settles the run as the
// dropped merge it now is, with the checks named: the item is handed to a
// person with a durable blocker, and the publication goes on the docket where
// triage's bounded re-arm is decided.
//
// The merge is withdrawn before anything is written. A withdrawal that fails
// leaves the record queued and the next sweep asks again; a record written
// first would hand back a merge the forge could still land.
func (r Reconciler) handBackRedMerge(ctx context.Context, state runstate.State, reason string) (Reconciliation, error) {
	return r.handBackRedMergeWithCheck(ctx, state, reason, false)
}

// handBackFailedChange returns the forge's failure to the same repair path as
// a local failing check, after withdrawing the merge that could land it.
func (r Reconciler) handBackFailedChange(ctx context.Context, state runstate.State, reason string) (Reconciliation, error) {
	return r.handBackRedMergeWithCheck(ctx, state, reason, true)
}

func (r Reconciler) handBackRedMergeWithCheck(ctx context.Context, state runstate.State, reason string, changeFails bool) (Reconciliation, error) {
	published := *state.PullRequest
	if err := r.Checks.DisableAutoMerge(ctx, published.Number); err != nil {
		return reconciliationOf(state, ActionUnsettled), fmt.Errorf("withdraw the red queued merge of pull request %d for run %s: %w", published.Number, state.RunID, err)
	}
	// The forge's account of the failing checks is read once the merge is
	// withdrawn, and goes onto the item with the settlement, so whoever the item
	// is handed to works from it rather than from the forge.
	var account string
	if published.Checks != nil {
		account = renderForgeAccount(r.checkAccounts(ctx, *published.Checks))
		if changeFails {
			state.CheckFailure = forgeCheckFailure(*published.Checks, account)
			state.ChecksPassed = nil
		}
	}
	published.MergeQueued = false
	// A merge handed back is no longer waiting on its target's red check: it is a
	// dropped merge somebody decides about, and every surface has to say so.
	published.TargetRed = nil
	state.PullRequest = &published
	state.PublishFailure = reason
	state.MergeDrop = &runstate.MergeDrop{At: r.clock().Now(), Reason: reason}
	return r.settleDroppedMergeWith(ctx, state, account)
}

// forgeCheckFailure keeps the forge's conclusion, annotations and captured log
// as repair input. There is no process exit code in a forge reading.
func forgeCheckFailure(checks runstate.PullRequestChecks, account string) *runstate.CheckFailure {
	names := make([]string, 0, len(checks.Failing))
	for _, failing := range checks.Failing {
		names = append(names, failing.Name)
	}
	return &runstate.CheckFailure{
		Command: strings.Join(names, ", "), ForgeHeadCommit: checks.HeadCommit,
		Output: boundedTail(account, runstate.MaxCheckOutputBytes),
	}
}

// invalidateForgeApproval retains the publication as history, but takes back
// the promotion and review credit the next developer attempt must earn again.
func invalidateForgeApproval(state *runstate.State) {
	if state.Integration != nil && !state.Integration.ThroughPullRequest {
		promoted := *state.Integration
		state.CheckFailure.LocalPromotion = &promoted
	}
	state.Integration = nil
	state.ChecksPassed = nil
	state.ReviewSessionID = ""
	state.ReviewModel = ""
	state.ReviewResolvedModel = ""
	state.ReviewEffort = ""
	state.ReviewEffortDescription = ""
	state.ReviewBaseCommit = ""
	state.ReviewHeadCommit = ""
	state.ReviewDecision = ""
	state.ReviewApproves = ""
	state.ReviewSummary = ""
	state.ReviewFindings = 0
	state.ReviewFindingDetails = nil
}

// updateQueuedHead brings a queued head that fell behind its target and failed
// checks it did not bring back to its promotion, where the pipeline replays it
// onto the target, re-earns the checks and the review, and queues the merge
// again.
//
// A lost race is never a reason to hand it back — the replay's own gate is
// where the integration budget is enforced. What it will not do is replay a
// run it cannot replay: a local promotion is already on the target and has no head to
// rewrite, and a run whose worktree, branch, or sessions are gone has nothing to
// replay from. Those are handed back as a red merge is. Where the replay is
// possible and the moment is not — no sweep hosting runs, intake held, every
// slot taken — the merge is left queued, saying why, for the next sweep, until
// the limit on a queued merge. A run whose item may not start under the epics
// the operator named is left however long it has waited.
//
// dropped is a merge the forge already stopped holding (replayDroppedLanding),
// which has nothing to withdraw; its caller has already refused the runs that
// cannot be replayed.
//
// A refusal by the decision is kept naming the run, which the list of
// unpublished pull requests reads as the update being due; a run retired or
// impossible to replay takes that refusal away.
func (r Reconciler) updateQueuedHead(ctx context.Context, state runstate.State, result Reconciliation, dropped bool) (Reconciliation, error) {
	retired, handled, err := (RunRetirer{Runs: r.Store, Tracker: r.Tracker, Now: r.clock().Now()}).Retire(ctx, state)
	if handled {
		r.updateNotDue(maystart.UpdateQueued, state)
		result := reconciliationOf(retired, ActionRetired)
		if retired.Retirement != nil {
			result.Detail = retirementReason(retired)
		}
		return result, err
	}
	published := *state.PullRequest
	target := state.Integration.TargetBranch
	describe := published.Checks.Describe(target)
	if refusal := unreplayable(state); refusal != "" && !dropped {
		r.updateNotDue(maystart.UpdateQueued, state)
		return r.handBackRedMerge(ctx, state, fmt.Sprintf(
			"the forge's checks on pull request %d fail on files this change does not touch while its head is behind %s, and the harness cannot bring it up to date: %s: %s. The harness withdrew the queued merge rather than leave a red change queued, and "+developmentManagerMovesNext,
			published.Number, target, refusal, describe))
	}
	// A head that fell behind is a race the change lost after its merge was
	// queued, and a lost race is never a reason to hand anything back: the
	// change is replayed as any lost race is, and the replay's own gate is where
	// the integration budget is enforced, against a replay that stops on the
	// change.
	stays := func(why string) (Reconciliation, error) {
		left := "it is left queued for the next sweep"
		if dropped {
			left = "it is left for the next sweep, which asks the forge again"
		}
		result.Detail += fmt.Sprintf("; its head is to be brought up to date onto %s, and %s, so %s", target, why, left)
		return result, nil
	}
	waiting := func(why string) (Reconciliation, error) {
		// A wait for the moment to replay is still a merge not landing, and one
		// past the limit is handed on rather than waited on again (stuckmerge.go).
		if waited, past := r.queuedPastLimit(state); past {
			return r.settleStuckMerge(ctx, state, waited, !dropped, why)
		}
		return stays(why)
	}
	// Asked before anything that waits, a pass that hosts no runs included,
	// because a wait past the limit is withdrawn and handed on.
	if refused := r.MayStart.refuseUpdate(maystart.UpdateQueued, state); refused != nil {
		return stays(refused.Error())
	}
	if !r.HostsRuns {
		return waiting("this pass hosts no runs — `yoyo reconcile` does")
	}
	if r.Intake != nil {
		hold, held, err := r.Intake.Held()
		if err != nil {
			return waiting(fmt.Sprintf("whether intake is held could not be read (%v)", err))
		}
		if held {
			return waiting(fmt.Sprintf("intake is held (%s)", nonEmpty(hold.Reason, "no reason recorded")))
		}
	}
	if free, err := r.slotFree(); err != nil || !free {
		if err != nil {
			return waiting(fmt.Sprintf("what is in flight could not be read (%v)", err))
		}
		return waiting("every developer slot is taken")
	}
	if checkoutReadyToTakeUp(ctx, r.Checkout, state.RunID) != nil {
		return waiting("the main checkout has uncommitted changes")
	}

	// The merge is withdrawn first, because the replay rewrites the head: a merge
	// left armed would land the rewritten head the moment its checks passed,
	// before any reviewer had seen it. A withdrawal that fails writes nothing.
	// A dropped merge is one the forge holds no longer, so there is nothing to
	// withdraw.
	reason := fmt.Sprintf("the forge dropped the queued merge of pull request %d while its head was %d commit(s) behind %s (%s), so the reconcile sweep put the run back at its promotion to be brought up to date onto %s from its kept branch, checked and reviewed again, and queued again, as a replay is; this is lost race %d, and a lost race costs nothing",
		published.Number, published.Checks.BehindBy, target, describe, target, state.IntegrationRetries+1)
	if published.TargetRed != nil {
		reason = fmt.Sprintf("every item the merge of pull request %d waited on for %s's red check is closed, and the fix left its head %d commit(s) behind %s (%s), so the reconcile sweep put the run back at its promotion to be brought up to date onto %s from its kept branch, checked and reviewed again, and queued again, as a replay is; this is lost race %d, and a lost race costs nothing",
			published.Number, target, published.Checks.BehindBy, target, describe, target, state.IntegrationRetries+1)
	}
	if !dropped {
		if err := r.Checks.DisableAutoMerge(ctx, published.Number); err != nil {
			return reconciliationOf(state, ActionUnsettled), fmt.Errorf("withdraw the queued merge of pull request %d before updating run %s: %w", published.Number, state.RunID, err)
		}
		reason = fmt.Sprintf("the forge's checks on pull request %d fail on files this change does not touch while its head is %d commit(s) behind %s (%s), so the reconcile sweep withdrew the queued merge and put the run back at its promotion to be brought up to date onto %s, checked and reviewed again, and queued again, as a replay is; this is lost race %d, and a lost race costs nothing",
			published.Number, published.Checks.BehindBy, target, describe, target, state.IntegrationRetries+1)
	}
	// The item is told first, as a resumption tells it first: a run made live
	// behind an item that says nothing about it is one nobody reading the item
	// can account for.
	account := renderForgeAccount(r.checkAccounts(ctx, *published.Checks))
	if _, err := r.Tracker.RecordOutcome(ctx, state.WorkItemID, renderQueuedUpdateNotes(state, reason, dropped, account)); err != nil {
		return reconciliationOf(state, ActionUnsettled), fmt.Errorf("record the update of run %s: %w", state.RunID, err)
	}
	now := r.clock().Now()
	resumed := state
	resumed.IntegrationResumptions = append(append([]runstate.IntegrationResumption{}, state.IntegrationResumptions...),
		runstate.IntegrationResumption{
			Cause:             runstate.CauseQueuedHeadBehind,
			Reason:            boundedReason(reason),
			ResumedAt:         now,
			SupersededFailure: state.Failure,
			SupersededBlocker: state.Blocker,
		})
	// The promotion the queued merge carried is taken back off the record: the
	// change is about to be replayed onto a new base, and what is promoted and
	// queued afterwards is the replayed change, recorded by the run that makes it.
	resumed.Integration = nil
	published.MergeQueued = false
	// The reading was about the head the replay is about to replace, and its
	// account travels on the resumption above; left on the publication it would
	// be said beside the replayed head's queued merge as though it were that
	// head's, until a sweep read the new one.
	published.Checks = nil
	// A wait on the target's red check ends here: the replay queues a merge of
	// its own, on a head that carries the fix.
	published.TargetRed = nil
	resumed.PullRequest = &published
	resumed.PublishFailure = ""
	resumed.Failure = ""
	resumed.Blocker = ""
	resumed.Status = runstate.StatusRunning
	resumed.Phase = runstate.PhaseIntegrating
	resumed.CompletedAt = nil
	resumed.SettledQuietSince = nil
	resumed.UpdatedAt = now
	// The slot is taken by this save, not by slotFree above, which a reservation
	// beside this sweep can overtake. A refusal wrote nothing to the run, and the
	// merge withdrawn above stays withdrawn: the next sweep finds it no longer
	// held by the forge and puts the run back as it does any dropped merge.
	if checkoutReadyToTakeUp(ctx, r.Checkout, state.RunID) != nil {
		const why = "the main checkout has uncommitted changes, so the run was not made live"
		if dropped {
			return waiting(why)
		}
		result.Detail += fmt.Sprintf("; the queued merge of pull request %d was withdrawn to bring its head up to date onto %s, and %s, so the next sweep puts it back at its promotion as a dropped merge",
			published.Number, target, why)
		return result, nil
	}
	if err := r.Store.ReserveLive(withPairs(ctx, r.SlotPairs), resumed, r.Capacity); err != nil {
		if capacity, taken := slotTakenMeanwhile(err); taken {
			if dropped {
				return waiting(putBackWait(capacity))
			}
			result.Detail += fmt.Sprintf("; the queued merge of pull request %d was withdrawn to bring its head up to date onto %s, and %s, so the next sweep puts it back at its promotion as a dropped merge",
				published.Number, target, slotWentElsewhere(capacity))
			return result, nil
		}
		return reconciliationOf(state, ActionUnsettled), fmt.Errorf("put run %s back at its promotion, whose queued merge the forge no longer holds: %w", state.RunID, err)
	}
	updating := reconciliationOf(resumed, ActionUpdating)
	updating.Detail = reason
	return updating, nil
}

// putBackWait is why a run whose dropped merge is to be put back at its
// promotion waits for a developer slot: every slot taken, or, for a run that
// keeps its slot's endpoint pair, that one slot named with the run holding it,
// never as though every slot were taken.
func putBackWait(capacity runstate.CapacityError) string {
	if capacity.Slot != 0 {
		return capacity.Error() + ", so the run waits for that slot to be put back at its promotion"
	}
	return "every developer slot was taken before the run could be put back at its promotion"
}

// slotWentElsewhere is the same refusal as one clause of a longer account.
func slotWentElsewhere(capacity runstate.CapacityError) string {
	if capacity.Slot != 0 {
		return capacity.Error()
	}
	return fmt.Sprintf("the last developer slot went to another run before this one could take it (%d active, limit %d)", capacity.Active, capacity.Limit)
}

// replayDroppedLanding decides a merge the forge stopped holding for a change
// that landed through its pull request, before it is handed to anybody as
// dropped. decided is false where the drop is a person's after all, and the
// caller hands it back exactly as it always has.
//
// A landing through the pull request moved no local branch, and its run kept
// its branch and worktree because nothing proved the change was on the target.
// So a drop there is not the end of a promotion: the change is whole on its kept
// branch, and where the forge dropped it with its head behind the target and
// failing nothing the change touches, it is the race a replay answers — brought
// up to date from the kept branch, checked and reviewed again, and queued again
// by its own run (updateQueuedHead). Checks failing on the change go to repair
// before replay eligibility is considered. Other drops that cannot be replayed
// keep their usual handback: a local promotion, a run whose artifacts or
// sessions are gone, a request the forge closed, or a head level with its target.
//
// A reading of the checks the forge could not give decides the drop neither
// way. The record is left as it stands, still queued, and the next sweep asks
// the forge again — the same rule a merge still held follows.
func (r Reconciler) replayDroppedLanding(ctx context.Context, state *runstate.State, observed publish.PullRequest) (Reconciliation, bool, error) {
	published := *state.PullRequest
	target := state.Integration.TargetBranch
	if r.Checks == nil {
		// A sweep that cannot look leaves a refused update as it stands.
		return Reconciliation{}, false, nil
	}
	// Every outcome but bringing the head up to date — a failed reading, another
	// cause, or a merge queued again — takes away a refused update of this run.
	updateDue := false
	defer func() {
		if !updateDue {
			r.updateNotDue(maystart.UpdateQueued, *state)
		}
	}()
	result := reconciliationOf(*state, ActionQueued)
	reading, err := r.Checks.Checks(ctx, published.Number, target)
	if err != nil {
		// The forge has said the merge is dropped, and only its checks went unread.
		// Past the limit that is not a reason to wait again: the drop is recorded
		// with what could be read.
		if _, past := r.queuedPastLimit(*state); past {
			return Reconciliation{}, false, nil
		}
		result.Detail = fmt.Sprintf("the forge holds no merge for pull request %d any more, and its checks could not be read (%v), so whether its head can be brought up to date is not known; the record is left as it stands and the next sweep asks again",
			published.Number, err)
		return result, true, r.recordUnreadChecks(*state, err)
	}
	checks := recordedChecks(reading, r.clock().Now())
	checks.CarryFrom(published.Checks)
	// Carry the successful reading back to the caller even when it settles the
	// drop instead of replaying it, so a previous read error does not survive.
	published.Checks = &checks
	state.PullRequest = &published
	// This also recovers a withdrawal whose settlement was interrupted: the
	// forge no longer holds the merge, but its own-change failure still goes to
	// repair rather than becoming a generic drop of the red revision.
	if checks.ChangeFails() {
		stopped, err := r.handBackFailedChange(ctx, *state, fmt.Sprintf(
			"the forge dropped the queued merge of pull request %d with checks failing on this change: %s. The pull request needs its change repaired",
			published.Number, checks.Describe(target)))
		return stopped, true, err
	}
	// An unannotated failure on a level head can still be the change's: the
	// check passes on the target, or its log names a file or package the change
	// touches. Attribution comes before replay limits, just like annotations.
	levelRed := checks.BehindBy == 0 && checks.Red() && !checks.FailedInTheJob()
	var ownership redTargetOwnership
	if levelRed {
		ownership = r.redTargetOwner(ctx, target, checks, reading.Files)
		if ownership.Change != "" {
			stopped, err := r.waitOnRedTargetOwned(ctx, *state, checks, ownership, true)
			return stopped, true, err
		}
	}
	if unreplayable(*state) != "" || !strings.EqualFold(observed.State, "OPEN") {
		return Reconciliation{}, false, nil
	}
	// A head level with its target that failed on no file its change touches
	// failed on the target, and the queue dropping it is the same fact the sweep
	// withdrawing it would have been: filed as the target's, and waited on.
	if levelRed && r.Filer != nil {
		waiting, err := r.waitOnRedTargetOwned(ctx, *state, checks, ownership, true)
		return waiting, true, err
	}
	if checks.BehindBy == 0 {
		return Reconciliation{}, false, nil
	}
	result = reconciliationOf(*state, ActionQueued)
	result.Detail = fmt.Sprintf("the forge holds no merge for pull request %d any more; %s", published.Number, checks.Describe(target))
	updateDue = true
	updated, err := r.updateQueuedHead(ctx, *state, result, true)
	return updated, true, err
}

// unreplayable says why a queued run cannot be put back at its promotion, and
// nothing for one that can.
func unreplayable(state runstate.State) string {
	switch {
	case !state.Integration.ThroughPullRequest:
		return "its change was promoted onto the local target already, so there is no unlanded head to bring up to date"
	case state.WorktreePath == "" || state.WorktreeRemoved:
		return "its worktree is gone"
	case state.Branch == "" || state.BranchRemoved:
		return "its branch is gone"
	case state.ReviewDecision != runstate.ReviewApprove || strings.TrimSpace(state.ReviewSessionID) == "":
		return "its record carries no standing approval"
	case strings.TrimSpace(state.ProviderSessionID) == "":
		return "its record names no developer session"
	case state.ResumptionsLeft() == 0:
		return fmt.Sprintf("its promotion has been resumed %d times, which is the record's bound", runstate.MaxIntegrationResumptions)
	}
	return ""
}

// boundedReason keeps a resumption's reason inside the record's bound.
func boundedReason(reason string) string {
	return oneline.Bound(reason, runstate.MaxSelectionReasonBytes)
}

// slotFree counts the runs holding a developer slot against the configured
// limit, by the same rule the reservation counts. It is read before the merge
// is withdrawn, so a full harness withdraws nothing; Store.ReserveLive is what
// takes the slot. A reconciler with no limit set has no room.
func (r Reconciler) slotFree() (bool, error) {
	if r.Capacity <= 0 {
		return false, nil
	}
	outstanding, err := r.Store.Outstanding()
	if err != nil {
		return false, err
	}
	return holdingDeveloperSlots(r.Store, outstanding, time.Now()) < r.Capacity, nil
}

// renderQueuedUpdateNotes tells the work item its queued merge was withdrawn —
// or found dropped by the forge — to bring its head up to date.
func renderQueuedUpdateNotes(state runstate.State, reason string, dropped bool, account string) string {
	headline := "Yoyodyne withdrew the merge this run left queued with the forge, to bring its head up to date onto the target."
	if dropped {
		headline = "Yoyodyne found the merge this run left queued dropped by the forge while its head was behind the target, and is bringing the head up to date from the run's kept branch rather than handing the item back."
	}
	lines := []string{
		headline,
		"Outcome: " + reason,
		"Run: " + state.RunID,
		fmt.Sprintf("Pull request: #%d %s", state.PullRequest.Number, state.PullRequest.URL),
		"The change is replayed onto the target, checked and reviewed again, and its merge queued again by the same run; if the replay conflicts or the review does not approve it, the run stops and the item is handed back as any run's is.",
	}
	if account != "" {
		lines = append(lines, "", account)
	}
	return strings.Join(lines, "\n")
}

// updatingQueuedHead reports a run the sweep put back at its promotion to bring
// its queued head up to date, and that nothing has taken up yet.
func updatingQueuedHead(state runstate.State) bool {
	return resumableIntegration(state) && state.UpdatingQueuedHead()
}

// updateLostItsHost reports a run a sweep or a forge check put back at its
// promotion to bring its head up to date, which went on past the promotion —
// replayed onto the target and at its checks, at its review, or at a developer
// attempt the gate handed back — and which is still in flight with nothing of
// its own on its record saying who carries it on.
//
// Such a run is hosted by the process that put it back (ContinueUpdates), not
// by a watching session, so a restart onto a new build never asks it to stop:
// the process is ended with the rest of the old build, or by its own time limit
// (forgecheck.CheckTimeout, maintain.ReconcileTimeout), and the run is left at
// whatever step it had reached with no stop recorded. updatingQueuedHead no
// longer matches it, because it is no longer at its promotion, and before this
// nothing else did either: it sat in flight with no process until the claim
// audit gave its item back as abandoned an hour later. ContinueUpdates now
// takes it up again from that step, under its lease — the lease being free is
// the evidence that the process hosting it is gone.
//
// A run the harness's merge queue handed back to catch up with its target
// (mergequeuecatchup.go) is hosted the same way, from the developer attempt
// it was put back at onwards; catchUpNotTakenUp tells the first hosting of it
// from one that lost its process.
//
// A run carrying a park, a stop, or a request for the development manager is
// left to whatever that says continues it.
func updateLostItsHost(state runstate.State) bool {
	if state.Status != runstate.StatusRunning || state.Integration != nil || len(state.IntegrationResumptions) == 0 {
		return false
	}
	switch state.IntegrationResumptions[len(state.IntegrationResumptions)-1].Cause {
	case runstate.CauseQueuedHeadBehind, runstate.CausePersonMergeBehind, runstate.CauseMergeQueueBehind:
	default:
		return false
	}
	if state.WorktreePath == "" || state.Branch == "" || state.BaseCommit == "" || state.TargetBranch == "" || state.ProviderSessionID == "" {
		return false
	}
	if state.RedeployStop != nil || state.ProviderStop != "" || state.Environmental != nil || state.RecoveryHold != nil || recoveryContinuationDue(state) ||
		pausedForUsageLimit(state) || pausedForDirective(state) || pausedForDependency(state) || pausedForCIWait(state) || pausedForTracker(state) || pausedForOperatorHold(state) {
		return false
	}
	switch state.Phase {
	case runstate.PhaseChecking, runstate.PhaseReviewing:
		return true
	case runstate.PhaseDeveloping:
		return handedBackRepair(state)
	default:
		return false
	}
}

// owedUpdateContinuation reports a run ContinueUpdates hosts: one put back at
// its promotion and not yet taken up, or one whose update lost the process
// hosting it part-way through the gate.
func owedUpdateContinuation(state runstate.State) bool {
	return updatingQueuedHead(state) || updateLostItsHost(state)
}

// describeLostHost says what became of the process that was hosting a run's
// update. The worker the run recorded names the build it ran on, so where that
// is not this build the restart onto a new build is named as the cause; where
// it cannot be told, the ending is named without one.
func describeLostHost(state runstate.State) string {
	ran := "the process hosting it"
	if worker := state.Worker; worker != nil && worker.Build != "" && worker.Build != buildinfo.Commit() {
		return fmt.Sprintf("%s ended when the product restarted onto a new build (it ran build %s, and this is %s)", ran, worker.Build, nonEmpty(buildinfo.Commit(), "an unstamped build"))
	}
	return ran + " ended, either for a restart onto a new build or at its own time limit, with nothing recorded about the stop"
}

// renderLostHostNotes tells the item that its update is being carried on after
// the process hosting it ended.
func renderLostHostNotes(state runstate.State) string {
	return strings.Join([]string{
		fmt.Sprintf("Yoyodyne is carrying on bringing this run's change up to date onto %s: %s while the run was at its %s phase.", state.TargetBranch, describeLostHost(state), state.Phase),
		"It goes on from that step in the same worktree and developer session, and checks that had already passed on the same change keep their results. Nothing here says the change is wrong, and no repair attempt is charged for it.",
		"Run: " + state.RunID,
	}, "\n")
}

// UpdateContinuation is what the sweep did about one run it put back at its
// promotion to bring a queued head up to date.
type UpdateContinuation struct {
	Finding        *readmodel.Attention `json:"finding,omitempty"`
	FindingProblem string               `json:"finding_problem,omitempty"`
	Retired        bool                 `json:"retired,omitempty"`
	RunID          string               `json:"run_id"`
	WorkItemID     string               `json:"work_item_id"`
	// Continued reports the run handed to its pipeline. A run left where it was
	// says why in Detail and is not a failure.
	Continued bool     `json:"continued"`
	Detail    string   `json:"detail,omitempty"`
	Outcome   *Outcome `json:"outcome,omitempty"`
	Failure   string   `json:"failure,omitempty"`
	// Stopped reports a run this sweep stopped for the development manager
	// because its continuations kept coming back without taking it up
	// (boundContinuation). Detail then says why.
	Stopped bool `json:"stopped,omitempty"`
	// seen is the run's UpdatedAt as this pass read it under the lease.
	seen time.Time
}

// ContinueUpdates hosts every run the sweep put back at its promotion to bring a
// queued head up to date and that no process holds, and every such run whose
// update went on past its promotion and then lost the process hosting it
// (updateLostItsHost), from the step it had reached. It is the same hosting
// ContinueWaits gives a wait: the run's own pipeline re-enters the run named,
// through Pipeline.Continue, in its own worktree — where the promotion finds the
// target moved, replays the change onto it, and re-earns the gate. A sweep wired
// with no Continue takes this step as a reading and continues nothing.
//
// The run is asked for under its lease and continued after the lease is
// released, because continuing it is the pipeline adopting it. A run a process
// holds is that process's; one that is no longer waiting at its promotion is
// left as it stands.
func (r Reconciler) ContinueUpdates(ctx context.Context) ([]UpdateContinuation, error) {
	if err := r.validate(); err != nil {
		return nil, err
	}
	if r.Continue == nil {
		return nil, nil
	}
	outstanding, err := r.Store.Outstanding()
	if err != nil {
		return nil, fmt.Errorf("discover outstanding runs: %w", err)
	}
	var results []UpdateContinuation
	var launched []int
	for _, recorded := range outstanding {
		if !owedUpdateContinuation(recorded) {
			continue
		}
		result := UpdateContinuation{RunID: recorded.RunID, WorkItemID: recorded.WorkItemID}
		state, lease, err := r.Store.AdoptRun(ctx, recorded.RunID)
		result.seen = state.UpdatedAt
		switch {
		case errors.Is(err, runstate.ErrRunHeld):
			result.Detail = "a live process holds this run, so it is updating it itself"
		case err != nil:
			result.Failure = fmt.Errorf("adopt run %s: %w", recorded.RunID, err).Error()
		case !owedUpdateContinuation(state):
			lease.Release()
			result.Detail = "the run is no longer waiting at its promotion, so it is left as it stands"
		case catchUpNotTakenUp(state):
			// The merge queue put this run back for one of its attempts to catch up
			// with its target and nothing has taken it up yet: this is its first
			// hosting, not a lost one, so the item already carries the queue's note.
			retired, handled, retirementErr := (RunRetirer{Runs: r.Store, Tracker: r.Tracker, Now: r.clock().Now()}).Retire(ctx, state)
			lease.Release()
			switch {
			case retirementErr != nil:
				result.Failure = retirementErr.Error()
			case handled:
				result.Retired = retired.Retirement != nil
				result.Detail = retirementReason(retired)
			default:
				result.Continued = true
				result.Detail = state.IntegrationResumptions[len(state.IntegrationResumptions)-1].Reason
			}
		case updateLostItsHost(state):
			retired, handled, retirementErr := (RunRetirer{Runs: r.Store, Tracker: r.Tracker, Now: r.clock().Now()}).Retire(ctx, state)
			var refused *OutsideNamedEpicsError
			if !handled && retirementErr == nil {
				refused, retirementErr = r.waitForEpic(ctx, state)
			}
			lease.Release()
			switch {
			case retirementErr != nil:
				result.Failure = retirementErr.Error()
			case handled:
				result.Retired = retired.Retirement != nil
				result.Detail = retirementReason(retired)
			case refused != nil:
				result.Detail = refused.Error()
			case state.EpicWait != nil:
				// It stopped by itself, and its record and the item already say so.
				result.Continued = true
				result.Detail = fmt.Sprintf("the run waited for its epic since %s and may go on now, so this sweep carries the update on from its %s phase", state.EpicWait.Since.UTC().Format(time.RFC3339), state.Phase)
			default:
				result.Continued = true
				result.Detail = fmt.Sprintf("%s while the run was at its %s phase, so this sweep carries the update on from that step", describeLostHost(state), state.Phase)
				// The note is best effort: the continuation's own record and the
				// finding below say the same, so a tracker that refuses it costs the
				// run nothing.
				noteCtx, cancel := trackerCallContext(ctx)
				_, _ = r.Tracker.RecordOutcome(noteCtx, state.WorkItemID, renderLostHostNotes(state))
				cancel()
			}
		default:
			retired, handled, retirementErr := (RunRetirer{Runs: r.Store, Tracker: r.Tracker, Now: r.clock().Now()}).Retire(ctx, state)
			var refused *OutsideNamedEpicsError
			if !handled && retirementErr == nil {
				refused, retirementErr = r.waitForEpic(ctx, state)
			}
			lease.Release()
			switch {
			case retirementErr != nil:
				result.Failure = retirementErr.Error()
			case handled:
				result.Retired = retired.Retirement != nil
				result.Detail = retirementReason(retired)
			case refused != nil:
				result.Detail = refused.Error()
			default:
				result.Continued = true
				result.Detail = state.IntegrationResumptions[len(state.IntegrationResumptions)-1].Reason
			}
		}
		results = append(results, result)
		if result.Continued {
			launched = append(launched, len(results)-1)
		}
	}
	var wait sync.WaitGroup
	for _, index := range launched {
		wait.Add(1)
		go func(result *UpdateContinuation) {
			defer wait.Done()
			outcome, err := r.Continue(ctx, result.WorkItemID, result.RunID)
			if err == nil || outcome.RunID != "" || outcome.Paused {
				result.Outcome = &outcome
				if outcome.Retirement != nil {
					result.Retired = true
					result.Detail = outcome.Summary
				}
			}
			switch {
			case err == nil:
			case leftWaiting(err):
				result.Continued, result.Detail = false, err.Error()
			default:
				result.Failure = err.Error()
			}
		}(&results[index])
	}
	wait.Wait()
	for index := range results {
		result := &results[index]
		// A continuation that never took the run up is held to the one limit on
		// continuations that get nowhere (boundContinuation).
		if result.Continued {
			r.boundContinuation(ctx, continuationTried{
				RunID: result.RunID, Seen: result.seen, Tried: "bring its change up to date with its target",
				Owed: owedUpdateContinuation, Outcome: result.Outcome, Failure: result.Failure,
			}).apply(&result.Detail, &result.Failure, &result.Stopped)
		}
		if result.Continued || result.Retired || result.Failure != "" {
			result.Finding, result.FindingProblem = r.recordReconcileFinding(ctx, result.RunID, runstate.ReconcileRun, result.Failure)
		}
	}
	return results, nil
}

var _ ReconcileChecks = publish.GitHub{}

// waitForEpic leaves a run already put back to be brought up to date waiting for
// its epic, under the lease the caller holds, where its item may not go on.
func (r Reconciler) waitForEpic(ctx context.Context, state runstate.State) (*OutsideNamedEpicsError, error) {
	refused := r.MayStart.refuseContinuing(state)
	if refused == nil {
		return nil, nil
	}
	_, err := recordEpicWait(ctx, r.Store, state, r.clock().Now())
	return refused, err
}

// requeueUntouchedDrop queues once more a merge GitHub's own merge queue
// dropped because its checks on the queue's merge commit failed only in tests
// the change does not touch. Rerunning the failed job on that merge commit
// would not put the request back in the queue; queuing the merge again does,
// and GitHub builds a fresh merge commit and runs its checks on it. The request
// is written on the publication before it is made, under the target's
// promotion lease, and a head is given one: a second drop, or any drop that is
// not confined to untouched tests, is settled as before, and says carries the
// sentence naming the tests for that settlement.
//
// decided is the drop settled here, the merge queued again.
func (r Reconciler) requeueUntouchedDrop(ctx context.Context, state *runstate.State) (result Reconciliation, decided bool, says string, err error) {
	published := *state.PullRequest
	target := state.Integration.TargetBranch
	if r.Drops == nil || r.JobLogs == nil {
		return Reconciliation{}, false, "", nil
	}
	changed, unknown := []string(nil), "nothing is wired to this harness to list the pull request's files"
	if r.Checks != nil {
		reading, readErr := r.Checks.Checks(ctx, published.Number, target)
		if readErr != nil {
			unknown = "the pull request's files could not be read (" + oneline.Bound(readErr.Error(), 200) + ")"
		} else {
			changed, unknown = reading.Files, listedChangeUnknown(reading.Files)
		}
	}
	drop := readQueueDrop(ctx, r.Drops, r.JobLogs, published.Number, changed, unknown, r.clock().Now())
	earlier := published.QueueRerun
	says = queueDropSays(drop, earlier, published.HeadCommit)
	if !drop.Removed || !drop.Untouched || (earlier != nil && earlier.HeadCommit == published.HeadCommit) || state.ReviewDecision != runstate.ReviewApprove {
		return Reconciliation{}, false, says, nil
	}
	promotion, err := r.Store.LeasePromotion(ctx, target)
	if err != nil {
		return reconciliationOf(*state, ActionUnsettled), true, "", fmt.Errorf("wait for a turn to queue the merge of pull request %d again: %w", published.Number, err)
	}
	defer func() { _ = promotion.Release() }()
	rerun := newQueueRerun(published.HeadCommit, drop, r.clock().Now())
	recorded, err := r.Store.Update(ctx, state.RunID, runstate.QueueRerunRecorded{Number: published.Number, Rerun: rerun, At: r.clock().Now()})
	if err != nil {
		return reconciliationOf(*state, ActionUnsettled), true, "", fmt.Errorf("record the further run of the checks of pull request %d on run %s: %w", published.Number, state.RunID, err)
	}
	if recorded.PullRequest == nil || recorded.PullRequest.QueueRerun == nil {
		return Reconciliation{}, false, says, nil
	}
	method := mergeMethod
	if published.MergeMethod != "" {
		method = publish.MergeMethod(published.MergeMethod)
	}
	_, mergeErr := r.Publisher.Merge(ctx, publish.MergeRequest{Number: published.Number, HeadCommit: published.HeadCommit, Method: method})
	refused := ""
	if mergeErr != nil {
		refused = oneline.Bound("GitHub would not take the merge again: "+mergeErr.Error(), 400)
	}
	settleUntouchedRerun(&rerun, refused, r.clock().Now())
	answer := runstate.QueueRerunRecorded{Number: published.Number, Rerun: rerun, At: r.clock().Now()}
	if refused == "" {
		queuedAt := r.clock().Now()
		answer.QueuedAt = &queuedAt
	}
	answered, err := r.Store.Update(ctx, state.RunID, answer)
	if err != nil {
		return reconciliationOf(*state, ActionUnsettled), true, "", fmt.Errorf("record GitHub's answer to queuing pull request %d again on run %s: %w", published.Number, state.RunID, err)
	}
	// The sweep carries on from the record as stored, so its later save is not
	// refused as stale, with the forge's reading of the request it already took
	// kept on it.
	observed := *state.PullRequest
	*state = answered
	if state.PullRequest != nil {
		carried := *state.PullRequest
		carried.State, carried.Merged = observed.State, observed.Merged
		state.PullRequest = &carried
	}
	if refused != "" {
		return Reconciliation{}, false, queueDropSays(drop, &rerun, published.HeadCommit), nil
	}
	result = reconciliationOf(*state, ActionQueued)
	result.Detail = fmt.Sprintf("GitHub's merge queue dropped pull request %d because its checks on the queue's merge commit failed only in tests this change does not touch (%s), so the harness queued the merge once more and GitHub runs its checks again on a fresh merge commit",
		published.Number, drop.Checks.Tests.Describe())
	return result, true, "", nil
}
