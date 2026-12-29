package chat

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/intervention"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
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

// A message that failed, sent again after another person's message, is still
// recorded and counted once, whether that other one was answered or failed too,
// and the log says whose the answer after it is.
func TestAMessageTriedAgainAfterAnotherPersonsIsRecordedOnce(t *testing.T) {
	for _, otherFails := range []bool{false, true} {
		root := t.TempDir()
		away := errors.New("the provider went away")
		provider := &fakeBackend{errs: []error{away, nil}, results: []backendapi.RunResult{{}, {SessionID: "session-1", FinalText: "Yes."}, {SessionID: "session-1", FinalText: "Who it is for."}, {SessionID: "session-1", FinalText: "Yes."}}}
		want := []string{"operator.message", "message.unanswered", "operator.message", "message.tried_again"}
		if otherFails {
			provider.errs[1] = away
			want = slices.Insert(want, 3, "message.unanswered")
		}
		options := testOptions(t, provider)
		options.Store = newTestStore(t, root)
		steps := interventionStore(t, root)
		options.Interventions = steps
		send := func(message string) (*Session, error) {
			session := openTestSession(t, options)
			session.FromPerson("Slack")
			_, err := session.Send(context.Background(), message)
			return session, err
		}
		if _, err := send("what is missing?"); err == nil {
			t.Fatal("the first try was answered")
		}
		if _, err := send("is it done?"); (err != nil) != otherFails {
			t.Fatalf("the other message ended with %v", err)
		}
		session, err := send("what is missing?")
		if err != nil {
			t.Fatal(err)
		}
		found := messageEvents(t, session)
		if got := eventTypes(found); !slices.Equal(got, want) {
			t.Fatalf("other failing=%t: the log holds %q, want %v", otherFails, found, want)
		}
		if last := found[len(found)-1]; !strings.Contains(last, "what is missing?") || !strings.Contains(last, `"message_sequence":1`) {
			t.Errorf("the message tried again is recorded as %s, want it to name its record", last)
		}
		if counted := recordedSteps(t, steps)[intervention.KindMessage]; len(counted) != 2 {
			t.Errorf("messages counted = %d, want the two that were sent", len(counted))
		}
		left := session.state.UnansweredMessages
		if otherFails && (len(left) != 1 || left[0].AfterTurn != 0) || !otherFails && len(left) != 0 {
			t.Errorf("messages still unanswered = %+v", left)
		}
	}
}

// While one session waits out a provider with the conversation put down,
// another person sends a message that is not answered. However the first one's
// turn then ends, it settles its own message and never the other's: the other
// stays unanswered, and is recorded once when it is sent again.
func TestATurnThatWaitedSettlesItsOwnMessageAndNotOneSentMeanwhile(t *testing.T) {
	const mine, theirs = "what is missing?", "is it done?"
	for _, answered := range []bool{true, false} {
		root := t.TempDir()
		clock := &waitingClock{now: fixedClock{}.Now()}
		away := errors.New("the provider went away")
		provider := &fakeBackend{
			// Refused for capacity, the other's failure, mine reissued, theirs again.
			errs:    []error{nil, away, nil, nil},
			results: []backendapi.RunResult{refusedForCapacity(clock.now.Add(20 * time.Minute)), {}, {SessionID: "session-1", FinalText: "Who it is for."}, {SessionID: "session-1", FinalText: "Yes."}},
		}
		if !answered {
			provider.errs[2] = errors.New("the answer was cut off")
		}
		options := waitingOptions(testOptions(t, provider), clock)
		options.Store = newTestStore(t, root)
		store := options.Store.(*runstate.ConversationStore)
		claim := func() *runstate.ConversationHold {
			hold, err := store.Claim(context.Background(), options.identity())
			if err != nil {
				t.Fatal(err)
			}
			return hold
		}
		sendTheirs := func(hold *runstate.ConversationHold) (*Session, error) {
			others := options
			others.Hold = hold
			others.Sleep = clock.sleep
			other := openTestSession(t, others)
			other.FromPerson("Slack")
			_, err := other.Send(context.Background(), theirs)
			return other, err
		}
		waiting := options
		waiting.Hold = claim()
		waits := 0
		waiting.Sleep = func(ctx context.Context, duration time.Duration) error {
			if waits++; waits == 1 {
				hold := claim()
				if _, err := sendTheirs(hold); err == nil {
					t.Error("the other message was answered during the wait")
				}
				hold.Release()
			}
			return clock.sleep(ctx, duration)
		}
		session := openTestSession(t, waiting)
		session.FromPerson("the command line")
		if _, err := session.Send(context.Background(), mine); (err == nil) != answered {
			t.Fatalf("answered=%t: the message that waited ended with %v", answered, err)
		}
		found := messageEvents(t, session)
		theirSequence := session.state.UnansweredMessages[len(session.state.UnansweredMessages)-1].Sequence
		for _, event := range found {
			if strings.HasPrefix(event, "message.unanswered") && strings.Contains(event, "cut off") && !strings.Contains(event, `"message_sequence":1,`) {
				t.Errorf("the failure of the message that waited is recorded as %s", event)
			}
		}
		want := []string{"operator.message", "operator.message", "message.unanswered", "message.tried_again"}
		if !answered {
			want = append(want, "message.unanswered")
		}
		if got := eventTypes(found); !slices.Equal(got, want) {
			t.Fatalf("answered=%t: the log holds %q, want %v", answered, found, want)
		}
		if left := len(session.state.UnansweredMessages); answered && left != 1 || !answered && left != 2 || theirSequence == 1 {
			t.Fatalf("answered=%t: still unanswered = %+v, want the other's kept", answered, session.state.UnansweredMessages)
		}
		_ = waiting.Hold.Release()
		hold := claim()
		again, err := sendTheirs(hold)
		if err != nil {
			t.Fatal(err)
		}
		hold.Release()
		if recorded := slices.DeleteFunc(eventTypes(messageEvents(t, again)), func(name string) bool { return name != "operator.message" }); len(recorded) != 2 {
			t.Errorf("answered=%t: %d messages are recorded, want each once", answered, len(recorded))
		}
	}
}

