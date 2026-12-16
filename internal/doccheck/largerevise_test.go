package doccheck

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
)

// largePass is the scheduled pass over one large document, docs/designs/
// queue.md, whose covered code changed after it was last checked.
func largePass(t *testing.T, text string, ask Asker, week Budget) (UpkeepPass, *writer, string) {
	t.Helper()
	repo := newRepository(t)
	base := repo.commit(map[string]string{"internal/queue/order.go": "one\n", "docs/designs/queue.md": text})
	head := repo.commit(map[string]string{"internal/queue/order.go": "two\n"})
	documents := []doccoverage.Document{{ID: "queue", Kind: "design", Title: "The queue", Path: "docs/designs/queue.md", Covers: []string{"internal/queue"}, CheckedAt: base, Built: "built"}}
	record, err := NewRecord(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	write := &writer{free: 8, answer: wroteRevision()}
	return UpkeepPass{
		Git:       repo.reader(),
		Documents: func() ([]doccoverage.Document, error) { return documents, nil },
		Asker:     ask, Writer: write, Record: record,
		Budget: func() (Budget, error) { return week, nil },
		Now:    func() time.Time { return at },
	}, write, head
}

// A document over 64 KiB found untrue is revised: the writing turn is handed
// the part the check found untrue, not the whole document, and the headings
// in it a one-section revision may name. Its turn counts against the week's
// budget as a small document's does, and the part found is kept with the
// check, so a later pass that goes straight to a turn hands the same part.
func TestALargeDocumentFoundUntrueIsRevisedOneSectionAtATime(t *testing.T) {
	t.Parallel()

	text := largeDocument()
	ask := &partAsker{replies: map[int]string{2: `{"answer": "untrue", "why": "Recovery no longer retries."}`}}
	pass, write, head := largePass(t, text, ask, Budget{LimitUSD: 10})

	result, err := pass.Run(context.Background())
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(ask.asked) != 2 || len(result.Settled) != 1 || len(write.asked) != 1 || len(result.Written) != 1 || len(result.Unrevised) != 0 {
		t.Fatalf("result = %+v; asked %d, wrote %d; want both parts checked and one writing turn", result, len(ask.asked), len(write.asked))
	}
	settled := result.Settled[0]
	if settled.Part == nil || settled.Part.Index != 2 || settled.Part.Count != 2 || settled.Part.First != "Recovery" {
		t.Fatalf("the check keeps part %+v; want part 2 of 2, \"Recovery\"", settled.Part)
	}
	request := write.asked[0]
	if request.Head != head || request.Part == nil || request.Part.Index != 2 || !slices.Equal(request.Part.Sections, []string{"Recovery"}) {
		t.Fatalf("the writing turn was handed part %+v", request.Part)
	}
	if !strings.Contains(request.Part.Text, "## Recovery") || strings.Contains(request.Part.Text, "## Ordering") || !strings.Contains(request.Finding, "Recovery no longer retries.") {
		t.Fatalf("the writing turn was handed %d bytes of part and finding %q", len(request.Part.Text), request.Finding)
	}
	if spent := result.Budget.SpentUSD; spent < 0.219 || spent > 0.221 {
		t.Fatalf("spent = %v, want the two parts' $0.02 and the turn's $0.20", spent)
	}

	// Already found untrue in part 1, with nothing changed since: no check is
	// made, and the turn is handed part 1, where "The queue" is not a section
	// it may name, because that section runs on into part 2.
	pass, write, head = largePass(t, text, ask, Budget{Unlimited: true})
	ask.asked = nil
	part := &CheckedPart{Index: 1, Count: 2, First: "", Last: "Landing"}
	if err := pass.Record.Append(Check{ID: "document-check-1", DocumentID: "queue", Path: "docs/designs/queue.md", Commit: head, At: at.Add(-1), Answer: doccoverage.AnswerUntrue, Reason: "landing changed", Part: part}); err != nil {
		t.Fatal(err)
	}
	if _, err := pass.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(ask.asked) != 0 || len(write.asked) != 1 || write.asked[0].Part == nil || !slices.Equal(write.asked[0].Part.Sections, []string{"Ordering", "Landing"}) {
		t.Fatalf("asked %d, handed %+v; want no check and part 1 with Ordering and Landing to name", len(ask.asked), write.asked)
	}
}

// A large document found untrue by a check that does not say in which part
// is checked again section by section before it is written, so the turn is
// still handed only the part found untrue.
func TestALargeDocumentWithNoPartNamedIsCheckedAgainFirst(t *testing.T) {
	t.Parallel()

	ask := &partAsker{replies: map[int]string{1: `{"answer": "untrue", "why": "Ordering changed."}`}}
	pass, write, head := largePass(t, largeDocument(), ask, Budget{Unlimited: true})
	if err := pass.Record.Append(Check{ID: "document-check-1", DocumentID: "queue", Path: "docs/designs/queue.md", Commit: head, At: at.Add(-1), Answer: doccoverage.AnswerUntrue, Reason: "something changed"}); err != nil {
		t.Fatal(err)
	}
	if _, err := pass.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(ask.asked) != 1 || len(write.asked) != 1 || write.asked[0].Part == nil || write.asked[0].Part.Index != 1 {
		t.Fatalf("asked %d, handed %+v; want part 1 checked and handed", len(ask.asked), write.asked)
	}
}

// With the week's budget spent, a large document found untrue waits as a
// small one does: no turn, and it is counted as waiting.
func TestALargeDocumentWaitsForTheBudgetAsASmallOneDoes(t *testing.T) {
	t.Parallel()

	pass, write, head := largePass(t, largeDocument(), &partAsker{}, Budget{LimitUSD: 5, SpentUSD: 5})
	if err := pass.Record.Append(Check{ID: "document-check-1", DocumentID: "queue", Path: "docs/designs/queue.md", Commit: head, At: at.Add(-1), Answer: doccoverage.AnswerUntrue, Reason: "recovery changed", Part: &CheckedPart{Index: 2, Count: 2, First: "Recovery", Last: "Recovery"}}); err != nil {
		t.Fatal(err)
	}
	result, err := pass.Run(context.Background())
	if err != nil || len(write.asked) != 0 || result.Waiting != 1 || len(result.Unrevised) != 0 {
		t.Fatalf("Run() = %+v, %v; wrote %d; want it waiting for the budget", result, err, len(write.asked))
	}
}

// A large document one of whose sections alone is over 64 KiB cannot be
// revised a section at a time: no turn is taken, and it stays at needs update
// with that reason in plain words, which a later pass does not repeat.
func TestALargeDocumentWithASectionTooLargeStaysDueWithTheReason(t *testing.T) {
	t.Parallel()

	text := "---\nid: queue\nkind: design\n---\n# The queue\n\nIt orders by age.\n\n## Big\n\n" + strings.Repeat("x", MaxDocumentBytes) + "\n"
	ask := &partAsker{}
	pass, write, head := largePass(t, text, ask, Budget{Unlimited: true})
	if err := pass.Record.Append(Check{ID: "document-check-1", DocumentID: "queue", Path: "docs/designs/queue.md", Commit: head, At: at.Add(-1), Answer: doccoverage.AnswerUntrue, Reason: "the order changed"}); err != nil {
		t.Fatal(err)
	}
	result, err := pass.Run(context.Background())
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(ask.asked) != 0 || len(write.asked) != 0 || len(result.Unrevised) != 1 || result.Left != 1 {
		t.Fatalf("result = %+v; asked %d, wrote %d; want it recorded as not revisable", result, len(ask.asked), len(write.asked))
	}
	unrevised := result.Unrevised[0]
	if unrevised.Spent || unrevised.Answer != doccoverage.AnswerUntrue || !strings.Contains(unrevised.Reason, `its section "Big" alone is 64 KiB`) || !strings.Contains(unrevised.Reason, "the order changed") {
		t.Fatalf("unrevised = %+v", unrevised)
	}

	latest, err := pass.Record.Latest()
	if err != nil {
		t.Fatal(err)
	}
	documents, _ := pass.Documents()
	standings, err := doccoverage.Stand(context.Background(), pass.Git, documents, head, latest)
	if err != nil || len(standings) != 1 || standings[0].State != doccoverage.StateNeedsUpdate || !strings.Contains(standings[0].Finding, `its section "Big" alone`) {
		t.Fatalf("standings = %+v, %v; want it still due with the reason", standings, err)
	}

	again, err := pass.Run(context.Background())
	if err != nil || len(again.Unrevised) != 0 || again.Left != 1 || len(write.asked) != 0 {
		t.Fatalf("second pass = %+v, %v; want it left as it was", again, err)
	}
}

// revisePart says why where there is no one part to hand a turn: a check
// that names no part, or a part with no heading whose section ends inside it.
func TestRevisePartSaysWhyItHasNoPart(t *testing.T) {
	t.Parallel()

	if part, why := revisePart(largeDocument(), nil, nil); part != nil || !strings.Contains(why, "does not say which of its sections is untrue") {
		t.Fatalf("revisePart() = %+v, %q", part, why)
	}
	// The part found untrue is the text above the document's first heading,
	// which has no heading to name. A heading whose section runs on past its
	// part is left out too: "The queue" in the test above.
	filler := strings.Repeat("y", 40<<10)
	text := "Above.\n" + filler + "\n# Top\n\n" + filler + "\n"
	if part, why := revisePart(text, &CheckedPart{Index: 1, Count: 2, First: "", Last: ""}, nil); part != nil || !strings.Contains(why, "has no heading whose whole section lies inside it") {
		t.Fatalf("revisePart() = %+v, %q", part, why)
	}
}
