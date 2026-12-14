package runstate

// Reading only the events of some types from a log that holds every type.
//
// A reader that asks what a conversation did to the tracker, or how each review
// of a run came out, wants a handful of events out of a log that is mostly the
// provider's own output: the busiest conversation's log is hundreds of
// megabytes, and decoding every line of it to keep the few that matter is most
// of the cost of the answer. So a line is looked at for its type before it is
// decoded, and one that cannot be of a wanted type is passed over without being
// read as JSON at all. A line that names a wanted type and still will not
// decode is reported beside the events that did, by position, as every
// tolerant read here reports one; a line of another type is never decoded, so
// it is never reported.
//
// A conversation's log is also kept between readings, because the dashboard
// asks the same questions of every conversation's log on every standing, every
// ten seconds. Read whole each time, a standing costs what every log in the
// product weighs, which grows with every turn any role takes and reaches
// gigabytes on a busy product. A log is only
// ever appended to, and replaced only by a new file, so what a reading found
// up to the end of the last whole line it read is still there: the next
// reading of the same file reads only what was appended after it.

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// EventsOfType returns one run's events of the named types, in the order they
// were recorded, and the lines naming one of those types that would not decode.
// A run with no event log has none.
func (s *Store) EventsOfType(runID string, types ...execution.EventType) ([]execution.Event, []SkippedLine, error) {
	path, err := s.eventPath(runID)
	if err != nil {
		return nil, nil, err
	}
	return eventsOfType(path, runID, types)
}

// EventsOfType returns one conversation's events of the named types, in the
// order they were recorded, and the lines naming one of those types that would
// not decode. A conversation with no event log has none.
//
// What it returns is kept for the life of the process, and a later call for the
// same log and the same types reads only what was appended since (keptEvents).
// The slices are shared with what is kept, so a caller must not change them.
func (s *ConversationStore) EventsOfType(conversationID string, types ...execution.EventType) ([]execution.Event, []SkippedLine, error) {
	path, err := s.eventPathForConversation(conversationID)
	if err != nil {
		return nil, nil, err
	}
	return keptEventsOfType(path, conversationID, types)
}

func eventsOfType(path, streamID string, types []execution.EventType) ([]execution.Event, []SkippedLine, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("open event log of %s: %w", streamID, err)
	}
	defer file.Close()
	events, skipped, _, err := scanEventsOfType(file, logCursor{}, false, streamID, types)
	if err != nil {
		return nil, nil, fmt.Errorf("read event log of %s: %w", streamID, err)
	}
	return events, skipped, nil
}

// scanEventsOfType reads the events of the named types from a log positioned at
// the cursor, returning where it stopped; see scanLogFrom for wholeLinesOnly.
func scanEventsOfType(file io.Reader, at logCursor, wholeLinesOnly bool, streamID string, types []execution.EventType) ([]execution.Event, []SkippedLine, logCursor, error) {
	// The marker is the type as the encoder writes it (encodeEvent): a key and
	// a quoted value with nothing between them. A payload quoting the same text
	// passes this look and is then refused by the type check after decoding, so
	// the look only ever saves work and never decides.
	markers := make([][]byte, 0, len(types))
	wanted := make(map[execution.EventType]bool, len(types))
	for _, eventType := range types {
		markers = append(markers, []byte(`"type":"`+string(eventType)+`"`))
		wanted[eventType] = true
	}
	var events []execution.Event
	skipped, at, err := scanLogFrom(file, maxEncodedEventBytes, at, wholeLinesOnly, func(line []byte) error {
		named := false
		for _, marker := range markers {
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
		if wanted[event.Type] {
			events = append(events, event)
		}
		return nil
	})
	return events, skipped, at, err
}

// keptEvents is every kept reading of a conversation's log, by the log's path
// and the types asked for. It lives as long as the process: a reader that asks
// again, as the dashboard does every ten seconds, is the reason it exists, and
// a one-shot command ends before it matters. A reading of a log that is gone is
// dropped when it is next asked for.
var keptEvents = struct {
	sync.Mutex
	readings map[string]*keptEventReading
}{readings: map[string]*keptEventReading{}}

// keptEventReading is what one reading of one log found, up to the end of the
// last whole line it read, and which file it read.
type keptEventReading struct {
	mu      sync.Mutex
	file    os.FileInfo
	at      logCursor
	events  []execution.Event
	skipped []SkippedLine
	// read is how many bytes of the log this reading has taken from disk in
	// all, which says whether a later reading read only what was appended.
	read int64
}

// keptEventsOfType is eventsOfType for a log kept between readings: the same
// answer, reading from disk only what was appended since the last reading of
// the same file. A log replaced by another file, or shorter than what was read
// of it, is read again from its start.
func keptEventsOfType(path, streamID string, types []execution.EventType) ([]execution.Event, []SkippedLine, error) {
	reading := keptEventReadingOf(path, types)
	reading.mu.Lock()
	defer reading.mu.Unlock()

	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		forgetKeptEvents(path, types)
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("open event log of %s: %w", streamID, err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, nil, fmt.Errorf("inspect event log of %s: %w", streamID, err)
	}
	if reading.file == nil || !os.SameFile(reading.file, info) || info.Size() < reading.at.offset {
		reading.file, reading.at, reading.events, reading.skipped = nil, logCursor{}, nil, nil
	}
	if info.Size() > reading.at.offset {
		if _, err := file.Seek(reading.at.offset, io.SeekStart); err != nil {
			return nil, nil, fmt.Errorf("read event log of %s: %w", streamID, err)
		}
		events, skipped, at, err := scanEventsOfType(file, reading.at, true, streamID, types)
		if err != nil {
			return nil, nil, fmt.Errorf("read event log of %s: %w", streamID, err)
		}
		reading.read += at.offset - reading.at.offset
		reading.at = at
		reading.events = append(reading.events, events...)
		reading.skipped = append(reading.skipped, skipped...)
	}
	reading.file = info
	events, skipped := slices.Clip(reading.events), slices.Clip(reading.skipped)
	// A last line still being written is not kept: it is read whole by the next
	// reading. This one reads it as it stands, as a reading that kept nothing
	// would, so the answer is the same either way.
	if info.Size() > reading.at.offset {
		if _, err := file.Seek(reading.at.offset, io.SeekStart); err != nil {
			return nil, nil, fmt.Errorf("read event log of %s: %w", streamID, err)
		}
		tail, tailSkipped, _, err := scanEventsOfType(file, reading.at, false, streamID, types)
		if err != nil {
			return nil, nil, fmt.Errorf("read event log of %s: %w", streamID, err)
		}
		events, skipped = append(events, tail...), append(skipped, tailSkipped...)
	}
	return events, skipped, nil
}

func keptEventsKey(path string, types []execution.EventType) string {
	names := make([]string, len(types))
	for at, eventType := range types {
		names[at] = string(eventType)
	}
	slices.Sort(names)
	return path + "\x00" + strings.Join(names, "\x00")
}

func keptEventReadingOf(path string, types []execution.EventType) *keptEventReading {
	key := keptEventsKey(path, types)
	keptEvents.Lock()
	defer keptEvents.Unlock()
	reading, found := keptEvents.readings[key]
	if !found {
		reading = &keptEventReading{}
		keptEvents.readings[key] = reading
	}
	return reading
}

func forgetKeptEvents(path string, types []execution.EventType) {
	keptEvents.Lock()
	defer keptEvents.Unlock()
	delete(keptEvents.readings, keptEventsKey(path, types))
}
