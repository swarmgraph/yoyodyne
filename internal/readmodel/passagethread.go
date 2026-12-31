package readmodel

// The thread beside one passage on a document's page
// (docs/designs/document-tree-as-the-specification.md, section 7): what the
// owner asked about the passage and the edits he submitted to it, and the Lead
// Product Manager's replies, read back from her conversation.
//
// A question or an edit from the page is an ordinary message in her
// conversation, written in the shape PassageMessage gives it, and the thread is
// every such message about the same document and passage with everything she
// said in answer to it, across every turn the answer took. Until her
// conversation holds a message, the dashboard keeps it in a file of its own
// (runstate.PageMessageStore), and the thread shows it from there. So
// reopening the page, or restarting the dashboard, shows the thread where it
// was, and a message that reached her any other way is never in it.
// How far each message has got is worked out in passagesteps.go.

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

	"github.com/mason-bryant/yoyodyne/internal/artifact"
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
	// Waiting is the changes already waiting to the passage, which an edit's
	// message names so she joins this one to them or replaces them.
	Waiting PassageWaiting
	// Replaces is the identity of an earlier message that failed and that this
	// one is sent in place of, empty where there is none.
	Replaces string
	// To is the role the message goes to, set for an ask for news of an open
	// edit, and empty for the Lead Product Manager.
	To domain.AgentRole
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
	// fieldWaiting opens a line for each change already waiting to the passage.
	fieldWaiting     = "Already waiting to this passage: "
	fieldWaitingWhat = "What to do about what waits: "
	fieldEdit        = "Their edit: "
	fieldChange      = "The change, in words: "
	fieldQuestion    = "Their question: "
	fieldMeaning     = "What they mean by it: "
	// meaningNotSaid stands where an edit was sent with no meaning, and is read
	// back as none.
	meaningNotSaid = "they did not say."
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
		message.WriteString(waitingLines(ask.Waiting))
		fmt.Fprintf(&message, "%s%s\n", fieldEdit, line(ask.Edit))
		fmt.Fprintf(&message, "%s%s\n", fieldChange, line(ask.Change))
		meaning := strings.TrimSpace(ask.Meaning)
		if meaning == "" {
			meaning = meaningNotSaid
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

// maxQuotedWaitingBytes bounds the words quoted from one waiting change, and
// maxQuotedWaiting how many changes are quoted, so what waits never crowds the
// edit out of its own message.
const (
	maxQuotedWaitingBytes = 1500
	maxQuotedWaiting      = 5
)

// waitingLines names each change already waiting to the passage and quotes its
// words, a line each, and says what to do about them. It is empty where nothing
// waits and everything could be read.
func waitingLines(waiting PassageWaiting) string {
	var lines strings.Builder
	for i, change := range waiting.Changes {
		if i == maxQuotedWaiting {
			fmt.Fprintf(&lines, "%s%d more, not quoted here.\n", fieldWaiting, len(waiting.Changes)-i)
			break
		}
		what := "a revision written by the "
		if change.Proposed {
			what = "a change proposed by the "
		}
		fmt.Fprintf(&lines, "%s%s, %s%s", fieldWaiting, change.ID, what, change.By)
		if !change.At.IsZero() {
			lines.WriteString(" on " + change.At.Local().Format("2 January 2006 at 15:04 MST"))
		}
		switch {
		case change.Removes:
			lines.WriteString(", which takes the passage out.\n")
		case change.Proposed:
			fmt.Fprintf(&lines, ", which asks: %q\n", singleLine(change.Words, maxQuotedWaitingBytes))
		default:
			fmt.Fprintf(&lines, ", which would make it read: %q\n", singleLine(change.Words, maxQuotedWaitingBytes))
		}
	}
	if waiting.Unread != "" {
		fmt.Fprintf(&lines, "%snot everything that waits could be read, so there may be more: %s.\n", fieldWaiting, singleLine(waiting.Unread, maxQuotedWaitingBytes))
	}
	if len(waiting.Changes) > 0 {
		fmt.Fprintf(&lines, "%swhere their edit below asks for the same thing, keep the one that waits and say so; where it asks for something different, write or propose it as well, saying which of the two it replaces if it does.\n", fieldWaitingWhat)
	}
	return lines.String()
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
	// AnswerOnItsWay and NoReplyYet are what PassageWithThread says of the same
	// passage.
	AnswerOnItsWay bool `json:"answer_on_its_way,omitempty"`
	NoReplyYet     bool `json:"no_reply_yet,omitempty"`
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
	// ID is the identity the dashboard gave a message of the owner's as it
	// accepted it, and AcceptedAt when that was. A message from before messages
	// had identities has neither, and no step.
	ID         string    `json:"id,omitempty"`
	AcceptedAt time.Time `json:"accepted_at,omitzero"`
	// To is the role a message no conversation holds yet goes to, where that is
	// not the Lead Product Manager, with that role's name in words and the
	// agent whose conversation it is.
	To      domain.AgentRole `json:"to,omitempty"`
	ToTitle string           `json:"to_title,omitempty"`
	ToAgent string           `json:"to_agent,omitempty"`
	PassageStep
}

// PassageConversations is the Lead Product Manager's conversations and their
// logs, and whether one is being answered now. It is satisfied by
// *runstate.ConversationStore, whose TurnsAsked keeps its reading of each log
// and reads only what was appended since, so a thread asked for again, as the
// page does every few seconds while she is answering, does not read her whole
// log again. InFlight reads only the stamp of the process holding the
// conversation, which holds it from the message being recorded until the last
// turn of its answer has ended. WaitingTurns is the turns that have put their
// conversation down while they wait for a provider. PageMessages is the
// messages no conversation is known to hold yet.
type PassageConversations interface {
	Recorded() ([]runstate.Conversation, error)
	PageMessages() ([]runstate.PageMessage, []string, error)
	WaitingTurns() ([]runstate.ConversationWait, error)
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
	reading, err := readPageMessages(conversations)
	if err != nil {
		return PassageThread{}, err
	}
	messages, answering := reading.messagesOf(document, address, identity)
	thread.Messages = append(thread.Messages, messages...)
	for _, log := range answering {
		thread.Waiting = thread.Waiting || log.held()
	}
	for _, message := range thread.Messages {
		thread.AnswerOnItsWay = thread.AnswerOnItsWay || message.answerOnItsWay()
	}
	thread.Unread = reading.unread
	thread.NoReplyYet = noReplyYet(thread.Messages)
	return thread, nil
}

// messagesOf is every message of one passage's thread, oldest first, with the
// logs whose latest operator message is one of them, which she may still be
// answering.
func (p *pageMessages) messagesOf(document, address, identity string) (messages []PassageThreadMessage, answering []*pageMessageLog) {
	for _, kept := range p.kept {
		if message, ok := passageMessageIn(kept.Message, document, address, identity); ok {
			messages = append(messages, keptThreadMessage(message, kept))
		}
	}
	for _, log := range p.logs {
		found, latest := log.threadOf(document, address, identity)
		messages = append(messages, found...)
		if latest {
			answering = append(answering, log)
		}
	}
	sort.SliceStable(messages, func(i, j int) bool { return messages[i].At.Before(messages[j].At) })
	return messages, answering
}

// noReplyYet reports whether the owner's latest message in a thread was sent
// and has no reply after it. One that never reached a conversation, or may not
// have, was not sent as far as anybody can tell, and its step says that.
func noReplyYet(messages []PassageThreadMessage) bool {
	if len(messages) == 0 {
		return false
	}
	last := messages[len(messages)-1]
	return last.From == "you" && last.Step != StepNotSent && last.Step != StepNotKnown
}

// pageMessages is every message sent from a document's page, and what could
// not be read of them, in words.
type pageMessages struct {
	conversations PassageConversations
	// kept is the messages in the dashboard's folder that no log read here
	// holds.
	kept   []runstate.PageMessage
	logs   []*pageMessageLog
	unread []string
	// waits is the turns waiting for a provider, read once they are asked for.
	waits     []runstate.ConversationWait
	waitsRead bool
}

// pageMessageLog is what the kept reading of one of her conversations' logs
// holds: the messages from a document's page, and the answers to them.
type pageMessageLog struct {
	reading      *pageMessages
	conversation runstate.Conversation
	exchanges    []passageExchange
	unanswered   map[uint64]unansweredLine
	// heldBefore is the conversation held as its log was about to be read, and
	// heldAfter the same asked again afterwards, once it is asked for.
	heldBefore bool
	heldAfter  *bool
}

// readPageMessages reads the dashboard's folder of messages first and then
// every conversation the Lead Product Manager holds through its kept reading,
// so a message moving from the one to the other in between is never missed. One
// found in both is taken from the log.
func readPageMessages(conversations PassageConversations) (*pageMessages, error) {
	reading := &pageMessages{conversations: conversations}
	folder, unread, err := conversations.PageMessages()
	reading.unread = unread
	if err != nil {
		reading.unread = append(reading.unread, fmt.Sprintf("the messages on their way could not be read: %v", err))
	}
	if err := reading.readLogs(); err != nil {
		return nil, err
	}
	logged := make(map[string]bool)
	for _, log := range reading.logs {
		for _, exchange := range log.exchanges {
			logged[exchange.mark.ID] = true
		}
	}
	for _, kept := range folder {
		if !logged[kept.ID] {
			reading.kept = append(reading.kept, kept)
		}
	}
	return reading, nil
}

func (p *pageMessages) readLogs() error {
	conversations := p.conversations
	recorded, err := conversations.Recorded()
	if err != nil {
		return fmt.Errorf("the Lead Product Manager's conversations could not be read: %w", err)
	}
	for _, conversation := range recorded {
		if conversation.Role != domain.RoleProductManager || conversation.ConversationID == "" {
			continue
		}
		// A failure here is said where the answer matters (held).
		heldBefore, _ := conversations.InFlight(conversation.Identity())
		events, skipped, err := conversations.TurnsAsked(conversation.ConversationID, passageThreadReading, fromThePage)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			p.unread = append(p.unread, fmt.Sprintf("the log of conversation %s could not be read: %v", conversation.ConversationID, err))
			continue
		}
		for _, line := range skipped {
			p.unread = append(p.unread, fmt.Sprintf("line %d of the log of conversation %s could not be read: %s", line.Line, conversation.ConversationID, line.Problem))
		}
		exchanges, unanswered := exchangesIn(events)
		p.logs = append(p.logs, &pageMessageLog{reading: p, conversation: conversation,
			exchanges: exchanges, unanswered: unanswered, heldBefore: heldBefore})
	}
	return nil
}

