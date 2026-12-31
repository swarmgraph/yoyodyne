package doccheck

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/budget"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/invariant"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// world is a repository of documents with their headers, the work recorded as
// building each, and a daily pass over them, all on one clock.
type world struct {
	t     *testing.T
	repo  repository
	clock time.Time
	items map[string][]doccoverage.BuildingItem
	// work, where set, fails the reading of the items.
	work error
	pass UpkeepPass
	// reads answers each call of a reading and checks each check's.
	reads, checks func(Request) string
	readings      []Request
	checked       []Request
	writer        *writer
}

func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{t: t, repo: newRepository(t), clock: at, items: map[string][]doccoverage.BuildingItem{}, writer: &writer{free: 8, answer: wroteRevision()},
		reads:  func(Request) string { return "Built: built" },
		checks: func(Request) string { return `{"answer": "still true", "why": "Nothing changed."}` }}
	record, err := NewRecord(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	w.pass = UpkeepPass{
		Git: w.repo.reader(), Documents: func() ([]doccoverage.Document, error) { return w.documents(), nil }, Asker: w, Record: record,
		Budget: func() (Budget, error) { return Budget{Unlimited: true}, nil }, Now: w.tick,
		Work: func(context.Context) (map[string][]doccoverage.BuildingItem, error) { return w.items, w.work },
	}
	return w
}

// tick is the next minute, so nothing in a fixture happens at once.
func (w *world) tick() time.Time {
	w.clock = w.clock.Add(time.Minute)
	return w.clock
}

func (w *world) Ask(_ context.Context, permit budget.Permission, request Request) (Reply, error) {
	if !permit.Granted() {
		return Reply{}, errors.New("not permitted")
	}
	reply := Reply{Model: "sonnet", CostUSD: 0.1, CostKnown: true}
	if request.System == readingSystemPrompt {
		w.readings = append(w.readings, request)
		reply.Text = w.reads(request)
	} else {
		w.checked = append(w.checked, request)
		reply.Text = w.checks(request)
	}
	return reply, nil
}

// lands commits files at the next minute.
func (w *world) lands(files map[string]string) string {
	w.t.Helper()
	for name, content := range files {
		full := filepath.Join(w.repo.dir, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			w.t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			w.t.Fatal(err)
		}
	}
	w.repo.git("add", "-A")
	command := exec.Command("git", "-c", "user.name=test", "-c", "user.email=test@example.com", "commit", "-q", "--allow-empty", "-m", "change")
	command.Dir = w.repo.dir
	command.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_COMMITTER_DATE="+w.tick().Format(time.RFC3339))
	if out, err := command.CombinedOutput(); err != nil {
		w.t.Fatalf("commit: %v\n%s", err, out)
	}
	return w.repo.git("rev-parse", "HEAD")
}

func pathOf(id string) string { return "docs/designs/" + id + ".md" }

// text is a design at one revision, with one agreed passage last changed at
// changed.
func (w *world) text(id, built string, revision, changed int, more string) string {
	return fmt.Sprintf(`---
id: %s
kind: design
title: The %s
built: %s
%spassages:
    - id: p0.1
      at: the-ruling/1
      words: It orders by age
      changed: %d
status: active
revision: %d
changed:
    action: amended
    at: %s
    by: architect
    reason: said more
---
# The %s
`, id, id, built, more, changed, revision, w.tick().Format(time.RFC3339), id)
}

// design lands a design of its owner's that names no code, and names its code
// where covers is given.
func (w *world) design(id, built string, covers ...string) {
	more := ""
	if len(covers) > 0 {
		more = "covers:\n    - " + strings.Join(covers, "\n    - ") + "\n"
	}
	w.lands(map[string]string{pathOf(id): w.text(id, built, 0, 0, more)})
}

func (w *world) documents() []doccoverage.Document {
	w.t.Helper()
	var set artifact.Set
	files, err := filepath.Glob(filepath.Join(w.repo.dir, "docs/designs/*.md"))
	if err != nil {
		w.t.Fatal(err)
	}
	for _, file := range files {
		content, err := os.ReadFile(file)
		if err != nil {
			w.t.Fatal(err)
		}
		parsed, err := artifact.ParseDocument(content)
		if err != nil {
			w.t.Fatalf("%s: %v", file, err)
		}
		parsed.Path = "docs/designs/" + filepath.Base(file)
		set.Artifacts = append(set.Artifacts, parsed)
	}
	return doccoverage.Documents(set, invariant.Set{})
}

