package runstate

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// A conversation a role is still in is priced by reading on from where the
// last report stopped, and the answer is the one a read from the start gives:
// the same rows, the same running totals priced as differences, and a last
// line still being written read for this answer and not kept.
func TestStreamStoreReadsOnFromWhereTheLastReportStopped(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	_, conversations, _ := streamStores(t, root)
	store := newStreamStore(t, root)
	current := testConversation(t)
	if err := conversations.Save(current); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	id := current.ConversationID
	today := time.Date(2026, 8, 23, 12, 0, 0, 0, time.Local)
	padConversationLog(t, conversations, id, today.AddDate(0, 0, -3))
	appendConversationEvent(t, conversations, id, 100, execution.EventRunCompleted, today.AddDate(0, 0, -2), invocationPayload(1.5, 10, 20, 30, 40))

	query := SpendQuery{Days: 30, Since: today.Add(-24 * time.Hour), Now: today}
	first := spendFromStart(t, store, query)
	if got := mustSpend(t, store, query); !reflect.DeepEqual(got, first) {
		t.Fatalf("first report = %+v, want %+v", got, first)
	}
	kept := readProgress(t, store, id)
	if size := logSize(t, conversationLogPath(t, conversations, id)); kept.Bytes != size || len(kept.Invocations) != 1 {
		t.Fatalf("kept progress reached byte %d with %d call(s), want the whole %d-byte log and its one call", kept.Bytes, len(kept.Invocations), size)
	}

	// The session's running total rose to $4.00, so the call read on from the
	// kept progress cost $2.50, exactly as a read from the start prices it.
	appendConversationEvent(t, conversations, id, 101, execution.EventRunCompleted, today, invocationPayload(4.0, 1, 2, 3, 4))
	want := spendFromStart(t, store, query)
	restoreProgress(t, store, id, kept)
	if got := mustSpend(t, store, query); !reflect.DeepEqual(got, want) {
		t.Fatalf("report read on from kept progress = %+v, want %+v", got, want)
	}
	if total := want.Totals().CostUSD; total != 4.0 {
		t.Fatalf("total = %v, want $1.50 and $2.50", total)
	}
	// What was kept is what the next report reads, rather than the log read
	// again: a kept call marked at another price comes back at that price.
	marked := kept
	marked.Invocations = []Invocation{kept.Invocations[0]}
	marked.Invocations[0].CostUSD = 100
	restoreProgress(t, store, id, marked)
	if total := mustSpend(t, store, query).Totals().CostUSD; total != 102.5 {
		t.Fatalf("total read on from marked progress = %v, want the marked $100 and the new $2.50", total)
	}
	restoreProgress(t, store, id, kept)

	// A line with no newline yet is in this answer and out of what is kept.
	path := conversationLogPath(t, conversations, id)
	before := logSize(t, path)
	line := newStreamEvent(t, id, 102, execution.EventRunCompleted, today, invocationPayload(4.25, 1, 1, 1, 1))
	encoded, err := encodeEvent(line)
	if err != nil {
		t.Fatalf("encodeEvent() error = %v", err)
	}
	appendRaw(t, path, strings.TrimSuffix(string(encoded), "\n"))
	partial := mustSpend(t, store, query)
	if total := partial.Totals().CostUSD; total != 4.25 {
		t.Fatalf("total with a last line still being written = %v, want it counted", total)
	}
	if kept := readProgress(t, store, id); kept.Bytes != before || len(kept.Invocations) != 2 {
		t.Fatalf("kept progress reached byte %d with %d call(s), want byte %d, before the unfinished line", kept.Bytes, len(kept.Invocations), before)
	}
}

