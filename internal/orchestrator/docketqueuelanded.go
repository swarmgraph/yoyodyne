package orchestrator

// Settling the publication entry of a run whose change the merge queue landed.
//
// A run admitted to the harness's merge queue ends succeeded with its own pull
// request open: the queue, not that request, is how the change reaches the
// target. The docket can list that request as an unfinished publication — on
// its age while the change waits its turn, or at once once the queue has
// recorded the landing on the run, because a promoted run whose request was
// never asked to merge reads as a merge nobody made (runstate's
// PublicationUnasked). Nothing the queue does on landing closes that entry:
// SettlePublication is called only by the sweeps that finish a publication
// through the run's own request, and settleSupersededRuns leaves a run that
// integrated itself alone. So the entry stood after the change was on the
// target, and a timed wait was the only thing that took it off the development
// manager's list, which brought it back every time the wait ran out.
//
// This closes those entries from the run's record, as every other settlement
// the docket makes itself is closed, and stuckPublication stops listing such a
// run in the first place. See docs/history/diagnoses/yoyodyne-ifd-429-287-landed-entries-came-back.md.

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// landedByMergeQueue reports a run whose approved change the harness's merge
// queue landed. The queue writes a landing onto the run only once it is
// confirmed on the target (MergeQueueRunCompletion.RecordRun, and RecordOutside
// for a change merged outside the queue), and writes it settled rather than
// through a pull request, so an integration on an admitted run that is not
// waiting on the forge is that landing. A run whose publication the harness
// recorded as unfinished is left out: that account is the docket's to show.
func landedByMergeQueue(state runstate.State) bool {
	return state.MergeQueue != nil && state.Integration != nil && !state.Integration.ThroughPullRequest &&
		strings.TrimSpace(state.PublishFailure) == "" && state.MergeDisagreement == nil
}

// settleQueueLandedPublications closes every publication entry about a run the
// merge queue landed, and reports how many it closed. A decision still standing
// over an entry is left to stand, except a wait, which gives way to it
// (triage.Closure.Supersedes reads the settled word as the harness taking the
// work on).
func (d Docketer) settleQueueLandedPublications(recorded []runstate.State, now time.Time) (int, error) {
	entries, err := d.Docket.List()
	if err != nil {
		return 0, fmt.Errorf("read the triage docket to settle publications the merge queue landed: %w", err)
	}
	byID := make(map[string]runstate.State, len(recorded))
	for _, state := range recorded {
		byID[state.RunID] = state
	}
	closed := 0
	var problems []error
	for _, entry := range entries {
		if entry.Class != triage.ClassPublication {
			continue
		}
		if entry.Closed != nil && entry.Closed.Holds(now) && !waitingClosure(*entry.Closed) {
			continue
		}
		state, known := byID[strings.TrimSpace(entry.RunID)]
		if !known || state.WorkItemID != entry.WorkItemID || !landedByMergeQueue(state) {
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
			Decision:      settledPublicationDecision,
			Reason:        queueLandedReason(state),
			DecidedBy:     "the harness, reading the run's record of the merge queue's landing",
			ClosedAt:      closedAt,
		})
		if err != nil {
			problems = append(problems, fmt.Errorf("settle the publication entry of run %s, whose change the merge queue landed: %w", entry.RunID, err))
			continue
		}
		if took {
			closed++
		}
	}
	return closed, errors.Join(problems...)
}

// queueLandedReason says in plain words that the change is on the target and
// what landed it, so the closure reads as the landing it records.
func queueLandedReason(state runstate.State) string {
	request := "its own pull request"
	if published := state.PullRequest; published != nil && published.Number > 0 {
		request = fmt.Sprintf("its own pull request #%d", published.Number)
	}
	return fmt.Sprintf("the merge queue landed the change of run %s on %s at commit %s (queue entry %s), so %s is not how the change reaches the target and nothing about this publication is left to decide",
		state.RunID, state.Integration.TargetBranch, state.Integration.TargetCommit, state.MergeQueue.EntryID, request)
}
