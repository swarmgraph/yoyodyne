package readmodel

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/epicwake"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
)

// holdDocument records a confirmed document epic mode refused, as the
// publishing path asks about it.
func holdDocument(t *testing.T, root, id, title, write string, owner domain.AgentRole, answers ...string) {
	t.Helper()
	decision := maystart.Ask(root, "yoyodyne", maystart.DocumentRun(maystart.PublishDocument, answers...).Of(maystart.Document{
		ID: id, Title: title, WriteID: write, ConfirmedAt: moment.Add(-24 * time.Hour), Owner: owner,
	}), moment)
	if decision.MayStart() || decision.NotKept != nil {
		t.Fatalf("the document %s was not kept as refused: %+v", id, decision)
	}
}

// A document kept waiting for the epics is listed on status with its title,
// the role that wrote it, the day it was confirmed and who has to act next: the
// writer until its pass after the wake ends, and the operator after that.
func TestStatusListsEachDocumentKeptWaitingWithWhoseMoveItIs(t *testing.T) {
	t.Parallel()
	root, sources := epicFixture(t)
	holdDocument(t, root, "d-arch", "Arch notes", "document-2.1", domain.RoleArchitect)
	holdDocument(t, root, "d-plan", "Plan notes", "document-2.2", domain.RoleProductManager, "yoyodyne-out")

	standing := ReadStanding(context.Background(), sources)
	held := standing.Epics.HeldDocuments
	if len(held) != 2 || held[0].DocumentID != "d-arch" || held[1].DocumentID != "d-plan" {
		t.Fatalf("HeldDocuments = %+v, want the two documents that serve no open epic", held)
	}
	day := moment.Add(-24 * time.Hour).Local().Format("2006-01-02")
	says := standing.RenderEpics()
	for _, want := range []string{
		"  Documents kept waiting for the epics, because each serves none of them: 2\n",
		fmt.Sprintf("    Arch notes (d-arch), written by the architect and confirmed on %s; waiting on the architect, to tie it to the epic member it serves, withdraw it, or leave it waiting\n", day),
		fmt.Sprintf("    Plan notes (d-plan), written by the Lead Product Manager and confirmed on %s; waiting on the Lead Product Manager, to ", day),
	} {
		if !strings.Contains(says, want) {
			t.Errorf("status does not say %q:\n%s", want, says)
		}
	}

	// The wake and the end of the pass it started make it the operator's.
	if err := maystart.DocumentsWoken(root, "yoyodyne", "pass-1", []maystart.DocumentKey{held[0].Key()}, moment); err != nil {
		t.Fatal(err)
	}
	if err := maystart.DocumentPassEnded(root, "yoyodyne", "pass-1", moment.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	standing = ReadStanding(context.Background(), sources)
	first := standing.Epics.HeldDocuments[0]
	if !first.Answer.Owner.IsOperator() || first.Answer.Reason != "own-hold" || !strings.Contains(first.Line, "; waiting on you: say whether to let it land now or keep it until epic mode ends") {
		t.Fatalf("after its writer's pass, the document reads %+v", first)
	}
	if second := standing.Epics.HeldDocuments[1]; second.Answer.Owner.IsOperator() {
		t.Fatalf("a document whose writer was not woken is the operator's: %+v", second)
	}

	// The page reads the same list from the same records.
	page, err := ReadHeldDocuments(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	if len(page) != 2 || page[0].Line != first.Line || page[1].Line != standing.Epics.HeldDocuments[1].Line {
		t.Fatalf("ReadHeldDocuments = %+v, want the list status shows", page)
	}
}

// Past ten, status names ten and counts the rest; with none, it says none.
func TestStatusNamesTenDocumentsKeptWaitingAndCountsTheRest(t *testing.T) {
	t.Parallel()
	root, sources := epicFixture(t)
	if says := ReadStanding(context.Background(), sources).RenderEpics(); !strings.Contains(says, "  Documents kept waiting for the epics: none\n") {
		t.Fatalf("status does not say none are kept waiting:\n%s", says)
	}
	for i := range 12 {
		holdDocument(t, root, fmt.Sprintf("d-%02d", i), fmt.Sprintf("Notes %02d", i), fmt.Sprintf("document-3.%d", i), domain.RoleArchitect)
	}
	says := ReadStanding(context.Background(), sources).RenderEpics()
	if !strings.Contains(says, "because each serves none of them: 12\n") || strings.Count(says, ", written by the architect") != MaxHeldDocumentsListed || !strings.Contains(says, "    and 2 more documents not named here\n") {
		t.Fatalf("status does not name ten and count two:\n%s", says)
	}
}

// The writer of a document kept waiting is owed one wake, which the wake's
// record on the document settles for good; a program manager's document wakes
// the Lead Product Manager, and the event lists the epic's members.
func TestADocumentKeptWaitingWakesItsWriterOnce(t *testing.T) {
	t.Parallel()
	root, sources := epicFixture(t)
	holdDocument(t, root, "d-arch", "Arch notes", "document-2.1", domain.RoleArchitect)
	holdDocument(t, root, "d-lane", "Lane notes", "document-2.2", domain.RoleProgramManager)
	events := func() []epicwake.Event {
		t.Helper()
		standing := ReadStanding(context.Background(), sources)
		record, err := epicscope.Read(root, "yoyodyne")
		if err != nil {
			t.Fatal(err)
		}
		view, err := epicprogress.Read(root, "yoyodyne", record)
		if err != nil {
			t.Fatal(err)
		}
		var held []epicwake.Event
		for _, event := range EpicWakeEvents(standing.Epics, record, view, nil, nil) {
			if strings.HasPrefix(event.Key, epicwake.HeldDocumentEvent) {
				held = append(held, event)
			}
		}
		return held
	}
	owed := events()
	if len(owed) != 2 {
		t.Fatalf("events = %+v, want one for each document", owed)
	}
	byKey := map[string]epicwake.Event{}
	for _, event := range owed {
		byKey[event.Key] = event
	}
	architect, lane := byKey["held-document:d-arch:document-2.1"], byKey["held-document:d-lane:document-2.2"]
	if architect.Role != domain.RoleArchitect || lane.Role != domain.RoleProductManager {
		t.Fatalf("the events wake %s and %s, want the architect and the Lead Product Manager", architect.Role, lane.Role)
	}
	if len(architect.Namings) != 1 || architect.Namings[0].WorkItemID != "yoyodyne-ep" || len(architect.Items) == 0 || !strings.Contains(architect.Says, "document-2.1 (Arch notes)") {
		t.Fatalf("the architect's event = %+v, want the open epic, its members and the document", architect)
	}
	if err := maystart.DocumentsWoken(root, "yoyodyne", "pass-1", []maystart.DocumentKey{{DocumentID: "d-arch", WriteID: "document-2.1"}}, moment); err != nil {
		t.Fatal(err)
	}
	if owed = events(); len(owed) != 1 || owed[0].Key != lane.Key {
		t.Fatalf("after the architect's wake, events = %+v, want only the other document's", owed)
	}
	// A document the operator answered to keep wakes nobody.
	operator, err := epicscope.ForOperator(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := operator.AnswerDocument(epicscope.DocumentAnswer{DocumentID: "d-lane", WriteID: "document-2.2", Choice: epicscope.DocumentKeep, By: epicscope.AnsweredBy, From: "terminal"}, moment); err != nil {
		t.Fatal(err)
	}
	if owed = events(); len(owed) != 0 {
		t.Fatalf("after the keep answer, events = %+v, want none", owed)
	}
}
