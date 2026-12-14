package runstate

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

func TestEventsOfTypeKeepsOnlyTheNamedTypes(t *testing.T) {
	store := newTestStore(t)
	const runID = "run-0123456789abcdef0123456789abcdef"
	at := time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC)
	path, err := store.eventPath(runID)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	var log []byte
	for sequence, event := range []struct {
		eventType execution.EventType
		payload   any
	}{
		{execution.EventRunStarted, nil},
		// A payload carrying a wanted type under its own "type" key is not an
		// event of that type.
		{execution.EventAgentMessage, map[string]string{"type": "review.completed"}},
		{execution.EventReviewCompleted, map[string]any{"decision": "repair", "findings": 2}},
		{execution.EventRunCompleted, nil},
		{execution.EventReviewCompleted, map[string]any{"decision": "approve", "findings": 0}},
	} {
		recorded, err := execution.NewEvent(runID, uint64(sequence+1), at, event.eventType, "test", event.payload)
		if err != nil {
			t.Fatal(err)
		}
		encoded, err := encodeEvent(recorded)
		if err != nil {
			t.Fatal(err)
		}
		log = append(log, encoded...)
	}
	if err := os.WriteFile(path, log, 0o600); err != nil {
		t.Fatal(err)
	}
	// A line naming a wanted type that will not decode is reported, and a line
	// of another type that will not decode is never looked at.
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString("{\"type\":\"review.completed\", broken\n{\"type\":\"agent.message\", broken\n"); err != nil {
		t.Fatal(err)
	}
	file.Close()

	events, skipped, err := store.EventsOfType(runID, execution.EventReviewCompleted)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || events[0].Sequence != 3 || events[1].Sequence != 5 {
		t.Fatalf("events are %+v, want the two review verdicts", events)
	}
	if len(skipped) != 1 || skipped[0].Line != 6 {
		t.Fatalf("skipped lines are %+v, want the one broken verdict", skipped)
	}

	if events, skipped, err := store.EventsOfType("run-ffffffffffffffffffffffffffffffff", execution.EventReviewCompleted); err != nil || events != nil || skipped != nil {
		t.Fatalf("a run with no log has %v, %v, %v", events, skipped, err)
	}
}

func TestConversationEventsOfType(t *testing.T) {
	store, err := NewConversationStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	const conversationID = "chat-0123456789abcdef0123456789abcdef"
	at := time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC)
	for sequence, eventType := range []execution.EventType{execution.EventOperatorMessage, execution.EventTrackerActionApplied, execution.EventAgentMessage, execution.EventMemoryRecorded} {
		recorded, err := execution.NewEvent(conversationID, uint64(sequence+1), at, eventType, "test", map[string]string{"n": "x"})
		if err != nil {
			t.Fatal(err)
		}
		if err := store.AppendEvent(recorded); err != nil {
			t.Fatal(err)
		}
	}
	events, skipped, err := store.EventsOfType(conversationID, execution.EventTrackerActionApplied, execution.EventMemoryRecorded)
	if err != nil || len(skipped) != 0 {
		t.Fatalf("read failed: %v %v", err, skipped)
	}
	if len(events) != 2 || events[0].Type != execution.EventTrackerActionApplied || events[1].Type != execution.EventMemoryRecorded {
		t.Fatalf("events are %+v", events)
	}
	if _, err := os.Stat(filepath.Join(store.Root(), conversationID+".events.jsonl")); err != nil {
		t.Fatalf("the log is not where the store keeps it: %v", err)
	}
}

