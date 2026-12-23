package runstate

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
)

// forgetTrackerReadings drops what this process keeps of every shared
// reading, as a new process starts with nothing.
func forgetTrackerReadings() {
	keptTrackerReadings.mu.Lock()
	defer keptTrackerReadings.mu.Unlock()
	keptTrackerReadings.kept = map[string]keptTrackerReading{}
}

// decodedFromJSON is the document decoded from its JSON alone, as a build
// that keeps no copy reads it, encoded again for comparing.
func decodedFromJSON(t *testing.T, store *TrackerReadingStore) string {
	t.Helper()
	encoded, err := os.ReadFile(store.Path())
	if err != nil {
		t.Fatal(err)
	}
	var reading TrackerReading
	if err := json.Unmarshal(encoded, &reading); err != nil {
		t.Fatal(err)
	}
	if err := expandTrackerReading(&reading); err != nil {
		t.Fatal(err)
	}
	reading.SchemaVersion = TrackerReadingSchemaVersion
	again, _ := json.Marshal(reading)
	return string(again)
}

// wholeReading is reading with every item's long text in its fields, as a
// reader asking for each item's text is handed it.
func wholeReading(reading TrackerReading) TrackerReading {
	whole := func(items []beads.WorkItem) []beads.WorkItem {
		if items == nil {
			return nil
		}
		filled := make([]beads.WorkItem, len(items))
		for at, item := range items {
			filled[at] = item.WithText()
		}
		return filled
	}
	reading.Every, reading.Ready, reading.Closed = whole(reading.Every), whole(reading.Ready), whole(reading.Closed)
	return reading
}

func trackerReadingsDecoded() (fromJSON, fromCopy int64) {
	return trackerReadingDecodes.Load(), trackerReadingCopiesRead.Load()
}

// A reader of an unchanged shared reading decodes nothing its process has
// already decoded or written, and a process that has decoded nothing takes the
// binary copy instead of decoding the JSON. Either way it is handed what
// decoding the JSON gives, empty lists that are not absent included. Once the
// document is replaced by a writer that keeps no copy, as an older build is,
// the JSON is decoded again and the new answer given.
//
// It is not run in parallel, because it counts decodes across the package.
func TestAnUnchangedSharedTrackerReadingIsNotDecodedAgain(t *testing.T) {
	store := newTrackerReadingStore(t)
	closedAt := time.Date(2026, 12, 20, 9, 30, 0, 0, time.FixedZone("PST", -8*3600))
	items := []beads.WorkItem{
		{ID: "yoyodyne-1", Title: "open work", Status: "open", Dependencies: []beads.Dependency{}, Labels: []string{"reliability"}},
		{ID: "yoyodyne-2", Title: "closed work", Status: "closed", ClosedAt: closedAt, FramedNotes: "first note", Notes: beads.PlainNotes("first note")},
	}
	if _, err := store.Share(context.Background(), time.Minute, func(*TrackerReading) (TrackerReading, bool) {
		return TrackerReading{Every: items, Ready: items[:1]}, true
	}); err != nil {
		t.Fatalf("Share() error = %v", err)
	}
	if _, err := os.Stat(store.copyPath()); err != nil {
		t.Fatalf("the writer kept no copy beside the document: %v", err)
	}
	want := decodedFromJSON(t, store)
	if !bytes.Contains([]byte(want), []byte(`"Dependencies":[]`)) {
		t.Fatalf("the fixture's empty dependency list did not survive the JSON: %s", want)
	}
	read := func() string {
		t.Helper()
		reading, err := store.read()
		if err != nil {
			t.Fatalf("read() error = %v", err)
		}
		got, _ := json.Marshal(wholeReading(reading))
		return string(got)
	}

	// The writer's own process decodes nothing.
	jsonBefore, copyBefore := trackerReadingsDecoded()
	if got := read(); got != want {
		t.Fatalf("the writer's process reads\n%s\nwant what the JSON gives\n%s", got, want)
	}
	if jsonAfter, copyAfter := trackerReadingsDecoded(); jsonAfter != jsonBefore || copyAfter != copyBefore {
		t.Fatalf("the writer's process decoded the reading again (%d from JSON, %d from the copy)", jsonAfter-jsonBefore, copyAfter-copyBefore)
	}

	// A new process takes the copy, and then decodes nothing more.
	forgetTrackerReadings()
	jsonBefore, copyBefore = trackerReadingsDecoded()
	if got := read(); got != want {
		t.Fatalf("a new process reads through the copy\n%s\nwant what the JSON gives\n%s", got, want)
	}
	if got := read(); got != want {
		t.Fatalf("a second read in that process gives\n%s\nwant\n%s", got, want)
	}
	if jsonAfter, copyAfter := trackerReadingsDecoded(); jsonAfter != jsonBefore || copyAfter != copyBefore+1 {
		t.Fatalf("a new process reading twice decoded %d from JSON and %d from the copy, want the copy once", jsonAfter-jsonBefore, copyAfter-copyBefore)
	}

	// A document replaced by a writer that keeps no copy is decoded again.
	changed := TrackerReading{SchemaVersion: TrackerReadingSchemaVersion, ProductID: "yoyodyne", StartedAt: time.Now().UTC(),
		Every: []beads.WorkItem{{ID: "yoyodyne-3", Title: "new work", Status: "open"}}}
	encoded, _ := json.Marshal(changed)
	replacement := store.Path() + ".new"
	if err := os.WriteFile(replacement, encoded, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(replacement, store.Path()); err != nil {
		t.Fatal(err)
	}
	jsonBefore, _ = trackerReadingsDecoded()
	if got, want := read(), decodedFromJSON(t, store); got != want {
		t.Fatalf("a replaced document reads\n%s\nwant what its JSON gives\n%s", got, want)
	}
	if jsonAfter, _ := trackerReadingsDecoded(); jsonAfter != jsonBefore+1 {
		t.Fatalf("a replaced document was decoded %d times from JSON, want once", jsonAfter-jsonBefore)
	}
}

// A copy that will not read is passed over: a new process decodes the JSON
// and is handed what it says.
func TestASharedTrackerReadingCopyThatWillNotReadIsPassedOver(t *testing.T) {
	store := newTrackerReadingStore(t)
	if _, err := store.Share(context.Background(), time.Minute, func(*TrackerReading) (TrackerReading, bool) {
		return TrackerReading{Every: []beads.WorkItem{{ID: "yoyodyne-1", Status: "open"}}}, true
	}); err != nil {
		t.Fatalf("Share() error = %v", err)
	}
	if err := os.WriteFile(store.copyPath(), []byte("not a copy"), 0o600); err != nil {
		t.Fatal(err)
	}
	forgetTrackerReadings()
	jsonBefore, _ := trackerReadingsDecoded()
	reading, err := store.read()
	if err != nil {
		t.Fatalf("read() error = %v", err)
	}
	got, _ := json.Marshal(wholeReading(reading))
	if want := decodedFromJSON(t, store); string(got) != want {
		t.Fatalf("read() over a spoiled copy = %s, want %s", got, want)
	}
	if jsonAfter, _ := trackerReadingsDecoded(); jsonAfter != jsonBefore+1 {
		t.Fatalf("a spoiled copy was decoded from JSON %d times, want once", jsonAfter-jsonBefore)
	}
}
