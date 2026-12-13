package slack

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/notify"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/sweep"
)

// countedSessions is the watch log as the status picture reads it, counting
// every reading. Building the whole picture reads it, and nothing an idle pass
// does should, so a count that rises on an idle pass is the pass building the
// whole status picture again.
type countedSessions struct{ reads atomic.Int32 }

func (c *countedSessions) List() ([]runstate.WatchTransition, error) {
	c.reads.Add(1)
	return nil, nil
}

// idleFeed is a product with history — finished runs, a run in flight, a
// conversation that admitted work, and a pass that recommended something —
// polled until it has said everything it has to say.
type idleFeed struct {
	harness      *testHarness
	sessions     *countedSessions
	conversation runstate.Conversation
	cursors      Cursors
	logged       []string
	mu           sync.Mutex
}

func newIdleFeed(t *testing.T) *idleFeed {
	t.Helper()
	idle := &idleFeed{harness: newTestHarness(t, time.Time{}), sessions: &countedSessions{}}
	h := idle.harness
	for index := range 5 {
		state := h.run(t, runstate.StatusSucceeded)
		state.WorkItemID = fmt.Sprintf("yoyodyne-ifd.68.%d", index)
		h.record(t, state)
	}
	h.record(t, h.run(t, runstate.StatusRunning))
	idle.conversation = h.converse(t, domain.RoleProductManager)
	h.chatted(t, idle.conversation, 1, execution.EventAgentMessage, map[string]any{"text": "what was said in the turn"})
	idle.admit(t, 2, "yoyodyne-ifd.114")
	if err := h.runs.Sweeps().Append(runstate.Sweep{
		Task: "product-manager-amendments", Role: domain.RoleProductManager,
		StartedAt: moment, EndedAt: moment.Add(time.Minute), Turns: 1,
		Result: &sweep.Result{Status: sweep.StatusComplete, Summary: "argued nothing waiting"},
	}); err != nil {
		t.Fatalf("Append() error = %v", err)
	}
	h.feed.Standing = &readmodel.Sources{Passes: h.runs.Sweeps(), Sessions: idle.sessions}
	h.feed.Log = func(format string, args ...any) {
		idle.mu.Lock()
		defer idle.mu.Unlock()
		idle.logged = append(idle.logged, fmt.Sprintf(format, args...))
	}
	idle.cursors = h.start()
	// Two passes say everything there is and close what is settled.
	idle.poll(t)
	idle.poll(t)
	idle.sessions.reads.Store(0)
	return idle
}

func (idle *idleFeed) admit(t *testing.T, sequence uint64, item string) {
	t.Helper()
	idle.harness.chatted(t, idle.conversation, sequence, execution.EventTrackerActionApplied, map[string]any{
		"action_id": fmt.Sprintf("t%d.1", sequence),
		"turn":      sequence,
		"action": map[string]any{
			"action": "create", "title": "Work admitted " + item, "description": "the item's own words",
			"goal": "Work the harness runs on its own is visible while it runs", "reason": "it is needed",
		},
		"work_item_id": item,
		"summary":      "admitted " + item + " to the backlog",
	})
}

// poll makes one pass, moves the cursors on as the sink would once everything
// is posted, and returns what the pass said.
func (idle *idleFeed) poll(t *testing.T) (Batch, []Delivery) {
	t.Helper()
	batch, err := idle.harness.feed.Poll(context.Background(), idle.cursors)
	if err != nil {
		t.Fatalf("Poll() error = %v", err)
	}
	var said []Delivery
	for _, delivery := range batch.Deliveries {
		idle.cursors.Streams[delivery.Stream] = delivery.Cursor
		if delivery.Posts() {
			said = append(said, delivery)
		}
	}
	return batch, said
}

