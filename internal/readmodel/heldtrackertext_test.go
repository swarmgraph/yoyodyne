package readmodel

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// wholeDeliveryTracker is the delivery fixture's tracker able to answer the
// shared reading, which asks what is ready as well.
type wholeDeliveryTracker struct{ fakeDeliveryTracker }

func (wholeDeliveryTracker) Ready(context.Context) ([]beads.WorkItem, error) { return nil, nil }

// The delivery reading through the summary of the shared tracker reading,
// which holds closed items' text undecoded, gives the same answer as one
// reading every item's text from the tracker: a closed bug filed within 48
// hours that cites a change only in its notes still counts the change as
// failed (docs/decisions/kept-run-records-are-bounded-by-work-in-flight.md,
// rules 10 and 11).
func TestDeliveryThroughTheTrackerSummaryReadsAClosedBugsNotes(t *testing.T) {
	t.Parallel()
	fixture := deliveryFixture()
	tracker := wholeDeliveryTracker{fixture.Tracker.(fakeDeliveryTracker)}
	for index, item := range tracker.items {
		item.Status = "closed"
		if item.ID == "yoyodyne-ifd.x" {
			// Only its notes cite the change, not its title.
			item.Title = "Main fails"
			item.Notes, item.FramedNotes = "", beads.FrameNote(item.Description)
			item.Notes, item.Description = beads.PlainNotes(item.FramedNotes), ""
		}
		tracker.items[index] = item
	}
	direct := fixture
	direct.Tracker = tracker
	want := ReadDelivery(context.Background(), direct)

	readings, err := runstate.NewTrackerReadingStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	through := fixture
	through.Tracker, through.TrackerReadings = tracker, readings
	// The first reading writes the shared reading and its summary; the second is
	// handed what the summary holds, with closed items' text undecoded.
	_ = ReadDelivery(context.Background(), through)
	got := ReadDelivery(context.Background(), through)

	today := deliveryDay(t, got, "2026-10-20").ChangeFailure
	if today.Defects != 1 {
		t.Fatalf("through the summary, change failure on the 20th: %+v", today)
	}
	gotJSON, _ := json.Marshal(got)
	wantJSON, _ := json.Marshal(want)
	if string(gotJSON) != string(wantJSON) {
		t.Fatalf("the delivery reading through the summary is\n%s\nwant what the tracker gives\n%s", gotJSON, wantJSON)
	}
}
