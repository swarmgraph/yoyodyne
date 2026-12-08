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
	if line := reading.Line(); !strings.Contains(line, "1 of them contradict another document in the document tree") {
		t.Fatalf("line = %q", line)
	}
}
