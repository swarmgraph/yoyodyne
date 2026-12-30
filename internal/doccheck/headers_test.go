package doccheck

import (
	"context"
	"io/fs"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// lander stands in for the pipeline: it records each landing it is asked for
// and answers with the run's ending the test sets.
type lander struct {
	asked  []runstate.HeaderLanding
	ending runstate.State
	wait   bool
	runs   map[string]runstate.State
	// calls is each landing worked out and each run retired, in order.
	calls []string
	// notMade is why the project's settings mean no landing is made.
	notMade string
	// now is when each run asked for starts and, where it ended, ended.
	now time.Time
	// mu guards all of it where a watch reaches it beside the test.
	mu sync.Mutex
}

func (l *lander) HeaderLandingNotMade() string { return l.notMade }

func (l *lander) LandDocumentHeaders(_ context.Context, landing runstate.HeaderLanding) (runstate.State, bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.asked = append(l.asked, landing)
	l.calls = append(l.calls, "land "+landing.RunID())
	if l.wait {
		return runstate.State{}, false, nil
	}
	state := l.ending
	state.RunID, state.Headers = landing.RunID(), &landing
	state.StartedAt, state.UpdatedAt = l.now, l.now
	if l.runs == nil {
		l.runs = map[string]runstate.State{}
	}
	l.runs[state.RunID] = state
	return state, true, nil
}

func (l *lander) HeaderRun(_ context.Context, runID string) (runstate.State, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	state, found := l.runs[runID]
	if !found {
		return runstate.State{}, fs.ErrNotExist
	}
	return state, nil
}

// RetireHeaderLanding ends the run and records the retirement on it, as the
// development manager's retirement does.
func (l *lander) RetireHeaderLanding(_ context.Context, runID string, week time.Time) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls = append(l.calls, "retire "+runID)
	state := l.runs[runID]
	state.Status = runstate.StatusCancelled
	state.DocumentDecision = &runstate.DocumentDecision{Decision: runstate.DocumentDecisionRetire, DecidedAt: week,
		DecidedBy: "the harness", Reason: "a weekly header landing's run is never run again"}
	l.runs[runID] = state
	return "retired " + runID, nil
}

