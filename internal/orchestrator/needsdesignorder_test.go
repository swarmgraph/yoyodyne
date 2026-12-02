package orchestrator

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backlog"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// designBacklog is a backlog as a test sets it: each entry ready unless it is one
// of the held ones, in the order given.
type designBacklog struct {
	ids   []string
	held  map[string]bool
	err   error
	reads int
}

func (q *designBacklog) read(context.Context) (backlog.Queue, error) {
	q.reads++
	if q.err != nil {
		return backlog.Queue{}, q.err
	}
	queue := backlog.Queue{}
	for index, id := range q.ids {
		queue.Entries = append(queue.Entries, backlog.Entry{Position: index + 1, ID: id, Ready: !q.held[id], NeedsDesign: q.held[id]})
	}
	return queue, nil
}

// withQueue wires the backlog's order into the wake, with one developer seat,
// so an item is next to be picked with fewer than two ready items ahead.
func (w *architectWake) withQueue(ids []string, held ...string) *designBacklog {
	queue := &designBacklog{ids: ids, held: map[string]bool{}}
	for _, id := range held {
		queue.held[id] = true
	}
	w.trigger.NeedsDesignQueue = queue.read
	w.trigger.DeveloperSeats = 1
	return queue
}

// The wake lists every held item in the backlog's order, with its position and
// the ready items ahead of it, marks the one near the head as next to be
// picked, and asks for them nearest the head first.
func TestTheWakeListsHeldItemsInTheBacklogsOrderWithTheReadyItemsAhead(t *testing.T) {
	t.Parallel()

	w := newArchitectWake(t)
	w.withQueue([]string{"ready-1", "held-near", "ready-2", "ready-3", "held-far"}, "held-near", "held-far")
	// The export lists the far one first; the wake lists by the backlog.
	w.items.label("held-far", "Far from the head")
	w.items.label("held-near", "Near the head")

	if fired := w.fire(t, recurringNow); len(fired.Fired) != 1 {
		t.Fatalf("fired = %+v, want one wake", fired.Fired)
	}
	message := w.lastMessage(t)
	near := strings.Index(message, "- held-near, position 2, 1 ready item ahead, next to be picked, newly labelled: Near the head")
	far := strings.Index(message, "- held-far, position 5, 3 ready items ahead, newly labelled: Far from the head")
	if !strings.Contains(message, "Held for a design, in the backlog's order (2):") || near < 0 || far < 0 || far < near {
		t.Fatalf("message = %s, want both items listed in the backlog's order with their places", message)
	}
	for _, want := range []string{
		"fewer than 2 ready items ahead of it, twice the number of developer seats",
		"Take them in the order listed, nearest the head of the backlog first",
	} {
		if !strings.Contains(message, want) {
			t.Errorf("message lacks %q:\n%s", want, message)
		}
	}
	if strings.Contains(message, "Take them by priority first, then age") {
		t.Errorf("message still asks for priority order:\n%s", message)
	}
	record, _, err := w.wakes.Load()
	if err != nil || !record.HasNearHead("held-near") || record.HasNearHead("held-far") {
		t.Fatalf("record = %+v, %v, want only the item near the head recorded as woken for there", record, err)
	}
}