// threadOf is the thread's messages in one conversation's log, and whether the
// latest operator message is the owner's about this passage, which she may
// still be answering. Lines carrying one identity are one message, with the
// replies after each of them.
func (l *pageMessageLog) threadOf(document, address, identity string) (found []PassageThreadMessage, answering bool) {
	seen := make(map[string]bool)
	for _, exchange := range l.exchanges {
		// Most messages kept are about other documents, so each is held to this
		// one before it is read into its parts.
		answering = strings.Contains(exchange.text, "\n"+fieldDocument+document+" (")
		if !answering {
			continue
		}
		var message PassageThreadMessage
		if message, answering = passageMessageIn(exchange.text, document, address, identity); !answering {
			continue
		}
		if id := exchange.mark.ID; id == "" || !seen[id] {
			seen[id] = true
			message.At = exchange.at
			message.ID, message.AcceptedAt = id, exchange.mark.AcceptedAt
			message.PassageStep = l.stepOf(exchange)
			found = append(found, message)
		}
		found = append(found, exchange.replies...)
	}
	return found, answering
}

// passageExchange is one operator message in a log and everything she said in
// answer to it.
type passageExchange struct {
	text    string
	at      time.Time
	replies []PassageThreadMessage
	// turnOpen is a turn of the answer begun and not yet ended, and ended when
	// the latest turn of it that completed did.
	turnOpen bool
	ended    time.Time
	// sequence is the line's own number, and message the number of the line
	// that first recorded the message, which differ where it was tried again.
	sequence, message uint64
	// mark is the identity a message sent from the page carries.
	mark runstate.PageMessageMark
}

