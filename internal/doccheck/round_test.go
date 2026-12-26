package doccheck

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
)

// commitAt commits files with the commit's time set to when, so documents
// that fell behind at different landings are told apart by time.
func (r repository) commitAt(files map[string]string, when time.Time) string {
	r.t.Helper()
	stamp := when.Format(time.RFC3339)
	r.t.Setenv("GIT_COMMITTER_DATE", stamp)
	r.t.Setenv("GIT_AUTHOR_DATE", stamp)
	return r.commit(files)
}

// manyDocuments is count designs covering internal, each last checked at
// base, so a change to internal puts every one of them behind the code.
func manyDocuments(count int, base string) (map[string]string, []doccoverage.Document) {
	files := map[string]string{}
	var documents []doccoverage.Document
	for index := 0; index < count; index++ {
		name := fmt.Sprintf("d%02d", index)
		path := "docs/designs/" + name + ".md"
		files[path] = "# " + name + "\n"
		documents = append(documents, doccoverage.Document{ID: name, Kind: "design", Path: path, Covers: []string{"internal"}, CheckedAt: base})
	}
	return files, documents
}

// The commits' times are set with t.Setenv, so these tests do not run in
// parallel.

func TestADocumentPassedOverByAFullRoundIsCheckedByTheNextAgainstBothLandings(t *testing.T) {
	repo := newRepository(t)
	start := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	files, _ := manyDocuments(MaxChecksPerRound+1, "")
	files["internal/a.go"] = "one\n"
	base := repo.commitAt(files, start)
	_, documents := manyDocuments(MaxChecksPerRound+1, base)
	first := repo.commitAt(map[string]string{"internal/a.go": "two\n"}, start.Add(time.Hour))
	ask := &asker{reply: `{"answer": "still true", "why": "fine"}`}
	c := checker(t, repo, ask, documents)

	checks, err := c.CheckRound(context.Background(), first, []string{first})
	if err != nil || len(checks) != MaxChecksPerRound {
		t.Fatalf("first round = %d checks, %v; want the round's limit", len(checks), err)
	}
	passedOver := documents[MaxChecksPerRound].ID
	for _, check := range checks {
		if check.DocumentID == passedOver {
			t.Fatalf("the first round checked %s, last by path among documents behind together", passedOver)
		}
	}

	second := repo.commitAt(map[string]string{"internal/a.go": "three\n"}, start.Add(2*time.Hour))
	ask.asked = nil
	checks, err = c.CheckRound(context.Background(), second, []string{second})
	if err != nil || len(checks) != MaxChecksPerRound {
		t.Fatalf("second round = %d checks, %v", len(checks), err)
	}
	// The document passed over has been behind longest, so it goes first, and
	// is handed everything that changed since its last check at base.
	if checks[0].DocumentID != passedOver || checks[0].Commit != second {
		t.Fatalf("second round began with %+v; want %s", checks[0], passedOver)
	}
	prompt := ask.asked[0].Prompt
	if !strings.Contains(prompt, "-one") || !strings.Contains(prompt, "+three") || !strings.Contains(prompt, "from "+short(base)) {
		t.Fatalf("prompt = %q; want the change from both landings since its last check", prompt)
	}
	// The others are handed only what changed since the first round checked
	// them.
	if later := ask.asked[1].Prompt; !strings.Contains(later, "-two") || strings.Contains(later, "-one") {
		t.Fatalf("prompt = %q; want only the change since the first round", later)
	}
}

func TestThreeLandingsFoundAtOneLookCostOneCheckForEachDocument(t *testing.T) {
	repo := newRepository(t)
	start := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	base := repo.commitAt(map[string]string{"internal/a.go": "one\n", "docs/designs/a.md": "# A\n", "docs/parts/b.md": "# B\n"}, start)
	var landings []string
	for index, text := range []string{"two", "three", "four"} {
		landings = append(landings, repo.commitAt(map[string]string{"internal/a.go": text + "\n"}, start.Add(time.Duration(index+1)*time.Minute)))
	}
	documents := []doccoverage.Document{
		{ID: "a", Kind: "design", Path: "docs/designs/a.md", Covers: []string{"internal"}, CheckedAt: base},
		{ID: "b", Kind: "part", Path: "docs/parts/b.md", Covers: []string{"internal"}, CheckedAt: base},
	}
	ask := &asker{reply: `{"answer": "still true", "why": "fine"}`}
	checks, err := checker(t, repo, ask, documents).CheckRound(context.Background(), landings[2], landings)
	if err != nil || len(checks) != 2 || len(ask.asked) != 2 {
		t.Fatalf("checks = %+v, asked %d, %v; want one check of each document", checks, len(ask.asked), err)
	}
	// Behind at the same commit, the part description goes before the design.
	if checks[0].DocumentID != "b" || checks[1].DocumentID != "a" {
		t.Fatalf("order = %s, %s; want the part description first", checks[0].DocumentID, checks[1].DocumentID)
	}
	if prompt := ask.asked[0].Prompt; !strings.Contains(prompt, "-one") || !strings.Contains(prompt, "+four") {
		t.Fatalf("prompt = %q; want the change from all three landings", prompt)
	}
}

