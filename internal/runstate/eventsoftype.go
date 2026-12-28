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
//
// What is kept is limited, by the architect's decision record
// kept-log-readings-are-bounded (docs/decisions): a reading nothing has asked
// for in 30 minutes is dropped, and all of a process's kept readings together
// hold at most 64 MiB of log lines, dropping the readings asked for longest ago
// first. A dropped reading is read again from the start of its log when it is
// next asked for, so a drop changes only how long an answer takes.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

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
// What it returns is kept, within the limits keptReadings holds it to, and a
// later call for the same log and the same types reads only what was appended
// since.
// The slices are shared with what is kept, so a caller must not change them.
func (s *ConversationStore) EventsOfType(conversationID string, types ...execution.EventType) ([]execution.Event, []SkippedLine, error) {
	path, err := s.eventPathForConversation(conversationID)
	if err != nil {
		return nil, nil, err
	}
	return keptEvents.eventsOfTypeSaved(path, s.savedReadingsDirectory(), conversationID, types)
}

// savedReadingsDirectory is where this product's conversation log readings are
// kept on disk between processes (savedeventreadings.go).
func (s *ConversationStore) savedReadingsDirectory() string {
	return filepath.Join(filepath.Dir(s.root), "kept-readings", "conversations")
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
	events, skipped, _, _, err := scanEventsOfType(file, logCursor{}, false, streamID, types)
	if err != nil {
		return nil, nil, fmt.Errorf("read event log of %s: %w", streamID, err)
	}
	return events, skipped, nil
}

// scanEventsOfType reads the events of the named types from a log positioned at
// the cursor, returning where it stopped and how many bytes the lines of the
// events it returns took in the log; see scanLogFrom for wholeLinesOnly.
func scanEventsOfType(file io.Reader, at logCursor, wholeLinesOnly bool, streamID string, types []execution.EventType) ([]execution.Event, []SkippedLine, logCursor, int64, error) {
	return scanShortenedEvents(file, at, wholeLinesOnly, streamID, types, nil)
}

// scanShortenedEvents is scanEventsOfType with each event's payload replaced by
// what shorten makes of it as the event is read (shortenedevents.go), so the
// whole payloads are never held together. A shortened event counts the bytes it
// takes as shortened. A nil shorten keeps each event as it is.
func scanShortenedEvents(file io.Reader, at logCursor, wholeLinesOnly bool, streamID string, types []execution.EventType, shorten func(execution.Event) json.RawMessage) ([]execution.Event, []SkippedLine, logCursor, int64, error) {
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
	var lineBytes int64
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
		if !wanted[event.Type] {
			return nil
		}
		taken := int64(len(line))
		if shorten != nil {
			event.Payload = shorten(event)
			encoded, err := encodeEvent(event)
			if err != nil {
				return err
			}
			taken = int64(len(encoded)) - 1
		}
		events = append(events, event)
		lineBytes += taken
		return nil
	})
	return events, skipped, at, lineBytes, err
}

// The limits on kept readings, held in code as the decision record
// kept-log-readings-are-bounded rules. The slowest regular reader, what the
// spend accomplished, asks every fifteen minutes, so 30 minutes keeps every
// reading still in use.
const (
	keptReadingAgeLimit  = 30 * time.Minute
	keptReadingSizeLimit = 64 << 20
	// keptReadingNoticeEvery is how often at most a process says in its log
	// that it dropped readings to stay within the size limit.
	keptReadingNoticeEvery = time.Hour
)

// keptEvents is every kept reading of a conversation's log in this process. A
// one-shot command ends before it matters; a reader that asks again, as the
// dashboard does every ten seconds and the scheduler every few minutes, is the
// reason it exists. What it writes about drops goes to the process's standard
// error, which is the log of every long-running part of the product.
var keptEvents = newKeptReadings(keptReadingAgeLimit, keptReadingSizeLimit, time.Now, os.Stderr)

// keptReadings holds kept readings by the log's path and the types asked for.
// Its own lock guards the map and each reading's asked and size; a reading's
// lock guards what the reading found. A reading's lock is taken before this
// one, never after it.
type keptReadings struct {
	mu        sync.Mutex
	readings  map[string]*keptEventReading
	ageLimit  time.Duration
	sizeLimit int64
	now       func() time.Time
	log       io.Writer
	// noticed is when the process last said it dropped readings for size, and
	// droppedSinceNotice how many it has dropped for size since then.
	noticed            time.Time
	droppedSinceNotice int
}

