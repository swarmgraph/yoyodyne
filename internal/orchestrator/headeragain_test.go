package orchestrator

// The weekly header landing made again after the merge queue hands it back,
// over a real repository, pipeline, run store and merge queue, with the weekly
// step of the scheduled document pass deciding when (internal/doccheck).

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/doccheck"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// weeklyLander is the weekly header landing as the command line wires it.
type weeklyLander struct {
	Pipeline
	handbacks HeaderHandbacks
	decider   DocumentDecider
}

func (l weeklyLander) HeaderRun(ctx context.Context, runID string) (runstate.State, error) {
	return l.handbacks.Read(ctx, runID)
}

func (l weeklyLander) RetireHeaderLanding(ctx context.Context, runID string, _ time.Time) (string, error) {
	return l.decider.RetireDocument(ctx, runID, runstate.DocumentDecision{Reason: "the next landing works its header moves out afresh", DecidedBy: "the harness"})
}

type weeklyHeaders struct {
	repository string
	runs       *runstate.Store
	queue      *runstate.MergeQueueStore
	driver     func() MergeQueueDriver
	lander     weeklyLander
	pass       doccheck.UpkeepPass
	// first is the commit both headers start at, checked the later one the
	// record found both documents still true at.
	first, checked string
}

func weeklyDesign(id, checkedAt, body string) string {
	return "---\nid: " + id + "\nkind: design\nbuilt: built\ncovers:\n    - internal/" + id + "\nchecked_at: " + checkedAt + "\n---\n# " + id + "\n\n" + body + "\n"
}

// queuedWeeklyHeaders is a project of two designs, queue and slots, each found
// still true at a later commit than its header names, with the merge queue on
// and the week begun yesterday.
func queuedWeeklyHeaders(t *testing.T) *weeklyHeaders {
	t.Helper()
	repository, _, pipeline, runs, queue, driver := queuedDocuments(t)
	pipeline.Config.Product.Specifications, pipeline.Config.Product.Designs, pipeline.Config.Product.Decisions, pipeline.Config.Product.Invariants = "docs/product", "docs/designs", "docs/decisions", "docs/decisions/invariants"
	w := &weeklyHeaders{repository: repository, runs: runs, queue: queue}
	w.driver = func() MergeQueueDriver {
		made := driver()
		made.Worker.Pipeline.Config.Product, made.Promoter.Pipeline.Config.Product = pipeline.Config.Product, pipeline.Config.Product
		return made
	}
	writeCommitted(t, repository, "internal/queue/order.go", "package queue\n")
	w.first = gitLine(t, repository, "rev-parse", "main")
	for _, id := range []string{"queue", "slots"} {
		writeCommitted(t, repository, "docs/designs/"+id+".md", weeklyDesign(id, w.first, "As it was checked."))
	}
	w.checked = gitLine(t, repository, "rev-parse", "main")
	record, err := doccheck.NewRecord(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"queue", "slots"} {
		if err := record.Append(doccheck.Check{DocumentID: id, Path: "docs/designs/" + id + ".md", Commit: w.checked, At: time.Now().Add(-time.Minute), Answer: doccoverage.AnswerStillTrue, Reason: "fine"}); err != nil {
			t.Fatal(err)
		}
	}
	year, month, day := time.Now().UTC().Date()
	week := time.Date(year, month, day-1, 0, 0, 0, 0, time.UTC)
	w.lander = weeklyLander{Pipeline: pipeline, handbacks: HeaderHandbacks{Runs: runs, Queue: queue},
		decider: DocumentDecider{Runs: runs, Checkouts: pipeline.Worktrees.(*gitworktree.Manager)}}
	w.pass = doccheck.UpkeepPass{
		Git: doccoverage.Git{Process: execution.OSProcessRunner{}, Directory: repository},
		Documents: func() ([]doccoverage.Document, error) {
			var documents []doccoverage.Document
			for _, id := range []string{"queue", "slots"} {
				documents = append(documents, doccoverage.Document{ID: id, Title: id, Kind: "design", Path: "docs/designs/" + id + ".md", Covers: []string{"internal/" + id}, CheckedAt: w.checkedAt(t, id), Built: "built"})
			}
			return documents, nil
		},
		Record: record,
		Budget: func() (doccheck.Budget, error) {
			return doccheck.Budget{WeekStart: week, NextWeek: week.AddDate(0, 0, 7)}, nil
		},
		Headers: w.lander,
	}
	return w
}

// checkedAt is the commit the document's header names on main.
func (w *weeklyHeaders) checkedAt(t *testing.T, id string) string {
	t.Helper()
	for _, line := range strings.Split(publicationGit(t, w.repository, "show", "main:docs/designs/"+id+".md"), "\n") {
		if value, found := strings.CutPrefix(line, "checked_at: "); found {
			return value
		}
	}
	t.Fatalf("%s on main has no checked_at", id)
	return ""
}