func TestARoundChecksLongestBehindFirstThenByKindThenByPath(t *testing.T) {
	t.Parallel()

	early, late := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC), time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)
	behind := []behindDocument{
		{Document: doccoverage.Document{ID: "guide", Kind: "guide", Path: "docs/guides/a.md"}, Since: late},
		{Document: doccoverage.Document{ID: "other", Kind: "invariant", Path: "docs/decisions/invariants/a.md"}, Since: late},
		{Document: doccoverage.Document{ID: "design-z", Kind: "design", Path: "docs/designs/z.md"}, Since: late},
		{Document: doccoverage.Document{ID: "spec", Kind: "specification", Path: "docs/designs/b.md"}, Since: late},
		{Document: doccoverage.Document{ID: "decision", Kind: "decision", Path: "docs/decisions/a.md"}, Since: late},
		{Document: doccoverage.Document{ID: "part", Kind: "part", Path: "docs/parts/z.md"}, Since: late},
		{Document: doccoverage.Document{ID: "old-guide", Kind: "guide", Path: "docs/guides/z.md"}, Since: early},
	}
	roundOrder(behind)
	var got []string
	for _, each := range behind {
		got = append(got, each.Document.ID)
	}
	want := "old-guide,part,spec,design-z,decision,guide,other"
	if strings.Join(got, ",") != want {
		t.Fatalf("order = %s, want %s", strings.Join(got, ","), want)
	}
}

func TestAContradictionQuestionNeverTakesACheckCall(t *testing.T) {
	repo := newRepository(t)
	start := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	files, _ := manyDocuments(MaxChecksPerRound+2, "")
	files["internal/a.go"] = "one\n"
	files["docs/overview.md"] = "# Overview\n"
	files["docs/designs/child.md"] = "# Child\n"
	base := repo.commitAt(files, start)
	_, documents := manyDocuments(MaxChecksPerRound+2, base)
	documents = append(documents,
		doccoverage.Document{ID: "overview", Kind: "overview", Path: "docs/overview.md"},
		doccoverage.Document{ID: "child", Kind: "design", Path: "docs/designs/child.md", Parent: "overview"},
	)
	landing := repo.commitAt(map[string]string{"internal/a.go": "two\n", "docs/designs/child.md": "# Child, revised\n"}, start.Add(time.Hour))
	ask := &asker{reply: `{"answer": "still true", "why": "fine", "contradictions": []}`}
	checks, err := checker(t, repo, ask, documents).CheckRound(context.Background(), landing, []string{landing})
	if err != nil {
		t.Fatal(err)
	}
	questions, againstCode := 0, 0
	for _, check := range checks {
		if check.Contradiction != nil {
			questions++
		} else {
			againstCode++
		}
	}
	if questions != 1 || againstCode != MaxChecksPerRound || len(ask.asked) != MaxChecksPerRound+1 {
		t.Fatalf("questions = %d, checks against the code = %d, asked %d; want one question beside a full round", questions, againstCode, len(ask.asked))
	}
}

