package runstate

// The development manager's record passing an entry over: it ends the entry's
// turn in the queue, names a commit only by its full id, and is never taken
// back or rewritten once written.

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestAPassedOverEntryIsNoLongerWaitingAndItsRecordStands(t *testing.T) {
	t.Parallel()

	store := newMergeQueueStore(t, t.TempDir())
	entry := admittedEntry(t, store)
	worker := workerLease(t, store, mainQueue)
	landing := NewMergeQueueLanding(entry)
	if !landing.Waiting() {
		t.Fatal("a new landing is not waiting")
	}

	landing.PassedOver = &MergeQueuePassedOver{At: time.Date(2026, 11, 29, 20, 0, 0, 0, time.UTC), By: "the development manager", Reason: "its record refuses the landing", Landed: "c44"}
	if err := store.RecordLanding(worker, mainQueue, landing); err == nil || !strings.Contains(err.Error(), "is not a commit id") {
		t.Fatalf("RecordLanding() naming no commit id = %v, want it refused", err)
	}
	landing.PassedOver.Landed = strings.Repeat("c", 40)
	if err := store.RecordLanding(worker, mainQueue, landing); err != nil {
		t.Fatalf("RecordLanding() = %v", err)
	}
	read, found, err := store.Landing(mainQueue, entry.EntryID)
	if err != nil || !found || read.PassedOver == nil || read.PassedOver.Landed != landing.PassedOver.Landed || read.Waiting() {
		t.Fatalf("Landing() = %#v, %v, %v; want the record read back and the entry no longer waiting", read, found, err)
	}

	var conflict MergeQueueLandingConflictError
	rewritten := read
	rewritten.PassedOver = &MergeQueuePassedOver{At: read.PassedOver.At, By: read.PassedOver.By, Reason: "another reason", Landed: read.PassedOver.Landed}
	if err := store.RecordLanding(worker, mainQueue, rewritten); !errors.As(err, &conflict) {
		t.Fatalf("RecordLanding() rewriting the record = %v, want it refused", err)
	}
	withdrawn := read
	withdrawn.PassedOver = nil
	if err := store.RecordLanding(worker, mainQueue, withdrawn); !errors.As(err, &conflict) {
		t.Fatalf("RecordLanding() withdrawing the record = %v, want it refused", err)
	}
}
