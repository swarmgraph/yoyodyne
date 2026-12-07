package readmodel

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicwake"
)

// carriedFixture is the epic fixture with one more member, held for the
// conversation of the role given, and the items the tracker lists for it.
func carriedFixture(t *testing.T, member string, role domain.AgentRole, extra ...beads.WorkItem) (string, Sources, statusTracker) {
	t.Helper()
	root, sources := epicFixture(t)
	if _, err := operatorOf(t, root).Add(askedEpic, member, moment); err != nil {
		t.Fatal(err)
	}
	tracker := sources.Tracker.(statusTracker)
	carried := beads.WorkItem{ID: member, Title: "Carried " + member, Description: "Text of " + member, Status: "open",
		Executor: domain.ConversationWith(role)}
	for _, item := range extra {
		if item.ID == member {
			carried.Dependencies = item.Dependencies
		}
	}
	tracker.byStatus["open"] = append(tracker.byStatus["open"], carried)
	for _, item := range extra {
		if item.ID != member {
			tracker.byStatus[item.Status] = append(tracker.byStatus[item.Status], item)
		}
	}
	return root, sources, tracker
}

// close moves an item the tracker lists as open to closed.
func (s statusTracker) close(id string) {
	at := slices.IndexFunc(s.byStatus["open"], func(item beads.WorkItem) bool { return item.ID == id })
	item := s.byStatus["open"][at]
	s.byStatus["open"] = slices.Delete(s.byStatus["open"], at, at+1)
	item.Status = "closed"
	s.byStatus["closed"] = append(s.byStatus["closed"], item)
}

// memberWaits is every wait the fixture's epic has about the member.
func memberWaits(standing Standing, member string) []EpicWait {
	var waits []EpicWait
	for _, open := range standing.Epics.Open {
		for _, wait := range open.Waits {
			if open.WorkItemID == askedEpic && wait.WorkItemID == member {
				waits = append(waits, wait)
			}
		}
	}
	return waits
}

// eventsAbout is each step event the standing owes a role about the member.
func eventsAbout(standing Standing, member string) []epicwake.Event {
	var about []epicwake.Event
	for _, event := range stepEvents(standing) {
		if slices.Contains(event.Items, member) {
			about = append(about, event)
		}
	}
	return about
}

