package runstate

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func judging(calls *atomic.Int32, answer string, now time.Time) func(context.Context) (LiveAnswer, error) {
	return func(context.Context) (LiveAnswer, error) {
		calls.Add(1)
		// Long enough that readers started together overlap.
		time.Sleep(50 * time.Millisecond)
		return LiveAnswer{Answer: answer, Commit: "abc123", JudgedAt: now}, nil
	}
}

// An answer younger than its freshness is given again; an older one, or one
// judged under another setting, is judged afresh.
func TestAKeptLiveAnswerIsGivenUntilItIsOld(t *testing.T) {
	t.Parallel()

	store, err := NewLiveAnswerStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	judged := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	clock := judged
	now := func() time.Time { return clock }
	var calls atomic.Int32
	first, kept, err := store.Answer(context.Background(), "item-1", "merged", 5*time.Minute, now, judging(&calls, LiveLive, judged))
	if err != nil || kept || first.Answer != LiveLive || first.WorkItemID != "item-1" {
		t.Fatalf("first answer = %#v, kept %t, %v", first, kept, err)
	}
	clock = judged.Add(4 * time.Minute)
	again, kept, err := store.Answer(context.Background(), "item-1", "merged", 5*time.Minute, now, judging(&calls, LiveNotLanded, clock))
	if err != nil || !kept || again.Answer != LiveLive || calls.Load() != 1 {
		t.Fatalf("answer inside five minutes = %#v, kept %t, judged %d times, %v", again, kept, calls.Load(), err)
	}
	if _, kept, _ := store.Answer(context.Background(), "item-1", "person", 5*time.Minute, now, judging(&calls, LiveLandedNotLive, clock)); kept || calls.Load() != 2 {
		t.Fatalf("a changed setting was answered from the kept answer")
	}
	clock = clock.Add(6 * time.Minute)
	if old, kept, _ := store.Answer(context.Background(), "item-1", "person", 5*time.Minute, now, judging(&calls, LiveLive, clock)); kept || old.Answer != LiveLive || calls.Load() != 3 {
		t.Fatalf("an answer six minutes old was given again: %#v", old)
	}
	if other, kept, _ := store.Answer(context.Background(), "item-2", "person", 5*time.Minute, now, judging(&calls, LiveNotLanded, clock)); kept || other.Answer != LiveNotLanded {
		t.Fatalf("another item was answered from the first one's answer: %#v", other)
	}
}

// Readers asking about one item at once wait for each other, so the check runs
// once and every one of them gets its answer.
func TestReadersAskingAtOnceJudgeOnce(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	var calls atomic.Int32
	var wait sync.WaitGroup
	now := time.Now()
	for range 6 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			// A store of its own each, as separate commands would have.
			store, err := NewLiveAnswerStore(root, "yoyodyne")
			if err != nil {
				t.Error(err)
				return
			}
			answer, _, err := store.Answer(context.Background(), "item-1", "merged", 5*time.Minute, time.Now, judging(&calls, LiveLive, now))
			if err != nil || answer.Answer != LiveLive {
				t.Errorf("answer = %#v, %v", answer, err)
			}
		}()
	}
	wait.Wait()
	if calls.Load() != 1 {
		t.Fatalf("six readers at once judged %d times, want once", calls.Load())
	}
}
