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
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// namedFirstFor is an open item named first for role's next pass.
func namedFirstFor(id string, role domain.AgentRole) beads.WorkItem {
	return beads.WorkItem{ID: id, Title: "Place the documents", Status: "open", PassFirst: &beads.PassFirst{
		Role: role, By: domain.RoleProductManager, At: moment, Reason: "the held revisions are all that stops it",
	}}
}

// heldRevision is a conversation of the architect's holding one revision for
// the development manager that answers the item.
func heldRevision(answers string) runstate.Conversation {
	return runstate.Conversation{ConversationID: "chat-arch", Role: domain.RoleArchitect, PendingWrites: []runstate.PendingWrite{{
		ID: "document-5800.1", Action: "revise", Artifact: "placing-documents", Body: "# Placing", Reason: "the revision", Answers: []string{answers},
		ReturnsHold: &runstate.DocumentReturnsHold{HeldAt: moment, Why: "it was not written against a newer copy"},
	}}}
}

// In a factory where nothing else happens in any epic, an item of an open epic
// named first for the development manager or the architect wakes that role, and
// a revision held for the development manager that answers an item of an open
// epic wakes her. Neither wakes anybody for an item outside the open epics, a
// closed item, or a request already ended, or once she has decided the revision.
func TestNamingFirstAndAHeldRevisionWakeTheirRoleInAQuietFactory(t *testing.T) {
	t.Parallel()
	record, view := wakeRecords(t)
	closed := namedFirstFor("yoyodyne-ep.1", domain.RoleArchitect)
	closed.Status = "closed"
	quiet := &Epics{
		namedFirst: []beads.WorkItem{
			namedFirstFor("yoyodyne-ep.1", domain.RoleDevelopmentManager),
			namedFirstFor("yoyodyne-done.1", domain.RoleArchitect),
			namedFirstFor("yoyodyne-outside", domain.RoleDevelopmentManager),
			closed,
		},
		documentsHeld: HeldDocuments([]runstate.Conversation{heldRevision("yoyodyne-ep.1"), heldRevision("yoyodyne-outside")}, nil),
	}
	events := EpicWakeEvents(quiet, record, view, nil, nil)
	if len(events) != 3 {
		t.Fatalf("events = %+v; want the two named first inside an open epic and the one held revision that answers a member", events)
	}
	dm, arch, held := events[0], events[1], events[2]
	if dm.Role != domain.RoleDevelopmentManager || !strings.HasPrefix(dm.Key, epicwake.PassFirstEvent+"yoyodyne-ep.1:") || dm.Item() != "yoyodyne-ep.1" ||
		len(dm.Namings) != 1 || dm.Namings[0].WorkItemID != "yoyodyne-ep" || !dm.OwnRoleOnly() ||
		!strings.Contains(dm.Says, "named first for the development manager's next pass by the Lead Product Manager") ||
		!strings.Contains(dm.Says, "the held revisions are all that stops it") {
		t.Fatalf("event = %+v; want the development manager's, about the member, saying who named it and why", dm)
	}
	if arch.Role != domain.RoleArchitect || arch.Item() != "yoyodyne-done.1" || arch.Namings[0].WorkItemID != "yoyodyne-done" {
		t.Fatalf("event = %+v; want the architect's, about the delivered epic's member", arch)
	}
	if held.Role != domain.RoleDevelopmentManager || held.Key != epicwake.HeldForDevelopmentManagerEvent+"chat-arch/document-5800.1" ||
		held.Item() != "yoyodyne-ep.1" || held.OwnRoleOnly() ||
		!strings.Contains(held.Says, "held_document") || !strings.Contains(held.Says, "placing-documents") {
		t.Fatalf("event = %+v; want the held revision as the development manager's step, saying what to do", held)
	}

	// Named again later is a new step, so its count of passes starts over.
	again := namedFirstFor("yoyodyne-ep.1", domain.RoleDevelopmentManager)
	again.PassFirst.At = moment.Add(time.Hour)
	if renamed := EpicWakeEvents(&Epics{namedFirst: []beads.WorkItem{again}}, record, view, nil, nil); len(renamed) != 1 || renamed[0].Key == dm.Key {
		t.Fatalf("events = %+v; want naming the item again to be a step of its own", renamed)
	}
	// Her decision ends the hold, and with it the event.
	decided := heldRevision("yoyodyne-ep.1")
	decided.PendingWrites[0].ReturnsHold.Decision = &runstate.DocumentReturnsDecision{Decision: runstate.DocumentReturnsDecline}
	if after := EpicWakeEvents(&Epics{documentsHeld: HeldDocuments([]runstate.Conversation{decided}, nil)}, record, view, nil, nil); len(after) != 0 {
		t.Fatalf("events = %+v; want nothing owed once the revision is decided", after)
	}
}

