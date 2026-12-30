package readmodel

// How far each message sent from a document's page has got, as section 4 of
// docs/designs/messages-sent-from-a-document-page.md sets it: worked out from
// the file the dashboard keeps until a conversation holds the message, the
// conversation's log, and the conversation's record.

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The steps of a message sent from a document's page, which PassageSteps lists.
const (
	StepOnItsWay      = "on-its-way"
	StepBeingAnswered = "being-answered"
	StepAnswered      = "answered"
	StepNotSent       = "not-sent"
	StepNotKnown      = "not-known-if-sent"
	StepNotAnswered   = "not-answered"
)

// PassageSteps is every step, for the page's table of words.
func PassageSteps() []string {
	return []string{StepOnItsWay, StepBeingAnswered, StepAnswered, StepNotSent, StepNotKnown, StepNotAnswered}
}

// PassageStep is the step a message is at, when that step began, and for a
// message that failed the reason, where one was recorded.
type PassageStep struct {
	Step       string    `json:"step,omitempty"`
	StepAt     time.Time `json:"step_at,omitzero"`
	StepReason string    `json:"step_reason,omitempty"`
}

// answerOnItsWay reports a message whose answer is still to come.
func (s PassageStep) answerOnItsWay() bool {
	return s.Step == StepOnItsWay || s.Step == StepBeingAnswered
}

// keptThreadMessage is a message read back from the file the dashboard keeps
// of it, with its step.
func keptThreadMessage(message PassageThreadMessage, kept runstate.PageMessage) PassageThreadMessage {
	message.At, message.ID, message.AcceptedAt = kept.AcceptedAt, kept.ID, kept.AcceptedAt
	if kept.Role != domain.RoleProductManager {
		message.To, message.ToTitle, message.ToAgent = kept.Role, kept.Role.Title(), kept.Agent
	}
	message.PassageStep = PassageStep{Step: StepOnItsWay, StepAt: kept.AcceptedAt}
	if ending := kept.Ending; ending != nil {
		message.PassageStep = PassageStep{Step: StepNotSent, StepAt: ending.At, StepReason: ending.Reason}
		if ending.NotKnown {
			message.Step = StepNotKnown
		}
	}
	return message
}

// stepOf is the step of one message on the log. A message tried again is one
// message however often it is on the log, so its step is that of its latest
// try.
func (l *pageMessageLog) stepOf(of passageExchange) PassageStep {
	if of.mark.ID == "" {
		return PassageStep{}
	}
	var last passageExchange
	var ended time.Time
	for _, exchange := range l.exchanges {
		if exchange.message != of.message {
			continue
		}
		last = exchange
		if !exchange.ended.IsZero() {
			ended = exchange.ended
		}
	}
	if line, ok := l.unanswered[of.message]; ok && line.sequence > last.sequence {
		return PassageStep{Step: StepNotAnswered, StepAt: line.at, StepReason: line.reason}
	}
	if !last.turnOpen && !ended.IsZero() && !l.namesUnanswered(of.message) {
		return PassageStep{Step: StepAnswered, StepAt: ended}
	}
	latest := l.exchanges[len(l.exchanges)-1].message == of.message
	if latest && l.held() || l.waitsForProvider(last.at) {
		return PassageStep{Step: StepBeingAnswered, StepAt: of.at}
	}
	return PassageStep{Step: StepNotAnswered, StepAt: of.at}
}

// namesUnanswered reports whether the conversation's record names the message
// as one whose answer is not finished.
func (l *pageMessageLog) namesUnanswered(message uint64) bool {
	for _, unanswered := range l.conversation.UnansweredMessages {
		if unanswered.WrittenIn == "" && unanswered.Sequence == message {
			return true
		}
	}
	return false
}

// held reports whether the conversation is held now. It was also asked just
// before the record and the log were read, and either answer counts, so an
// answer that ended between the two readings is not taken for one cut short.
func (l *pageMessageLog) held() bool {
	if l.heldAfter == nil {
		held, err := l.reading.conversations.InFlight(l.conversation.Identity())
		if err != nil {
			// Without the stamp, a turn of the latest answer begun and not yet
			// ended is the one sign left that more of it is coming.
			l.reading.unread = append(l.reading.unread, fmt.Sprintf("whether conversation %s is still being answered could not be read: %v", l.conversation.ConversationID, err))
			held = len(l.exchanges) > 0 && l.exchanges[len(l.exchanges)-1].turnOpen
		}
		held = held || l.heldBefore
		l.heldAfter = &held
	}
	return *l.heldAfter
}

// waitsForProvider reports whether a turn of the conversation that put it down
// after the time given is waiting for the provider.
func (l *pageMessageLog) waitsForProvider(after time.Time) bool {
	reading := l.reading
	if !reading.waitsRead {
		reading.waitsRead = true
		waits, err := reading.conversations.WaitingTurns()
		if err != nil {
			reading.unread = append(reading.unread, fmt.Sprintf("which turns are waiting for a provider could not be read: %v", err))
		}
		reading.waits = waits
	}
	for _, wait := range reading.waits {
		if wait.ConversationID == l.conversation.ConversationID && !wait.Since.Before(after) {
			return true
		}
	}
	return false
}

// unansweredLine is one line of a log saying that a message ended without an
// answer.
type unansweredLine struct {
	sequence uint64
	at       time.Time
	reason   string
}

// messageNumber is the number of the line that first recorded the message an
// event is about: the one the event names, or its own.
func messageNumber(event execution.Event) uint64 {
	var payload struct {
		Message uint64 `json:"message_sequence"`
	}
	if len(event.Payload) > 0 && json.Unmarshal(event.Payload, &payload) == nil && payload.Message > 0 {
		return payload.Message
	}
	return event.Sequence
}

func unansweredReason(event execution.Event) string {
	var payload struct {
		Reason string `json:"reason"`
	}
	_ = json.Unmarshal(event.Payload, &payload)
	return payload.Reason
}
