package readmodel

// The thread beside one passage on a document's page
// (docs/designs/document-tree-as-the-specification.md, section 7): what the
// owner asked about the passage and the edits he submitted to it, and the Lead
// Product Manager's replies, read back from her conversation.
//
// Nothing about a thread is stored apart from the conversation. A question or
// an edit from the page is an ordinary message in her conversation, written in
// the shape PassageMessage gives it, and the thread is every such message
// about the same document and passage with everything she said in answer to
// it, across every turn the answer took. So
// reopening the page, or restarting the dashboard, shows the thread where it
// was, and a message that reached her any other way is never in it.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// passageAddressShape is a passage's address as the page and the harness
// write it (internal/artifact/passages.go): the anchor of the heading above
// it, or "top", and its place under that heading counted from 1.
var passageAddressShape = regexp.MustCompile(`^[\p{L}\p{N}_-]{1,160}/[1-9][0-9]{0,5}$`)

// ValidPassageAddress reports an address of a passage's shape.
func ValidPassageAddress(address string) bool { return passageAddressShape.MatchString(address) }

// passageIdentityShape is a passage's identity as a document's header records
// it (internal/artifact/passagematch.go), such as p12.3.
var passageIdentityShape = regexp.MustCompile(`^p[0-9]{1,9}\.[0-9]{1,9}$`)

// ValidPassageIdentity reports an identity of a passage's shape.
func ValidPassageIdentity(identity string) bool { return passageIdentityShape.MatchString(identity) }

// PassageAsk is one question about a passage, or one edit to it, as the
// owner sends it from the page.
type PassageAsk struct {
	// Asker is who sends it, in words: "The operator", or a person's name
	// where it came through the one dashboard.
	Asker string
	// Document and Title name the document, and Revision is the revision the
	// page read, empty where its header records none.
	Document string
	Title    string
	Revision string
	// Address is the passage's heading and place, Identity its identity where
	// the header records one, Heading the headings above it in words, and
	// Text the passage as the page showed it.
	Address  string
	Identity string
	Heading  string
	Text     string
	// Question is what the owner asks, and Draft an edit he has not
	// submitted, which the question is sent with.
	Question string
	Draft    string
	// Highlight is the words the owner highlighted on the page, exactly as
	// the browser gave them, which a question is sent about. A highlight
	// running over several passages is quoted whole and addressed to the
	// passage it starts in, which is the one Address names.
	Highlight string
	// Edit, Change and Meaning are a submitted edit: the passage as he would
	// have it, the change in words, and what he means by it.
	Edit    string
	Change  string
	Meaning string
}

// IsEdit reports an ask that submits an edit rather than asking a question.
func (a PassageAsk) IsEdit() bool { return strings.TrimSpace(a.Edit) != "" }

// The opening line of each kind of message, which is what marks a message as
// one from the page. The fields under it are on lines of their own, each
// value on one line, with the one value that may run over several lines, the
// question or the meaning, last. The highlighted words are written as a quoted
// string, so the exact words, line breaks included, stay on one line and are
// read back unchanged.
const (
	passageQuestionOpening = "asks about one passage, from the document page. Answer the question; it decides nothing."
	passageEditOpening     = "submits an edit to one passage, from the document page, as their own message. Write the revision where the document is yours, or propose it to the role that owns it, so the usual approval decides it."
)

const (
	fieldDocument = "Document: "
	fieldPassage  = "Passage: "
	fieldIdentity = "Its identity: "
	fieldReads    = "The passage reads: "
	fieldDraft    = "Their draft edit, not submitted: "
	// fieldHighlight is followed by the words as a Go quoted string.
	fieldHighlight = "The words they highlighted, from this passage on, which the question is about: "
	fieldEdit      = "Their edit: "
	fieldChange    = "The change, in words: "
	fieldQuestion  = "Their question: "
	fieldMeaning   = "What they mean by it: "
)

