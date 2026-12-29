package readmodel

import (
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

const (
	stepMessageID = "page-00000000000000000000000000000001"
	otherID       = "page-00000000000000000000000000000002"
)

// Each step of a message sent from a document's page, with when it began, as
// the thread and the list of passages with threads both read it.
func TestEachStepOfAMessageIsReadFromTheFolderTheLogAndTheRecord(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 12, 27, 18, 0, 0, 0, time.UTC)
	at := func(minute int) time.Time { return start.Add(time.Duration(minute) * time.Minute) }
	words := PassageMessage(PassageAsk{Document: "lending", Address: "goals/1", Question: "Why?"})
	type fields = map[string]any
	line := func(minute int, kind execution.EventType, payload fields) execution.Event {
		event, err := execution.NewEvent("chat-1", uint64(minute), at(minute), kind, "test", payload)
		if err != nil {
			t.Fatal(err)
		}
		return event
	}
	sent := func(minute int, kind execution.EventType, id string, first int) execution.Event {
		payload := fields{"text": words, "page_message": runstate.PageMessageMark{ID: id, AcceptedAt: start}}
		if first > 0 {
			payload["message_sequence"] = first
		}
		return line(minute, kind, payload)
	}
	message := sent(1, execution.EventOperatorMessage, stepMessageID, 0)
	reply, ended := line(2, execution.EventAgentMessage, fields{"text": "Because."}), line(3, execution.EventRunCompleted, nil)
	failed := line(2, execution.EventMessageUnanswered, fields{"message_sequence": 1, "reason": "the provider went away"})
	kept := runstate.PageMessage{ID: stepMessageID, AcceptedAt: start, Role: domain.RoleProductManager, Message: words}
	ending := func(notKnown bool) runstate.PageMessage {
		ending := kept
		ending.Ending = &runstate.PageMessageEnding{NotKnown: notKnown, Reason: "the reason", At: at(5)}
		return ending
	}
	for name, test := range map[string]struct {
		kept       []runstate.PageMessage
		log        []execution.Event
		held       bool
		waits      []runstate.ConversationWait
		unfinished []runstate.UnansweredMessage
		want       PassageStep
	}{
		"kept and not yet sent":        {kept: []runstate.PageMessage{kept}, want: PassageStep{Step: StepOnItsWay, StepAt: start}},
		"on the log, and held":         {log: []execution.Event{message}, held: true, want: PassageStep{Step: StepBeingAnswered, StepAt: at(1)}},
		"in the folder and on the log": {kept: []runstate.PageMessage{kept}, log: []execution.Event{message}, held: true, want: PassageStep{Step: StepBeingAnswered, StepAt: at(1)}},
		"waiting for the provider": {log: []execution.Event{message}, waits: []runstate.ConversationWait{{ConversationID: "chat-1", Since: at(2)}},
			want: PassageStep{Step: StepBeingAnswered, StepAt: at(1)}},
		"answered":                 {log: []execution.Event{message, reply, ended}, want: PassageStep{Step: StepAnswered, StepAt: at(3)}},
		"between two of its turns": {log: []execution.Event{message, reply, ended}, held: true, unfinished: []runstate.UnansweredMessage{{Sequence: 1}}, want: PassageStep{Step: StepBeingAnswered, StepAt: at(1)}},
		"not sent":                 {kept: []runstate.PageMessage{ending(false)}, want: PassageStep{Step: StepNotSent, StepAt: at(5), StepReason: "the reason"}},
		"not known if sent":        {kept: []runstate.PageMessage{ending(true)}, want: PassageStep{Step: StepNotKnown, StepAt: at(5), StepReason: "the reason"}},
		"not answered":             {log: []execution.Event{message, failed}, want: PassageStep{Step: StepNotAnswered, StepAt: at(2), StepReason: "the provider went away"}},
		"cut short with no reason": {log: []execution.Event{message}, want: PassageStep{Step: StepNotAnswered, StepAt: at(1)}},
		"tried again and answered": {log: []execution.Event{message, failed, sent(3, execution.EventOperatorMessage, stepMessageID, 1), line(4, execution.EventAgentMessage, fields{"text": "Because."}), line(5, execution.EventRunCompleted, nil)},
			want: PassageStep{Step: StepAnswered, StepAt: at(5)}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			conversations := threadConversations{kept: test.kept, waits: test.waits, held: map[string]bool{"product-manager": test.held},
				logs:     map[string][]execution.Event{"chat-1": test.log},
				recorded: []runstate.Conversation{{ConversationID: "chat-1", Agent: "product-manager", Role: domain.RoleProductManager, UnansweredMessages: test.unfinished}}}
			thread, err := ReadPassageThread(conversations, "lending", "goals/1", "")
			if err != nil || len(thread.Unread) > 0 {
				t.Fatal(thread.Unread, err)
			}
			var yours []PassageThreadMessage
			for _, each := range thread.Messages {
				if each.From == "you" {
					yours = append(yours, each)
				}
			}
			if len(yours) != 1 {
				t.Fatalf("the thread shows the message %d times: %+v", len(yours), thread.Messages)
			}
			if got := yours[0]; got.PassageStep != test.want || got.ID != stepMessageID || !got.AcceptedAt.Equal(start) || got.Text != "Why?" {
				t.Errorf("the message reads %+v, want step %+v", got, test.want)
			}
			passages, _, err := ReadPassagesWithThreads(conversations, "lending", []artifact.Passage{{Address: "goals/1"}, {Address: "goals/2"}})
			coming := test.want.Step == StepOnItsWay || test.want.Step == StepBeingAnswered
			if thread.AnswerOnItsWay != coming {
				t.Errorf("the thread says an answer is on its way: %t, want %t", thread.AnswerOnItsWay, coming)
			}
			if err != nil || len(passages) != 1 || passages[0].PassageStep != test.want || passages[0].AnswerOnItsWay != coming {
				t.Fatalf("the passages with threads read %+v, %v", passages, err)
			}
			// A message with no reply says so whether or not one is coming, and
			// one that was not sent, or may not have been, is not called sent.
			silent := len(thread.Messages) == 1 && test.want.Step != StepNotSent && test.want.Step != StepNotKnown
			if thread.NoReplyYet != silent || passages[0].NoReplyYet != silent || passages[0].Messages != len(thread.Messages) {
				t.Errorf("no reply yet: %t in the thread and %t in the list, want %t; %d messages listed and %d in the thread",
					thread.NoReplyYet, passages[0].NoReplyYet, silent, passages[0].Messages, len(thread.Messages))
			}
		})
	}
}

