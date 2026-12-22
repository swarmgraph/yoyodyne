package readmodel

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backlog"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The reading at 16:55 PST on December 21, 2026: epic mode on, one member's
// run going and the other member waiting on it, the watch session idle, a free
// slot, and every ready item outside the named epic. One record the reading
// takes could not be read, which left the members uncounted. No list calls the
// free slot a stall, and the items outside the epic are said as held by epic
// mode, however many there are.
func TestARunGoingAndReadyWorkOnlyOutsideTheEpicsIsNoStall(t *testing.T) {
	t.Parallel()

	b := newStateBench(t)
	b.status(stateOne, "in_progress")
	b.inFlight = []runstate.State{{RunID: "run-going", WorkItemID: stateOne, Status: runstate.StatusRunning, StartedAt: hours(1), UpdatedAt: hours(2)}}
	b.set(stateTwo, func(item *beads.WorkItem) {
		item.Dependencies = []beads.Dependency{{ID: stateOne, Type: beads.BlocksDependency}}
	})
	outside := []string{stateOther}
	for i := 1; i <= 5; i++ {
		id := fmt.Sprintf("%s-%d", stateOther, i)
		b.items[id] = beads.WorkItem{ID: id, Title: "Title " + id, Description: "Text of " + id, Status: "open"}
		outside = append(outside, id)
	}
	b.ready = outside
	b.sources.Directives = fakeDirectives{fail: errors.New("directives.jsonl: permission denied")}
	b.sources.Sessions = fakeSessions{transitions: []runstate.WatchTransition{
		{SessionID: "watch-1", State: runstate.WatchWatching, At: moment.Add(-time.Hour)},
		{SessionID: "watch-1", State: runstate.WatchIdle, At: moment.Add(-30 * time.Minute)},
	}}

	standing := b.standing()
	if standing.Epics == nil || standing.Epics.ItemsProblem == "" {
		t.Fatalf("Epics = %+v, want the members left uncounted by what could not be read", standing.Epics)
	}
	if len(standing.Running) != 1 {
		t.Fatalf("Running = %+v, want the member's run going", standing.Running)
	}
	for list, said := range stallSaid(standing) {
		for _, unwanted := range stallWords {
			if strings.Contains(said, unwanted) {
				t.Errorf("%s says %q, want no stall named:\n%s", list, unwanted, said)
			}
		}
	}
	held := map[string]bool{}
	for _, refused := range standing.NotStartable {
		if refused.Kind == backlog.HeldOutsideEpics && strings.Contains(refused.Reason, outsideNamedEpics) {
			held[refused.WorkItemID] = true
		}
	}
	for _, id := range outside {
		if !held[id] {
			t.Errorf("%s is not said as held by epic mode: %+v", id, standing.NotStartable)
		}
	}
	want := fmt.Sprintf("%d are ready and held by epic mode: %s", len(outside), outsideNamedEpics)
	if !strings.Contains(standing.Render(), want) {
		t.Fatalf("Render() does not say %q:\n%s", want, standing.Render())
	}
}

// The gap at 17:13 PST on December 21, 2026: the watch session stopped to
// restart onto a new build, and the session replacing it holds the watch but
// has written nothing yet. An older session that died a month before without
// recording its stop is not spoken of; the latest session is, and its restart
// is said as a restart, not as work nobody is choosing.
func TestARestartOntoANewBuildIsSaidAsARestartNotAStall(t *testing.T) {
	t.Parallel()

	dead := diedWindingDown()
	restarted := []runstate.WatchTransition{
		dead,
		{SessionID: "watch-082f", State: runstate.WatchWatching, At: moment.Add(-3 * time.Hour)},
		{SessionID: "watch-082f", State: runstate.WatchStopped, Restarting: true, At: moment.Add(-time.Minute)},
	}
	lock := holdingSessions{fakeSessions: fakeSessions{transitions: restarted}, holder: "watch-0b17", held: true}

	standingNow := SessionsAsTheyStand(restarted, lock)
	if live := Live(standingNow); len(live) != 0 {
		t.Fatalf("live = %+v, want no session from before the restart read as running", live)
	}
	stall := WhyNothingStarts(Conditions{Sessions: held(standingNow...), Now: moment})
	if stall.Reason != ReasonRedeploying || strings.Contains(stall.Says, "watch-e691") {
		t.Fatalf("stall = %+v, want the restart onto the new build, naming no older session", stall)
	}

	sources := quietSources()
	ready := beads.WorkItem{ID: "item-ready", Title: "Ready work", Status: "open"}
	sources.Tracker = statusTracker{fakeTracker{byStatus: map[string][]beads.WorkItem{"open": {ready}}, ready: []beads.WorkItem{ready}}}
	sources.Sessions, sources.WatchHolding = lock, lock
	standing := ReadStanding(context.Background(), sources)
	if problems, needs := drainOverrunCounted(standing); problems != 0 || needs != 0 {
		t.Fatalf("factory problems %d, attention entries %d, want the month-old session in neither", problems, needs)
	}
	rendered := standing.Render()
	for _, unwanted := range []string{"nothing is choosing work", "watch-e691", "past its limit for winding down"} {
		if strings.Contains(rendered, unwanted) {
			t.Errorf("Render() says %q:\n%s", unwanted, rendered)
		}
	}
	if want := "1 is ready and held while the watch session restarts onto a new build: the watch session stopped to restart"; !strings.Contains(rendered, want) {
		t.Fatalf("Render() does not say %q:\n%s", want, rendered)
	}
}

// Where the lock cannot be asked, a session a later one followed is still read
// as stopped, and the latest session is read as the log has it.
func TestASessionALaterOneFollowedIsReadAsStoppedWhereTheLockCannotSettleIt(t *testing.T) {
	t.Parallel()

	dead := diedWindingDown()
	latest := runstate.WatchTransition{SessionID: "watch-8696", State: runstate.WatchIdle, At: moment.Add(-time.Minute)}
	log := []runstate.WatchTransition{dead, latest}
	for name, holding := range map[string]WatchHolding{
		"lock unreadable":       holdingSessions{fail: errors.New("lock refused")},
		"holder names nobody":   holdingSessions{held: true},
		"holder has not spoken": holdingSessions{holder: "watch-new1", held: true},
	} {
		live := Live(SessionsAsTheyStand(log, holding))
		if len(live) != 1 || live[0].SessionID != "watch-8696" {
			t.Fatalf("%s: live = %+v, want only the latest session", name, live)
		}
	}
}
