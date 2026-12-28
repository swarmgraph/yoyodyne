package chat

import (
	"context"
	"strings"
	"testing"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/backlog"
	"github.com/mason-bryant/yoyodyne/internal/beads"
)

// countedHolds is the held work as it changes under a round: every item reads
// as free in the whole reading, and an item read alone reads as held.
type countedHolds struct {
	whole int
	alone []string
}

func (h *countedHolds) HeldForAPerson(context.Context) (backlog.Holds, error) {
	h.whole++
	return backlog.ReadHolds(nil), nil
}

func (h *countedHolds) ItemHeldForAPerson(_ context.Context, workItemID string) (backlog.Holds, error) {
	h.alone = append(h.alone, workItemID)
	return backlog.ReadHolds(map[string]backlog.Hold{workItemID: {Reason: "run run-late stopped on it since", RunID: "run-late"}}), nil
}

// A round that reads and surveys several items makes the whole reading once. A
// repair in it is judged on its own item's hold as it stands when it runs, so a
// stop recorded after the round's reading refuses it, and a read after an act on
// an item is of that item as it then stands. The next round reads again.
func TestARoundReadsWhatIsHeldOnceAndARepairChecksItsOwnItemAfresh(t *testing.T) {
	t.Parallel()

	items := map[string]beads.WorkItem{}
	for _, id := range []string{"yoyodyne-1", "yoyodyne-2", "yoyodyne-3"} {
		items[id] = beads.WorkItem{ID: id, Title: "Item " + id, Status: "blocked"}
	}
	tracker := &fakeTracker{items: items, blockedItems: []beads.WorkItem{items["yoyodyne-3"]}}
	held := &countedHolds{}
	options := testOptions(t, &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "session-1", FinalText: trackerReply("Reading.",
			`{"action":"read","id":"yoyodyne-1"}`,
			`{"action":"read","id":"yoyodyne-2"}`,
			`{"action":"survey"}`,
			`{"action":"read","id":"yoyodyne-3"}`,
			`{"action":"repair","id":"yoyodyne-3","state":"status","reason":"nothing unfinished blocks it"}`,
			`{"action":"read","id":"yoyodyne-3"}`)},
		{SessionID: "session-1", FinalText: trackerReply("Again.", `{"action":"read","id":"yoyodyne-1"}`)},
		{SessionID: "session-1", FinalText: "Done."},
	}})
	options.Tracker = tracker
	options.Held = held
	options.Directives = &fakeDirectives{}

	reply, err := openTestSession(t, options).Send(context.Background(), "Tidy the queue.")
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if len(reply.Actions) != 7 {
		t.Fatalf("%d actions were carried out, want 7: %#v", len(reply.Actions), reply.Actions)
	}
	if held.whole != 2 {
		t.Errorf("two rounds made the whole reading %d times, want once each", held.whole)
	}
	if strings.Join(held.alone, " ") != "yoyodyne-3 yoyodyne-3" {
		t.Errorf("items read alone = %v, want the repaired item as the repair ran and as it was read afterwards", held.alone)
	}
	if before := reply.Actions[3].Detail; !strings.Contains(before, "nothing the harness records after a stopped run is holding this item") {
		t.Errorf("the read before the repair does not come from the round's reading:\n%s", before)
	}
	if repair := reply.Actions[4]; repair.Applied || !strings.Contains(repair.Failure, "run-late") {
		t.Errorf("the repair = %#v, want it refused for the stop recorded since the round's reading", repair)
	}
	if len(tracker.unblocked) != 0 {
		t.Errorf("a held item was released: %v", tracker.unblocked)
	}
	if after := reply.Actions[5].Detail; !strings.Contains(after, "held: it is about run run-late") {
		t.Errorf("the read after the repair does not say the item is held as it now stands:\n%s", after)
	}
}