// admit records an unfinished item as building the document, and gives how to
// land it.
func (w *world) admit(document, item string) (land func()) {
	w.items[document] = append(w.items[document], doccoverage.BuildingItem{ID: item, Title: item, Unfinished: true, Admitted: w.tick()})
	index := len(w.items[document]) - 1
	return func() {
		commit := w.lands(map[string]string{"internal/" + item + ".go": "built\n"})
		w.items[document][index].Landed = []doccoverage.FoundAt{{Commit: commit, At: w.clock}}
		w.close(document, index)
	}
}

func (w *world) close(document string, index int) {
	w.items[document][index].Unfinished, w.items[document][index].Closed = false, w.tick()
}

// stands is where each listed document stands now, and marks its worked-out
// value, listed or not.
func (w *world) stands() (map[string]doccoverage.Standing, map[string]string) {
	w.t.Helper()
	ctx, git, head := context.Background(), w.repo.reader(), w.repo.git("rev-parse", "HEAD")
	documents, _, err := w.pass.marked(ctx, w.documents(), head)
	if err != nil {
		w.t.Fatal(err)
	}
	latest, err := w.pass.Record.Latest()
	if err != nil {
		w.t.Fatal(err)
	}
	listed, err := doccoverage.Stand(ctx, git, documents, head, latest)
	if err != nil {
		w.t.Fatal(err)
	}
	standings, marks := map[string]doccoverage.Standing{}, map[string]string{}
	for _, standing := range listed {
		standings[standing.Document.ID] = standing
	}
	for _, document := range documents {
		marks[document.ID] = document.Built
	}
	return standings, marks
}

func (w *world) run() PassResult {
	w.t.Helper()
	result, err := w.pass.Run(context.Background())
	if err != nil {
		w.t.Fatalf("Run() error = %v", err)
	}
	return result
}

// reads one document's reading out of the way, so only what follows puts its
// mark in question.
func (w *world) readAs(answer string) {
	w.t.Helper()
	w.reads = func(Request) string { return answer }
	w.run()
	w.readings, w.checked = nil, nil
}

// expect fails unless the document is marked built and is due for its mark, or
// not, as question says.
func (w *world) expect(id, built, question string) doccoverage.Standing {
	w.t.Helper()
	standings, marks := w.stands()
	if marks[id] != built {
		w.t.Fatalf("%s is marked %q, want %q", id, marks[id], built)
	}
	standing := standings[id]
	if question == "" && standing.MarkQuestion != "" || !strings.Contains(standing.MarkQuestion, question) {
		w.t.Fatalf("%s is in question for %q, want %q", id, standing.MarkQuestion, question)
	}
	if question != "" && (standing.State == "" || standing.State == doccoverage.StateCurrent) {
		w.t.Fatalf("%s is %q while its mark is in question", id, standing.State)
	}
	return standing
}

const (
	workFinished = "is finished, and some of it landed since"
	foundUntrue  = "a check found the document untrue"
	neverRead    = "nobody has read the code for it yet"
)

func TestAPlannedDesignReadsPartlyBuiltOnceItsFirstPieceLands(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.design("queue", "proposed")
	first := w.admit("queue", "first")
	w.admit("queue", "second")
	w.expect("queue", "proposed", neverRead)
	first()
	w.expect("queue", "partly built", neverRead)
	if len(w.readings)+len(w.checked) != 0 {
		t.Fatal("working out a mark called a provider")
	}
}

func TestADesignWhoseLastPieceLandsIsDueAndReadsBuiltOnlyAfterTheAnswer(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.design("queue", "proposed")
	w.readAs("Built: proposed")
	w.expect("queue", "proposed", "")
	w.admit("queue", "first")()
	if standing := w.expect("queue", "partly built", workFinished); !standing.MarkOnly || standing.State != doccoverage.StateNeedsReview || standing.CodeState != "" {
		t.Fatalf("standing = %+v", standing)
	}
	w.reads = func(Request) string { return "Built: built" }
	if result := w.run(); len(result.Read) != 1 || result.Waiting != 0 || len(w.checked) != 0 {
		t.Fatalf("result = %+v", result)
	}
	if prompt := w.readings[0].Prompt; !strings.Contains(prompt, "first (first): finished; landed") || !strings.Contains(prompt, "internal/first.go") {
		t.Fatalf("prompt = %q", prompt)
	}
	w.expect("queue", "built", "")
	if again := w.run(); len(again.Read) != 0 {
		t.Fatalf("it was read again: %+v", again.Read)
	}
}

