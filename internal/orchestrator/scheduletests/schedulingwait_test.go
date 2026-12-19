package scheduletests

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/testharness"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// An item a preferring slot keeps walking past keeps one reason however many
// different items the slot takes ahead of it, so the tracker is written once
// for the wait rather than once for every start. The pull's own report still
// names what the slot took each time. Naming it in the kept reason was the
// largest single cause of the tracker store's regrowth after its November 19
// rebuild (docs/history/diagnoses/yoyodyne-ifd-428-238-store-regrowth.md).
func TestKeptReasonStaysTheSameWhileAPreferringSlotTakesOtherWork(t *testing.T) {
	t.Parallel()

	h := testharness.NewScheduleHarness(
		testharness.Labelled("yoyodyne-earlier", 1),
		testharness.Labelled("yoyodyne-first", 2, "reliability"),
		testharness.Labelled("yoyodyne-second", 3, "reliability"),
	)
	h.Capacity = 1
	h.Slots = []domain.DeveloperSlot{{Prefer: []string{"reliability"}}}
	h.Items[0].Title = "Earlier work"
	h.Items[1].Title = "First reliability work"
	h.Items[2].Title = "Second reliability work"
	h.Run = func(h *testharness.ScheduleHarness, id string) (orchestrator.Outcome, error) {
		return h.Complete(id), nil
	}

	reasons := make([]string, 0, 2)
	reported := make([]string, 0, 2)
	for pull := 0; pull < 2; pull++ {
		schedule, err := (orchestrator.Scheduler{Open: h.Open, Limit: 1}).Schedule(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		for _, deferred := range schedule.Deferred {
			if deferred.WorkItemID == "yoyodyne-earlier" {
				reported = append(reported, deferred.Reason)
			}
		}
		h.Mu.Lock()
		wait := h.Items[0].SchedulingWait
		h.Mu.Unlock()
		if wait == nil {
			t.Fatalf("pull %d kept no reason on the item it walked past", pull+1)
		}
		reasons = append(reasons, wait.Reason)
	}
	if got := strings.Join(h.PullOrder(), ","); got != "yoyodyne-first,yoyodyne-second" {
		t.Fatalf("pull order = %v, want both reliability items, one per pull", got)
	}
	if reasons[0] != reasons[1] {
		t.Errorf("kept reason changed between pulls:\n%q\n%q", reasons[0], reasons[1])
	}
	if _, changed := beads.NextSchedulingWait(&beads.SchedulingWait{Class: string(runstate.PassedOverLeftForAnotherSlot), Reason: reasons[0]}, string(runstate.PassedOverLeftForAnotherSlot), reasons[1], time.Now()); changed {
		t.Errorf("the second pull's reason would be written to the tracker again")
	}
	for _, reason := range reasons {
		if strings.Contains(reason, "yoyodyne-first") || strings.Contains(reason, "yoyodyne-second") {
			t.Errorf("kept reason %q names the item the slot took", reason)
		}
	}
	if len(reported) != 2 || !strings.Contains(reported[0], "yoyodyne-first") || !strings.Contains(reported[1], "yoyodyne-second") {
		t.Errorf("reported reasons = %q, want each pull's report to name what the slot took", reported)
	}
}

// unreadyWaitHarness is a queue whose first item the tracker does not offer:
// child is held back with the parent it was broken out of, which waits on
// blocker, and dependent waits on blocker itself. Only blocker is ready.
func unreadyWaitHarness(parentStatus string) *testharness.ScheduleHarness {
	h := testharness.NewScheduleHarness(
		beads.WorkItem{ID: "yoyodyne-child", Title: "Automatic document confirmation", Status: "open", Priority: 0, Parent: "yoyodyne-parent"},
		beads.WorkItem{ID: "yoyodyne-dependent", Title: "Dependent work", Status: "open", Priority: 0,
			Dependencies: []beads.Dependency{{ID: "yoyodyne-blocker", Type: beads.BlocksDependency}}},
		beads.WorkItem{ID: "yoyodyne-parent", Title: "Document confirmation", Status: parentStatus, Priority: 1,
			Dependencies: []beads.Dependency{{ID: "yoyodyne-blocker", Type: beads.BlocksDependency, Status: "open"}}},
		beads.WorkItem{ID: "yoyodyne-blocker", Title: "Landing runs for documents", Status: "open", Priority: 2},
	)
	h.ReadyItems = map[string]bool{"yoyodyne-blocker": true}
	h.Items[0].Notes = "Existing notes"
	return h
}

func TestAnItemHeldBackThroughItsParentKeepsAReasonNamingTheParent(t *testing.T) {
	t.Parallel()

	// The parent is being worked, so it has left the backlog and only the pull's
	// reading of the claimed work can name it; and the parent still in the
	// backlog, waiting, which the queue names itself.
	for _, parentStatus := range []string{"in_progress", "open"} {
		t.Run(parentStatus, func(t *testing.T) {
			h := unreadyWaitHarness(parentStatus)
			if _, err := (orchestrator.Scheduler{Open: h.Open, Limit: 1}).Schedule(context.Background()); err != nil {
				t.Fatal(err)
			}
			h.Mu.Lock()
			defer h.Mu.Unlock()
			wait := h.Items[0].SchedulingWait
			if wait == nil || wait.Class != string(runstate.PassedOverWaitingOnOtherWork) ||
				!strings.Contains(wait.Reason, "blocked through its parent 'Document confirmation' (yoyodyne-parent)") ||
				!strings.Contains(wait.Reason, "'Landing runs for documents' (yoyodyne-blocker") {
				t.Fatalf("wait = %+v", wait)
			}
			if h.Items[0].Notes != "Existing notes" {
				t.Fatal("notes changed")
			}
		})
	}
}

func TestAnItemHeldByAnUnfinishedDependencyKeepsAReasonNamingIt(t *testing.T) {
	t.Parallel()

	h := unreadyWaitHarness("in_progress")
	if _, err := (orchestrator.Scheduler{Open: h.Open, Limit: 1}).Schedule(context.Background()); err != nil {
		t.Fatal(err)
	}
	h.Mu.Lock()
	defer h.Mu.Unlock()
	wait := h.Items[1].SchedulingWait
	if wait == nil || wait.Class != string(runstate.PassedOverWaitingOnOtherWork) ||
		wait.Reason != "waiting on Landing runs for documents (yoyodyne-blocker)" {
		t.Fatalf("wait = %+v", wait)
	}
	// What a slot reached is passed over exactly as before: the ready item is
	// started and carries no reason.
	if blocker := h.Items[3]; blocker.SchedulingWait != nil {
		t.Fatalf("started item wait = %+v", blocker.SchedulingWait)
	}
}
