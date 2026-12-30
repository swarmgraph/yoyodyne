package chat

// Recording a person's message, and telling one sent again from a new one.
//
// A person's message is written to the conversation's log as soon as the
// conversation is held, before anything slow is read for its turn: the
// tracker, the documents waiting to be published, the picture. So a surface
// showing the conversation shows the message while those are read, and a turn
// that never starts leaves what the person said behind. Any other message, such
// as a recurring pass's, is recorded as its first turn opens
// (recordTurnOpening).
//
// The conversation's record names each such message until its answer is
// finished (runstate.UnansweredMessage). One that ends without an answer has
// the reason put on the log after it, and the same message sent within
// triedAgainWithin is the same message tried again, whatever was said between:
// its turn is built around the one recorded, and nothing records it, or counts
// it as the operator's, a second time.
//
// A session settles only the message it recorded. Another session can record,
// answer or fail a message of its own while this one waits out a provider with
// the conversation put down, and the record read back then names that one too.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// RecordMessage records one message somebody sent, for a caller that has slow
// reading of its own to do before it calls Send with the same message. Send
// then answers the message without recording it again. A message Send would
// refuse is refused here in the same words, and nothing is recorded.
func (s *Session) RecordMessage(message string) error {
	trimmed, err := s.readMessage(message)
	if err != nil {
		return err
	}
	return s.recordAhead(trimmed)
}

// RecordPageMessage is RecordMessage for a message sent from a document's page,
// whose log line carries the mark the dashboard gave it, so that a later
// dashboard can tell that it arrived (runstate.PageMessageStore).
func (s *Session) RecordPageMessage(message string, mark runstate.PageMessageMark) error {
	s.pageMessage = &mark
	err := s.RecordMessage(message)
	if err != nil {
		s.pageMessage = nil
	}
	return err
}

// HoldsPageMessage reports whether the message this session recorded, and has
// not yet had answered, was sent from a document's page.
func (s *Session) HoldsPageMessage() bool { return s.pageMessage != nil }

// recordAhead records a message before its turn is built, or takes up the one
// recorded where this is it being tried again.
func (s *Session) recordAhead(message string) error {
	if s.recordedMessage == message {
		return nil
	}
	text := execution.NewRedactor(s.options.RedactValues...).Redact(message)
	sum := sha256.Sum256([]byte(text))
	digest := hex.EncodeToString(sum[:])
	s.dropOldUnanswered()
	// One taken over from the conversation this one replaced is on that one's
	// log, so sent again it is recorded here as a message of its own, in place of
	// the one taken over.
	s.setUnanswered(func(m runstate.UnansweredMessage) (runstate.UnansweredMessage, bool) {
		return m, m.WrittenIn == "" || m.Digest != digest
	})
	at := slices.IndexFunc(s.state.UnansweredMessages, func(m runstate.UnansweredMessage) bool { return m.Digest == digest })
	if at >= 0 {
		s.recordedMessage, s.recordedAs = message, s.state.UnansweredMessages[at]
		// A message sent again from a document's page has an identity of its own,
		// and without this line it would never reach the log: the message would
		// be taken for one that never arrived.
		return s.sayTriedAgain(s.pageMessage != nil)
	}
	// Named before it is recorded, because the event's own save of the record is
	// the one that has to name it.
	named := runstate.UnansweredMessage{
		Sequence: s.state.LastSequence + 1, AfterTurn: s.state.Turns, Digest: digest, RecordedAt: s.options.clock().Now(),
	}
	s.noteMessageSince()
	s.state.UnansweredMessages = append(s.state.UnansweredMessages, named)
	over := -runstate.MaxUnansweredMessages
	for _, message := range s.state.UnansweredMessages {
		if message.WrittenIn == "" {
			over++
		}
	}
	s.setUnanswered(func(m runstate.UnansweredMessage) (runstate.UnansweredMessage, bool) {
		if m.WrittenIn != "" || over <= 0 {
			return m, true
		}
		over--
		return m, false
	})
	if err := s.recordOperatorMessage(message); err != nil {
		return err
	}
	s.recordedMessage, s.recordedAs = message, named
	return nil
}

// triedAgainWithin is how long after a message was recorded the same words are
// taken to be it tried again. Past that they are a message of their own, and
// the record stops naming the one never answered.
const triedAgainWithin = 24 * time.Hour

// dropOldUnanswered stops the record naming messages too old to be tried again.
// One taken over is kept until the role has been given it (settleTakeover).
func (s *Session) dropOldUnanswered() {
	now := s.options.clock().Now()
	s.setUnanswered(func(m runstate.UnansweredMessage) (runstate.UnansweredMessage, bool) {
		return m, m.WrittenIn != "" || m.Same(s.recordedAs) || now.Sub(m.RecordedAt) < triedAgainWithin
	})
}