func TestADesignWhoseLastPieceLandedBeforeItWasRecordedIsDueOnceItIs(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.design("queue", "proposed")
	w.readAs("Built: proposed")
	w.admit("queue", "first")()
	recorded := w.items
	w.items = map[string][]doccoverage.BuildingItem{}
	w.expect("queue", "proposed", "")
	w.items = recorded
	w.expect("queue", "partly built", workFinished)
}

func TestADesignWithAPieceNeverAdmittedStaysPartlyBuiltAfterTheAnswer(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.design("queue", "proposed")
	w.admit("queue", "first")()
	w.reads = func(Request) string { return "**Built:** partly built\n**Not built:** Nobody has started the page." }
	if result := w.run(); len(result.Read) != 1 || result.Read[0].NotBuilt != "Nobody has started the page." {
		t.Fatalf("read = %+v", result.Read)
	}
	w.expect("queue", "partly built", "")
}

func (w *world) mark(id string) doccoverage.Mark {
	w.t.Helper()
	documents, _, err := w.pass.marked(context.Background(), w.documents(), w.repo.git("rev-parse", "HEAD"))
	if err != nil {
		w.t.Fatal(err)
	}
	for _, document := range documents {
		if document.ID == id {
			return *document.Mark
		}
	}
	w.t.Fatalf("no document %s", id)
	return doccoverage.Mark{}
}

func TestAReadingGivesAWordForEachAgreedPassage(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	const rulings = "\n## The ruling\n\n- It orders by age.\n- It says who waits.\n- It sends a letter.\n\n## Why\n\nIt was asked for.\n"
	created := w.lands(map[string]string{pathOf("queue"): w.text("queue", "proposed", 0, 0, "") + rulings})
	w.admit("queue", "first")()
	w.reads = func(Request) string {
		return "Built: partly built\nNot built: Nobody sends a letter\n**Passage p0.1:** built\nPassage the-ruling/2: Planned.\nPassage the-ruling/3: cannot tell\nPassage why/1: built"
	}
	read := w.run().Read
	if len(read) != 1 || len(read[0].Passages) != 2 || read[0].Passages["p0.1"] != "built" || read[0].Passages["the-ruling/2"] != "proposed" {
		t.Fatalf("read = %+v", read)
	}
	if prompt := w.readings[0].Prompt; !strings.Contains(prompt, "- p0.1: It orders by age.\n- the-ruling/2: It says who waits.\n- the-ruling/3: It sends a letter.\n") || strings.Contains(prompt, "- why/1") {
		t.Fatalf("prompt = %q", prompt)
	}
	mark := w.mark("queue")
	if mark.NotBuilt != "Nobody sends a letter." || mark.Read == nil || mark.Read.Passages["p0.1"] != "built" || mark.LastUntrue != nil ||
		mark.Stated == nil || mark.Stated.Commit != created || mark.Stated.Built != "proposed" || !mark.Stated.LandedSince {
		t.Fatalf("mark = %+v, stated %+v, read %+v", mark, mark.Stated, mark.Read)
	}
	// What the owner says next is newer than the sentence.
	w.lands(map[string]string{pathOf("queue"): w.text("queue", "built", 1, 0, "") + rulings})
	if mark = w.mark("queue"); mark.NotBuilt != "" || mark.Stated.Built != "built" || mark.Stated.LandedSince || mark.Read == nil {
		t.Fatalf("mark = %+v, stated %+v", mark, mark.Stated)
	}
}

