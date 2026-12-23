package runstate

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// appendSavedReadingLog appends count events to the log at path, every tenth a
// concern raised and the rest agent messages padded to about a kilobyte, so the
// log passes the size from which a reading is kept on disk.
func appendSavedReadingLog(t *testing.T, path, conversationID string, from, count int) {
	t.Helper()
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	at := time.Date(2026, 12, 23, 1, 0, 0, 0, time.UTC)
	for sequence := from; sequence < from+count; sequence++ {
		eventType, payload := execution.EventAgentMessage, any(map[string]string{"text": strings.Repeat("x", 1000)})
		if sequence%10 == 0 {
			eventType, payload = execution.EventConcernRaised, map[string]any{"concern": sequence}
		}
		event, err := execution.NewEvent(conversationID, uint64(sequence+1), at, eventType, "test", payload)
		if err != nil {
			t.Fatal(err)
		}
		encoded, err := encodeEvent(event)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write(encoded); err != nil {
			t.Fatal(err)
		}
	}
}

// A process that has never read a conversation's log takes up the reading
// another process kept on disk and reads only what was appended since, with
// the answer a reading of the whole log gives; a log replaced since is read
// from its start, and so is one whose kept file will not read.
func TestASavedReadingIsTakenUpByAProcessThatNeverReadTheLog(t *testing.T) {
	directory := t.TempDir()
	saved := filepath.Join(directory, "kept-readings", "conversations")
	conversationID := keptLogID("saved")
	path := filepath.Join(directory, conversationID+".events.jsonl")
	types := []execution.EventType{execution.EventConcernRaised}
	appendSavedReadingLog(t, path, conversationID, 0, 1500)

	ask := func(kept *keptReadings) ([]execution.Event, int64) {
		t.Helper()
		events, skipped, err := kept.eventsOfTypeSaved(path, saved, conversationID, types)
		if err != nil {
			t.Fatal(err)
		}
		whole, wholeSkipped, err := eventsOfType(path, conversationID, types)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(events, whole) || len(skipped) != len(wholeSkipped) {
			t.Fatalf("the reading answered %d events, where reading the log whole answers %d", len(events), len(whole))
		}
		kept.mu.Lock()
		defer kept.mu.Unlock()
		return events, kept.readings[keptEventsKey(path, types)].read
	}
	newProcess := func() *keptReadings { return newKeptReadings(time.Hour, 64<<20, time.Now, nil) }

	first, read := ask(newProcess())
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 150 || read != info.Size() {
		t.Fatalf("the first process found %d concerns reading %d bytes, want 150 reading all %d", len(first), read, info.Size())
	}

	appendSavedReadingLog(t, path, conversationID, 1500, 20)
	grown, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	second, read := ask(newProcess())
	if len(second) != 152 || read != grown.Size()-info.Size() {
		t.Fatalf("a second process found %d concerns reading %d bytes, want 152 reading only the %d appended", len(second), read, grown.Size()-info.Size())
	}

	// A log replaced by one that begins differently is not the log the kept
	// file was read from.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	appendSavedReadingLog(t, path, conversationID, 5, 1500)
	replaced, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, read := ask(newProcess()); read != replaced.Size() {
		t.Fatalf("a replaced log was read for %d bytes, want all %d", read, replaced.Size())
	}

	// A kept file that will not read is read past.
	matches, err := filepath.Glob(filepath.Join(saved, "*.json"))
	if err != nil || len(matches) != 1 {
		t.Fatalf("kept files: %v, %v", matches, err)
	}
	if err := os.WriteFile(matches[0], []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, read := ask(newProcess()); read != replaced.Size() {
		t.Fatalf("a log whose kept file will not read was read for %d bytes, want all %d", read, replaced.Size())
	}
}
