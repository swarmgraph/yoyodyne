package cli

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/epiccheck"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/home"
	"github.com/mason-bryant/yoyodyne/internal/maincheck"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
)

// A check the check of the whole epic runs itself fails, and its failing test's
// output is found through the correction owed: masked, held to the limit for one
// test, and named in the progress entry and in the note the piece is given.
func TestAnOwedCorrectionNamesTheFileItsFailingTestsOutputIsKeptIn(t *testing.T) {
	t.Parallel()
	repository, root := t.TempDir(), t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", repository}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	const held, shaped = "held-by-the-harness-7f3a", "sk-proj-abcdefghijklmnopqrstuvwx"
	script := "echo '--- FAIL: TestSecond (0.01s)'\n" +
		"echo '    second_test.go:9: got 1, want 2, " + held + " " + shaped + "'\n" +
		"i=0; while [ $i -lt 600 ]; do echo '    a long line of the failing test, printed many times over'; i=$((i+1)); done\n" +
		"echo '    the last line of the failing test'\nexit 1\n"
	if err := os.WriteFile(filepath.Join(repository, "check.sh"), []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	git("init", "--quiet", "--initial-branch=main")
	git("add", "check.sh")
	git("-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "--quiet", "-m", "the member's change")
	head := git("rev-parse", "HEAD")

	operator, err := epicscope.ForOperator(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	started, err := operator.Start(epicscope.Naming{Epic: "yoyodyne-ep", From: "terminal", Description: "Do it.", Members: []string{"yoyodyne-ep.1"}}, time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{Checks: []string{"sh check.sh"}}
	cfg.Product.ID = "yoyodyne"
	cfg.Execution.LandingCheckTimeout = config.Duration(time.Minute)
	runner := execution.OSProcessRunner{}
	checks := epicChecks{components{config: cfg, repository: repository, stateRoot: root, runner: runner, redactValues: []string{held}}, runner, nil}
	checker, err := checks.checker()
	if err != nil {
		t.Fatal(err)
	}
	naming := epicprogress.Of(started.Epic)
	checker.MayStart = func(start maystart.Start) maystart.Decision { return maystart.Decide(root, "yoyodyne", start) }
	checker.LookUp = func(string) (string, epicprogress.Looked, error) { return "", epicprogress.NotSent, nil }
	var prompt string
	checker.Judge = func(_ context.Context, request epiccheck.Request) (string, error) {
		prompt = request.Prompt
		return epiccheck.Recorded(`{"findings":[{"asks":"it","answer":"not met","says":"TestSecond fails"}]}`, "session-check")
	}
	given := epiccheck.Given{Epic: started.Epic, Commits: []string{head}, Members: []epiccheck.Member{{WorkItemID: "yoyodyne-ep.1", Change: head}}}
	if _, _, err := checker.Check(context.Background(), naming, "check-1", given); err != nil {
		t.Fatal(err)
	}

	record, err := epicscope.Read(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	view, err := epicprogress.Read(root, "yoyodyne", record)
	if err != nil {
		t.Fatal(err)
	}
	entry, _ := view.Entry(naming)
	if len(entry.Checks) != 1 || entry.Checks[0].Owed == nil || len(entry.Checks[0].Owed.Outputs) != 1 {
		t.Fatalf("checks %+v, want one owing a correction that names one file", entry.Checks)
	}
	file := entry.Checks[0].Owed.Outputs[0]
	if want := filepath.Join(home.ProductDirectory(root, "yoyodyne"), "epic-check-output"); filepath.Dir(file) != want {
		t.Errorf("the output is kept in %s, want a file in %s", file, want)
	}
	for what, said := range map[string]string{"the session's prompt": prompt, "the piece's note": epicprogress.CorrectionNote("yoyodyne-ep", entry.Checks[0]), "what the check said": epicprogress.ChecksSaid(started.Epic, entry)} {
		if !strings.Contains(said, file) {
			t.Errorf("%s does not name %s:\n%s", what, file, said)
		}
	}
	content, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	kept := string(content)
	for _, want := range []string{head, "--- TestSecond\n", "second_test.go:9: got 1, want 2", "the rest of this test's output was left out"} {
		if !strings.Contains(kept, want) {
			t.Errorf("the kept output does not hold %q", want)
		}
	}
	for _, absent := range []string{held, shaped, "the last line of the failing test"} {
		if strings.Contains(kept, absent) {
			t.Errorf("the kept output holds %q", absent)
		}
	}
	// The first run and the run of only the failing test once more are both kept.
	if len(kept) > 2*maincheck.MaxOutputPerTest+2048 {
		t.Errorf("the kept output is %d bytes, past the limit for one test in two runs", len(kept))
	}
}
