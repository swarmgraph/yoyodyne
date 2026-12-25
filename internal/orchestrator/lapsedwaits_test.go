package orchestrator

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// lapsedClearingNotes keeps the counts of old reasons to clear a session
// writes, in order.
type lapsedClearingNotes struct {
	mu    sync.Mutex
	notes []runstate.ClearingReasons
	said  []string
}

func (n *lapsedClearingNotes) Record(state SessionState) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if state.ClearingReasons != nil {
		n.notes = append(n.notes, *state.ClearingReasons)
		n.said = append(n.said, state.Reason)
	}
	return nil
}

// When the named epics stop limiting work, hundreds of ready items still
// carry "outside the named epics", and each clear is a tracker write. The pull
// fills every free developer slot before it clears any of them, clears only a
// few, and says how many are left; later pulls carry the clearing on.
func TestFreeSlotsAreFilledBeforeHundredsOfLapsedEpicReasonsAreCleared(t *testing.T) {
	t.Parallel()
	const carrying = 300
	ids := make([]string, 0, carrying)
	for index := range carrying {
		ids = append(ids, fmt.Sprintf("yoyodyne-item%03d", index))
	}
	items := readyItems(ids...)
	for index := range items {
		items[index].SchedulingWait = &beads.SchedulingWait{Class: string(runstate.PassedOverOutsideNamedEpics), Reason: "outside the epics the operator named"}
	}
	harness := newScheduleHarness(items...)
	harness.capacity = 3
	startedAtFirstClear := -1
	clears := 0
	// Each run starts on its own goroutine once dispatched, so the first clear
	// waits a while for the three starts. Had the pull cleared before it filled
	// the slots, nothing would have been dispatched and none would come.
	harness.onSchedulingWait = func(h *scheduleHarness) {
		h.mu.Lock()
		clears++
		first := startedAtFirstClear < 0
		h.mu.Unlock()
		if !first {
			return
		}
		deadline := time.After(5 * time.Second)
		for {
			h.mu.Lock()
			count := len(h.order)
			h.mu.Unlock()
			if count >= 3 {
				break
			}
			select {
			case <-h.started:
				continue
			case <-deadline:
			}
			break
		}
		h.mu.Lock()
		startedAtFirstClear = len(h.order)
		h.mu.Unlock()
	}
	notes := &lapsedClearingNotes{}
	// No epics are named, so no item is refused any more and every kept reason
	// has lapsed. Limit ends the pass after its first pull's three starts.
	if _, err := (Scheduler{Open: harness.open, Limit: 3, Watching: true, Sleep: harness.sleep, Sessions: notes}).Schedule(context.Background()); err != nil {
		t.Fatal(err)
	}
	harness.mu.Lock()
	defer harness.mu.Unlock()
	if len(harness.order) != 3 {
		t.Fatalf("started %v; want the three free slots filled", harness.order)
	}
	if startedAtFirstClear != 3 {
		t.Fatalf("%d item(s) had started when the first old reason was cleared; want all three free slots filled first", startedAtFirstClear)
	}
	if clears != lapsedClearsPerPull {
		t.Fatalf("cleared %d old reasons in one pull; want at most %d", clears, lapsedClearsPerPull)
	}
	still := 0
	for _, item := range harness.Items {
		if item.SchedulingWait != nil {
			still++
		}
	}
	if want := carrying - lapsedClearsPerPull; still != want {
		t.Fatalf("%d items still carry the old reason; want %d", still, want)
	}
	notes.mu.Lock()
	defer notes.mu.Unlock()
	if len(notes.notes) != 2 || notes.notes[0].Left != carrying-3 || notes.notes[1].Left != carrying-3-lapsedClearsPerPull {
		t.Fatalf("notes = %+v; want the count before the clearing and the count left after it, leaving out the three started", notes.notes)
	}
	if !strings.Contains(notes.said[1], "is clearing old reasons") || !strings.Contains(notes.said[1], strconv.Itoa(carrying-3-lapsedClearsPerPull)+" items still carry") {
		t.Fatalf("said %q; want the clearing in plain words with how many are left", notes.said[1])
	}
}

// A session that has cleared every lapsed reason says so once, and one that
// never had any to clear writes nothing.
func TestClearingReasonsNotesOnlyChangesAndTheEnd(t *testing.T) {
	t.Parallel()
	notes := &lapsedClearingNotes{}
	harness := newScheduleHarness()
	session := &watchSession{to: notes, now: harness.clock, schedule: &Schedule{}}
	session.clearingReasons(0)
	session.clearingReasons(20)
	session.clearingReasons(20)
	session.clearingReasons(4)
	session.clearingReasons(0)
	session.clearingReasons(0)
	notes.mu.Lock()
	defer notes.mu.Unlock()
	if len(notes.notes) != 3 || notes.notes[0].Left != 20 || notes.notes[1].Left != 4 || notes.notes[2].Left != 0 {
		t.Fatalf("notes = %+v; want 20, 4 and the clearing finished", notes.notes)
	}
	if !notes.notes[1].Since.Equal(notes.notes[0].Since) {
		t.Fatalf("since moved from %s to %s within one clearing", notes.notes[0].Since, notes.notes[1].Since)
	}
}
