package orchestrator

import (
	"context"
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// ReconcileMergeQueues is what the sweep reads of the harness's merge queues:
// whether the entry a run's approved change was admitted as still stands, and,
// where it does not, whether the queue still lists it and what its landing
// record says became of it. It reads and never writes; the queue's own driver
// is the only thing that moves an entry.
type ReconcileMergeQueues interface {
	Entries(key runstate.MergeQueueKey) ([]runstate.MergeQueueEntry, error)
	Standing(key runstate.MergeQueueKey, runID string) (runstate.MergeQueueEntry, bool, error)
	Landing(key runstate.MergeQueueKey, entryID string) (runstate.MergeQueueLanding, bool, error)
}

var _ ReconcileMergeQueues = (*runstate.MergeQueueStore)(nil)

// waitsOnMergeQueue reports a run whose approved change was admitted to the
// harness's merge queue and has not landed: nothing about it is the sweep's to
// finish, because the queue lands the change and records the landing on the run
// as its integration, or hands the change back and records that.
//
// Such a run ends succeeded in its cleaning-up phase with no integration, which
// is not outstanding, so the sweep meets one only when it listed the run while
// its process was still recording the admission and adopted it once that
// process had ended — the listing is a snapshot, and a slow sweep reads it
// minutes later. Every other reading below would then call it interrupted with
// nothing integrated, which is how approved changes waiting in the queue were
// stopped as runs nothing could finish.
//
// The record keeps its admission after the queue hands the change back, and a
// repair of the change makes the run live again with the admission still on
// it. Such a run is the repair's, not the queue's, so a run still in flight is
// treated as waiting only where the queue still holds the very entry its record
// names (settleMergeQueueWait).
func waitsOnMergeQueue(state runstate.State) bool {
	return state.MergeQueue != nil && state.Integration == nil
}

// settleMergeQueueWait decides a run waiting on the merge queue from the queue
// itself, and reports whether it decided the run at all. While the entry stands
// the run is left exactly as it is, and a run whose process died after writing
// the admission and before ending is ended waiting, as that process would have
// ended it. A finished run whose entry is gone, or that the queue gave up
// without landing and without telling the run, is stopped with that as its
// reason, so the development manager is asked about a change that is still on
// its branch. A run in flight whose entry is not standing is not decided here:
// it is a handed-back change under repair, which the rest of the sweep reads.
func (r Reconciler) settleMergeQueueWait(ctx context.Context, state runstate.State) (Reconciliation, bool, error) {
	admitted := *state.MergeQueue
	waiting := fmt.Sprintf("its approved change was admitted to the %s merge queue for %s as entry %d",
		modeName(admitted.Mode), admitted.TargetBranch, admitted.Order)
	inFlight := !state.Status.Terminal()
	// A run the queue already handed back records that itself, with its blocker
	// and its reason; settling it again would put the sweep's words over the
	// queue's.
	if !inFlight && state.Status != runstate.StatusSucceeded {
		result := reconciliationOf(state, ActionBlocked)
		if strings.TrimSpace(state.Blocker) == "" {
			result.Action = ActionFailed
		}
		result.Detail = fmt.Sprintf("%s, and the run has already ended %s; it is left as it recorded itself", waiting, state.Status)
		return result, true, nil
	}
	if r.MergeQueues == nil {
		if inFlight {
			return Reconciliation{}, false, nil
		}
		// A sweep that cannot read the queue cannot say the entry is gone, and
		// the run's own record says it stands, so the run is left waiting.
		result := reconciliationOf(state, ActionQueued)
		result.Detail = waiting + "; this sweep cannot read the queue, so the run is left waiting on it"
		return result, true, nil
	}
	entry, standing, err := r.MergeQueues.Standing(admitted.Key(), state.RunID)
	if err != nil {
		return reconciliationOf(state, ActionUnsettled), true, fmt.Errorf("read the merge queue entry of run %s: %w", state.RunID, err)
	}
	if inFlight && (!standing || entry.EntryID != admitted.EntryID) {
		return Reconciliation{}, false, nil
	}
	if standing {
		if inFlight {
			// The admission is durable and the queue holds it, so the one step the
			// dead process had left was ending the run as waiting.
			ended, err := r.Store.Update(ctx, state.RunID, runstate.QueuedRunCompleted{At: r.clock().Now()})
			if err != nil {
				return reconciliationOf(state, ActionUnsettled), true, fmt.Errorf("end run %s as waiting on the merge queue: %w", state.RunID, err)
			}
			state = ended
		}
		result := reconciliationOf(state, ActionQueued)
		result.Detail = fmt.Sprintf("the run is waiting on the merge queue: its approved change is entry %d in the %s merge queue for %s, which lands it or hands it back to this run",
			entry.Order, modeName(entry.Mode), entry.TargetBranch)
		return result, true, nil
	}
	entries, err := r.MergeQueues.Entries(admitted.Key())
	if err != nil {
		return reconciliationOf(state, ActionUnsettled), true, fmt.Errorf("read the merge queue for %s: %w", admitted.TargetBranch, err)
	}
	reason := waiting + ", and the queue no longer has that entry and landed nothing; the change is still on the run's branch"
	for _, listed := range entries {
		if listed.RunID != state.RunID {
			continue
		}
		landing, found, err := r.MergeQueues.Landing(admitted.Key(), listed.EntryID)
		if err != nil {
			return reconciliationOf(state, ActionUnsettled), true, fmt.Errorf("read the landing record of merge queue entry %d: %w", listed.Order, err)
		}
		reason = waiting + ", and the queue let the entry go without landing it and without handing the change back to this run; the change is still on the run's branch"
		if found && landing.PassedOver != nil {
			// The development manager passed the entry over, writing only the
			// queue's record of it; what becomes of the run is hers to decide, so
			// stopping it here would decide it for her.
			result := reconciliationOf(state, ActionBlocked)
			result.Detail = fmt.Sprintf("%s, and %s passed the entry over (%s); the run is left as it recorded itself",
				waiting, landing.PassedOver.By, landing.PassedOver.Reason)
			return result, true, nil
		}
		if found && landing.Handback != nil {
			handback := *landing.Handback
			if handbackOwed(handback) {
				// The queue has handed the change back and not yet given that to
				// the run, which it does on a later pass with its own reason and
				// blocker; stopping the run here would put a second, different
				// account on the item before the queue's arrives.
				result := reconciliationOf(state, ActionQueued)
				result.Detail = fmt.Sprintf("%s, and the queue has handed the change back (%s) but not yet given that to this run; the queue gives it on a later pass, so the run is left for it",
					waiting, handback.Reason)
				if wait, recorded := state.ConflictWaitFor(listed.EntryID); recorded && wait.Says() != "" {
					result.Detail += "; " + wait.Says()
				}
				return result, true, nil
			}
			if handback.IsSetAside() {
				// The queue kept the change for the development manager without
				// writing to this run's record — because the record refused the
				// hand-back, or because she set the entry aside — and the run is on
				// her list as it stands; stopping it here would write the record the
				// set-aside left alone.
				result := reconciliationOf(state, ActionBlocked)
				result.Detail = fmt.Sprintf("%s, and the queue set the entry aside (%s), keeping the change for the development manager; the run is left as it recorded itself",
					waiting, handback.SetAside)
				return result, true, nil
			}
			if handback.Continuation == runstate.MergeQueueReleased && handback.TransferTo != "" {
				// The entry left this queue to be admitted to the other one, which
				// records the new entry on the run itself.
				result := reconciliationOf(state, ActionQueued)
				result.Detail = fmt.Sprintf("%s, and the queue released the entry to move it to the %s merge queue, so the run is left waiting on that move",
					waiting, modeName(handback.TransferTo))
				return result, true, nil
			}
			reason = fmt.Sprintf("%s, and the queue handed the change back: %s; the change is still on the run's branch", waiting, handback.Reason)
		}
		break
	}
	result, err := r.stopLeftByMergeQueue(ctx, state, reason)
	return result, true, err
}

// cleanupCommit is the commit a landed run's branch and worktree are proven
// against before they are removed. A run's own promotion fast-forwards the
// target onto the run's branch, so that is its integration's source commit. The
// merge queue lands a candidate it built elsewhere — a merge commit whose second
// parent is the approved head — and records that candidate as the integration,
// so the run's own branch and worktree stand at the approved head, which the
// landed commit contains. Cleanup still proves that head is on the target before
// it removes anything. The approved head is taken only while it is still the
// run's own last commit: a run repaired after a handback and promoted some other
// way has moved on from the head it once queued.
func cleanupCommit(state runstate.State) string {
	// A resolved entry's head is its resolved head (Head).
	if queued := state.MergeQueue; queued != nil && queued.Head() != "" && queued.Head() == state.HarnessCommit &&
		state.Integration.SourceCommit != queued.Head() {
		return queued.Head()
	}
	return state.Integration.SourceCommit
}

// stopLeftByMergeQueue stops a run whose queue entry is gone, the way the
// queue's own handback stops one: the item is blocked naming why, the run is
// failed with the same reason and its blocker, and the run is put in front of
// the development manager. The branch and worktree are left where they are.
func (r Reconciler) stopLeftByMergeQueue(ctx context.Context, state runstate.State, reason string) (Reconciliation, error) {
	itemStatus, err := r.itemStatus(ctx, state.WorkItemID)
	if err != nil {
		return reconciliationOf(state, ActionUnsettled), err
	}
	observation, err := r.observeArtifacts(ctx, state)
	if err != nil {
		return reconciliationOf(state, ActionUnsettled), err
	}
	notes, err := r.recordBlocker(ctx, state, itemStatus, observation, reason)
	if err != nil {
		return reconciliationOf(state, ActionUnsettled), err
	}
	stopped, err := r.Store.Update(ctx, state.RunID, runstate.MergeQueueEntryLost{
		Blocker: runstate.RecordBlocker(notes),
		Failure: runstate.RecordFailure(reason),
		At:      r.clock().Now(),
	})
	if err != nil {
		return reconciliationOf(state, ActionUnsettled), fmt.Errorf("record the stop of run %s: %w", state.RunID, err)
	}
	state = stopped
	result := reconciliationOf(state, ActionBlocked)
	result.Detail = reason
	result.DocketProblem = r.docketStoppedRun(state)
	return result, nil
}

// admissionUnrecorded reports a run in flight at its integrating phase, with
// its approval standing and nothing landed, whose record names no merge queue
// admission. A process that admitted the change to the queue and then could
// not write the admission onto the run leaves exactly this behind
// (leftInFlightForQueue), and so does one that died between the two writes.
func admissionUnrecorded(state runstate.State) bool {
	return state.MergeQueue == nil && state.Integration == nil && state.Status.InFlight() &&
		state.Phase == runstate.PhaseIntegrating && state.ApprovedAwaitingIntegration() &&
		strings.TrimSpace(state.RepositoryID) != "" && strings.TrimSpace(state.TargetBranch) != ""
}

// adoptUnrecordedAdmission asks the queue of the run's target whether it holds
// an entry for the run, and reports whether it decided the run. Where the entry
// stands, the admission is written onto the run and the run ended waiting on
// the queue, which is what the process that admitted it had left to do; a run
// whose change the queue holds is never read as interrupted and failed. Where
// no entry stands, or the queue cannot be read, the run is left to the rest of
// the sweep exactly as before.
func (r Reconciler) adoptUnrecordedAdmission(ctx context.Context, state runstate.State) (Reconciliation, bool, error) {
	key := runstate.MergeQueueKey{Repository: state.RepositoryID, TargetBranch: state.TargetBranch}
	entry, standing, err := r.MergeQueues.Standing(key, state.RunID)
	if err != nil || !standing {
		return Reconciliation{}, false, nil
	}
	now := r.clock().Now()
	if _, err := r.Store.Update(ctx, state.RunID, runstate.MergeQueueAdmitted{Record: entry.AdmissionRecord(), At: now}); err != nil {
		return reconciliationOf(state, ActionUnsettled), true, fmt.Errorf("record on run %s the merge queue entry that holds its change: %w", state.RunID, err)
	}
	ended, err := r.Store.Update(ctx, state.RunID, runstate.QueuedRunCompleted{At: now})
	if err != nil {
		return reconciliationOf(state, ActionUnsettled), true, fmt.Errorf("end run %s as waiting on the merge queue: %w", state.RunID, err)
	}
	result := reconciliationOf(ended, ActionQueued)
	result.Detail = fmt.Sprintf("the run is waiting on the merge queue: its approved change is entry %d in the %s merge queue for %s, which its record did not yet name; the admission is now recorded, and the queue lands the change or hands it back to this run",
		entry.Order, modeName(entry.Mode), entry.TargetBranch)
	return result, true, nil
}