// A conversation's log is read again only from where the last reading of the
// same file ended: what was appended since is read, and nothing before it. A
// last line still being written is answered as it stands and read whole once it
// is finished, and a log replaced by a new file is read again from its start.
func TestConversationEventsOfTypeReadsOnlyWhatWasAppended(t *testing.T) {
	store, err := NewConversationStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	const conversationID = "chat-1123456789abcdef0123456789abcdef"
	at := time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC)
	sequence := uint64(0)
	encoded := func(eventType execution.EventType) []byte {
		t.Helper()
		sequence++
		recorded, err := execution.NewEvent(conversationID, sequence, at, eventType, "test", map[string]string{"n": "x"})
		if err != nil {
			t.Fatal(err)
		}
		line, err := encodeEvent(recorded)
		if err != nil {
			t.Fatal(err)
		}
		return line
	}
	appendLog := func(lines ...[]byte) {
		t.Helper()
		for _, line := range lines {
			if err := store.AppendEvent(mustDecode(t, line)); err != nil {
				t.Fatal(err)
			}
		}
	}
	path := filepath.Join(store.Root(), conversationID+".events.jsonl")
	read := func() []execution.Event {
		t.Helper()
		events, skipped, err := store.EventsOfType(conversationID, execution.EventAgentMessage)
		if err != nil || len(skipped) != 0 {
			t.Fatalf("read failed: %v %v", err, skipped)
		}
		return events
	}
	kept := func() *keptEventReading {
		return keptEventReadingOf(path, []execution.EventType{execution.EventAgentMessage})
	}

	first := [][]byte{encoded(execution.EventProcessOutput), encoded(execution.EventAgentMessage), encoded(execution.EventProcessOutput)}
	appendLog(first...)
	if events := read(); len(events) != 1 || events[0].Sequence != 2 {
		t.Fatalf("the first reading found %+v", events)
	}
	whole := int64(len(first[0]) + len(first[1]) + len(first[2]))
	if got := kept().read; got != whole {
		t.Fatalf("the first reading read %d bytes, want the whole log's %d", got, whole)
	}

	more := encoded(execution.EventAgentMessage)
	appendLog(more)
	if events := read(); len(events) != 2 || events[1].Sequence != 4 {
		t.Fatalf("the second reading found %+v", events)
	}
	if got := kept().read; got != whole+int64(len(more)) {
		t.Fatalf("after one append the readings read %d bytes, want %d: the log again and not only what was appended", got, whole+int64(len(more)))
	}
	if events := read(); len(events) != 2 {
		t.Fatalf("a reading of an unchanged log found %+v", events)
	}
	if got := kept().read; got != whole+int64(len(more)) {
		t.Fatalf("a reading of an unchanged log read %d more bytes", got-whole-int64(len(more)))
	}

	// A line still being written is answered as it stands, which is a line that
	// will not decode where it names the type asked for so far, and is not kept.
	partial := encoded(execution.EventAgentMessage)
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(partial[:len(partial)/2]); err != nil {
		t.Fatal(err)
	}
	if events, skipped, err := store.EventsOfType(conversationID, execution.EventAgentMessage); err != nil || len(events) != 2 || len(skipped) > 1 {
		t.Fatalf("with a line half written the reading found %d events and %v (%v)", len(events), skipped, err)
	}
	if _, err := file.Write(partial[len(partial)/2:]); err != nil {
		t.Fatal(err)
	}
	file.Close()
	if events := read(); len(events) != 3 || events[2].Sequence != 5 {
		t.Fatalf("once the line was finished the reading found %+v", events)
	}

	// A log replaced by a new file is read from its start.
	replacement := encoded(execution.EventAgentMessage)
	if err := os.WriteFile(path+".new", replacement, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path+".new", path); err != nil {
		t.Fatal(err)
	}
	if events := read(); len(events) != 1 || events[0].Sequence != 6 {
		t.Fatalf("after the log was replaced the reading found %+v", events)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if events := read(); len(events) != 0 {
		t.Fatalf("after the log was removed the reading found %+v", events)
	}
}

func mustDecode(t *testing.T, line []byte) execution.Event {
	t.Helper()
	event, err := execution.DecodeEvent(line)
	if err != nil {
		t.Fatal(err)
	}
	return event
}

// keptLogs writes conversation logs for the tests of the limits on kept
// readings: each log holds one agent message per text, and nothing else, so
// every line of it is kept and the log's size is what its reading counts.
type keptLogs struct {
	t     *testing.T
	store *ConversationStore
}

func newKeptLogs(t *testing.T) keptLogs {
	t.Helper()
	store, err := NewConversationStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	return keptLogs{t: t, store: store}
}