// The same words sent more than a day after they went unanswered are a message
// of their own, and the record stops naming the old one.
func TestTheSameWordsADayLaterAreANewMessage(t *testing.T) {
	clock := &waitingClock{now: fixedClock{}.Now()}
	provider := &fakeBackend{errs: []error{errors.New("the provider went away")}, results: []backendapi.RunResult{{}, {SessionID: "session-1", FinalText: "Done."}}}
	options := waitingOptions(testOptions(t, provider), clock)
	session := openTestSession(t, options)
	session.FromPerson("Slack")
	if _, err := session.Send(context.Background(), "carry on"); err == nil {
		t.Fatal("the first was answered")
	}
	clock.now = clock.now.Add(triedAgainWithin)
	if _, err := session.Send(context.Background(), "carry on"); err != nil {
		t.Fatal(err)
	}
	if got, want := eventTypes(messageEvents(t, session)), []string{"operator.message", "message.unanswered", "operator.message"}; !slices.Equal(got, want) || len(session.state.UnansweredMessages) != 0 {
		t.Errorf("the log holds %v with %+v unanswered, want %v and none", got, session.state.UnansweredMessages, want)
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

// The same words sent from a document's page after they went unanswered are the
// same message to the conversation, and are written again at once, with nothing
// between, so the log holds the identity they were sent with this time.
func TestTheSameWordsFromAPageAreWrittenAgainUnderTheirNewIdentity(t *testing.T) {
	provider := &fakeBackend{errs: []error{errors.New("the provider went away")}, results: []backendapi.RunResult{{}, {SessionID: "session-1", FinalText: "Done."}}}
	session := openTestSession(t, testOptions(t, provider))
	session.FromPerson("the dashboard")
	for _, id := range []string{"page-1", "page-2"} {
		if err := session.RecordPageMessage("carry on", runstate.PageMessageMark{ID: id, AcceptedAt: fixedClock{}.Now()}); err != nil {
			t.Fatal(err)
		}
		_, err := session.Send(context.Background(), "carry on")
		if (err != nil) != (id == "page-1") {
			t.Fatalf("Send() of %s = %v", id, err)
		}
	}
	found := messageEvents(t, session)
	if got, want := eventTypes(found), []string{"operator.message", "message.unanswered", "message.tried_again"}; !slices.Equal(got, want) {
		t.Fatalf("the log holds %q, want %v", found, want)
	}
	if !strings.Contains(found[0], `"id":"page-1"`) || !strings.Contains(found[2], `"id":"page-2"`) {
		t.Errorf("the log holds %q, want each identity on its own line", found)
	}
}
