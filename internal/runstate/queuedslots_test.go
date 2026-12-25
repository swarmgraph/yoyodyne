package runstate

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

// inMergeQueue records a run whose approved change the merge queue holds: it
// ended succeeded once the queue admitted the change, and nothing has landed
// it or handed it back yet.
func inMergeQueue(t *testing.T, store *Store, workItemID string, order uint64) State {
	t.Helper()
	queued := testState(t, StatusSucceeded)
	queued.WorkItemID = workItemID
	queued.Phase = PhaseCleaningUp
	queued.MergeQueue = &MergeQueueAdmissionRecord{EntryID: fmt.Sprintf("mqe-%032d", order), Order: order, TargetBranch: "main", Repository: "/repo",
		Mode: MergeQueueHarness, ApprovedHead: strings.Repeat("d", 40), AdmittedAt: *queued.CompletedAt}
	if err := store.Create(queued); err != nil {
		t.Fatalf("Create() queued run error = %v", err)
	}
	if !queued.AwaitingMergeQueue() {
		t.Fatalf("queued run = %+v, want it read as waiting in the merge queue", queued)
	}
	return queued
}

// Three developer slots, and three runs whose approved changes wait in the
// merge queue, as on the afternoon of December 24. None of them holds a slot,
// so a fresh run is reserved into one, and then two more, and only a fourth is
// refused.
func TestThreeRunsInTheMergeQueueLeaveEveryDeveloperSlotFree(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	for index, id := range []string{"yoyodyne-716p", "yoyodyne-ifd.428.200", "yoyodyne-ifd.430.104"} {
		if queued := inMergeQueue(t, store, id, uint64(index+1)); queued.HoldsDeveloperSlot() {
			t.Fatalf("run %s in the merge queue holds a developer slot", queued.RunID)
		}
	}
	active, err := store.Incomplete()
	if err != nil {
		t.Fatalf("Incomplete() error = %v", err)
	}
	if held := HoldingDeveloperSlots(active); held != 0 {
		t.Fatalf("developer slots held = %d, want none held by the queued runs", held)
	}
	for index := range 3 {
		fresh := testState(t, StatusPending)
		fresh.WorkItemID = fmt.Sprintf("yoyodyne-ready-%d", index)
		lease, err := store.Reserve(ctx, fresh, 3)
		if err != nil {
			t.Fatalf("Reserve() of fresh run %d beside three queued runs error = %v", index, err)
		}
		defer lease.Release()
	}
	extra := testState(t, StatusPending)
	extra.WorkItemID = "yoyodyne-ready-extra"
	var capacity CapacityError
	if _, err := store.Reserve(ctx, extra, 3); !errors.As(err, &capacity) || capacity.Active != 3 {
		t.Fatalf("Reserve() of a fourth fresh run error = %v, want it refused for the three fresh runs alone", err)
	}
}

// One developer slot, held by a run working on its item. A change in the merge
// queue is handed back to its run, which has to take a slot to bring it up to
// date: while the working run holds the slot it is refused and stays as it was
// recorded, in the queue and holding nothing. Once the working run ends it
// takes the slot, and then it is counted against the limit like any run being
// worked on, so a fresh start is refused.
func TestAQueuedChangeHandedBackToItsRunTakesASlotAgainWhenOneIsFree(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	queued := inMergeQueue(t, store, "yoyodyne-queued", 7)

	working := testState(t, StatusPending)
	working.WorkItemID = "yoyodyne-working"
	lease, err := store.Reserve(ctx, working, 1)
	if err != nil {
		t.Fatalf("Reserve() of the working run beside the queued one error = %v", err)
	}
	defer lease.Release()

	handedBack := queued
	handedBack.Status, handedBack.Phase, handedBack.CompletedAt = StatusRunning, PhaseDeveloping, nil
	if !handedBack.HoldsDeveloperSlot() {
		t.Fatalf("handed-back run = %+v, want it to need a developer slot", handedBack)
	}
	var capacity CapacityError
	if err := store.ReserveLive(ctx, handedBack, 1); !errors.As(err, &capacity) || capacity.Active != 1 {
		t.Fatalf("ReserveLive() while the slot is held error = %v, want the reservation's CapacityError", err)
	}
	if loaded := reload(t, store, queued.RunID); !loaded.AwaitingMergeQueue() {
		t.Fatalf("refused hand-back = %s at %s, want it left in the merge queue as recorded", loaded.Status, loaded.Phase)
	}

	ended := reload(t, store, working.RunID)
	completed := ended.UpdatedAt
	ended.Status, ended.CompletedAt = StatusSucceeded, &completed
	if err := store.Save(ended); err != nil {
		t.Fatalf("Save() of the working run's ending error = %v", err)
	}
	if err := store.ReserveLive(ctx, handedBack, 1); err != nil {
		t.Fatalf("ReserveLive() once the slot is free error = %v", err)
	}
	active, err := store.Incomplete()
	if err != nil {
		t.Fatalf("Incomplete() error = %v", err)
	}
	if held := HoldingDeveloperSlots(active); held != 1 {
		t.Fatalf("developer slots held = %d, want the handed-back run's", held)
	}
	fresh := testState(t, StatusPending)
	fresh.WorkItemID = "yoyodyne-fresh"
	if _, err := store.Reserve(ctx, fresh, 1); !errors.As(err, &capacity) {
		t.Fatalf("Reserve() beside the handed-back run error = %v, want it refused for capacity", err)
	}
}
