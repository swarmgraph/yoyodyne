package orchestrator

// Settling the docket entry of a cancelled run that kept nothing.
//
// A run that ended cancelled while it held its item is on the development
// manager's list only while its branch or its checkout is still there
// (runstate.CancelledHoldingItem). An entry recorded while one was there stays
// open on the docket after both are gone, and the hold the pull reads would let
// the item go while the list still asked her about it. So every build closes
// such an entry itself: there is nothing left of the run to decide about, and
// the item goes back to the ordinary order at its own priority, behind nothing
// and ahead of nothing.

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// settleCancelledLeavingNothing closes every open stopped-run entry whose run
// ended cancelled holding its item and now has neither its branch nor its
// checkout in the repository, and reports how many it closed. An entry with a
// decision standing over it is left to stand.
func (d Docketer) settleCancelledLeavingNothing(recorded []runstate.State, now time.Time) (int, error) {
	entries, err := d.Docket.List()
	if err != nil {
		return 0, fmt.Errorf("read the triage docket to settle cancelled runs that kept nothing: %w", err)
	}
	byID := make(map[string]runstate.State, len(recorded))
	for _, state := range recorded {
		byID[state.RunID] = state
	}
	closed := 0
	var problems []error
	for _, entry := range entries {
		if entry.Class != triage.ClassStoppedRun || (entry.Closed != nil && entry.Closed.Holds(now)) {
			continue
		}
		run, known := byID[strings.TrimSpace(entry.RunID)]
		if !known || run.WorkItemID != entry.WorkItemID || !run.CancelledHoldingItem(true) {
			continue
		}
		found := d.look(run)
		if found.Holds() {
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
			Decision:      triage.NothingKeptDecision,
			Reason:        nothingKeptReason(run, found),
			DecidedBy:     "the harness, looking in the repository",
			ClosedAt:      closedAt,
		})
		if err != nil {
			problems = append(problems, fmt.Errorf("settle the stopped-run entry of run %s, which kept nothing: %w", entry.RunID, err))
			continue
		}
		if took {
			closed++
		}
	}
	return closed, errors.Join(problems...)
}

// nothingKeptReason says in plain words why the entry left the list and what
// becomes of its item.
func nothingKeptReason(run runstate.State, found triage.Found) string {
	left := "it never made a branch or a checkout"
	if found.Recorded() {
		left = found.Describe()
	}
	return oneline.Fold(fmt.Sprintf("run %s was cancelled while it held %s and nothing of it is left (%s), so there is nothing to decide about it; the item is pulled again in its ordinary order",
		run.RunID, run.WorkItemID, left), triage.MaxMessageBytes)
}
