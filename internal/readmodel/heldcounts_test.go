package readmodel

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backlog"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// heldEverywayIDs names one held item for each way a held item can stand in
// the tracker, so a reader that drops any one of them is caught.
var heldEverywayIDs = []string{"ex-open", "ex-blocked", "ex-progress", "ex-assigned", "ex-deferred", "ex-parked", "ex-design"}

// heldEveryway is a tracker holding one item for each way a held item can
// stand — open, blocked, in progress, in progress and assigned to a person,
// deferred, parked, and labelled needs-design — and a stopped run holding
// each, with its change still on its branch.
func heldEveryway() Sources {
	created := moment.Add(-72 * time.Hour)
	item := func(id, status string) beads.WorkItem {
		return beads.WorkItem{ID: id, Title: "Held " + id, Status: status, Priority: 1, CreatedAt: created}
	}
	assigned := item("ex-assigned", "in_progress")
	assigned.Assignee = "mason"
	parked := item("ex-parked", "blocked")
	parked.Parking = "the design is being reworked"
	design := item("ex-design", "open")
	design.Labels = []string{domain.NeedsDesignLabel}

	sources := quietSources()
	sources.Tracker = statusTracker{fakeTracker{byStatus: map[string][]beads.WorkItem{
		"open":        {item("ex-open", "open"), design},
		"blocked":     {item("ex-blocked", "blocked"), parked},
		"in_progress": {item("ex-progress", "in_progress"), assigned},
		"deferred":    {item("ex-deferred", "deferred")},
	}}}
	var runs []runstate.State
	for index, id := range heldEverywayIDs {
		runs = append(runs, heldRun("run-"+id, id, moment.Add(-time.Duration(index+1)*time.Hour)))
	}
	sources.Stoppages = fakeStoppages{runs: runs}
	sources.Decisions = recordedDecisions{}
	return sources
}

// Every held item is counted in the head of the not-startable line and on the
// waiting-on-a-person list, whatever its tracker status or assignee and
// whether or not it is also parked or labelled needs-design, and each is
// counted once: the counts are taken over the same list of held items the
// health check reads (NotStartable's held entries and AlsoHeld).
func TestEveryHeldItemIsCountedOnceWhateverItsTrackerStatus(t *testing.T) {
	t.Parallel()

	standing := ReadStanding(context.Background(), heldEveryway())
	if standing.NotStartableProblem != "" {
		t.Fatalf("the not-startable work could not be read: %s", standing.NotStartableProblem)
	}

	// The list the health check reads: each held item on it once.
	listed := map[string]int{}
	for _, refused := range standing.NotStartable {
		if refused.Kind == backlog.HeldForAPerson {
			listed[refused.WorkItemID]++
		}
	}
	for _, refused := range standing.AlsoHeld {
		listed[refused.WorkItemID]++
	}
	for _, id := range heldEverywayIDs {
		if listed[id] != 1 {
			t.Errorf("%s is on the list of held items %d times, want once; NotStartable %+v, AlsoHeld %+v", id, listed[id], standing.NotStartable, standing.AlsoHeld)
		}
	}

	// The held counts in the head of the not-startable line.
	total := standing.AwaitingDecision + standing.AwaitingCarryOut + standing.AwaitingWork + standing.AwaitingNamedEpics
	if standing.AwaitingDecision != len(heldEverywayIDs) || total != len(heldEverywayIDs) {
		t.Fatalf("held counts: decision %d, carry-out %d, work %d, named epics %d; want all %d awaiting a decision",
			standing.AwaitingDecision, standing.AwaitingCarryOut, standing.AwaitingWork, standing.AwaitingNamedEpics, len(heldEverywayIDs))
	}
	if want := "7 await the development manager's decision"; !strings.Contains(standing.Render(), want) {
		t.Fatalf("rendered:\n%s\nmissing %q", standing.Render(), want)
	}

	// The waiting-on-a-person list.
	onTheLine := 0
	for _, entry := range standing.NeedsHuman {
		if entry.Kind == AttentionHeldWork && entry.HeldWork != nil && entry.HeldWork.Awaiting == HeldAwaitingDecision {
			onTheLine += entry.HeldWork.Count
		}
	}
	if onTheLine != len(heldEverywayIDs) {
		t.Fatalf("the waiting-on-a-person list counts %d held items awaiting a decision, want %d: %+v", onTheLine, len(heldEverywayIDs), standing.NeedsHuman)
	}
}

