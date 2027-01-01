package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// endedWithAnUnmarkedStop records, through the store, a run that ended with no
// blocker on a stop the development manager's list does not show, so the store
// records it unmarked: timed out with its change kept, or failed after taking
// its item with nothing kept. It returns the docket over the same store and the
// stored run.
func endedWithAnUnmarkedStop(t *testing.T, status runstate.Status) (*storeDocket, runstate.State) {
	t.Helper()
	docket := newStoreDocket(t)
	state := stoppedState()
	state.Blocker, state.CheckFailure, state.ReviewFindingDetails, state.ReviewFindings, state.ReviewSummary = "", nil, nil, 0, ""
	state.Status, state.StopClass, state.Failure = status, runstate.StopProviderBudget, "the developer ran out of time"
	if status == runstate.StatusFailed {
		claimed := state.StartedAt
		state.StopClass, state.Failure, state.WorkItemClaimedAt = runstate.StopHarness, "the developer's process exited", &claimed
		state.Branch, state.WorktreePath, state.BaseCommit = "", "", ""
	}
	recordRuns(docket, state)
	stored, err := docket.Runs().Load(state.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if stop, stopped := stored.CurrentStop(); !stopped || stop.Listed {
		t.Fatalf("stops = %+v, want one unmarked stop the run ended on", stored.Stops)
	}
	return docket, stored
}

// assertStoppedAfresh checks a run given a blocker after it ended: the earlier
// stop keeps its time and stays unmarked, exactly one marked stop dated at the
// write is added, and the run is listed from its record with no line on the
// docket. The listing reads only the runs its lines name and the runs the run
// index names, so a run listed with no line is one the index names for its
// marked stop.
func assertStoppedAfresh(t *testing.T, docket *storeDocket, before runstate.State, at time.Time) runstate.State {
	t.Helper()
	after, err := docket.Runs().Load(before.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(after.Stops) != len(before.Stops)+1 {
		t.Fatalf("stops = %+v, want one stop added to the %d the run had", after.Stops, len(before.Stops))
	}
	earlier, added := after.Stops[len(before.Stops)-1], after.Stops[len(after.Stops)-1]
	if !earlier.StoppedAt.Equal(before.Stops[len(before.Stops)-1].StoppedAt) || earlier.Listed {
		t.Fatalf("earlier stop = %+v, want it kept with its own time and no mark", earlier)
	}
	if !added.StoppedAt.Equal(at) || !added.Listed || after.CompletedAt == nil || !after.CompletedAt.Equal(at) {
		t.Fatalf("added stop = %+v, end time %v; want one marked stop dated %s", added, after.CompletedAt, at)
	}
	if lines, err := docket.Lines(); err != nil || len(lines) != 0 {
		t.Fatalf("lines = %#v, %v; want none written", lines, err)
	}
	listed, err := docket.List()
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	found := false
	for _, entry := range listed {
		if entry.RunID == after.RunID && entry.Class == triage.ClassStoppedRun && entry.Stop != nil && entry.Stop.StoppedAt.Equal(at) {
			found = true
		}
	}
	if !found {
		t.Fatalf("listing = %#v, want the fresh stop listed from the run's record", listed)
	}
	return after
}

// A run that ended on a stop the list does not show, and that the sweep then
// settles with a blocker, records a fresh stop dated at the write, so the store
// marks it; a second settlement adds no stop (docs/designs/stopped-runs-list.md,
// how the list finds a stopped run, point 7).
func TestASweepGivingAnEndedRunABlockerStopsItAfresh(t *testing.T) {
	t.Parallel()

	docket, before := endedWithAnUnmarkedStop(t, runstate.StatusTimedOut)
	at := before.CompletedAt.Add(time.Hour)
	sweep := Reconciler{Store: docket.Runs(), Clock: fixedClock{at: at}}
	blocked := before
	blocked.Blocker = "Yoyodyne stopped this item while reconciling an interrupted run."
	if _, err := sweep.saveTerminalFailure(blocked, "the forge dropped its merge"); err != nil {
		t.Fatalf("saveTerminalFailure() error = %v", err)
	}
	after := assertStoppedAfresh(t, docket, before, at)
	if after.Status != runstate.StatusTimedOut {
		t.Fatalf("status = %s, want the status the run recorded kept", after.Status)
	}

	again := Reconciler{Store: docket.Runs(), Clock: fixedClock{at: at.Add(time.Hour)}}
	if _, err := again.saveTerminalFailure(after, "the forge dropped its merge"); err != nil {
		t.Fatalf("second saveTerminalFailure() error = %v", err)
	}
	if settled, err := docket.Runs().Load(before.RunID); err != nil || len(settled.Stops) != len(after.Stops) || !settled.CompletedAt.Equal(at) {
		t.Fatalf("after a second settlement stops = %+v, %v; want no stop added", settled.Stops, err)
	}
}

// A run that had already ended failed, handed back by the merge queue, keeps
// the status it recorded and gains a fresh marked stop dated at the hand-back;
// handing the same candidate back again adds no stop.
func TestAMergeQueueHandbackOfAnEndedRunStopsItAfresh(t *testing.T) {
	t.Parallel()

	docket, before := endedWithAnUnmarkedStop(t, runstate.StatusFailed)
	at := before.CompletedAt.Add(time.Hour)
	tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: before.WorkItemID, Title: "Task", Status: "in_progress"}}
	handback := MergeQueueRunHandback{Store: docket.Runs(), Tracker: tracker, Now: func() time.Time { return at }}
	entry := runstate.MergeQueueEntry{RunID: before.RunID, WorkItemID: before.WorkItemID, TargetBranch: "main", ProductID: before.ProductID}
	returned := runstate.MergeQueueHandback{Reason: "the queue's checks failed on the candidate", Branch: before.Branch}
	if _, err := handback.HandBack(context.Background(), entry, returned); err != nil {
		t.Fatalf("HandBack() error = %v", err)
	}
	after := assertStoppedAfresh(t, docket, before, at)
	if after.Status != runstate.StatusFailed || after.Blocker == "" {
		t.Fatalf("run = status %s, blocker %q; want it failed as it recorded, with the blocker", after.Status, after.Blocker)
	}

	handback.Now = func() time.Time { return at.Add(time.Hour) }
	if _, err := handback.HandBack(context.Background(), entry, returned); err != nil {
		t.Fatalf("second HandBack() error = %v", err)
	}
	if settled, err := docket.Runs().Load(before.RunID); err != nil || len(settled.Stops) != len(after.Stops) || !settled.CompletedAt.Equal(at) {
		t.Fatalf("after a second hand-back stops = %+v, %v; want no stop added", settled.Stops, err)
	}
}
