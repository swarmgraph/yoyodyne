package doccheck

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/budget"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
)

// limitWriter is the upkeep conversation with a usage limit that closes after
// a number of turns and stays closed until a test opens it again; fail, where
// set, fails every turn for another reason instead.
type limitWriter struct {
	mu        sync.Mutex
	free      int
	served    int
	closeFrom int
	open      bool
	resetsAt  time.Time
	fail      error
	asked     []string
}

func (w *limitWriter) Room() (int, map[string]bool, error) { return w.free, map[string]bool{}, nil }

func (w *limitWriter) Write(_ context.Context, permit budget.Permission, request WriteRequest) (Written, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !permit.Granted() {
		return Written{}, errors.New("not permitted")
	}
	w.asked = append(w.asked, request.Document.ID)
	if w.fail != nil {
		return Written{Model: "sonnet", CostKnown: true}, w.fail
	}
	if !w.open && w.served >= w.closeFrom {
		return Written{Model: "sonnet", CostKnown: true}, errors.Join(
			errors.New("Architect backend failed: You've hit your weekly limit"),
			&UsageLimitClosed{Kind: "seven_day", ResetsAt: w.resetsAt})
	}
	w.served++
	return Written{WriteID: "document-" + request.Document.ID, ConversationID: "chat-upkeep", Model: "sonnet", CostUSD: 0.2, CostKnown: true}, nil
}

// untrueAtHead records every document as already found untrue at head, so
// each goes straight to a writing turn.
func untrueAtHead(t *testing.T, record *Record, head string, documents []doccoverage.Document) {
	t.Helper()
	for _, document := range documents {
		if err := record.Append(Check{ID: "document-check-" + document.ID, DocumentID: document.ID, Path: document.Path, Commit: head, At: at.Add(-time.Hour), Answer: doccoverage.AnswerUntrue, Reason: "changed"}); err != nil {
			t.Fatal(err)
		}
	}
}

// A pass whose every turn meets a closed usage limit stops at the first
// refusal: it counts no revision written and no document settled, records
// nothing for the refused turn, so each document stands as before, and counts
// none of the day's turns as taken.
func TestAPassWhoseTurnsMeetAClosedLimitStopsAndCountsNothing(t *testing.T) {
	t.Parallel()

	repo, head, documents := manyBehind(t, 5)
	pass := upkeepPass(t, repo, &asker{reply: `{"answer": "still true", "why": "fine"}`}, documents, Budget{Unlimited: true})
	write := &limitWriter{free: 8, resetsAt: at.Add(3 * time.Hour)}
	pass.Writer = write
	untrueAtHead(t, pass.Record, head, documents)

	result, err := pass.Run(context.Background())
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(write.asked) != 1 {
		t.Fatalf("the writer was asked %d time(s); want the pass to stop at the first refusal", len(write.asked))
	}
	if result.LimitClosed == nil || !result.LimitClosed.ResetsAt.Equal(at.Add(3*time.Hour)) {
		t.Fatalf("LimitClosed = %+v; want the refusal with its reset time", result.LimitClosed)
	}
	if len(result.Written) != 0 || result.Revisions() != 0 || len(result.Settled) != 0 || len(result.Failed) != 0 {
		t.Fatalf("result = %+v; want nothing written, settled or failed", result)
	}
	if result.Waiting != 5 || result.Taken != (PassTaken{}) || result.TurnsBounded {
		t.Fatalf("waiting %d, taken %+v, bounded %v; want all five due and no turn counted", result.Waiting, result.Taken, result.TurnsBounded)
	}
	checks, err := pass.Record.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(checks) != len(documents) {
		t.Fatalf("the record holds %d line(s); want only the %d from before the pass", len(checks), len(documents))
	}
	if words := result.LimitClosed.Error(); !strings.Contains(words, "seven_day usage limit is closed until") {
		t.Fatalf("the refusal reads %q; want the limit and when it lifts", words)
	}
}

// A check refused for a closed limit stops the pass the same way, and is not
// recorded, so the document is not read as settled at head.
func TestACheckRefusedForAClosedLimitIsNotRecordedAsSettled(t *testing.T) {
	t.Parallel()

	repo, _, documents := manyBehind(t, 3)
	ask := &asker{err: errors.Join(errors.New("weekly limit"), &UsageLimitClosed{Kind: "seven_day"})}
	pass := upkeepPass(t, repo, ask, documents, Budget{Unlimited: true})
	result, err := pass.Run(context.Background())
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(ask.asked) != 1 || result.LimitClosed == nil || len(result.Settled) != 0 || result.Waiting != 3 || result.Taken.Checks != 0 {
		t.Fatalf("asked %d, result %+v; want one refused check, nothing settled, all three due", len(ask.asked), result)
	}
	if checks, err := pass.Record.List(); err != nil || len(checks) != 0 {
		t.Fatalf("the record holds %+v, %v; want nothing", checks, err)
	}
}