// An idle pass decodes no run record, reads no conversation log and no sweep
// log, and does not build the whole status picture. Each of those files is
// made unreadable after the passes that said everything, so a pass that read
// any of them again would say so; and the picture is the one reading of the
// watch log that counts itself.
func TestAnIdlePassReadsNoRecordAgainAndBuildsNoStatusPicture(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("a file nobody may read is still read by the superuser")
	}
	idle := newIdleFeed(t)
	h := idle.harness

	// The counted reading is one the whole picture makes, so the count below
	// would rise if an idle pass built it.
	readmodel.ReadStanding(context.Background(), *h.feed.Standing)
	if idle.sessions.reads.Load() == 0 {
		t.Fatal("the whole status picture did not read the counted watch log, so this test could not see it being built")
	}
	idle.sessions.reads.Store(0)

	var unreadable []string
	records, err := filepath.Glob(filepath.Join(h.runs.Root(), "run-*.json"))
	if err != nil || len(records) != 6 {
		t.Fatalf("run records = %v (%v), want the six recorded", records, err)
	}
	unreadable = append(unreadable, records...)
	unreadable = append(unreadable, filepath.Join(h.chats.Root(), idle.conversation.ConversationID+".events.jsonl"))
	unreadable = append(unreadable, h.runs.Sweeps().Path())
	for _, path := range unreadable {
		if err := os.Chmod(path, 0); err != nil {
			t.Fatalf("Chmod(%s) error = %v", path, err)
		}
		t.Cleanup(func() { _ = os.Chmod(path, 0o600) })
	}

	for range 3 {
		h.now = h.now.Add(15 * time.Second)
		batch, said := idle.poll(t)
		if len(said) != 0 {
			t.Fatalf("an idle pass said %v, want nothing", said)
		}
		if batch.Partial {
			t.Fatal("an idle pass read a run record again and could not read it")
		}
		if decoded := h.feed.runs.Decoded(); decoded != 0 {
			t.Fatalf("an idle pass decoded %d run records, want none", decoded)
		}
	}
	if reads := idle.sessions.reads.Load(); reads != 0 {
		t.Fatalf("idle passes built the whole status picture %d times, want none", reads)
	}
	idle.mu.Lock()
	defer idle.mu.Unlock()
	for _, line := range idle.logged {
		if strings.Contains(line, "could not be read") || strings.Contains(line, "permission denied") {
			t.Fatalf("an idle pass read a file it had already read: %s", line)
		}
	}
}

// What changes after a stretch of idle passes is said on the next pass, as it
// was when every pass read everything: a run record replaced, a new run, a
// conversation's log appended to, and a pass recommending a change.
func TestAPassAfterIdlePassesSaysWhatChanged(t *testing.T) {
	t.Parallel()
	idle := newIdleFeed(t)
	h := idle.harness
	for range 3 {
		if _, said := idle.poll(t); len(said) != 0 {
			t.Fatalf("an idle pass said %v, want nothing", said)
		}
	}

	added := h.run(t, runstate.StatusRunning)
	added.WorkItemID = "yoyodyne-ifd.200"
	h.record(t, added)
	idle.admit(t, 3, "yoyodyne-ifd.115")
	_, said := idle.poll(t)
	if decoded := h.feed.runs.Decoded(); decoded != 1 {
		t.Fatalf("the pass decoded %d run records, want only the new one", decoded)
	}
	var admitted, started bool
	for _, delivery := range said {
		switch {
		case delivery.Notification.Event.Kind == notify.KindItemAdmitted:
			admitted = true
		case delivery.Stream == runStream(added.RunID):
			started = true
		}
	}
	if !admitted || !started {
		t.Fatalf("said %v, want the new admission and the new run", said)
	}

	// The run finishing replaces its record, which is read again and said.
	finished := added
	completed := moment.Add(time.Hour)
	finished.Status, finished.Phase, finished.CompletedAt = runstate.StatusSucceeded, runstate.PhaseComplete, &completed
	h.save(t, finished)
	_, said = idle.poll(t)
	if decoded := h.feed.runs.Decoded(); decoded != 1 {
		t.Fatalf("the pass decoded %d run records, want only the one replaced", decoded)
	}
	var ended bool
	for _, delivery := range said {
		if delivery.Stream == runStream(added.RunID) {
			ended = true
		}
	}
	if !ended {
		t.Fatalf("said %v, want the run's ending", said)
	}
}

// A pass whose posts failed leaves the cursor behind the log's end, and the
// next pass reads the log again however unchanged it is, so nothing it had to
// say is lost.
func TestALogReadButNotPostedIsReadAgain(t *testing.T) {
	t.Parallel()
	h := newTestHarness(t, time.Time{})
	conversation := h.converse(t, domain.RoleProductManager)
	idle := &idleFeed{harness: h, conversation: conversation}
	idle.admit(t, 1, "yoyodyne-ifd.114")
	cursors := h.start()
	for attempt := range 2 {
		batch, err := h.feed.Poll(context.Background(), cursors)
		if err != nil {
			t.Fatalf("Poll() error = %v", err)
		}
		var admitted bool
		for _, delivery := range batch.Deliveries {
			admitted = admitted || delivery.Notification.Event.Kind == notify.KindItemAdmitted
		}
		if !admitted {
			t.Fatalf("pass %d did not say the admission its cursor has not passed", attempt+1)
		}
	}
}
