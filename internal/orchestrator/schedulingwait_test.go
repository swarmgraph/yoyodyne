package orchestrator

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backlog"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func (h *scheduleHarness) RecordSchedulingWait(_ context.Context, id, class, reason string, at time.Time) (beads.WorkItem, error) {
	h.mu.Lock()
	written := h.onSchedulingWait
	h.mu.Unlock()
	if written != nil {
		defer written(h)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for i := range h.Items {
		if h.Items[i].ID == id {
			h.Items[i].SchedulingWait, _ = beads.NextSchedulingWait(h.Items[i].SchedulingWait, class, reason, at)
			return h.Items[i], nil
		}
	}
	return beads.WorkItem{}, nil
}

func TestSchedulerKeepsTheReasonOnEarlierReadyWork(t *testing.T) {
	t.Parallel()

	// Priority 0 is never walked past for a label, so the earlier item is at 1.
	h := newScheduleHarness(labelled("yoyodyne-earlier", 1), labelled("yoyodyne-later", 2, "reliability"))
	h.capacity = 1
	h.slots = []domain.DeveloperSlot{{Prefer: []string{"reliability"}}}
	h.Items[0].Title = "Earlier work"
	h.Items[1].Title = "Later reliability work"
	h.Items[0].Notes = "Existing notes"
	_, err := (Scheduler{Open: h.open, Limit: 1}).Schedule(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	h.mu.Lock()
	wait := h.Items[0].SchedulingWait
	if wait == nil || wait.Reason != keptLeftForAnotherSlotReason() || wait.FirstPassedOver.IsZero() || wait.Class != string(runstate.PassedOverLeftForAnotherSlot) {
		t.Fatalf("wait = %+v", wait)
	}
	if h.Items[0].Notes != "Existing notes" {
		t.Fatal("notes changed")
	}
	h.mu.Unlock()
}

func TestDecidedRepairLeftUnstartedKeepsItsCurrentReason(t *testing.T) {
	t.Parallel()

	h := newRerunHarness(t, continuableState())
	recordRepairDecision(t, h.runs, docketedItem)
	carrying := h.carryOutAt(2 * time.Minute)
	notes := newContinueHarness(t, continuableState()).tracker
	notes.Item.Notes = "Existing notes"
	carrying.Notes = notes
	task := theOneOutstanding(t, carrying)
	if task.Decision != runstate.TriageDecisionRepair {
		t.Fatalf("decision = %s", task.Decision)
	}
	notes.AlsoHolds = map[string]beads.WorkItem{"yoyodyne-later": {ID: "yoyodyne-later", Title: "Later reliability work"}}
	why := (outrankedCarryOut{priority: 2, ahead: []string{"yoyodyne-later"}, named: []string{"Later reliability work (yoyodyne-later)"}}).reason()
	_, err := carrying.RecordUnattempted(context.Background(), time.Minute, map[string]string{task.RunID: why})
	if err != nil {
		t.Fatal(err)
	}
	if notes.Item.SchedulingWait == nil || !strings.Contains(notes.Item.SchedulingWait.Reason, "Later reliability work (yoyodyne-later)") {
		t.Fatalf("wait = %+v", notes.Item.SchedulingWait)
	}
	first := notes.Item.SchedulingWait.FirstPassedOver
	carrying.Clock = laterClock{after: 3 * time.Minute}
	_, err = carrying.RecordUnattempted(context.Background(), time.Minute, map[string]string{task.RunID: "Intake hold is still in place"})
	if err != nil {
		t.Fatal(err)
	}
	if !notes.Item.SchedulingWait.FirstPassedOver.Equal(first) || notes.Item.SchedulingWait.Reason == why {
		t.Fatalf("replacement = %+v", notes.Item.SchedulingWait)
	}
	if notes.Item.Notes != "Existing notes" {
		t.Fatal("notes changed")
	}
}

func TestSchedulingWaitNamesAreExpandedOnceWithoutChangingRunIdentifiers(t *testing.T) {
	t.Parallel()

	items := map[string]beads.WorkItem{"yoyodyne-task": {ID: "yoyodyne-task", Title: "Earlier work"}}
	reason := "run-yoyodyne-task holds yoyodyne-task"
	want := "run-yoyodyne-task holds Earlier work (yoyodyne-task)"
	if got := schedulingWaitReason(reason, items); got != want || schedulingWaitReason(got, items) != want {
		t.Fatalf("reason = %q", got)
	}
}

func TestAWaitOnOtherWorkIsClearedOnceNothingHoldsTheItem(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 10, 16, 7, 0, 0, 0, time.UTC)
	waiting, _ := beads.NextSchedulingWait(nil, string(runstate.PassedOverWaitingOnOtherWork), "waiting on yoyodyne-blocker", at)
	sequenced, _ := beads.NextSchedulingWait(nil, string(runstate.PassedOverSequencedBehindWork), "would race run-1", at)
	entries := []backlog.Entry{
		{ID: "yoyodyne-released", Status: "open", Ready: true, SchedulingWait: waiting},
		{ID: "yoyodyne-parked", Status: "open", Parking: "parked by the development manager", SchedulingWait: waiting},
		{ID: "yoyodyne-raced", Status: "open", Ready: true, SchedulingWait: sequenced},
		{ID: "yoyodyne-waiting", Status: "open", WaitingOn: []string{"yoyodyne-blocker"}},
	}
	kept := map[string]string{}
	keepUnreadyWaits(entries, map[string]beads.WorkItem{}, func(id string, class runstate.PassedOverClass, reason string) {
		if class != runstate.PassedOverWaitingOnOtherWork {
			t.Fatalf("class = %s", class)
		}
		kept[id] = reason
	})
	want := map[string]string{"yoyodyne-released": "", "yoyodyne-parked": "", "yoyodyne-waiting": "waiting on yoyodyne-blocker"}
	if len(kept) != len(want) {
		t.Fatalf("kept = %#v", kept)
	}
	for id, reason := range want {
		if got, written := kept[id]; !written || got != reason {
			t.Fatalf("kept = %#v, want %#v", kept, want)
		}
	}
}

