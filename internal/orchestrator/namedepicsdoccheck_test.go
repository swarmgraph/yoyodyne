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

// driveDocumentCheck lands a change in code one document covers and makes the
// quick check after it, counting the provider calls it made.
func driveDocumentCheck(t *testing.T, decide StartDecision) int {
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
	write("internal/a.go", "two\n")
	git("commit", "-q", "-am", "landing")
	landing := git("rev-parse", "HEAD")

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