// exchangesIn is a log's operator messages in order, each with her answer. Her
// answer to a message from the page is every reply she gave after it, in every
// turn, until the next operator message: a message is answered in one or more
// turns, and the turns after the first hand her back what the one before asked
// for, such as a reading of the repository, with no message of their own. So
// each part shows as it is recorded. A turn that failed said nothing that
// counts, so its replies are taken back. Beside them is the latest line saying
// each message went unanswered, by the message's number.
func exchangesIn(events []execution.Event) ([]passageExchange, map[uint64]unansweredLine) {
	var exchanges []passageExchange
	unanswered := make(map[uint64]unansweredLine)
	// turnFrom is where the replies of the turn under way begin.
	turnFrom := 0
	for _, event := range events {
		if event.Type == execution.EventOperatorMessage {
			mark, _ := runstate.PageMessageMarkOf(event)
			exchanges = append(exchanges, passageExchange{text: eventMessage(event), at: event.Timestamp, turnOpen: true,
				sequence: event.Sequence, message: messageNumber(event), mark: mark})
			turnFrom = 0
			continue
		}
		if event.Type == execution.EventMessageUnanswered {
			unanswered[messageNumber(event)] = unansweredLine{sequence: event.Sequence, at: event.Timestamp, reason: unansweredReason(event)}
			continue
		}
		if len(exchanges) == 0 {
			continue
		}
		latest := &exchanges[len(exchanges)-1]
		switch event.Type {
		case execution.EventAgentMessage:
			latest.turnOpen = true
			if text := withoutBlocks(eventMessage(event)); text != "" {
				latest.replies = append(latest.replies, PassageThreadMessage{From: "lead-product-manager", At: event.Timestamp, Kind: "reply", Text: text})
			}
		case execution.EventRunFailed:
			latest.replies = latest.replies[:turnFrom]
			latest.turnOpen = false
		case execution.EventRunCompleted:
			latest.turnOpen, turnFrom, latest.ended = false, len(latest.replies), event.Timestamp
		}
	}
	return exchanges, unanswered
}

