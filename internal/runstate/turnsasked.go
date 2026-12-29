package runstate

// A conversation log read for the turns that held one kind of message, and
// for nothing else.
//
// The thread beside a passage on a document's page is the owner's messages
// from the page and everything the role said in answer to each. One message
// is answered in one or more turns: the first is built around it, and each
// later turn hands the role back what the turn before it asked for, such as a
// reading of the repository or the tracker, with no new operator message. So
// an answer is every reply after the page's message, in every turn, until the
// next operator message. The Lead Product Manager's log holds thousands of
// turns, and most of it is her replies, so a reading of every reply would be
// nearly as large as the log and soon past the size a reading may be kept at.
// This reading keeps only what the thread shows, as rule 7 of the architect's
// decision record kept-log-readings-are-bounded (docs/decisions) says: each
// message the caller asks for, the replies and the end or failure of each turn
// that follows it, the payload-less mark of the next operator message, which
// says that answer is over, every line saying a message went unanswered, which
// can come after a later message has closed the answer it is about, and whether
// the latest operator message was one it keeps, so the next reading carries on
// from where this one stopped. It is
// kept in memory and on disk under the same limits as a reading of event
// types (eventsoftype.go, savedeventreadings.go).

import (
	"bytes"
	"fmt"
	"io"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// openTurn is what a reading of turns carries from one reading to the next:
// whether the latest operator message it read is one it keeps, so the replies
// and turn ends after it are kept too.
type openTurn struct {
	Asked bool
}

// turnMarkers are the types a reading of turns looks at, as the encoder
// writes them (see scanEventsOfType).
var turnMarkers = func() [][]byte {
	markers := [][]byte{}
	for _, eventType := range []execution.EventType{execution.EventOperatorMessage, execution.EventMessageTriedAgain, execution.EventAgentMessage, execution.EventRunFailed, execution.EventRunCompleted, execution.EventMessageUnanswered} {
		markers = append(markers, []byte(`"type":"`+string(eventType)+`"`))
	}
	return markers
}()

// TurnsAsked returns, in the order they were recorded, every operator message
// of one conversation that asks accepts, and after each one every agent
// message, turn completion and turn failure up to the next operator message,
// which is there too, without its payload, to say the answer ended. A message
// tried again after another one is given as an operator message again, because
// the answer after it is its own. Every line saying that a message ended
// without an answer is there too, whichever message it names. Beside them are
// the lines of those types that would not decode. A conversation with no event
// log has none.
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
	// The number changes whenever what a reading keeps does, so one kept before
	// the change is read again.
	identity := "turns asked 3: " + reading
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
		if event.Type == execution.EventMessageTriedAgain {
			event.Type = execution.EventOperatorMessage
		}
		switch event.Type {
		case execution.EventOperatorMessage:
			if asks(event) {
				kept = append(kept, event)
				lineBytes += int64(len(line))
				open.Asked = true
				return nil
			}
			if open.Asked {
				// The answer to the kept message ends here. What this message
				// said is not the thread's, so only its mark is kept.
				ended := event
				ended.Payload = nil
				encoded, err := encodeEvent(ended)
				if err != nil {
					return err
				}
				kept = append(kept, ended)
				lineBytes += int64(len(encoded)) - 1
			}
			open.Asked = false
		case execution.EventMessageUnanswered:
			kept = append(kept, event)
			lineBytes += int64(len(line))
		case execution.EventAgentMessage, execution.EventRunFailed, execution.EventRunCompleted:
			if open.Asked {
				kept = append(kept, event)
				lineBytes += int64(len(line))
			}
		}
		return nil
	})
	return kept, skipped, at, lineBytes, open, err
}