func newKeptReadings(ageLimit time.Duration, sizeLimit int64, now func() time.Time, log io.Writer) *keptReadings {
	return &keptReadings{readings: map[string]*keptEventReading{}, ageLimit: ageLimit, sizeLimit: sizeLimit, now: now, log: log}
}

// keptEventReading is what one reading of one log found, up to the end of the
// last whole line it read, and which file it read.
type keptEventReading struct {
	mu      sync.Mutex
	file    os.FileInfo
	at      logCursor
	events  []execution.Event
	skipped []SkippedLine
	// lineBytes is how many bytes the lines of events took in the log, which is
	// what the reading counts toward the size limit.
	lineBytes int64
	// read is how many bytes of the log this reading has taken from disk in
	// all, which says whether a later reading read only what was appended.
	read int64
	// saved is how far into the log the copy kept on disk reaches, zero where
	// none is known to be kept.
	saved int64
	// open is the turn the reading has not yet seen end, for a reading of turns
	// (turnsasked.go); a reading of event types leaves it empty.
	open openTurn

	// asked is when the reading was last asked for, and size what it last
	// counted toward the size limit; both are guarded by keptReadings.mu.
	asked time.Time
	size  int64
}

// eventsOfType is eventsOfType for a log kept between readings: the same
// answer, reading from disk only what was appended since the last reading of
// the same file. A log replaced by another file, or shorter than what was read
// of it, is read again from its start, and so is one whose reading was dropped.
func (k *keptReadings) eventsOfType(path, streamID string, types []execution.EventType) ([]execution.Event, []SkippedLine, error) {
	return k.eventsOfTypeSaved(path, "", streamID, types)
}

// eventsOfTypeSaved is eventsOfType that also keeps the reading on disk under
// savedDirectory, and takes it up from there where this process holds none, so
// a new process reads only what was appended since (savedeventreadings.go).
// An empty savedDirectory keeps nothing on disk.
func (k *keptReadings) eventsOfTypeSaved(path, savedDirectory, streamID string, types []execution.EventType) ([]execution.Event, []SkippedLine, error) {
	scan := func(file io.Reader, at logCursor, wholeLinesOnly bool, open openTurn) ([]execution.Event, []SkippedLine, logCursor, int64, openTurn, error) {
		events, skipped, at, lineBytes, err := scanEventsOfType(file, at, wholeLinesOnly, streamID, types)
		return events, skipped, at, lineBytes, open, err
	}
	return k.keptRead(path, savedDirectory, streamID, keptEventsKey(path, types), sortedTypeNames(types), scan)
}

// keptScan reads a log positioned at the cursor, carrying on from the turn
// left open by the last reading, and returns what the reading keeps from it,
// where it stopped, how many bytes the lines of what it keeps took in the log,
// and the turn it leaves open; see scanLogFrom for wholeLinesOnly. A reading
// of event types leaves the open turn as it found it.
type keptScan func(file io.Reader, at logCursor, wholeLinesOnly bool, open openTurn) ([]execution.Event, []SkippedLine, logCursor, int64, openTurn, error)

