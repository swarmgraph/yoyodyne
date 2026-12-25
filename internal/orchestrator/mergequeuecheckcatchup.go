package orchestrator

// A change the harness's merge queue hands back because a configured check
// failed on its candidate — the target with the change merged onto it — while
// the same check passed on the target alone at the candidate's base.
//
// Such a change passed its checks and its review on its own base, and the
// target passes the check too: what fails is the two together, because the
// target moved under the change while it waited. That is the same event as a
// target that moved so the change no longer merges (mergequeuecatchup.go), and
// stopping the run for the development manager would spend a decision and a
// repair attempt, or a fresh run, on what is one round of bringing the change
// up to date. So the hand-back gives the run one attempt of its own
// (runstate.QueueCheckCatchUp): the run is put back live at its developer
// attempt with the failing check, its failing tests and the end of its output
// as its repair input, before any developer is invoked, and the reconciling
// sweep hosts it (ContinueUpdates), as it hosts a conflict's catch-up. The
// resumed run moves the change onto the target (moveOntoTargetForRepair, noteCheckCatchUpMoved)
// and hands it, with the failing check, to the session that wrote it, which
// knows the change; the attempt is made again on a resume without being
// counted, so it is charged to neither the repair attempts nor the run count.
// The change is then checked and reviewed again and admits itself to the queue
// again, as any approved change does.
//
// Nothing about the checks or the review is loosened. A failing check or a
// review that does not approve after the attempt goes round the repair loop
// under the run's repair attempts, and a run with none left stops for the
// development manager as it always has. A second hand-back of this kind finds
// the attempt used and is handed back as before, with the stop saying so
// (checkCatchUpRefusal).

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// checkCatchUpRefusal says why a hand-back for a check that failed only on the
// candidate does not get the run's attempt to catch up, and is empty where it
// does. It reads the run's record and the hand-back, and refuses everything a
// conflict's catch-up refuses (catchUpRefusal) but the conflict itself and the
// count of conflicts.
func checkCatchUpRefusal(state runstate.State, handback runstate.MergeQueueHandback, rebuildable bool) string {
	switch {
	case !handback.BasePassed || handback.Conflict != nil:
		return "the queue handed it back for something other than a check that failed only with the change merged onto the target"
	case state.QueueCheckCatchUp != nil:
		return fmt.Sprintf("this run already used its one attempt to bring its change up to date after a check failed on its merge queue candidate (at %s, for %s)",
			state.QueueCheckCatchUp.UsedAt.UTC().Format(time.RFC3339), state.QueueCheckCatchUp.Check)
	}
	// Everything else a catch-up needs is what a conflict's needs; that check
	// reads the conflict first, so it is asked with one it then passes over.
	asked := handback
	asked.Conflict = &runstate.MergeQueueConflict{}
	return catchUpRefusal(withReconciliationsLeft(state), asked, rebuildable)
}

// withReconciliationsLeft is the run as catchUpRefusal reads it for a failed
// check's catch-up, which the count of conflict catch-ups does not limit.
func withReconciliationsLeft(state runstate.State) runstate.State {
	state.Reconciliation, state.EarlierReconciliations = nil, nil
	return state
}

// failedQueueCheckTests is the failing tests a hand-back names, for the run's
// record and the item's note.
func failedQueueCheckTests(failed *runstate.MergeQueueFailedCheck) []string {
	if failed == nil {
		return nil
	}
	var tests []string
	if failed.Tests != nil {
		for _, test := range failed.Tests.Tests {
			named := test.Name
			if strings.TrimSpace(test.File) != "" {
				named += " (" + test.File + ")"
			}
			tests = append(tests, named)
		}
	}
	if failed.ForgeTests != nil {
		for _, test := range failed.ForgeTests.Tests {
			tests = append(tests, test.Name+" ("+test.Package+")")
		}
	}
	return runstate.BoundQueueCheckCatchUpTests(tests)
}

// failedQueueCheckSays names the check and its failing tests in one line.
func failedQueueCheckSays(check string, tests []string) string {
	if len(tests) == 0 {
		return check + ", which names no failing tests"
	}
	return fmt.Sprintf("%s, failing %s", check, strings.Join(tests, ", "))
}

// mergeQueueCheckCatchUpNotes is what the item is told when its run is given
// the attempt.
func mergeQueueCheckCatchUpNotes(entry runstate.MergeQueueEntry, handback runstate.MergeQueueHandback, check string, tests []string, marker string) string {
	lines := []string{
		fmt.Sprintf("The merge queue handed this change back because %s failed on its candidate, %s at %s with the change merged onto it, while the same check passes on %s alone at that commit, as entry %d. The failing check: %s.",
			check, entry.TargetBranch, shortCommit(handback.TargetBase), entry.TargetBranch, entry.Order, failedQueueCheckSays(check, tests)),
		fmt.Sprintf("Run %s gets its one attempt to bring the change up to date with %s: the change is moved onto %s, the developer session that wrote it is given the failing check and the end of its output, the change is checked and reviewed again, and it rejoins the queue by itself. This attempt is not a repair attempt and not a fresh run. If it does not pass its checks and review, the run goes on as any run does, and stops for the development manager once its repair attempts are spent.",
			entry.RunID, entry.TargetBranch, entry.TargetBranch),
		marker,
	}
	if failed := handback.FailedCheck; failed != nil && failed.Output != "" {
		lines = append(lines, failedCheckOutputTitle+boundedTail(failed.Output, maxHandbackNoteOutputBytes))
	}
	return strings.Join(lines, "\n")
}

