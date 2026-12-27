package doccheck

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
)

// fiveFiles is a change cut into five parts, one more than a change may be,
// so a check of it sends nothing: five new files whose patches are 48 KiB each.
func fiveFiles() map[string]string {
	files := map[string]string{}
	for _, name := range []string{"a", "b", "c", "d", "e"} {
		files["internal/queue/"+name+".go"] = strings.Repeat(name+"\n", 16<<10)
	}
	return files
}

// A document recorded as too large keeps its starting point: a later round
// hands it the change from there, not only the change since the check that
// sent nothing, and a still true answer about the later, smaller change alone
// does not clear it, while one that saw the change from the starting point
// does (docs/designs/checking-documents-too-large-to-check.md, points 1 and 2).
func TestADocumentRecordedAsTooLargeIsNotClearedByAStillTrueCheckOfALaterChangeAlone(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	base := repo.commit(map[string]string{"docs/designs/queue.md": "# The queue\nIt orders by age.\n", "internal/queue/keep.go": "keep\n"})
	large := repo.commit(fiveFiles())
	documents := []doccoverage.Document{{ID: "queue", Kind: "design", Title: "The queue", Path: "docs/designs/queue.md", Covers: []string{"internal/queue"}, CheckedAt: base, Built: "built"}}
	ask := &asker{reply: `{"answer": "still true", "why": "fine"}`}
	c := checker(t, repo, ask, documents)

	checks, err := c.CheckLanding(context.Background(), large)
	if err != nil || len(checks) != 1 || !checks[0].TooLarge || checks[0].Spent || checks[0].From != base || len(ask.asked) != 0 {
		t.Fatalf("CheckLanding(large) = %+v, %v, asked %d; want one check marked too large, from %s, with nothing sent", checks, err, len(ask.asked), base)
	}
	standing := standOf(t, c, large, documents)
	if standing.State != doccoverage.StateNeedsReview || standing.CheckedAt != base || !standing.Behind() || !strings.Contains(standing.Finding, "sent nothing") {
		t.Fatalf("after the check that sent nothing it stands %+v; want needs review, behind the code from %s", standing, base)
	}

	// A later round hands it the change from its starting point, which is still
	// too large, so it is recorded again from the same place.
	small := repo.commit(map[string]string{"internal/queue/keep.go": "kept\n"})
	checks, err = c.CheckLanding(context.Background(), small)
	if err != nil || len(checks) != 1 || !checks[0].TooLarge || checks[0].From != base || len(ask.asked) != 0 {
		t.Fatalf("CheckLanding(small) = %+v, %v, asked %d; want the change from %s handed over", checks, err, len(ask.asked), base)
	}

	// A still true answer about the later, smaller change alone, as the round
	// made before this change, clears nothing.
	later := Check{ID: "document-check-later", DocumentID: "queue", Path: "docs/designs/queue.md", Commit: small, From: large, At: at.Add(time.Minute), Answer: doccoverage.AnswerStillTrue, Reason: "fine", Spent: true}
	if err := c.Record.Append(later); err != nil {
		t.Fatal(err)
	}
	standing = standOf(t, c, small, documents)
	if standing.State != doccoverage.StateNeedsReview || standing.CheckedAt != base || !standing.Behind() ||
		!strings.Contains(standing.Finding, "later change only") || !strings.Contains(standing.Finding, short(base)) {
		t.Fatalf("after a still true answer about the later change alone it stands %+v; want needs review from %s", standing, base)
	}
	latest, err := c.Record.Latest()
	if err != nil {
		t.Fatal(err)
	}
	moves, err := HeaderMoves(context.Background(), c.Git, documents, documents, small, latest)
	if err != nil {
		t.Fatal(err)
	}
	for _, move := range moves {
		if move.DocumentID == "queue" && move.To != base {
			t.Fatalf("the weekly header landing moves checked_at to %s on an answer that did not see the change from %s", move.To, base)
		}
	}

	// One that saw the change from the starting point clears it.
	whole := later
	whole.ID, whole.From, whole.At = "document-check-whole", base, at.Add(2*time.Minute)
	if err := c.Record.Append(whole); err != nil {
		t.Fatal(err)
	}
	if standing = standOf(t, c, small, documents); standing.State != doccoverage.StateCurrent || standing.CheckedAt != small {
		t.Fatalf("after a still true answer from %s it stands %+v; want current at %s", base, standing, small)
	}
}

