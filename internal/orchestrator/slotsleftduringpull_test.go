package orchestrator

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// queuedAfterReading is the schedule harness whose runs named in ending have
// their approved changes admitted to the merge queue the moment a pull has
// read the runs in flight, once armed: the pull counted them as working, and
// their own records, read again, say they ended and hold no slot. Their
// processes are still finishing, so the session has not collected them.
type queuedAfterReading struct {
	harnessWithHistory
	ending []string
	state  *queuedAfterReadingState
}

type queuedAfterReadingState struct {
	mu    sync.Mutex
	armed bool
	ended bool
	// sessions and before are the session's record and how many transitions it
	// held when the runs entered the merge queue.
	sessions *recordedSessions
	before   int
}

func (q queuedAfterReading) Incomplete() ([]runstate.State, error) {
	states, err := q.scheduleHarness.Incomplete()
	q.state.mu.Lock()
	defer q.state.mu.Unlock()
	if !q.state.armed || q.state.ended {
		return states, err
	}
	q.state.ended = true
	if q.state.sessions != nil {
		q.state.sessions.mu.Lock()
		q.state.before = len(q.state.sessions.transitions)
		q.state.sessions.mu.Unlock()
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	for index, id := range q.ending {
		admitted := q.inFlight[id]
		delete(q.inFlight, id)
		completed := q.now
		admitted.Status, admitted.Phase, admitted.CompletedAt = runstate.StatusSucceeded, runstate.PhaseCleaningUp, &completed
		admitted.MergeQueue = &runstate.MergeQueueAdmissionRecord{EntryID: "mqe-" + id, Order: uint64(index + 1), TargetBranch: "main", AdmittedAt: completed}
		q.latest[id] = admitted
	}
	return states, err
}

// Three developer slots, each holding a run this session started. A pull reads
// the three working, and while it carries on their approved changes enter the
// merge queue, with ready work waiting; the processes behind them are still
// writing to the tracker, so none has handed its ending back. As on December
// 24 from 14:34 PST, that pull counted every slot taken by runs whose changes
// only waited in the merge queue, and the session waited on its own runs. Here
// it reads the records again before concluding every slot is taken, says which
// runs it had counted, and pulls again at once, which starts the ready work.
// Without that second look the pull that read the three working said every
// slot was counted taken by them, which is what this test refuses.
func TestReadyWorkStartsWhenTheSessionsThreeRunsEnterTheMergeQueueDuringAPull(t *testing.T) {
	t.Parallel()

	queued := []string{"yoyodyne-716p", "yoyodyne-ifd.428.200", "yoyodyne-ifd.430.104"}
	const ready = "yoyodyne-ifd.429.295"
	harness := newScheduleHarness(readyItems(append(slices.Clone(queued), ready)...)...)
	harness.capacity = 3
	harness.poll = 10 * time.Millisecond
	delete(harness.ReadyItems, ready)
	runs := queuedAfterReading{harnessWithHistory: harnessWithHistory{scheduleHarness: harness, latest: map[string]runstate.State{}},
		ending: queued, state: &queuedAfterReadingState{}}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	giveUp := time.AfterFunc(10*time.Second, cancel)
	defer giveUp.Stop()
	harness.hostedRun = func(ctx context.Context, h *scheduleHarness, id string) (Outcome, error) {
		<-ctx.Done()
		return Outcome{WorkItemID: id}, ctx.Err()
	}
	harness.onPull = func(h *scheduleHarness, pulls int) {
		h.mu.Lock()
		defer h.mu.Unlock()
		recorded := 0
		for _, id := range queued {
			if _, ok := h.inFlight[id]; ok {
				recorded++
			}
		}
		if slices.Contains(h.order, ready) || pulls > 200 {
			cancel()
			return
		}
		if recorded == len(queued) {
			runs.state.mu.Lock()
			runs.state.armed = true
			runs.state.mu.Unlock()
			h.ReadyItems[ready] = true
		}
	}
	open := func(ctx context.Context) (Pull, error) {
		pull, err := harness.open(ctx)
		pull.Runs = runs
		return pull, err
	}
	sessions := &recordedSessions{}
	runs.state.sessions = sessions
	var log bytes.Buffer
	schedule, err := Scheduler{Open: open, Watching: true, Sleep: harness.sleep, Now: harness.clock, Sessions: sessions, Log: &log}.Schedule(ctx)
	if err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("schedule: %v", err)
	}
	order := harness.pullOrder()
	for _, id := range queued {
		if countOf(order, id) != 1 {
			t.Fatalf("pulled %v, want %s started once", order, id)
		}
	}
	if !slices.Contains(order, ready) {
		t.Fatalf("pulled %v, want the ready work started into a slot the runs in the merge queue no longer hold", order)
	}
	said := log.String()
	for _, id := range queued {
		if !strings.Contains(said, "run run-"+id+" of "+id) {
			t.Fatalf("log = %q, want it to name run run-%s as counted wrongly", said, id)
		}
	}
	if !strings.Contains(said, "its approved change is in the merge queue") || len(schedule.SlotCountCorrections) < len(queued) {
		t.Fatalf("log = %q, corrections = %q, want each correction to say the change is in the merge queue", said, schedule.SlotCountCorrections)
	}
	sessions.mu.Lock()
	defer sessions.mu.Unlock()
	if !runs.state.ended {
		t.Fatalf("the runs never entered the merge queue during a pull")
	}
	for _, transition := range sessions.transitions[runs.state.before:] {
		if transition.emptySlots != nil && strings.Contains(transition.emptySlots.Says(), "every developer slot is counted taken") {
			t.Fatalf("a pass said %q, want no slot counted taken by a run whose change is in the merge queue", transition.emptySlots.Says())
		}
	}
}
