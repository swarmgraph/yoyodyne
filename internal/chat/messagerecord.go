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
// The conversation's record names the message until its answer is finished
// (runstate.UnansweredMessage). One that ends without an answer has the reason
// put on the log after it, and the same message sent next is the same message
// tried again: its turn is built around the one recorded and nothing records
// it, or counts it as the operator's, a second time.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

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

// recordAhead records a message before its turn is built, or takes up the one
// recorded where this is it being tried again.
func (s *Session) recordAhead(message string) error {
	if s.recordedMessage == message {
		return nil
	}
	text := execution.NewRedactor(s.options.RedactValues...).Redact(message)
	sum := sha256.Sum256([]byte(text))
	digest := hex.EncodeToString(sum[:])
	waiting := s.state.UnansweredMessage
	if waiting == nil || waiting.Digest != digest {
		// Named before it is recorded, because the event's own save of the record
		// is the one that has to name it.
		s.state.UnansweredMessage = &runstate.UnansweredMessage{Sequence: s.state.LastSequence + 1, AfterTurn: s.state.Turns, Digest: digest}
		if err := s.recordOperatorMessage(message); err != nil {
			return err
		}
	} else if waiting.MessageSince {
		// The answer about to be written follows somebody else's message on the
		// log, so the log says whose it is.
		waiting.MessageSince = false
		payload := s.messagePayload(text, waiting.AfterTurn)
		payload["message_sequence"] = waiting.Sequence
		if err := s.emit(execution.EventMessageTriedAgain, payload); err != nil {
			return err
		}
	}
	s.recordedMessage = message
	return nil
}

// settleRecordedMessage ends a message recorded ahead of its turn: an answered
// one is no longer named by the record, and one that was not answered has the
// reason put on the log.
func (s *Session) settleRecordedMessage(failure error) error {
	if s.recordedMessage == "" {
		return nil
	}
	s.recordedMessage = ""
	waiting := s.state.UnansweredMessage
	if waiting == nil {
		return nil
	}
	if failure == nil {
		s.state.UnansweredMessage = nil
		return s.record()
	}
	// A message stopped while the conversation was put down has nothing to write
	// to; whoever takes the conversation back says what stopped it (speak).
	if held, ok := s.options.Hold.(interface{ Held() bool }); ok && !held.Held() {
		return nil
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
