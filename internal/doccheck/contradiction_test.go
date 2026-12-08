package doccheck

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
)

func TestALandedDocumentContradictingItsParentMarksItNeedsUpdateWithBothPassages(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	repo.commit(map[string]string{
		"docs/overview.md":       "# Overview\nRuns land through the merge queue.\n",
		"docs/designs/queue.md":  "# The queue\nRuns land through the merge queue.\n",
		"docs/parts/queue.md":    "# Queue part\nIt orders by age.\n",
		"internal/queue/main.go": "one\n",
	})
	landing := repo.commit(map[string]string{"docs/designs/queue.md": "# The queue\nRuns land directly, with no queue.\n"})
	documents := []doccoverage.Document{
		{ID: "overview", Title: "Overview", Kind: "overview", Path: "docs/overview.md"},
		{ID: "queue", Title: "The queue", Kind: "design", Path: "docs/designs/queue.md", Parent: "overview", Covers: []string{"internal/queue"}, CheckedAt: landing},
		{ID: "queue-part", Title: "Queue part", Kind: "part", Path: "docs/parts/queue.md", Parent: "queue", Covers: []string{"internal/queue"}, CheckedAt: landing},
	}
	ask := &asker{reply: `{"contradictions": [{"with": "overview", "this_passage": "Runs land directly, with no queue.", "other_passage": "Runs land through the merge queue."}, {"with": "nobody", "this_passage": "x", "other_passage": "y"}]}`}
	c := checker(t, repo, ask, documents)

	// A landing of documents alone is asked the question, and nothing refuses it.
	checks, err := c.CheckLanding(context.Background(), landing)
	if err != nil || len(checks) != 1 || len(ask.asked) != 1 {
		t.Fatalf("CheckLanding() = %+v, %v, asked %d; want one question", checks, err, len(ask.asked))
	}
	question := checks[0].Contradiction
	if question == nil || strings.Join(question.Asked, ",") != "overview,queue-part" || len(question.Found) != 1 || checks[0].Answer != doccoverage.AnswerUntrue || !checks[0].Spent {
		t.Fatalf("the question's line = %+v, %+v", checks[0], question)
	}
	prompt := ask.asked[0].Prompt
	if !strings.Contains(prompt, "Runs land directly") || !strings.Contains(prompt, "Runs land through the merge queue.") || !strings.Contains(prompt, "It orders by age.") {
		t.Fatalf("prompt = %q; want the landed document, its parent and its child", prompt)
	}

	latest, err := c.Record.Latest()
	if err != nil {
		t.Fatal(err)
	}
	found := latest["queue"].Contradictions
	if len(found) != 1 || found[0].Upper != "overview" || found[0].LowerPassage != "Runs land directly, with no queue." || found[0].UpperPassage != "Runs land through the merge queue." || found[0].Commit != landing {
		t.Fatalf("the queue design's contradictions = %+v", found)
	}
	if latest["queue"].Answer != "" {
		t.Fatalf("the question is not a check against the code: %+v", latest["queue"])
	}
	standings, err := doccoverage.Stand(context.Background(), repo.reader(), documents, landing, latest)
	if err != nil {
		t.Fatal(err)
	}
	var queue doccoverage.Standing
	for _, standing := range standings {
		if standing.Document.ID == "queue" {
			queue = standing
		}
		if standing.Document.ID == "overview" {
			t.Fatalf("the upper document is listed: %+v", standing)
		}
	}
	if queue.State != doccoverage.StateNeedsUpdate || !strings.Contains(queue.Finding, `"Runs land directly, with no queue."`) || !strings.Contains(queue.Finding, `"Runs land through the merge queue."`) || !strings.Contains(queue.Finding, landing[:12]) {
		t.Fatalf("the queue design stands %+v", queue)
	}
	if line := doccoverage.ContradictionLine(doccoverage.Contradicted(documents, latest)); !strings.Contains(line, "queue (against overview)") {
		t.Fatalf("the line = %q", line)
	}

	// A later question finding the pair no longer contradicts clears it.
	again := repo.commit(map[string]string{"docs/designs/queue.md": "# The queue\nRuns land through the merge queue, always.\n"})
	ask.reply = `{"contradictions": []}`
	if _, err := c.CheckLanding(context.Background(), again); err != nil {
		t.Fatal(err)
	}
	if latest, _ := c.Record.Latest(); len(latest["queue"].Contradictions) != 0 {
		t.Fatalf("still contradicted after the question found nothing: %+v", latest["queue"])
	}
}