// headerFixture is a repository where the document queue's header says it was
// checked at the first commit and the record found it still true at the
// second, beside one found untrue and one whose header records no check.
func headerFixture(t *testing.T) (repository, []doccoverage.Document, string, string, *Record) {
	t.Helper()
	repo := newRepository(t)
	first := repo.commit(map[string]string{"internal/queue/order.go": "one\n", "internal/slots/slots.go": "one\n",
		"docs/designs/queue.md": "# The queue\n", "docs/designs/slots.md": "# Slots\n", "docs/designs/never.md": "# Never\n"})
	second := repo.commit(map[string]string{"internal/queue/order.go": "two\n", "internal/slots/slots.go": "two\n"})
	documents := []doccoverage.Document{
		{ID: "queue", Title: "The queue", Path: "docs/designs/queue.md", Covers: []string{"internal/queue"}, CheckedAt: first},
		{ID: "slots", Title: "Slots", Path: "docs/designs/slots.md", Covers: []string{"internal/slots"}, CheckedAt: first},
		{ID: "never", Title: "Never", Path: "docs/designs/never.md", Covers: []string{"internal/queue"}},
	}
	record, err := NewRecord(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	for _, check := range []Check{
		{DocumentID: "queue", Path: "docs/designs/queue.md", Commit: second, At: at.Add(-time.Hour), Answer: doccoverage.AnswerStillTrue, Reason: "only a name changed"},
		{DocumentID: "slots", Path: "docs/designs/slots.md", Commit: second, At: at.Add(-time.Hour), Answer: doccoverage.AnswerUntrue, Reason: "slots are counted differently"},
		{DocumentID: "never", Path: "docs/designs/never.md", Commit: second, At: at.Add(-time.Hour), Answer: doccoverage.AnswerStillTrue, Reason: "fine"},
	} {
		if err := record.Append(check); err != nil {
			t.Fatal(err)
		}
	}
	return repo, documents, first, second, record
}

func headerPass(t *testing.T, repo repository, documents []doccoverage.Document, record *Record, week time.Time, land *lander, now time.Time) UpkeepPass {
	t.Helper()
	pass := upkeepPass(t, repo, &asker{reply: `{"answer": "still true", "why": "fine"}`}, documents, Budget{WeekStart: week, NextWeek: week.AddDate(0, 0, 7), Unlimited: true})
	pass.Record, pass.Headers = record, land
	pass.Now = func() time.Time { return now }
	return pass
}

// The first pass of the week lands one change moving checked_at only in the
// header of the document the record found still true at a later commit; a
// document found untrue, and one whose header records no check, are left. Once
// it lands, the record names each file and the commit it moved to, and a
// later pass that week makes no second landing.
func TestTheFirstPassOfTheWeekLandsTheHeaderMovesAndRecordsThem(t *testing.T) {
	t.Parallel()

	repo, documents, first, second, record := headerFixture(t)
	monday := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	land := &lander{ending: runstate.State{Status: runstate.StatusSucceeded, Integration: &runstate.Integration{TargetBranch: "main"}}}

	result, err := headerPass(t, repo, documents, record, monday, land, at).Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(land.asked) != 1 {
		t.Fatalf("landings asked for = %d, want 1", len(land.asked))
	}
	want := []runstate.HeaderMove{{DocumentID: "queue", Path: "docs/designs/queue.md", From: first, To: second}}
	if got := land.asked[0].Moves; !reflect.DeepEqual(got, want) {
		t.Fatalf("moves = %+v, want %+v", got, want)
	}
	if !result.Headers.Started || len(result.Headers.Settled) != 1 || result.Headers.Settled[0].Outcome != HeaderLanded {
		t.Fatalf("headers = %+v, want a landing started and landed", result.Headers)
	}
	lines, err := record.Headers()
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 || lines[0].Outcome != HeaderStarted || lines[1].Outcome != HeaderLanded ||
		len(lines[1].Moves) != 1 || lines[1].Moves[0].Path != "docs/designs/queue.md" || lines[1].Moves[0].To != second || lines[1].RunID != land.asked[0].RunID() {
		t.Fatalf("record = %+v, want the landing started and landed, naming the file and the commit it moved to", lines)
	}
	// The record's checks are untouched by the lines about the landing.
	if checks, err := record.List(); err != nil || len(checks) != 3 {
		t.Fatalf("checks = %d, %v", len(checks), err)
	}

	if _, err := headerPass(t, repo, documents, record, monday, land, at.Add(24*time.Hour)).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(land.asked) != 1 {
		t.Fatalf("landings asked for = %d after a second pass the same week, want 1", len(land.asked))
	}
}

// A landing its review refused is recorded as handed back, with nothing moved,
// and is not made again that week; the next week's first pass makes a fresh
// landing of the same moves. A landing
// that waits for a free document landing records nothing, so the next pass of
// the same week tries again.
func TestALandingItsReviewRefusedIsTriedAgainTheNextWeek(t *testing.T) {
	t.Parallel()

	repo, documents, _, second, record := headerFixture(t)
	monday := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)

	waiting := &lander{wait: true}
	if _, err := headerPass(t, repo, documents, record, monday, waiting, at).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if lines, _ := record.Headers(); len(waiting.asked) != 1 || len(lines) != 0 {
		t.Fatalf("a landing that waits recorded %+v", lines)
	}

	land := &lander{ending: runstate.State{Status: runstate.StatusFailed, StopClass: runstate.StopReview, Failure: "the independent reviewer refused the weekly header landing: a body line changed"}}
	if _, err := headerPass(t, repo, documents, record, monday, land, at.Add(time.Hour)).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	lines, err := record.Headers()
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 || lines[1].Outcome != HeaderHandedBack || len(lines[1].Moves) != 0 || lines[1].Reason == "" {
		t.Fatalf("record = %+v, want the landing started and handed back with nothing moved", lines)
	}

	// The same week makes no other landing.
	if _, err := headerPass(t, repo, documents, record, monday, land, at.Add(2*time.Hour)).Run(context.Background()); err != nil || len(land.asked) != 1 {
		t.Fatalf("landings asked for = %d, %v, want 1 within the week", len(land.asked), err)
	}

	land.ending = runstate.State{Status: runstate.StatusSucceeded, Integration: &runstate.Integration{TargetBranch: "main"}}
	nextMonday := monday.AddDate(0, 0, 7)
	if _, err := headerPass(t, repo, documents, record, nextMonday, land, at.AddDate(0, 0, 7)).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(land.asked) != 2 || land.asked[1].RunID() == land.asked[0].RunID() || len(land.asked[1].Moves) != 1 || land.asked[1].Moves[0].To != second {
		t.Fatalf("landings = %+v, want next week's fresh landing of the same move", land.asked)
	}
}

// A landing still waiting in a merge queue is not settled; a later pass
// records it once its run has landed.
func TestALandingInTheMergeQueueIsRecordedOnceItLands(t *testing.T) {
	t.Parallel()

	repo, documents, _, second, record := headerFixture(t)
	monday := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	land := &lander{ending: runstate.State{Status: runstate.StatusSucceeded, PullRequest: &runstate.PullRequest{Number: 7, MergeQueued: true}}}
	if _, err := headerPass(t, repo, documents, record, monday, land, at).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if lines, _ := record.Headers(); len(lines) != 1 || lines[0].Outcome != HeaderStarted {
		t.Fatalf("record = %+v, want only the start while the queue holds it", lines)
	}
	runID := land.asked[0].RunID()
	landed := land.runs[runID]
	landed.PullRequest, landed.Integration = nil, &runstate.Integration{TargetBranch: "main"}
	land.runs[runID] = landed
	if _, err := headerPass(t, repo, documents, record, monday, land, at.Add(24*time.Hour)).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	lines, _ := record.Headers()
	if len(lines) != 2 || lines[1].Outcome != HeaderLanded || lines[1].Moves[0].To != second || len(land.asked) != 1 {
		t.Fatalf("record = %+v, asked %d", lines, len(land.asked))
	}
}