// PassageWithThread is one passage of a document that has a thread.
type PassageWithThread struct {
	Address string `json:"address"`
	// RepliedAt is when her latest reply in the thread was recorded, left out
	// where she has not replied.
	RepliedAt *time.Time `json:"replied_at,omitempty"`
	// Messages is how many messages the thread holds, both sides counted.
	Messages int `json:"messages"`
	// PassageStep is the step of the owner's latest message about it that has
	// one, and AnswerOnItsWay says any message about it is on its way or being
	// answered.
	PassageStep
	AnswerOnItsWay bool `json:"answer_on_its_way,omitempty"`
	// NoReplyYet is the owner's latest message having been sent with no reply
	// after it, whether or not one is on its way.
	NoReplyYet bool `json:"no_reply_yet,omitempty"`
}

// ReadPassagesWithThreads names, of the passages given, those whose thread
// ReadPassageThread would read a message in, by the same rule and through the
// same kept reading of each log, in the order given. What could not be read is
// answered in words beside what could; an error is the conversations not being
// readable at all.
func ReadPassagesWithThreads(conversations PassageConversations, document string, passages []artifact.Passage) ([]PassageWithThread, []string, error) {
	reading, err := readPageMessages(conversations)
	if err != nil {
		return nil, nil, err
	}
	var found []PassageWithThread
	for _, passage := range passages {
		messages, _ := reading.messagesOf(document, passage.Address, passage.ID)
		if len(messages) == 0 {
			continue
		}
		each := PassageWithThread{Address: passage.Address, Messages: len(messages), NoReplyYet: noReplyYet(messages)}
		for _, message := range messages {
			if message.From != "you" {
				at := message.At
				each.RepliedAt = &at
				continue
			}
			each.AnswerOnItsWay = each.AnswerOnItsWay || message.answerOnItsWay()
			if message.Step != "" {
				each.PassageStep = message.PassageStep
			}
		}
		found = append(found, each)
	}
	return found, reading.unread, nil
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
			if meaning := strings.TrimSpace(strings.TrimPrefix(rest, fieldMeaning)); meaning != meaningNotSaid {
				message.Meaning = meaning
			}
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
