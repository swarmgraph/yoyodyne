package watchdog

import (
	"context"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The stall check `yoyo reconcile` takes from outside the scheduler, dated from
// the live scheduler's latest pull (docs/designs/dating-a-stall-from-outside-
// the-scheduler.md).

// chainHandOff is the shape the five false stalls had: a session watching for
// hours, the run of a chain piece that ended when its change went to the merge
// queue, and the next piece ready because the first piece's item closed when it
// landed, which no run record shows.
func chainHandOff(t *testing.T, runEnded time.Time) *harness {
	t.Helper()
	h := newHarness(t)
	h.watched(t, runstate.WatchWatching, "watching the backlog until stopped", moment)
	h.recordEnded(t, runstate.StatusSucceeded, runEnded.Add(-time.Hour), runEnded)
	h.ready(1)
	return h
}

// hold takes the watch for session and stamps pulled on it, where pulled is
// set; the lease is let go of when the test ends.
func (h *harness) hold(t *testing.T, session string, pulled time.Time) {
	t.Helper()
	lease, held, err := h.watch.Lease(session)
	if err != nil || !held {
		t.Fatalf("Lease() = %t, %v, want the watch taken", held, err)
	}
	t.Cleanup(func() { lease.Release() })
	if pulled.IsZero() {
		return
	}
	if err := h.watch.StampPull(lease, pulled); err != nil {
		t.Fatalf("StampPull() error = %v", err)
	}
}

func (h *harness) checkFromOutside(t *testing.T, lock WatchLock) Reading {
	t.Helper()
	reading, err := h.checker.CheckFromOutside(context.Background(), lock)
	if err != nil {
		t.Fatalf("CheckFromOutside() error = %v", err)
	}
	return reading
}

// A scheduler that pulled 30 seconds ago has not left work waiting that became
// ready seconds ago, however long ago it started and its last run ended.
func TestTheCheckOutsideTheSchedulerOpensNoStallForWorkReadySinceItsLatestPull(t *testing.T) {
	t.Parallel()

	now := moment.Add(5 * time.Hour)
	h := chainHandOff(t, now.Add(-14*time.Minute))
	pulled := now.Add(-30 * time.Second)
	h.hold(t, watchSession, pulled)
	h.now = now

	reading := h.checkFromOutside(t, h.watch)
	if reading.Stalled() || !reading.Silence.WaitingSince.Equal(pulled) {
		t.Fatalf("CheckFromOutside() = %+v, want no stall and the wait dated from the pull at %s", reading, pulled)
	}
	if events := h.recorded(t); len(events) != 0 {
		t.Fatalf("List() = %+v, want no stall recorded", events)
	}
}

// A scheduler whose loop stopped stops stamping, so its latest pull ages and
// the wait is dated from it: a live but stuck scheduler is still caught.
func TestTheCheckOutsideTheSchedulerDatesAStallFromAPullThatHasAged(t *testing.T) {
	t.Parallel()

	now := moment.Add(5 * time.Hour)
	h := chainHandOff(t, now.Add(-25*time.Minute))
	pulled := now.Add(-20 * time.Minute)
	h.hold(t, watchSession, pulled)
	h.now = now

	reading := h.checkFromOutside(t, h.watch)
	if reading.Opened == nil || !reading.Opened.Since.Equal(pulled) || reading.Opened.Ready != 1 {
		t.Fatalf("CheckFromOutside() = %+v, want a stall opened since the pull at %s", reading, pulled)
	}
}

// staleLock is a lease nobody holds beside a stamp its last holder left, which
// is what a session killed before letting go leaves.
type staleLock struct{ holder runstate.WatchHolder }

func (staleLock) Held() (bool, error) { return false, nil }
func (l staleLock) Holder() (runstate.WatchHolder, bool, error) {
	return l.holder, true, nil
}

// Wherever the live scheduler's latest pull cannot be shown, the check reads
// exactly as it did before the stamp existed.
func TestTheCheckOutsideTheSchedulerReadsAsBeforeWithoutALivePull(t *testing.T) {
	t.Parallel()

	now := moment.Add(5 * time.Hour)
	runEnded := now.Add(-14 * time.Minute)
	pulled := now.Add(-30 * time.Second)
	cases := []struct {
		name string
		lock func(t *testing.T, h *harness) WatchLock
	}{
		{"no lock to ask", func(*testing.T, *harness) WatchLock { return nil }},
		{"the lease not held", func(*testing.T, *harness) WatchLock {
			return staleLock{runstate.WatchHolder{SessionID: watchSession, PID: 1, HeldAt: moment, PulledAt: &pulled}}
		}},
		{"a holder naming another session", func(t *testing.T, h *harness) WatchLock {
			h.hold(t, "watch-fedcba9876543210fedcba9876543210", pulled)
			return h.watch
		}},
		{"no pull stamped", func(t *testing.T, h *harness) WatchLock {
			h.hold(t, watchSession, time.Time{})
			return h.watch
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			today := chainHandOff(t, runEnded)
			today.now = now
			want := today.check(t)

			h := chainHandOff(t, runEnded)
			lock := tc.lock(t, h)
			h.now = now
			got := h.checkFromOutside(t, lock)
			if want.Opened == nil || got.Opened == nil || !got.Opened.Since.Equal(want.Opened.Since) ||
				!got.Silence.WaitingSince.Equal(want.Silence.WaitingSince) || !got.Silence.WaitingSince.Equal(moment) {
				t.Fatalf("CheckFromOutside() = %+v, want what Check reads today, %+v, its wait dated from the session's start %s", got, want, moment)
			}
		})
	}
}