// keptLogID turns a short name into a conversation identifier the store takes.
func keptLogID(name string) string {
	return fmt.Sprintf("chat-%032x", []byte(name))[:37]
}

func (logs keptLogs) write(name string, texts ...string) (string, int64) {
	logs.t.Helper()
	conversationID := keptLogID(name)
	at := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	for sequence, text := range texts {
		recorded, err := execution.NewEvent(conversationID, uint64(sequence+1), at, execution.EventAgentMessage, "test", map[string]string{"text": text})
		if err != nil {
			logs.t.Fatal(err)
		}
		if err := logs.store.AppendEvent(recorded); err != nil {
			logs.t.Fatal(err)
		}
	}
	path := filepath.Join(logs.store.Root(), conversationID+".events.jsonl")
	info, err := os.Stat(path)
	if err != nil {
		logs.t.Fatal(err)
	}
	// The size a reading counts is its lines without their newlines.
	return path, info.Size() - int64(len(texts))
}

// read asks the kept readings for a log's agent messages and holds the answer
// to the answer from reading the log whole.
func (logs keptLogs) read(kept *keptReadings, path, name string) {
	logs.t.Helper()
	conversationID := keptLogID(name)
	types := []execution.EventType{execution.EventAgentMessage}
	events, skipped, err := kept.eventsOfType(path, conversationID, types)
	if err != nil {
		logs.t.Fatal(err)
	}
	whole, wholeSkipped, err := eventsOfType(path, conversationID, types)
	if err != nil {
		logs.t.Fatal(err)
	}
	if !reflect.DeepEqual(events, whole) || !reflect.DeepEqual(skipped, wholeSkipped) {
		logs.t.Fatalf("the kept reading of %s answered %d events and %v, where reading it whole answers %d and %v", conversationID, len(events), skipped, len(whole), wholeSkipped)
	}
}

func keptReadingOf(kept *keptReadings, path string) *keptEventReading {
	kept.mu.Lock()
	defer kept.mu.Unlock()
	return kept.readings[keptEventsKey(path, []execution.EventType{execution.EventAgentMessage})]
}

// A reading asked for within the age limit is kept, however long it has been
// kept in all; one nothing asked for within the limit is dropped and read again
// from the start of its log.
func TestKeptReadingsDropAReadingUnusedPastTheAgeLimit(t *testing.T) {
	logs := newKeptLogs(t)
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	kept := newKeptReadings(30*time.Minute, 64<<20, func() time.Time { return now }, nil)
	const conversationID = "age"
	path, size := logs.write(conversationID, "first", "second")

	logs.read(kept, path, conversationID)
	first := keptReadingOf(kept, path)
	if first == nil || first.read != size+2 {
		t.Fatalf("the first reading was not kept whole: %+v", first)
	}
	// Still in use: asked every 29 minutes, it is kept across an hour.
	for range 2 {
		now = now.Add(29 * time.Minute)
		logs.read(kept, path, conversationID)
		if got := keptReadingOf(kept, path); got != first || got.read != size+2 {
			t.Fatalf("a reading asked for within the age limit was not kept: %+v", got)
		}
	}

	now = now.Add(30 * time.Minute)
	logs.read(kept, path, conversationID)
	again := keptReadingOf(kept, path)
	if again == nil || again == first {
		t.Fatal("a reading nothing asked for in 30 minutes was kept")
	}
	if again.read != size+2 {
		t.Fatalf("the dropped reading was read again from %d bytes, want the whole log's %d", again.read, size+2)
	}
}