// A design that records no identities names its passages by address, which a
// long heading makes long, and a line too long for the record would end the pass.
func TestAReadingOfManyPassagesUnderALongHeadingFitsTheRecord(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	rulings := "\n## The ruling\n\n### " + strings.Repeat("what a neighbour is told ", 6) + "\n\n" + strings.Repeat("- It says who waits.\n", 290)
	header, _, _ := strings.Cut(w.text("queue", "proposed", 0, 0, ""), "passages:")
	w.lands(map[string]string{pathOf("queue"): header + "status: active\n---\n# The queue\n" + rulings})
	w.reads = func(request Request) string {
		var out strings.Builder
		long := strings.Repeat("Nobody sends a letter. ", 100)
		fmt.Fprintf(&out, "Built: partly built\nNot built: %s\nUntrue: %s\n", long, long)
		_, listed, _ := strings.Cut(request.Prompt, "# Its agreed passages\n\n")
		listed, _, _ = strings.Cut(listed, "\n\n")
		for _, line := range strings.Split(listed, "\n") {
			name, _, _ := strings.Cut(strings.TrimPrefix(line, "- "), ":")
			fmt.Fprintf(&out, "Passage %s: partly built\n", name)
		}
		return out.String()
	}
	if read := w.run().Read; len(read) != 1 || len(read[0].Passages) == 0 || len(read[0].Passages) >= 290 {
		t.Fatalf("read = %+v", read)
	}
	if kept, err := w.pass.Record.Readings(); err != nil || len(kept) != 1 {
		t.Fatalf("kept = %+v, %v", kept, err)
	}
}

func TestABuiltDesignGivenANewPieceReadsBuiltOnlyAfterANewAnswer(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.design("queue", "built")
	w.expect("queue", "built", "")
	land := w.admit("queue", "more")
	w.expect("queue", "partly built", "")
	land()
	w.expect("queue", "partly built", workFinished)
	w.run()
	w.expect("queue", "built", "")
}

func TestABuiltDesignWhoseNewPieceClosesWithNothingLandedReadsBuiltAgain(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.design("queue", "built")
	w.admit("queue", "more")
	w.expect("queue", "partly built", "")
	w.close("queue", 0)
	w.expect("queue", "built", "")
	if result := w.run(); len(result.Read) != 0 {
		t.Fatalf("read = %+v", result.Read)
	}
}

// foundUntrue lands a built design of some code, then a change to that code a
// check finds makes it untrue.
func (w *world) becomesUntrue(id string) {
	w.lands(map[string]string{"internal/" + id + "/a.go": "one\n"})
	w.design(id, "built", "internal/"+id)
	commit := w.lands(map[string]string{"internal/" + id + "/a.go": "two\n"})
	if err := w.pass.Record.Append(Check{ID: "document-check-" + id, DocumentID: id, Path: pathOf(id), Commit: commit, At: w.tick(), Answer: doccoverage.AnswerUntrue, Reason: "It says one.", Spent: true}); err != nil {
		w.t.Fatal(err)
	}
}

func TestADocumentFoundUntrueIsReadOnceAndThenWritten(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.becomesUntrue("queue")
	w.pass.Writer, w.pass.MayStart, w.pass.Scope = w.writer, epicModeOn(t), memberTouches("internal/queue")
	if standing := w.expect("queue", "built", foundUntrue); standing.State != doccoverage.StateNeedsUpdate {
		t.Fatalf("standing = %+v", standing)
	}
	w.reads = func(Request) string { return "Built: partly built\nNot built: Ordering by age was taken out." }
	result := w.run()
	if len(result.Read) != 1 || len(result.Written) != 1 || len(w.checked) != 0 {
		t.Fatalf("result = %+v", result)
	}
	if handed := w.writer.asked[0].Reading; handed == nil || handed.Built != "partly built" || handed.NotBuilt != "Ordering by age was taken out." {
		t.Fatalf("handed = %+v", handed)
	}
	if standing := w.expect("queue", "partly built", ""); standing.State != doccoverage.StateNeedsUpdate {
		t.Fatalf("standing = %+v", standing)
	}
	if again := w.run(); len(again.Read) != 0 || len(again.Written) != 0 {
		t.Fatalf("second pass = %+v", again)
	}
}

// One the pass itself finds untrue is read in the same pass, and its writing
// turn waits where the pass has no reading left.
func TestAWritingTurnWaitsForTheReadingItIsHanded(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	base := w.lands(map[string]string{"internal/queue/a.go": "one\n"})
	w.lands(map[string]string{pathOf("queue"): w.text("queue", "built", 0, 0, "covers:\n    - internal/queue\nchecked_at: "+base+"\n")})
	w.lands(map[string]string{"internal/queue/a.go": "two\n"})
	w.checks = func(Request) string { return `{"answer": "untrue", "why": "It says one."}` }
	w.pass.Writer = w.writer
	w.pass.Taken.Readings = MaxReadingsPerPass
	if result := w.run(); len(result.Settled) != 1 || len(result.Read) != 0 || len(result.Written) != 0 || result.Waiting != 1 || result.ReadingsLeft != 1 {
		t.Fatalf("result = %+v", result)
	}
	w.pass.Taken.Readings = 0
	if result := w.run(); len(result.Read) != 1 || len(result.Written) != 1 || w.writer.asked[0].Reading == nil {
		t.Fatalf("result = %+v", result)
	}
}

