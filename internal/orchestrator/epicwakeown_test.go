package orchestrator

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicwake"
)

const namedMember = "yoyodyne-member"

func namedFirstEvent() epicwake.Event {
	return epicwake.Event{Key: epicwake.PassFirstEvent + namedMember + ":development-manager:x", Role: domain.RoleDevelopmentManager,
		Namings: []epicprogress.Naming{epicNaming}, Items: []string{namedMember},
		Says: "epic " + namedEpic + ": " + namedMember + " was named first for the development manager's next pass: release the held revisions"}
}

// In a factory where nothing else happens, an item of an open epic named first
// for the development manager starts her pass, and a pass that took it ends the
// request, as any pass of hers that took a named item does.
func TestAnItemNamedFirstWakesItsRoleAndAPassThatTookItEndsTheRequest(t *testing.T) {
	t.Parallel()
	b := newWakeBench(t)
	notes := &firstNotes{}
	b.trigger.ItemNotes = notes
	b.role.actedOn = []string{namedMember}
	b.owe(namedFirstEvent())
	if woken := b.pull(recurringNow); len(woken) != 0 {
		t.Fatalf("woke %v before the ten minutes of gathering", woken)
	}
	if woken := b.pull(recurringNow.Add(epicwake.Gather)); !slices.Equal(woken, []domain.AgentRole{domain.RoleDevelopmentManager}) {
		t.Fatalf("woke %v; want the development manager once", woken)
	}
	message := b.role.messages[0]
	if !strings.Contains(message, "release the held revisions") || !strings.Contains(message, "a step only your role can take") {
		t.Fatalf("the pass was told:\n%s", message)
	}
	if ended := notes.ended[namedMember]; !strings.HasPrefix(ended, "development-manager: Taken first by the development manager's pass") {
		t.Fatalf("ended = %v; want the request on %s ended by the pass that took it", notes.ended, namedMember)
	}
}

// A pass that leaves the item is followed by one more an hour later, and after
// that the step is on status as the development manager's problem: it never
// goes to the Lead Product Manager, and no pass starts for it again.
func TestAnItemNamedFirstThatPassesLeaveGoesToStatusAsItsRolesProblem(t *testing.T) {
	t.Parallel()
	b := newWakeBench(t)
	notes := &firstNotes{}
	b.trigger.ItemNotes = notes
	b.owe(namedFirstEvent())
	b.pull(recurringNow)
	woken := b.day(recurringNow.Add(epicwake.Gather), 12*time.Hour)
	if woken[domain.RoleDevelopmentManager] != epicwake.PassesBeforeMoving || len(woken) != 1 {
		t.Fatalf("passes over twelve hours = %v; want %d of the development manager's and nobody else's", woken, epicwake.PassesBeforeMoving)
	}
	if len(notes.ended) != 0 {
		t.Fatalf("ended = %v; want the request kept, because no pass took the item", notes.ended)
	}
	record, err := epicwake.Read(b.root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	if raised := record.Raised(); len(raised) != 1 || raised[0].Role != domain.RoleDevelopmentManager || raised[0].From != "" {
		t.Fatalf("raised = %+v; want the step on status as the development manager's", raised)
	}
}

// A revision held for the development manager wakes her with the list of held
// revisions her recurring pass is given, so she can decide it in that pass.
func TestARevisionHeldForTheDevelopmentManagerWakesHerWithTheRevision(t *testing.T) {
	t.Parallel()
	b := newWakeBench(t)
	b.source.held = "## Documents held for your decision\n\n- document placing-documents (chat-arch/document-5800.1)"
	b.owe(epicwake.Event{Key: epicwake.HeldForDevelopmentManagerEvent + "chat-arch/document-5800.1", Role: domain.RoleDevelopmentManager,
		Namings: []epicprogress.Naming{epicNaming}, Says: "epic " + namedEpic + ": document placing-documents is held for you"})
	b.pull(recurringNow)
	if woken := b.pull(recurringNow.Add(epicwake.Gather)); !slices.Equal(woken, []domain.AgentRole{domain.RoleDevelopmentManager}) {
		t.Fatalf("woke %v; want the development manager", woken)
	}
	if message := b.role.messages[0]; !strings.Contains(message, "Documents held for your decision") || !strings.Contains(message, "chat-arch/document-5800.1") {
		t.Fatalf("the pass was not given the held revision:\n%s", message)
	}
}