// admitFirst makes the week's first landing, which waits in the merge queue.
func (w *weeklyHeaders) admitFirst(t *testing.T) runstate.State {
	t.Helper()
	if _, err := w.pass.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	recorded, err := w.runs.Recorded()
	if err != nil || len(recorded) != 1 || !recorded[0].AwaitingMergeQueue() || len(recorded[0].Headers.Moves) != 2 {
		t.Fatalf("runs = %+v, %v; want the week's landing of both headers waiting in the merge queue", recorded, err)
	}
	return recorded[0]
}

// revise lands a revision of the queue's design on main, its header naming the
// commit it was written against.
func (w *weeklyHeaders) revise(t *testing.T) string {
	t.Helper()
	writeCommitted(t, w.repository, "internal/queue/order.go", "package queue\n\n// Orders by age.\n")
	written := gitLine(t, w.repository, "rev-parse", "main")
	writeCommitted(t, w.repository, "docs/designs/queue.md", weeklyDesign("queue", written, "Revised while the landing waited."))
	return written
}

// madeAgain looks for the landing between passes and checks that it is made
// again as a run of its own from main as it stands, with the first run's
// checkout and branch gone, and merges, moving no header past the revision.
func (w *weeklyHeaders) madeAgain(t *testing.T, first runstate.State, revised string) {
	t.Helper()
	head := gitLine(t, w.repository, "rev-parse", "main")
	result, err := w.pass.LandHeadersAgain(context.Background())
	if err != nil || !result.Started {
		t.Fatalf("LandHeadersAgain() = %+v, %v; want the landing made again", result, err)
	}
	second := runstate.HeaderLanding{Week: first.Headers.Week, Try: 1}
	again, err := w.runs.Load(second.RunID())
	if err != nil {
		t.Fatal(err)
	}
	if again.Headers.TargetCommit != head || len(again.Headers.Moves) != 1 || again.Headers.Moves[0].DocumentID != "slots" || !again.AwaitingMergeQueue() {
		t.Fatalf("second try = %s, %+v; want only the unrevised document's header moved from %s, waiting in the queue", again.Status, again.Headers, head)
	}
	ended := runByID(t, w.runs, first.RunID)
	if ended.DocumentDecision == nil || !ended.WorktreeRemoved || !ended.BranchRemoved {
		t.Fatalf("first run = decision %+v, checkout removed %v, branch removed %v; want it retired with both gone", ended.DocumentDecision, ended.WorktreeRemoved, ended.BranchRemoved)
	}
	if _, err := os.Stat(first.WorktreePath); !os.IsNotExist(err) {
		t.Fatalf("the first run's checkout is still there: %v", err)
	}
	if branches := publicationGit(t, w.repository, "branch", "--list", first.Branch); branches != "" {
		t.Fatalf("the first run's branch is still there: %s", branches)
	}
	if pass := queuePass(t, w.driver(), again.MergeQueue.Key()); pass.Outcome != runstate.MergeQueuePassLanded {
		t.Fatalf("Pass() = %#v, want the second try landed", pass)
	}
	if queue, slots := w.checkedAt(t, "queue"), w.checkedAt(t, "slots"); queue != revised || slots != w.checked {
		t.Fatalf("on main queue is checked at %s and slots at %s; want the revision's own %s left and %s", queue, slots, revised, w.checked)
	}
	if result, err := w.pass.LandHeadersAgain(context.Background()); err != nil || result.Started {
		t.Fatalf("a look after one merged = %+v, %v; want no other try this week", result, err)
	}
}

// summary is the run as yoyo status lists it.
func (w *weeklyHeaders) summary(t *testing.T, runID string) runstate.RunSummary {
	t.Helper()
	history, err := w.runs.History(runstate.RunQuery{WorkItemID: runID})
	if err != nil || len(history.Runs) != 1 {
		t.Fatalf("History() = %+v, %v", history, err)
	}
	return history.Runs[0]
}

// A revision of a named document lands while the header landing waits in the
// merge queue: the queue hands the landing back, and it is made again from the
// new main the same day and merges.
func TestAHeaderLandingARevisionOvertookIsMadeAgainTheSameDayAndMerges(t *testing.T) {
	t.Parallel()

	w := queuedWeeklyHeaders(t)
	first := w.admitFirst(t)
	revised := w.revise(t)
	if pass := queuePass(t, w.driver(), first.MergeQueue.Key()); pass.Outcome != runstate.MergeQueuePassHandedBack {
		t.Fatalf("Pass() = %#v, want the landing handed back", pass)
	}
	w.madeAgain(t, first, revised)
}

// unwrittenHandback is the queue's record of a hand-back it could not write
// onto the run, because the build working the queue could not read the run's
// record: it went to the development manager's list instead.
type unwrittenHandback struct{ *runstate.MergeQueueStore }

