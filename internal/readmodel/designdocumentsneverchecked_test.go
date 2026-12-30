package readmodel

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/doccheck"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// Whether a document was ever checked is said by the reading itself. Neither
// its state nor when it came due tells it: a document checked at a commit off
// the branch has no time it came due, and one never checked can have a time and
// either state.
func TestTheReadingSaysWhichDocumentsWereNeverChecked(t *testing.T) {
	t.Parallel()

	repository := t.TempDir()
	day := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	ids := []string{"off-branch", "sent-nothing", "sent-nothing-later", "contradicted", "never", "checked", "partly", "off-branch-check"}
	files := map[string]string{"docs/overview.md": "overview\n", "internal/lease/lease.go": "package lease\n"}
	documents := []doccoverage.Document{{ID: "overview", Kind: "overview", Path: "docs/overview.md"}}
	for _, id := range ids {
		path := "docs/parts/" + id + ".md"
		files[path] = id + "\n"
		documents = append(documents, doccoverage.Document{ID: id, Title: id, Kind: "part", Path: path, Parent: "overview", Covers: []string{"internal/lease"}, Built: "built"})
	}
	// One that covers no code, listed for its contradiction only.
	files["docs/parts/no-code.md"] = "no code\n"
	documents = append(documents, doccoverage.Document{ID: "no-code", Kind: "part", Path: "docs/parts/no-code.md", Parent: "overview", Built: "built"})
	for name, content := range files {
		full := filepath.Join(repository, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git := func(args ...string) string { return designDocumentsGit(t, repository, day, args...) }
	git("init", "-q", "-b", "main")
	git("add", "-A")
	git("commit", "-q", "-m", "start")
	head := git("rev-parse", "HEAD")
	aside := git("commit-tree", "HEAD^{tree}", "-m", "a commit on no branch")
	documents[1].CheckedAt = aside

	at := func(hours int) time.Time { return day.Add(time.Duration(hours) * time.Hour) }
	sent := func(id, commit string, hours int) doccheck.Check {
		return doccheck.Check{DocumentID: id, Commit: commit, At: at(hours), Answer: doccoverage.AnswerStillTrue, Whole: true}
	}
	nothing := func(id string, hours int) doccheck.Check {
		return doccheck.Check{DocumentID: id, Commit: head, At: at(hours), Answer: doccoverage.AnswerCannotTell, Whole: true, TooLarge: true}
	}
	later := sent("partly", head, 2)
	later.Whole, later.From = false, head
	checks := doccheck.Latest([]doccheck.Check{
		nothing("sent-nothing", 1),
		sent("sent-nothing-later", head, 1), nothing("sent-nothing-later", 2),
		sent("checked", head, 1),
		nothing("partly", 1), later,
		sent("off-branch-check", aside, 1),
	})
	for _, id := range []string{"contradicted", "no-code"} {
		checks[id] = doccoverage.CheckResult{Contradictions: []doccoverage.Contradiction{{Lower: id, Upper: "overview", LowerPassage: "No.", UpperPassage: "Yes.", Commit: head, At: at(1)}}}
	}
	reading, err := ReadDesignDocuments(context.Background(), DesignDocumentSources{
		Documents: func() ([]doccoverage.Document, error) { return documents, nil },
		Checks:    func() (map[string]doccoverage.CheckResult, error) { return checks, nil },
		Git:       doccoverage.Git{Process: execution.OSProcessRunner{}, Directory: repository},
		Now:       func() time.Time { return at(3) },
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]struct {
		never, dated bool
		state        doccoverage.State
	}{
		"off-branch":         {false, false, doccoverage.StateNeedsReview},
		"sent-nothing":       {true, true, doccoverage.StateNeedsReview},
		"sent-nothing-later": {false, true, doccoverage.StateNeedsReview},
		"contradicted":       {true, true, doccoverage.StateNeedsUpdate},
		"never":              {true, false, doccoverage.StateNeedsReview},
		"checked":            {false, false, doccoverage.StateCurrent},
		"partly":             {false, true, doccoverage.StateNeedsReview},
		"off-branch-check":   {false, false, doccoverage.StateNeedsReview},
		"no-code":            {false, true, doccoverage.StateNeedsUpdate},
	}
	if len(reading.Documents) != len(want) {
		t.Fatalf("%d documents listed, want %d", len(reading.Documents), len(want))
	}
	for _, document := range reading.Documents {
		expected := want[document.ID]
		if document.NeverChecked != expected.never || !document.DueSince.IsZero() != expected.dated || document.State != expected.state {
			t.Errorf("%s: never checked %v, due since %v, state %q; want %+v", document.ID, document.NeverChecked, document.DueSince, document.State, expected)
		}
	}
}
