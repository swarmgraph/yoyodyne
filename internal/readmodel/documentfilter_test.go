package readmodel

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func TestTheFilterMatchesAnyMarkChosenAndEveryLabelThatNarrows(t *testing.T) {
	t.Parallel()

	line := func(id string, states ...doccoverage.LabelState) TreeDocument {
		labels := []doccoverage.Label{}
		for _, state := range states {
			labels = append(labels, doccoverage.Label{State: state})
		}
		return TreeDocument{ID: id, Title: id, Labels: labels}
	}
	reading := DesignDocuments{Tree: []TreeDocument{
		line("goals"), line("plan", doccoverage.LabelPlanned, doccoverage.LabelDisagrees), line("part", doccoverage.LabelPartly),
		line("late", doccoverage.LabelPartly, doccoverage.LabelDisagrees, doccoverage.LabelBehind), line("unread", doccoverage.LabelNotRead),
	}, texts: map[string]string{"goals": "words", "plan": "words", "part": "words", "late": "other", "unread": "words"}}
	for shown, want := range map[string]struct{ matches, untold, says, untoldSays string }{
		"":                       {"", "", "Every document: 5", ""},
		"no-such":                {"", "", "Every document: 5", ""},
		"partly-built":           {"part late", "unread", "Partly built: 2 of 5", "1 more could not be told, because its header could not be read"},
		"partly-built,planned":   {"plan part late", "unread", "Planned or Partly built: 3 of 5", "1 more could not be told, because its header could not be read"},
		"disagrees":              {"plan late", "unread", "Disagrees with another document: 2 of 5", "1 more could not be told, because its header could not be read"},
		"behind":                 {"late", "unread", "Behind the code: 1 of 5", "1 more could not be told, because its header could not be read"},
		"behind,disagrees":       {"late", "unread", "Disagrees with another document, and Behind the code: 1 of 5", "1 more could not be told, because its header could not be read"},
		"partly-built,disagrees": {"late", "unread", "Partly built, and Disagrees with another document: 1 of 5", "1 more could not be told, because its header could not be read"},
		"built,behind":           {"", "unread", "Built, and Behind the code: 0 of 5. No document matches", "1 could not be told, because its header could not be read"},
	} {
		got := FilterDocuments(reading, shown)
		var untold []string
		for _, each := range got.Untold {
			untold = append(untold, each.ID)
		}
		if strings.Join(got.Matches, " ") != want.matches || strings.Join(untold, " ") != want.untold || got.Says != want.says || got.UntoldSays != want.untoldSays {
			t.Errorf("%q: %+v, want %+v", shown, got, want)
		}
		if got.Choices[1].Count != 2 || got.Choices[4].Count != 2 {
			t.Errorf("%q: the counts change with what is chosen: %+v", shown, got.Choices)
		}
	}
	// One whose mark cannot be read, but which is known to stand well against
	// the code, is no match for Behind the code rather than one not told.
	known := reading
	known.Documents = []DesignDocument{{ID: "unread", State: doccoverage.StateCurrent}}
	if got := FilterDocuments(known, "behind"); len(got.Untold) != 0 || got.UntoldSays != "" {
		t.Errorf("a document known not to be behind = %+v", got)
	}
	// With every header readable, nothing is said of any that could not be told.
	readable := reading
	readable.Tree = reading.Tree[:4]
	for _, choice := range documentFilterChoices() {
		if got := FilterDocuments(readable, string(choice.State)); len(got.Untold) != 0 || got.UntoldSays != "" {
			t.Errorf("%s with every header readable = %+v", choice.State, got)
		}
	}
	read := func(context.Context, string, string) ([]byte, error) { return nil, errors.New("not there") }
	if found := SearchDocuments(context.Background(), reading, "words", "partly-built", read).Found; len(found) != 2 || found[0].ID != "part" || found[1].ID != "unread" {
		t.Errorf("a search under the filter finds %+v", found)
	}
}

type confirmsNothing struct{}

func (confirmsNothing) HarnessConfirms(domain.AgentRole, string, runstate.PendingWrite) (bool, error) {
	return false, nil
}

func TestADocumentsNewVersionIsTheOperatorsOnlyWhereItWaitsOnHim(t *testing.T) {
	t.Parallel()

	conversations := []runstate.Conversation{{Role: domain.RoleProductManager, ConversationID: "chat-1", PendingWrites: []runstate.PendingWrite{
		{ID: "document-1", Artifact: "goals", Kind: "goals", Action: "revise"},
		{ID: "document-2", Artifact: "held", Kind: "design", Action: "revise", WaitsBehind: "document-0"},
	}}}
	reading := DesignDocuments{Tree: []TreeDocument{{ID: "goals", Kind: "goals"}, {ID: "held", Kind: "design", Built: "built"}, {ID: "still", Kind: "design", Built: "built"}}}
	stageTree(reading.Tree, "abc", DesignDocumentSources{Conversations: func() ([]runstate.Conversation, error) { return conversations, nil }, Confirmations: confirmsNothing{}})
	reading.LabelTree()
	for at, want := range []string{"New version for you to approve", "Built|New version on its way: being written", "Built"} {
		var says []string
		for _, label := range reading.Tree[at].Labels {
			says = append(says, label.Says)
		}
		if got := strings.Join(says, "|"); got != want {
			t.Errorf("%s: %q, want %q", reading.Tree[at].ID, got, want)
		}
	}
	for stage, step := range newVersionSteps {
		reading.Tree[2].Stage = DocumentStage{Stage: stage}
		reading.LabelTree()
		if labels := reading.Tree[2].Labels; len(labels) != 2 || labels[1].Says != "New version on its way: "+step || labels[1].State != doccoverage.LabelNewVersion {
			t.Errorf("%s: %+v", stage, labels)
		}
	}
}

func TestWhatACheckFoundNamesItsReasonItsDateAndThePartItIsAbout(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 12, 5, 18, 30, 0, 0, time.UTC)
	got := foundUntrue("queue", &doccoverage.Found{Says: "it moved", At: at, FirstSection: "How `next` works", LastSection: "How `next` works"})
	if got.Says != "it moved." || !got.At.Equal(at) || got.Address != "/documents/queue#how-next-works" ||
		got.Link != "Open the section it is about, “How `next` works”" {
		t.Errorf("found = %+v", got)
	}
	// A part of several sections names both its ends, and never one as the place.
	got = foundUntrue("queue", &doccoverage.Found{Says: "it moved", At: at, FirstSection: "Order", LastSection: "Landing"})
	if got.Address != "/documents/queue#order" || got.Link != "Open where the part it is about begins: it runs from “Order” to “Landing”" {
		t.Errorf("a part of several sections = %+v", got)
	}
	got = foundUntrue("queue", &doccoverage.Found{Says: "it moved", At: at, LastSection: "Landing"})
	if got.Address != "/documents/queue" || got.Link != "Open where the part it is about begins: it runs from the top to “Landing”" {
		t.Errorf("a part above the first heading = %+v", got)
	}
	if none := foundUntrue("queue", &doccoverage.Found{At: at}); none.Says != doccoverage.NoReasonRecorded || none.Address != "" {
		t.Errorf("with no reason = %+v", none)
	}
}
