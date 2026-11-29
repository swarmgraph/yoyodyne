package runstate

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestAMarkToTryAnEntryAloneIsKeptAndNeverRewritten(t *testing.T) {
	ctx := context.Background()
	at := time.Date(2026, 11, 29, 9, 0, 0, 0, time.UTC)
	key := MergeQueueKey{Repository: "yoyodyne", TargetBranch: "main"}
	queue, err := NewMergeQueueStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	runID, err := NewRunID()
	if err != nil {
		t.Fatal(err)
	}
	entry, _, err := queue.Admit(ctx, MergeQueueAdmission{
		Key: key, WorkItemID: "yoyodyne-design", WorkItemTitle: "A design", RunID: runID,
		ApprovedHead: strings.Repeat("1", 40), IntegrationPolicy: "local", Mode: MergeQueueHarness,
		ModeEvidence: MergeQueueModeEvidence{Forge: "none", ObservedAt: at, Explanation: "the target is local"}, At: at,
	})
	if err != nil {
		t.Fatalf("Admit() = %v", err)
	}
	worker, held, err := queue.LeaseWorker(ctx, key)
	if err != nil || !held {
		t.Fatalf("LeaseWorker() = %t, %v", held, err)
	}
	t.Cleanup(func() { _ = worker.Release() })

	landing := NewMergeQueueLanding(entry)
	landing.TryAlone = &MergeQueueTryAlone{EntryID: entry.EntryID, EntryOrder: entry.Order, Generation: 2, Index: 0, Reason: "the candidate failed", At: at}
	if err := queue.RecordLanding(worker, key, landing); err != nil {
		t.Fatalf("RecordLanding() = %v", err)
	}
	read, _, err := queue.Landing(key, entry.EntryID)
	if err != nil || read.TryAlone == nil || !read.TryAlone.same(*landing.TryAlone) || !read.Waiting() {
		t.Fatalf("Landing() = %#v, %v; want the mark kept and the entry still waiting", read.TryAlone, err)
	}
	if !read.TryAlone.Pending([]MergeQueueGeneration{{Number: 2, CreatedAt: at.Add(-time.Hour)}}) {
		t.Fatal("the mark is answered by the failed candidate itself")
	}
	if read.TryAlone.Pending([]MergeQueueGeneration{{Number: 3, CreatedAt: at.Add(time.Minute)}}) {
		t.Fatal("the mark is still pending after a candidate of the entry's own was built")
	}

	rewritten := read
	mark := *read.TryAlone
	mark.Index = 1
	rewritten.TryAlone = &mark
	if err := queue.RecordLanding(worker, key, rewritten); err == nil {
		t.Fatal("RecordLanding() rewrote the mark")
	}
	withdrawn := read
	withdrawn.TryAlone = nil
	if err := queue.RecordLanding(worker, key, withdrawn); err == nil {
		t.Fatal("RecordLanding() withdrew the mark")
	}
	broken := NewMergeQueueLanding(entry)
	broken.TryAlone = &MergeQueueTryAlone{EntryID: "not-an-entry", At: at, Reason: "x"}
	if err := broken.validate(entry.ProductID, key, entry.EntryID); err == nil {
		t.Fatal("a mark naming no generation of a failed candidate was accepted")
	}
}
