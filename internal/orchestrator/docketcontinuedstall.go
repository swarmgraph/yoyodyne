package orchestrator

// Settling the stop a run's record kept after the harness continued its stall.
//
// Builds before continuedAfterStall cleared the stop reason left it on a run
// the harness continued after its AI session went silent or ran out of its
// total budget. A run that then finished approved or landed was recorded as
// stopped once more, at the moment it finished, under the stall's reason
// (runstate.State.StopLeftByStallContinuation). The stall itself has a line on
// the development manager's list, closed by the continuation, and the list
// shows every later stop of a run with a line, so that last stop is listed open
// and invites a repair or re-run of a run that succeeded.
//
// Every build closes such an entry itself, as answered by the continuation that
// was already recorded, and says so on the decision log. Records written since
// the reason has been cleared never carry such a stop, so this finds only the
// ones written before; an entry closed once is passed over afterwards, so a
// second build changes nothing. A run whose latest stop is genuine, a second
// stall included, is left exactly as it is.

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// settleStopsLeftByStallContinuation closes every open stopped-run entry about
// a stop the run's record kept only because the harness's continuation of an
// earlier stall left the stop reason on it, and reports how many it closed. A
// decision standing over the entry is left to stand.
func (d Docketer) settleStopsLeftByStallContinuation(recorded []runstate.State, now time.Time) (int, error) {
	entries, err := d.Docket.List()
	if err != nil {
		return 0, fmt.Errorf("read the triage docket to settle stops left by a stall the harness continued: %w", err)
	}
	byID := make(map[string]runstate.State, len(recorded))
	for _, state := range recorded {
		byID[state.RunID] = state
	}
	closed := 0
	var problems []error
	for _, entry := range entries {
		if entry.Class != triage.ClassStoppedRun || entry.Stop == nil || (entry.Closed != nil && entry.Closed.Holds(now)) {
			continue
		}
		run, known := byID[strings.TrimSpace(entry.RunID)]
		if !known || run.WorkItemID != entry.WorkItemID {
			continue
		}
		stop, continuation, left := run.StopLeftByStallContinuation()
		if !left || !stop.StoppedAt.Equal(entry.Stop.StoppedAt) {
			continue
		}
		closedAt := now.UTC()
		if closedAt.Before(entry.RecordedAt) {
			closedAt = entry.RecordedAt
		}
		took, err := d.Docket.Close(triage.Closure{
			SchemaVersion: triage.ClosureSchemaVersion,
			Key:           entry.Key,
			ProductID:     entry.ProductID,
			RunID:         entry.RunID,
			WorkItemID:    entry.WorkItemID,
			Decision:      triage.ContinuedStallDecision,
			Reason:        stopLeftByStallContinuationReason(run, stop, continuation),
			DecidedBy:     "the harness, reading the run records",
			ClosedAt:      closedAt,
		})
		if err != nil {
			problems = append(problems, fmt.Errorf("settle the stop run %s kept after the harness continued its stall: %w", entry.RunID, err))
			continue
		}
		if took {
			closed++
		}
	}
	return closed, errors.Join(problems...)
}

// stopLeftByStallContinuationReason says in plain words why the entry left the
// list: the stop is the run's own success, recorded under the reason of the
// stall the harness had already continued.
func stopLeftByStallContinuationReason(run runstate.State, stop runstate.RunStop, continuation runstate.RepairContinuation) string {
	finished := "with a change the reviewer approved"
	if run.Integration != nil {
		finished = "with its change landed on " + run.Integration.TargetBranch
	}
	return singleLine(fmt.Sprintf(
		"run %s did not stop at %s: the harness continued it at %s after its AI session went silent or ran out of time, and it then finished %s. An older build of the harness left the stall's reason, %s, on the continued run, so its finish was recorded as one more stop. That continuation already answered this stop, and nothing is left to decide",
		run.RunID, stop.StoppedAt.UTC().Format(time.RFC3339), continuation.ContinuedAt.UTC().Format(time.RFC3339), finished, stop.Reason), triage.MaxMessageBytes)
}