func TestARoundStopsAtTheReserveKeptForTheDailyPass(t *testing.T) {
	repo := newRepository(t)
	start := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	files, _ := manyDocuments(10, "")
	files["internal/a.go"] = "one\n"
	base := repo.commitAt(files, start)
	_, documents := manyDocuments(10, base)
	landing := repo.commitAt(map[string]string{"internal/a.go": "two\n"}, start.Add(time.Hour))

	for _, each := range []struct {
		name  string
		week  Budget
		calls int
	}{
		// Each call costs a cent: from 29.5 cents left of a dollar, four calls
		// leave 25.5 cents, and the fifth takes it below the quarter kept.
		{"stops at the quarter", Budget{LimitUSD: 1, SpentUSD: 0.705}, 5},
		{"below the quarter already", Budget{LimitUSD: 4, SpentUSD: 3.01}, 0},
		{"an unlimited week keeps no reserve", Budget{Unlimited: true, SpentUSD: 100}, 10},
	} {
		ask := &asker{reply: `{"answer": "still true", "why": "fine"}`}
		c := checker(t, repo, ask, documents)
		week := each.week
		c.Budget = func() (Budget, error) { return week, nil }
		checks, err := c.CheckRound(context.Background(), landing, []string{landing})
		if err != nil || len(checks) != each.calls || len(ask.asked) != each.calls {
			t.Errorf("%s: checks = %d, asked %d, %v; want %d", each.name, len(checks), len(ask.asked), err, each.calls)
		}
	}
	if !(Budget{LimitUSD: 4, SpentUSD: 3.01}).Reserved() || (Budget{LimitUSD: 4, SpentUSD: 2.9}).Reserved() || (Budget{Unlimited: true}).Reserved() {
		t.Fatal("Reserved() does not keep a quarter of a limited week")
	}
}

func TestADocumentFoundUntrueIsNotCheckedAgainByARound(t *testing.T) {
	repo := newRepository(t)
	start := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	base := repo.commitAt(map[string]string{"internal/a.go": "one\n", "docs/designs/a.md": "# A\n"}, start)
	first := repo.commitAt(map[string]string{"internal/a.go": "two\n"}, start.Add(time.Hour))
	documents := []doccoverage.Document{{ID: "a", Kind: "design", Path: "docs/designs/a.md", Covers: []string{"internal"}, CheckedAt: base}}
	ask := &asker{reply: `{"answer": "untrue", "why": "it says one"}`}
	c := checker(t, repo, ask, documents)
	if checks, err := c.CheckRound(context.Background(), first, []string{first}); err != nil || len(checks) != 1 {
		t.Fatalf("first round = %+v, %v", checks, err)
	}
	second := repo.commitAt(map[string]string{"internal/a.go": "three\n"}, start.Add(2*time.Hour))
	if checks, err := c.CheckRound(context.Background(), second, []string{second}); err != nil || len(checks) != 0 || len(ask.asked) != 1 {
		t.Fatalf("second round = %+v, asked %d, %v; the daily pass takes an untrue document to a writing turn", checks, len(ask.asked), err)
	}
}

func TestTheWatchMakesARoundAtStartAndOnceAnHourWithNothingLanded(t *testing.T) {
	repo := newRepository(t)
	start := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	base := repo.commitAt(map[string]string{"internal/a.go": "one\n", "docs/designs/a.md": "# A\n"}, start)
	documents := []doccoverage.Document{{ID: "a", Kind: "design", Path: "docs/designs/a.md", Covers: []string{"internal"}, CheckedAt: base}}
	ask := &asker{reply: `{"answer": "still true", "why": "fine"}`}
	c := checker(t, repo, ask, documents)
	var mu sync.Mutex
	rounds := 0
	watch := &Watch{Git: repo.reader(), Every: time.Nanosecond, Kept: c.Record, Checker: func() (Checker, error) {
		mu.Lock()
		defer mu.Unlock()
		rounds++
		return c, nil
	}}
	// The document fell behind while the harness was down; its kept landing
	// is where the branch stood before.
	if err := c.Record.KeepLanding(base, at); err != nil {
		t.Fatal(err)
	}
	head := repo.commitAt(map[string]string{"internal/a.go": "two\n"}, start.Add(time.Hour))
	ctx := context.Background()
	count := func() int {
		mu.Lock()
		defer mu.Unlock()
		return rounds
	}

	watch.Look(ctx, at)
	waitForChecks(t, watch)
	if count() != 1 || len(ask.asked) != 1 {
		t.Fatalf("rounds = %d, asked %d at the first look; want one round checking the document behind", count(), len(ask.asked))
	}
	watch.Look(ctx, at.Add(30*time.Minute))
	waitForChecks(t, watch)
	if count() != 1 {
		t.Fatalf("rounds = %d after half an hour with nothing landed; want no new round", count())
	}
	watch.Look(ctx, at.Add(61*time.Minute))
	waitForChecks(t, watch)
	if count() != 2 {
		t.Fatalf("rounds = %d after an hour with nothing landed; want a second round", count())
	}
	if kept, _, err := c.Record.LastLanding(); err != nil || kept != head {
		t.Fatalf("LastLanding() = %q, %v; want %s", kept, err, head)
	}
}
