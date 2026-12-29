package health

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// waitDecisions is the triage record of one item: the development manager
// decided to wait on named work about its stopped run.
type waitDecisions map[string]runstate.TriageCounters

func (d waitDecisions) Counters(workItemID string) (runstate.TriageCounters, error) {
	return d[workItemID], nil
}

// The factory health check reads a stoppage the development manager decided
// to wait on named work for as the other surfaces do, out of the one listing of
// every item its reading makes: once that work has closed, it says so, when, and
// that her decision is owed; while it is open, the wait stands; and work the
// listing does not hold is said to be unreadable, naming it, with nothing about
// what was or was not connected to it. The yoyodyne-ifd.435.20 shape is the one
// tested.
func TestTheHealthCheckSaysWhetherTheWorkAStoppageWaitsOnHasClosed(t *testing.T) {
	t.Parallel()

	const item, waitsOn = "yoyodyne-ifd.435.20", "yoyodyne-ifd.435.20.1"
	closedAt := time.Date(2026, 10, 17, 18, 30, 0, 0, time.UTC)
	stoppedAt := observedAt.Add(-48 * time.Hour)
	stopped := run("run-a55ad7d7", item)
	stopped.Status, stopped.CompletedAt, stopped.UpdatedAt = runstate.StatusFailed, &stoppedAt, stoppedAt
	stopped.Branch, stopped.WorktreePath = "yoyodyne/"+item+"/a55ad7d7", "/state/worktrees/run-a55ad7d7"
	stopped.Blocker = "Yoyodyne stopped this item: a configured check still failed after every permitted attempt."
	decisions := waitDecisions{item: {WorkItemID: item, Decisions: []runstate.TriageDecision{
		{Decision: runstate.TriageDecisionWait, RunID: stopped.RunID, DecidedAt: stoppedAt.Add(time.Hour), WaitsOn: waitsOn},
	}}}
	held := beads.WorkItem{ID: item, Title: "the loopback sandbox", Status: "blocked"}

	needs := func(t *testing.T, tracker trackerOf) string {
		t.Helper()
		observer, _ := whole(t)
		services := observer.standing(context.Background()).Services
		sources := readmodel.Sources{Runs: fakeRuns{}, Stoppages: stoppedRuns{stopped}, Decisions: decisions, Tracker: tracker,
			TrackerTimeout: time.Minute, Capacity: 2, Now: func() time.Time { return observedAt }}
		observer.Standing = func(ctx context.Context) readmodel.Standing {
			standing := readmodel.ReadStanding(ctx, sources)
			standing.Services = services
			return standing
		}
		observation := observer.Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)
		held := find(t, observation, "yoyodyne/run-a55ad7d7/held-after-stoppage")
		if strings.Contains(held.Needs, "wired to read the tracker") {
			t.Fatalf("held stoppage needs %q, want nothing said about wiring the tracker", held.Needs)
		}
		return held.Needs
	}

	t.Run("closed", func(t *testing.T) {
		t.Parallel()
		said := needs(t, trackerOf{"blocked": {held}, "closed": {{ID: waitsOn, Status: "closed", ClosedAt: closedAt}}})
		for _, want := range []string{
			waitsOn + ", the work the development manager was waiting on, closed " + closedAt.Local().Format("2006-01-02 15:04 MST"),
			"that wait is over and the stoppage needs her decision",
		} {
			if !strings.Contains(said, want) {
				t.Fatalf("held stoppage needs %q, want it to say %q", said, want)
			}
		}
		if strings.Contains(said, "could not be read") || strings.Contains(said, "decided to wait on") {
			t.Fatalf("held stoppage needs %q, want it saying the wait is over rather than that it may stand", said)
		}
	})
	t.Run("open", func(t *testing.T) {
		t.Parallel()
		said := needs(t, trackerOf{"blocked": {held}, "in_progress": {{ID: waitsOn, Status: "in_progress"}}})
		if !strings.Contains(said, "decided to wait on "+waitsOn) || !strings.Contains(said, "once it is closed") ||
			strings.Contains(said, "could not be read") {
			t.Fatalf("held stoppage needs %q, want the wait standing, as the other surfaces say it", said)
		}
	})
	t.Run("not in the listing", func(t *testing.T) {
		t.Parallel()
		said := needs(t, trackerOf{"blocked": {held}})
		for _, want := range []string{"whether " + waitsOn + " is closed could not be read", "its latest listing of every item has no " + waitsOn,
			"cannot say whether that wait still stands"} {
			if !strings.Contains(said, want) {
				t.Fatalf("held stoppage needs %q, want it to say %q", said, want)
			}
		}
	})
}
