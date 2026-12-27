package chat

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

type fakeReturnedDocuments struct {
	conversation, write string
	decisions           []runstate.DocumentReturnsDecision
}

func (f *fakeReturnedDocuments) DecideReturnedDocument(_ context.Context, conversationID, writeID string, decision runstate.DocumentReturnsDecision) (runstate.PendingWrite, error) {
	f.conversation, f.write = conversationID, writeID
	f.decisions = append(f.decisions, decision)
	return runstate.PendingWrite{ID: writeID, Artifact: "artifact-contract", ReturnsHold: &runstate.DocumentReturnsHold{Decision: &decision}}, nil
}

// The development manager releases or declines a held document from her own
// conversation, with her reason and her turn recorded.
func TestTheDevelopmentManagerDecidesAHeldDocument(t *testing.T) {
	t.Parallel()

	for decision, want := range map[string]string{"release": "released document document-12.1", "decline": "declined document document-12.1"} {
		returned := &fakeReturnedDocuments{}
		options := triageOptions(t, &fakeTracker{items: map[string]beads.WorkItem{}}, nil,
			trackerReply("Deciding it.", `{"action":"held_document","document":"chat-abc/document-12.1","decision":"`+decision+`","reason":"it answers the missing decision"}`))
		options.Reports = &fakeReports{}
		options.ReturnedDocuments = returned
		reply := triageSend(t, options)
		if len(reply.Actions) != 1 || !reply.Actions[0].Applied || !strings.Contains(reply.Actions[0].Summary, want) {
			t.Fatalf("%s: actions = %#v", decision, reply.Actions)
		}
		if returned.conversation != "chat-abc" || returned.write != "document-12.1" || len(returned.decisions) != 1 {
			t.Fatalf("%s: decided %#v", decision, returned)
		}
		if recorded := returned.decisions[0]; recorded.Decision != decision || recorded.Reason != "it answers the missing decision" || !strings.HasPrefix(recorded.DecidedBy, "the development manager in conversation ") {
			t.Fatalf("%s: recorded %#v", decision, recorded)
		}
	}
}

func TestAHeldDocumentDecisionNamesItsDocumentDecisionAndReason(t *testing.T) {
	t.Parallel()

	for _, invalid := range []string{
		`{"action":"held_document","decision":"release","reason":"no document"}`,
		`{"action":"held_document","document":"document-12.1","decision":"release","reason":"no conversation"}`,
		`{"action":"held_document","document":"chat-abc/document-12.1","decision":"retry","reason":"not a decision"}`,
		`{"action":"held_document","document":"chat-abc/document-12.1","decision":"release"}`,
		`{"action":"held_document","id":"yoyodyne-1","document":"chat-abc/document-12.1","decision":"release","reason":"an item"}`,
	} {
		if _, _, err := decodeTrackerActions(`{"actions":[` + invalid + `]}`); err == nil {
			t.Errorf("%s validated, want it refused", invalid)
		}
	}
}

// heldConversation is a writer's conversation holding one revision for the
// development manager, with the findings of the run that last returned it.
// heldAt is the fixture's one time, so the list the turn carries and the list
// the test expects are rendered from the same moment.
var heldAt = time.Date(2026, 12, 9, 18, 30, 0, 0, time.UTC)

func heldConversation() runstate.Conversation {
	return runstate.Conversation{ConversationID: "chat-writer", Role: domain.RoleArchitect, PendingWrites: []runstate.PendingWrite{{
		ID: "document-4.1", Artifact: "held-design", Body: "# Held design\n\nThe revised text.", Reason: "answers the reviewer",
		ReturnedFindings: "the design never says who decides a stop",
		ReturnedRuns: []runstate.ReturnedRun{
			{Run: "run-first", Findings: "the design names no owner", At: heldAt.Add(-3 * time.Hour)},
			{Run: "run-second", Findings: "the check for coined words failed", At: heldAt.Add(-2 * time.Hour)},
			{Run: "run-returned", Findings: "the design never says who decides a stop", At: heldAt.Add(-time.Hour)},
		},
		ReturnsHold: &runstate.DocumentReturnsHold{Why: "it was written against the same copy", LastRun: "run-returned", HeldAt: heldAt},
	}}}
}

// heldDocumentTurns sends the development manager's conversation two ordinary
// messages with held lists from heldConversations, and gives back both prompts.
func heldDocumentTurns(t *testing.T, heldConversations func() ([]runstate.Conversation, error)) (first, second string) {
	t.Helper()

	provider := &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "session-1", FinalText: "Noted."},
		{SessionID: "session-1", FinalText: "Released, on the findings shown."},
	}}
	options := testOptions(t, provider)
	options.Role = domain.RoleDevelopmentManager
	options.Agent = string(domain.RoleDevelopmentManager)
	options.HeldConversations = heldConversations
	session := openTestSession(t, options)
	for _, message := range []string{"What is waiting?", "Decide the held design."} {
		if _, err := session.Send(context.Background(), message); err != nil {
			t.Fatalf("Send(%q) error = %v", message, err)
		}
	}
	if len(provider.requests) != 2 {
		t.Fatalf("%d provider requests, want 2", len(provider.requests))
	}
	return provider.requests[0].Prompt, provider.requests[1].Prompt
}

// An ordinary turn after the first, which carries no picture, still puts the
// held document in front of her with its revision and why its run returned it:
// the same list her pass is given.
func TestAnOrdinaryTurnOfTheDevelopmentManagerListsTheDocumentsHeldForHer(t *testing.T) {
	t.Parallel()

	_, second := heldDocumentTurns(t, func() ([]runstate.Conversation, error) {
		return []runstate.Conversation{heldConversation()}, nil
	})
	want := readmodel.RenderHeldDocuments(readmodel.HeldDocuments([]runstate.Conversation{heldConversation()}, nil))
	if !strings.Contains(second, want) {
		t.Fatalf("the later turn does not carry her pass's list:\n%s", second)
	}
	for _, said := range []string{"chat-writer/document-4.1", "The revised text.", "answers the reviewer",
		"run run-first", "the design names no owner", "run run-second", "the check for coined words failed", "run run-returned", "the design never says who decides a stop"} {
		if !strings.Contains(second, said) {
			t.Errorf("the later turn does not say %q", said)
		}
	}
}

// With nothing held, no turn carries the section.
func TestATurnWithNothingHeldListsNoHeldDocuments(t *testing.T) {
	t.Parallel()

	first, second := heldDocumentTurns(t, func() ([]runstate.Conversation, error) {
		return []runstate.Conversation{{ConversationID: "chat-writer", Role: domain.RoleArchitect}}, nil
	})
	for _, prompt := range []string{first, second} {
		if strings.Contains(prompt, "Documents held for your decision") {
			t.Fatalf("a turn with nothing held lists held documents:\n%s", prompt)
		}
	}
}

// A list that cannot be read is said plainly, so she does not take its absence
// for nothing being held.
func TestATurnSaysPlainlyWhenTheHeldDocumentsCannotBeRead(t *testing.T) {
	t.Parallel()

	_, second := heldDocumentTurns(t, func() ([]runstate.Conversation, error) {
		return nil, errors.New("conversations folder unreadable")
	})
	for _, said := range []string{"could not be read", "conversations folder unreadable", "Do not release or decline a held document"} {
		if !strings.Contains(second, said) {
			t.Errorf("the turn does not say %q:\n%s", said, second)
		}
	}
}