// Kept progress is taken up only where the log still begins with what it was
// made from: a log replaced by another of at least the same length is read
// from its start, so what the old one held is never priced as the new one's.
func TestStreamStoreReadsAReplacedLogFromItsStart(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	_, conversations, _ := streamStores(t, root)
	store := newStreamStore(t, root)
	current := testConversation(t)
	if err := conversations.Save(current); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	id := current.ConversationID
	today := time.Date(2026, 8, 23, 12, 0, 0, 0, time.Local)
	padConversationLog(t, conversations, id, today.AddDate(0, 0, -3))
	appendConversationEvent(t, conversations, id, 100, execution.EventRunCompleted, today, invocationPayload(1.5, 10, 20, 30, 40))
	query := SpendQuery{Now: today}
	mustSpend(t, store, query)
	kept := readProgress(t, store, id)

	path := conversationLogPath(t, conversations, id)
	if err := os.Remove(path); err != nil {
		t.Fatalf("Remove() error = %v", err)
	}
	padConversationLog(t, conversations, id, today.AddDate(0, 0, -1))
	appendConversationEvent(t, conversations, id, 100, execution.EventRunCompleted, today, invocationPayload(9, 10, 20, 30, 40))
	want := spendFromStart(t, store, query)
	restoreProgress(t, store, id, kept)
	got := mustSpend(t, store, query)
	if !reflect.DeepEqual(got, want) || got.Totals().CostUSD != 9 {
		t.Fatalf("report over a replaced log = %+v, want %+v", got, want)
	}
}

// padConversationLog writes enough events into the conversation's log that its
// progress is kept (streamProgressFrom).
func padConversationLog(t *testing.T, store *ConversationStore, id string, at time.Time) {
	t.Helper()
	padding := strings.Repeat("x", 64<<10)
	for sequence := uint64(1); sequence <= uint64(streamProgressFrom/(64<<10))+1; sequence++ {
		appendConversationEvent(t, store, id, sequence, execution.EventRunStarted, at, map[string]any{"session_id": "session-stream", "padding": padding})
	}
}

func mustSpend(t *testing.T, store *StreamStore, query SpendQuery) SpendReport {
	t.Helper()
	report, err := store.Spend(query)
	if err != nil {
		t.Fatalf("Spend() error = %v", err)
	}
	return report
}

// spendFromStart is the report with no progress kept, which reads every log
// from its start.
func spendFromStart(t *testing.T, store *StreamStore, query SpendQuery) SpendReport {
	t.Helper()
	if err := os.RemoveAll(store.streamSpendRoot()); err != nil {
		t.Fatalf("RemoveAll() error = %v", err)
	}
	return mustSpend(t, store, query)
}

func readProgress(t *testing.T, store *StreamStore, id string) streamProgress {
	t.Helper()
	var kept streamProgress
	if err := readBoundedJSON(store.progressPath(StreamConversation, id), &kept); err != nil {
		t.Fatalf("read kept progress: %v", err)
	}
	return kept
}

// restoreProgress puts back the progress an earlier report kept, and nothing
// else, so the next report has only it to read on from.
func restoreProgress(t *testing.T, store *StreamStore, id string, kept streamProgress) {
	t.Helper()
	if err := os.RemoveAll(store.streamSpendRoot()); err != nil {
		t.Fatalf("RemoveAll() error = %v", err)
	}
	path := store.progressPath(StreamConversation, id)
	if err := replaceIndexFile(filepath.Dir(path), path, "progress", kept, maxEncodedStreamSpendBytes, false); err != nil {
		t.Fatalf("write kept progress: %v", err)
	}
}

func conversationLogPath(t *testing.T, store *ConversationStore, id string) string {
	t.Helper()
	path, err := store.eventPathForConversation(id)
	if err != nil {
		t.Fatalf("eventPathForConversation() error = %v", err)
	}
	return path
}

func logSize(t *testing.T, path string) int64 {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat() error = %v", err)
	}
	return info.Size()
}