// PassageMessage is the message an ask is sent to the Lead Product Manager as.
// ReadPassageThread reads the same shape back, so the two are kept here
// together.
func PassageMessage(ask PassageAsk) string {
	line := func(value string) string { return strings.Join(strings.Fields(value), " ") }
	asker := line(ask.Asker)
	if asker == "" {
		asker = "The operator"
	}
	revision := "revision " + line(ask.Revision)
	if line(ask.Revision) == "" {
		revision = "a revision its header does not record"
	}
	var message strings.Builder
	opening := passageQuestionOpening
	if ask.IsEdit() {
		opening = passageEditOpening
	}
	fmt.Fprintf(&message, "%s %s\n", asker, opening)
	fmt.Fprintf(&message, "%s%s (%q), %s\n", fieldDocument, ask.Document, line(ask.Title), revision)
	fmt.Fprintf(&message, "%s%s, the passage under %q\n", fieldPassage, ask.Address, line(ask.Heading))
	if identity := line(ask.Identity); identity != "" {
		fmt.Fprintf(&message, "%s%s, which it keeps when it is reworded\n", fieldIdentity, identity)
	}
	fmt.Fprintf(&message, "%s%s\n", fieldReads, line(ask.Text))
	if ask.IsEdit() {
		fmt.Fprintf(&message, "%s%s\n", fieldEdit, line(ask.Edit))
		fmt.Fprintf(&message, "%s%s\n", fieldChange, line(ask.Change))
		meaning := strings.TrimSpace(ask.Meaning)
		if meaning == "" {
			meaning = "they did not say."
		}
		fmt.Fprintf(&message, "%s%s", fieldMeaning, meaning)
		return message.String()
	}
	if draft := line(ask.Draft); draft != "" {
		fmt.Fprintf(&message, "%s%s\n", fieldDraft, draft)
	}
	if strings.TrimSpace(ask.Highlight) != "" {
		fmt.Fprintf(&message, "%s%s\n", fieldHighlight, strconv.Quote(ask.Highlight))
	}
	fmt.Fprintf(&message, "%s%s", fieldQuestion, strings.TrimSpace(ask.Question))
	return message.String()
}

// PassageThread is the thread beside one passage.
type PassageThread struct {
	Document string `json:"document"`
	Passage  string `json:"passage"`
	// Identity is the passage's identity the thread was read for, where it
	// has one: a message carrying it is in the thread wherever the passage
	// stood when it was sent.
	Identity string `json:"identity,omitempty"`
	// Messages are oldest first, so the newest is last.
	Messages []PassageThreadMessage `json:"messages"`
	// Waiting is a message from the owner that she is still answering: it is
	// the latest message in her conversation, and the conversation is still
	// held for it, so more of her answer may come.
	Waiting bool `json:"waiting"`
	// Unread is what could not be read, in words, beside what could.
	Unread []string `json:"unread,omitempty"`
}

// PassageThreadMessage is one message in a thread: the owner's question or
// edit, or her reply.
type PassageThreadMessage struct {
	// From is "you" for the owner and "lead-product-manager" for her.
	From string    `json:"from"`
	At   time.Time `json:"at"`
	// Kind is "question", "edit" or "reply".
	Kind string `json:"kind"`
	// Revision is the revision the owner's message was written against.
	Revision string `json:"revision,omitempty"`
	// ByAddress is a message sent before the passage had an identity, found
	// by its address at the revision it names, which may now point elsewhere.
	ByAddress bool `json:"by_address,omitempty"`
	// Text is the question, the edit, or the reply.
	Text string `json:"text"`
	// Draft is the edit a question was sent with; Change and Meaning are a
	// submitted edit's change in words and what the owner meant by it.
	Draft   string `json:"draft,omitempty"`
	Change  string `json:"change,omitempty"`
	Meaning string `json:"meaning,omitempty"`
	// Highlight is the words the owner highlighted that a question was about,
	// exactly as sent.
	Highlight string `json:"highlight,omitempty"`
}

// PassageConversations is the Lead Product Manager's conversations and their
// logs, and whether one is being answered now. It is satisfied by
// *runstate.ConversationStore, whose TurnsAsked keeps its reading of each log
// and reads only what was appended since, so a thread asked for again, as the
// page does every few seconds while she is answering, does not read her whole
// log again. InFlight reads only the stamp of the process holding the
// conversation, which holds it from the message being recorded until the last
// turn of its answer has ended.
type PassageConversations interface {
	Recorded() ([]runstate.Conversation, error)
	TurnsAsked(conversationID, reading string, asks func(execution.Event) bool) ([]execution.Event, []runstate.SkippedLine, error)
	InFlight(identity runstate.ConversationIdentity) (bool, error)
}