// catchUpFailedCheck gives a run whose queued change failed a check only with
// the target merged under it its one attempt to bring the change up to date,
// and reports whether it did. false with no error is a hand-back that does not
// get it, which goes on to the stop it always got, with why not returned for
// that stop to say.
//
// The run is written live before the item is told, so a refused save never
// leaves a note claiming an attempt nobody is making; a hand-back given again
// after the run was written only finishes the note.
func (h MergeQueueRunHandback) catchUpFailedCheck(ctx context.Context, entry runstate.MergeQueueEntry, handback runstate.MergeQueueHandback, state runstate.State, marker string) (bool, string, error) {
	if h.CatchUp == nil || h.Capacity <= 0 || !handback.BasePassed || handback.Conflict != nil {
		return false, "", nil
	}
	check := strings.TrimSpace(handbackCheck(handback.Reason))
	if handback.FailedCheck != nil && strings.TrimSpace(handback.FailedCheck.Command) != "" {
		check = handback.FailedCheck.Command
	}
	check = nonEmpty(check, "a configured check")
	tests := failedQueueCheckTests(handback.FailedCheck)
	notes := mergeQueueCheckCatchUpNotes(entry, handback, check, tests, marker)
	// A catch-up already made for this hand-back is only finished.
	if made := state.QueueCheckCatchUp; made != nil && made.EntryID == entry.EntryID && state.MakingQueueCheckCatchUp() {
		return true, "", h.noteCatchUp(ctx, entry, notes)
	}
	if refusal := checkCatchUpRefusal(state, handback, h.Checkouts != nil); refusal != "" {
		return false, refusal, nil
	}
	item, err := h.Tracker.Show(ctx, entry.WorkItemID)
	if err != nil {
		return false, "", fmt.Errorf("read %s: %w", entry.WorkItemID, err)
	}
	// As for a conflict's catch-up: an item somebody blocked or closed while the
	// change waited is not one the harness puts a developer back to work on by
	// itself, and one that reads open is claimed again for the run below.
	if item.Status != "in_progress" && item.Status != "open" {
		return false, fmt.Sprintf("its item is %s rather than in progress", nonEmpty(item.Status, "of no recorded status")), nil
	}
	if refused := h.MayStart.refuseRun(maystart.BringUpToDate, entry.WorkItemID); refused != nil {
		return false, "", MergeQueueCatchUpWaiting{RunID: entry.RunID, TargetBranch: entry.TargetBranch, Why: refused.Error()}
	}
	adopted, lease, err := h.CatchUp.AdoptRun(ctx, entry.RunID)
	if errors.Is(err, runstate.ErrRunHeld) {
		return false, "", MergeQueueCatchUpWaiting{RunID: entry.RunID, TargetBranch: entry.TargetBranch, Why: "another process holds the run"}
	}
	if err != nil {
		return false, "", fmt.Errorf("take run %s to bring its change up to date: %w", entry.RunID, err)
	}
	defer func() { _ = lease.Release() }()
	// Read again under the lease: what was read before it is only a snapshot.
	if refusal := checkCatchUpRefusal(adopted, handback, h.Checkouts != nil); refusal != "" {
		return false, refusal, nil
	}
	if checkoutReadyToTakeUp(ctx, h.Checkout, entry.RunID) != nil {
		return false, "", MergeQueueCatchUpWaiting{RunID: entry.RunID, TargetBranch: entry.TargetBranch, Why: "the main checkout has uncommitted changes, so the run is not made live and holds no developer slot"}
	}
	if checkoutGone(adopted) {
		rebuilt, refusal, err := h.rebuildCheckout(ctx, adopted)
		if refusal != "" || err != nil {
			return false, refusal, err
		}
		adopted = rebuilt
	}
	if item.Status == "open" {
		if err := h.reclaimItemForCatchUp(ctx, entry); err != nil {
			return false, "", err
		}
	}
	live := checkCatchUpState(adopted, entry, handback, check, tests, marker, h.now())
	if err := h.CatchUp.ReserveLive(withPairs(ctx, h.SlotPairs), live, h.Capacity); err != nil {
		if capacity, taken := slotTakenMeanwhile(err); taken {
			return false, "", MergeQueueCatchUpWaiting{RunID: entry.RunID, TargetBranch: entry.TargetBranch, Why: slotWentElsewhere(capacity)}
		}
		return false, "", fmt.Errorf("put run %s back to bring its change up to date with %s: %w", entry.RunID, entry.TargetBranch, err)
	}
	return true, "", h.noteCatchUp(ctx, entry, notes)
}

