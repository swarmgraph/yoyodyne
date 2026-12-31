package readmodel

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// parkedBench is the shape of December 20, 2026: one member of the named epic
// parked until another item lands, the other member waiting on it through a
// blocking link, the item the parking names closed since, and developer slots
// that have had nothing to start since idleAt.
func parkedBench(t *testing.T, idleAt time.Time) *stateBench {
	t.Helper()
	b := newStateBench(t)
	b.set(stateOther, func(item *beads.WorkItem) { item.Status, item.ClosedAt = "closed", hours(2) })
	b.set(stateOne, func(item *beads.WorkItem) {
		item.Parking = domain.WorkItemParking("must follow " + stateOther + ", which has not landed")
		item.ParkedAt = hours(1)
	})
	b.set(stateTwo, func(item *beads.WorkItem) {
		item.Dependencies = []beads.Dependency{{ID: stateOne, Type: beads.BlocksDependency}}
	})
	b.sources.Now = func() time.Time { return hours(10) }
	b.sources.ParkedStallAfter = 30 * time.Minute
	b.sources.Sessions = fakeSessions{transitions: []runstate.WatchTransition{
		emptySlotNote("watch-1", idleAt, runstate.EmptySlots{Cleared: true, Ended: runstate.EmptySlotsNoReadyWork}),
	}}
	return b
}

// parkedStallEntry is the attention entry a stall on parked epic work is, if
// the reading has one.
func parkedStallEntry(standing Standing) (Attention, bool) {
	for _, entry := range standing.NeedsHuman {
		if entry.parkedStall() != nil {
			return entry, true
		}
	}
	return Attention{}, false
}

func TestEpicWorkHeldOnlyByAParkedMemberStallsTheFactoryAndWakesTheLeadProductManager(t *testing.T) {
	t.Parallel()

	b := parkedBench(t, hours(3))
	standing := b.standing()
	if standing.Epics == nil || len(standing.Epics.Open) != 1 {
		t.Fatalf("epics = %+v, want the one named epic", standing.Epics)
	}
	hold := standing.Epics.Open[0].ParkedHold
	if hold == nil || len(hold.Parked) != 1 || hold.PersonsStep != "" {
		t.Fatalf("ParkedHold = %+v, want the parked member alone holding the epic", hold)
	}
	holder := hold.Parked[0]
	if holder.WorkItemID != stateOne || holder.Holds != 1 || holder.ParkedAt == nil || !holder.ParkedAt.Equal(hours(1)) {
		t.Fatalf("parked holder = %+v, want %s holding the other member, parked at %v", holder, stateOne, hours(1))
	}
	if len(holder.ClosedSince) != 1 || holder.ClosedSince[0].WorkItemID != stateOther {
		t.Fatalf("closed since = %+v, want %s, which the reason names and which closed after the parking", holder.ClosedSince, stateOther)
	}

	slots := standing.EmptySlotsForEpics
	if slots == nil || slots.ParkedStall == nil {
		t.Fatalf("EmptySlotsForEpics = %+v, want the stall on parked work said under the free slots", slots)
	}
	said := slots.Says()
	for _, want := range []string{
		"The factory has stalled: developer slots have had nothing to start since",
		"past the limit of 30 minutes, and the work in the epics you named is held only by parked items",
		"in " + stateEpic + ", Title " + stateOne + " (" + stateOne + ") is parked since",
		"and holds 1 other member waiting on it",
		"Parked for: must follow " + stateOther + ", which has not landed",
		"Title " + stateOther + " (" + stateOther + "), which the reason names, has closed since",
	} {
		if !strings.Contains(said, want) {
			t.Errorf("Says() = %q, want it to contain %q", said, want)
		}
	}
	if strings.Contains(said, "This is not a problem") {
		t.Errorf("Says() = %q, want the stall said in place of no problem", said)
	}
	if slots.Said != said || standing.Epics.ParkedStall != slots.ParkedStall {
		t.Errorf("the stall is not the same on the epics and the free slots' line")
	}

	entry, found := parkedStallEntry(standing)
	if !found {
		t.Fatalf("attention = %+v, want an entry for the stall", standing.NeedsHuman)
	}
	if entry.Mover != MoverProductManager || entry.Label() != "factory stalled on parked work" || problemKindOf(entry) != ProblemStalled {
		t.Errorf("entry = %+v (%s, %s), want the Lead Product Manager's stall", entry, entry.Label(), problemKindOf(entry))
	}
	if !strings.Contains(entry.What(), stateOne) {
		t.Errorf("What() = %q, want the parked item named", entry.What())
	}

	events := EpicWakeEvents(standing.Epics, standing.Epics.record, standing.Epics.view, nil, nil)
	var woken bool
	for _, event := range events {
		if strings.HasPrefix(event.Key, ParkedStallEvent) {
			woken = event.Role == domain.RoleProductManager && len(event.Items) == 1 && event.Items[0] == stateOne
		}
	}
	if !woken {
		t.Errorf("events = %+v, want one waking the Lead Product Manager for the parked item", events)
	}
}

