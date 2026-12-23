package orchestrator

import (
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/beads"
)

// A developer slot that prefers a label: it pulls the label's ready work first
// and the rest only when none is ready, a slot with no preference leaves labelled
// work to it while it is free, and the report says which slot took what and what
// was left for another slot.

// labelled builds one open item at one priority carrying labels.
func labelled(id string, priority int, labels ...string) beads.WorkItem {
	return beads.WorkItem{ID: id, Title: id, Status: "open", Priority: priority, Labels: labels}
}

// slotReplay holds every run this harness starts until the test releases it, so
// a pull's choice is observed against exactly the runs in flight the test put
// there rather than against whatever happened to finish first.
type slotReplay struct {
	harness  *scheduleHarness
	releases map[string]chan struct{}
}

func newSlotReplay(items ...beads.WorkItem) *slotReplay {
	replay := &slotReplay{harness: newScheduleHarness(items...), releases: map[string]chan struct{}{}}
	for _, item := range items {
		replay.releases[item.ID] = make(chan struct{})
	}
	replay.harness.run = func(h *scheduleHarness, id string) (Outcome, error) {
		<-replay.releases[id]
		return h.complete(id), nil
	}
	return replay
}

// release lets one run finish, once the pull that started it has been observed
// to have started as many runs as the test expects so far.
//
// What the runs were started in is read from the schedule afterwards rather
// than from the harness's order of starts: two runs one pull starts are two
// goroutines, and which of them reaches the harness first is nothing the
// scheduler decides.
//
// The wait is on the harness's own announcement of a start and on nothing
// else: a scheduler that never starts the run is reported by the binary's own
// timeout with this goroutine named, rather than by a bound here that a loaded
// machine reaches with the scheduler working.
func (r *slotReplay) release(t *testing.T, id string, startedSoFar int) {
	t.Helper()
	for len(r.harness.pullOrder()) < startedSoFar {
		<-r.harness.started
	}
	close(r.releases[id])
}

// startedOrder is the order the scheduler chose items in, as its own record
// says it.
func startedOrder(schedule Schedule) []string {
	order := make([]string, 0, len(schedule.Started))
	for _, started := range schedule.Started {
		order = append(order, started.WorkItemID)
	}
	return order
}