// checkCatchUpState is the run put back live at its developer attempt with the
// failing check as its repair input and the attempt recorded, ahead of any
// developer being invoked. The move itself is the run store's
// (runstate.State.PutBackToCatchUpWithFailedQueueCheck).
func checkCatchUpState(state runstate.State, entry runstate.MergeQueueEntry, handback runstate.MergeQueueHandback, check string, tests []string, marker string, now time.Time) runstate.State {
	failure := handbackCheckFailure(handback, marker, check)
	catchUp := runstate.QueueCheckCatchUp{
		EntryID: entry.EntryID, TargetBranch: entry.TargetBranch, TargetCommit: handback.TargetBase,
		Check: check, Tests: tests,
	}
	reason := fmt.Sprintf("%s failed on the merge queue's candidate for entry %d, %s at %s with the change merged onto it, and passes on %s alone at that commit (%s), so the run was put back for an attempt to bring the change up to date, checked and reviewed again, and admitted to the queue again; it is not a repair attempt and not a fresh run",
		check, entry.Order, entry.TargetBranch, shortCommit(handback.TargetBase), entry.TargetBranch, failedQueueCheckSays(check, tests))
	return state.PutBackToCatchUpWithFailedQueueCheck(failure, catchUp, boundedReason(reason), now)
}

// noteCheckCatchUpMoved records the change as moved onto the target for its
// attempt to catch up after a check failed on its merge queue candidate, which
// moveOntoTargetForRepair makes and saves as it makes a conflict's: the
// failure is only reproducible, and only answerable, on top of the target. The
// move leaves the change as uncommitted work above the target, and files that
// no longer merge, where the target moved again since the candidate was built,
// between Git's conflict markers, named here for the prompt. Recorded, it is
// what keeps a run taken up again after the move from moving the change again.
func (a *activeRun) noteCheckCatchUpMoved(rebase gitworktree.Rebase) {
	catchUp := *a.state.QueueCheckCatchUp
	catchUp.Moved, catchUp.MovedOnto = true, rebase.BaseCommit
	catchUp.Conflicts, _ = runstate.BoundConflictPaths(rebase.Conflicts)
	a.state.QueueCheckCatchUp = &catchUp
}

// queueCheckCatchUpPrompt is what the developer making the attempt is given:
// why the change is back, that it is now on top of the target, and the failing
// check as a repair of it is given it.
func queueCheckCatchUpPrompt(invariants, scratchDirectory string, checks []string, limits gitworktree.DiffLimits, failure runstate.CheckFailure, catchUp runstate.QueueCheckCatchUp) string {
	var prompt strings.Builder
	prompt.WriteString(developerContract(scratchDirectory, checks, limits))
	prompt.WriteString("\n\n")
	prompt.WriteString(deliveredInvariantSection(invariants))
	prompt.WriteString("# A check fails with your change merged onto the target: bring it up to date\n\n")
	fmt.Fprintf(&prompt, "Your change passed its checks and was approved by an independent reviewer, and waited in the merge queue. While it waited, %s moved. The queue merged your change onto %s and ran the checks there, and %s failed, while the same check passes on %s without your change. So what fails is your change together with what %s did since you wrote it.\n\n",
		catchUp.TargetBranch, catchUp.TargetBranch, failedQueueCheckSays(catchUp.Check, catchUp.Tests), catchUp.TargetBranch, catchUp.TargetBranch)
	fmt.Fprintf(&prompt, "Your change has been moved onto %s for you, as uncommitted work in your worktree, so you can run the check and see the failure yourself. Make the check pass with the change on top of %s, keeping what the target does and what your change does. Do not start the work over. ", catchUp.TargetBranch, catchUp.TargetBranch)
	if len(catchUp.Conflicts) > 0 {
		fmt.Fprintf(&prompt, "%s also moved again after the queue's check, and these files no longer merge; they are in your worktree between Git's conflict markers, and you resolve them too, leaving no markers behind: %s. ", catchUp.TargetBranch, strings.Join(catchUp.Conflicts, ", "))
	}
	prompt.WriteString("This is the one attempt this run gets to bring its change up to date after a check fails this way. It is not counted against your repair attempts. The checks and an independent review both run again on what you produce, and the change then rejoins the queue by itself. If the two cannot both stand, because the target did this work differently or made it unnecessary, say so plainly in your summary rather than forcing a change.\n\n")
	fmt.Fprintf(&prompt, "Command: %s\nExit code: %d\n\n", failure.Command, failure.ExitCode)
	if failure.Output != "" {
		prompt.WriteString("Captured output from the queue's candidate:\n\n```\n")
		prompt.WriteString(failure.Output)
		prompt.WriteString("\n```\n\n")
	}
	prompt.WriteString("Finish with a concise summary of what you changed and why. Do not commit: the harness makes every commit in this worktree.")
	return prompt.String()
}
