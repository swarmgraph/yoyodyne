package runstate

// A conversation log read for the turns that held one kind of message, and
// for nothing else.
//
// The thread beside a passage on a document's page is the owner's messages
// from the page and the reply that ended each turn holding one. The Lead
// Product Manager's log holds thousands of turns, and most of it is her
// replies, so a reading of every reply would be nearly as large as the log
// and soon past the size a reading may be kept at. This reading keeps only
// what the thread shows, as rule 7 of the architect's decision record
// kept-log-readings-are-bounded (docs/decisions) says: each message the
// caller asks for, the end of each turn that held one with the last reply
// before it, and, for the turn not yet ended, whether it held one and its
// latest reply, so the next reading carries on from where this one stopped.
// It is kept in memory and on disk under the same limits as a reading of
// event types (eventsoftype.go, savedeventreadings.go).

import (
	"bytes"
	"fmt"
	"io"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// openTurn is a turn whose end a reading of turns has not yet seen: whether
// it held a message the reading keeps, and the latest reply in it, with the
// bytes that reply took in the log.
type openTurn struct {
	Asked      bool
	Reply      *execution.Event
	ReplyBytes int64
}

// turnMarkers are the four types a reading of turns looks at, as the encoder
// writes them (see scanEventsOfType).
var turnMarkers = func() [][]byte {
	markers := [][]byte{}
	for _, eventType := range []execution.EventType{execution.EventOperatorMessage, execution.EventAgentMessage, execution.EventRunFailed, execution.EventRunCompleted} {
		markers = append(markers, []byte(`"type":"`+string(eventType)+`"`))
	}
	return markers
}()

// TurnsAsked returns, in the order they were recorded, every operator message
// of one conversation that asks accepts, and for each turn that held one, the
// last agent message before the turn completed and its completion. A turn
// that failed leaves no reply unless the role spoke again before the turn
// completed, and a turn still open is there only as its accepted messages.
// Beside them are the lines of those four types that would not decode. A
// conversation with no event log has none.
//
// The reading is kept under its name, within the limits a reading of event
// types is kept to, so a later call reads only what was appended since. The
// name must change whenever what asks accepts does, or a kept reading would
// answer for the old one. The slices are shared with what is kept, so a
// caller must not change them.
func (s *ConversationStore) TurnsAsked(conversationID, reading string, asks func(execution.Event) bool) ([]execution.Event, []SkippedLine, error) {
	path, err := s.eventPathForConversation(conversationID)
	if err != nil {
		return nil, nil, err
	}
	return keptEvents.turnsAsked(path, s.savedReadingsDirectory(), conversationID, reading, asks)
}

func (k *keptReadings) turnsAsked(path, savedDirectory, streamID, reading string, asks func(execution.Event) bool) ([]execution.Event, []SkippedLine, error) {
	identity := "turns asked: " + reading
	scan := func(file io.Reader, at logCursor, wholeLinesOnly bool, open openTurn) ([]execution.Event, []SkippedLine, logCursor, int64, openTurn, error) {
		return scanTurnsAsked(file, at, wholeLinesOnly, streamID, asks, open)
	}
	return k.keptRead(path, savedDirectory, streamID, path+"\x00"+identity, []string{identity}, scan)
}

// scanTurnsAsked reads a log positioned at the cursor, carrying on from the
// turn the last reading left open, and returns what a reading of turns keeps
// from it and the turn it leaves open.
func scanTurnsAsked(file io.Reader, at logCursor, wholeLinesOnly bool, streamID string, asks func(execution.Event) bool, open openTurn) ([]execution.Event, []SkippedLine, logCursor, int64, openTurn, error) {
	var kept []execution.Event
	var lineBytes int64
	skipped, at, err := scanLogFrom(file, maxEncodedEventBytes, at, wholeLinesOnly, func(line []byte) error {
		named := false
		for _, marker := range turnMarkers {
			if bytes.Contains(line, marker) {
				named = true
				break
			}
		}
		if !named {
			return nil
		}
		event, err := execution.DecodeEvent(line)
		if err != nil {
			return err
		}
		if event.RunID != streamID {
			return fmt.Errorf("event belongs to %s", event.RunID)
		}
		switch event.Type {
		case execution.EventOperatorMessage:
			if asks(event) {
				kept = append(kept, event)
				lineBytes += int64(len(line))
				open.Asked = true
			}
		case execution.EventAgentMessage:
			open.Reply, open.ReplyBytes = &event, int64(len(line))
		case execution.EventRunFailed:
			open.Reply, open.ReplyBytes = nil, 0
		case execution.EventRunCompleted:
			if open.Asked {
				if open.Reply != nil {
					kept = append(kept, *open.Reply)
					lineBytes += open.ReplyBytes
				}
				kept = append(kept, event)
				lineBytes += int64(len(line))
			}
			open = openTurn{}
		}
		return nil
	})
	return kept, skipped, at, lineBytes, open, err
}