func (q unwrittenHandback) Landing(key runstate.MergeQueueKey, entryID string) (runstate.MergeQueueLanding, bool, error) {
	landing, found, err := q.MergeQueueStore.Landing(key, entryID)
	if landing.Handback != nil {
		handback := *landing.Handback
		reported := handback.At
		handback.Continuation, handback.Mover = runstate.MergeQueueMissingPrerequisite, "development-manager"
		handback.Branch, handback.HandedBackAt, handback.ReportedAt = "", nil, &reported
		handback.Reason += `; run's record could not be read (unknown field "outside_epics"), so it is kept where it is for the development manager`
		landing.Handback = &handback
	}
	return landing, found, err
}

// unwritten leaves the first landing as such a hand-back leaves it: its run
// still succeeded and reading as waiting, and only the queue's record saying
// it came back.
func (w *weeklyHeaders) unwritten(t *testing.T) (runstate.State, string) {
	t.Helper()
	first := w.admitFirst(t)
	path := filepath.Join(w.runs.Root(), first.RunID+".json")
	waiting, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	revised := w.revise(t)
	if pass := queuePass(t, w.driver(), first.MergeQueue.Key()); pass.Outcome != runstate.MergeQueuePassHandedBack {
		t.Fatalf("Pass() = %#v, want the landing handed back", pass)
	}
	if err := os.WriteFile(path, waiting, 0o600); err != nil {
		t.Fatal(err)
	}
	w.lander.handbacks.Queue = unwrittenHandback{w.queue}
	w.pass.Headers = w.lander
	if state := runByID(t, w.runs, first.RunID); !state.AwaitingMergeQueue() {
		t.Fatalf("run = %s, want it still reading as waiting in the queue", state.Status)
	}
	return first, revised
}

// A landing handed back before the harness wrote that onto such a run is made
// again with no person's step, like any other.
func TestAHandbackOnlyTheQueueRecordedIsMadeAgainWithNoPersonsStep(t *testing.T) {
	t.Parallel()

	w := queuedWeeklyHeaders(t)
	first, revised := w.unwritten(t)
	w.madeAgain(t, first, revised)
}

// A handed-back landing is shown as handed back, with why and when it is made
// again; the development manager's retirement of it is accepted; and the entry
// its hand-back left on their list is settled from its record.
func TestAHandedBackHeaderLandingIsShownAsHandedBackAndCanBeRetired(t *testing.T) {
	t.Parallel()

	w := queuedWeeklyHeaders(t)
	first, _ := w.unwritten(t)
	state, err := w.lander.HeaderRun(context.Background(), first.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if state.Status != runstate.StatusFailed || !state.HeaderLandingNoLongerMerged() || strings.Contains(state.Failure, "could not be read") {
		t.Fatalf("run = %s, %q; want it recorded as handed back because it no longer merges", state.Status, state.Failure)
	}
	shown := w.summary(t, first.RunID)
	if shown.Queued != "" || !strings.Contains(shown.HandedBack, "no longer merges onto main") || !strings.Contains(shown.HandedBack, "docs/designs/queue.md") ||
		!strings.Contains(shown.HandedBack, "within ten minutes of "+state.CompletedAt.Local().Format("Mon Jan 2 15:04 MST")) {
		t.Fatalf("status = queued %q, handed back %q; want why and when the next try is", shown.Queued, shown.HandedBack)
	}
	docket, err := runstate.NewDocketStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	docketer := Docketer{Docket: docket, ProductID: "yoyodyne", Decisions: &recordedDecisions{}, Caps: docketedCaps, Triage: docketedTriage, Clock: docketClockAt{at: *state.CompletedAt}}
	if created, err := docketer.RecordUnstartedAttempt(refusedAttempt(first.RunID)); err != nil || !created {
		t.Fatalf("RecordUnstartedAttempt() = %v, %v", created, err)
	}
	if closed, err := docketer.settleRedispatchedAttempts([]runstate.State{first}, time.Now()); err != nil || closed != 0 {
		t.Fatalf("settled %d, %v while the run still read as waiting, want none", closed, err)
	}
	if closed, err := docketer.settleRedispatchedAttempts([]runstate.State{state}, time.Now()); err != nil || closed != 1 {
		t.Fatalf("settled %d, %v; want the one entry the unwritten hand-back left", closed, err)
	}
	said, err := w.lander.decider.RetireDocument(context.Background(), first.RunID, retiringTheHeaders)
	if err != nil || !strings.Contains(said, "every header stays as it was") {
		t.Fatalf("RetireDocument() = %q, %v; want it retired", said, err)
	}
	if retired := runByID(t, w.runs, first.RunID); retired.DocumentDecision == nil || !retired.WorktreeRemoved || !retired.BranchRemoved {
		t.Fatalf("retired run = %+v", retired.DocumentDecision)
	}
}