// The reading status makes carries the items named first, from the tracker, to
// the events, so a request on a member wakes its role from the same reading.
func TestTheStandingReadingCarriesAnItemNamedFirst(t *testing.T) {
	t.Parallel()
	_, sources := epicFixture(t)
	tracker := sources.Tracker.(statusTracker)
	open := tracker.byStatus["open"]
	open[0].PassFirst = namedFirstFor(open[0].ID, domain.RoleDevelopmentManager).PassFirst
	standing := ReadStanding(context.Background(), sources)
	if standing.Epics == nil {
		t.Fatal("epics were not read")
	}
	found := false
	for _, event := range EpicWakeEvents(standing.Epics, standing.Epics.record, standing.Epics.view, nil, nil) {
		found = found || (event.Role == domain.RoleDevelopmentManager && strings.HasPrefix(event.Key, epicwake.PassFirstEvent+open[0].ID+":"))
	}
	if !found {
		t.Fatalf("no event for %s, named first for the development manager", open[0].ID)
	}
}

// An item named first for the development manager that her passes left is put
// on status naming her, and not the Lead Product Manager, with what she has to do.
func TestAStepOnlyItsRoleCanTakeIsShownAsThatRolesProblem(t *testing.T) {
	t.Parallel()
	root, sources := epicFixture(t)
	now := moment
	store, err := epicwake.Open(root, "yoyodyne", func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	owed := []epicwake.Event{{Key: epicwake.PassFirstEvent + "yoyodyne-ep.3:development-manager:x", Role: domain.RoleDevelopmentManager,
		Items: []string{"yoyodyne-ep.3"}, Says: "epic yoyodyne-ep: yoyodyne-ep.3 was named first for the development manager's next pass: release the held revisions"}}
	for range 2 {
		due, err := store.Owed(owed)
		if err == nil && len(due[domain.RoleDevelopmentManager].Events) == 0 {
			now = now.Add(epicwake.Gather)
			due, err = store.Owed(owed)
		}
		if err != nil {
			t.Fatal(err)
		}
		if err := store.Woken(domain.RoleDevelopmentManager, "pass-"+now.String(), due[domain.RoleDevelopmentManager].Events); err != nil {
			t.Fatal(err)
		}
		now = now.Add(epicwake.Again)
	}
	if due, err := store.Owed(owed); err != nil || len(due) != 0 {
		t.Fatalf("due = %+v (%v); want no pass of any role after the bound", due, err)
	}
	rendered := ReadStanding(context.Background(), sources).RenderEpics()
	if !strings.Contains(rendered, "because 2 passes of the development manager ended without settling it: epic yoyodyne-ep: yoyodyne-ep.3 was named first for the development manager's next pass: release the held revisions") {
		t.Fatalf("status does not name the development manager's step:\n%s", rendered)
	}
	if strings.Contains(rendered, "passes of the Lead Product Manager") || strings.Contains(rendered, "send-back") {
		t.Fatalf("status names the Lead Product Manager or offers to send back a step that never moved up:\n%s", rendered)
	}
}

// A member carried in the architect's conversation whose revision is held for
// the development manager waits on her, worded as her list words it, and not on
// the architect: one step, hers, and one event for it, not a second for the same
// revision. Once she decides, it goes back to the architect's conversation.
func TestAMemberWhoseRevisionIsHeldWaitsOnTheDevelopmentManager(t *testing.T) {
	t.Parallel()
	const member = "yoyodyne-ep.5"
	_, sources, _ := carriedFixture(t, member, domain.RoleArchitect)
	held := heldRevision(member)
	sources.Conversations = fakeConversations{recorded: []runstate.Conversation{held}}

	standing := ReadStanding(context.Background(), sources)
	waits := memberWaits(standing, member)
	if len(waits) != 1 || waits[0].Owner != MoverDevelopmentManager ||
		!strings.Contains(waits[0].Says, "the development manager releases it for one reviewed run or declines it") ||
		!strings.Contains(waits[0].Says, "chat-arch/document-5800.1") {
		t.Fatalf("waits = %+v; want one, the development manager's, worded as her list words it", waits)
	}
	var about []epicwake.Event
	for _, event := range EpicWakeEvents(standing.Epics, standing.Epics.record, standing.Epics.view, nil, nil) {
		if slices.Contains(event.Items, member) || strings.HasPrefix(event.Key, epicwake.HeldForDevelopmentManagerEvent) {
			about = append(about, event)
		}
	}
	if len(about) != 1 || about[0].Role != domain.RoleDevelopmentManager ||
		about[0].Key != epicwake.HeldForDevelopmentManagerEvent+"chat-arch/document-5800.1" || about[0].Item() != member || about[0].OwnRoleOnly() {
		t.Fatalf("events = %+v; want one step of the development manager's, which moves up from her as her steps do", about)
	}

	held.PendingWrites[0].ReturnsHold.Decision = &runstate.DocumentReturnsDecision{Decision: runstate.DocumentReturnsRelease}
	sources.Conversations = fakeConversations{recorded: []runstate.Conversation{held}}
	if waits := memberWaits(ReadStanding(context.Background(), sources), member); len(waits) != 1 || waits[0].Owner != MoverArchitect {
		t.Fatalf("waits = %+v; want the member back with the architect once she decided", waits)
	}
}
