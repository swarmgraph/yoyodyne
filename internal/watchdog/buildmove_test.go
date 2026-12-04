package watchdog

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

const nextSession = "watch-fedcba9876543210fedcba9876543210"

// drainBound is the wind-down bound the scheduler records, as
// execution.redeploy_drain_limit sets it by default.
const drainBound = 15 * time.Minute

// winding records the scheduler finding a build installed over it at since:
// the line that says it is winding down, with its bound, and its account of
// the slots it leaves empty for the move, as the scheduler writes both.
func (h *harness) winding(t *testing.T, since time.Time) runstate.WatchDrain {
	t.Helper()
	drain := runstate.WatchDrain{Since: since, BoundSeconds: int64(drainBound / time.Second), Until: since.Add(drainBound)}
	account := runstate.EmptySlots{Cause: ownership.EmptySlotRule,
		Reason: "the session is restarting onto a newly deployed build, so it starts nothing new into a free slot and the session that comes back fills it",
		Slots:  []int{2, 1}, FreeSlots: 2, ReadyUnread: true, Since: since, At: since}
	for _, transition := range []runstate.WatchTransition{
		{State: runstate.WatchIdle, At: since, Reason: "a build was deployed over the one this session was started from", Draining: &drain},
		{State: runstate.WatchWatching, At: since, Reason: account.Says(), EmptySlots: &account},
	} {
		transition.SchemaVersion, transition.ProductID, transition.SessionID = runstate.WatchSchemaVersion, "yoyodyne", watchSession
		if err := h.watch.Record(transition); err != nil {
			t.Fatalf("Record() error = %v", err)
		}
	}
	return drain
}

// restarting records the scheduler's last line, stopping to restart onto the
// installed build.
func (h *harness) restarting(t *testing.T, at time.Time, drain runstate.WatchDrain) {
	t.Helper()
	if err := h.watch.Record(runstate.WatchTransition{
		SchemaVersion: runstate.WatchSchemaVersion, ProductID: "yoyodyne", SessionID: watchSession,
		State: runstate.WatchStopped, At: at, Restarting: true, Draining: &drain,
		Reason: "a build was deployed over the one this session was started from, and the session is restarting into it",
	}); err != nil {
		t.Fatalf("Record() error = %v", err)
	}
}

// The move onto a new build of 20:43 PST on December 3, 2026, replayed: an
// idle scheduler whose last run ended a quarter of an hour earlier, with one
// item the tracker calls ready, finds a build installed over it, winds down,
// restarts, and comes back on the new build. It starts nothing on purpose the
// whole time, so no reading across the move — while it winds down, while it is
// stopped to restart, or in its first pulls on the new build — records a stall.
func TestABuildMoveWithReadyWorkRecordsNoStall(t *testing.T) {
	t.Parallel()

	harness := newHarness(t)
	harness.watched(t, runstate.WatchWatching, "watching the backlog until stopped", moment)
	harness.recordEnded(t, runstate.StatusSucceeded, moment, moment.Add(time.Minute))
	harness.ready(1)
	found := moment.Add(16 * time.Minute)
	drain := harness.winding(t, found)
	restarted := found.Add(drainBound)
	back := restarted.Add(time.Minute)

	for _, at := range []time.Time{found, found.Add(time.Minute), found.Add(drainBound - time.Second)} {
		harness.now = at
		reading := harness.check(t)
		if reading.Stalled() || !strings.Contains(reading.Silence.Explains, "winding down to move onto a newly installed build") {
			t.Fatalf("Check() at %s = %+v, want no stall, accounted for by the wind-down", at, reading)
		}
	}
	harness.restarting(t, restarted, drain)
	harness.now = restarted.Add(30 * time.Second)
	if reading := harness.check(t); reading.Stalled() || !strings.Contains(reading.Silence.Explains, "to restart onto a newly installed build") {
		t.Fatalf("Check() = %+v, want no stall while the scheduler restarts", reading)
	}
	if err := harness.watch.Record(runstate.WatchTransition{
		SchemaVersion: runstate.WatchSchemaVersion, ProductID: "yoyodyne", SessionID: nextSession,
		State: runstate.WatchWatching, At: back, Reason: "watching the backlog until stopped",
	}); err != nil {
		t.Fatalf("Record() error = %v", err)
	}
	// Within the first pulls of the session on the new build, whether the
	// reading is the session's own, before its first pull, or a sweep's.
	harness.now = back.Add(time.Second)
	reading, err := harness.checker.CheckBeforePull(t.Context(), time.Time{})
	if err != nil || reading.Stalled() {
		t.Fatalf("CheckBeforePull() = %+v, %v, want no stall before the new session's first pull", reading, err)
	}
	harness.now = back.Add(2 * time.Minute)
	if reading := harness.check(t); reading.Stalled() {
		t.Fatalf("Check() = %+v, want no stall within the new session's first pulls", reading)
	}
	if events := harness.recorded(t); len(events) != 0 {
		t.Fatalf("List() = %+v, want no stall recorded across the move", events)
	}
}

