package cli

// Sending what a person wrote on a document's page, at most once, whatever
// becomes of the dashboard meanwhile
// (docs/designs/messages-sent-from-a-document-page.md, sections 1 to 3).
//
// The message is kept in a file of its own from before the page is told it was
// accepted until the conversation holds it (runstate.PageMessageStore). The
// dashboard that accepts it holds its lock and sends it. Where that dashboard
// stops first, the file stays as it is, and the next look of any dashboard
// (lookForMessages) takes the lock and sends it.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

const (
	// pageMessageLookEvery is how often a dashboard looks for messages nobody is
	// sending.
	pageMessageLookEvery = 15 * time.Second
	// pageMessageSendWithin is how old a message may be and still be sent: past
	// it the passage may have changed, so the person decides.
	pageMessageSendWithin = 24 * time.Hour
	// pageMessageEndingKept is how long a message that ended without being
	// recorded is shown.
	pageMessageEndingKept = 7 * 24 * time.Hour
	// maxPageMessageReason bounds the reason an ending keeps.
	maxPageMessageReason = 2000
)

// pageMessageRecords is what sending a message from a document's page reads
// and writes.
type pageMessageRecords struct {
	messages      *runstate.PageMessageStore
	conversations *runstate.ConversationStore
	moving        chat.Moving
	redactor      execution.Redactor
}

func openPageMessageRecords(configPath string) (pageMessageRecords, error) {
	resolved, err := loadConfiguration(configPath)
	if err != nil {
		return pageMessageRecords{}, err
	}
	stateRoot, err := productStateRoot(resolved)
	if err != nil {
		return pageMessageRecords{}, err
	}
	return pageMessageRecordsIn(stateRoot, resolved.Config.Product.ID)
}

func pageMessageRecordsIn(stateRoot string, productID domain.ProductID) (pageMessageRecords, error) {
	messages, err := runstate.NewPageMessageStore(stateRoot, productID)
	if err != nil {
		return pageMessageRecords{}, err
	}
	conversations, err := runstate.NewConversationStore(stateRoot, productID)
	if err != nil {
		return pageMessageRecords{}, err
	}
	moving, err := runstate.NewMovingStore(stateRoot)
	if err != nil {
		return pageMessageRecords{}, err
	}
	return pageMessageRecords{messages: messages, conversations: conversations, moving: moving,
		redactor: execution.NewRedactor(execution.SensitiveEnvironmentValues(os.Environ())...)}, nil
}

// pageSend is one sending of a kept message, handed to the conversation it
// goes to. Every method but failed is called by the process holding the
// message's lock.
type pageSend struct {
	records pageMessageRecords
	held    *runstate.HeldPageMessage
	// lifetime is the dashboard's own. One that is stopping writes no ending.
	lifetime context.Context
	stderr   io.Writer
	// settled says the message is on a log or its ending is written, so nothing
	// more is to be done with its file; waits says it could not be sent yet for
	// a reason that passes; and failure is why it was not sent otherwise.
	settled bool
	waits   bool
	failure error
}

// failed notes why the conversation did not take the message. A nil pageSend
// is a message from anywhere else.
func (p *pageSend) failed(err error) {
	if p != nil && p.failure == nil {
		p.failure = err
		p.waits = p.waits || errors.Is(err, runstate.ErrConversationHeld)
	}
}

// record puts the message on the conversation's log, under the hold on that
// conversation, and removes its file. It reports whether a turn is to be taken
// for it: not where an earlier attempt had arrived, and not where whether it
// did cannot be told.
func (p *pageSend) record(session *chat.Session) bool {
	message := p.held.Message()
	if message.Attempt != nil && p.settleAttempt() {
		return false
	}
	if p.lifetime.Err() != nil {
		p.waits = true
		return false
	}
	conversationID := session.Evidence().ConversationID
	size, err := p.records.conversations.LogBytes(conversationID)
	if err == nil {
		err = p.held.Attempt(runstate.PageMessageAttempt{ConversationID: conversationID, LogBytes: size})
	}
	if err != nil {
		p.failed(err)
		return false
	}
	if err := session.RecordPageMessage(message.Message, runstate.PageMessageMark{ID: message.ID, AcceptedAt: message.AcceptedAt}); err != nil {
		// The error may have come after the line was written.
		fmt.Fprintf(p.stderr, "recording a message from a document's page failed: %v\n", err)
		if !p.settleAttempt() {
			p.failed(err)
		}
		return false
	}
	p.arrived()
	return true
}

