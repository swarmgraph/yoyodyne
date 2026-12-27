package doccheck

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func spendLine(at time.Time, phase runstate.SpendPhase, amount float64) runstate.Spend {
	return runstate.Spend{At: at, Phase: phase, Classification: runstate.SpendKnown, AmountUSD: amount}
}

// The week is Monday to Sunday in the zone given. Left unset, the budget is a
// tenth of the previous week's known spend; set, it is the configured figure;
// and with no spend recorded before this week it is unlimited. Only document
// upkeep counts against it.
func TestTheWeeklyBudgetIsATenthOfLastWeekUnlessConfigured(t *testing.T) {
	t.Parallel()

	zone := time.FixedZone("PST", -8*60*60)
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, zone) // a Wednesday
	monday := time.Date(2026, 11, 30, 0, 0, 0, 0, zone)
	lines := []runstate.Spend{
		spendLine(monday.Add(-10*24*time.Hour), runstate.SpendPhaseDevelopment, 999), // two weeks ago
		spendLine(monday.Add(-3*24*time.Hour), runstate.SpendPhaseDevelopment, 150),
		spendLine(monday.Add(-time.Hour), runstate.SpendPhaseReview, 50),
		spendLine(monday.Add(time.Hour), runstate.SpendPhaseDocumentUpkeep, 4),
		spendLine(monday.Add(2*time.Hour), runstate.SpendPhaseDevelopment, 70),
		{At: monday.Add(3 * time.Hour), Phase: runstate.SpendPhaseDocumentUpkeep, Classification: runstate.SpendUnknown},
	}

	week := WeekBudget(lines, nil, now, zone)
	if !week.WeekStart.Equal(monday) || !week.NextWeek.Equal(monday.AddDate(0, 0, 7)) {
		t.Fatalf("week = %s to %s", week.WeekStart, week.NextWeek)
	}
	if week.Unlimited || week.Configured || week.PreviousWeekUSD != 200 || week.LimitUSD != 20 || week.SpentUSD != 4 || week.Unpriced != 1 {
		t.Fatalf("budget = %+v, want a tenth of last week's $200 with $4 spent on upkeep", week)
	}
	if week.Spent() || week.Left() != 16 || !week.Covers(15) || week.Covers(17) || !week.Covers(0.2) {
		t.Fatalf("budget = %+v: left %v", week, week.Left())
	}

	set := 3.0
	if configured := WeekBudget(lines, &set, now, zone); !configured.Configured || !configured.Spent() || !strings.Contains(configured.Line(), "documents due wait until the next week begins") {
		t.Fatalf("configured budget = %+v, line %q", configured, configured.Line())
	}
	first := WeekBudget(lines[3:], nil, now, zone)
	if !first.Unlimited || first.Spent() || !first.Covers(1e9) || !strings.Contains(first.Line(), "no limit this week") {
		t.Fatalf("first week = %+v", first)
	}
	// Half a dollar left does not cover a document, because each is expected
	// to cost at least a dollar.
	if (Budget{LimitUSD: 10, SpentUSD: 9.5}).Covers(0) {
		t.Fatal("half a dollar left covered a document")
	}
}

// With the week's budget spent, no quick check is made after a landing, and
// nothing is recorded: the documents stay behind the code.
func TestNoQuickCheckIsMadeOnceTheBudgetIsSpent(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	repo.commit(map[string]string{"internal/queue/order.go": "one\n", "docs/designs/queue.md": "# The queue\n"})
	landing := repo.commit(map[string]string{"internal/queue/order.go": "two\n"})
	documents := []doccoverage.Document{{ID: "queue", Title: "The queue", Path: "docs/designs/queue.md", Covers: []string{"internal/queue"}}}
	ask := &asker{reply: `{"answer": "still true", "why": "fine"}`}
	c := checker(t, repo, ask, documents)
	c.Budget = func() (Budget, error) { return Budget{LimitUSD: 5, SpentUSD: 5}, nil }

	checks, err := c.CheckLanding(context.Background(), landing)
	if err != nil || len(checks) != 0 || len(ask.asked) != 0 {
		t.Fatalf("CheckLanding() = %+v, %v, asked %d; want nothing with the budget spent", checks, err, len(ask.asked))
	}

	c.Budget = func() (Budget, error) { return Budget{LimitUSD: 5, SpentUSD: 1}, nil }
	if checks, err := c.CheckLanding(context.Background(), landing); err != nil || len(checks) != 1 {
		t.Fatalf("CheckLanding() with budget left = %+v, %v", checks, err)
	}
}