// The stall clears at the first reading after it no longer holds: a parked
// item released, the slots having something started into them, or the idle
// limit not yet reached.
func TestAStallOnParkedEpicWorkClears(t *testing.T) {
	t.Parallel()

	cleared := func(t *testing.T, standing Standing) {
		t.Helper()
		if standing.EmptySlotsForEpics != nil && standing.EmptySlotsForEpics.ParkedStall != nil {
			t.Errorf("free slots' line = %q, want no stall", standing.EmptySlotsForEpics.Says())
		}
		if standing.Epics != nil && standing.Epics.ParkedStall != nil {
			t.Errorf("epics carry a stall %+v, want none", standing.Epics.ParkedStall)
		}
		if entry, found := parkedStallEntry(standing); found {
			t.Errorf("attention carries %+v, want no stall", entry)
		}
		for _, event := range EpicWakeEvents(standing.Epics, standing.Epics.record, standing.Epics.view, nil, nil) {
			if strings.HasPrefix(event.Key, ParkedStallEvent) {
				t.Errorf("event %+v is owed, want none for a stall that has cleared", event)
			}
		}
	}

	t.Run("the parked member is released", func(t *testing.T) {
		t.Parallel()
		b := parkedBench(t, hours(3))
		b.set(stateOne, func(item *beads.WorkItem) { item.Parking, item.ParkedAt = "", time.Time{} })
		b.ready = []string{stateOne}
		standing := b.standing()
		if hold := standing.Epics.Open[0].ParkedHold; hold != nil {
			t.Errorf("ParkedHold = %+v, want none once released", hold)
		}
		cleared(t, standing)
	})
	t.Run("a developer run has started since", func(t *testing.T) {
		t.Parallel()
		b := parkedBench(t, hours(3))
		sessions := b.sources.Sessions.(fakeSessions)
		sessions.transitions = append(sessions.transitions,
			emptySlotNote("watch-1", hours(9), runstate.EmptySlots{Cleared: true, Ended: runstate.EmptySlotsFilled}))
		b.sources.Sessions = sessions
		cleared(t, b.standing())
	})
	t.Run("the slots have not been idle past the limit", func(t *testing.T) {
		t.Parallel()
		cleared(t, parkedBench(t, hours(10).Add(-10*time.Minute)).standing())
	})
}

// Parked work whose epic also waits on a step only a person can take raises no
// stall: releasing it starts nothing until the person acts, and the free
// slots' line says so.
func TestParkedEpicWorkAlsoHeldByAPersonsStepIsNotAStall(t *testing.T) {
	t.Parallel()

	b := parkedBench(t, hours(3))
	b.set(stateOne, func(item *beads.WorkItem) { item.Description = "human-gate: looked-at — the operator has looked\n" })
	standing := b.standing()
	hold := standing.Epics.Open[0].ParkedHold
	if hold == nil || hold.PersonsStep == "" {
		t.Fatalf("ParkedHold = %+v, want the parked work held with the person's step named", hold)
	}
	if _, found := parkedStallEntry(standing); found || standing.Epics.ParkedStall != nil {
		t.Fatalf("a stall was raised over parked work that waits on a person's step")
	}
	slots := standing.EmptySlotsForEpics
	if slots == nil {
		t.Fatalf("EmptySlotsForEpics = nil, want the free slots said")
	}
	for _, want := range []string{"also waits on a step only a person can take", "needs a step only a person can take"} {
		if !strings.Contains(slots.Says(), want) {
			t.Errorf("Says() = %q, want it to contain %q", slots.Says(), want)
		}
	}
}

// A member that waits on something no parking holds keeps the epic out of the
// stall, because something else will move it.
func TestAMemberWaitingOnUnparkedWorkKeepsTheEpicFromAParkedHold(t *testing.T) {
	t.Parallel()

	b := parkedBench(t, hours(3))
	b.set(stateOther, func(item *beads.WorkItem) { item.Status, item.ClosedAt = "in_progress", time.Time{} })
	b.set(stateTwo, func(item *beads.WorkItem) {
		item.Dependencies = append(item.Dependencies, beads.Dependency{ID: stateOther, Type: beads.BlocksDependency})
	})
	standing := b.standing()
	if hold := standing.Epics.Open[0].ParkedHold; hold != nil {
		t.Errorf("ParkedHold = %+v, want none while a member also waits on unparked work", hold)
	}
	if _, found := parkedStallEntry(standing); found {
		t.Errorf("a stall was raised while a member waits on unparked work")
	}
}

// The idle stretch ends at a developer run's start where the runs can say when
// one last started.
func TestTheIdleStretchForParkedWorkStartsAgainAtARunsStart(t *testing.T) {
	t.Parallel()

	sources := Sources{
		Sessions: fakeSessions{transitions: []runstate.WatchTransition{
			emptySlotNote("watch-1", hours(3), runstate.EmptySlots{Cleared: true, Ended: runstate.EmptySlotsNoReadyWork}),
		}},
		Runs: startedRuns{started: hours(8)},
	}
	since, idle, _ := idleSince(sources)
	if !idle || !since.Equal(hours(8)) {
		t.Fatalf("idleSince() = %v, %t; want the stretch counted from the run's start at %v", since, idle, hours(8))
	}
}

type startedRuns struct {
	fakeRuns
	started time.Time
}

func (s startedRuns) LastRunStartedSince(since time.Time) (time.Time, error) {
	if s.started.Before(since) {
		return time.Time{}, nil
	}
	return s.started, nil
}
