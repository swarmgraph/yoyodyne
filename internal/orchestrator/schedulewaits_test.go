package orchestrator

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// showingTracker is the schedule harness's tracker with a show, which a pull
// asks whether the work a wait names has closed.
type showingTracker struct {
	*scheduleHarness
	shown map[string]beads.WorkItem
}

func (s showingTracker) Show(_ context.Context, id string) (beads.WorkItem, error) {
	item, found := s.shown[id]
	if !found {
		return beads.WorkItem{}, errors.New("no work item " + id)
	}
	return item, nil
}

// A stopped item under a decision to wait is passed over as waiting on what the
// decision names, never as awaiting a decision, and one whose wait can never
// end because it is on the item's own parent is passed over as the decision
// still owed.
func TestAPollSaysWhatAStoppedItemUnderAWaitIsHeldFor(t *testing.T) {
	t.Parallel()

	stopped := time.Date(2026, 10, 31, 9, 0, 0, 0, time.UTC)
	until := time.Now().AddDate(1, 0, 0)
	items := []beads.WorkItem{
		{ID: "yoyodyne-onwork", Title: "Waits on another item", Status: "blocked", Priority: 1},
		{ID: "yoyodyne-ontime", Title: "Waits until a time", Status: "blocked", Priority: 1},
		{ID: "yoyodyne-approved", Title: "Approved, stopped before landing, waits on another item", Status: "blocked", Priority: 1},
		{ID: "yoyodyne-epic.1", Title: "Waits on its parent", Status: "blocked", Priority: 1, Parent: "yoyodyne-epic"},
	}
	shown := map[string]beads.WorkItem{
		"yoyodyne-slotfix": {ID: "yoyodyne-slotfix", Status: "in_progress"},
		"yoyodyne-epic":    {ID: "yoyodyne-epic", Status: "open"},
	}
	for _, item := range items {
		shown[item.ID] = item
	}
	onTime := stoppedRunOf("run-bbbb2222", "yoyodyne-ontime", stopped)
	onTime.Stops = []runstate.RunStop{{Attempt: 1, StoppedAt: stopped}}
	onTime.StopDecisions = []runstate.RecordedStopDecision{{
		ID: "decision-1", Stop: runstate.StopBinding{Attempt: 1, StoppedAt: stopped}, Decision: runstate.TriageDecisionWait,
		Reason: "the machine is busy", DecidedBy: "development-manager", Conversation: "chat-dm", Turn: 1,
		DecidedAt: stopped.Add(time.Hour), RevisitAfter: until,
	}}
	waitOn := func(runID, waitsOn string) runstate.TriageCounters {
		return runstate.TriageCounters{Decisions: []runstate.TriageDecision{
			{Decision: runstate.TriageDecisionWait, RunID: runID, DecidedAt: stopped.Add(time.Hour), WaitsOn: waitsOn},
		}}
	}

	approved := stoppedRunOf("run-dddd4444", "yoyodyne-approved", stopped)
	approved.ReviewDecision, approved.ReviewSessionID, approved.Phase = runstate.ReviewApprove, "review", runstate.PhaseIntegrating
	approved.IntegrationStop = &runstate.IntegrationStop{Cause: runstate.CauseTransportFailure, Phase: runstate.PhaseIntegrating, RecordedAt: stopped}

	harness := newScheduleHarness(items...)
	harness.stoppages = heldStoppages{runs: []runstate.State{
		stoppedRunOf("run-aaaa1111", "yoyodyne-onwork", stopped), onTime, approved,
		stoppedRunOf("run-cccc3333", "yoyodyne-epic.1", stopped),
	}}
	harness.decisions = decidedItems{
		"yoyodyne-onwork":   waitOn("run-aaaa1111", "yoyodyne-slotfix"),
		"yoyodyne-approved": waitOn("run-dddd4444", "yoyodyne-slotfix"),
		"yoyodyne-epic.1":   waitOn("run-cccc3333", "yoyodyne-epic"),
	}
	harness.onSleep = func(*scheduleHarness, int) bool { return false }
	open := func(ctx context.Context) (Pull, error) {
		pull, err := harness.open(ctx)
		pull.Tracker = showingTracker{scheduleHarness: harness, shown: shown}
		return pull, err
	}
	sessions := &recordedSessions{}
	schedule, err := Scheduler{Open: open, Watching: true, Sleep: harness.sleep, Sessions: sessions}.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}

	idle, recorded := sessions.entered(runstate.WatchIdle)
	if !recorded {
		t.Fatal("no idle transition was recorded, so nothing said what the poll found")
	}
	classes := map[string]runstate.PassedOverClass{}
	for _, group := range idle.passedOver.Groups {
		for _, id := range group.Items {
			classes[id] = group.Class
		}
	}
	if want := map[string]runstate.PassedOverClass{
		"yoyodyne-onwork":   runstate.PassedOverAwaitingWork,
		"yoyodyne-approved": runstate.PassedOverAwaitingWork,
		"yoyodyne-ontime":   runstate.PassedOverAwaitingTime,
		"yoyodyne-epic.1":   runstate.PassedOverAwaitingDecision,
	}; !reflect.DeepEqual(classes, want) {
		t.Fatalf("passed over as %v, want %v", classes, want)
	}

	reasons := map[string]string{}
	for _, passed := range schedule.Deferred {
		reasons[passed.WorkItemID] = passed.Reason
	}
	const undecided = "held for a decision nobody has made"
	for id, want := range map[string]string{
		"yoyodyne-onwork":   "decision to wait on yoyodyne-slotfix",
		"yoyodyne-approved": "decision to wait on yoyodyne-slotfix",
		"yoyodyne-ontime":   "decision to wait until " + localStamp(until),
	} {
		if reason := reasons[id]; !strings.Contains(reason, want) || strings.Contains(reason, undecided) {
			t.Errorf("%s was passed over because %q, want it to say %q", id, reason, want)
		}
	}
	if reason := reasons["yoyodyne-epic.1"]; !strings.Contains(reason, undecided) {
		t.Errorf("the wait on the parent was passed over because %q, want the decision still owed", reason)
	}
}