func upkeepPass(t *testing.T, repo repository, ask *asker, documents []doccoverage.Document, week Budget) UpkeepPass {
	t.Helper()
	record, err := NewRecord(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	return UpkeepPass{
		Git:       repo.reader(),
		Documents: func() ([]doccoverage.Document, error) { return documents, nil },
		Asker:     ask,
		Record:    record,
		Budget:    func() (Budget, error) { return week, nil },
		Now:       func() time.Time { return at },
	}
}

// The pass settles a document behind the code against the code as it stands,
// and a still true answer clears it from the list. A document a quick check
// already found untrue, with nothing it covers changed since, is not asked
// again: the same answer would be paid for twice, and it waits for the
// architect's revision.
func TestTheScheduledPassSettlesDocumentsDueAndLeavesOnesFoundUntrue(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	base := repo.commit(map[string]string{
		"internal/queue/order.go": "one\n", "internal/lease/lease.go": "one\n",
		"docs/designs/queue.md": "# The queue\nIt orders by age.\n", "docs/designs/lease.md": "# The lease\nIt lasts one.\n",
	})
	landing := repo.commit(map[string]string{"internal/queue/order.go": "two\n", "internal/lease/lease.go": "two\n"})
	documents := []doccoverage.Document{
		{ID: "lease", Title: "The lease", Path: "docs/designs/lease.md", Covers: []string{"internal/lease"}, CheckedAt: base},
		{ID: "queue", Title: "The queue", Path: "docs/designs/queue.md", Covers: []string{"internal/queue"}, CheckedAt: base},
	}
	ask := &asker{reply: `{"answer": "still true", "why": "Nothing it says changed."}`}
	pass := upkeepPass(t, repo, ask, documents, Budget{Unlimited: true})
	if err := pass.Record.Append(Check{ID: "document-check-1", DocumentID: "queue", Path: "docs/designs/queue.md", Commit: landing, At: at.Add(-time.Hour), Answer: doccoverage.AnswerUntrue, Reason: "order changed", Spent: true, CostUSD: 0.01, CostKnown: true}); err != nil {
		t.Fatal(err)
	}

	result, err := pass.Run(context.Background())
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(result.Settled) != 1 || result.Settled[0].DocumentID != "lease" || result.Left != 1 || result.Waiting != 0 || len(ask.asked) != 1 {
		t.Fatalf("result = %+v, asked %d; want the lease settled and the queue left for the architect", result, len(ask.asked))
	}
	if settled := result.Settled[0]; !settled.Scheduled || settled.Commit != landing || settled.Answer != doccoverage.AnswerStillTrue || !settled.Spent {
		t.Fatalf("settled = %+v", settled)
	}
	if prompt := ask.asked[0].Prompt; !strings.Contains(prompt, "It lasts one.") || !strings.Contains(prompt, "+two") {
		t.Fatalf("prompt = %q", prompt)
	}
	latest, err := pass.Record.Latest()
	if err != nil {
		t.Fatal(err)
	}
	standings, err := doccoverage.Stand(context.Background(), repo.reader(), documents, landing, latest)
	if err != nil {
		t.Fatal(err)
	}
	for _, standing := range standings {
		want := doccoverage.StateCurrent
		if standing.Document.ID == "queue" {
			want = doccoverage.StateNeedsUpdate
		}
		if standing.State != want {
			t.Fatalf("%s is %s, want %s: %s", standing.Document.ID, standing.State, want, standing.Finding)
		}
	}

	// A second pass with nothing changed since asks nothing.
	again, err := pass.Run(context.Background())
	if err != nil || len(again.Settled) != 0 || len(ask.asked) != 1 {
		t.Fatalf("second pass = %+v, %v, asked %d", again, err, len(ask.asked))
	}
}

// A document a quick check could not tell about is asked again, handed the
// landing the check could not tell after.
func TestADocumentAQuickCheckCouldNotTellAboutIsAskedAgain(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	repo.commit(map[string]string{"internal/queue/order.go": "one\n", "docs/designs/queue.md": "# The queue\nIt orders by age.\n"})
	landing := repo.commit(map[string]string{"internal/queue/order.go": "two\n"})
	documents := []doccoverage.Document{{ID: "queue", Title: "The queue", Path: "docs/designs/queue.md", Covers: []string{"internal/queue"}}}
	ask := &asker{reply: `{"answer": "still true", "why": "fine"}`}
	pass := upkeepPass(t, repo, ask, documents, Budget{Unlimited: true})
	if err := pass.Record.Append(Check{ID: "document-check-1", DocumentID: "queue", Path: "docs/designs/queue.md", Commit: landing, At: at.Add(-time.Hour), Answer: doccoverage.AnswerCannotTell, Reason: "unclear", Spent: true}); err != nil {
		t.Fatal(err)
	}
	result, err := pass.Run(context.Background())
	if err != nil || len(result.Settled) != 1 || len(ask.asked) != 1 {
		t.Fatalf("Run() = %+v, %v", result, err)
	}
	if prompt := ask.asked[0].Prompt; !strings.Contains(prompt, "+two") || !strings.Contains(prompt, "unclear") {
		t.Fatalf("prompt = %q", prompt)
	}
}

// An untrue answer leaves the document at needs update with what the pass
// found, and a later pass does not spend on it again until its code changes.
func TestAnUntrueAnswerStaysOnTheListForTheArchitect(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	base := repo.commit(map[string]string{"internal/queue/order.go": "one\n", "docs/designs/queue.md": "# The queue\n"})
	head := repo.commit(map[string]string{"internal/queue/order.go": "two\n"})
	documents := []doccoverage.Document{{ID: "queue", Title: "The queue", Path: "docs/designs/queue.md", Covers: []string{"internal/queue"}, CheckedAt: base}}
	ask := &asker{reply: `{"answer": "untrue", "why": "It says one; the code says two."}`}
	pass := upkeepPass(t, repo, ask, documents, Budget{Unlimited: true})

	if _, err := pass.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	latest, _ := pass.Record.Latest()
	standings, err := doccoverage.Stand(context.Background(), repo.reader(), documents, head, latest)
	if err != nil || len(standings) != 1 {
		t.Fatalf("standings = %+v, %v", standings, err)
	}
	if got := standings[0]; got.State != doccoverage.StateNeedsUpdate || !strings.Contains(got.Finding, "the scheduled document pass") || !strings.Contains(got.Finding, "the code says two") {
		t.Fatalf("standing = %+v", got)
	}
	again, err := pass.Run(context.Background())
	if err != nil || len(again.Settled) != 0 || again.Left != 1 || len(ask.asked) != 1 {
		t.Fatalf("second pass = %+v, %v, asked %d; want it left for the architect", again, err, len(ask.asked))
	}
}

// With the budget spent the pass settles nothing and says how many documents
// due wait for the next week; with a little left it stops at the document the
// rest does not cover.
func TestTheScheduledPassStopsWhenTheBudgetDoesNotCoverTheNextDocument(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	base := repo.commit(map[string]string{"internal/a/a.go": "one\n", "internal/b/b.go": "one\n", "docs/designs/a.md": "# A\n", "docs/designs/b.md": "# B\n"})
	repo.commit(map[string]string{"internal/a/a.go": "two\n", "internal/b/b.go": "two\n"})
	documents := []doccoverage.Document{
		{ID: "a", Title: "A", Path: "docs/designs/a.md", Covers: []string{"internal/a"}, CheckedAt: base},
		{ID: "b", Title: "B", Path: "docs/designs/b.md", Covers: []string{"internal/b"}, CheckedAt: base},
	}
	ask := &asker{reply: `{"answer": "still true", "why": "fine"}`}

	spent := upkeepPass(t, repo, ask, documents, Budget{LimitUSD: 10, SpentUSD: 10})
	result, err := spent.Run(context.Background())
	if err != nil || len(result.Settled) != 0 || result.Waiting != 2 || len(ask.asked) != 0 {
		t.Fatalf("Run() with the budget spent = %+v, %v", result, err)
	}

	// A check is held to no floor of a dollar, only to something being left
	// that covers the document's last check: $0.015 left covers the first,
	// and once it cost $0.01 the $0.005 left still covers the second, never
	// checked before.
	little := upkeepPass(t, repo, ask, documents, Budget{LimitUSD: 10, SpentUSD: 9.985})
	result, err = little.Run(context.Background())
	if err != nil || len(result.Settled) != 2 {
		t.Fatalf("Run() with $0.015 left = %+v, %v", result, err)
	}
	tight := upkeepPass(t, repo, &asker{reply: `{"answer": "still true", "why": "fine"}`}, documents, Budget{LimitUSD: 10, SpentUSD: 9.995})
	result, err = tight.Run(context.Background())
	if err != nil || len(result.Settled) != 1 || result.Waiting != 1 {
		t.Fatalf("Run() with $0.005 left = %+v, %v; want one settled and one waiting", result, err)
	}
}

// The pass runs at most once a day, and when it last ran is read from the
// record, so a restart within the day does not run it again.
func TestThePassRunsOnceADayAcrossARestart(t *testing.T) {
	t.Parallel()

	record, err := NewRecord(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	if err := record.Append(Check{ID: "document-check-1", DocumentID: "a", Commit: "abc", At: at.Add(-2 * time.Hour), Answer: doccoverage.AnswerStillTrue, Scheduled: true}); err != nil {
		t.Fatal(err)
	}
	built := 0
	watch := &PassWatch{Record: record, Pass: func() (UpkeepPass, error) { built++; return UpkeepPass{}, context.Canceled }}
	watch.Look(context.Background(), at)
	if built != 0 {
		t.Fatalf("the pass was built %d time(s) two hours after the last one", built)
	}
	watch.Look(context.Background(), at.Add(23*time.Hour))
	if built != 1 {
		t.Fatalf("the pass was built %d time(s) a day after the last one", built)
	}
	watch.Look(context.Background(), at.Add(24*time.Hour))
	if built != 1 {
		t.Fatalf("the pass was built %d time(s) an hour after the last attempt", built)
	}
}