// A writing turn that fails for any other reason is recorded with why and
// counted as failed, never as a revision written, and it counts as a turn.
func TestAFailedWritingTurnIsCountedAsFailed(t *testing.T) {
	t.Parallel()

	repo, head, documents := manyBehind(t, 3)
	pass := upkeepPass(t, repo, &asker{}, documents, Budget{Unlimited: true})
	write := &limitWriter{free: 8, fail: errors.New("the session ended in an error")}
	pass.Writer = write
	untrueAtHead(t, pass.Record, head, documents)

	result, err := pass.Run(context.Background())
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(result.Written) != 0 || result.Revisions() != 0 || len(result.Failed) != 3 || result.Taken.Turns != 3 || result.LimitClosed != nil {
		t.Fatalf("result = %+v; want three failed turns and nothing written", result)
	}
	for _, failed := range result.Failed {
		if !strings.HasPrefix(failed.Reason, writingFailed) || !strings.Contains(failed.Reason, "the session ended in an error") {
			t.Fatalf("a failed turn reads %q; want why in plain words", failed.Reason)
		}
	}
	if words := failedWords(result.Failed); words != "; 3 writing turns wrote nothing because the turn failed" {
		t.Fatalf("failedWords() = %q", words)
	}
}

// A pass run again the same day starts from what the day had taken.
func TestAPassRunAgainCountsWhatTheDayHadTaken(t *testing.T) {
	t.Parallel()

	repo, head, documents := manyBehind(t, 3)
	pass := upkeepPass(t, repo, &asker{}, documents, Budget{Unlimited: true})
	write := &limitWriter{free: 8, open: true}
	pass.Writer = write
	pass.Taken = PassTaken{Turns: MaxDocumentsPerPass - 1}
	untrueAtHead(t, pass.Record, head, documents)

	result, err := pass.Run(context.Background())
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.Revisions() != 1 || !result.TurnsBounded || result.Taken.Turns != MaxDocumentsPerPass || result.Waiting != 2 {
		t.Fatalf("result = %+v; want one turn, the rest of the day's bound", result)
	}
}

// waitIdle waits for the pass the watch started to end.
func waitIdle(t *testing.T, watch *PassWatch) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		watch.mu.Lock()
		running := watch.running
		watch.mu.Unlock()
		if !running {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("the pass did not end within ten seconds")
}

// A pass stopped by a closed limit is run again once the limit lifts, not a
// day later, with the turns the day had left, and writes the documents the
// limit kept it from; the day's next pass keeps its own time.
func TestAPassStoppedByAClosedLimitResumesOnceItLifts(t *testing.T) {
	t.Parallel()

	repo, head, documents := manyBehind(t, 5)
	record, err := NewRecord(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	untrueAtHead(t, record, head, documents)
	write := &limitWriter{free: 8, closeFrom: 2, resetsAt: at.Add(3 * time.Hour)}
	var mu sync.Mutex
	var lines []string
	built := 0
	watch := &PassWatch{
		Record: record,
		Pass: func() (UpkeepPass, error) {
			built++
			pass := upkeepPass(t, repo, &asker{}, documents, Budget{Unlimited: true})
			pass.Record, pass.Writer = record, write
			return pass, nil
		},
		Log: func(format string, args ...any) {
			mu.Lock()
			defer mu.Unlock()
			lines = append(lines, fmt.Sprintf(format, args...))
		},
	}
	logged := func() string {
		mu.Lock()
		defer mu.Unlock()
		return strings.Join(lines, "\n")
	}

	watch.Look(context.Background(), at)
	waitIdle(t, watch)
	if built != 1 || write.served != 2 {
		t.Fatalf("built %d, served %d; want one pass that wrote two before the limit", built, write.served)
	}
	if said := logged(); !strings.Contains(said, "wrote 2 revision(s)") || !strings.Contains(said, "stopped taking turns, because its seven_day usage limit is closed until") ||
		!strings.Contains(said, "with the 40 check(s), 18 writing turn(s) and 20 reading(s) of what is built the day has left") || strings.Contains(said, "writing turns one pass may take") {
		t.Fatalf("the pass logged:\n%s", said)
	}

	watch.Look(context.Background(), at.Add(2*time.Hour))
	if built != 1 {
		t.Fatalf("the pass was built %d time(s) while the limit was closed", built)
	}
	write.mu.Lock()
	write.open = true
	write.mu.Unlock()
	watch.Look(context.Background(), at.Add(3*time.Hour))
	waitIdle(t, watch)
	if built != 2 || write.served != 5 {
		t.Fatalf("built %d, served %d; want the pass run again once the limit lifted, writing the other three", built, write.served)
	}
	watch.mu.Lock()
	retryAt := watch.retryAt
	watch.mu.Unlock()
	if !retryAt.IsZero() {
		t.Fatalf("the watch still waits for a limit until %s", retryAt)
	}

	watch.Look(context.Background(), at.Add(23*time.Hour))
	if built != 2 {
		t.Fatalf("the pass was built %d time(s) within the day it resumed in", built)
	}
	watch.Look(context.Background(), at.Add(24*time.Hour))
	waitIdle(t, watch)
	if built != 3 {
		t.Fatalf("the pass was built %d time(s) a day after the day's first; want the next day's pass", built)
	}
}