// A held item outside the admitted queue whose stoppage carries a recorded
// decision is counted as the harness's to carry out, as an admitted one is.
func TestAHeldItemInProgressWithADecisionIsCountedAsCarryOut(t *testing.T) {
	t.Parallel()

	also := []Refused{{WorkItemID: "ex-progress", Kind: backlog.HeldForAPerson}, {WorkItemID: "ex-epics", Kind: backlog.HeldForAPerson},
		{WorkItemID: "ex-waits", Kind: backlog.HeldForAPerson}, {WorkItemID: "ex-undecided", Kind: backlog.HeldForAPerson}}
	holds := backlog.ReadHolds(map[string]backlog.Hold{
		"ex-progress":  {Reason: "run run-a stopped on it; decided", Decided: true},
		"ex-epics":     {Reason: "run run-b stopped on it; decided", Decided: true, WaitsOnNamedEpics: true},
		"ex-waits":     {Reason: "run run-c stopped on it; she waits", WaitsOn: "ex-open"},
		"ex-undecided": {Reason: "run run-d stopped on it"},
	})
	work := heldWork{unfinished: map[string]bool{"ex-open": true}}
	work.countAlsoHeld(holds, also)
	if work.awaitingCarryOut != 1 || work.awaitingNamedEpics != 1 || work.awaitingWork != 1 || work.awaitingDecision != 1 || len(work.onWork) != 1 {
		t.Fatalf("counted carry-out %d, named epics %d, work %d, decision %d, on work %d; want one each",
			work.awaitingCarryOut, work.awaitingNamedEpics, work.awaitingWork, work.awaitingDecision, len(work.onWork))
	}
}

// The can't-start groups and the items in each come out in one order for the
// same records on every reading. The groups are gathered in a map, so a
// reading that left any tie to the map's order gives a different answer from
// one call to the next.
func TestTheNotStartableGroupsComeOutInOneOrderEveryReading(t *testing.T) {
	t.Parallel()

	sources := heldEveryway()
	// Held items, parked and needs-design items, and ready work an idle
	// session holds, so there are several groups to order, some with several
	// items in them.
	same := moment.Add(-24 * time.Hour)
	tied := func(id, status string) beads.WorkItem {
		return beads.WorkItem{ID: id, Title: "Tied " + id, Status: status, Priority: 2, CreatedAt: same}
	}
	tracker := sources.Tracker.(statusTracker)
	byStatus := map[string][]beads.WorkItem{}
	for status, items := range tracker.byStatus {
		byStatus[status] = append([]beads.WorkItem(nil), items...)
	}
	byStatus["open"] = append(byStatus["open"], tied("ex-t3", "open"), tied("ex-t1", "open"), tied("ex-t2", "open"))
	byStatus["blocked"] = append(byStatus["blocked"], tied("ex-carry", "blocked"), tied("ex-epic", "blocked"), tied("ex-waits", "blocked"))
	tracker.byStatus = byStatus
	tracker.ready = []beads.WorkItem{tied("ex-t3", "open"), tied("ex-t1", "open"), tied("ex-t2", "open")}
	sources.Tracker = tracker
	stoppages := sources.Stoppages.(fakeStoppages)
	for _, id := range []string{"ex-carry", "ex-epic", "ex-waits"} {
		stoppages.runs = append(stoppages.runs, heldRun("run-"+id, id, moment.Add(-30*time.Minute)))
	}
	sources.Stoppages = stoppages
	sources.Sessions = fakeSessions{transitions: []runstate.WatchTransition{
		{SessionID: "watch-1", State: runstate.WatchIdle, At: moment.Add(-time.Hour)},
	}}

	first := ReadStanding(context.Background(), sources)
	if len(first.NotStartableGroups) < 2 {
		t.Fatalf("want several groups to order, got %+v", first.NotStartableGroups)
	}
	want := groupOrder(first.NotStartableGroups)
	for reading := 0; reading < 40; reading++ {
		again := ReadStanding(context.Background(), sources)
		if got := groupOrder(again.NotStartableGroups); !reflect.DeepEqual(got, want) {
			t.Fatalf("reading %d gave the groups in another order:\n got %v\nwant %v", reading, got, want)
		}
	}
}

// groupOrder is the groups and the items in each, as one list of names.
func groupOrder(groups []WaitGroup) []string {
	var order []string
	for _, group := range groups {
		order = append(order, string(group.Kind)+"/"+string(group.Awaiting)+"/"+string(group.Mover)+"/"+group.WaitsOn)
		for _, item := range group.Items {
			order = append(order, "  "+item.WorkItemID)
		}
	}
	return order
}

// The groups of the held pile are told apart by which wait each is in, in one
// order, however the map they were gathered in lists them.
func TestHeldGroupsAreOrderedByTheirWait(t *testing.T) {
	t.Parallel()

	waits := []HeldWait{HeldAwaitingNamedEpics, HeldAwaitingTime, HeldAwaitingWork, HeldAwaitingCarryOut, HeldAwaitingDecision}
	for attempt := 0; attempt < 20; attempt++ {
		gathered := newWaitGroups(Stall{}, switches{})
		for _, wait := range waits {
			key := string(backlog.HeldForAPerson) + "\x00" + string(wait)
			gathered.groups[key] = &WaitGroup{Kind: backlog.HeldForAPerson, Awaiting: wait, Count: 1, WaitsOn: "wait on " + string(wait)}
		}
		gathered.groups["parked"] = &WaitGroup{Kind: backlog.HeldParked, Count: 1, WaitsOn: "are parked"}
		var got []HeldWait
		for _, group := range gathered.list() {
			got = append(got, group.Awaiting)
		}
		want := []HeldWait{HeldAwaitingDecision, HeldAwaitingCarryOut, HeldAwaitingWork, HeldAwaitingTime, HeldAwaitingNamedEpics, ""}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("groups came out as %v, want %v", got, want)
		}
	}
}
