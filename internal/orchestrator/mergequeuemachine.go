package orchestrator

import (
	"context"
	"fmt"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The merge queue's side of a check the machine failed (machineshort.go). The
// waits and reruns are kept on the candidate's generation, and every entry
// keeps its place while they last. Where the time for waiting is spent, the
// development manager is told once and the queue starts no candidate until the
// machine has room again; where the reruns are spent, the entry leaves the
// queue with its change kept and nothing charged to it. Neither hands the
// change back to its developer.

// machineLedger keeps the waits on the generation. A session about to restart
// onto a new build cuts a wait short, and the one that comes back finishes it.
func (w MergeQueueWorker) machineLedger(lease *runstate.Lease, key runstate.MergeQueueKey, generation *runstate.MergeQueueGeneration, commit string, stages *queueCheckStages) machineLedger {
	return machineLedger{
		commit: commit,
		waits:  func() []runstate.MachineWait { return generation.MachineWaits },
		record: func(_ context.Context, wait runstate.MachineWait) error {
			generation.MachineWaits = runstate.WithMachineWait(generation.MachineWaits, wait)
			return w.Queue.RecordGeneration(lease, key, *generation)
		},
		interrupted: func() bool { return !stages.startsChecks() },
	}
}

// stopForMachine is what the worker does about a check whose waits or reruns
// are spent, and always returns an error the caller of a stage ends on.
func (w MergeQueueWorker) stopForMachine(ctx context.Context, lease *runstate.Lease, key runstate.MergeQueueKey, generation *runstate.MergeQueueGeneration, short machineCouldNotStart) error {
	wait := short.wait
	if wait.GivenUp {
		return mergeQueueMachineGivenUp{reason: short.Error()}
	}
	if wait.ToldAt == nil {
		told := w.now()
		wait.ToldAt = &told
		if err := w.machineLedger(lease, key, generation, wait.Commit, nil).record(ctx, wait); err != nil {
			return fmt.Errorf("record that the development manager is told of the machine: %w", err)
		}
		w.reportMachine(w.queueEntry(key, generation.EntryID), fmt.Sprintf("The merge queue for %s has stopped starting candidates: %s. Every entry keeps its place, and the queue goes on by itself once the machine can start programs.", key.TargetBranch, short.Error()))
	}
	return mergeQueueWait{reason: short.Error() + "; every entry keeps its place, and the queue starts nothing until the machine can start programs"}
}

// mergeQueueMachineGivenUp is a candidate one of whose checks the machine
// failed with every rerun used. The entry leaves the queue the way one whose
// review could not be read does (MergeQueueVerification.UnreadableReview), with
// a report for the development manager.
type mergeQueueMachineGivenUp struct{ reason string }

func (e mergeQueueMachineGivenUp) Error() string { return e.reason }

// machineStillShort refuses to start a stage over commit where a check of it
// has every rerun used, and while a wait that is spent stands for one and the
// machine still has no room.
func (w MergeQueueWorker) machineStillShort(ctx context.Context, lease *runstate.Lease, key runstate.MergeQueueKey, generation *runstate.MergeQueueGeneration, commit string) error {
	for _, wait := range generation.MachineWaits {
		if wait.Commit != commit {
			continue
		}
		if wait.GivenUp || wait.Waiting() && wait.WaitSpent() && !w.Pipeline.machineHasRoom(ctx) {
			return w.stopForMachine(ctx, lease, key, generation, machineCouldNotStart{wait: wait})
		}
	}
	return nil
}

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
