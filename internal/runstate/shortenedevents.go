package runstate

// A conversation log read for some types of event, keeping of each only a short
// summary the caller makes of it.
//
// The time the owner's messages took him is estimated from how many words he
// and the role wrote (readmodel's ownerinterventions.go), and nearly all of a
// conversation's log is those words. A reading that kept them whole would be
// about as large as the log and soon past the size a reading may be kept at, so
// each event is kept with its payload replaced by the summary: the count, and
// not the words. It is kept in memory and on disk under the same limits as a
// reading of event types (eventsoftype.go, savedeventreadings.go).

import (
	"encoding/json"
	"io"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// ShortenedEvents is EventsOfType with each event's payload replaced by what
// shorten makes of it. The reading is kept under its name, so the name must
// change whenever what shorten makes does, or a kept reading would answer for
// the old one. The slices are shared with what is kept, so a caller must not
// change them.
func (s *ConversationStore) ShortenedEvents(conversationID, reading string, shorten func(execution.Event) json.RawMessage, types ...execution.EventType) ([]execution.Event, []SkippedLine, error) {
	path, err := s.eventPathForConversation(conversationID)
	if err != nil {
		return nil, nil, err
	}
	return keptEvents.shortenedEvents(path, s.savedReadingsDirectory(), conversationID, reading, shorten, types)
}

func (k *keptReadings) shortenedEvents(path, savedDirectory, streamID, reading string, shorten func(execution.Event) json.RawMessage, types []execution.EventType) ([]execution.Event, []SkippedLine, error) {
	identity := append([]string{"shortened: " + reading}, sortedTypeNames(types)...)
	scan := func(file io.Reader, at logCursor, wholeLinesOnly bool, open openTurn) ([]execution.Event, []SkippedLine, logCursor, int64, openTurn, error) {
		events, skipped, at, lineBytes, err := scanShortenedEvents(file, at, wholeLinesOnly, streamID, types, shorten)
		return events, skipped, at, lineBytes, open, err
	}
	return k.keptRead(path, savedDirectory, streamID, path+"\x00"+strings.Join(identity, "\x00"), identity, scan)
}