// passageThreadReading names the kept reading of each log that holds the page's
// messages (fromThePage). It changes whenever fromThePage does, so no kept
// reading answers for what an earlier build counted as a page message.
const passageThreadReading = "passage thread 2"

// fromThePage reports a message sent from a document's page, about any
// document and passage: its first line ends with one of the openings
// PassageMessage writes. Which document and passage it is about is read by
// passageMessageIn, so one kept reading serves every thread.
func fromThePage(event execution.Event) bool {
	first, _, _ := strings.Cut(eventMessage(event), "\n")
	return strings.HasSuffix(first, passageQuestionOpening) || strings.HasSuffix(first, passageEditOpening)
}

// ReadPassageThread reads the thread beside one passage out of every
// conversation the Lead Product Manager holds, by its identity where it has
// one and by its address otherwise. A log that cannot be read, or a line in
// it that would not decode, is said under Unread rather than taken for a
// thread with nothing in it; an error is the conversations not being readable
// at all.
func ReadPassageThread(conversations PassageConversations, document, address, identity string) (PassageThread, error) {
	thread := PassageThread{Document: document, Passage: address, Identity: identity, Messages: []PassageThreadMessage{}}
	recorded, err := conversations.Recorded()
	if err != nil {
		return PassageThread{}, fmt.Errorf("the Lead Product Manager's conversations could not be read: %w", err)
	}
	for _, conversation := range recorded {
		if conversation.Role != domain.RoleProductManager || conversation.ConversationID == "" {
			continue
		}
		events, skipped, err := conversations.TurnsAsked(conversation.ConversationID, passageThreadReading, fromThePage)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			thread.Unread = append(thread.Unread, fmt.Sprintf("the log of conversation %s could not be read: %v", conversation.ConversationID, err))
			continue
		}
		for _, line := range skipped {
			thread.Unread = append(thread.Unread, fmt.Sprintf("line %d of the log of conversation %s could not be read: %s", line.Line, conversation.ConversationID, line.Problem))
		}
		messages, answering, turnOpen := threadIn(events, document, address, identity)
		thread.Messages = append(thread.Messages, messages...)
		if !answering {
			continue
		}
		held, err := conversations.InFlight(conversation.Identity())
		if err != nil {
			// Without the stamp, a turn of her answer begun and not yet ended
			// is the one sign left that more of it is coming.
			thread.Unread = append(thread.Unread, fmt.Sprintf("whether conversation %s is still being answered could not be read: %v", conversation.ConversationID, err))
			held = turnOpen
		}
		thread.Waiting = thread.Waiting || held
	}
	sort.SliceStable(thread.Messages, func(i, j int) bool { return thread.Messages[i].At.Before(thread.Messages[j].At) })
	return thread, nil
}

// threadIn is the thread's messages in one conversation's log, read whole or
// as TurnsAsked keeps it, which gives the same answer. Her answer to a message
// from the page is every reply she gave after it, in every turn, until the
// next operator message: a message is answered in one or more turns, and the
// turns after the first hand her back what the one before asked for, such as
// a reading of the repository, with no message of their own. So each part
// shows as it is recorded. A turn that failed said nothing that counts, so its
// replies are taken back. It also reports whether the latest operator message
// is the owner's about this passage, which she may still be answering, and
// whether a turn of that answer has begun and not yet ended.
func threadIn(events []execution.Event, document, address, identity string) (found []PassageThreadMessage, answering, turnOpen bool) {
	// turnFrom is where the replies of the turn under way begin in found.
	turnFrom := 0
	for _, event := range events {
		switch event.Type {
		case execution.EventOperatorMessage:
			message, ok := passageMessageIn(eventMessage(event), document, address, identity)
			if ok {
				message.At = event.Timestamp
				found = append(found, message)
			}
			answering, turnOpen, turnFrom = ok, ok, len(found)
		case execution.EventAgentMessage:
			if !answering {
				continue
			}
			turnOpen = true
			if text := withoutBlocks(eventMessage(event)); text != "" {
				found = append(found, PassageThreadMessage{From: "lead-product-manager", At: event.Timestamp, Kind: "reply", Text: text})
			}
		case execution.EventRunFailed:
			if answering {
				found = found[:turnFrom]
			}
			turnOpen, turnFrom = false, len(found)
		case execution.EventRunCompleted:
			turnOpen, turnFrom = false, len(found)
		}
	}
	return found, answering, turnOpen
}

