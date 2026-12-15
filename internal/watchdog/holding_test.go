package watchdog

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The stall check reads a session that never recorded stopping as stopped
// where it can ask who holds the watch (readmodel.SessionsAsTheyStand), so a
// session that died winding down for a move onto a new build is not named as
// the session choosing work, or as a move stuck past its limit.

// diedWinding is a product whose session watchSession wound down for a move
// onto a new build long past the move's limit, and wrote nothing since, with
// one item ready. It returns the moment of the reading.
func diedWinding(t *testing.T) (*harness, time.Time) {
	t.Helper()
	h := newHarness(t)
	h.ready(1)
	found := moment.Add(time.Hour)
	h.winding(t, found)
	return h, found.Add(drainBound + readmodel.BuildMoveRestartGrace + 3*time.Hour)
}

func openedChooser(t *testing.T, h *harness) string {
	t.Helper()
	reading := h.check(t)
	if reading.Opened == nil {
		t.Fatalf("Check() = %+v, want a stall over the ready item", reading)
	}
	return reading.Opened.Chooser
}

func TestAStaleSessionBesideALiveOneIsNotNamedByTheStallCheck(t *testing.T) {
	t.Parallel()

	// The log alone names the dead session's move as what went wrong.
	h, now := diedWinding(t)
	h.watchedAs(t, nextSession, moment)
	h.now = now
	if chooser := openedChooser(t, h); !strings.Contains(chooser, "is still winding down") {
		t.Fatalf("log alone: chooser = %q, want the dead session read as still winding down", chooser)
	}

	h, now = diedWinding(t)
	// The live session's own line is older than the dead one's: a session
	// watching with nothing new to say writes nothing.
	h.watchedAs(t, nextSession, moment)
	h.hold(t, nextSession, time.Time{})
	h.checker.WatchHolding = h.watch
	h.now = now
	chooser := openedChooser(t, h)
	if strings.Contains(chooser, "winding down") || strings.Contains(chooser, "never recorded stopping") {
		t.Fatalf("chooser = %q, want neither the dead session nor its move named", chooser)
	}
	if !strings.Contains(chooser, "the session choosing work last recorded watching at") {
		t.Fatalf("chooser = %q, want the live session named as the one choosing work", chooser)
	}
}

func TestAStaleSessionAloneIsNamedAsNoSessionRunningByTheStallCheck(t *testing.T) {
	t.Parallel()

	h, now := diedWinding(t)
	h.checker.WatchHolding = h.watch
	h.now = now
	chooser := openedChooser(t, h)
	if strings.Contains(chooser, "winding down") || strings.Contains(chooser, "said nothing since") {
		t.Fatalf("chooser = %q, want the dead session not read as still watching", chooser)
	}
	if !strings.Contains(chooser, "no watch session is running; the last one, "+watchSession) || !strings.Contains(chooser, "never recorded stopping") {
		t.Fatalf("chooser = %q, want no session running, naming the last one and that it never recorded stopping", chooser)
	}
}

func TestASessionReallyPastItsLimitIsStillNamedByTheStallCheck(t *testing.T) {
	t.Parallel()

	h, now := diedWinding(t)
	// An older session that never stopped is the one read as gone.
	h.watchedAs(t, nextSession, moment)
	h.hold(t, watchSession, time.Time{})
	h.checker.WatchHolding = h.watch
	h.now = now
	if chooser := openedChooser(t, h); !strings.Contains(chooser, "is still winding down") {
		t.Fatalf("chooser = %q, want the session holding the watch named as still winding down past its limit", chooser)
	}
}

// watchedAs records session saying it is watching at at.
func (h *harness) watchedAs(t *testing.T, session string, at time.Time) {
	t.Helper()
	if err := h.watch.Record(runstate.WatchTransition{
		SchemaVersion: runstate.WatchSchemaVersion, ProductID: "yoyodyne", SessionID: session,
		State: runstate.WatchWatching, At: at, Reason: "watching the backlog until stopped",
	}); err != nil {
		t.Fatalf("Record() error = %v", err)
	}
}
