package mergequeuetests

// When the target moves, every waiting entry that no longer merges onto it is
// handed back at once, wherever it stands in the order and with no check run,
// and every entry that still merges keeps its place.

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/testharness"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// mergeCountingLander counts the merges tried in memory.
type mergeCountingLander struct {
	orchestrator.MergeQueueLander
	mu    sync.Mutex
	heads []string
}

func (l *mergeCountingLander) MergeTree(ctx context.Context, base, head string) (string, error) {
	l.mu.Lock()
	l.heads = append(l.heads, head)
	l.mu.Unlock()
	return l.MergeQueueLander.MergeTree(ctx, base, head)
}

func (l *mergeCountingLander) tried() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.heads)
}

func TestAWaitingEntryThatConflictsAfterTheTargetMovesIsHandedBackBeforeItsTurn(t *testing.T) {
	t.Parallel()

	f := testharness.NewPromotionFixture(t, testharness.LandLocally)
	repair := &testharness.RecordingRepair{}
	f.Promoter.Repair = repair
	lander := &mergeCountingLander{MergeQueueLander: f.Lander}
	f.Promoter.Lander = lander
	clean := f.AdmitAnother(testharness.QueueKey, "clean", "clean.txt", "no conflict\n")
	conflicting := f.AdmitAnother(testharness.QueueKey, "conflicting", "shared file.txt", "the change's\n")
	f.HoldWork()
	driver := f.Driver()
	driver.MergeTests = &orchestrator.MergeQueueMergeTests{}
	pass := func() runstate.MergeQueuePass {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		return driver.Pass(ctx, testharness.QueueKey)
	}

	if got := pass(); got.Outcome != runstate.MergeQueuePassWaiting || repair.Count() != 0 {
		t.Fatalf("Pass() before the target moved = %#v with %d handed back, want none", got, repair.Count())
	}
	before := len(lander.tried())
	// A target that has not moved is not merged again.
	pass()
	if tried := lander.tried()[before:]; slices.Contains(tried, clean.ApprovedHead) || slices.Contains(tried, conflicting.ApprovedHead) {
		t.Fatalf("merges tried on a target that has not moved = %v, want none of the waiting entries", tried)
	}

	f.LandOnTarget("shared file.txt", "the target's\n")
	target := f.Local("main")
	pass()
	handback := f.HandbackOf(conflicting)
	if handback == nil || handback.Conflict == nil || handback.HandedBackAt == nil ||
		!slices.Equal(handback.Conflict.Paths, []string{"shared file.txt"}) || handback.Conflict.TargetBase != target {
		t.Fatalf("handback = %#v, want the entry handed back naming shared file.txt at %s", handback, target)
	}
	if lines := handback.Conflict.Lines; lines == nil || *lines != 2 {
		t.Fatalf("conflict = %#v, want its lines counted as a conflict met building a candidate is", handback.Conflict)
	}
	if repair.Count() != 1 {
		t.Fatalf("%d entries handed back, want only the one that conflicts", repair.Count())
	}
	if f.Checks.Calls() != 0 || f.Reviewer.Calls() != 0 {
		t.Fatal("finding the conflict ran a check or a review")
	}
	waits := orchestrator.MergeQueueWaiting(f.Queue)
	if !waits(clean) || !waits(f.Entry) {
		t.Fatal("an entry that still merges left the queue")
	}
	if generations, err := f.Queue.Generations(testharness.QueueKey, clean.EntryID); err != nil || len(generations) != 0 {
		t.Fatalf("generations of the entry that merges = %v, %v; want it untouched", generations, err)
	}
}

func TestATargetThatMovesWhileACandidateIsCheckedHandsBackWhatConflictsMeanwhile(t *testing.T) {
	t.Parallel()

	f := testharness.NewPromotionFixture(t, testharness.LandLocally)
	f.Promoter.Repair = &testharness.RecordingRepair{}
	f.Worker.TargetWatch = 5 * time.Millisecond
	conflicting := f.AdmitAnother(testharness.QueueKey, "conflicting", "shared.txt", "the change's\n")
	during := false
	f.Checks.Before = func(call int) {
		if call != 1 {
			return
		}
		f.LandOnTarget("shared.txt", "the target's\n")
		for end := time.Now().Add(30 * time.Second); time.Now().Before(end) && !during; time.Sleep(5 * time.Millisecond) {
			during = f.HandbackOf(conflicting) != nil
		}
	}
	pass := f.Pass(testharness.QueueKey)
	if !during {
		t.Fatalf("the conflicting entry was not handed back while the head's candidate was being checked; pass = %#v", pass)
	}
	if completion := f.Landing().Completion; completion == nil || !completion.Whole() {
		t.Fatalf("Pass() = %#v, want the head built again on the moved target and landed", pass)
	}
}
