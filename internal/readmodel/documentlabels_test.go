package readmodel

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// The tree and a document's page carry the same labels, a planned document
// says its code moved, and a mark that could not be read says so.
func TestTheTreeAndThePageCarryTheSameLabels(t *testing.T) {
	t.Parallel()

	repository := t.TempDir()
	day := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	write := func(name, content string) {
		t.Helper()
		full := filepath.Join(repository, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	designDocumentsGit(t, repository, day, "init", "-q", "-b", "main")
	write("internal/queue/order.go", "one\n")
	write("docs/goals.md", "---\nid: goals\n---\n# Goals\n")
	write("docs/above.md", "---\nid: above\n---\nLast in, first out.\n")
	write("docs/plan.md", "---\nid: plan\n---\nFirst in, first out.\n")
	write("docs/no-header.md", "No header.\n")
	designDocumentsGit(t, repository, day, "add", "-A")
	designDocumentsGit(t, repository, day, "commit", "-q", "-m", "start")

	documents := []doccoverage.Document{
		{ID: "goals", Title: "Goals", Kind: "goals", Path: "docs/goals.md"},
		{ID: "above", Title: "Above", Kind: "design", Path: "docs/above.md", Built: "built"},
		{ID: "plan", Title: "Plan", Kind: "design", Path: "docs/plan.md", Built: "proposed", Covers: []string{"internal/queue"}, Revised: day.Add(-time.Hour)},
		{ID: "no-header", Title: "No header", Kind: "design", Path: "docs/no-header.md", Built: "built"},
		{ID: "missing", Title: "Missing", Kind: "design", Path: "docs/missing.md", Built: "built"},
	}
	contradiction := doccoverage.Contradiction{Lower: "plan", Upper: "above", LowerPassage: "First in, first out.", UpperPassage: "Last in, first out.", Commit: "abc", At: day}
	reading, err := ReadDesignDocuments(context.Background(), DesignDocumentSources{
		Tree:      true,
		Documents: func() ([]doccoverage.Document, error) { return documents, nil },
		Checks: func() (map[string]doccoverage.CheckResult, error) {
			return map[string]doccoverage.CheckResult{"plan": {Contradictions: []doccoverage.Contradiction{contradiction}}}, nil
		},
		Git: doccoverage.Git{Process: execution.OSProcessRunner{}, Directory: repository},
		Now: func() time.Time { return day.Add(2 * time.Hour) },
	})
	if err != nil {
		t.Fatal(err)
	}
	text := func(_ context.Context, _, path string) ([]byte, error) {
		return os.ReadFile(filepath.Join(repository, path))
	}
	states := func(labels []doccoverage.Label) (listed string) {
		for _, label := range labels {
			listed += string(label.State) + " "
		}
		return listed
	}
	for id, want := range map[string]struct{ tree, page string }{
		"goals":     {"", ""},
		"above":     {"built ", "built "},
		"plan":      {"planned disagrees ", "planned disagrees "},
		"no-header": {"not-read ", "not-read "},
	} {
		line, _ := reading.FindTreeDocument(id)
		page, err := ReadDocumentPage(context.Background(), reading, id, text)
		if err != nil || states(line.Labels) != want.tree || states(page.Labels) != want.page {
			t.Errorf("%s: tree %q, page %q, %v; want %+v", id, states(line.Labels), states(page.Labels), err, want)
		}
		// Only the document the check marks is the one that disagrees.
		for _, conflict := range page.Conflicts {
			if conflict.MarksThis != (id == "plan") {
				t.Errorf("%s: %+v", id, conflict)
			}
		}
	}
	if missing, _ := reading.FindTreeDocument("missing"); states(missing.Labels) != "not-read " {
		t.Errorf("missing = %#v", missing.Labels)
	}
	if plan, _ := reading.FindTreeDocument("plan"); plan.Labels[0].Detail != "The code it plans to change has moved since this was written." {
		t.Errorf("plan = %#v", plan.Labels)
	}
}
