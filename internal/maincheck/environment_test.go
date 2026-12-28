package maincheck_test

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/maincheck"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

var browserTest = maincheck.EnvironmentTest{
	Installs:  []maincheck.InstallStep{{Name: "dashboard browser packages", Command: "npm install", TimeLimit: 10 * time.Minute}},
	Cache:     "/state/install-cache",
	Command:   "make dashboard-browser",
	TimeLimit: 15 * time.Minute,
}

// An environment's test is run as a developer run runs it, in a checkout of the
// commit's own that is removed afterwards: its install steps first, told the
// package cache folder and held to their own time limit, then the test under its
// own time limit, each through the checks runner and so behind the machine's
// limit on the same heavy command.
func TestAnEnvironmentsTestRunsAfterItsInstallStepsInACheckoutOfItsOwn(t *testing.T) {
	f := newFixture(t, t.TempDir())
	f.checks.then = [][]checks.Result{{passing("npm install")}, {passing("make dashboard-browser")}}
	ended, _, err := f.check.TestOn(context.Background(), brokenCommit, "test-"+brokenCommit, browserTest)
	if err != nil {
		t.Fatal(err)
	}
	if ended.Outcome != runstate.MainCheckPassed || ended.Command != "make dashboard-browser" {
		t.Fatalf("the test ended %+v", ended)
	}
	if len(f.checks.requests) != 2 {
		t.Fatalf("the runner was asked %d times", len(f.checks.requests))
	}
	install, test := f.checks.requests[0], f.checks.requests[1]
	if install.Commands[0] != "npm install" || install.Timeout != 10*time.Minute || len(install.Env) != 1 || install.Env[0] != checks.InstallCacheVariable+"=/state/install-cache" {
		t.Errorf("the install step was run as %+v", install)
	}
	if test.Commands[0] != "make dashboard-browser" || test.Timeout != 15*time.Minute || test.Directory != install.Directory || test.Permit.Commit != brokenCommit {
		t.Errorf("the test was run as %+v, after the install in %s", test, install.Directory)
	}
	worktree := strings.Join(f.git.worktree, "\n")
	if !strings.Contains(worktree, "worktree add --detach "+install.Directory+" "+brokenCommit) || !strings.Contains(worktree, "worktree remove --force "+install.Directory) {
		t.Errorf("the checkout was not made at the commit and removed:\n%s", worktree)
	}
}

// An install step that does not pass means the test could not run, saying which
// step and how it ended, and the test is not started.
func TestAnInstallStepThatDoesNotPassMeansTheTestCouldNotRun(t *testing.T) {
	f := newFixture(t, t.TempDir())
	f.checks.then = [][]checks.Result{{{Command: "npm install", Process: execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 1}}}}
	ended, _, err := f.check.TestOn(context.Background(), brokenCommit, "test-"+brokenCommit, browserTest)
	if err != nil {
		t.Fatal(err)
	}
	if ended.Outcome != runstate.MainCheckCouldNotRun || !strings.Contains(ended.Detail, `install step "dashboard browser packages", which this environment needs, did not pass: it failed with exit code 1`) {
		t.Fatalf("the test ended %+v", ended)
	}
	if len(f.checks.requests) != 1 {
		t.Fatalf("the test was started after its install step failed: %d requests", len(f.checks.requests))
	}
}

// A test that fails is a result, saying how it ended.
func TestAnEnvironmentsTestThatFailsIsAResult(t *testing.T) {
	f := newFixture(t, t.TempDir())
	f.checks.then = [][]checks.Result{{passing("npm install")}, {{Command: "make dashboard-browser", Process: execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 2}}}}
	ended, _, err := f.check.TestOn(context.Background(), brokenCommit, "test-"+brokenCommit, browserTest)
	if err != nil {
		t.Fatal(err)
	}
	if ended.Outcome != runstate.MainCheckFailed || ended.Detail != "it failed with exit code 2 and named no failing test" {
		t.Fatalf("the test ended %+v", ended)
	}
}

// Two tests that fail on one commit in the same second each keep their output,
// masked, in a file of their own that their result names.
func TestEachFailedEnvironmentTestNamesTheFileItsOutputIsKeptIn(t *testing.T) {
	f := newFixture(t, t.TempDir())
	f.check.RedactValues = []string{"held-by-the-harness-7f3a"}
	seen := map[string]bool{}
	for range 2 {
		f.checks.then = [][]checks.Result{{passing("npm install")}, {failing("make dashboard-browser", firstRunOutput)}}
		ended, _, err := f.check.TestOn(context.Background(), brokenCommit, "test-"+brokenCommit, browserTest)
		if err != nil || ended.Outcome != runstate.MainCheckFailed {
			t.Fatalf("the test ended %+v, %v", ended, err)
		}
		kept, err := os.ReadFile(ended.OutputFile)
		if err != nil || !strings.Contains(string(kept), "first run: got 1, want 2") || strings.Contains(string(kept), "held-by-the-harness-7f3a") {
			t.Fatalf("%q holds %q, %v; want the failure, masked", ended.OutputFile, kept, err)
		}
		seen[ended.OutputFile] = true
	}
	if len(seen) != 2 {
		t.Fatalf("the files are %v, want one each", seen)
	}
}
