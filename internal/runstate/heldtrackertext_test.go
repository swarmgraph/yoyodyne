package runstate

import (
	"context"
	"encoding/gob"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
)

// heldTextFixture is a reading of many closed items carrying long text, notes
// framed and plain among them, beside unfinished work, the shape of the
// operator's factory: most of the bytes are closed items' text.
func heldTextFixture() TrackerReading {
	var every []beads.WorkItem
	for index := range 40 {
		framed := beads.FrameNote(fmt.Sprintf("Goal served: [visible-spend] note %d", index)) + beads.FrameNote("cites yoyodyne-abc at 0123456789ab")
		item := beads.WorkItem{
			ID: fmt.Sprintf("yoyodyne-c%d", index), Title: fmt.Sprintf("closed %d", index), Status: "closed",
			Description: strings.Repeat("described ", 50) + fmt.Sprint(index), Design: "design " + fmt.Sprint(index),
			AcceptanceCriteria: "criteria " + fmt.Sprint(index), Notes: beads.PlainNotes(framed), FramedNotes: framed,
			Labels: []string{"bug"}, Dependencies: []beads.Dependency{},
		}
		if index%3 == 0 {
			item.FramedNotes, item.Notes = "", "plain notes "+fmt.Sprint(index)
		}
		every = append(every, item)
	}
	open := beads.WorkItem{ID: "yoyodyne-o1", Title: "open", Status: "open", Description: "open text", Notes: "open notes"}
	every = append([]beads.WorkItem{open}, every...)
	return TrackerReading{Every: every, Ready: every[:1]}
}

func writeHeldTextFixture(t *testing.T, store *TrackerReadingStore) {
	t.Helper()
	if _, err := store.Share(context.Background(), time.Minute, func(*TrackerReading) (TrackerReading, bool) {
		return heldTextFixture(), true
	}); err != nil {
		t.Fatalf("Share() error = %v", err)
	}
}

// A process reading the summary decodes every item's short fields and an
// unfinished item's text, holds every closed item's text undecoded, and
// decodes it only for the items a reader asks for, which then read exactly
// what the document holds. Rules 10 and 11 of the decision on kept run
// records (docs/decisions/kept-run-records-are-bounded-by-work-in-flight.md).
//
// It is not run in parallel, because it counts decodes across the package.
func TestTheTrackerSummaryDecodesClosedItemsTextOnlyWhereAsked(t *testing.T) {
	store := newTrackerReadingStore(t)
	writeHeldTextFixture(t, store)
	want := decodedFromJSON(t, store)

	forgetTrackerReadings()
	jsonBefore, copyBefore := trackerReadingsDecoded()
	heldBefore := heldTextsDecoded.Load()
	reading, err := store.read()
	if err != nil {
		t.Fatalf("read() error = %v", err)
	}
	if jsonAfter, copyAfter := trackerReadingsDecoded(); jsonAfter != jsonBefore || copyAfter != copyBefore+1 {
		t.Fatalf("reading decoded %d from JSON and %d from the summary, want the summary once", jsonAfter-jsonBefore, copyAfter-copyBefore)
	}
	if decoded := heldTextsDecoded.Load() - heldBefore; decoded != 0 {
		t.Fatalf("reading the summary decoded %d items' held text before any reader asked", decoded)
	}
	for _, item := range reading.Every {
		switch {
		case item.Status == "closed" && (item.Held == nil || item.Description != "" || item.Notes != "" || item.FramedNotes != ""):
			t.Fatalf("closed item %s was handed with its text decoded: %+v", item.ID, item)
		case item.Status != "closed" && (item.Held != nil || item.Description != "open text" || item.Notes != "open notes"):
			t.Fatalf("unfinished item %s was handed without its text: %+v", item.ID, item)
		}
		if item.Title == "" || len(item.Labels) == 0 && item.Status == "closed" {
			t.Fatalf("item %s lost a short field: %+v", item.ID, item)
		}
	}

	// One reader asks for two items' text, and only those two are decoded.
	var whole TrackerReading
	if err := json.Unmarshal([]byte(want), &whole); err != nil {
		t.Fatal(err)
	}
	for _, at := range []int{2, 4} {
		got, _ := json.Marshal(reading.Every[at].WithText())
		expected, _ := json.Marshal(whole.Every[at])
		if string(got) != string(expected) {
			t.Fatalf("item %s asked for reads\n%s\nwant\n%s", reading.Every[at].ID, got, expected)
		}
	}
	if decoded := heldTextsDecoded.Load() - heldBefore; decoded != 2 {
		t.Fatalf("asking for two items' text decoded %d, want 2", decoded)
	}

	// Every item asked for gives the whole reading the JSON gives.
	if got, _ := json.Marshal(wholeReading(reading)); string(got) != want {
		t.Fatalf("the summary with every text asked for reads\n%s\nwant\n%s", got, want)
	}
}