// passageMessageIn reads a message from the page about this document and
// passage back into its parts, and reports whether it is one. A message
// carrying an identity is about the passage with that identity wherever it
// stood; one carrying none is about the passage at its address, and is marked
// as found that way where the passage now has an identity.
func passageMessageIn(text, document, address, identity string) (PassageThreadMessage, bool) {
	lines := strings.Split(text, "\n")
	if len(lines) < 4 {
		return PassageThreadMessage{}, false
	}
	edit := strings.HasSuffix(lines[0], passageEditOpening)
	if !edit && !strings.HasSuffix(lines[0], passageQuestionOpening) {
		return PassageThreadMessage{}, false
	}
	named, ok := strings.CutPrefix(lines[1], fieldDocument)
	if !ok || !strings.HasPrefix(named, document+" (") {
		return PassageThreadMessage{}, false
	}
	at, ok := strings.CutPrefix(lines[2], fieldPassage)
	if !ok {
		return PassageThreadMessage{}, false
	}
	sentIdentity := ""
	if named, found := strings.CutPrefix(lines[3], fieldIdentity); found {
		sentIdentity, _, _ = strings.Cut(named, ",")
	}
	message := PassageThreadMessage{From: "you", Kind: "question"}
	switch atAddress := strings.HasPrefix(at, address+", "); {
	case sentIdentity != "" && identity != "":
		if sentIdentity != identity {
			return PassageThreadMessage{}, false
		}
	case !atAddress:
		return PassageThreadMessage{}, false
	case identity != "":
		message.ByAddress = true
	}
	if edit {
		message.Kind = "edit"
	}
	if cut := strings.LastIndex(named, ", revision "); cut >= 0 {
		message.Revision = named[cut+len(", revision "):]
	}
	for index, line := range lines[3:] {
		rest := strings.Join(lines[3+index:], "\n")
		switch {
		case strings.HasPrefix(line, fieldDraft):
			message.Draft = strings.TrimPrefix(line, fieldDraft)
		case strings.HasPrefix(line, fieldHighlight):
			if words, err := strconv.Unquote(strings.TrimPrefix(line, fieldHighlight)); err == nil {
				message.Highlight = words
			}
		case strings.HasPrefix(line, fieldEdit):
			message.Text = strings.TrimPrefix(line, fieldEdit)
		case strings.HasPrefix(line, fieldChange):
			message.Change = strings.TrimPrefix(line, fieldChange)
		case strings.HasPrefix(line, fieldQuestion):
			message.Text = strings.TrimSpace(strings.TrimPrefix(rest, fieldQuestion))
			return message, true
		case strings.HasPrefix(line, fieldMeaning):
			message.Meaning = strings.TrimSpace(strings.TrimPrefix(rest, fieldMeaning))
			return message, true
		}
	}
	return message, message.Text != ""
}

// replyBlock is a block a role writes for the harness at the end of a reply,
// which says nothing to the owner reading the thread.
var replyBlock = regexp.MustCompile("(?s)```yoyodyne-[a-z-]+\\s*\\n.*?```")

// eventMessage is the text one recorded message carries, either side's, or
// "" for a payload the harness did not write.
func eventMessage(event execution.Event) string {
	var payload struct {
		Text string `json:"text"`
	}
	if len(event.Payload) == 0 || json.Unmarshal(event.Payload, &payload) != nil {
		return ""
	}
	return strings.TrimSpace(payload.Text)
}

func withoutBlocks(text string) string {
	return strings.TrimSpace(replyBlock.ReplaceAllString(text, ""))
}