// An item she was woken for when it was labelled is put to her again once it
// comes near the head, once for each time it comes near.
func TestAnItemComingNearTheHeadWakesTheArchitectAgainOnce(t *testing.T) {
	t.Parallel()

	w := newArchitectWake(t)
	queue := w.withQueue([]string{"ready-1", "ready-2", "ready-3", "held"}, "held")
	w.items.label("held", "Waits on a design")
	if fired := w.fire(t, recurringNow); len(fired.Fired) != 1 {
		t.Fatalf("fired = %+v, want the labelling to wake her", fired.Fired)
	}

	// Two ready items are started, and the held one now has one ahead of it.
	queue.ids = []string{"ready-3", "held"}
	if fired := w.fire(t, recurringNow.Add(time.Minute)); len(fired.Fired) != 0 {
		t.Fatalf("fired = %+v, want nothing sooner than the recurring minimum", fired.Fired)
	}
	if fired := w.fire(t, recurringNow.Add(6*time.Minute)); len(fired.Fired) != 1 {
		t.Fatalf("fired = %+v, want the item near the head put to her again", fired.Fired)
	}
	message := w.lastMessage(t)
	if !strings.Contains(message, "came near the head of the backlog") ||
		!strings.Contains(message, "- held, position 2, 1 ready item ahead, next to be picked: Waits on a design") {
		t.Fatalf("message = %s, want the item named as next to be picked", message)
	}
	for _, at := range []time.Duration{12 * time.Minute, time.Hour, 6 * time.Hour} {
		if fired := w.fire(t, recurringNow.Add(at)); len(fired.Fired) != 0 {
			t.Fatalf("fired at +%s = %+v, want one wake for the item staying near the head", at, fired.Fired)
		}
	}

	// It drops back behind new work, and comes near again later.
	queue.ids = []string{"new-1", "new-2", "new-3", "held"}
	if fired := w.fire(t, recurringNow.Add(7*time.Hour)); len(fired.Fired) != 0 {
		t.Fatalf("fired = %+v, want nothing while it is back from the head", fired.Fired)
	}
	if record, _, err := w.wakes.Load(); err != nil || record.HasNearHead("held") {
		t.Fatalf("record = %+v, %v, want the item dropped from near the head", record, err)
	}
	queue.ids = []string{"held"}
	if fired := w.fire(t, recurringNow.Add(8*time.Hour)); len(fired.Fired) != 1 {
		t.Fatalf("fired = %+v, want the item coming near again to wake her again", fired.Fired)
	}
	if !strings.Contains(w.lastMessage(t), "- held, position 1, no ready item ahead, next to be picked") {
		t.Fatalf("message = %s, want the item at the head", w.lastMessage(t))
	}
}

// The backlog is not read on a pull that could wake nobody, because reading it
// asks the tracker.
func TestTheBacklogIsReadOnlyWhereTheWakeCouldBeTaken(t *testing.T) {
	t.Parallel()

	w := newArchitectWake(t)
	queue := w.withQueue([]string{"ready-1", "ready-2", "ready-3", "held"}, "held")
	w.fire(t, recurringNow)
	if queue.reads != 0 {
		t.Fatalf("read the backlog %d times with nothing labelled, want none", queue.reads)
	}
	w.items.label("held", "Waits on a design")
	w.fire(t, recurringNow.Add(time.Minute))
	reads := queue.reads
	if reads != 1 {
		t.Fatalf("read the backlog %d times for the wake, want once", reads)
	}
	w.fire(t, recurringNow.Add(2*time.Minute))
	if queue.reads != reads {
		t.Fatalf("read the backlog again sooner than the recurring minimum after the wake, want it left alone")
	}
}

// A backlog that cannot be read leaves the wake as it was before the order was
// read: the item is still put to her, by when it was labelled, and she is told
// the order is missing.
func TestAnUnreadableBacklogListsTheItemsAsBefore(t *testing.T) {
	t.Parallel()

	w := newArchitectWake(t)
	queue := w.withQueue(nil)
	queue.err = errors.New("the tracker did not answer")
	w.items.label("yoyodyne-ifd.501", "Choose the record's owner")
	w.clock.now = recurringNow
	w.role.answers = append(w.role.answers, scriptedTurn{result: complete("looked")})
	fired, err := w.trigger.Fire(context.Background())
	if err == nil || !strings.Contains(err.Error(), "read the backlog's order") {
		t.Fatalf("Fire() error = %v, want the reading's failure said", err)
	}
	if len(fired.Fired) != 1 {
		t.Fatalf("fired = %+v, want the wake taken anyway", fired.Fired)
	}
	message := w.lastMessage(t)
	for _, want := range []string{"Newly labelled (1):\n- yoyodyne-ifd.501: Choose the record's owner", "The backlog's order could not be read for this pass (the tracker did not answer)", "Take them by priority first, then age"} {
		if !strings.Contains(message, want) {
			t.Errorf("message lacks %q:\n%s", want, message)
		}
	}
}

// Nothing waits for a design that was not already going to: with an item held
// for a design at the head of the backlog, an item with no label and no design
// dependency starts at the same pull, as it did before.
func TestAnItemWithNoDesignHoldStartsAsBefore(t *testing.T) {
	t.Parallel()

	held := beads.WorkItem{ID: "yoyodyne-held", Title: "Waits on a design", Status: "open", Priority: 0, Labels: []string{domain.NeedsDesignLabel}}
	free := beads.WorkItem{ID: "yoyodyne-free", Title: "Needs no design", Status: "open", Priority: 1}
	harness := newScheduleHarness(held, free)

	schedule, err := Scheduler{Open: harness.open}.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if len(schedule.Started) != 1 || schedule.Started[0].WorkItemID != free.ID {
		t.Fatalf("started = %#v, want the item with no design hold started at the first pull: %s", schedule.Started, schedule.Render())
	}
}
