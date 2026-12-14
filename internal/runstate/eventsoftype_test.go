package runstate

import (
	"os"
	"path/filepath"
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
