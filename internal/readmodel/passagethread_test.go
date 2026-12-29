package readmodel

import (
	"errors"
	"io/fs"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

type threadConversations struct {
	recorded []runstate.Conversation
	logs     map[string][]execution.Event
	broken   map[string]error
	// held is the agents whose conversation is being answered now, and
	// unheld an error asking whether it is.
	held   map[string]bool
	unheld error
	// kept is the messages in the dashboard's folder, and waits the turns
	// waiting for a provider.
	kept  []runstate.PageMessage
	waits []runstate.ConversationWait
}

func (c threadConversations) PageMessages() ([]runstate.PageMessage, []string, error) {
	return c.kept, nil, nil
}

func (c threadConversations) WaitingTurns() ([]runstate.ConversationWait, error) {
	return c.waits, nil
}

func (c threadConversations) Recorded() ([]runstate.Conversation, error) { return c.recorded, nil }

func (c threadConversations) InFlight(identity runstate.ConversationIdentity) (bool, error) {
	if c.unheld != nil {
		return false, c.unheld
	}
	return c.held[identity.Agent], nil
}

// TurnsAsked answers with the whole log, which threadOf reads to the same
// thread as the kept reading the store answers with
// (TestAThreadReadThroughTheStoreInStepsIsTheThreadOfTheWholeLog).
func (c threadConversations) TurnsAsked(id, _ string, _ func(execution.Event) bool) ([]execution.Event, []runstate.SkippedLine, error) {
	if err := c.broken[id]; err != nil {
		return nil, nil, err
	}
	events, ok := c.logs[id]
	if !ok {
		return nil, nil, fs.ErrNotExist
	}
	return events, nil, nil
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
	thread, err := ReadPassageThread(conversations, "documents-pass", "17-the-tree-page/1", "")
	if err != nil {
		t.Fatal(err)
	}
	if thread.Waiting {
		t.Fatal("the edit is the latest message, but nothing holds her conversation, so nothing more of an answer is coming")
	}
	if len(thread.Messages) != 4 {
		t.Fatalf("the thread holds %d messages, want the question, both parts of its answer and the edit: %+v", len(thread.Messages), thread.Messages)
	}
	asked, looking, replied, edited := thread.Messages[0], thread.Messages[1], thread.Messages[2], thread.Messages[3]
	if asked.From != "you" || asked.Kind != "question" || asked.Revision != "16" || asked.Text != "Why a caret?\nAnd not a button?" ||
		asked.Draft != "Every branch opens with a button." || !asked.At.Equal(at(3)) {
		t.Fatalf("the question reads back as %+v", asked)
	}
	if looking.From != "lead-product-manager" || looking.Text != "Looking." || !looking.At.Equal(at(4)) {
		t.Fatalf("the first part of her answer reads %+v", looking)
	}
	if replied.From != "lead-product-manager" || replied.Text != "A caret is what the tree uses." || !replied.At.Equal(at(5)) {
		t.Fatalf("the second part of her answer is shown without its blocks, not %+v", replied)
	}
	if edited.Kind != "edit" || edited.Text != "Every branch opens with a button." || edited.Meaning != "Buttons are\nwhat people look for." ||
		edited.Change != "it takes out “caret.” and puts “button.” in its place." || edited.Revision != "" {
		t.Fatalf("the edit reads back as %+v", edited)
	}

	conversations.held = map[string]bool{"product-manager": true}
	if thread, err = ReadPassageThread(conversations, "documents-pass", "17-the-tree-page/1", ""); err != nil || !thread.Waiting || len(thread.Messages) != 4 {
		t.Fatalf("while her conversation is held for the edit, the thread waits for her answer: %+v, %v", thread, err)
	}
	if thread, err = ReadPassageThread(conversations, "documents-pass", "17-the-tree-page/2", ""); err != nil || thread.Waiting {
		t.Fatalf("a held conversation answering another passage's message does not keep this thread waiting: %+v, %v", thread, err)
	}
	conversations.held = nil

	conversations.broken = map[string]error{"chat-1": errors.New("permission denied")}
	thread, err = ReadPassageThread(conversations, "documents-pass", "17-the-tree-page/1", "")
	if err != nil || len(thread.Messages) != 0 || len(thread.Unread) != 1 || !strings.Contains(thread.Unread[0], "chat-1") {
		t.Fatalf("a log that cannot be read is said, not taken for an empty thread: %+v, %v", thread, err)
	}
}

// storeLogs lists the conversations a test names, and reads their logs
// through the conversation store.
type storeLogs struct {
	store    *runstate.ConversationStore
	recorded []runstate.Conversation
}

func (s storeLogs) Recorded() ([]runstate.Conversation, error) { return s.recorded, nil }

func (s storeLogs) PageMessages() ([]runstate.PageMessage, []string, error) {
	return s.store.PageMessages()
}

func (s storeLogs) WaitingTurns() ([]runstate.ConversationWait, error) {
	return s.store.WaitingTurns()
}

func (s storeLogs) InFlight(identity runstate.ConversationIdentity) (bool, error) {
	return s.store.InFlight(identity)
}

func (s storeLogs) TurnsAsked(id, reading string, asks func(execution.Event) bool) ([]execution.Event, []runstate.SkippedLine, error) {
	return s.store.TurnsAsked(id, reading, asks)
}

// The thread read through the conversation store, which keeps its reading of
// the log and reads only what was appended since, is the thread read from the
// whole log, asked after every event of a log that holds questions and edits
// about several passages, replies before and after the page's message, a
// failed turn, and turns that have nothing to do with the page.
func TestAThreadReadThroughTheStoreInStepsIsTheThreadOfTheWholeLog(t *testing.T) {
	store, err := runstate.NewConversationStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	const id = "chat-3f86b1322e755e44234aa314dc09199b"
	recorded := []runstate.Conversation{{ConversationID: id, Role: domain.RoleProductManager}}
	conversations := storeLogs{store: store, recorded: recorded}
	question := func(address, text string) string {
		return PassageMessage(PassageAsk{Document: "documents-pass", Title: "One pass", Revision: "16", Address: address,
			Heading: "17. The tree page", Text: "Every branch opens.", Question: text})
	}
	edit := PassageMessage(PassageAsk{Document: "documents-pass", Address: "17-the-tree-page/1", Text: "Every branch opens.",
		Edit: "Every branch opens with a button.", Change: "it adds “with a button”.", Meaning: "Buttons\nare found."})
	script := []struct {
		kind execution.EventType
		text string
	}{
		{execution.EventOperatorMessage, "approve document-3.1"},
		{execution.EventAgentMessage, "Approved."},
		{execution.EventRunCompleted, ""},
		{execution.EventOperatorMessage, question("17-the-tree-page/1", "Why a caret?")},
		{execution.EventAgentMessage, "Looking."},
		{execution.EventAgentMessage, "A caret is what the tree uses.\n\n```yoyodyne-report\n{\"reports\":[]}\n```"},
		{execution.EventRunCompleted, ""},
		{execution.EventAgentMessage, "Said before the next question."},
		{execution.EventOperatorMessage, question("17-the-tree-page/2", "Not this passage")},
		{execution.EventRunCompleted, ""},
		{execution.EventOperatorMessage, edit},
		{execution.EventAgentMessage, "A reply the failed turn never finished."},
		{execution.EventRunFailed, ""},
		{execution.EventRunCompleted, ""},
		{execution.EventOperatorMessage, question("17-the-tree-page/1", "Are you there?")},
		{execution.EventAgentMessage, "Yes, and the edit is proposed."},
		{execution.EventRunCompleted, ""},
		{execution.EventOperatorMessage, "status"},
		{execution.EventAgentMessage, "All is well."},
		{execution.EventRunCompleted, ""},
	}
	start := time.Date(2026, 12, 27, 18, 0, 0, 0, time.UTC)
	var whole []execution.Event
	for index, step := range script {
		var payload any
		if step.text != "" {
			payload = map[string]string{"text": step.text}
		}
		event, err := execution.NewEvent(id, uint64(index+1), start.Add(time.Duration(index)*time.Minute), step.kind, "test", payload)
		if err != nil {
			t.Fatal(err)
		}
		if err := store.AppendEvent(event); err != nil {
			t.Fatal(err)
		}
		whole = append(whole, event)
		for _, address := range []string{"17-the-tree-page/1", "17-the-tree-page/2"} {
			read, err := ReadPassageThread(conversations, "documents-pass", address, "")
			if err != nil {
				t.Fatal(err)
			}
			want, err := ReadPassageThread(threadConversations{recorded: recorded, logs: map[string][]execution.Event{id: whole}}, "documents-pass", address, "")
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(read, want) {
				t.Fatalf("after event %d, the thread of %s through the store is\n%+v\nand from the whole log\n%+v", index+1, address, read, want)
			}
		}
	}
	final, err := ReadPassageThread(conversations, "documents-pass", "17-the-tree-page/1", "")
	if err != nil {
		t.Fatal(err)
	}
	if final.Waiting || len(final.Messages) != 7 || final.Messages[2].Text != "A caret is what the tree uses." ||
		final.Messages[3].Text != "Said before the next question." || final.Messages[6].Text != "Yes, and the edit is proposed." {
		t.Fatalf("the thread reads %+v", final)
	}
}

// A question about highlighted words carries them exactly, line breaks and
// quotation marks included, and the thread reads them back unchanged; a
// highlight that runs past its passage is still the passage it starts in.
func TestHighlightedWordsReadBackExactlyIntoTheThread(t *testing.T) {
	words := "closes with a caret.\n\nThe summary says \"how many\" need work"
	question := PassageMessage(PassageAsk{Document: "documents-pass", Title: "One pass", Revision: "16", Address: "17-the-tree-page/1",
		Heading: "17. The tree page", Text: "Every branch opens and closes with a caret.", Question: "Why both?", Highlight: words})
	want := "The words they highlighted, from this passage on, which the question is about: " +
		`"closes with a caret.\n\nThe summary says \"how many\" need work"` + "\n"
	if !strings.Contains(question, want) || !strings.HasSuffix(question, "Their question: Why both?") {
		t.Fatalf("the question does not quote the highlighted words on one line before the question:\n%s", question)
	}
	if strings.Contains(PassageMessage(PassageAsk{Document: "documents-pass", Address: "top/1", Question: "Plain?"}), "highlighted") {
		t.Fatal("a question with nothing highlighted says nothing of a highlight")
	}
	at := time.Date(2026, 12, 27, 21, 0, 0, 0, time.UTC)
	conversations := threadConversations{
		recorded: []runstate.Conversation{{ConversationID: "chat-1", Role: domain.RoleProductManager}},
		logs: map[string][]execution.Event{"chat-1": {
			threadEvent(t, at, execution.EventOperatorMessage, question),
			threadEvent(t, at.Add(time.Minute), execution.EventAgentMessage, "Both are said."),
			threadEvent(t, at.Add(2*time.Minute), execution.EventRunCompleted, ""),
		}},
	}
	thread, err := ReadPassageThread(conversations, "documents-pass", "17-the-tree-page/1", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(thread.Messages) != 2 || thread.Messages[0].Highlight != words || thread.Messages[0].Text != "Why both?" ||
		thread.Messages[1].Text != "Both are said." {
		t.Fatalf("the thread reads back %+v", thread.Messages)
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

// A message carrying the passage's identity is in its thread wherever the
// passage stood when it was sent, and one carrying another identity is not;
// a message sent before the passage had one is found by its address and is
// marked as found that way, since the address may now point elsewhere.
func TestAThreadIsReadByThePassagesIdentity(t *testing.T) {
	moved := PassageMessage(PassageAsk{Document: "lending", Revision: "3", Address: "goals/1", Identity: "p0.1", Heading: "Goals", Question: "Before it moved?"})
	if !strings.Contains(moved, "Its identity: p0.1,") {
		t.Fatalf("the message does not carry the identity:\n%s", moved)
	}
	another := PassageMessage(PassageAsk{Document: "lending", Revision: "4", Address: "goals/2", Identity: "p4.1", Question: "A different passage?"})
	older := PassageMessage(PassageAsk{Document: "lending", Revision: "2", Address: "goals/2", Question: "From before identities?"})
	start := time.Date(2026, 12, 27, 18, 0, 0, 0, time.UTC)
	logs := map[string][]execution.Event{"chat-1": {
		threadEvent(t, start, execution.EventOperatorMessage, moved),
		threadEvent(t, start.Add(time.Minute), execution.EventRunCompleted, ""),
		threadEvent(t, start.Add(2*time.Minute), execution.EventOperatorMessage, another),
		threadEvent(t, start.Add(3*time.Minute), execution.EventRunCompleted, ""),
		threadEvent(t, start.Add(4*time.Minute), execution.EventOperatorMessage, older),
		threadEvent(t, start.Add(5*time.Minute), execution.EventRunCompleted, ""),
	}}
	conversations := threadConversations{logs: logs, recorded: []runstate.Conversation{{ConversationID: "chat-1", Role: domain.RoleProductManager}}}
	thread, err := ReadPassageThread(conversations, "lending", "goals/2", "p0.1")
	if err != nil {
		t.Fatal(err)
	}
	if len(thread.Messages) != 2 || thread.Messages[0].Text != "Before it moved?" || thread.Messages[0].ByAddress ||
		thread.Messages[1].Text != "From before identities?" || !thread.Messages[1].ByAddress {
		t.Fatalf("the thread by identity holds %+v", thread.Messages)
	}
}

// One message answered in three parts, two of them in the turns after the
// first that hand her back what she asked to read, shows every part as it is
// recorded, in order, and waits while her conversation is held for it: from
// before her first word, through each later turn, until the conversation is
// let go. A message of someone else's in the same conversation ends the
// answer, and nothing she says to it joins the thread.
func TestEveryPartOfAnAnswerAcrossItsTurnsJoinsTheThreadAsItIsRecorded(t *testing.T) {
	question := PassageMessage(PassageAsk{Document: "documents-pass", Title: "One pass", Revision: "16", Address: "17-the-tree-page/1",
		Heading: "17. The tree page", Text: "Every branch opens.", Question: "Why a caret?"})
	start := time.Date(2026, 12, 27, 21, 18, 0, 0, time.UTC)
	script := []struct {
		kind execution.EventType
		text string
	}{
		{execution.EventOperatorMessage, question},
		{execution.EventAgentMessage, "Let me read the tree page's design first.\n\n```yoyodyne-repository\n{\"reads\":[]}\n```"},
		{execution.EventRunCompleted, ""},
		{execution.EventAgentMessage, "The design says the tree uses a caret."},
		{execution.EventAgentMessage, "```yoyodyne-tracker\n{\"actions\":[]}\n```"},
		{execution.EventRunCompleted, ""},
		{execution.EventAgentMessage, "So a caret it is; nothing waits on you."},
		{execution.EventRunCompleted, ""},
		{execution.EventOperatorMessage, "the recurring pass"},
		{execution.EventAgentMessage, "The pass found nothing."},
		{execution.EventRunCompleted, ""},
	}
	recorded := []runstate.Conversation{{ConversationID: "chat-1", Agent: "product-manager", Role: domain.RoleProductManager}}
	wantParts := []string{"Let me read the tree page's design first.", "The design says the tree uses a caret.", "So a caret it is; nothing waits on you."}
	var log []execution.Event
	for index, step := range script {
		log = append(log, threadEvent(t, start.Add(time.Duration(index)*time.Second), step.kind, step.text))
		// Her conversation is held from the question until its last turn ends.
		held := index < 8
		thread, err := ReadPassageThread(threadConversations{recorded: recorded, logs: map[string][]execution.Event{"chat-1": log},
			held: map[string]bool{"product-manager": held}}, "documents-pass", "17-the-tree-page/1", "")
		if err != nil {
			t.Fatal(err)
		}
		parts := []string{}
		for _, message := range thread.Messages[1:] {
			parts = append(parts, message.Text)
		}
		// How many parts have been recorded after each event.
		shown := []int{0, 1, 1, 2, 2, 2, 3, 3, 3, 3, 3}[index]
		if !reflect.DeepEqual(parts, wantParts[:shown]) {
			t.Fatalf("after event %d the answer reads %q, want %q", index+1, parts, wantParts[:shown])
		}
		if thread.Waiting != held {
			t.Fatalf("after event %d the thread waiting = %v, want %v", index+1, thread.Waiting, held)
		}
	}

	// Without the holder's stamp, a turn begun and not yet ended is what says
	// more is coming, and the thread says it could not tell.
	unknown := threadConversations{recorded: recorded, unheld: errors.New("permission denied"),
		logs: map[string][]execution.Event{"chat-1": log[:4]}}
	thread, err := ReadPassageThread(unknown, "documents-pass", "17-the-tree-page/1", "")
	if err != nil || !thread.Waiting || len(thread.Unread) != 1 || !strings.Contains(thread.Unread[0], "still being answered") {
		t.Fatalf("a turn under way with the stamp unreadable reads %+v, %v", thread, err)
	}
	unknown.logs = map[string][]execution.Event{"chat-1": log[:8]}
	if thread, err = ReadPassageThread(unknown, "documents-pass", "17-the-tree-page/1", ""); err != nil || thread.Waiting {
		t.Fatalf("with every turn ended and the stamp unreadable, the thread reads %+v, %v", thread, err)
	}
}

// The passages named as having a thread are the ones ReadPassageThread reads a
// message for, by identity and by address, each with when her latest reply was
// recorded, how many messages it holds and whether the latest has no reply yet:
// not a failed turn's, and not one about another document.
func TestPassagesWithThreadsAreTheOnesAThreadIsReadFor(t *testing.T) {
	ask := func(document, address, identity string) string {
		return PassageMessage(PassageAsk{Document: document, Address: address, Identity: identity, Question: "Why?"})
	}
	start := time.Date(2026, 12, 27, 18, 0, 0, 0, time.UTC)
	var log []execution.Event
	add := func(kind execution.EventType, text string) time.Time {
		at := start.Add(time.Duration(len(log)) * time.Minute)
		log = append(log, threadEvent(t, at, kind, text))
		return at
	}
	add(execution.EventOperatorMessage, ask("lending", "goals/9", "p0.1"))
	add(execution.EventAgentMessage, "First.")
	replied := add(execution.EventAgentMessage, "Second.")
	add(execution.EventRunCompleted, "")
	add(execution.EventAgentMessage, "Never finished.")
	add(execution.EventRunFailed, "")
	add(execution.EventOperatorMessage, ask("lending", "goals/2", ""))
	add(execution.EventRunCompleted, "")
	add(execution.EventOperatorMessage, ask("borrowing", "goals/3", ""))
	add(execution.EventAgentMessage, "About another document.")
	add(execution.EventOperatorMessage, "How is goals/4 of lending?")
	passages := []artifact.Passage{{Address: "goals/1", ID: "p0.1"}, {Address: "goals/2", ID: "p0.2"}, {Address: "goals/3"}, {Address: "goals/4"}, {Address: "goals/9", ID: "p7.1"}}
	conversations := threadConversations{logs: map[string][]execution.Event{"chat-1": log},
		recorded: []runstate.Conversation{{ConversationID: "chat-1", Role: domain.RoleProductManager}, {ConversationID: "chat-2", Role: domain.RoleProductManager}, {ConversationID: "chat-3", Role: domain.RoleArchitect}},
		broken:   map[string]error{"chat-2": errors.New("no permission")}}
	found, unread, err := ReadPassagesWithThreads(conversations, "lending", passages)
	if err != nil {
		t.Fatal(err)
	}
	if want := []PassageWithThread{{Address: "goals/1", RepliedAt: &replied, Messages: 3}, {Address: "goals/2", Messages: 1, NoReplyYet: true}}; !reflect.DeepEqual(found, want) {
		t.Fatalf("passages with threads = %+v, want %+v", found, want)
	}
	if len(unread) != 1 || !strings.Contains(unread[0], "chat-2 could not be read: no permission") {
		t.Fatalf("unread = %q", unread)
	}
	named := map[string]bool{}
	for _, each := range found {
		named[each.Address] = true
	}
	for _, passage := range passages {
		thread, err := ReadPassageThread(conversations, "lending", passage.Address, passage.ID)
		if err != nil {
			t.Fatal(err)
		}
		if (len(thread.Messages) > 0) != named[passage.Address] {
			t.Errorf("%s: named %v, and its thread holds %+v", passage.Address, named[passage.Address], thread.Messages)
		}
		for _, each := range found {
			if each.Address == passage.Address && (each.Messages != len(thread.Messages) || each.NoReplyYet != thread.NoReplyYet) {
				t.Errorf("%s: listed with %d messages and no reply yet %t, and its thread holds %d and says %t", passage.Address, each.Messages, each.NoReplyYet, len(thread.Messages), thread.NoReplyYet)
			}
		}
	}
}
