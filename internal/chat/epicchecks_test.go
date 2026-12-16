package chat

import (
	"context"
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

type fakeEpicChecks struct {
	said map[string]string
	err  error
}

func (f fakeEpicChecks) ChecksOf(epic string) (string, error) { return f.said[epic], f.err }

// A read of an epic by name gives what each check of the whole epic found after
// the item, outside the bound that cuts the front of its notes, so the findings a
// decision after a third failed check needs are there however long the notes have
// grown.
func TestAnEpicReadCarriesWhatEachCheckFoundWhenTheNotesAreCut(t *testing.T) {
	t.Parallel()
	const epicID = "yoyodyne-lssw"
	checks := "- check-1, made 2026-12-16 09:00 PST, read commit commit1 and found something missing, round 1 of correction: thing 1: missing piece 1\n" +
		"- check-2, made 2026-12-16 11:00 PST, read commit commit2 and found something missing, round 2 of correction: thing 2: missing piece 2\n" +
		"- check-3, made 2026-12-16 13:30 PST, read commit commit3 and found something missing, round 3 of correction: thing 3: missing piece 3"
	var notes strings.Builder
	for notes.Len() < 4*maxTrackerItemBytes {
		notes.WriteString("A member landed and the epic moved on.\n")
	}
	provider := &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "session-1", FinalText: trackerReply("Reading it.", `{"action":"read","id":"`+epicID+`"}`)},
		{SessionID: "session-1", FinalText: "Read."},
	}}
	options := testOptions(t, provider)
	options.Role, options.Agent = domain.RoleProductManager, string(domain.RoleProductManager)
	options.Tracker = &fakeTracker{items: map[string]beads.WorkItem{epicID: {ID: epicID, Title: "The documents epic", Status: "open", Priority: 1, IssueType: "epic", Notes: notes.String()}}}
	options.EpicChecks = fakeEpicChecks{said: map[string]string{epicID: checks}}
	session := openTestSession(t, options)
	reply, err := session.Send(context.Background(), "What did the third check find?")
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if len(reply.Actions) != 1 || !reply.Actions[0].Applied {
		t.Fatalf("actions = %#v, want the read applied", reply.Actions)
	}
	detail := reply.Actions[0].Detail
	if !strings.Contains(detail, "checks of the whole epic, oldest first") || !strings.Contains(detail, checks) {
		t.Errorf("the read does not carry every check's findings:\n%s", detail[max(0, len(detail)-1500):])
	}
}

// A read of an item no check was made of says nothing of checks, and one whose
// checks could not be read says so rather than reading as none.
func TestAnItemReadSaysNothingOfChecksUnlessThereAreSome(t *testing.T) {
	t.Parallel()
	options := testOptions(t, &fakeBackend{})
	options.EpicChecks = fakeEpicChecks{}
	if rendered := openTestSession(t, options).renderEpicChecks("yoyodyne-1"); rendered != "" {
		t.Errorf("an item with no checks gave %q", rendered)
	}
	options = testOptions(t, &fakeBackend{})
	options.EpicChecks = fakeEpicChecks{err: errors.New("the progress file is locked")}
	if rendered := openTestSession(t, options).renderEpicChecks("yoyodyne-1"); !strings.Contains(rendered, "could not be read, so treat them as unknown rather than none: the progress file is locked") {
		t.Errorf("an unreadable progress gave %q", rendered)
	}
}

// Checks longer than the read's bound are cut on a rune start, so the text the
// role is given stays valid however the findings are written.
func TestAnEpicReadCutsItsChecksOnARuneStart(t *testing.T) {
	t.Parallel()
	options := testOptions(t, &fakeBackend{})
	options.EpicChecks = fakeEpicChecks{said: map[string]string{"yoyodyne-ep": "- " + strings.Repeat("é", maxEpicChecksReadBytes)}}
	rendered := openTestSession(t, options).renderEpicChecks("yoyodyne-ep")
	if !utf8.ValidString(rendered) || !strings.Contains(rendered, "past this point is not given") {
		t.Errorf("the cut checks are not valid text ending in the cut's notice: %q", rendered[max(0, len(rendered)-80):])
	}
}