// A log holding a line that may say what a call cost and cannot be read is
// still read on from where the last report stopped, and still said to be a
// floor, with the same count and reason a read from the start gives.
func TestStreamStoreReadsOnFromAnIncompleteLog(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	_, conversations, _ := streamStores(t, root)
	store := newStreamStore(t, root)
	current := testConversation(t)
	if err := conversations.Save(current); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	id := current.ConversationID
	today := time.Date(2026, 8, 23, 12, 0, 0, 0, time.Local)
	padConversationLog(t, conversations, id, today.AddDate(0, 0, -3))
	appendRaw(t, conversationLogPath(t, conversations, id), `{"type":"`+string(execution.EventRunCompleted)+`","payload":{"total_cost_usd":"not a figure"}}`+"\n")
	appendConversationEvent(t, conversations, id, 100, execution.EventRunCompleted, today, invocationPayload(1.5, 10, 20, 30, 40))
	query := SpendQuery{Now: today}
	first := mustSpend(t, store, query)
	if len(first.IncompleteStreams) != 1 {
		t.Fatalf("report = %+v, want the conversation named incomplete", first)
	}
	kept := readProgress(t, store, id)
	if kept.Unreadable != 1 || kept.Problem == "" {
		t.Fatalf("kept progress counts %d unreadable line(s) for %q, want the one", kept.Unreadable, kept.Problem)
	}

	appendConversationEvent(t, conversations, id, 101, execution.EventRunCompleted, today, invocationPayload(4.0, 1, 2, 3, 4))
	want := spendFromStart(t, store, query)
	restoreProgress(t, store, id, kept)
	if got := mustSpend(t, store, query); !reflect.DeepEqual(got, want) {
		t.Fatalf("report read on from an incomplete log's progress = %+v, want %+v", got, want)
	}
}

// A finished stream whose log holds a line that may say what a call cost and
// cannot be read is kept with how many such lines there are, so the next
// report reads what was kept and still names it as a floor, in the same words.
func TestStreamStoreKeepsAFinishedIncompleteStream(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	_, conversations, _ := streamStores(t, root)
	store := newStreamStore(t, root)
	id := mustConversationID(t)
	today := time.Date(2026, 8, 23, 12, 0, 0, 0, time.Local)
	appendConversationEvent(t, conversations, id, 1, execution.EventRunCompleted, today, invocationPayload(1.5, 10, 20, 30, 40))
	appendRaw(t, conversationLogPath(t, conversations, id), `{"type":"`+string(execution.EventRunCompleted)+`","payload":{"total_cost_usd":"not a figure"}}`+"\n")
	query := SpendQuery{Now: today}
	first := mustSpend(t, store, query)
	header, kept := store.keptSpend().Streams[keptStreamKey(StreamConversation, id)]
	if !kept || header.Unreadable != 1 || len(first.IncompleteStreams) != 1 {
		t.Fatalf("kept %v with %d unreadable line(s), report %+v; want the ended conversation kept as missing one line", kept, header.Unreadable, first)
	}
	if got := mustSpend(t, store, query); !reflect.DeepEqual(got, first) {
		t.Fatalf("report from what was kept = %+v, want %+v", got, first)
	}
	if outside := mustSpend(t, store, SpendQuery{Days: 1, Now: today.AddDate(0, 0, 10)}); len(outside.IncompleteStreams) != 1 || outside.IncompleteReason != first.IncompleteReason {
		t.Fatalf("report over a window the stream spent nothing in = %+v, want it still named incomplete as %q", outside, first.IncompleteReason)
	}
}

// With nothing kept yet, as on the first reading after a new build, a report
// waits while another process holds the building of what is kept, so the logs
// are read whole once between them, and then answers as it would have.
func TestAReportWithNothingKeptWaitsForTheOneBuildingIt(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	_, conversations, _ := streamStores(t, root)
	store := newStreamStore(t, root)
	current := testConversation(t)
	if err := conversations.Save(current); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	today := time.Date(2026, 8, 23, 12, 0, 0, 0, time.Local)
	appendConversationEvent(t, conversations, current.ConversationID, 100, execution.EventRunCompleted, today.AddDate(0, 0, -2), invocationPayload(1.5, 10, 20, 30, 40))
	query := SpendQuery{Days: 30, Since: today.Add(-24 * time.Hour), Now: today}
	want := spendFromStart(t, store, query)

	unlock, err := lockBuilding(store.keptSpendPath(), "the spend index")
	if err != nil {
		t.Fatalf("lockBuilding() error = %v", err)
	}
	answered := make(chan SpendReport, 1)
	go func() {
		got, err := store.Spend(query)
		if err != nil {
			t.Errorf("Spend() error = %v", err)
		}
		answered <- got
	}()
	select {
	case <-answered:
		t.Fatal("a report with nothing kept went ahead while another process was building it")
	case <-time.After(200 * time.Millisecond):
	}
	unlock()
	if got := <-answered; !reflect.DeepEqual(got, want) {
		t.Fatalf("Spend() = %+v, want %+v", got, want)
	}
}