func TestADocumentOutsideTheOpenEpicsIsReadAndNotWritten(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.becomesUntrue("lease")
	w.pass.Writer, w.pass.MayStart, w.pass.Scope = w.writer, epicModeOn(t), memberTouches("internal/queue")
	w.reads = func(Request) string { return "Built: partly built" }
	if result := w.run(); len(result.Read) != 1 || len(result.Written) != 0 || result.Outside != 1 {
		t.Fatalf("result = %+v", result)
	}
	w.expect("lease", "partly built", "")
}

func TestAReadingThatFindsTheTextUntrueAsksForNoOther(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.design("queue", "proposed")
	w.admit("queue", "first")()
	w.reads = func(Request) string { return "Built: built\nUntrue: It says ordering is not built." }
	if result := w.run(); len(result.Written) != 0 || len(result.Read) != 1 {
		t.Fatalf("result = %+v", result)
	}
	standing := w.expect("queue", "built", "")
	if standing.State != doccoverage.StateNeedsUpdate || !strings.Contains(strings.Join(standing.DueReasons(""), " "), "It says ordering is not built.") {
		t.Fatalf("standing = %+v", standing)
	}
	if again := w.run(); len(again.Read) != 0 {
		t.Fatalf("read again: %+v", again.Read)
	}
	// The revision that answers it takes it off the list.
	w.lands(map[string]string{pathOf("queue"): w.text("queue", "built", 1, 1, "")})
	if standings, _ := w.stands(); standings["queue"].State != "" {
		t.Fatalf("standing = %+v", standings["queue"])
	}
}

// readsUntrue lands a design that covers code, checked and then found untrue by
// a reading, and leaves it waiting for its writing turn.
func (w *world) readsUntrue(id string) {
	w.t.Helper()
	w.lands(map[string]string{"internal/" + id + "/a.go": "one\n"})
	w.design(id, "proposed", "internal/"+id)
	w.readAs("Built: built\nUntrue: It says ordering is not built.")
	w.stillUntrue(id)
}

func (w *world) stillUntrue(id string) {
	w.t.Helper()
	standings, _ := w.stands()
	if standing := standings[id]; standing.State != doccoverage.StateNeedsUpdate || !strings.Contains(standing.Finding, "It says ordering is not built.") {
		w.t.Fatalf("standing = %+v", standing)
	}
}

// No check answers what a reading found untrue: the round after a landing in
// the document's code leaves the document out, and a check that says still true
// all the same, or a later reading that does not repeat it, changes nothing.
func TestACheckAfterALandingDoesNotClearWhatAReadingFoundUntrue(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.readsUntrue("queue")
	landing := w.lands(map[string]string{"internal/queue/a.go": "two\n"})
	round := Checker{Git: w.pass.Git, Asker: w, Record: w.pass.Record, Now: w.tick, Documents: func() ([]doccoverage.Document, []string, error) {
		documents, _, err := w.pass.marked(context.Background(), w.documents(), landing)
		return documents, []string{"docs/designs"}, err
	}}
	if checks, err := round.CheckRound(context.Background(), landing, []string{landing}); err != nil || len(checks) != 0 || len(w.checked) != 0 {
		t.Fatalf("CheckRound() = %+v, %v", checks, err)
	}
	w.stillUntrue("queue")
	if err := w.pass.Record.Append(Check{ID: "document-check-a", DocumentID: "queue", Path: pathOf("queue"), Commit: landing, At: w.tick(), Answer: doccoverage.AnswerStillTrue, Reason: "Nothing changed.", Spent: true}); err != nil {
		t.Fatal(err)
	}
	w.stillUntrue("queue")
	w.admit("queue", "second")()
	w.reads = func(Request) string { return "Built: built" }
	if result := w.run(); len(result.Read) != 1 {
		t.Fatalf("result = %+v", result)
	}
	w.stillUntrue("queue")
}

