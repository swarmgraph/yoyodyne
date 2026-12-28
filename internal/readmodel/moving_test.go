package readmodel

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/teamclaim"
)

type movingRecord struct{ moving *runstate.Moving }

func (m movingRecord) Underway() (runstate.Moving, bool, error) {
	if m.moving == nil {
		return runstate.Moving{}, false, nil
	}
	return *m.moving, true, nil
}

// While the state is being moved to the new home, the banner every surface
// prints above the four lines says so, ahead of the team pause, and the
// reading goes on carrying everything else the state holds; with a provider
// pause standing too, both are said; with no move under way nothing is said.
func TestTheBannerSaysAMoveToTheNewHomeIsUnderWay(t *testing.T) {
	t.Parallel()
	moving := runstate.Moving{Phase: runstate.MovingDraining, CreatedBy: runstate.MovingSupervisor{ProductID: "alpha", Process: 4242},
		CreatedAt: time.Date(2026, 12, 25, 18, 0, 0, 0, time.UTC), DrainLimit: 2 * time.Hour}
	read := func(record Moving, provider ProviderOutages) Standing {
		sources := quietSources()
		sources.ProviderOutages = provider
		sources.Runs = indexedRuns{fakeRuns{recorded: []runstate.State{waitingRun(41, "item-one", "Recorded title one")}}}
		sources.TeamPause = fetchedTeamPause{pause: teamclaim.Pause{SetBy: "mason", Factory: "yoyodyne on alpha", SetAt: moving.CreatedAt}, set: true}
		sources.Moving = record
		return ReadStanding(context.Background(), sources)
	}

	underway := read(movingRecord{moving: &moving}, nil)
	if underway.Moving == nil || underway.Moving.CreatedBy.ProductID != "alpha" {
		t.Fatalf("moving = %#v, want the move alpha's supervisor began", underway.Moving)
	}
	if !strings.Contains(underway.RenderBanner(), runstate.MovingReason) || !strings.Contains(underway.RenderBrief(), runstate.MovingReason) {
		t.Fatalf("banner does not say the move:\n%s", underway.RenderBanner())
	}
	// Everything else the state holds is still read: the team pause, and the
	// run waiting for a person to merge it, which stays on the list of what
	// waits on a person.
	if underway.TeamPause == nil || len(underway.NeedsHuman) == 0 || underway.NeedsHuman[0].WorkItemID != "item-one" {
		t.Fatalf("the rest of the reading was dropped during the move: team pause %v, needs a person %d", underway.TeamPause != nil, len(underway.NeedsHuman))
	}
	if none := read(movingRecord{}, nil); none.Moving != nil || strings.Contains(none.RenderBanner(), runstate.MovingReason) {
		t.Fatalf("no move: moving = %#v, banner %q; want nothing said about one", none.Moving, none.RenderBanner())
	}

	away := fakeOutages{outage: expiredLogin(), away: true}
	alone := read(movingRecord{}, away).Paused
	both := read(movingRecord{moving: &moving}, away)
	want := strings.TrimSuffix(alone, ".") + "; " + moving.Says()
	if alone == "" || both.Paused != want {
		t.Fatalf("banner with a provider pause and a move = %q, want %q", both.Paused, want)
	}
	for _, rendered := range []string{both.RenderBanner(), both.RenderBrief()} {
		if !strings.Contains(rendered, "The provider is not authenticated") || !strings.Contains(rendered, runstate.MovingReason) {
			t.Fatalf("rendered = %q, want both the provider pause and the move said", rendered)
		}
	}
}

// A slot left empty for the move to the new home is not idleness: the stretch
// the review of unmet goals is woken by begins at the first account after it.
func TestTheMoveToTheNewHomeIsNotCountedAsIdleTime(t *testing.T) {
	t.Parallel()
	account := func(at time.Time, reason string) runstate.WatchTransition {
		return runstate.WatchTransition{SessionID: "watch-1", State: runstate.WatchWatching, At: at,
			EmptySlots: &runstate.EmptySlots{Cause: ownership.EmptySlotRule, Reason: reason, Slots: []int{1}, Since: at, At: at}}
	}
	began := moment.Add(-3 * time.Hour)
	during := []runstate.WatchTransition{account(began, runstate.MovingReason+": it began")}
	if stretch, standing := CurrentIdleStretch(during); standing {
		t.Fatalf("CurrentIdleStretch() during the move = %+v, want none", stretch)
	}
	after := began.Add(2 * time.Hour)
	stretch, standing := CurrentIdleStretch(append(during, account(after, "a rule keeps the work out")))
	if !standing || !stretch.Since.Equal(after) {
		t.Fatalf("CurrentIdleStretch() after the move = %+v, %t; want it counted from %s", stretch, standing, after)
	}
}
