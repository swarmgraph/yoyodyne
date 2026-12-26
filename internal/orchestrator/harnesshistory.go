package orchestrator

import (
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// holdOnForeignHistory ends a run whose checkout HEAD is the commit the harness
// recorded but whose history the harness does not recognise as its own
// (gitworktree.ErrNotHarnessHistory), wherever in the run the check refused it.
//
// The refusal is about the harness's record of the branch rather than about
// the change: a developer's own commit moves HEAD and is refused as a moved
// HEAD instead, so nothing the developer can do in a repair clears this. Going
// on would hand a reviewer, and then the target branch, history nobody
// recorded, so the run stops; and because it is the harness's own step failing
// around the work, the stop charges nothing (stopped-runs-design, section 4,
// step 1). That is said three ways: the stop is classed as the harness's, which
// the store records as not charged; the repair the development manager granted
// and this round was carried out under is given back, so the item's record
// reads as not having used it; and the blocker the development manager is
// shown says both in plain words, with what has to be looked at.
func (a *activeRun) holdOnForeignHistory(cause error) (Outcome, error) {
	returned := a.state.ReturnGrantedRound()
	if a.claimed {
		if err := a.block(renderForeignHistoryNotes(a.outcome, a.state, cause, returned)); err != nil {
			cause = withFailedRecord(cause, fmt.Errorf("record the harness's refusal of its own recorded commit as a blocker: %w", err))
		}
	}
	return a.fail(stoppedBy(runstate.StopHarness, cause), runstate.StatusFailed)
}

// renderForeignHistoryNotes describes a run held because the harness refused
// the history of the commit it recorded for the run's branch.
func renderForeignHistoryNotes(outcome Outcome, state runstate.State, cause error, grantReturned bool) string {
	spent := "No repair attempt or review round is counted against the item for it."
	if grantReturned {
		spent = "No repair attempt or review round is counted against the item for it, and the repair the development manager granted is given back, so it can be carried out again."
	}
	lines := []string{
		"Yoyodyne held this item for the development manager: the harness refused the commit it had itself recorded for this run's branch, because its history is not the harness's own (" + singleLine(stepCauseOf(cause).Error(), runstate.MaxEnvironmentalDetailBytes) + ").",
		"This is a fault in the harness's record of the branch, not in the developer's work, so the change was not checked or reviewed. " + spent,
		"Run: " + outcome.RunID,
		"Branch: " + outcome.Branch,
		"Worktree: " + outcome.WorktreePath,
	}
	if state.BaseCommit != "" && state.HarnessCommit != "" {
		lines = append(lines, fmt.Sprintf("The branch and worktree are preserved. `git log --format='%%h %%ae %%ce %%s' %s..%s` lists the commits the check read; one of them was not made by the harness, and somebody has to say what became of it before the work goes on, by a re-run or a repair.", shortCommit(state.BaseCommit), shortCommit(state.HarnessCommit)))
	} else {
		lines = append(lines, "The branch and worktree are preserved; somebody has to look at the branch's history before the work goes on, by a re-run or a repair.")
	}
	return strings.Join(lines, "\n")
}