// Every writing turn is told what a reading found untrue, and one that then
// finds the document still true answers it.
func TestAWritingTurnAnswersWhatAReadingFoundUntrue(t *testing.T) {
	t.Parallel()
	for name, turn := range map[string]func(*world) error{
		"the daily pass":       func(w *world) error { _, err := w.pass.Run(context.Background()); return err },
		"yoyo document update": func(w *world) error { _, err := w.pass.UpdateOne(context.Background(), "queue"); return err },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t)
			w.readsUntrue("queue")
			w.pass.Writer = w.writer
			w.writer.answer = Written{StillTrue: true, Reason: "It says so of another queue."}
			if err := turn(w); err != nil {
				t.Fatal(err)
			}
			if len(w.writer.asked) != 1 {
				t.Fatalf("wrote %d", len(w.writer.asked))
			}
			asked := w.writer.asked[0]
			if !strings.Contains(asked.Finding, "It says ordering is not built.") || asked.Reading == nil || asked.Reading.Untrue != "It says ordering is not built." {
				t.Fatalf("asked = %+v", asked)
			}
			if standing := w.expect("queue", "built", ""); standing.State != doccoverage.StateCurrent {
				t.Fatalf("standing = %+v", standing)
			}
		})
	}
}

// A turn taken for a contradiction is told of it too, but answers only the
// contradiction.
func TestATurnOnAContradictionDoesNotAnswerTheReading(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.design("epics", "built")
	w.readsUntrue("queue")
	w.pass.Writer = w.writer
	w.writer.answer = Written{StillTrue: true, Agree: true, Reason: "They say the same."}
	if err := w.pass.Record.Append(Check{ID: "document-check-b", DocumentID: "epics", Path: pathOf("epics"), Commit: w.repo.git("rev-parse", "HEAD"), At: w.tick(), Answer: doccoverage.AnswerUntrue, Reason: "They disagree.", Spent: true,
		Contradiction: &ContradictionQuestion{Asked: []string{"queue"}, Found: []doccoverage.Contradiction{{Lower: "queue", Upper: "epics", LowerPassage: "a", UpperPassage: "b", At: w.clock}}}}); err != nil {
		t.Fatal(err)
	}
	if result := w.run(); len(result.Written) != 1 || len(w.writer.asked[0].Contradictions) != 1 || !strings.Contains(w.writer.asked[0].Finding, "It says ordering is not built.") {
		t.Fatalf("result = %+v", result)
	}
	w.stillUntrue("queue")
}

func TestOnePassReadsTwentyAndTheNextTheOneLeft(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.lands(map[string]string{"internal/check/a.go": "one\n", "internal/write/a.go": "one\n"})
	for index := range 21 {
		w.design(fmt.Sprintf("design-%02d", index), "built")
	}
	// The last named went into question first.
	for index := range 21 {
		w.admit(fmt.Sprintf("design-%02d", 20-index), fmt.Sprintf("piece-%02d", index))()
	}
	w.pass.Writer = w.writer
	w.design("check", "built", "internal/check")
	w.design("write", "built", "internal/write")
	// Found untrue and then read, so only its writing turn is left.
	commit := w.repo.git("rev-parse", "HEAD")
	if err := w.pass.Record.Append(Check{ID: "document-check-w", DocumentID: "write", Path: pathOf("write"), Commit: commit, At: w.tick(), Answer: doccoverage.AnswerUntrue, Reason: "It says one.", Spent: true}); err != nil {
		t.Fatal(err)
	}
	if err := w.pass.Record.AppendReading(Reading{ID: "document-check-r", DocumentID: "write", Path: pathOf("write"), Commit: commit, At: w.tick(), Built: "partly built"}); err != nil {
		t.Fatal(err)
	}

	result := w.run()
	if len(result.Read) != MaxReadingsPerPass || result.ReadingsLeft != 1 || result.Waiting != 1 || len(result.Settled) != 1 || len(result.Written) != 1 {
		t.Fatalf("read %d, left %d, waiting %d, settled %d, wrote %d", len(result.Read), result.ReadingsLeft, result.Waiting, len(result.Settled), len(result.Written))
	}
	if result.Read[0].DocumentID != "design-20" || slices.ContainsFunc(result.Read, func(line Reading) bool { return line.DocumentID == "design-00" }) {
		t.Fatalf("read %s first, and the newest question among the twenty", result.Read[0].DocumentID)
	}
	if next := w.run(); len(next.Read) != 1 || next.Read[0].DocumentID != "design-00" || next.ReadingsLeft != 0 {
		t.Fatalf("next pass = %+v", next.Read)
	}
}

