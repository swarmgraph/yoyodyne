package runstate

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// A shortened reading keeps each event of the types asked for with only its
// summary, counts only what it keeps toward the size limit, and is taken up
// from disk by a process that never read the log, which then reads only what
// was appended since.
func TestAShortenedReadingKeepsOnlyTheSummaryAndReadsOnlyWhatWasAppended(t *testing.T) {
	directory := t.TempDir()
	saved := filepath.Join(directory, "kept-readings", "conversations")
	conversationID := keptLogID("shortened")
	path := filepath.Join(directory, conversationID+".events.jsonl")
	appendSavedReadingLog(t, path, conversationID, 0, 1500)

	types := []execution.EventType{execution.EventAgentMessage}
	shorten := func(event execution.Event) json.RawMessage {
		return json.RawMessage(fmt.Sprintf(`{"bytes":%d}`, len(event.Payload)))
	}
	ask := func(kept *keptReadings) ([]execution.Event, *keptEventReading) {
		t.Helper()
		events, skipped, err := kept.shortenedEvents(path, saved, conversationID, "sizes", shorten, types)
		if err != nil || len(skipped) != 0 {
			t.Fatalf("the reading: %v, %v", skipped, err)
		}
		if len(kept.readings) != 1 {
			t.Fatalf("%d readings kept, want one", len(kept.readings))
		}
		for _, reading := range kept.readings {
			return events, reading
		}
		return nil, nil
	}
	newProcess := func() *keptReadings { return newKeptReadings(time.Hour, 64<<20, time.Now, nil) }

	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	first, reading := ask(newProcess())
	if len(first) != 1350 || reading.read != before.Size() {
		t.Fatalf("the first process kept %d events reading %d bytes, want 1350 reading all %d", len(first), reading.read, before.Size())
	}
	if payload := string(first[0].Payload); !strings.HasPrefix(payload, `{"bytes":10`) {
		t.Errorf("the first event kept %q, want only its size", payload)
	}
	if reading.lineBytes > before.Size()/3 {
		t.Errorf("the reading counts %d bytes of a %d byte log, want only what it keeps", reading.lineBytes, before.Size())
	}

	appendSavedReadingLog(t, path, conversationID, 1500, 20)
	after, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	second, reading := ask(newProcess())
	if len(second) != 1368 || reading.read != after.Size()-before.Size() {
		t.Fatalf("a second process kept %d events reading %d bytes, want 1368 reading only the %d appended", len(second), reading.read, after.Size()-before.Size())
	}
}
