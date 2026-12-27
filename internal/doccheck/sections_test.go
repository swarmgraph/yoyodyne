package doccheck

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/budget"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
)

// partAsker answers each call by the part it asks about, still true where it
// holds no answer for that part, and remembers what it was asked.
type partAsker struct {
	mu      sync.Mutex
	replies map[int]string
	asked   []Request
}

func (a *partAsker) Ask(_ context.Context, permit budget.Permission, request Request) (Reply, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !permit.Granted() {
		return Reply{}, errors.New("not permitted")
	}
	a.asked = append(a.asked, request)
	reply, ok := a.replies[request.Part]
	if !ok {
		reply = `{"answer": "still true", "why": "fine"}`
	}
	return Reply{Text: reply, Model: "haiku", CostUSD: 0.01, CostKnown: true}, nil
}

// largeDocument is a design over MaxDocumentBytes in three sections of
// about 30 KiB, with frontmatter and a code fence holding a line that looks
// like a heading.
func largeDocument() string {
	filler := strings.Repeat("The queue orders changes by age and lands them one at a time.\n", 500)
	return "---\nid: queue\nkind: design\n---\n# The queue\n\nIt orders by age.\n\n```\n# not a heading\n```\n\n" +
		"## Ordering\n\n" + filler + "\n## Landing\n\n" + filler + "\n## Recovery\n\n" + filler
}

func TestALargeDocumentIsCutAtItsHeadingsIntoPartsThatFit(t *testing.T) {
	t.Parallel()

	text := largeDocument()
	if len(text) <= MaxDocumentBytes {
		t.Fatalf("the document is %d bytes, not over the %d a check is sent", len(text), MaxDocumentBytes)
	}
	parts, reason := splitDocument(text, MaxDocumentBytes)
	if reason != "" || len(parts) != 2 {
		t.Fatalf("splitDocument() = %d parts, %q; want two", len(parts), reason)
	}
	joined := ""
	for index, part := range parts {
		if len(part.Text) > MaxDocumentBytes || part.Index != index+1 || part.Count != 2 {
			t.Fatalf("part %d = %d bytes, %d of %d", index, len(part.Text), part.Index, part.Count)
		}
		joined += part.Text
	}
	if joined != text {
		t.Fatal("the parts joined are not the document")
	}
	// The frontmatter and the fenced line are not headings, so the first part
	// begins at the text above the first heading and the cut falls between
	// whole sections.
	if parts[0].First != "" || parts[0].Last != "Landing" || parts[1].First != "Recovery" || !strings.HasPrefix(parts[1].Text, "## Recovery") {
		t.Fatalf("parts run %q to %q, then %q to %q", parts[0].First, parts[0].Last, parts[1].First, parts[1].Last)
	}
	if note := parts[1].note(); !strings.Contains(note, "part 2 of 2") || !strings.Contains(note, `the section "Recovery"`) {
		t.Fatalf("note = %q", note)
	}

	small, reason := splitDocument("# Small\n", MaxDocumentBytes)
	if reason != "" || len(small) != 1 || !small[0].whole() || small[0].note() != "" {
		t.Fatalf("a small document = %+v, %q; want it whole", small, reason)
	}
	oneSection := "# Big\n\n" + strings.Repeat("x", MaxDocumentBytes) + "\n"
	if parts, reason := splitDocument(oneSection, MaxDocumentBytes); parts != nil || !strings.Contains(reason, `its section "Big" alone`) {
		t.Fatalf("one oversized section = %d parts, %q", len(parts), reason)
	}
	many := strings.Repeat("## Section\n\n"+strings.Repeat("y", MaxDocumentBytes-100)+"\n", MaxDocumentParts+1)
	if parts, reason := splitDocument(many, MaxDocumentBytes); parts != nil || !strings.Contains(reason, "more than the 4 one check may take") {
		t.Fatalf("too many parts = %d parts, %q", len(parts), reason)
	}
}

