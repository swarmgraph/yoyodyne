package testharness

import (
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
)

// Labelled builds one open item at one priority carrying labels.
func Labelled(id string, priority int, labels ...string) beads.WorkItem {
	return beads.WorkItem{ID: id, Title: id, Status: "open", Priority: priority, Labels: labels}
}

// SlotReplay holds every run this harness starts until the test releases it, so
// a pull's choice is observed against exactly the runs in flight the test put
// there rather than against whatever happened to finish first.
type SlotReplay struct {
	Harness  *ScheduleHarness
	Releases map[string]chan struct{}
}

func NewSlotReplay(items ...beads.WorkItem) *SlotReplay {
	replay := &SlotReplay{Harness: NewScheduleHarness(items...), Releases: map[string]chan struct{}{}}
	for _, item := range items {
		replay.Releases[item.ID] = make(chan struct{})
	}
	replay.Harness.Run = func(h *ScheduleHarness, id string) (orchestrator.Outcome, error) {
		<-replay.Releases[id]
		return h.Complete(id), nil
	}
	return replay
}

// Release lets one run finish, once the pull that started it has been observed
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
func (r *SlotReplay) Release(t *testing.T, id string, startedSoFar int) {
	t.Helper()
	for len(r.Harness.PullOrder()) < startedSoFar {
		<-r.Harness.Started
	}
	close(r.Releases[id])
}

// StartedOrder is the order the scheduler chose items in, as its own record
// says it.
func StartedOrder(schedule orchestrator.Schedule) []string {
	order := make([]string, 0, len(schedule.Started))
	for _, started := range schedule.Started {
		order = append(order, started.WorkItemID)
	}
	return order
}