// arrived removes the file of a message a log holds. A file that could not be
// removed is found by a later look, which finds the message on the log too.
func (p *pageSend) arrived() {
	p.settled = true
	if err := p.held.Remove(); err != nil {
		fmt.Fprintf(p.stderr, "a message from a document's page reached its conversation, and its file stays until it can be removed: %v\n", err)
	}
}

// settleAttempt settles an attempt the message's file names, against the log
// it names. It reports false where the message was certainly not recorded, so
// it may be sent.
func (p *pageSend) settleAttempt() bool {
	message := p.held.Message()
	arrived, err := p.records.conversations.PageMessageArrived(*message.Attempt, message.ID)
	switch {
	case err != nil:
		p.end(true, "Whether it was recorded could not be told: "+err.Error()+".")
	case arrived:
		p.arrived()
	default:
		return false
	}
	return true
}

// end writes how the message ended without being recorded, unless the
// dashboard is stopping: then the next one takes the message up.
func (p *pageSend) end(notKnown bool, reason string) {
	p.settled = true
	if p.lifetime.Err() != nil {
		return
	}
	reason = oneline.Fold(p.records.redactor.Redact(reason), maxPageMessageReason)
	if err := p.held.End(runstate.PageMessageEnding{NotKnown: notKnown, Reason: reason, At: time.Now()}); err != nil {
		fmt.Fprintf(p.stderr, "how a message from a document's page ended could not be written: %v\n", err)
	}
}

// finish settles what the sending left unsettled and lets the message go. A
// message that is not settled either waits, and a later look sends it, or was
// certainly not recorded.
func (p *pageSend) finish() {
	if !p.settled && !p.waits && p.lifetime.Err() == nil && chat.MovingRefusal(p.records.moving) == "" {
		reason := "the conversation it goes to could not be opened"
		if p.failure != nil {
			reason = p.failure.Error()
		}
		p.end(false, reason)
	}
	if err := p.held.Release(); err != nil {
		fmt.Fprintf(p.stderr, "the lock on a message from a document's page could not be let go: %v\n", err)
	}
}

// messageKey is whose conversation a message goes to, as asking keys it.
func messageKey(role domain.AgentRole, agent string) string { return string(role) + ":" + agent }

// begin marks a conversation as having a message of this dashboard's on its
// way, and reports false where it has one already.
func (a *dashboardActor) begin(key string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.asking[key] {
		return false
	}
	a.asking[key] = true
	return true
}

func (a *dashboardActor) ended(key string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.asking, key)
}

// beginAsk is begin for a person's new message, which is also refused while a
// kept message waits to be sent to the same conversation, so the order they
// were sent in holds across a restart.
func (a *dashboardActor) beginAsk(records pageMessageRecords, role domain.AgentRole, agent, again string) (string, error) {
	key := messageKey(role, agent)
	if !a.begin(key) {
		return "", fmt.Errorf("a message from this dashboard to the %s is still being answered; %s once it has been", role.Title(), again)
	}
	kept, _, err := records.messages.Messages()
	if err != nil {
		a.ended(key)
		return "", err
	}
	for _, message := range kept {
		if message.Ending == nil && messageKey(message.Role, message.Agent) == key {
			a.ended(key)
			return "", fmt.Errorf("a message from a document's page is still on its way to the %s; %s once it has been answered", role.Title(), again)
		}
	}
	return key, nil
}

