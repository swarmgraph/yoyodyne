package readmodel

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/doccheck"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

func designDocumentsGit(t *testing.T, dir string, at time.Time, args ...string) string {
	t.Helper()
	command := exec.Command("git", args...)
	command.Dir = dir
	stamp := at.Format(time.RFC3339)
	command.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.com",
		"GIT_AUTHOR_DATE="+stamp, "GIT_COMMITTER_DATE="+stamp,
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	out, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// The page's reading lists every document that covers code, the ones due
// first, with how late each is, a comparison link on the forge for the
// changes since its last check, and an Open link into the harness's own
// reading copy, never the checkout.
func TestReadDesignDocumentsListsTheDueFirstWithTheirLinks(t *testing.T) {
	t.Parallel()

	repository := t.TempDir()
	state, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	write := func(name, content string) {
		full := filepath.Join(repository, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	designDocumentsGit(t, repository, day, "init", "-q", "-b", "main")
	designDocumentsGit(t, repository, day, "remote", "add", "origin", "git@github.com:owner/product.git")
	write("internal/queue/order.go", "one\n")
	write("internal/lease/lease.go", "one\n")
	write("docs/designs/queue.md", "the queue\n")
	write("docs/designs/lease.md", "the lease\n")
	designDocumentsGit(t, repository, day, "add", "-A")
	designDocumentsGit(t, repository, day, "commit", "-q", "-m", "start")
	checked := designDocumentsGit(t, repository, day, "rev-parse", "HEAD")
	write("internal/queue/order.go", "two\n")
	designDocumentsGit(t, repository, day.Add(24*time.Hour), "commit", "-q", "-am", "change the queue")
	head := designDocumentsGit(t, repository, day, "rev-parse", "HEAD")

	documents := []doccoverage.Document{
		{ID: "lease", Title: "The lease", Kind: "design", Path: "docs/designs/lease.md", Covers: []string{"internal/lease"}, CheckedAt: checked, Built: "built"},
		{ID: "queue", Title: "The queue", Kind: "design", Path: "docs/designs/queue.md", Covers: []string{"internal/queue"}, CheckedAt: checked, Built: "partly built"},
		{ID: "process", Title: "A process decision", Kind: "decision", Path: "docs/decisions/process.md", Built: "built"},
	}
	reading, err := ReadDesignDocuments(context.Background(), DesignDocumentSources{
		Documents: func() ([]doccoverage.Document, error) { return documents, nil },
		Git:       doccoverage.Git{Process: execution.OSProcessRunner{}, Directory: repository},
		StateRoot: state,
		Remote:    "origin",
		Held: func() ([]HeldDocument, error) {
			return []HeldDocument{{DocumentID: "kept", WriteID: "document-1.1", Line: "Kept (kept), written by the architect"}}, nil
		},
		Rounds: func() ([]doccheck.RoundRecord, error) {
			return []doccheck.RoundRecord{{Commit: head, At: day.Add(71 * time.Hour), Behind: 3, Checked: 2, LeftOver: []doccheck.LeftOver{{Reason: doccheck.LeftRoundLimit, Documents: 1}}}}, nil
		},
		Now: func() time.Time { return day.Add(72 * time.Hour) },
	})
	if err != nil {
		t.Fatalf("ReadDesignDocuments() error = %v", err)
	}
	if reading.Commit != head || reading.Due != 1 || reading.NeedsReview != 1 || reading.Current != 1 || reading.LinkProblem != "" || reading.Editor != "vscode" {
		t.Fatalf("reading = %#v", reading)
	}
	// The decision describes no code and is not listed; the queue is due and
	// comes first.
	if len(reading.Documents) != 2 || reading.Documents[0].ID != "queue" || reading.Documents[1].ID != "lease" {
		t.Fatalf("documents = %#v", reading.Documents)
	}
	queue := reading.Documents[0]
	if queue.State != doccoverage.StateNeedsReview || queue.LateDays != 2 || queue.Changes != 1 || queue.Built != "partly built" {
		t.Fatalf("queue = %#v", queue)
	}
	if queue.CompareURL != "https://github.com/owner/product/compare/"+checked+"..."+head {
		t.Fatalf("compare = %s", queue.CompareURL)
	}
	copied := filepath.Join(state, doccoverage.ReadingCopyDirectory, head, "docs/designs/queue.md")
	if queue.OpenURL != "vscode://file"+copied {
		t.Fatalf("open = %s, want the reading copy at %s", queue.OpenURL, copied)
	}
	if content, err := os.ReadFile(copied); err != nil || string(content) != "the queue\n" {
		t.Fatalf("reading copy = %q, %v", content, err)
	}
	// The documents kept waiting for the epics are carried beside the rest, from
	// the harness's own records; one that cannot be read costs that group only.
	if len(reading.Held) != 1 || reading.Held[0].DocumentID != "kept" || reading.HeldProblem != "" {
		t.Fatalf("held = %#v, problem %q", reading.Held, reading.HeldProblem)
	}
	// The line on checks missed counts the queue, behind the code since the
	// change landed, and the round of the last 24 hours.
	if missed := reading.MissedChecks; missed == nil || missed.Behind != 1 || !missed.OldestSince.Equal(day.Add(24*time.Hour)) || missed.Rounds != 1 || missed.Checks != 2 {
		t.Fatalf("missed checks = %#v", reading.MissedChecks)
	}
	unreadable, err := ReadDesignDocuments(context.Background(), DesignDocumentSources{
		Documents: func() ([]doccoverage.Document, error) { return documents, nil },
		Git:       doccoverage.Git{Process: execution.OSProcessRunner{}, Directory: repository},
		Held:      func() ([]HeldDocument, error) { return nil, errors.New("the record would not read") },
		Rounds:    func() ([]doccheck.RoundRecord, error) { return nil, errors.New("the rounds would not read") },
	})
	if err != nil || len(unreadable.Documents) != 2 || unreadable.HeldProblem != "the record would not read" || unreadable.Held == nil ||
		unreadable.MissedChecks != nil || !strings.Contains(unreadable.MissedChecksLine(), "the rounds would not read") {
		t.Fatalf("with the held documents unreadable: %#v, %v", unreadable, err)
	}
	if reading.Documents[1].CompareURL != "" {
		t.Fatalf("a current document has a comparison link: %#v", reading.Documents[1])
	}
}
