package orchestrator

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/budget"
	"github.com/mason-bryant/yoyodyne/internal/doccheck"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// countingAsker answers every quick check still true and counts the calls.
type countingAsker struct{ asked atomic.Int32 }

func (a *countingAsker) Ask(context.Context, budget.Permission, doccheck.Request) (doccheck.Reply, error) {
	a.asked.Add(1)
	return doccheck.Reply{Text: `{"answer": "still true", "why": "fine"}`}, nil
}

// landedInCoveredCode is a repository whose second commit lands a change in
// code one document covers, and the two commits.
func landedInCoveredCode(t *testing.T) (string, string, string) {
	t.Helper()
	dir := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		command := exec.Command("git", args...)
		command.Dir = dir
		command.Env = append(os.Environ(), "GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.com", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
		out, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(name, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q", "-b", "main")
	write("internal/a.go", "one\n")
	write("docs/designs/a.md", "# A\n")
	git("add", "-A")
	git("commit", "-q", "-m", "first")
	first := git("rev-parse", "HEAD")
	write("internal/a.go", "two\n")
	git("commit", "-q", "-am", "landing")
	return dir, first, git("rev-parse", "HEAD")
}

// driveDocumentCheck lands a change in code one document covers and makes the
// quick check after it, counting the provider calls it made. A document is
// checked whether or not epic mode is on, so the check is made either way.
func driveDocumentCheck(t *testing.T, decide StartDecision) int {
	dir, _, landing := landedInCoveredCode(t)
	record, err := doccheck.NewRecord(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	asker := &countingAsker{}
	checker := doccheck.Checker{
		Git: doccoverage.Git{Process: execution.OSProcessRunner{}, Directory: dir},
		Documents: func() ([]doccoverage.Document, []string, error) {
			return []doccoverage.Document{{ID: "a", Path: "docs/designs/a.md", Covers: []string{"internal"}}}, []string{"docs/designs"}, nil
		},
		Asker:  asker,
		Record: record,
		Now:    time.Now,
	}
	if decide != nil {
		checker.MayStart = decide
	}
	if _, err := checker.CheckLanding(context.Background(), landing); err != nil {
		t.Fatal(err)
	}
	return int(asker.asked.Load())
}

// countingWriter is the document upkeep conversation, counting the writing
// turns it is asked for.
type countingWriter struct{ asked atomic.Int32 }

func (w *countingWriter) Room() (int, map[string]bool, error) { return 8, nil, nil }

func (w *countingWriter) Write(context.Context, budget.Permission, doccheck.WriteRequest) (doccheck.Written, error) {
	w.asked.Add(1)
	return doccheck.Written{WriteID: "document-1.1", ConversationID: "chat-upkeep"}, nil
}

// driveDocumentWriting makes the scheduled document pass over one document a
// check already found untrue at the target branch's head, which goes straight
// to a writing turn where one may start, and counts the turns taken.
func driveDocumentWriting(t *testing.T, decide StartDecision) int {
	dir, first, landing := landedInCoveredCode(t)
	record, err := doccheck.NewRecord(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	document := doccoverage.Document{ID: "a", Title: "A", Path: "docs/designs/a.md", Covers: []string{"internal"}, CheckedAt: first}
	if err := record.Append(doccheck.Check{ID: "document-check-a", DocumentID: "a", Path: document.Path, Commit: landing, At: time.Now().Add(-time.Minute), Answer: doccoverage.AnswerUntrue, Reason: "it changed"}); err != nil {
		t.Fatal(err)
	}
	writer := &countingWriter{}
	pass := doccheck.UpkeepPass{
		Git:       doccoverage.Git{Process: execution.OSProcessRunner{}, Directory: dir},
		Documents: func() ([]doccoverage.Document, error) { return []doccoverage.Document{document}, nil },
		Asker:     &countingAsker{},
		Writer:    writer,
		Record:    record,
		Budget:    func() (doccheck.Budget, error) { return doccheck.Budget{Unlimited: true}, nil },
		Now:       time.Now,
	}
	if decide != nil {
		pass.MayStart = decide
	}
	if _, err := pass.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	return int(writer.asked.Load())
}
