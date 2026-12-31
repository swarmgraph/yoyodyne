package readmodel

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

const (
	buildsLending  = "Builds document: lending at revision 1"
	servesReturns  = "Serves passage: returns p1.1 at revision 2"
	noLongerBuilds = "\nNo longer builds document: lending"
)

// epicWork is a standing whose list of epics holds one delivered, one with a
// piece running, one not started and one whose only piece stopped, named in that
// order, with the work on every document worked out from items.
func epicWork(items []beads.WorkItem, rows ...WorkItemRow) Standing {
	open := func(id string, done, running, ready, waiting int, state EpicState) OpenEpic {
		return OpenEpic{WorkItemID: id, Title: "Title of " + id, Done: done, Running: running, Ready: ready, Waiting: waiting, EpicStanding: EpicStanding{State: state}}
	}
	standing := Standing{WorkItems: &WorkItemList{Items: rows}, Epics: &Epics{Open: []OpenEpic{
		open("over", 5, 0, 0, 0, EpicIntegrated), open("new", 0, 0, 7, 0, EpicWorking), open("going", 1, 1, 0, 2, EpicWorking), open("stuck", 0, 0, 0, 1, EpicWaitsOnOperator),
	}}}
	standing.NameDocumentWork(items, nil, []EpicItems{
		{ID: "over", Items: []string{"over.1", "shared"}}, {ID: "new", Items: []string{"new.1", "shared"}},
		{ID: "going", Items: []string{"going.1", "going.2", "shared"}}, {ID: "stuck", Items: []string{"stuck.1", "shared"}},
	}, nil)
	return standing
}

func epicsSaid(work DocumentWork) string {
	var says []string
	for _, epic := range work.Epics {
		says = append(says, epic.WorkItemID+" "+string(epic.State)+" "+epic.Landed)
	}
	return strings.Join(says, "|")
}

func TestADocumentHasTheEpicsOfTheItemsThatBelongToIt(t *testing.T) {
	t.Parallel()

	const (
		over  = "over delivered-integrated 5 of 5 pieces landed"
		fresh = "new working 0 of 7 pieces landed, and none has started"
		going = "going working 1 of 4 pieces landed"
		stuck = "stuck waiting-on-the-operator 0 of 1 piece landed"
	)
	stopped := WorkItemRow{ID: "stuck.1", State: WorkItemStopped}
	for name, each := range map[string]struct {
		items []beads.WorkItem
		want  string
	}{
		"an item that builds it":              {[]beads.WorkItem{{ID: "new.1", Notes: buildsLending}}, fresh},
		"two epics, the one worked on first":  {[]beads.WorkItem{{ID: "new.1", Notes: buildsLending}, {ID: "going.1", Notes: buildsLending}}, going + "|" + fresh},
		"two items of one epic":               {[]beads.WorkItem{{ID: "going.1", Notes: buildsLending}, {ID: "going.2", Notes: buildsLending}}, going},
		"one item in every epic":              {[]beads.WorkItem{{ID: "shared", Notes: buildsLending}}, strings.Join([]string{going, stuck, fresh, over}, "|")},
		"a mention, a goal and work in none":  {[]beads.WorkItem{{ID: "new.1", Description: "See docs/lending.md", Notes: "Goal served: lending\nThe document lending has landed."}, {ID: "alone", Notes: buildsLending}}, ""},
		"an item that no longer builds it":    {[]beads.WorkItem{{ID: "new.1", Notes: buildsLending + noLongerBuilds}}, ""},
		"no item at all":                      {nil, ""},
		"an item that serves another's words": {[]beads.WorkItem{{ID: "new.1", Notes: servesReturns}}, ""},
	} {
		if got := epicsSaid(epicWork(each.items, stopped).WorkOn("lending")); got != each.want {
			t.Errorf("%s: %q, want %q", name, got, each.want)
		}
	}
	if got := epicsSaid(epicWork([]beads.WorkItem{{ID: "over.1", Notes: servesReturns}}).WorkOn("returns")); got != over {
		t.Errorf("an item serving an agreed passage: %q, want %q", got, over)
	}
}

func TestBeingBuiltNowIsShownOnlyWhileARunOrTheQueueHoldsAnItemOfTheDocument(t *testing.T) {
	t.Parallel()

	items := []beads.WorkItem{{ID: "going.1", Notes: buildsLending}, {ID: "going.2"}}
	for _, each := range []struct {
		row  WorkItemRow
		want bool
	}{
		{WorkItemRow{ID: "going.1", State: WorkItemReady}, false},
		{WorkItemRow{ID: "going.1", State: WorkItemWorkedOn, Detail: DetailStarting}, true},
		{WorkItemRow{ID: "going.1", State: WorkItemWorkedOn, Detail: DetailInReview}, true},
		{WorkItemRow{ID: "going.1", State: WorkItemWorkedOn, Detail: DetailByHand}, false},
		{WorkItemRow{ID: "going.1", State: WorkItemApproved, Detail: DetailInQueue}, true},
		{WorkItemRow{ID: "going.1", State: WorkItemApproved, Detail: DetailHandedBack}, false},
		{WorkItemRow{ID: "going.1", State: WorkItemStopped, Detail: DetailNeedsDecision}, false},
		{WorkItemRow{ID: "going.1", State: WorkItemHeldBack, Detail: DetailParked}, false},
		{WorkItemRow{ID: "going.1", State: WorkItemMerged, Detail: DetailMerged}, false},
		// Another piece of the document's epic says nothing of the document.
		{WorkItemRow{ID: "going.2", State: WorkItemWorkedOn, Detail: DetailDeveloping}, false},
	} {
		label := epicWork(items, each.row).WorkOn("lending").BeingBuilt
		if (label != nil) != each.want || label != nil && (label.State != doccoverage.LabelBeingBuilt || label.Says != "Being built now") {
			t.Errorf("%+v: %+v, want shown %t", each.row, label, each.want)
		}
	}
}

