package readmodel

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backlog"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// latestRuns answers each item's most recent run from a map, as the run index
// does.
type latestRuns struct {
	fakeRuns
	latest map[string]runstate.State
}

func (l latestRuns) Latest(workItemID string) (runstate.State, error) {
	if run, ok := l.latest[workItemID]; ok {
		return run, nil
	}
	return runstate.State{}, fmt.Errorf("%w: %s", runstate.ErrNoRecordedRun, workItemID)
}

// A claimed item whose last run ended cancelled, with nothing running it now,
// is named on the status in plain words with that run's ending; so is one a
// person claimed by hand. A claimed item a run in flight carries, and one
// whose last run handed its change to the merge queue, are not.
func TestStatusNamesAClaimedItemWithNoRunWorkingOnIt(t *testing.T) {
	t.Parallel()

	ended := moment.Add(-2 * time.Hour)
	cancelled := runstate.State{RunID: "run-cancelled", WorkItemID: "yoyodyne-left", Status: runstate.StatusCancelled,
		StartedAt: ended.Add(-time.Hour), UpdatedAt: ended, CompletedAt: &ended, Failure: "stopped by the caller"}
	inFlight := runstate.State{RunID: "run-going", WorkItemID: "yoyodyne-going", Status: runstate.StatusRunning,
		Phase: runstate.PhaseDeveloping, StartedAt: moment.Add(-time.Minute), UpdatedAt: moment}
	queued := runstate.State{RunID: "run-queued", WorkItemID: "yoyodyne-queued", Status: runstate.StatusSucceeded,
		StartedAt: ended.Add(-time.Hour), UpdatedAt: ended, CompletedAt: &ended,
		MergeQueue: &runstate.MergeQueueAdmissionRecord{}}

	sources := quietSources()
	sources.Runs = latestRuns{
		fakeRuns: fakeRuns{incomplete: []runstate.State{inFlight}, prices: map[string]runstate.ItemPrice{}},
		latest:   map[string]runstate.State{cancelled.WorkItemID: cancelled, inFlight.WorkItemID: inFlight, queued.WorkItemID: queued},
	}
	sources.Tracker = statusTracker{fakeTracker{byStatus: map[string][]beads.WorkItem{
		backlog.StatusClaimed: {
			{ID: "yoyodyne-left", Title: "Left claimed"},
			{ID: "yoyodyne-going", Title: "Being worked"},
			{ID: "yoyodyne-queued", Title: "In the merge queue"},
			{ID: "yoyodyne-hand", Title: "Taken by hand", Assignee: "someone"},
		},
	}}}
	standing := ReadStanding(context.Background(), sources)

	named := map[string]ClaimedNoRun{}
	for _, item := range standing.ClaimedNoRun {
		named[item.WorkItemID] = item
	}
	if len(named) != 2 || standing.ClaimedNoRunProblem != "" {
		t.Fatalf("claimed with no run = %+v (problem %q), want the cancelled run's item and the hand-claimed one", standing.ClaimedNoRun, standing.ClaimedNoRunProblem)
	}
	left := named["yoyodyne-left"]
	if left.RunID != "run-cancelled" || !strings.Contains(left.Says, "no run is working on it") || !strings.Contains(left.Says, "ended cancelled") {
		t.Fatalf("the cancelled run's item reads %+v, want it named with its last run's ending", left)
	}
	if hand := named["yoyodyne-hand"]; !strings.Contains(hand.Says, "under the name someone") || !strings.Contains(hand.Says, "no run of it") || hand.Owner.Owner != ownership.MoverNobody {
		t.Fatalf("the hand-claimed item reads %+v, want whose name the mark is under, and nobody owing a move", hand)
	}
	if left.Owner.Owner != ownership.MoverDevelopmentManager {
		t.Fatalf("the claim is owned by %q, want the development manager, who decides a claim with no run working on it", left.Owner.Owner)
	}
	rendered := standing.Render()
	if !strings.Contains(rendered, "the development manager's to decide what becomes of the stopped run") {
		t.Fatalf("the status does not say who moves the claim:\n%s", rendered)
	}
	if !strings.Contains(rendered, "Claimed, with no run working on it (1 item):") || !strings.Contains(rendered, "Marked in progress, with no run on record (1 item):") || !strings.Contains(rendered, "yoyodyne-left") {
		t.Fatalf("the status does not name the claimed items with no run:\n%s", rendered)
	}
}