// A person's check whose change is over the 32 KiB it sends records nothing,
// says a round checks the document in parts, and leaves the starting point
// where it was (point 4).
func TestAPersonsCheckThatSendsNothingLeavesTheStartingPointWhereItWas(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	base := repo.commit(map[string]string{"docs/designs/queue.md": "# The queue\nIt orders by age.\n", "internal/queue/keep.go": "keep\n"})
	head := repo.commit(map[string]string{"internal/queue/a.go": strings.Repeat("a\n", 16<<10)})
	documents := []doccoverage.Document{{ID: "queue", Kind: "design", Title: "The queue", Path: "docs/designs/queue.md", Covers: []string{"internal/queue"}, CheckedAt: base, Built: "built"}}
	ask := &asker{reply: `{"answer": "still true", "why": "fine"}`}
	c := checker(t, repo, ask, documents)

	_, err := c.CheckOne(context.Background(), "queue")
	if !errors.Is(err, ErrWaitsForRound) || !strings.Contains(err.Error(), "nothing was recorded") || !strings.Contains(err.Error(), "in parts") {
		t.Fatalf("CheckOne() error = %v; want it to say nothing was recorded and a round checks it in parts", err)
	}
	if len(ask.asked) != 0 {
		t.Fatalf("asked %d; want nothing sent", len(ask.asked))
	}
	checks, err := c.Record.List()
	if err != nil || len(checks) != 0 {
		t.Fatalf("record = %+v, %v; want nothing recorded", checks, err)
	}
	if standing := standOf(t, c, head, documents); standing.CheckedAt != base || !standing.Behind() {
		t.Fatalf("it stands %+v; want behind the code from %s", standing, base)
	}
}

// A line written before checks recorded where their change started takes its
// starting point, when read, from the latest earlier check of the document
// that sent something, else from the header's checked_at, else the covered
// files whole; and a still true answer after it, which does not say where its
// change started, does not clear the document (point 6).
func TestAnOldLineWithNoStartingPointTakesItFromTheEarlierCheck(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	header := repo.commit(map[string]string{"docs/designs/queue.md": "# The queue\n", "internal/queue/keep.go": "keep\n"})
	sent := repo.commit(map[string]string{"internal/queue/keep.go": "kept\n"})
	tooLarge := repo.commit(map[string]string{"internal/queue/keep.go": "kept again\n"})
	later := repo.commit(map[string]string{"internal/queue/keep.go": "kept once more\n"})
	document := doccoverage.Document{ID: "queue", Kind: "design", Path: "docs/designs/queue.md", Covers: []string{"internal/queue"}, CheckedAt: header, Built: "built"}
	// The lines as a build from before this change wrote them: no from, and
	// no mark that something was too large.
	earlier := Check{ID: "c1", DocumentID: "queue", Commit: sent, At: at, Answer: doccoverage.AnswerStillTrue, Spent: true}
	nothing := Check{ID: "c2", DocumentID: "queue", Commit: tooLarge, At: at.Add(time.Hour), Answer: doccoverage.AnswerCannotTell, Reason: "the change is too large to send, so nothing was sent"}
	after := Check{ID: "c3", DocumentID: "queue", Commit: later, At: at.Add(2 * time.Hour), Answer: doccoverage.AnswerStillTrue, Spent: true}

	stand := func(checks ...Check) doccoverage.Standing {
		t.Helper()
		standings, err := doccoverage.Stand(context.Background(), repo.reader(), []doccoverage.Document{document}, later, Latest(checks))
		if err != nil || len(standings) != 1 {
			t.Fatalf("Stand() = %+v, %v", standings, err)
		}
		return standings[0]
	}

	if result := Latest([]Check{earlier, nothing})["queue"]; !result.SentNothing || result.From != sent {
		t.Fatalf("Latest() = %+v; want a check that sent nothing, starting from %s", result, sent)
	}
	if standing := stand(earlier, nothing); standing.State != doccoverage.StateNeedsReview || standing.CheckedAt != sent || len(standing.Changes) != 2 {
		t.Fatalf("with an earlier check it stands %+v; want needs review from %s, two commits behind", standing, sent)
	}
	if standing := stand(nothing); standing.CheckedAt != header || len(standing.Changes) != 3 {
		t.Fatalf("with no earlier check it stands %+v; want needs review from the header's %s", standing, header)
	}
	withoutHeader := document
	withoutHeader.CheckedAt = ""
	standings, err := doccoverage.Stand(context.Background(), repo.reader(), []doccoverage.Document{withoutHeader}, later, Latest([]Check{nothing}))
	if err != nil || len(standings) != 1 {
		t.Fatalf("Stand() = %+v, %v", standings, err)
	}
	if from, whole := standings[0].Evidence(); !whole || from != "" || standings[0].State != doccoverage.StateNeedsReview {
		t.Fatalf("with no earlier check and no header it stands %+v; want the covered files whole", standings[0])
	}

	if standing := stand(earlier, nothing, after); standing.State != doccoverage.StateNeedsReview || standing.CheckedAt != sent {
		t.Fatalf("after an old still true answer it stands %+v; want needs review from %s", standing, sent)
	}
	if standing := stand(earlier, after); standing.State != doccoverage.StateCurrent || standing.CheckedAt != later {
		t.Fatalf("with no check that sent nothing it stands %+v; want current at %s", standing, later)
	}
}