// keptRead is one kept reading of the log at path, kept under key in memory
// and, where savedDirectory is not empty, on disk under identity: the same
// answer as scanning the log whole, reading from disk only what was appended
// since the last reading of the same file. A log replaced by another file, or
// shorter than what was read of it, is read again from its start, and so is
// one whose reading was dropped.
func (k *keptReadings) keptRead(path, savedDirectory, streamID, key string, identity []string, scan keptScan) ([]execution.Event, []SkippedLine, error) {
	reading := k.readingOf(key)
	reading.mu.Lock()
	defer reading.mu.Unlock()

	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		k.forget(key, reading)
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
		reading.file, reading.at, reading.events, reading.skipped, reading.lineBytes, reading.saved = nil, logCursor{}, nil, nil, 0, 0
		reading.open = openTurn{}
	}
	saved := ""
	if savedDirectory != "" {
		saved = savedReadingPath(savedDirectory, path, key)
	}
	if reading.file == nil && saved != "" {
		reading.takeUpSaved(saved, file, streamID, identity)
	}
	if info.Size() > reading.at.offset {
		if _, err := file.Seek(reading.at.offset, io.SeekStart); err != nil {
			return nil, nil, fmt.Errorf("read event log of %s: %w", streamID, err)
		}
		events, skipped, at, lineBytes, open, err := scan(file, reading.at, true, reading.open)
		if err != nil {
			return nil, nil, fmt.Errorf("read event log of %s: %w", streamID, err)
		}
		reading.read += at.offset - reading.at.offset
		reading.at = at
		reading.events = append(reading.events, events...)
		reading.skipped = append(reading.skipped, skipped...)
		reading.lineBytes += lineBytes
		reading.open = open
	}
	reading.file = info
	if saved != "" {
		reading.save(saved, file, streamID, identity)
	}
	k.save(key, reading, reading.lineBytes)
	events, skipped := slices.Clip(reading.events), slices.Clip(reading.skipped)
	// A last line still being written is not kept: it is read whole by the next
	// reading. This one reads it as it stands, as a reading that kept nothing
	// would, so the answer is the same either way.
	if info.Size() > reading.at.offset {
		if _, err := file.Seek(reading.at.offset, io.SeekStart); err != nil {
			return nil, nil, fmt.Errorf("read event log of %s: %w", streamID, err)
		}
		tail, tailSkipped, _, _, _, err := scan(file, reading.at, false, reading.open)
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

// readingOf returns the kept reading for key, marked as asked for now, after
// dropping every reading nothing has asked for within the age limit. A reading
// that is dropped is started again empty, so it is read from the start of its
// log.
func (k *keptReadings) readingOf(key string) *keptEventReading {
	k.mu.Lock()
	defer k.mu.Unlock()
	now := k.now()
	for other, reading := range k.readings {
		if now.Sub(reading.asked) >= k.ageLimit {
			delete(k.readings, other)
		}
	}
	reading, found := k.readings[key]
	if !found {
		reading = &keptEventReading{}
		k.readings[key] = reading
	}
	reading.asked = now
	return reading
}

// save records what a reading now holds against the size limit. A reading over
// the limit on its own is answered but not kept. Otherwise, where the readings
// together would go over the limit, the others are dropped, the one asked for
// longest ago first, until they fit. A reading dropped while it was being read
// stays dropped.
func (k *keptReadings) save(key string, reading *keptEventReading, size int64) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.readings[key] != reading {
		return
	}
	reading.size = size
	if size > k.sizeLimit {
		delete(k.readings, key)
		return
	}
	var total int64
	others := make([]string, 0, len(k.readings))
	for other, kept := range k.readings {
		total += kept.size
		if other != key {
			others = append(others, other)
		}
	}
	if total <= k.sizeLimit {
		return
	}
	slices.SortFunc(others, func(a, b string) int {
		if byAsked := k.readings[a].asked.Compare(k.readings[b].asked); byAsked != 0 {
			return byAsked
		}
		return strings.Compare(a, b)
	})
	dropped := 0
	for _, other := range others {
		if total <= k.sizeLimit {
			break
		}
		total -= k.readings[other].size
		delete(k.readings, other)
		dropped++
	}
	k.noticeDrops(dropped, total)
}

// noticeDrops writes one line to the process's log, at most once in
// keptReadingNoticeEvery, saying how much is kept and how many readings were
// dropped for size since the last such line, so a limit too small for the
// product is visible.
func (k *keptReadings) noticeDrops(dropped int, total int64) {
	k.droppedSinceNotice += dropped
	now := k.now()
	if k.droppedSinceNotice == 0 || (!k.noticed.IsZero() && now.Sub(k.noticed) < keptReadingNoticeEvery) {
		return
	}
	if k.log != nil {
		fmt.Fprintf(k.log, "kept conversation log readings: %d readings dropped since the last notice to stay within %.1f MiB; %d readings hold %.1f MiB now\n",
			k.droppedSinceNotice, float64(k.sizeLimit)/(1<<20), len(k.readings), float64(total)/(1<<20))
	}
	k.noticed, k.droppedSinceNotice = now, 0
}

// forget drops the kept reading for key, where it is still the one kept.
func (k *keptReadings) forget(key string, reading *keptEventReading) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.readings[key] == reading {
		delete(k.readings, key)
	}
}

// keptEventReadingOf is the reading this process keeps for a log and types.
func keptEventReadingOf(path string, types []execution.EventType) *keptEventReading {
	return keptEvents.readingOf(keptEventsKey(path, types))
}