// noteMessageSince marks every unanswered message as one another message is
// about to follow on the log.
func (s *Session) noteMessageSince() {
	s.setUnanswered(func(m runstate.UnansweredMessage) (runstate.UnansweredMessage, bool) {
		m.MessageSince = true
		return m, true
	})
}

// setUnanswered replaces the unanswered messages with what each returns, and
// drops those it returns false for. The list is made anew, because a command
// typed beside the turn works on a copy of the record that shares the old one.
func (s *Session) setUnanswered(each func(runstate.UnansweredMessage) (runstate.UnansweredMessage, bool)) {
	var kept []runstate.UnansweredMessage
	for _, message := range s.state.UnansweredMessages {
		if message, keep := each(message); keep {
			kept = append(kept, message)
		}
	}
	s.state.UnansweredMessages = kept
}

// unansweredHere is the message this session recorded, as the record now names
// it, and false where the record no longer does: it was answered elsewhere.
func (s *Session) unansweredHere() (runstate.UnansweredMessage, bool) {
	for _, message := range s.state.UnansweredMessages {
		if s.recordedMessage != "" && message.Same(s.recordedAs) {
			return message, true
		}
	}
	return runstate.UnansweredMessage{}, false
}

// sayTriedAgain puts on the log that the answer about to be written is to the
// message this session recorded, where another message has followed that one,
// or always where the caller says so.
func (s *Session) sayTriedAgain(always bool) error {
	waiting, ok := s.unansweredHere()
	if !ok || !waiting.MessageSince && !always {
		return nil
	}
	s.setUnanswered(func(m runstate.UnansweredMessage) (runstate.UnansweredMessage, bool) {
		m.MessageSince = !m.Same(waiting)
		return m, true
	})
	text := execution.NewRedactor(s.options.RedactValues...).Redact(s.recordedMessage)
	payload := s.messagePayload(text, waiting.AfterTurn)
	payload["message_sequence"] = waiting.Sequence
	return s.emit(execution.EventMessageTriedAgain, payload)
}

// settleRecordedMessage ends the message this session recorded ahead of its
// turn: an answered one is no longer named by the record, and one that was not
// answered has the reason put on the log.
func (s *Session) settleRecordedMessage(failure error) error {
	waiting, ok := s.unansweredHere()
	s.recordedMessage, s.recordedAs, s.pageMessage = "", runstate.UnansweredMessage{}, nil
	// A message stopped while the conversation was put down has nothing to write
	// to; whoever takes the conversation back says what stopped it (speak).
	if held, holds := s.options.Hold.(interface{ Held() bool }); !ok || holds && !held.Held() {
		return nil
	}
	if failure == nil {
		s.setUnanswered(func(m runstate.UnansweredMessage) (runstate.UnansweredMessage, bool) {
			return m, !m.Same(waiting)
		})
		return s.record()
	}
	return s.emit(execution.EventMessageUnanswered, map[string]any{
		"message_sequence": waiting.Sequence,
		"reason":           singleLine(execution.NewRedactor(s.options.RedactValues...).Redact(failure.Error()), maxTrackerFailureBytes),
	})
}

// readMessage is a message trimmed and held to the bound for whoever sent it.
func (s *Session) readMessage(message string) (string, error) {
	trimmed := strings.TrimSpace(message)
	if trimmed == "" {
		return "", errors.New("an operator message is required")
	}
	// A pass's message is composed by the harness and bounded as one; anything
	// else is what a person said.
	limit, what := MaxOperatorMessageBytes, "operator message"
	if s.pass != "" {
		limit, what = MaxPassMessageBytes, "scheduled pass's message"
	}
	if len(trimmed) > limit {
		return "", fmt.Errorf("%s is %d bytes, limit is %d: %w", what, len(trimmed), limit, ErrMessageRefused)
	}
	return trimmed, nil
}

// MayDecide reports whether a message could settle something this conversation
// is waiting on, which Decide and DecideWrites then say for certain. Any other
// message is one said to the role, so it can be recorded at once.
func (s *Session) MayDecide(message string) bool {
	trimmed := strings.TrimSpace(message)
	verb, rest := nextWord(trimmed)
	if matches(verb, approveWords) || matches(verb, declineWords) {
		if _, names := namesAWrite(rest); names {
			return true
		}
	}
	_, _, concern := namesAConcern(trimmed)
	_, proposal := namesAProposal(trimmed)
	return concern || proposal || IsDecision(trimmed) && len(s.pendingCards())+len(s.Concerns()) > 0
}

// turnContext is the context a turn's prompt is read under. A reading still
// belongs to the message it is made for, but is bounded by its own limit rather
// than cut off with the turn: a prompt half read says something could not be
// read that nobody failed to answer.
func (s *Session) turnContext() context.Context {
	if s.gatherCtx == nil {
		return context.Background()
	}
	return context.WithoutCancel(s.gatherCtx)
}