// passHourly reads the standing once an hour for the hours given, hands each
// reading's step events to the wake record as the scheduler's pull does, and
// records a pass of every role owed one, as a pass that settled nothing would.
// It fails where any reading owes a role a step about the member.
func passHourly(t *testing.T, root string, sources Sources, member string, hours int) {
	t.Helper()
	now := moment
	store, err := epicwake.Open(root, "yoyodyne", func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	for hour := range hours {
		standing := ReadStanding(context.Background(), sources)
		if about := eventsAbout(standing, member); len(about) > 0 {
			t.Fatalf("at hour %d, a step about %s is owed: %+v", hour, member, about)
		}
		due, err := store.Owed(stepEvents(standing))
		if err != nil {
			t.Fatal(err)
		}
		for role, owes := range due {
			for _, event := range owes.Events {
				if slices.Contains(event.Items, member) {
					t.Fatalf("at hour %d, a pass of the %s is due for %s: %+v", hour, role.Title(), member, event)
				}
			}
			if err := store.Woken(role, "pass-"+string(role)+"-"+now.String(), owes.Events); err != nil {
				t.Fatal(err)
			}
		}
		now = now.Add(time.Hour)
	}
}

// A member held for the development manager's conversation with two pieces
// broken out of it that are not finished is no role's step: over two hourly
// readings it starts no pass, it is not handed up to the Lead Product Manager,
// and status names it as waiting on those pieces. Once the last piece closes it
// is one step, the Lead Product Manager's, to close it.
func TestAParentHeldForAConversationWaitsOnItsPiecesAndThenIsHersToClose(t *testing.T) {
	t.Parallel()
	const parent = "yoyodyne-ep.5"
	pieces := []beads.WorkItem{
		{ID: "yoyodyne-pc.1", Title: "First piece", Description: "Text", Status: "open", Parent: parent},
		{ID: "yoyodyne-pc.2", Title: "Second piece", Description: "Text", Status: "open", Parent: parent},
	}
	root, sources, tracker := carriedFixture(t, parent, domain.RoleDevelopmentManager, pieces...)

	passHourly(t, root, sources, parent, 3)

	standing := ReadStanding(context.Background(), sources)
	waits := memberWaits(standing, parent)
	if len(waits) != 1 || waits[0].Owner != MoverNobody || waits[0].NotTaken != nil {
		t.Fatalf("waits = %+v, want one wait owned by nobody and never raised", waits)
	}
	for _, want := range []string{"First piece (yoyodyne-pc.1)", "Second piece (yoyodyne-pc.2)", "No role has a step on it"} {
		if !strings.Contains(waits[0].Says, want) {
			t.Fatalf("Says = %q, want it to name %q", waits[0].Says, want)
		}
	}
	if rendered := standing.RenderEpics(); !strings.Contains(rendered, "    "+waits[0].Says+"\n") {
		t.Fatalf("RenderEpics() does not name the wait on the pieces:\n%s", rendered)
	}

	// One piece closing still leaves the other named.
	tracker.close("yoyodyne-pc.1")
	standing = ReadStanding(context.Background(), sources)
	if waits := memberWaits(standing, parent); len(waits) != 1 || waits[0].Owner != MoverNobody ||
		strings.Contains(waits[0].Says, "yoyodyne-pc.1") || !strings.Contains(waits[0].Says, "yoyodyne-pc.2") {
		t.Fatalf("with one piece open, waits = %+v", waits)
	}

	tracker.close("yoyodyne-pc.2")
	standing = ReadStanding(context.Background(), sources)
	waits = memberWaits(standing, parent)
	if len(waits) != 1 || waits[0].Owner != MoverProductManager || !strings.Contains(waits[0].Says, "to close") {
		t.Fatalf("with every piece closed, waits = %+v, want one step, the Lead Product Manager's, to close it", waits)
	}
	events := eventsAbout(standing, parent)
	if len(events) != 1 || events[0].Role != domain.RoleProductManager {
		t.Fatalf("events = %+v, want one, waking the Lead Product Manager", events)
	}
}

// A member held for the architect's conversation that depends on an open item
// starts no pass until that item closes, and then wakes the architect, whose
// own work it still is.
func TestAMemberHeldForAConversationWaitsOnItsDependencyAndThenGoesBackToItsRole(t *testing.T) {
	t.Parallel()
	const member = "yoyodyne-ep.6"
	root, sources, tracker := carriedFixture(t, member, domain.RoleArchitect, beads.WorkItem{ID: member,
		Dependencies: []beads.Dependency{{ID: "yoyodyne-dep", Type: beads.BlocksDependency}}})

	passHourly(t, root, sources, member, 3)

	standing := ReadStanding(context.Background(), sources)
	waits := memberWaits(standing, member)
	if len(waits) != 1 || waits[0].Owner != MoverNobody || !strings.Contains(waits[0].Says, "Read the file (yoyodyne-dep)") ||
		!strings.Contains(waits[0].Says, "no role has a step on it until that is finished") {
		t.Fatalf("waits = %+v, want one owned by nobody naming the dependency", waits)
	}

	tracker.close("yoyodyne-dep")
	standing = ReadStanding(context.Background(), sources)
	waits = memberWaits(standing, member)
	if len(waits) != 1 || waits[0].Owner != MoverOf(domain.RoleArchitect) {
		t.Fatalf("with the dependency closed, waits = %+v, want one, the architect's", waits)
	}
	events := eventsAbout(standing, member)
	if len(events) != 1 || events[0].Role != domain.RoleArchitect {
		t.Fatalf("events = %+v, want one, waking the architect", events)
	}
}

// A member held for a role's conversation with nothing unfinished to wait on is
// that role's step, as it always was.
func TestAMemberHeldForAConversationWithNothingToWaitOnIsItsRolesStep(t *testing.T) {
	t.Parallel()
	const member = "yoyodyne-ep.7"
	_, sources, _ := carriedFixture(t, member, domain.RoleDevelopmentManager)
	standing := ReadStanding(context.Background(), sources)
	waits := memberWaits(standing, member)
	if len(waits) != 1 || waits[0].Owner != MoverOf(domain.RoleDevelopmentManager) {
		t.Fatalf("waits = %+v, want one, the development manager's", waits)
	}
	if events := eventsAbout(standing, member); len(events) != 1 || events[0].Role != domain.RoleDevelopmentManager {
		t.Fatalf("events = %+v, want one, waking the development manager", events)
	}
}