// A summary that is missing, cut short, written in another format, or made
// from an older document is never trusted: the reader decodes the document,
// is handed what it says, and makes the summary again, so the next process
// takes it.
//
// It is not run in parallel, because it counts decodes across the package.
func TestASpoiledTrackerSummaryIsRebuiltWithTheSameAnswer(t *testing.T) {
	spoil := map[string]func(t *testing.T, store *TrackerReadingStore){
		"missing": func(t *testing.T, store *TrackerReadingStore) {
			if err := os.Remove(store.copyPath()); err != nil {
				t.Fatal(err)
			}
		},
		"cut short": func(t *testing.T, store *TrackerReadingStore) {
			info, err := os.Stat(store.copyPath())
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Truncate(store.copyPath(), info.Size()-7); err != nil {
				t.Fatal(err)
			}
		},
		"another format": func(t *testing.T, store *TrackerReadingStore) {
			file, err := os.Create(store.copyPath())
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			info, _ := os.Stat(store.Path())
			identity, _ := FileStamp{info: info}.identity()
			old := struct {
				Version int
				Shape   string
				Stamp   savedStamp
				Empty   [][]int
				Reading TrackerReading
			}{Version: 1, Shape: trackerReadingShape(), Stamp: identity, Reading: TrackerReading{ProductID: "yoyodyne"}}
			if err := gob.NewEncoder(file).Encode(old); err != nil {
				t.Fatal(err)
			}
		},
		"older than the document": func(t *testing.T, store *TrackerReadingStore) {
			encoded, err := os.ReadFile(store.Path())
			if err != nil {
				t.Fatal(err)
			}
			replacement := store.Path() + ".new"
			if err := os.WriteFile(replacement, encoded, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(replacement, store.Path()); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, spoiled := range spoil {
		t.Run(name, func(t *testing.T) {
			store := newTrackerReadingStore(t)
			writeHeldTextFixture(t, store)
			spoiled(t, store)
			want := decodedFromJSON(t, store)

			forgetTrackerReadings()
			jsonBefore, _ := trackerReadingsDecoded()
			reading, err := store.read()
			if err != nil {
				t.Fatalf("read() error = %v", err)
			}
			if got, _ := json.Marshal(wholeReading(reading)); string(got) != want {
				t.Fatalf("read() over a summary %s reads\n%s\nwant\n%s", name, got, want)
			}
			if jsonAfter, _ := trackerReadingsDecoded(); jsonAfter != jsonBefore+1 {
				t.Fatalf("a summary %s was passed over %d times, want the document decoded once", name, jsonAfter-jsonBefore)
			}

			forgetTrackerReadings()
			jsonBefore, copyBefore := trackerReadingsDecoded()
			again, err := store.read()
			if err != nil {
				t.Fatalf("read() after the rebuild error = %v", err)
			}
			if jsonAfter, copyAfter := trackerReadingsDecoded(); jsonAfter != jsonBefore || copyAfter != copyBefore+1 {
				t.Fatalf("after a summary %s, the next process decoded %d from JSON and %d from the summary, want the rebuilt summary once", name, jsonAfter-jsonBefore, copyAfter-copyBefore)
			}
			if got, _ := json.Marshal(wholeReading(again)); string(got) != want {
				t.Fatalf("the rebuilt summary reads\n%s\nwant\n%s", got, want)
			}
		})
	}
}

// A reading made from one taken off the summary carries its closed items
// forward with their text held, and the document written from it still holds
// every item's text whole: nothing held is lost by a write.
func TestClosedItemsCarriedFromTheSummaryKeepTheirTextWhenWritten(t *testing.T) {
	t.Parallel()
	store := newTrackerReadingStore(t)
	writeHeldTextFixture(t, store)
	want := decodedFromJSON(t, store)
	forgetTrackerReadings()

	if _, err := store.Share(context.Background(), 0, func(kept *TrackerReading) (TrackerReading, bool) {
		if kept == nil {
			t.Fatal("no reading was kept to carry forward")
		}
		held := 0
		for _, item := range kept.Every {
			if item.Held != nil {
				held++
			}
		}
		if held == 0 {
			t.Fatal("the kept reading was not taken from the summary, so this proves nothing")
		}
		return TrackerReading{Every: kept.Every, Ready: kept.Ready}, true
	}); err != nil {
		t.Fatalf("Share() error = %v", err)
	}
	var wrote, wanted TrackerReading
	if err := json.Unmarshal([]byte(decodedFromJSON(t, store)), &wrote); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(want), &wanted); err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(wrote.Every)
	expected, _ := json.Marshal(wanted.Every)
	if string(got) != string(expected) {
		t.Fatalf("the document written from a reading off the summary holds\n%s\nwant\n%s", got, expected)
	}
}

// The supervisor's start makes the summary where none stands for the
// document, and a product with no document yet is no failure.
func TestKeepSummaryMakesTheTrackerSummaryBeforeAnyReader(t *testing.T) {
	t.Parallel()
	store := newTrackerReadingStore(t)
	if err := store.KeepSummary(context.Background()); err != nil {
		t.Fatalf("KeepSummary() with no document = %v, want nil", err)
	}
	writeHeldTextFixture(t, store)
	if err := os.Remove(store.copyPath()); err != nil {
		t.Fatal(err)
	}
	if err := store.KeepSummary(context.Background()); err != nil {
		t.Fatalf("KeepSummary() error = %v", err)
	}
	info, err := os.Stat(store.Path())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := store.readCopy(FileStamp{info: info}); !ok {
		t.Fatal("KeepSummary() left no summary a reader of the document can take")
	}
}
