package readmodel

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// A document found to contradict its parent is listed as needs update with
// both passages, counted apart on the reading, and named in the status line,
// whether or not it covers code (docs/designs/documents-pass.md, decision 15).
func TestTheReadingCountsAndQuotesContradictedDocuments(t *testing.T) {
	t.Parallel()

	repository := t.TempDir()
	day := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	for name, content := range map[string]string{"docs/designs/queue.md": "the queue\n", "docs/overview.md": "overview\n"} {
		full := filepath.Join(repository, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	designDocumentsGit(t, repository, day, "init", "-q", "-b", "main")
	designDocumentsGit(t, repository, day, "add", "-A")
	designDocumentsGit(t, repository, day, "commit", "-q", "-m", "start")
	head := designDocumentsGit(t, repository, day, "rev-parse", "HEAD")

	documents := []doccoverage.Document{
		{ID: "overview", Kind: "overview", Path: "docs/overview.md"},
		{ID: "queue", Title: "The queue", Kind: "design", Path: "docs/designs/queue.md", Parent: "overview", Built: "built"},
	}
	contradiction := doccoverage.Contradiction{Lower: "queue", Upper: "overview", LowerPassage: "No queue.", UpperPassage: "Every run is queued.", Commit: head, At: day.Add(time.Hour)}
	reading, err := ReadDesignDocuments(context.Background(), DesignDocumentSources{
		Documents: func() ([]doccoverage.Document, error) { return documents, nil },
		Checks: func() (map[string]doccoverage.CheckResult, error) {
			return map[string]doccoverage.CheckResult{"queue": {Contradictions: []doccoverage.Contradiction{contradiction}}}, nil
		},
		Git: doccoverage.Git{Process: execution.OSProcessRunner{}, Directory: repository},
		Now: func() time.Time { return day.Add(2 * time.Hour) },
	})
	if err != nil {
		t.Fatal(err)
	}
	if reading.Contradicted != 1 || reading.NeedsUpdate != 1 || len(reading.Documents) != 1 {
		t.Fatalf("reading = %#v", reading)
	}
	queue := reading.Documents[0]
	if queue.State != doccoverage.StateNeedsUpdate || len(queue.Contradictions) != 1 || queue.Contradictions[0].LowerPassage != "No queue." || !strings.Contains(queue.Finding, `"Every run is queued."`) {
		t.Fatalf("queue = %#v", queue)
	}
	if line := reading.Line(); !strings.Contains(line, "1 of them contradict another document") {
		t.Fatalf("line = %q", line)
	}
}

// A contradiction between two product documents, whether recorded as marking
// neither or before that was recorded, is on the page of each and among its
// links, and on no list of documents to update. It is left out once a document
// revised since no longer holds the words quoted from it, and not before.
func TestAContradictionBetweenTwoProductDocumentsIsShownOnBothPages(t *testing.T) {
	t.Parallel()

	repository := t.TempDir()
	day := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	write := func(name, content string) {
		t.Helper()
		full := filepath.Join(repository, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		designDocumentsGit(t, repository, day, "add", "-A")
		designDocumentsGit(t, repository, day, "commit", "-q", "-m", name)
	}
	const goals = "---\nid: goals\n---\n# Goals\n\n## Goals\n\n- One person can use it.\n"
	designDocumentsGit(t, repository, day, "init", "-q", "-b", "main")
	write("docs/product/brief.md", "---\nid: brief\n---\n# Brief\n\nIt is for teams.\n")
	write("docs/product/goals.md", goals)

	documents := []doccoverage.Document{
		{ID: "brief", Title: "Brief", Kind: "brief", Path: "docs/product/brief.md"},
		{ID: "goals", Title: "Goals", Kind: "goals", Path: "docs/product/goals.md", Parent: "brief", Supports: []string{"brief"}},
	}
	found := doccoverage.Contradiction{Lower: "goals", Upper: "brief", LowerPassage: "One person can use it.", UpperPassage: "It is for teams.", Commit: "abc", At: day, Related: doccoverage.RelationAbove}
	read := func(checks doccoverage.CheckResult) DesignDocuments {
		t.Helper()
		reading, err := ReadDesignDocuments(context.Background(), DesignDocumentSources{
			Tree:      true,
			Documents: func() ([]doccoverage.Document, error) { return documents, nil },
			Checks: func() (map[string]doccoverage.CheckResult, error) {
				return map[string]doccoverage.CheckResult{"goals": checks}, nil
			},
			Git: doccoverage.Git{Process: execution.OSProcessRunner{}, Directory: repository},
			Now: func() time.Time { return day.Add(2 * time.Hour) },
		})
		if err != nil {
			t.Fatal(err)
		}
		return reading
	}
	text := func(_ context.Context, _, path string) ([]byte, error) {
		return os.ReadFile(filepath.Join(repository, path))
	}

	recorded := found
	recorded.Unmarked = true
	older := doccoverage.CheckResult{Contradictions: []doccoverage.Contradiction{found}}
	newer := doccoverage.CheckResult{Unmarked: []doccoverage.Contradiction{recorded}}
	for name, checks := range map[string]doccoverage.CheckResult{"older": older, "newer": newer} {
		reading := read(checks)
		if reading.Contradicted != 0 || reading.Due != 0 || len(reading.Documents) != 0 || len(reading.Unmarked) != 1 || reading.Unmarked[0] != recorded {
			t.Fatalf("%s: reading = %#v", name, reading)
		}
		for id, want := range map[string]DocumentConflict{
			"goals": {Here: found.LowerPassage, There: found.UpperPassage, Other: "Brief (brief)", Passage: "goals-1/1", OtherAddress: "/documents/brief#brief/1"},
			"brief": {Here: found.UpperPassage, There: found.LowerPassage, Other: "Goals (goals)", Passage: "brief/1", OtherAddress: "/documents/goals#goals-1/1"},
		} {
			if line, _ := reading.FindTreeDocument(id); line.UnsettledBelow == 0 {
				t.Errorf("%s: the tree says nothing is unsettled at %s", name, id)
			}
			page, err := ReadDocumentPage(context.Background(), reading, id, text)
			if err != nil || len(page.Conflicts) != 1 {
				t.Fatalf("%s, %s: %+v, %v", name, id, page.Conflicts, err)
			}
			got := page.Conflicts[0]
			if got.Here != want.Here || got.There != want.There || got.Other != want.Other || got.Passage != want.Passage || got.OtherAddress != want.OtherAddress ||
				!got.Unmarked || got.Related != "Brief (brief) is above Goals (goals) in the tree" || got.Next != "The Lead Product Manager, who owns both." || len(got.Unknown) != 2 ||
				got.Unknown[0] != "Which of the two is meant: neither is marked as the one to update, because both are product documents, and nobody has settled it yet." {
				t.Errorf("%s, from %s: %+v", name, id, got)
			}
			links, err := ReadPassageLinks(context.Background(), reading, "passage:"+id+"#"+want.Passage, text)
			if err != nil || len(links.Links) == 0 || links.Links[0].Says != LinkContradicts {
				t.Errorf("%s, links of %s: %+v, %v", name, id, links.Links, err)
			}
		}
	}

	// A revision that keeps the words leaves it in, and so does a change to
	// the words that is not a revision made since.
	documents[1].Revised = day.Add(time.Hour)
	if shown := read(newer).Unmarked; len(shown) != 1 {
		t.Fatalf("left out while both texts hold the words: %+v", shown)
	}
	write("docs/product/goals.md", strings.Replace(goals, "One person", "A team", 1))
	reading := read(newer)
	if len(reading.Unmarked) != 0 {
		t.Fatalf("still shown after the goals no longer say so: %+v", reading.Unmarked)
	}
	for _, id := range []string{"goals", "brief"} {
		if page, err := ReadDocumentPage(context.Background(), reading, id, text); err != nil || len(page.Conflicts) != 0 {
			t.Fatalf("%s: %+v, %v", id, page.Conflicts, err)
		}
	}
	documents[1].Revised = day.Add(-time.Hour)
	if shown := read(older).Unmarked; len(shown) != 1 {
		t.Fatalf("left out for a document not revised since: %+v", shown)
	}
	// A text that cannot be read leaves nothing out.
	documents[1].Revised = day.Add(time.Hour)
	if shown := unmarkedShown(documents, map[string]doccoverage.CheckResult{"goals": newer}, nil); len(shown) != 1 {
		t.Fatalf("left out with no text read: %+v", shown)
	}
}