// Readings that together go over the size limit are dropped, the one asked for
// longest ago first, until the rest fit; the reading just saved is kept, and the
// process's log says so at most once an hour.
func TestKeptReadingsDropTheReadingAskedForLongestAgoPastTheSizeLimit(t *testing.T) {
	logs := newKeptLogs(t)
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	text := strings.Repeat("x", 1000)
	paths := map[string]string{}
	var size int64
	for _, conversationID := range []string{"chat-a", "chat-b", "chat-c", "chat-d", "chat-e"} {
		paths[conversationID], size = logs.write(conversationID, text)
	}
	var notices bytes.Buffer
	// The age limit is a day, so only the size limit drops anything here.
	kept := newKeptReadings(24*time.Hour, 2*size+size/2, func() time.Time { return now }, &notices)
	ask := func(conversationID string) {
		t.Helper()
		now = now.Add(time.Minute)
		logs.read(kept, paths[conversationID], conversationID)
	}
	keptNow := func() string {
		t.Helper()
		var names []string
		var total int64
		for _, conversationID := range []string{"chat-a", "chat-b", "chat-c", "chat-d", "chat-e"} {
			if reading := keptReadingOf(kept, paths[conversationID]); reading != nil {
				names = append(names, conversationID)
				total += reading.size
			}
		}
		if total > kept.sizeLimit {
			t.Fatalf("the kept readings hold %d bytes, over the limit of %d", total, kept.sizeLimit)
		}
		return strings.Join(names, " ")
	}

	ask("chat-a")
	ask("chat-b")
	if got := keptNow(); got != "chat-a chat-b" {
		t.Fatalf("within the limit the kept readings are %q", got)
	}
	if notices.Len() != 0 {
		t.Fatalf("the log was written with nothing dropped: %q", notices.String())
	}
	ask("chat-c")
	if got := keptNow(); got != "chat-b chat-c" {
		t.Fatalf("past the limit the kept readings are %q, want the one asked for longest ago dropped", got)
	}
	if want := "kept conversation log readings: 1 readings dropped"; !strings.HasPrefix(notices.String(), want) || strings.Count(notices.String(), "\n") != 1 {
		t.Fatalf("the first drop wrote %q to the log, want one line starting %q", notices.String(), want)
	}

	// Asking for b again makes c the one asked for longest ago.
	ask("chat-b")
	ask("chat-d")
	if got := keptNow(); got != "chat-b chat-d" {
		t.Fatalf("after b was asked for again the kept readings are %q, want c dropped", got)
	}
	if strings.Count(notices.String(), "\n") != 1 {
		t.Fatalf("a second drop within the hour wrote to the log again: %q", notices.String())
	}

	now = now.Add(time.Hour)
	ask("chat-b")
	ask("chat-e")
	if got := keptNow(); got != "chat-b chat-e" {
		t.Fatalf("the kept readings are %q, want d dropped", got)
	}
	if lines := strings.Split(strings.TrimSuffix(notices.String(), "\n"), "\n"); len(lines) != 2 || !strings.HasPrefix(lines[1], "kept conversation log readings: 2 readings dropped") {
		t.Fatalf("a drop an hour after the first notice wrote %q, want a second line counting both drops since", notices.String())
	}

	// A dropped reading is read again from the start of its log.
	ask("chat-a")
	if reading := keptReadingOf(kept, paths["chat-a"]); reading == nil || reading.read != size+1 {
		t.Fatalf("the dropped reading of a was not read again whole: %+v", reading)
	}
}

// A reading larger than the size limit on its own is answered and not kept, and
// it drops nothing else.
func TestKeptReadingsAnswerButDoNotKeepAReadingOverTheSizeLimit(t *testing.T) {
	logs := newKeptLogs(t)
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	small, _ := logs.write("chat-small", "s")
	large, size := logs.write("chat-large", strings.Repeat("l", 2000), strings.Repeat("m", 2000))
	kept := newKeptReadings(30*time.Minute, size-1, func() time.Time { return now }, nil)

	logs.read(kept, small, "chat-small")
	logs.read(kept, large, "chat-large")
	if keptReadingOf(kept, large) != nil {
		t.Fatal("a reading over the size limit on its own was kept")
	}
	if keptReadingOf(kept, small) == nil {
		t.Fatal("a reading over the size limit dropped another that fits")
	}
	logs.read(kept, large, "chat-large")
	if got := fmt.Sprint(len(kept.readings)); got != "1" {
		t.Fatalf("after asking twice for a reading over the limit %s readings are kept", got)
	}
}
