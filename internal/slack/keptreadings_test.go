package slack

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/notify"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// finishRuns records count runs that succeeded, each on an item of its own
// numbered from first, and returns the last of them.
func finishRuns(t *testing.T, h *testHarness, first, count int) runstate.State {
	t.Helper()
	var last runstate.State
	for index := first; index < first+count; index++ {
		state := h.run(t, runstate.StatusSucceeded)
		state.WorkItemID = fmt.Sprintf("yoyodyne-ifd.70.%d", index)
		h.record(t, state)
		last = state
	}
	return last
}

// What the feed holds whole between passes is the work in flight, however many
// finished runs it has said everything about: each of those is kept as a change
// marker and the few fields its thread's status mark is read from. Adding more
// finished runs adds nothing held whole, the marks they set still stand, and a
// finished run whose record changes is read again.
func TestTheFeedHoldsWholeOnlyTheRunsItStillNeeds(t *testing.T) {
	t.Parallel()
	h := newTestHarness(t, time.Time{})
	idle := &idleFeed{harness: h}
	inFlight := h.run(t, runstate.StatusRunning)
	inFlight.WorkItemID = "yoyodyne-ifd.71"
	h.record(t, inFlight)
	finishRuns(t, h, 0, 5)
	idle.cursors = h.start()

	settle := func(finished int) Batch {
		t.Helper()
		var batch Batch
		// One pass says everything and closes what is settled; the next sets
		// the closed runs aside; the last says nothing.
		for range 3 {
			batch, _ = idle.poll(t)
		}
		if _, said := idle.poll(t); len(said) != 0 {
			t.Fatalf("a pass over nothing new said %v, want nothing", said)
		}
		if whole := h.feed.runs.Whole(); whole != 1 {
			t.Fatalf("the feed holds %d run records whole, want only the one in flight", whole)
		}
		if aside := len(h.feed.runs.Aside()); aside != finished || len(h.feed.finished) != finished {
			t.Fatalf("the feed set aside %d runs and kept %d markers, want %d of each", aside, len(h.feed.finished), finished)
		}
		for runID := range h.feed.finished {
			if cursor := idle.cursors.Streams[runStream(runID)]; !cursor.Closed {
				t.Fatalf("the cursor of set-aside run %s = %#v, want it kept closed", runID, cursor)
			}
		}
		return batch
	}

	settle(5)
	last := finishRuns(t, h, 5, 20)
	batch := settle(25)

	// A finished run still marks its item's thread, and the run in flight
	// still reads as working.
	for item, want := range map[string]notify.Status{last.WorkItemID: notify.StatusCompleted, inFlight.WorkItemID: notify.StatusWorking} {
		topic, err := notify.WorkItem(item)
		if err != nil {
			t.Fatalf("WorkItem(%s) error = %v", item, err)
		}
		if got := batch.Statuses[topic.Key()]; got != want {
			t.Fatalf("status of %s = %q, want %q", item, got, want)
		}
	}

	// A set-aside run whose record changes is read again, and set aside again
	// once it has nothing to say.
	changed := last
	changed.UpdatedAt = changed.UpdatedAt.Add(time.Minute)
	h.save(t, changed)
	idle.poll(t)
	if decoded := h.feed.runs.Decoded(); decoded != 1 {
		t.Fatalf("the pass decoded %d run records, want only the one changed", decoded)
	}
	if whole := h.feed.runs.Whole(); whole != 1 {
		t.Fatalf("the feed holds %d run records whole after a finished one changed, want only the one in flight", whole)
	}
}

// A finished run with something still to say, or still counted as waiting on
// the forge, is held whole until it has neither.
func TestAFinishedRunIsHeldWholeWhileItIsStillNeeded(t *testing.T) {
	t.Parallel()
	state := runstate.State{Status: runstate.StatusSucceeded}
	if finishedWith(state, Cursor{}) {
		t.Fatal("a finished run whose cursor is open was set aside")
	}
	if !finishedWith(state, Cursor{Closed: true}) {
		t.Fatal("a finished run with nothing left to say was not set aside")
	}
	if finishedWith(runstate.State{Status: runstate.StatusRunning}, Cursor{Closed: true}) {
		t.Fatal("a run in flight was set aside")
	}
	awaiting := state
	awaiting.Integration = &runstate.Integration{}
	awaiting.PullRequest = &runstate.PullRequest{Number: 7}
	if !awaiting.AwaitingForge() {
		t.Fatal("the run built to wait on the forge does not")
	}
	if finishedWith(awaiting, Cursor{Closed: true}) {
		t.Fatal("a run waiting on the forge was set aside")
	}
}

// A stoppage set aside once it had said everything is read back from its
// record when triage later escalates it to the operator, so the finding is said
// exactly as it was when every record was held, and an earlier stoppage of the
// same item held whole does not stand in for it.
func TestASetAsideStoppageEscalatedLaterIsSaidToTheOperator(t *testing.T) {
	t.Parallel()
	h := newTestHarness(t, time.Time{})
	idle := &idleFeed{harness: h}
	earlier := h.run(t, runstate.StatusFailed)
	earlier.Blocker = "the checks failed"
	earlier.StartedAt = moment.Add(-time.Hour)
	h.record(t, earlier)
	stopped := h.run(t, runstate.StatusFailed)
	stopped.Blocker = "Yoyodyne stopped this item: main on origin does not contain the local main, and only a person can say which history is right."
	h.record(t, stopped)
	idle.cursors = h.start()
	for range 3 {
		idle.poll(t)
	}
	if _, aside := h.feed.finished[stopped.RunID]; !aside {
		t.Fatalf("the stopped run was not set aside once it had said everything; set aside: %v", h.feed.runs.Aside())
	}
	// The earlier stoppage's cursor is reopened, so it is held whole: the
	// escalation must still be read from the later one, set aside.
	idle.cursors.Streams[runStream(earlier.RunID)] = Cursor{Reported: &earlier}

	decision := runstate.TriageDecision{
		Decision: runstate.TriageDecisionEscalate, RunID: stopped.RunID,
		Reason:    "the target branch diverged from the forge; only the operator can say which history is right",
		DecidedBy: "development-manager", Conversation: "chat-0123456789abcdef0123456789abcdef",
		Turn: 7, DecidedAt: moment.Add(time.Hour), OperatorReason: ownership.OperatorRepositorySetting,
	}
	if _, err := h.runs.Triage().RecordDecision(context.Background(), stopped.WorkItemID, decision, decision.DecidedAt); err != nil {
		t.Fatalf("RecordDecision() error = %v", err)
	}
	_, said := idle.poll(t)
	var findings []Delivery
	for _, delivery := range said {
		if delivery.Stream == operatorActionStream {
			findings = append(findings, delivery)
		}
	}
	if len(findings) != 1 || findings[0].Notification.Event.Refs.RunID != stopped.RunID {
		t.Fatalf("findings = %#v, want the escalation of the set-aside run said once", findings)
	}
	if _, read := h.feed.escalated[stopped.RunID]; !read {
		t.Fatal("the escalated run was not kept as read back")
	}
	if _, said = idle.poll(t); len(said) != 0 {
		t.Fatalf("the pass after said %v, want nothing", said)
	}
}