func TestADocumentTooLargeToReadIsLeftForItsOwner(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.lands(map[string]string{pathOf("queue"): w.text("queue", "built", 0, 0, "") + strings.Repeat("It orders by age.\n", MaxDocumentBytes/16)})
	w.admit("queue", "more")()
	result := w.run()
	if len(w.readings) != 0 || result.Taken.Readings != 0 || len(result.ReadTooLarge) != 1 {
		t.Fatalf("result = %+v, asked %d", result, len(w.readings))
	}
	standing := w.expect("queue", "partly built", "is left for its owner to say, because it is 7")
	if !strings.Contains(standing.MarkQuestion, "more than the 64 KiB a reading is handed") || standing.WaitsOnlyForReading() {
		t.Fatalf("standing = %+v", standing)
	}
	if again := w.run(); len(again.ReadTooLarge) != 0 || again.Left != 1 {
		t.Fatalf("second pass = %+v", again)
	}
}

func TestADocumentThatNamesNoCodeIsDueForItsMark(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.design("queue", "built")
	w.admit("queue", "more")()
	standing := w.expect("queue", "partly built", workFinished)
	reasons := standing.DueReasons("")
	if standing.CodeState != "" || standing.CodeFinding != "" || len(reasons) != 1 || reasons[0] != standing.MarkQuestion {
		t.Fatalf("standing = %+v, reasons %q; want the mark alone, and nothing about the code", standing, reasons)
	}
}

func TestTheHeaderLandingsChangeOfTheMarkIsNoStatement(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.design("queue", "proposed")
	w.admit("queue", "first")()
	w.run()
	ctx, head := context.Background(), w.repo.git("rev-parse", "HEAD")
	documents, _, err := w.pass.marked(ctx, w.documents(), head)
	if err != nil {
		t.Fatal(err)
	}
	moves, err := HeaderMoves(ctx, w.repo.reader(), documents, documents, head, nil)
	if err != nil || len(moves) != 1 || moves[0].Built != "built" || moves[0].BuiltFrom != "proposed" {
		t.Fatalf("moves = %+v, %v; want built written over proposed", moves, err)
	}
	if err := (runstate.HeaderLanding{Week: at, TargetCommit: head, Moves: moves}).Validate(); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(filepath.Join(w.repo.dir, pathOf("queue")))
	edit := doccoverage.HeaderEdit{Built: moves[0].Built, BuiltFrom: moves[0].BuiltFrom}
	after, err := doccoverage.EditHeader(before, edit)
	if err != nil {
		t.Fatal(err)
	}
	if err := doccoverage.OnlyHeaderEdited(before, after, edit); err != nil {
		t.Fatal(err)
	}
	other := strings.Replace(string(after), "built: built", "built: partly built", 1)
	if doccoverage.OnlyHeaderEdited(before, []byte(other), edit) == nil {
		t.Fatal("a value the landing does not name was accepted")
	}

	// A piece admitted before the landing and after the answer still counts as
	// admitted since, because the landing states nothing.
	w.admit("queue", "second")
	w.lands(map[string]string{pathOf("queue"): string(after)})
	w.expect("queue", "partly built", "")
	// The owner's own change of the value does.
	w.lands(map[string]string{pathOf("queue"): w.text("queue", "partly built", 1, 0, "")})
	w.lands(map[string]string{pathOf("queue"): w.text("queue", "built", 2, 0, "")})
	w.expect("queue", "built", "")
}

// An answer is not written over a text it was not read from.
func TestAnAnswerIsWrittenOnlyIntoTheTextThatWasRead(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.design("queue", "proposed")
	w.admit("queue", "first")()
	w.run()
	w.lands(map[string]string{pathOf("queue"): w.text("queue", "proposed", 1, 1, "")})
	ctx, head := context.Background(), w.repo.git("rev-parse", "HEAD")
	documents, _, err := w.pass.marked(ctx, w.documents(), head)
	if err != nil {
		t.Fatal(err)
	}
	if moves, err := HeaderMoves(ctx, w.repo.reader(), documents, documents, head, nil); err != nil || len(moves) != 0 {
		t.Fatalf("moves = %+v, %v", moves, err)
	}
	// It changed what a passage says without stating the mark.
	w.expect("queue", "built", "a revision changed what one of its passages says")
}