// A landing's run left in flight, such as by a restart, is continued by a
// later pass rather than left holding a document landing, and its ending is
// recorded once it ends.
func TestALandingLeftInFlightIsContinuedByALaterPass(t *testing.T) {
	t.Parallel()

	repo, documents, _, second, record := headerFixture(t)
	monday := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	land := &lander{ending: runstate.State{Status: runstate.StatusRunning}}
	if _, err := headerPass(t, repo, documents, record, monday, land, at).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	land.ending = runstate.State{Status: runstate.StatusSucceeded, Integration: &runstate.Integration{TargetBranch: "main"}}
	if _, err := headerPass(t, repo, documents, record, monday, land, at.Add(24*time.Hour)).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	lines, _ := record.Headers()
	if len(land.asked) != 2 || land.asked[1].RunID() != land.asked[0].RunID() || len(lines) != 2 || lines[1].Outcome != HeaderLanded || lines[1].Moves[0].To != second {
		t.Fatalf("asked %d, record %+v: want the same run continued and its landing recorded", len(land.asked), lines)
	}
}

// While epic mode is on, the weekly landing moves the header of every document
// checked, inside an open epic or outside them: a moved header records a check
// and changes nothing a document says.
func TestInEpicModeTheWeeklyLandingMovesTheHeadersOfDocumentsOutsideTheEpicsToo(t *testing.T) {
	t.Parallel()

	repo, documents, _, second, record := headerFixture(t)
	if err := record.Append(Check{DocumentID: "slots", Path: "docs/designs/slots.md", Commit: second, At: at.Add(-time.Minute), Answer: doccoverage.AnswerStillTrue, Reason: "fixed"}); err != nil {
		t.Fatal(err)
	}
	monday := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	land := &lander{ending: runstate.State{Status: runstate.StatusSucceeded, Integration: &runstate.Integration{TargetBranch: "main"}}}
	pass := headerPass(t, repo, documents, record, monday, land, at)
	pass.MayStart = epicModeOn(t)
	pass.Scope = memberTouches("internal/queue")
	if _, err := pass.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(land.asked) != 1 || len(land.asked[0].Moves) != 2 || land.asked[0].Moves[0].DocumentID != "queue" || land.asked[0].Moves[1].DocumentID != "slots" {
		t.Fatalf("landings = %+v, want the queue's header, inside the epic, and the slots', outside it, moved", land.asked)
	}
}

// When the next week's landing is worked out, an earlier week's landing that
// stopped and is still in flight is retired first, and recorded as handed
// back, naming the retirement; one that landed, or that waits in the merge
// queue, is left alone, and none is retired by a later pass of the same week.
func TestTheNextWeeksLandingRetiresAnEarlierStoppedOneFirst(t *testing.T) {
	t.Parallel()

	repo, documents, _, _, record := headerFixture(t)
	monday := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
	stopped := runstate.State{Status: runstate.StatusRunning, Stops: []runstate.RunStop{{Attempt: 1, StoppedAt: at}}}
	land := &lander{ending: stopped}
	if _, err := headerPass(t, repo, documents, record, monday, land, at).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	earlier := land.asked[0].RunID()
	if _, err := headerPass(t, repo, documents, record, monday, land, at.Add(24*time.Hour)).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(land.calls, "retire "+earlier) {
		t.Fatalf("calls = %v: a later pass of the same week retired its own landing", land.calls)
	}

	next := monday.AddDate(0, 0, 7)
	land.calls = nil
	result, err := headerPass(t, repo, documents, record, next, land, at.Add(7*24*time.Hour)).Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	fresh := runstate.HeaderLanding{Week: next}.RunID()
	if want := []string{"retire " + earlier, "land " + fresh}; !slices.Equal(land.calls, want) {
		t.Fatalf("calls = %v, want %v: the earlier stopped landing retired before the next week's is worked out", land.calls, want)
	}
	if len(result.Headers.Retired) != 1 {
		t.Fatalf("retired = %v, want the earlier landing", result.Headers.Retired)
	}
	lines, err := record.Headers()
	if err != nil {
		t.Fatal(err)
	}
	handedBack := false
	for _, line := range lines {
		if line.RunID == earlier && line.Outcome == HeaderHandedBack {
			handedBack = strings.Contains(line.Reason, "retired by the harness")
		}
	}
	if !handedBack {
		t.Fatalf("record = %+v, want the earlier landing recorded as handed back by its retirement", lines)
	}

	// A third week retires nothing more: the one retired stays retired, and
	// the week of December 28's landing, waiting in the merge queue, has not
	// stopped.
	queued := land.runs[fresh]
	queued.Status, queued.PullRequest = runstate.StatusSucceeded, &runstate.PullRequest{Number: 9, MergeQueued: true}
	land.runs[fresh] = queued
	land.calls = nil
	if _, err := headerPass(t, repo, documents, record, next.AddDate(0, 0, 7), land, at.Add(14*24*time.Hour)).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, call := range land.calls {
		if strings.HasPrefix(call, "retire ") {
			t.Fatalf("calls = %v, want nothing retired", land.calls)
		}
	}
}
