package readmodel

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
)

const rulesText = "# Operating rules\n\n## Rules\n\n- Nobody pays twice.\n- A loan is a fortnight.\n- A tool is returned clean.\n\n## Notes\n\nThe rules are short.\n"

// waitingTo is what waits to the second rule of a document holding rulesText.
func waitingTo(t *testing.T, failure error, changes ...WaitingChange) PassageWaiting {
	t.Helper()
	reading := linksFixture()
	reading.texts["rules"] = rulesText
	return ReadPassageWaiting(context.Background(), reading, "rules", "rules/2",
		func(context.Context, string, string) ([]byte, error) { return []byte(rulesText), nil },
		func(context.Context, string) ([]WaitingChange, error) { return changes, failure })
}

func revising(section, text string) WaitingChange {
	return WaitingChange{ID: "document-3.1", WriteID: "document-3.1", By: "Lead Product Manager", At: time.Date(2026, 12, 27, 18, 0, 0, 0, time.UTC),
		Action: string(artifact.WriteRevise), Section: section, Text: text, Why: "asked in chat"}
}

// A waiting revision is named where it changes the passage's words or takes it
// out, with the words it would put there, and not where it changes only others.
func TestAWaitingRevisionIsNamedOnlyForThePassagesItAlters(t *testing.T) {
	t.Parallel()

	reworded := strings.Replace(rulesText, "a fortnight", "ten days", 1)
	for name, test := range map[string]struct {
		change  WaitingChange
		words   string
		removes bool
	}{
		"the whole document":             {revising("", reworded), "A loan is ten days.", false},
		"the section it is in":           {revising("Rules", "- Nobody pays twice.\n- A loan is ten days.\n- A tool is returned clean."), "A loan is ten days.", false},
		"moved down by one put above it": {revising("Rules", "- Ask first.\n- Nobody pays twice.\n- A loan is ten days.\n- A tool is returned clean."), "A loan is ten days.", false},
		"reworded past recognising":      {revising("Rules", "- Nobody pays twice.\n- Borrowers agree each return date with whoever lends.\n- A tool is returned clean."), "Borrowers agree each return date with whoever lends.", false},
		"taken out":                      {revising("Rules", "- Nobody pays twice.\n- A tool is returned clean."), "", true},
		"retired with the document":      {WaitingChange{ID: "document-3.1", WriteID: "document-3.1", Action: string(artifact.WriteRetire)}, "", true},
	} {
		waiting := waitingTo(t, nil, test.change)
		if len(waiting.Changes) != 1 || waiting.Changes[0].Words != test.words || waiting.Changes[0].Removes != test.removes || waiting.Unread != "" {
			t.Errorf("%s: %+v", name, waiting)
		}
	}
	for name, change := range map[string]WaitingChange{
		"another passage reworded": revising("", strings.Replace(rulesText, "clean", "dry", 1)),
		"moved and not reworded":   revising("Rules", "- Ask first.\n- Nobody pays twice.\n- A loan is a fortnight.\n- A tool is returned clean."),
		"another section":          revising("Notes", "The rules are few."),
		"an earlier edit settled":  {ID: "document-3.1", WriteID: "document-3.1", Action: string(artifact.WriteSettle)},
	} {
		if waiting := waitingTo(t, nil, change); len(waiting.Changes) != 0 || waiting.Unread != "" {
			t.Errorf("%s: %+v", name, waiting)
		}
	}
}

// A proposed change is to the passages it names. One naming none is counted, and
// one naming only others is neither.
func TestAProposedChangeIsToThePassagesItNames(t *testing.T) {
	t.Parallel()

	proposed := func(text string, impact *artifact.Impact) WaitingChange {
		return WaitingChange{ID: "amendment-1", By: "developer", Text: text, Why: "the operator asked", Impact: impact}
	}
	waiting := waitingTo(t, nil, proposed("rules/2 should say ten days", nil), proposed("rules/3 should say dry", nil),
		proposed("p4.1 should say dry", nil), proposed("say who pays", nil),
		proposed("say ten days", &artifact.Impact{Passages: []artifact.PassageImpact{{Passage: "rules/2"}}}))
	if len(waiting.Changes) != 2 || waiting.Changes[0].Words != "rules/2 should say ten days" || !waiting.Changes[0].Proposed || waiting.Changes[1].Words != "say ten days" || waiting.Unplaced != 1 {
		t.Fatalf("%+v", waiting)
	}
}

// What could not be read, or not compared, is said beside what could.
func TestAnUnreadWaitingChangeIsSaidBesideTheOnesRead(t *testing.T) {
	t.Parallel()

	waiting := waitingTo(t, errors.New("the proposals are locked"), revising("", strings.Replace(rulesText, "a fortnight", "ten days", 1)), revising("Fees", "None."))
	if len(waiting.Changes) != 1 || !strings.Contains(waiting.Unread, "the proposals are locked") || !strings.Contains(waiting.Unread, `the section "Fees"`) {
		t.Fatalf("%+v", waiting)
	}
	impact := impactOf(t, linksFixture(), "brief", "goals/1", WaitingOverlaps{}, errors.New("the tracker is locked"))
	if impact.Changing.Unread != "the tracker is locked" {
		t.Fatalf("%+v", impact.Changing)
	}
}

// The message an edit is sent as names each change waiting to the passage and
// quotes it, and is the same message with no word of it where nothing waits. The
// thread reads the edit back the same either way.
func TestAnEditsMessageNamesWhatAlreadyWaits(t *testing.T) {
	t.Parallel()

	ask := PassageAsk{Document: "rules", Title: "Operating rules", Address: "rules/2", Heading: "Rules", Text: "A loan is a fortnight.",
		Edit: "A loan is ten days.", Change: "it puts ten days in", Meaning: "Shorter.\nAlready waiting to this passage: is my own words."}
	quiet := PassageMessage(ask)
	if strings.Contains(strings.Replace(quiet, "Already waiting to this passage: is my own words.", "", 1), "waiting") || strings.Contains(quiet, fieldWaitingWhat) {
		t.Fatalf("nothing waits, and the message says:\n%s", quiet)
	}
	ask.Waiting = waitingTo(t, nil, revising("", strings.Replace(rulesText, "a fortnight", "a week", 1)))
	ask.Waiting.Changes = append(ask.Waiting.Changes, WaitingWords{ID: "amendment-1", Proposed: true, By: "developer", Words: "say ten days"})
	ask.Waiting.Unread = "the proposals are locked"
	message := PassageMessage(ask)
	for _, want := range []string{"document-3.1, a revision written by the Lead Product Manager on ", `which would make it read: "A loan is a week."`,
		`amendment-1, a change proposed by the developer, which asks: "say ten days"`, "there may be more: the proposals are locked.", fieldWaitingWhat} {
		if !strings.Contains(message, want) {
			t.Errorf("the message does not say %q:\n%s", want, message)
		}
	}
	for _, sent := range []string{quiet, message} {
		read, ok := passageMessageIn(sent, "rules", "rules/2", "")
		if !ok || read.Text != ask.Edit || read.Change != ask.Change || read.Meaning != ask.Meaning {
			t.Errorf("read back as %+v, %v", read, ok)
		}
	}
	question := PassageMessage(PassageAsk{Document: "rules", Address: "rules/2", Question: "Why?", Waiting: ask.Waiting})
	if strings.Contains(question, fieldWaiting) {
		t.Errorf("a question carries what waits:\n%s", question)
	}
}