// A move that runs past its own limit is a stall again, and the stall says the
// move overran: a wind-down past its bound and the restart that follows it,
// or a restart nothing came back from.
func TestABuildMovePastItsLimitIsAStallThatSaysSo(t *testing.T) {
	t.Parallel()

	t.Run("still winding down", func(t *testing.T) {
		t.Parallel()
		harness := newHarness(t)
		harness.watched(t, runstate.WatchWatching, "watching the backlog until stopped", moment)
		harness.ready(1)
		found := moment.Add(time.Minute)
		harness.winding(t, found)
		limit := found.Add(drainBound + readmodel.BuildMoveRestartGrace)

		harness.now = limit.Add(-time.Second)
		if reading := harness.check(t); reading.Stalled() {
			t.Fatalf("Check() = %+v, want no stall a moment inside the move's limit", reading)
		}
		harness.now = limit
		reading := harness.check(t)
		if reading.Opened == nil || !reading.Opened.Since.Equal(found) {
			t.Fatalf("Check() = %+v, want a stall opened at the move's limit, dated from the wind-down", reading)
		}
		if chooser := reading.Opened.Chooser; !strings.Contains(chooser, "was to be on it by") || !strings.Contains(chooser, "is still winding down") {
			t.Fatalf("chooser = %q, want the stall to say the move overran its limit", chooser)
		}
	})

	t.Run("stopped to restart", func(t *testing.T) {
		t.Parallel()
		harness := newHarness(t)
		harness.watched(t, runstate.WatchWatching, "watching the backlog until stopped", moment)
		harness.ready(1)
		found := moment.Add(time.Minute)
		drain := harness.winding(t, found)
		stopped := found.Add(2 * time.Minute)
		harness.restarting(t, stopped, drain)

		harness.now = stopped.Add(readmodel.BuildMoveRestartGrace - time.Second)
		if reading := harness.check(t); reading.Stalled() {
			t.Fatalf("Check() = %+v, want no stall while the restart is within its grace", reading)
		}
		// Past the grace, and past the threshold since the scheduler last
		// counted a slot held.
		harness.now = found.Add(readmodel.DefaultStallThreshold + time.Minute)
		reading := harness.check(t)
		if reading.Opened == nil {
			t.Fatalf("Check() = %+v, want a stall once the restart overran", reading)
		}
		if chooser := reading.Opened.Chooser; !strings.Contains(chooser, "was to be back by") || !strings.Contains(chooser, "no session on the new build has written anything since") {
			t.Fatalf("chooser = %q, want the stall to say the restart overran its limit", chooser)
		}
	})
}

// Ready work waiting with no move onto a new build is still a stall, and the
// stall says nothing about a move.
func TestReadyWorkWaitingWithNoBuildMoveIsStillAStall(t *testing.T) {
	t.Parallel()

	harness := newHarness(t)
	harness.watched(t, runstate.WatchWatching, "watching the backlog until stopped", moment)
	harness.ready(1)
	waiting := moment.Add(time.Minute)
	harness.leftEmpty(t, watchSession, waiting, false)

	harness.now = waiting.Add(readmodel.DefaultStallThreshold)
	reading := harness.check(t)
	if reading.Opened == nil || !reading.Opened.Since.Equal(waiting) {
		t.Fatalf("Check() = %+v, want a stall since %s", reading, waiting)
	}
	if reading.Silence.MoveOverran != "" || strings.Contains(reading.Opened.Chooser, "build") {
		t.Fatalf("reading = %+v, want no move named on a stall with no move", reading)
	}
}
