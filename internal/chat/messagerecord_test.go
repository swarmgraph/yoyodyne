package chat

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/intervention"
)

// messageEvents is what a conversation's log says of the messages sent to it.
func messageEvents(t *testing.T, session *Session) []string {
	t.Helper()
	events, err := session.options.Store.LoadEvents(session.state.ConversationID)
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, event := range events {
		switch event.Type {
		case execution.EventOperatorMessage, execution.EventMessageUnanswered, execution.EventMessageTriedAgain:
			found = append(found, string(event.Type)+" "+string(event.Payload))
		}
	}
	return found
}

func eventTypes(found []string) []string {
	var types []string
	for _, event := range found {
		name, _, _ := strings.Cut(event, " ")
		types = append(types, name)
	}
	return types
}

// A turn that fails once the message is recorded, whether as its picture is
// gathered or at the provider, leaves the message in the record with why it was
// not answered. The same message sent again, from another process, is answered
// without being recorded, or counted as the operator's, a second time.
func TestAFailedTurnLeavesTheMessageRecordedOnceHoweverOftenItIsTriedAgain(t *testing.T) {
	root := t.TempDir()
	provider := &fakeBackend{errs: []error{errors.New("the provider went away")}, results: []backendapi.RunResult{{}, {SessionID: "session-1", FinalText: "Who it is for."}, {SessionID: "session-1", FinalText: "As before."}}}
	options := testOptions(t, provider)
	options.Store = newTestStore(t, root)
	steps := interventionStore(t, root)
	options.Interventions = steps
	options.Briefing = Briefing{}
	ground := &fakeGround{err: errors.New("the tracker did not answer")}
	options.Ground = ground
	send := func() (*Session, error) {
		session := openTestSession(t, options)
		session.FromPerson("the command line")
		_, err := session.Send(context.Background(), "  what is missing?  ")
		return session, err
	}
	if _, err := send(); !errors.Is(err, ErrTurnUnassembled) {
		t.Fatalf("Send() error = %v, want the picture's failure", err)
	}
	ground.err, ground.briefing = nil, Briefing{Text: testBriefing, GatheredAt: fixedClock{}.Now()}
	session, err := send()
	if err == nil {
		t.Fatal("Send() was answered by a provider that went away")
	}
	found := messageEvents(t, session)
	if got, want := eventTypes(found), []string{"operator.message", "message.unanswered", "message.unanswered"}; !slices.Equal(got, want) {
		t.Fatalf("after two failures the log holds %q, want %v", found, want)
	}
	for at, reason := range map[int]string{0: "what is missing?", 1: "the tracker did not answer", 2: "the provider went away"} {
		if !strings.Contains(found[at], reason) {
			t.Errorf("event %d = %s, want it to say %q", at, found[at], reason)
		}
	}
	session, err = send()
	if err != nil {
		t.Fatalf("the message tried again was not answered: %v", err)
	}
	if found = messageEvents(t, session); len(found) != 3 {
		t.Fatalf("after the answer the log holds %q, want nothing more of the message", found)
	}
	if counted := recordedSteps(t, steps)[intervention.KindMessage]; len(counted) != 1 {
		t.Errorf("the operator's messages counted = %+v, want one", counted)
	}
	// Answered, the same words said again are a new message.
	if session, err = send(); err != nil {
		t.Fatal(err)
	}
	if got := eventTypes(messageEvents(t, session)); len(got) != 4 || got[3] != "operator.message" {
		t.Errorf("the words said again after their answer = %v, want a message of their own", got)
	}
}

// A message tried again after another was sent to the role is still recorded
// once, and the log says the answer that follows is its own.
func TestAMessageTriedAgainAfterAnotherSaysWhoseTheAnswerIs(t *testing.T) {
	provider := &fakeBackend{errs: []error{errors.New("the provider went away")}, results: []backendapi.RunResult{{}, {SessionID: "session-1", FinalText: "Looked."}, {SessionID: "session-1", FinalText: "Who it is for."}}}
	options := testOptions(t, provider)
	person := openTestSession(t, options)
	person.FromPerson("Slack")
	if _, err := person.Send(context.Background(), "what is missing?"); err == nil {
		t.Fatal("the first try was answered")
	}
	// A message of the harness's own is recorded as its turn opens.
	if _, err := openTestSession(t, options).Send(context.Background(), "a wakeup's message"); err != nil {
		t.Fatal(err)
	}
	again := openTestSession(t, options)
	again.FromPerson("Slack")
	if _, err := again.Send(context.Background(), "what is missing?"); err != nil {
		t.Fatal(err)
	}
	found := messageEvents(t, again)
	if got, want := eventTypes(found), []string{"operator.message", "message.unanswered", "operator.message", "message.tried_again"}; !slices.Equal(got, want) {
		t.Fatalf("the log holds %q, want %v", found, want)
	}
	if !strings.Contains(found[3], "what is missing?") || !strings.Contains(found[3], `"message_sequence":1`) {
		t.Errorf("the message tried again is recorded as %s, want it to carry the message and name its record", found[3])
	}
}

// Only a message that could settle something waiting is held back from being
// recorded at once.
func TestOnlyAnAnswerToSomethingWaitingMayDecide(t *testing.T) {
	session := openTestSession(t, testOptions(t, &fakeBackend{}))
	for message, want := range map[string]bool{
		"yes": false, "no, look at the resolver instead": false, "what is missing?": false,
		"approve 3.1": true, "answer c2.1 the first": true, "approve document-4": true,
	} {
		if got := session.MayDecide(message); got != want {
			t.Errorf("MayDecide(%q) = %t, want %t", message, got, want)
		}
	}
}