func TestNoReadingStartsWhileTheOperatorsPauseIsOn(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.design("queue", "built")
	w.admit("queue", "more")()
	pause := budget.Pause{Held: true, Since: at}
	var unread error
	w.pass.Pause = func() (budget.Pause, error) { return pause, unread }
	if result := w.run(); len(w.readings) != 0 || result.ReadingsLeft != 1 || result.Paused == nil || !strings.Contains(result.Paused.Error(), "paused all harness activity") {
		t.Fatalf("result = %+v, asked %d", result, len(w.readings))
	}
	pause, unread = budget.Pause{}, errors.New("the pause's file is torn")
	if result := w.run(); len(w.readings) != 0 || result.Paused == nil || !strings.Contains(result.Paused.Error(), "torn") {
		t.Fatalf("result = %+v, asked %d", result, len(w.readings))
	}
	// Placed while a reading is under way, it stops the reading's next call.
	unread = nil
	w.reads = func(Request) string {
		pause.Held = true
		return "Read: internal/more.go"
	}
	if result := w.run(); len(w.readings) != 1 || len(result.Read) != 0 || result.ReadingsLeft != 1 {
		t.Fatalf("result = %+v, asked %d", result, len(w.readings))
	}
	pause.Held = false
	w.reads = func(request Request) string {
		if !strings.Contains(request.Prompt, "# internal/more.go\n\nbuilt\n") {
			return "Read: internal/more.go"
		}
		return "Built: built"
	}
	if result := w.run(); len(result.Read) != 1 {
		t.Fatalf("result = %+v; want it read once the pause is lifted", result)
	}
}

func TestAReadingThatCannotTellLeavesTheMarkAndIsNotAskedAgain(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.design("queue", "built")
	w.admit("queue", "more")()
	w.reads = func(Request) string { return "Cannot tell: The code is generated." }
	w.run()
	w.expect("queue", "partly built", "is left for its owner to say, because the reading of the code could not tell: The code is generated.")
	if again := w.run(); len(again.Read) != 0 {
		t.Fatalf("asked again: %+v", again.Read)
	}
	w.admit("queue", "another")()
	w.expect("queue", "partly built", workFinished)
}

// The work that cannot be read starts no reading and leaves each mark as it
// was last said.
func TestWorkThatCannotBeReadStartsNoReading(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.design("queue", "proposed")
	w.work = errors.New("the tracker is locked")
	if result := w.run(); len(w.readings) != 0 || !strings.Contains(result.MarksProblem, "the tracker is locked") {
		t.Fatalf("result = %+v", result)
	}
	w.expect("queue", "proposed", neverRead)
}

// Documents never read before come after every one due for another reason, and
// a document due only for its mark is not held by epic mode.
func TestDocumentsNeverReadComeLast(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.design("planned", "proposed")
	w.lands(map[string]string{"internal/check/a.go": "one\n"})
	w.design("check", "built", "internal/check")
	standings, _ := w.stands()
	var listed []doccoverage.Standing
	for _, standing := range standings {
		listed = append(listed, standing)
	}
	if order := DueInOrder(listed); len(order) != 2 || order[1].Document.ID != "planned" || !order[1].WaitsOnlyForReading() {
		t.Fatalf("order = %+v", order)
	}
	// Refused every start, neither is read nor checked.
	w.pass.MayStart = func(maystart.Start) maystart.Decision { return epicModeUnreadable(t)(maystart.CheckOfADocument()) }
	if result := w.run(); len(w.readings)+len(w.checked) != 0 || result.Outside != 2 {
		t.Fatalf("result = %+v", result)
	}
}

func TestTheCheckAfterALandingIsToldTheMark(t *testing.T) {
	t.Parallel()
	said := prompt(doccoverage.Document{ID: "queue", Built: "built"}, "a", "b", documentPart{Text: "text"}, changePart{Text: "change"})
	if !strings.Contains(said, `marked "built"`) || !strings.Contains(said, "removes something the document says exists, the document is untrue") {
		t.Fatalf("prompt = %q", said)
	}
}
