package readmodel

import (
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// A stretch of idleness begins at the first account saying a slot is free
// with nothing to start, whether the queue is empty or every ready item is
// held, goes on across a change of reason and a restart, and ends at an
// account that filled the slots or counted every one taken.
func TestAnIdleStretchRunsFromTheFirstFreeSlotWithNothingToStart(t *testing.T) {
	t.Parallel()

	start := moment.Add(-2 * time.Hour)
	noReady := runstate.EmptySlots{Cleared: true, Ended: runstate.EmptySlotsNoReadyWork}
	held := runstate.EmptySlots{Cause: ownership.EmptySlotRule, Reason: "a rule keeps yoyodyne-a out", Slots: []int{2}, Ready: 1}
	filled := runstate.EmptySlots{Cleared: true, Ended: runstate.EmptySlotsFilled}

	sessions := []runstate.WatchTransition{
		emptySlotNote("watch-1", start, filled),
		emptySlotNote("watch-1", start.Add(10*time.Minute), noReady),
		emptySlotNote("watch-1", start.Add(20*time.Minute), held),
	}
	stretch, idle := CurrentIdleStretch(sessions)
	if !idle || !stretch.Since.Equal(start.Add(10*time.Minute)) || stretch.SessionID != "watch-1" {
		t.Fatalf("stretch = %+v, %v, want one from the empty queue, through the held item", stretch, idle)
	}

	// A restart onto a new build over idle slots does not start it again, once
	// the new session has said so itself.
	restarted := append(append([]runstate.WatchTransition(nil), sessions...),
		runstate.WatchTransition{SessionID: "watch-1", State: runstate.WatchStopped, At: start.Add(30 * time.Minute)},
		emptySlotNote("watch-2", start.Add(31*time.Minute), noReady))
	if stretch, idle := CurrentIdleStretch(restarted); !idle || !stretch.Since.Equal(start.Add(10*time.Minute)) || stretch.SessionID != "watch-2" {
		t.Fatalf("stretch = %+v, %v, want the stretch kept across the restart", stretch, idle)
	}
	// Before the new session has said anything, there is no stretch to count.
	waiting := append(append([]runstate.WatchTransition(nil), sessions...),
		runstate.WatchTransition{SessionID: "watch-1", State: runstate.WatchStopped, At: start.Add(30 * time.Minute)},
		runstate.WatchTransition{SessionID: "watch-2", State: runstate.WatchWatching, At: start.Add(31 * time.Minute)})
	if _, idle := CurrentIdleStretch(waiting); idle {
		t.Fatal("a stretch stands before the newest session wrote an account")
	}

	for _, ending := range []runstate.EmptySlots{
		filled,
		{Cleared: true, Ended: runstate.EmptySlotsEveryTaken, Taken: 1, TakenBy: []runstate.EmptySlotHolder{{WorkItemID: "yoyodyne-b"}}},
		{Cleared: true},
		{Cause: ownership.EmptySlotStillCounted, Reason: "a slot is still counted for yoyodyne-c", Slots: []int{1}},
	} {
		ended := append(append([]runstate.WatchTransition(nil), sessions...), emptySlotNote("watch-1", start.Add(40*time.Minute), ending))
		if stretch, idle := CurrentIdleStretch(ended); idle {
			t.Errorf("after %+v the stretch = %+v, want none", ending, stretch)
		}
		again := append(ended, emptySlotNote("watch-1", start.Add(50*time.Minute), noReady))
		if stretch, idle := CurrentIdleStretch(again); !idle || !stretch.Since.Equal(start.Add(50*time.Minute)) {
			t.Errorf("after %+v and an empty queue, stretch = %+v, %v, want a new one", ending, stretch, idle)
		}
	}
}

// A developer run that started at or after a stretch began starts it again
// from that moment; one that started before it changes nothing.
func TestARunStartedInAStretchStartsItAgain(t *testing.T) {
	t.Parallel()

	stretch := IdleStretch{Since: moment}
	if got := stretch.After(time.Time{}); !got.Since.Equal(moment) {
		t.Errorf("After(nothing) = %v, want unchanged", got.Since)
	}
	if got := stretch.After(moment.Add(-time.Minute)); !got.Since.Equal(moment) {
		t.Errorf("After(earlier) = %v, want unchanged", got.Since)
	}
	if got := stretch.After(moment.Add(time.Hour)); !got.Since.Equal(moment.Add(time.Hour)) {
		t.Errorf("After(later) = %v, want the run's start", got.Since)
	}
}