func TestADocumentsEpicsAreTheOnesTheListOfEpicsHoldsFromTheSameReading(t *testing.T) {
	t.Parallel()

	root, sources := epicFixture(t)
	tracker := sources.Tracker.(statusTracker)
	tracker.byStatus["in_progress"][0].Notes = buildsLending
	if _, err := operatorOf(t, root).Add("yoyodyne-ep", "yoyodyne-dep", moment); err != nil {
		t.Fatal(err)
	}
	standing := ReadStanding(context.Background(), sources)
	work, listed := standing.WorkOn("lending"), standing.Epics.Open[0]
	if len(work.Epics) != 1 || work.Epics[0].Title != listed.Title || work.Epics[0].State != listed.State || work.Epics[0].Landed != "1 of 5 pieces landed" ||
		listed.Done != 1 || work.Epics[0].Address != "/#epic-yoyodyne-ep" {
		t.Errorf("work = %+v, listed = %+v", work, listed)
	}

	if other := standing.WorkOn("returns"); other.Epics == nil || len(other.Epics) != 0 {
		t.Errorf("a document with no work = %+v", other)
	}

	// One that has ended has no card, so its link opens its work item.
	tracker.byStatus["in_progress"][0].Notes = ""
	tracker.byStatus["open"][1].ID, tracker.byStatus["open"][1].Notes = "yoyodyne-old.1", buildsLending
	ended := ReadStanding(context.Background(), sources).WorkOn("lending")
	if len(ended.Epics) != 1 || ended.Epics[0].State != EpicCancelled || ended.Epics[0].Landed != "0 of 1 piece landed" || ended.Epics[0].Address != "/#item=yoyodyne-old" {
		t.Errorf("an ended epic = %+v", ended)
	}

	unread := standing
	unread.NameDocumentWork(nil, errors.New("the tracker is locked"), nil, nil)
	if got := unread.WorkOn("returns"); got.Problem != "Which epic this document belongs to, and whether it is being built now, could not be read: the tracker is locked." || len(got.Epics) != 0 {
		t.Errorf("with no tracker = %+v", got)
	}
	unread.WorkItems = &WorkItemList{Problem: "the run records could not be read"}
	unread.NameDocumentWork(nil, nil, nil, errors.New("no record"))
	if got := unread.WorkOn("returns").Problem; got != "Every epic this document belongs to could not be read: no record. Whether this document is being built now could not be read: the run records could not be read." {
		t.Errorf("with neither the epics nor the runs = %q", got)
	}
}

func TestADocumentsEpicsAreKeptAndSaidToBeOlderWhereTheTrackersLatestListingFailed(t *testing.T) {
	t.Parallel()

	_, named := epicFixture(t)
	items := []beads.WorkItem{{ID: "yoyodyne-ep", Title: "Epic mode", Status: "in_progress"},
		{ID: "yoyodyne-ep.1", Status: "closed"}, {ID: "yoyodyne-ep.2", Status: "in_progress", Notes: buildsLending}}
	sources := placingSources(nil, runstate.State{RunID: "run-1", WorkItemID: "yoyodyne-ep.2", Status: runstate.StatusRunning, StartedAt: moment.Add(-time.Hour)})
	sources.Epics = named.Epics
	tracker := &failingTracker{changingTracker: newChangingTracker(items...)}
	clock := moment
	now := func() time.Time { return clock }
	sources.Tracker, sources.TrackerReadings, sources.Now = tracker, &clockedReadings{now: now}, now

	first := ReadStanding(context.Background(), sources).WorkOn("lending")
	if len(first.Epics) != 1 || first.BeingBuilt == nil || first.Problem != "" {
		t.Fatalf("from a listing that answered = %+v", first)
	}

	tracker.fail(true)
	clock = moment.Add(sharedReadingFresh + time.Minute)
	failedAt := clock
	standing := ReadStanding(context.Background(), sources)
	held := standing.WorkOn("lending")
	if epicsSaid(held) != epicsSaid(first) || held.BeingBuilt == nil {
		t.Errorf("after a failed listing = %+v, want the last good listing's %+v", held, first)
	}
	want := "The epics this document belongs to, and whether it is being built now, are from the tracker's last good listing, taken " + localMoment(moment) +
		", because the latest listing failed at " + localMoment(failedAt) + ": the listing of every item: " + errStoreHeld.Error()
	if !strings.HasPrefix(held.Problem, want) {
		t.Errorf("after a failed listing the line says %q, want it to begin %q", held.Problem, want)
	}
	// A document with no work on record says it too, because newer work may exist.
	if other := standing.WorkOn("returns"); other.Problem != held.Problem || len(other.Epics) != 0 {
		t.Errorf("a document with no work after a failed listing = %+v", other)
	}

	tracker.fail(false)
	clock = clock.Add(sharedReadingFresh + time.Minute)
	if back := ReadStanding(context.Background(), sources).WorkOn("lending"); back.Problem != "" || len(back.Epics) != 1 {
		t.Errorf("once the tracker answers again = %+v", back)
	}

	// With no listing ever kept there is nothing older to show.
	tracker.fail(true)
	sources.TrackerReadings = &clockedReadings{now: now}
	if never := ReadStanding(context.Background(), sources).WorkOn("lending"); len(never.Epics) != 0 || !strings.Contains(never.Problem, "could not be read: ") || strings.Contains(never.Problem, "last good") {
		t.Errorf("with no listing ever kept = %+v", never)
	}
}