func TestAChildContradictingTheLandedDocumentIsTheOneMarked(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	repo.commit(map[string]string{"docs/designs/queue.md": "# The queue\n", "docs/parts/queue.md": "# Part\nNo queue.\n"})
	landing := repo.commit(map[string]string{"docs/designs/queue.md": "# The queue\nEvery run is queued.\n"})
	documents := []doccoverage.Document{
		{ID: "queue", Kind: "design", Path: "docs/designs/queue.md"},
		{ID: "queue-part", Kind: "part", Path: "docs/parts/queue.md", Parent: "queue", Revised: at.Add(-time.Hour)},
	}
	ask := &asker{reply: `{"contradictions": [{"with": "queue-part", "this_passage": "Every run is queued.", "other_passage": "No queue."}]}`}
	c := checker(t, repo, ask, documents)
	if _, err := c.CheckLanding(context.Background(), landing); err != nil {
		t.Fatal(err)
	}
	latest, _ := c.Record.Latest()
	found := doccoverage.Contradicted(documents, latest)
	if len(found) != 1 || found[0].Document.ID != "queue-part" || found[0].Contradictions[0].LowerPassage != "No queue." || found[0].Contradictions[0].UpperPassage != "Every run is queued." {
		t.Fatalf("contradicted = %+v; want the child marked", found)
	}
	// The child's own revision since answers it.
	documents[1].Revised = at.Add(time.Hour)
	if found := doccoverage.Contradicted(documents, latest); len(found) != 0 {
		t.Fatalf("contradicted after the child's revision = %+v", found)
	}
}

func TestTheOverviewIsMarkedWhereItContradictsAProductDocument(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	repo.commit(map[string]string{"docs/overview.md": "# Overview\n", "docs/product/brief.md": "# Brief\nFor teams.\n"})
	landing := repo.commit(map[string]string{"docs/overview.md": "# Overview\nFor one person only.\n"})
	documents := []doccoverage.Document{
		{ID: "overview", Kind: "overview", Path: "docs/overview.md"},
		{ID: "brief", Kind: "brief", Path: "docs/product/brief.md", Parent: "overview"},
	}
	ask := &asker{reply: `{"contradictions": [{"with": "brief", "this_passage": "For one person only.", "other_passage": "For teams."}]}`}
	c := checker(t, repo, ask, documents)
	if _, err := c.CheckLanding(context.Background(), landing); err != nil {
		t.Fatal(err)
	}
	latest, _ := c.Record.Latest()
	found := doccoverage.Contradicted(documents, latest)
	if len(found) != 1 || found[0].Document.ID != "overview" || found[0].Contradictions[0].Upper != "brief" || found[0].Contradictions[0].LowerPassage != "For one person only." {
		t.Fatalf("contradicted = %+v; want the overview marked", found)
	}
}

func TestAnUnreadableReplySettlesNoPair(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	repo.commit(map[string]string{"docs/designs/a.md": "# A\n", "docs/designs/b.md": "# B\n"})
	landing := repo.commit(map[string]string{"docs/designs/b.md": "# B, revised\n"})
	documents := []doccoverage.Document{{ID: "a", Path: "docs/designs/a.md"}, {ID: "b", Path: "docs/designs/b.md", Parent: "a"}}
	ask := &asker{reply: "no idea"}
	c := checker(t, repo, ask, documents)
	checks, err := c.CheckLanding(context.Background(), landing)
	if err != nil || len(checks) != 1 || checks[0].Answer != doccoverage.AnswerCannotTell || len(checks[0].Contradiction.Asked) != 0 || !checks[0].Spent {
		t.Fatalf("CheckLanding() = %+v, %v", checks, err)
	}
	// The question's line is written at a version of its own, which a build
	// from before the question skips.
	if all, err := c.Record.List(); err != nil || len(all) != 1 || all[0].SchemaVersion != ContradictionSchemaVersion {
		t.Fatalf("List() = %+v, %v", all, err)
	}
}
