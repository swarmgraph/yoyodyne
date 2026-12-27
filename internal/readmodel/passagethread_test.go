package readmodel

import (
	"errors"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

type threadConversations struct {
	recorded []runstate.Conversation
	logs     map[string][]execution.Event
	broken   map[string]error
}

func (c threadConversations) Recorded() ([]runstate.Conversation, error) { return c.recorded, nil }

func (c threadConversations) LoadEvents(id string) ([]execution.Event, error) {
	if err := c.broken[id]; err != nil {
		return nil, err
	}
	events, ok := c.logs[id]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return events, nil
}

func threadEvent(t *testing.T, at time.Time, kind execution.EventType, text string) execution.Event {
	t.Helper()
	var payload any
	if text != "" {
		payload = map[string]string{"text": text}
	}
	event, err := execution.NewEvent("chat-1", 1, at, kind, "test", payload)
	if err != nil {
		t.Fatal(err)
	}
	return event
}

func TestAPassageMessageReadsBackIntoItsThread(t *testing.T) {
	ask := PassageAsk{Document: "documents-pass", Title: "One pass", Revision: "16", Address: "17-the-tree-page/1",
		Heading: "17. The tree page", Text: "Every branch opens\nand closes with a caret.", Question: "Why a caret?\nAnd not a button?",
		Draft: "Every branch opens with a button."}
	question := PassageMessage(ask)
	for _, want := range []string{"The operator asks about one passage, from the document page.", "Document: documents-pass (\"One pass\"), revision 16",
		"Passage: 17-the-tree-page/1, the passage under \"17. The tree page\"", "The passage reads: Every branch opens and closes with a caret.",
		"Their draft edit, not submitted: Every branch opens with a button."} {
		if !strings.Contains(question, want) {
			t.Fatalf("the question message lacks %q:\n%s", want, question)
		}
	}
	edit := PassageMessage(PassageAsk{Asker: "mason", Document: "documents-pass", Title: "One pass", Address: "17-the-tree-page/1",
		Heading: "17. The tree page", Text: "Every branch opens and closes with a caret.", Edit: "Every branch opens with a button.",
		Change: "it takes out “caret.” and puts “button.” in its place.", Meaning: "Buttons are\nwhat people look for."})
	if !strings.HasPrefix(edit, "mason submits an edit to one passage, from the document page, as their own message.") ||
		!strings.Contains(edit, "a revision its header does not record") {
		t.Fatalf("the edit message reads:\n%s", edit)
	}
	other := PassageMessage(PassageAsk{Document: "documents-pass", Address: "17-the-tree-page/2", Question: "Not this one"})
	elsewhere := PassageMessage(PassageAsk{Document: "documents", Address: "17-the-tree-page/1", Question: "Nor this"})

	start := time.Date(2026, 12, 27, 18, 0, 0, 0, time.UTC)
	at := func(minutes int) time.Time { return start.Add(time.Duration(minutes) * time.Minute) }
	logs := map[string][]execution.Event{"chat-1": {
		threadEvent(t, at(0), execution.EventOperatorMessage, "approve document-3.1"),
		threadEvent(t, at(1), execution.EventAgentMessage, "Approved."),
		threadEvent(t, at(2), execution.EventRunCompleted, ""),
		threadEvent(t, at(3), execution.EventOperatorMessage, question),
		threadEvent(t, at(4), execution.EventAgentMessage, "Looking."),
		threadEvent(t, at(5), execution.EventAgentMessage, "A caret is what the tree uses.\n\n```yoyodyne-report\n{\"reports\":[]}\n```"),
		threadEvent(t, at(6), execution.EventRunCompleted, ""),
		threadEvent(t, at(7), execution.EventOperatorMessage, other),
		threadEvent(t, at(8), execution.EventAgentMessage, "About the second one."),
		threadEvent(t, at(9), execution.EventRunCompleted, ""),
		threadEvent(t, at(10), execution.EventOperatorMessage, elsewhere),
		threadEvent(t, at(11), execution.EventRunCompleted, ""),
		threadEvent(t, at(12), execution.EventOperatorMessage, edit),
		threadEvent(t, at(13), execution.EventAgentMessage, "A reply the failed turn never finished."),
		threadEvent(t, at(14), execution.EventRunFailed, ""),
	}}
	conversations := threadConversations{logs: logs, recorded: []runstate.Conversation{
		{ConversationID: "chat-1", Role: domain.RoleProductManager},
		{ConversationID: "chat-2", Role: domain.RoleArchitect},
		{ConversationID: "chat-gone", Role: domain.RoleProductManager},
	}}
	thread, err := ReadPassageThread(conversations, "documents-pass", "17-the-tree-page/1")
	if err != nil {
		t.Fatal(err)
	}
	if !thread.Waiting {
		t.Fatal("the edit's turn failed without a reply, so the thread waits for one")
	}
	if len(thread.Messages) != 3 {
		t.Fatalf("the thread holds %d messages, want the question, its reply and the edit: %+v", len(thread.Messages), thread.Messages)
	}
	asked, replied, edited := thread.Messages[0], thread.Messages[1], thread.Messages[2]
	if asked.From != "you" || asked.Kind != "question" || asked.Revision != "16" || asked.Text != "Why a caret?\nAnd not a button?" ||
		asked.Draft != "Every branch opens with a button." || !asked.At.Equal(at(3)) {
		t.Fatalf("the question reads back as %+v", asked)
	}
	if replied.From != "lead-product-manager" || replied.Text != "A caret is what the tree uses." || !replied.At.Equal(at(5)) {
		t.Fatalf("the reply is the last thing she said in the turn, without its blocks, not %+v", replied)
	}
	if edited.Kind != "edit" || edited.Text != "Every branch opens with a button." || edited.Meaning != "Buttons are\nwhat people look for." ||
		edited.Change != "it takes out “caret.” and puts “button.” in its place." || edited.Revision != "" {
		t.Fatalf("the edit reads back as %+v", edited)
	}

	conversations.broken = map[string]error{"chat-1": errors.New("permission denied")}
	thread, err = ReadPassageThread(conversations, "documents-pass", "17-the-tree-page/1")
	if err != nil || len(thread.Messages) != 0 || len(thread.Unread) != 1 || !strings.Contains(thread.Unread[0], "chat-1") {
		t.Fatalf("a log that cannot be read is said, not taken for an empty thread: %+v, %v", thread, err)
	}
}

func TestOnlyAPassageAddressOfItsShapeIsValid(t *testing.T) {
	for address, want := range map[string]bool{
		"17-the-tree-page/1": true, "top/3": true, "ünïcode_heading/12": true,
		"": false, "top": false, "top/0": false, "../x/1": false, "a b/1": false, "top/1/2": false,
	} {
		if got := ValidPassageAddress(address); got != want {
			t.Errorf("ValidPassageAddress(%q) = %v, want %v", address, got, want)
		}
	}
}