// The same words sent as a second message are a second message, each with its
// own step.
func TestTwoMessagesOfTheSameWordsAreEachInTheThread(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 12, 27, 18, 0, 0, 0, time.UTC)
	words := PassageMessage(PassageAsk{Document: "lending", Address: "goals/1", Question: "Why?"})
	var log []execution.Event
	for index, each := range []struct {
		kind    execution.EventType
		payload map[string]any
	}{
		{execution.EventOperatorMessage, map[string]any{"text": words, "page_message": runstate.PageMessageMark{ID: stepMessageID, AcceptedAt: start}}},
		{execution.EventMessageUnanswered, map[string]any{"message_sequence": 1, "reason": "it failed"}},
		// The kept reading hands back a message tried again as the message.
		{execution.EventOperatorMessage, map[string]any{"text": words, "message_sequence": 1, "page_message": runstate.PageMessageMark{ID: otherID, AcceptedAt: start.Add(time.Minute)}}},
		{execution.EventAgentMessage, map[string]any{"text": "Because."}},
		{execution.EventRunCompleted, nil},
	} {
		event, err := execution.NewEvent("chat-1", uint64(index+1), start.Add(time.Duration(index)*time.Minute), each.kind, "test", each.payload)
		if err != nil {
			t.Fatal(err)
		}
		log = append(log, event)
	}
	thread, err := ReadPassageThread(threadConversations{logs: map[string][]execution.Event{"chat-1": log},
		recorded: []runstate.Conversation{{ConversationID: "chat-1", Role: domain.RoleProductManager}}}, "lending", "goals/1", "")
	if err != nil || len(thread.Messages) != 3 || thread.Messages[0].ID != stepMessageID || thread.Messages[1].ID != otherID || thread.Messages[1].Step != StepAnswered {
		t.Fatalf("the thread reads %+v, %v", thread.Messages, err)
	}
}

// A kept message to another role names that role and whose conversation it
// goes to, and an edit sent with no meaning reads back with none.
func TestAKeptMessageToAnotherRoleNamesItAndAnEditWithNoMeaningHasNone(t *testing.T) {
	t.Parallel()
	thread, err := ReadPassageThread(threadConversations{kept: []runstate.PageMessage{{ID: stepMessageID, AcceptedAt: time.Now(),
		Role: domain.RoleArchitect, Agent: "architect", Message: PassageMessage(PassageAsk{Document: "lending", Address: "goals/1", Edit: "Better."})}}},
		"lending", "goals/1", "")
	if err != nil || len(thread.Messages) != 1 {
		t.Fatalf("the thread reads %+v, %v", thread, err)
	}
	if sent := thread.Messages[0]; sent.To != domain.RoleArchitect || sent.ToTitle != domain.RoleArchitect.Title() || sent.ToAgent != "architect" || sent.Text != "Better." || sent.Meaning != "" {
		t.Fatalf("the message reads %+v", sent)
	}
}