// A starting point a check that sent nothing left stays owed by every later
// check until one saw everything since it: two still true answers in a row,
// each about a change later than the starting point, do not clear the
// document, whether the lines say where their change started or, as lines
// written before this change, do not.
func TestTwoStillTrueChecksOfLaterChangesDoNotClearADocumentRecordedAsTooLarge(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	header := repo.commit(map[string]string{"docs/designs/queue.md": "# The queue\n", "internal/queue/keep.go": "keep\n"})
	sent := repo.commit(map[string]string{"internal/queue/keep.go": "kept\n"})
	large := repo.commit(map[string]string{"internal/queue/keep.go": "kept again\n"})
	first := repo.commit(map[string]string{"internal/queue/keep.go": "kept once more\n"})
	second := repo.commit(map[string]string{"internal/queue/keep.go": "kept at last\n"})
	document := doccoverage.Document{ID: "queue", Kind: "design", Path: "docs/designs/queue.md", Covers: []string{"internal/queue"}, CheckedAt: header, Built: "built"}
	stand := func(checks ...Check) doccoverage.Standing {
		t.Helper()
		standings, err := doccoverage.Stand(context.Background(), repo.reader(), []doccoverage.Document{document}, second, Latest(checks))
		if err != nil || len(standings) != 1 {
			t.Fatalf("Stand() = %+v, %v", standings, err)
		}
		return standings[0]
	}
	earlier := Check{ID: "c1", DocumentID: "queue", Commit: sent, At: at, Answer: doccoverage.AnswerStillTrue, Spent: true}

	// Lines as a build from before this change wrote them.
	oldNothing := Check{ID: "c2", DocumentID: "queue", Commit: large, At: at.Add(time.Hour), Answer: doccoverage.AnswerCannotTell, Reason: "too large, so nothing was sent"}
	oldFirst := Check{ID: "c3", DocumentID: "queue", Commit: first, At: at.Add(2 * time.Hour), Answer: doccoverage.AnswerStillTrue, Spent: true}
	oldSecond := Check{ID: "c4", DocumentID: "queue", Commit: second, At: at.Add(3 * time.Hour), Answer: doccoverage.AnswerStillTrue, Spent: true}
	if standing := stand(earlier, oldNothing, oldFirst, oldSecond); standing.State != doccoverage.StateNeedsReview || standing.CheckedAt != sent {
		t.Fatalf("after two old still true answers it stands %+v; want needs review from %s", standing, sent)
	}

	// Lines that say where their change started, each after the starting point.
	nothing := Check{ID: "c2", DocumentID: "queue", Commit: large, From: sent, TooLarge: true, At: at.Add(time.Hour), Answer: doccoverage.AnswerCannotTell, Reason: "too large"}
	laterFirst := Check{ID: "c3", DocumentID: "queue", Commit: first, From: large, At: at.Add(2 * time.Hour), Answer: doccoverage.AnswerStillTrue, Spent: true}
	laterSecond := Check{ID: "c4", DocumentID: "queue", Commit: second, From: first, At: at.Add(3 * time.Hour), Answer: doccoverage.AnswerStillTrue, Spent: true}
	if standing := stand(earlier, nothing, laterFirst, laterSecond); standing.State != doccoverage.StateNeedsReview || standing.CheckedAt != sent ||
		!strings.Contains(standing.Finding, "later change only") {
		t.Fatalf("after two still true answers about later changes it stands %+v; want needs review from %s", standing, sent)
	}

	// Once one check starts at the starting point, the checks after it owe
	// nothing.
	fromStart := laterFirst
	fromStart.From = sent
	if standing := stand(earlier, nothing, fromStart, laterSecond); standing.State != doccoverage.StateCurrent || standing.CheckedAt != second {
		t.Fatalf("after a check from %s and one after it, it stands %+v; want current at %s", sent, standing, second)
	}
}

// standOf is where the one document stands at head, as the record holds its
// checks.
func standOf(t *testing.T, c Checker, head string, documents []doccoverage.Document) doccoverage.Standing {
	t.Helper()
	latest, err := c.Record.Latest()
	if err != nil {
		t.Fatal(err)
	}
	standings, err := doccoverage.Stand(context.Background(), c.Git, documents, head, latest)
	if err != nil || len(standings) != 1 {
		t.Fatalf("Stand() = %+v, %v", standings, err)
	}
	return standings[0]
}