// A document over 64 KiB checked after a landing and found true in every part
// is recorded as still true at that landing, and the list of documents due
// then shows it as current, checked at that commit.
func TestALargeDocumentFoundTrueLeavesTheListAtTheCommitItWasCheckedAt(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	base := repo.commit(map[string]string{"internal/queue/order.go": "one\n", "docs/designs/queue.md": largeDocument()})
	landing := repo.commit(map[string]string{"internal/queue/order.go": "two\n"})
	document := doccoverage.Document{ID: "queue", Kind: "design", Title: "The queue", Path: "docs/designs/queue.md", Covers: []string{"internal/queue"}, CheckedAt: base, Built: "built"}
	ask := &partAsker{}
	record, err := NewRecord(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	c := Checker{
		Git: repo.reader(),
		Documents: func() ([]doccoverage.Document, []string, error) {
			return []doccoverage.Document{document}, []string{"docs/designs"}, nil
		},
		Asker: ask, Record: record, Now: func() time.Time { return at },
	}

	// Before the check, the document is behind the code and due, with why.
	before, err := doccoverage.Stand(context.Background(), repo.reader(), []doccoverage.Document{document}, landing, nil)
	if err != nil || len(before) != 1 || before[0].State != doccoverage.StateNeedsReview || !strings.Contains(before[0].Finding, "no check since") {
		t.Fatalf("before the check = %+v, %v", before, err)
	}

	checks, err := c.CheckLanding(context.Background(), landing)
	if err != nil || len(checks) != 1 {
		t.Fatalf("CheckLanding() = %+v, %v", checks, err)
	}
	check := checks[0]
	if check.Answer != doccoverage.AnswerStillTrue || !check.Spent || check.CostUSD != 0.02 || !check.CostKnown || check.Commit != landing ||
		!strings.Contains(check.Reason, "section by section in 2 parts") {
		t.Fatalf("check = %+v", check)
	}
	// Each part is its own call under the check's name, handed its part and
	// the change, and told which part it holds.
	if len(ask.asked) != 2 || ask.asked[0].Part != 1 || ask.asked[1].Part != 2 || ask.asked[0].ID != check.ID || ask.asked[1].ID != check.ID {
		t.Fatalf("asked = %+v", ask.asked)
	}
	if first, second := ask.asked[0].Prompt, ask.asked[1].Prompt; !strings.Contains(first, "part 1 of 2") || !strings.Contains(first, "It orders by age.") ||
		strings.Contains(first, "## Recovery") || !strings.Contains(second, "## Recovery") || !strings.Contains(second, "+two") {
		t.Fatal("a part's message does not hold its part, its place, and the change")
	}

	latest, err := record.Latest()
	if err != nil {
		t.Fatal(err)
	}
	after, err := doccoverage.Stand(context.Background(), repo.reader(), []doccoverage.Document{document}, landing, latest)
	if err != nil || len(after) != 1 || after[0].State != doccoverage.StateCurrent || after[0].CheckedAt != landing {
		t.Fatalf("after the check = %+v, %v", after, err)
	}
	if due := DueInOrder(after); len(due) != 0 {
		t.Fatalf("due = %+v; a document found true is not due", due)
	}
}

// One untrue part makes the document untrue, naming the part, and the parts
// after it are not paid for.
func TestOneUntruePartMakesALargeDocumentUntrue(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	repo.commit(map[string]string{"internal/queue/order.go": "one\n", "docs/designs/queue.md": largeDocument()})
	landing := repo.commit(map[string]string{"internal/queue/order.go": "two\n"})
	ask := &partAsker{replies: map[int]string{1: `{"answer": "untrue", "why": "It no longer orders by age."}`}}
	record, err := NewRecord(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	document := doccoverage.Document{ID: "queue", Path: "docs/designs/queue.md", Covers: []string{"internal/queue"}}
	c := Checker{
		Git: repo.reader(),
		Documents: func() ([]doccoverage.Document, []string, error) {
			return []doccoverage.Document{document}, []string{"docs/designs"}, nil
		},
		Asker: ask, Record: record, Now: func() time.Time { return at },
	}
	checks, err := c.CheckLanding(context.Background(), landing)
	if err != nil || len(checks) != 1 || checks[0].Answer != doccoverage.AnswerUntrue || len(ask.asked) != 1 ||
		!strings.Contains(checks[0].Reason, "part 1 of 2") || !strings.Contains(checks[0].Reason, "It no longer orders by age.") {
		t.Fatalf("checks = %+v, asked %d, %v", checks, len(ask.asked), err)
	}
}

// A large document that has not been checked whole stays listed as due, with
// the reason: one part that cannot tell leaves the document cannot tell, and
// one too large to cut into parts that fit is not sent at all.
func TestALargeDocumentNotCheckedWholeStaysDueWithTheReason(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	oneSection := "# Big\n\n" + strings.Repeat("x", MaxDocumentBytes) + "\n"
	base := repo.commit(map[string]string{"internal/queue/order.go": "one\n", "docs/designs/queue.md": largeDocument(), "docs/designs/big.md": oneSection})
	landing := repo.commit(map[string]string{"internal/queue/order.go": "two\n"})
	documents := []doccoverage.Document{
		{ID: "queue", Kind: "design", Path: "docs/designs/queue.md", Covers: []string{"internal/queue"}, CheckedAt: base, Built: "built"},
		{ID: "big", Kind: "design", Path: "docs/designs/big.md", Covers: []string{"internal/queue"}, CheckedAt: base, Built: "built"},
	}
	ask := &partAsker{replies: map[int]string{2: `{"answer": "cannot tell", "why": "The patch does not show the recovery code."}`}}
	record, err := NewRecord(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	c := Checker{
		Git:       repo.reader(),
		Documents: func() ([]doccoverage.Document, []string, error) { return documents, []string{"docs/designs"}, nil },
		Asker:     ask, Record: record, Now: func() time.Time { return at },
	}
	checks, err := c.CheckLanding(context.Background(), landing)
	if err != nil || len(checks) != 2 {
		t.Fatalf("CheckLanding() = %+v, %v", checks, err)
	}
	byID := map[string]Check{checks[0].DocumentID: checks[0], checks[1].DocumentID: checks[1]}
	if queue := byID["queue"]; queue.Answer != doccoverage.AnswerCannotTell || !queue.Spent || len(ask.asked) != 2 ||
		!strings.Contains(queue.Reason, "part 2 of 2") || !strings.Contains(queue.Reason, "recovery code") {
		t.Fatalf("queue check = %+v, asked %d", queue, len(ask.asked))
	}
	if big := byID["big"]; big.Answer != doccoverage.AnswerCannotTell || big.Spent || !strings.Contains(big.Reason, "nothing was sent") {
		t.Fatalf("big check = %+v", big)
	}

	latest, err := record.Latest()
	if err != nil {
		t.Fatal(err)
	}
	standings, err := doccoverage.Stand(context.Background(), repo.reader(), documents, landing, latest)
	if err != nil {
		t.Fatal(err)
	}
	due := DueInOrder(standings)
	if len(due) != 2 {
		t.Fatalf("due = %+v; want both documents", due)
	}
	for _, standing := range due {
		// The check that sent nothing leaves the large document's starting
		// point where it was, so it stays behind the code from its header.
		finding, from := "could not tell", landing
		if standing.Document.ID == "big" {
			finding, from = "sent nothing", standing.Document.CheckedAt
		}
		if standing.State != doccoverage.StateNeedsReview || !strings.Contains(standing.Finding, finding) || standing.CheckedAt != from {
			t.Fatalf("%s stands %+v", standing.Document.ID, standing)
		}
	}
	if big := byID["big"]; !big.TooLarge || big.From != base {
		t.Fatalf("big check records no mark or starting point: %+v", big)
	}
}

// The scheduled pass and a person's check settle a large document section by
// section too, each part one call counted against the pass's bound.
func TestThePassAndAPersonsCheckSettleALargeDocument(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	base := repo.commit(map[string]string{"internal/queue/order.go": "one\n", "docs/designs/queue.md": largeDocument()})
	head := repo.commit(map[string]string{"internal/queue/order.go": "two\n"})
	documents := []doccoverage.Document{{ID: "queue", Kind: "design", Path: "docs/designs/queue.md", Covers: []string{"internal/queue"}, CheckedAt: base, Built: "built"}}
	newRecord := func() *Record {
		record, err := NewRecord(t.TempDir(), "yoyodyne")
		if err != nil {
			t.Fatal(err)
		}
		return record
	}

	ask := &partAsker{}
	pass := UpkeepPass{
		Git:       repo.reader(),
		Documents: func() ([]doccoverage.Document, error) { return documents, nil },
		Asker:     ask, Record: newRecord(),
		Budget: func() (Budget, error) { return Budget{LimitUSD: 10}, nil },
		Now:    func() time.Time { return at },
	}
	result, err := pass.Run(context.Background())
	if err != nil || len(result.Settled) != 1 || result.Settled[0].Answer != doccoverage.AnswerStillTrue || !result.Settled[0].Scheduled || len(ask.asked) != 2 {
		t.Fatalf("pass = %+v, asked %d, %v", result, len(ask.asked), err)
	}
	if !strings.Contains(ask.asked[0].Prompt, "It is listed as needs review") {
		t.Fatal("the pass's part does not say what was last found")
	}

	ask = &partAsker{}
	c := Checker{
		Git:       repo.reader(),
		Documents: func() ([]doccoverage.Document, []string, error) { return documents, []string{"docs/designs"}, nil },
		Asker:     ask, Record: newRecord(), Now: func() time.Time { return at },
	}
	check, err := c.CheckOne(context.Background(), "queue")
	if err != nil || check.Answer != doccoverage.AnswerStillTrue || !check.ByPerson || check.Commit != head || len(ask.asked) != 2 {
		t.Fatalf("CheckOne() = %+v, asked %d, %v", check, len(ask.asked), err)
	}
}

// A round whose remaining calls cannot cover every part of a large document
// begins none of them, and records nothing for it.
func TestALargeDocumentIsNotBegunWhereTheRoundCannotFinishIt(t *testing.T) {
	t.Parallel()

	parts, _ := splitDocument(largeDocument(), MaxDocumentBytes)
	ask := &partAsker{}
	permit := func(calls int) (budget.Permission, bool) {
		decision := budget.Decide(budget.Spent{Turns: MaxChecksPerRound - 1 + calls}, budget.Limits{Turns: MaxChecksPerRound})
		return decision.Permission, decision.Permission.Granted()
	}
	got := askDocument(context.Background(), ask, "document-check-x", systemPrompt, parts, func(part documentPart) string { return part.Text }, permit, "failed: ")
	if !got.NoRoom || got.Calls != 0 || len(ask.asked) != 0 {
		t.Fatalf("askDocument() = %+v, asked %d; want nothing begun", got, len(ask.asked))
	}
}
