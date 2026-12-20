package orchestrator

import (
	"context"
	"errors"
	"fmt"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The maintenance sweep's retry of a re-run's retirement that never reached the
// stopped run's own record.
//
// When a re-run's fresh run lands, the re-run removes the branch and checkout
// the stopped run kept and writes that removal onto the stopped run's record
// (Rerunner.recordRemoval). A write refused there leaves the artifacts gone and
// the record still naming them, and nothing else would correct it: the record
// carries no artifacts_retired_by, so the development manager's standing re-run
// decision keeps the checkout and branch sweeps away from the run
// (recoveryNeedsArtifacts). So every pass reads the re-run records, finds each
// stopped run whose record still names something its re-run retired, looks in
// the repository, and writes onto the record what is really gone, naming the
// fresh run as the re-run would have.
//
// A write that still fails is reported as the checkout or branch sweep reports
// a removal it could not record, through the same lists. That puts it on the
// run's settlement finding and in the count of failing cleanups, which hands it
// to the development manager after three passes failing the same way, where
// her retry-cleanup or stop-cleanup decides it (maintenancetasks.go). Nobody is
// asked to edit stored state.

// rerunRecords is the store that also holds the re-run records. The run store
// the harness wires is one; a sweep built over a store that holds none retries
// nothing.
type rerunRecords interface {
	Reruns() *runstate.RerunStore
}

// rerunRetirementRetries is what one pass of the retry did, as entries of the
// sweep's own checkout and branch lists.
type rerunRetirementRetries struct {
	Worktrees []WorktreeSweep
	Branches  []BranchSweep
}

// retryRerunRetirements writes onto each stopped run the retirement its re-run
// could not, and reports every run it wrote or failed to write. A re-run record
// that cannot be read is an error, and nothing is retried on that pass.
func (r Reconciler) retryRerunRetirements(ctx context.Context, recorded []runstate.State) (rerunRetirementRetries, error) {
	var retries rerunRetirementRetries
	source, ok := r.Store.(rerunRecords)
	if !ok {
		return retries, nil
	}
	reruns, err := source.Reruns().List()
	if err != nil {
		return retries, fmt.Errorf("read the re-runs to finish recording their retirements: %w", err)
	}
	byID := make(map[string]runstate.State, len(recorded))
	for _, state := range recorded {
		byID[state.RunID] = state
	}
	for _, rerun := range reruns {
		stopped, known := byID[rerun.PriorRunID]
		if !known {
			continue
		}
		worktree, branch := unrecordedRerunRetirement(stopped, rerun)
		if !worktree && !branch {
			continue
		}
		step := rerunRetirementStep(worktree)
		if r.putOff(stopped.RunID, step) != "" {
			continue
		}
		problem, swept := r.retryRerunRetirement(ctx, stopped.RunID, rerun, step)
		if !swept {
			continue
		}
		if worktree {
			retries.Worktrees = append(retries.Worktrees, WorktreeSweep{
				RunID: stopped.RunID, WorkItemID: stopped.WorkItemID, Path: stopped.WorktreePath, RecordProblem: problem,
			})
			continue
		}
		retries.Branches = append(retries.Branches, BranchSweep{
			RunID: stopped.RunID, WorkItemID: stopped.WorkItemID, Branch: stopped.Branch, TargetBranch: stopped.TargetBranch, RecordProblem: problem,
		})
	}
	return retries, nil
}

// unrecordedRerunRetirement reports which of the stopped run's checkout and
// branch its re-run retired while its record still names them.
//
// Only a re-run whose retirement was attempted counts, and the record of the
// re-run is what says one was: "retired" is a retirement that removed
// everything, and "kept" with a reason is one that removed part or none of it
// and names what survived. A re-run whose fresh run has not landed is "kept"
// with no reason, because nothing was attempted, and "gone" is artifacts that
// were already gone before the re-run reached them, which it never retired.
func unrecordedRerunRetirement(stopped runstate.State, rerun runstate.Rerun) (worktree, branch bool) {
	if !rerun.Spent() || rerun.RunID == "" || rerun.RunID == stopped.RunID {
		return false, false
	}
	preserved := rerun.Preserved
	attempted := preserved.Disposition == runstate.PreservedRetired ||
		(preserved.Disposition == runstate.PreservedKept && preserved.Problem != "")
	if !attempted || stopped.Retirement != nil || stopped.Outstanding() {
		return false, false
	}
	if stopped.ArtifactsRetiredBy != "" && stopped.ArtifactsRetiredBy != rerun.RunID {
		return false, false
	}
	survived := func(named string) bool {
		return preserved.Disposition == runstate.PreservedKept && named != ""
	}
	worktree = stopped.WorktreePath != "" && !stopped.WorktreeRemoved && !survived(preserved.WorktreePath)
	branch = stopped.Branch != "" && !stopped.BranchRemoved && !survived(preserved.Branch)
	return worktree, branch
}

// retryRerunRetirement writes onto one stopped run what its re-run removed,
// under the run's own lease, and reports what stopped it and whether the sweep
// has anything to report.
//
// The record is read again under the lease and the repository is asked again,
// so only what is really gone is written: a checkout or branch the re-run's
// record says it removed and that is still there is left to the checkout and
// branch sweeps, which judge it by their own rules.
//
// The retry is counted under step, the cleanup its caller reports it as.
func (r Reconciler) retryRerunRetirement(ctx context.Context, runID string, rerun runstate.Rerun, step runstate.ReconcileStep) (string, bool) {
	state, lease, err := r.Store.AdoptRun(ctx, runID)
	switch {
	case errors.Is(err, runstate.ErrRunHeld):
		// A live process owns the run, so it is that process's to write.
		return "", false
	case err != nil:
		return r.notedRerunRetirementProblem(runID, rerun.WorkItemID, step, fmt.Sprintf(
			"run %s's re-run, run %s, retired what it left behind, and its own record could not be taken to say so: %v",
			runID, rerun.RunID, err)), true
	}
	defer lease.Release()
	worktree, branch := unrecordedRerunRetirement(state, rerun)
	if !worktree && !branch {
		return "", false
	}
	r, err = r.forRepository(state)
	if err != nil {
		return r.notedRerunRetirementProblem(runID, rerun.WorkItemID, step, err.Error()), true
	}
	observed, err := r.Worktrees.Observe(ctx, worktreeOf(state))
	if err != nil {
		return r.notedRerunRetirementProblem(runID, rerun.WorkItemID, step, fmt.Sprintf(
			"run %s's re-run, run %s, retired what it left behind, and the repository could not be read to confirm it before its record is told: %v",
			runID, rerun.RunID, err)), true
	}
	worktreeGone := worktree && !observed.WorktreePresent && !observed.WorktreeRegistered
	branchGone := branch && !observed.BranchExists
	if !worktreeGone && !branchGone {
		return "", false
	}
	written, err := r.Store.Update(ctx, runID, runstate.RerunRetirementRecorded{
		RetiredBy: rerun.RunID, WorktreeRemoved: worktreeGone, BranchRemoved: branchGone, At: r.clock().Now(),
	})
	if err != nil {
		return r.notedRerunRetirementProblem(runID, rerun.WorkItemID, step, fmt.Sprintf(
			"run %s's re-run, run %s, retired what it left behind, and its own record still could not be told so, so anything reading that run will name artifacts that are gone; the harness tries again on its next maintenance pass: %v",
			runID, rerun.RunID, err)), true
	}
	// The scratch directory goes with the checkout, as it does wherever a run's
	// checkout is recorded removed: nothing can continue the run without one.
	scratchProblem := ""
	if worktreeGone {
		if err := removeRunScratch(r.StateRoot, runID); err != nil {
			scratchProblem = fmt.Sprintf("the scratch directory of run %s was not removed: %v", runID, err)
		}
	}
	r.noteTry(runID, written.WorkItemID, step, scratchProblem)
	return scratchProblem, scratchProblem != "" || hasReconcileFinding(written, step)
}

// notedRerunRetirementProblem counts a failed retry toward the hand-off and
// returns it. The settlement finding that would count it too is written onto
// the same record this could not write, so the count is noted here as well.
func (r Reconciler) notedRerunRetirementProblem(runID, workItemID string, step runstate.ReconcileStep, problem string) string {
	r.noteTry(runID, workItemID, step, problem)
	return problem
}

// rerunRetirementStep is the cleanup a retry is counted under: the checkout's
// where the checkout is among what is unrecorded, and the branch's otherwise,
// matching the list the retry reports it in.
func rerunRetirementStep(worktree bool) runstate.ReconcileStep {
	if worktree {
		return runstate.ReconcileWorktree
	}
	return runstate.ReconcileBranch
}
