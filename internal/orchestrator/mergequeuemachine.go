package orchestrator

import (
	"context"
	"fmt"
	"slices"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The merge queue's side of a check the machine failed (machineshort.go). The
// waits and reruns are kept on the candidate's generation, and every entry
// keeps its place while they last. Where the reruns are spent, the entry leaves
// the queue with its change kept and nothing charged to it. Where the time for
// waiting is spent, the development manager is told once and the queue as a
// whole is held (runstate.MergeQueueLongWaits): no candidate is built, checked
// or reviewed, whichever entry is first and wherever the target stands, until
// the machine has room. Neither hands the change back to its developer.
//
// Only the candidate being worked waits. What is checked ahead of it is stopped
// as its wait begins and not started while it lasts, and a check the machine
// fails on a candidate checked ahead is recorded and left for when the queue
// reaches that entry, so it spends no waits, holds nothing, and tells nobody.

// machineLedger keeps the waits on the generation. A session about to restart
// onto a new build cuts a wait short, and the one that comes back finishes it.
func (w MergeQueueWorker) machineLedger(lease *runstate.Lease, key runstate.MergeQueueKey, generation *runstate.MergeQueueGeneration, commit string, stages *queueCheckStages) machineLedger {
	return machineLedger{
		commit: commit,
		waits:  func() []runstate.MachineWait { return generation.MachineWaits },
		record: func(_ context.Context, wait runstate.MachineWait) error {
			if wait.Waiting() && w.stopAhead != nil {
				w.stopAhead()
			}
			generation.MachineWaits = runstate.WithMachineWait(generation.MachineWaits, wait)
			return w.Queue.RecordGeneration(lease, key, *generation)
		},
		interrupted: func() bool { return !stages.startsChecks() },
		looksOnce:   w.checkingAhead,
	}
}

// machineWaits reports a generation one of whose checks waits for the machine.
func machineWaits(generation runstate.MergeQueueGeneration) bool {
	return slices.ContainsFunc(generation.MachineWaits, runstate.MachineWait.Waiting)
}

// stopForMachine is what the worker does about a check the machine failed that
// is not to be waited for now, and always returns an error the caller of a
// stage ends on. A check whose time is spent holds the queue.
func (w MergeQueueWorker) stopForMachine(ctx context.Context, lease *runstate.Lease, key runstate.MergeQueueKey, generation *runstate.MergeQueueGeneration, short machineCouldNotStart) error {
	wait := short.wait
	if wait.GivenUp {
		return mergeQueueMachineGivenUp{reason: short.Error()}
	}
	if w.checkingAhead {
		return mergeQueueWait{reason: short.Error()}
	}
	tell := wait.ToldAt == nil
	if tell {
		told := w.now()
		wait.ToldAt = &told
	}
	// Both records say the development manager was told before the report is
	// filed, so a process that stops between them never files it twice.
	if err := w.holdForMachine(ctx, key, &wait); err != nil {
		return err
	}
	if tell {
		if err := w.machineLedger(lease, key, generation, wait.Commit, nil).record(ctx, wait); err != nil {
			return fmt.Errorf("record that the development manager is told of the machine: %w", err)
		}
		w.reportMachine(w.queueEntry(key, generation.EntryID), fmt.Sprintf("The merge queue for %s has stopped starting candidates: %s. Every entry keeps its place, and the queue goes on by itself once the machine can start programs.", key.TargetBranch, short.Error()))
	}
	return mergeQueueHeldForMachine(wait)
}

func mergeQueueHeldForMachine(wait runstate.MachineWait) error {
	return mergeQueueWait{reason: machineCouldNotStart{wait: wait}.Error() + "; every entry keeps its place, and the queue starts nothing until the machine can start programs"}
}

// holdForMachine holds the queue on wait, or lets it go where wait is nil.
func (w MergeQueueWorker) holdForMachine(ctx context.Context, key runstate.MergeQueueKey, wait *runstate.MachineWait) error {
	waits, err := w.Queue.LongWaits(key)
	if err != nil {
		return fmt.Errorf("read whether the merge queue is held for the machine: %w", err)
	}
	waits.Machine = wait
	if err := w.Queue.RecordLongWaits(ctx, key, waits); err != nil {
		return fmt.Errorf("record whether the merge queue is held for the machine: %w", err)
	}
	return nil
}

// machineStillShort refuses to build or start anything while the queue is held
// for a machine that still has no room, and lets the queue go once it has.
func (w MergeQueueWorker) machineStillShort(ctx context.Context, key runstate.MergeQueueKey) error {
	waits, err := w.Queue.LongWaits(key)
	if err != nil {
		return fmt.Errorf("read whether the merge queue is held for the machine: %w", err)
	}
	if waits.Machine == nil {
		return nil
	}
	if !w.Pipeline.machineHasRoom(ctx) {
		return mergeQueueHeldForMachine(*waits.Machine)
	}
	return w.holdForMachine(ctx, key, nil)
}

// machineGaveUp refuses to start a stage over commit where the machine failed
// a check of it with every rerun used.
func machineGaveUp(generation runstate.MergeQueueGeneration, commit string) error {
	for _, wait := range generation.MachineWaits {
		if wait.Commit == commit && wait.GivenUp {
			return mergeQueueMachineGivenUp{reason: machineCouldNotStart{wait: wait}.Error()}
		}
	}
	return nil
}

// mergeQueueMachineGivenUp is a candidate one of whose checks the machine
// failed with every rerun used. The entry leaves the queue the way one whose
// review could not be read does (MergeQueueVerification.UnreadableReview), with
// a report for the development manager.
type mergeQueueMachineGivenUp struct{ reason string }

func (e mergeQueueMachineGivenUp) Error() string { return e.reason }

// reportMachine files one warning for the development manager, and reports
// nothing where it cannot be kept: the queue's own record says the same.
func (w MergeQueueWorker) reportMachine(entry runstate.MergeQueueEntry, message string) {
	p := w.Pipeline
	if p.Reports == nil {
		return
	}
	collected, err := report.Collect([]report.Entry{{
		Severity: report.SeverityWarning, For: domain.RoleDevelopmentManager, Message: oneline.Fold(message, report.MaxMessageBytes),
	}}, report.Attribution{
		Role: report.HarnessReporter, RunID: entry.RunID, WorkItemID: entry.WorkItemID, Build: p.Build,
		ProductID: p.Config.Product.ID, RepositoryID: string(p.Config.Product.RepositoryID),
	}, w.now())
	if err != nil {
		return
	}
	for _, reported := range collected {
		_ = p.Reports.Append(reported)
	}
}

// queueEntry is the queue's entry by its identifier, or one naming only it
// where the queue cannot be read.
func (w MergeQueueWorker) queueEntry(key runstate.MergeQueueKey, entryID string) runstate.MergeQueueEntry {
	entries, err := w.Queue.Entries(key)
	if err == nil {
		for _, entry := range entries {
			if entry.EntryID == entryID {
				return entry
			}
		}
	}
	return runstate.MergeQueueEntry{EntryID: entryID}
}