// sendKept puts one kept message to its conversation and settles its file. The
// caller holds the message's lock and has begun its key; both are let go here.
func (a *dashboardActor) sendKept(records pageMessageRecords, held *runstate.HeldPageMessage, key string) {
	defer a.ended(key)
	message := held.Message()
	send := &pageSend{records: records, held: held, lifetime: a.lifetime, stderr: a.stderr}
	defer send.finish()
	code := a.converse(a.lifetime, message.Role, conversationRequest{
		agentName: message.Agent, configPath: a.configPath, message: message.Message, jsonOutput: true, mainThread: true, page: send,
	}, strings.NewReader(""), io.Discard, a.stderr)
	if code != 0 && !send.waits {
		fmt.Fprintf(a.stderr, "the message about passage %s of %s, sent from the dashboard, was not answered by the %s; its thread on the document's page says why\n",
			message.Passage, message.Document, message.Role.Title())
	}
}

// keepSending looks for messages nobody is sending, at once and then every
// pageMessageLookEvery, until the dashboard stops.
func (a *dashboardActor) keepSending() {
	ticker := time.NewTicker(pageMessageLookEvery)
	defer ticker.Stop()
	said := ""
	for {
		// The same trouble is said once, not every fifteen seconds.
		problem := ""
		if err := a.lookForMessages(time.Now()); err != nil {
			problem = err.Error()
		}
		if problem != said && problem != "" {
			fmt.Fprintf(a.stderr, "looking for messages from document pages still to be sent: %s\n", problem)
		}
		said = problem
		select {
		case <-a.lifetime.Done():
			return
		case <-ticker.C:
		}
	}
}

// lookForMessages takes up each message with no ending whose lock is free, the
// one accepted first ahead: it sends one accepted within
// pageMessageSendWithin and ends an older one. It also removes a message whose
// ending has been shown for pageMessageEndingKept.
func (a *dashboardActor) lookForMessages(now time.Time) error {
	records, err := a.records()
	if err != nil {
		return err
	}
	if chat.MovingRefusal(records.moving) != "" {
		return nil // The messages wait until the move is over.
	}
	messages, unread, err := records.messages.Messages()
	if err != nil {
		return err
	}
	var problems []error
	for _, problem := range unread {
		problems = append(problems, errors.New(problem))
	}
	// passed is the conversations an earlier message still waits for.
	passed := make(map[string]bool)
	for _, message := range messages {
		if message.Ending != nil {
			if now.Sub(message.Ending.At) >= pageMessageEndingKept {
				problems = append(problems, removeEnded(records.messages, message.ID))
			}
			continue
		}
		key := messageKey(message.Role, message.Agent)
		if passed[key] {
			continue
		}
		passed[key] = true
		if !a.begin(key) {
			continue
		}
		held, taken, err := records.messages.Take(message.ID)
		if err != nil || !taken {
			a.ended(key)
			problems = append(problems, err)
			continue
		}
		switch {
		case held.Message().Ending != nil:
			// It ended between the listing and the lock.
			a.ended(key)
			problems = append(problems, held.Release())
		case now.Sub(message.AcceptedAt) >= pageMessageSendWithin:
			send := &pageSend{records: records, held: held, lifetime: a.lifetime, stderr: a.stderr}
			if message := held.Message(); message.Attempt == nil || !send.settleAttempt() {
				send.end(false, "No dashboard was running to send it for a day, and the passage may have changed since.")
			}
			send.finish()
			a.ended(key)
			passed[key] = false
		default:
			go a.sendKept(records, held, key)
		}
	}
	return errors.Join(problems...)
}

func removeEnded(messages *runstate.PageMessageStore, id string) error {
	held, taken, err := messages.Take(id)
	if err != nil || !taken {
		return err
	}
	return held.Remove()
}

// removeReplaced removes the file of the failed message an ask is sent in
// place of. One with no ending is still to be sent, and one about another
// document is not what the ask replaces, so either is left; one that failed
// after its conversation held it has no file.
func removeReplaced(messages *runstate.PageMessageStore, ask readmodel.PassageAsk) error {
	held, taken, err := messages.Take(ask.Replaces)
	if err != nil || !taken {
		return err
	}
	if message := held.Message(); message.Ending == nil || message.Document != ask.Document {
		return held.Release()
	}
	return held.Remove()
}