// An item the queue could not explain because the work it depends on has been
// claimed, and the listing's link carries no status, keeps a reason naming that
// work with its state rather than saying only that the tracker does not offer
// it. One that depends on nothing unfinished keeps the queue's own words.
func TestAnItemWaitingOnClaimedWorkKeepsWhatItWaitsOn(t *testing.T) {
	t.Parallel()

	piece := beads.WorkItem{ID: "yoyodyne-rp.3", Title: "Route the reports", Status: "open", Dependencies: []beads.Dependency{
		{ID: "yoyodyne-rp.1", Type: beads.BlocksDependency}, {ID: "yoyodyne-rp.2", Type: beads.BlocksDependency}}}
	items := map[string]beads.WorkItem{
		piece.ID:        piece,
		"yoyodyne-rp.1": {ID: "yoyodyne-rp.1", Title: "Read the reports", Status: "in_progress"},
		"yoyodyne-rp.2": {ID: "yoyodyne-rp.2", Title: "Sort the reports", Status: "in_progress"},
		"yoyodyne-lone": {ID: "yoyodyne-lone", Title: "Say the totals", Status: "open"},
	}
	entries := []backlog.Entry{{ID: piece.ID, Status: "open"}, {ID: "yoyodyne-lone", Status: "open"}}
	kept := map[string]string{}
	keepUnreadyWaits(entries, items, func(id string, _ runstate.PassedOverClass, reason string) { kept[id] = reason })
	if want := "waiting on Read the reports (yoyodyne-rp.1), which is in progress, and on Sort the reports (yoyodyne-rp.2), which is in progress; the tracker offers it once that work is finished"; kept[piece.ID] != want {
		t.Fatalf("kept = %q, want %q", kept[piece.ID], want)
	}
	if kept["yoyodyne-lone"] != "the tracker does not report it as ready to pull" {
		t.Fatalf("kept = %q, want the queue's own words for an item nothing explains", kept["yoyodyne-lone"])
	}
}

// reasonReads is a tracker that counts how a held decision's reason is read.
type reasonReads struct {
	items  map[string]beads.WorkItem
	shown  []string
	listed [][]string
}

func (r *reasonReads) Show(_ context.Context, id string) (beads.WorkItem, error) {
	r.shown = append(r.shown, id)
	if item, found := r.items[id]; found {
		return item, nil
	}
	return beads.WorkItem{}, fmt.Errorf("no issue found matching %q", id)
}

// reasonShowOnly reads the reason's words with Show alone, as a tracker that cannot
// read several items at once does.
type reasonShowOnly struct{ reads *reasonReads }

func (s reasonShowOnly) Show(ctx context.Context, id string) (beads.WorkItem, error) {
	return s.reads.Show(ctx, id)
}

func (r *reasonReads) ItemsAsListed(_ context.Context, ids []string) (map[string]beads.WorkItem, error) {
	r.listed = append(r.listed, append([]string(nil), ids...))
	read := make(map[string]beads.WorkItem)
	for _, id := range ids {
		if item, found := r.items[id]; found {
			read[id] = item
		}
	}
	return read, nil
}

func TestAHeldDecisionsReasonIsReadInOneListingWithEachWordOnce(t *testing.T) {
	t.Parallel()

	reads := &reasonReads{items: map[string]beads.WorkItem{"yoyodyne-zr90": {ID: "yoyodyne-zr90", Title: "Split the agents guide"}}}
	reason := "yoyodyne-zr90's record counts 1 re-run(s) decided and 1 already claimed for run-507bdb0b, so this re-run of yoyodyne-zr90 has nothing left"
	got := carryOutWaitReason(context.Background(), reads, reason)
	want := "Split the agents guide (yoyodyne-zr90)'s record counts 1 re-run(s) decided and 1 already claimed for run-507bdb0b, so this re-run of Split the agents guide (yoyodyne-zr90) has nothing left"
	if got != want {
		t.Fatalf("reason = %q, want %q", got, want)
	}
	if len(reads.shown) != 0 {
		t.Fatalf("shown = %q, want every word read in the one listing", reads.shown)
	}
	if len(reads.listed) != 1 || strings.Join(reads.listed[0], ",") != "yoyodyne-zr90,re-run" {
		t.Fatalf("listed = %q, want one listing naming each word once and no run", reads.listed)
	}
}

func TestAHeldDecisionsReasonIsShownOnceAWordWhereTheTrackerCannotList(t *testing.T) {
	t.Parallel()

	reads := &reasonReads{items: map[string]beads.WorkItem{"yoyodyne-zr90": {ID: "yoyodyne-zr90", Title: "Split the agents guide"}}}
	got := carryOutWaitReason(context.Background(), reasonShowOnly{reads}, "1 re-run(s) of yoyodyne-zr90; this re-run of yoyodyne-zr90")
	if want := "1 re-run(s) of Split the agents guide (yoyodyne-zr90); this re-run of Split the agents guide (yoyodyne-zr90)"; got != want {
		t.Fatalf("reason = %q, want %q", got, want)
	}
	if strings.Join(reads.shown, ",") != "re-run,yoyodyne-zr90" {
		t.Fatalf("shown = %q, want each word shown once", reads.shown)
	}
}
