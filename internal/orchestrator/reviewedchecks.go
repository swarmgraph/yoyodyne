package orchestrator

import (
	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// recordChecks is each check of a stage that passed as it ended, for the
// evidence the stage writes (runstate.ChecksPassed.Ran). The record keeps how
// each ended and when, and the closing lines of each stream it printed, where a
// check says what it ran and how that ended; the whole of what it printed stays
// in the run's event log.
func recordChecks(results []checks.Result) []runstate.RecordedCheck {
	if len(results) == 0 {
		return nil
	}
	recorded := make([]runstate.RecordedCheck, 0, len(results))
	for _, result := range results {
		recorded = append(recorded, runstate.RecordedCheck{
			Command:    result.Command,
			Status:     result.Process.Status,
			ExitCode:   result.Process.ExitCode,
			StartedAt:  result.Process.StartedAt.UTC(),
			FinishedAt: result.Process.FinishedAt.UTC(),
			Stdout:     keptTail(result.Process.Stdout, runstate.MaxRecordedCheckOutputBytes),
			Stderr:     keptTail(result.Process.Stderr, runstate.MaxRecordedCheckOutputBytes),
		})
	}
	return recorded
}

// reviewedRecordedChecks is what the reviewer is shown of the checks when this
// process ran none of them: the run's record of the checks that passed over
// exactly the change under review. A run that waited for the forge's checks
// gave its slot back and comes to review in a later process, and so does one
// picked back up after a restart; the checks ran before review all the same,
// and a reviewer told that none had run would judge a done-condition only a
// check can prove on the code alone.
//
// It is nil where this process ran the checks, whose results the reviewer is
// shown whole with their output, and where the record holds no passing checks
// for this attempt and commit. Evidence for another attempt or commit is about
// a change the run has moved past, so the reviewer is then told plainly that no
// check ran.
func (a *activeRun) reviewedRecordedChecks() *runstate.ChecksPassed {
	if len(a.outcome.Checks) > 0 {
		return nil
	}
	passed := a.state.ChecksPassed
	if passed == nil || passed.Attempt != a.state.RepairAttempts || passed.Commit != a.state.HarnessCommit {
		return nil
	}
	recorded := *passed
	return &recorded
}
