package maincheck_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/maincheck"
	"github.com/mason-bryant/yoyodyne/internal/maintain"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

const (
	cleanCommit  = "1111111111111111111111111111111111111111"
	brokenCommit = "2222222222222222222222222222222222222222"
)

// git stands in for Git in the primary checkout: the remote has main at head,
// and every other question is answered as a healthy repository would.
type git struct {
	mu       sync.Mutex
	head     string
	asked    []string
	worktree []string
	// addTimeout is the bound the last `worktree add` was given.
	addTimeout time.Duration
	// committed is when every commit was committed, for the forge's wait.
	committed time.Time
}

func (g *git) Run(_ context.Context, command execution.Command, _ execution.OutputObserver) (execution.ProcessResult, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	joined := strings.Join(command.Args, " ")
	g.asked = append(g.asked, joined)
	ok := func(out string) (execution.ProcessResult, error) {
		return execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: out}, nil
	}
	switch command.Args[0] {
	case "symbolic-ref":
		return ok("main\n")
	case "ls-remote":
		return ok(g.head + "\trefs/heads/main\n")
	case "rev-list":
		return ok("2\n")
	case "show":
		return ok(strconv.FormatInt(g.committed.Unix(), 10) + "\n")
	case "log":
		if command.Args[1] == "-1" {
			return ok("Make the scheduler faster\n")
		}
		return ok("2222222 Make the scheduler faster\n1234567 Tidy the queue\n")
	case "worktree":
		g.worktree = append(g.worktree, joined)
		if command.Args[1] == "add" {
			g.addTimeout = command.Timeout
		}
	}
	return ok("")
}

// runner stands in for the checks runner, answering with what the test sets.
// Each request is answered with the next of then, where any is left, and with
// results otherwise.
type runner struct {
	mu       sync.Mutex
	results  []checks.Result
	then     [][]checks.Result
	requests []checks.Request
}

func (r *runner) Run(_ context.Context, request checks.Request, _ func(execution.Event) error) ([]checks.Result, uint64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.requests = append(r.requests, request)
	if len(r.then) > 0 {
		next := r.then[0]
		r.then = r.then[1:]
		return next, 0, nil
	}
	return r.results, 0, nil
}

func passing(command string) checks.Result {
	return checks.Result{Command: command, Passed: true, Process: execution.ProcessResult{Status: execution.ProcessSucceeded}}
}

func failing(command string, output string) checks.Result {
	return checks.Result{Command: command, Process: execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 1, Stdout: output}}
}

type fixture struct {
	check   *maincheck.Check
	git     *git
	checks  *runner
	runs    *runstate.MainCheckStore
	reports *runstate.ReportStore
	now     time.Time
}

func newFixture(t *testing.T, root string) *fixture {
	t.Helper()
	runs, err := runstate.NewMainCheckStore(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	reports, err := runstate.NewReportStore(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{git: &git{head: cleanCommit}, checks: &runner{}, runs: runs, reports: reports,
		now: time.Date(2026, 11, 15, 9, 0, 0, 0, time.UTC)}
	f.check = &maincheck.Check{
		Commands:     []string{"make race"},
		Repository:   root,
		WorkRoot:     root + "/main-check",
		OutputRoot:   root + "/main-check-output",
		Git:          f.git,
		Checks:       f.checks,
		CheckTimeout: 2 * time.Hour,
		Runs:         runs,
		Reports:      reports,
		Product:      "yoyodyne",
		RepositoryID: "yoyodyne",
		Now:          func() time.Time { return f.now },
	}
	return f
}

// look takes one look at now and waits for any run it started.
func (f *fixture) look(t *testing.T) (maincheck.Outcome, bool) {
	t.Helper()
	f.check.Look(context.Background(), f.now)
	// The wait only has to outlast a run that is making progress: the tests on
	// real Git start a dozen processes, which on a machine running the whole
	// race suite at once take far longer than a few seconds. A run that never
	// ends still fails the test, just later.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	return f.check.Wait(ctx)
}

func TestAPassingRunIsRecordedWithItsCommitAndTimeAndFilesNothing(t *testing.T) {
	f := newFixture(t, t.TempDir())
	f.checks.results = []checks.Result{passing("make race")}
	outcome, ran := f.look(t)
	if !ran || !outcome.Recorded {
		t.Fatalf("outcome = %+v, ran %v; want a recorded run", outcome, ran)
	}
	runs, err := f.runs.List()
	if err != nil || len(runs) != 1 {
		t.Fatalf("runs = %+v, %v", runs, err)
	}
	run := runs[0]
	if run.Commit != cleanCommit || run.Branch != "main" || run.Outcome != runstate.MainCheckPassed || !run.StartedAt.Equal(f.now) {
		t.Fatalf("run = %+v; want main at %s passed at %s", run, cleanCommit, f.now)
	}
	if len(run.Checks) != 1 || run.Checks[0].Command != "make race" || run.Checks[0].Outcome != runstate.MainCheckPassed {
		t.Fatalf("checks = %+v", run.Checks)
	}
	request := f.checks.requests[0]
	if !request.Unbounded || request.Timeout != 2*time.Hour || len(request.Commands) != 1 || request.Commands[0] != "make race" {
		t.Fatalf("request = %+v; want make race whole with no stage bound", request)
	}
	if !strings.HasPrefix(request.Directory, f.check.WorkRoot) {
		t.Fatalf("checks ran in %s, not a worktree under %s", request.Directory, f.check.WorkRoot)
	}
	if !askedFor(f.git.worktree, "worktree add --detach") || !askedFor(f.git.worktree, "worktree remove --force") {
		t.Fatalf("worktree = %v; want one made detached and removed", f.git.worktree)
	}
	filed, err := f.reports.List()
	if err != nil || len(filed) != 0 {
		t.Fatalf("reports = %+v, %v; a pass files nothing", filed, err)
	}
}

func TestAFailingRunFilesACriticalReportNamingTheCommitTheTestsAndTheLastCleanCommit(t *testing.T) {
	f := newFixture(t, t.TempDir())
	f.checks.results = []checks.Result{passing("make race")}
	f.look(t)

	f.now = f.now.Add(4 * time.Hour)
	f.git.head = brokenCommit
	f.checks.results = []checks.Result{failing("make race", "=== RUN   TestQueue\n--- FAIL: TestQueue (0.01s)\nFAIL\tgithub.com/example/queue\t0.2s\n")}
	outcome, ran := f.look(t)
	if !ran || outcome.Run.Outcome != runstate.MainCheckFailed {
		t.Fatalf("outcome = %+v; want a failed run", outcome)
	}
	filed, err := f.reports.List()
	if err != nil || len(filed) != 1 {
		t.Fatalf("reports = %+v, %v; want one", filed, err)
	}
	got := filed[0]
	if got.Severity != report.SeverityCritical || got.Role != report.HarnessReporter {
		t.Fatalf("report = %+v; want a critical report from the harness", got)
	}
	for _, want := range []string{brokenCommit, "TestQueue", "github.com/example/queue", cleanCommit, "2 commit(s) landed between them", "1234567 Tidy the queue", "failed again", "not a test failing under load", "the Lead Product Manager's to set"} {
		if !strings.Contains(got.Message, want) {
			t.Errorf("report message does not say %q:\n%s", want, got.Message)
		}
	}
	runs, _ := f.runs.List()
	last := runs[len(runs)-1]
	if last.Commit != brokenCommit || last.ReportID != got.ID || len(last.Checks[0].FailingTests) == 0 {
		t.Fatalf("recorded run = %+v; want the failure with its report and failing tests", last)
	}

	// Nothing more runs on the same commit, however long it waits.
	f.now = f.now.Add(8 * time.Hour)
	outcome, ran = f.look(t)
	if !ran || outcome.Recorded || !strings.Contains(outcome.Said, "still at") {
		t.Fatalf("outcome = %+v; want no run on an unmoved branch", outcome)
	}
	if len(f.checks.requests) != 3 {
		t.Fatalf("checks ran %d times; want the pass, the failure and its one second run, and nothing on the unmoved branch", len(f.checks.requests))
	}
	if filed, _ := f.reports.List(); len(filed) != 1 {
		t.Fatalf("reports = %d; an unmoved branch files nothing more", len(filed))
	}
}

func TestARunIsDueEveryFourHoursAndTheScheduleSurvivesARestart(t *testing.T) {
	root := t.TempDir()
	f := newFixture(t, root)
	f.checks.results = []checks.Result{passing("make race")}
	start := f.now
	if _, ran := f.look(t); !ran {
		t.Fatal("the first look ran nothing")
	}
	if want := start.Add(4 * time.Hour); !f.check.NextDue().Equal(want) {
		t.Fatalf("next due = %s, want %s: the default interval is four hours", f.check.NextDue(), want)
	}
	f.git.head = brokenCommit
	f.now = start.Add(4*time.Hour - time.Minute)
	if _, ran := f.look(t); ran {
		t.Fatal("a run started before four hours had passed")
	}

	// A supervisor that comes back up reads the schedule from the record.
	restarted := newFixture(t, root)
	restarted.git.head = brokenCommit
	restarted.checks.results = []checks.Result{passing("make race")}
	restarted.now = start.Add(time.Hour)
	if _, ran := restarted.look(t); ran {
		t.Fatal("a restarted supervisor ran early instead of waiting for the run that was due")
	}
	again := newFixture(t, root)
	again.git.head = brokenCommit
	again.checks.results = []checks.Result{passing("make race")}
	again.now = start.Add(4 * time.Hour)
	outcome, ran := again.look(t)
	if !ran || outcome.Run.Commit != brokenCommit {
		t.Fatalf("outcome = %+v; want a run on the moved branch once four hours had passed", outcome)
	}
}

func TestARunUnderWayHoldsTheMoveOntoANewBuildBack(t *testing.T) {
	f := newFixture(t, t.TempDir())
	held := make(chan struct{})
	f.check.Checks = blocking{release: held}
	var _ maintain.Underway = f.check
	if wait := f.check.Underway(); wait != "" {
		t.Fatalf("underway = %q before any run", wait)
	}
	f.check.Look(context.Background(), f.now)
	if wait := f.check.Underway(); !strings.Contains(wait, "checks on main") {
		t.Fatalf("underway = %q; want the run under way named", wait)
	}
	close(held)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	f.check.Wait(ctx)
	if wait := f.check.Underway(); wait != "" {
		t.Fatalf("underway = %q after the run ended", wait)
	}
}

func TestACheckThatCouldNotRunIsRetriedSoonAndReportedOncePerOccurrence(t *testing.T) {
	f := newFixture(t, t.TempDir())
	f.checks.results = []checks.Result{{Command: "make race", CouldNotRun: "the race detector is not supported here", Process: execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 3}}}
	start := f.now
	outcome, _ := f.look(t)
	if outcome.Run.Outcome != runstate.MainCheckCouldNotRun {
		t.Fatalf("outcome = %+v; want could not run", outcome)
	}
	if due := f.check.NextDue(); due.After(start.Add(15*time.Minute)) || !due.After(start) {
		t.Fatalf("next due = %s; want a retry within 15 minutes of %s", due, start)
	}
	filed, _ := f.reports.List()
	if len(filed) != 1 || !strings.Contains(filed[0].Message, cleanCommit) || !strings.Contains(filed[0].Message, "race detector is not supported") {
		t.Fatalf("reports = %+v; want one naming the commit and the reason", filed)
	}
	if outcome.Run.ReportID != filed[0].ID {
		t.Fatalf("run records report %q, want %q", outcome.Run.ReportID, filed[0].ID)
	}

	// The retry finds the same trouble and files nothing more.
	f.now = start.Add(11 * time.Minute)
	outcome, ran := f.look(t)
	if !ran || outcome.Run.Outcome != runstate.MainCheckCouldNotRun || outcome.Run.Commit != cleanCommit {
		t.Fatalf("outcome = %+v; want the same commit tried again within the bound", outcome)
	}
	if filed, _ := f.reports.List(); len(filed) != 1 {
		t.Fatalf("reports = %d; a retry of the same trouble files nothing more", len(filed))
	}

	f.now = f.now.Add(11 * time.Minute)
	f.checks.results = []checks.Result{passing("make race")}
	outcome, _ = f.look(t)
	if outcome.Run.Outcome != runstate.MainCheckPassed || outcome.Run.Commit != cleanCommit {
		t.Fatalf("outcome = %+v; want the same commit checked again and passing", outcome)
	}
	if want := f.now.Add(4 * time.Hour); !f.check.NextDue().Equal(want) {
		t.Fatalf("next due = %s, want the regular %s", f.check.NextDue(), want)
	}
}

func TestACouldNotRunIsRetriedSoonAfterARestartToo(t *testing.T) {
	root := t.TempDir()
	f := newFixture(t, root)
	f.git.head = ""
	f.checks.results = []checks.Result{{Command: "make race", CouldNotRun: "no space"}}
	f.look(t)
	again := newFixture(t, root)
	again.now = f.now.Add(11 * time.Minute)
	again.checks.results = []checks.Result{passing("make race")}
	if _, ran := again.look(t); !ran {
		t.Fatal("a restarted supervisor did not retry a run that could not run")
	}
}

func TestTheCheckoutIsGivenMoreTimeThanASmallGitQuestion(t *testing.T) {
	f := newFixture(t, t.TempDir())
	f.checks.results = []checks.Result{passing("make race")}
	f.look(t)
	if f.git.addTimeout < 5*time.Minute {
		t.Fatalf("worktree add was given %s; want at least the five-minute bound", f.git.addTimeout)
	}
}

func TestAHalfMadeCheckoutAnEarlierRunLeftIsClearedAndTheNextRunChecks(t *testing.T) {
	root := t.TempDir()
	f := newFixture(t, root)
	leftover := filepath.Join(f.check.WorkRoot, "main", "sub")
	if err := os.MkdirAll(leftover, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(leftover, "partial.go"), []byte("package x"), 0o600); err != nil {
		t.Fatal(err)
	}
	neighbour := filepath.Join(f.check.WorkRoot, "other")
	if err := os.WriteFile(neighbour, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	f.checks.results = []checks.Result{passing("make race")}
	outcome, _ := f.look(t)
	if outcome.Run.Outcome != runstate.MainCheckPassed {
		t.Fatalf("outcome = %+v; want the run to check after clearing the leftover", outcome)
	}
	if _, err := os.Stat(filepath.Join(f.check.WorkRoot, "main")); err == nil {
		t.Fatal("the half-made checkout is still there")
	}
	if _, err := os.Stat(neighbour); err != nil {
		t.Fatalf("a path beside the checkout was touched: %v", err)
	}
	for _, want := range []string{"worktree unlock", "worktree remove --force --force", "worktree prune"} {
		if !askedFor(f.git.worktree, want) {
			t.Errorf("worktree questions = %v; want %q", f.git.worktree, want)
		}
	}
}

type blocking struct{ release chan struct{} }

func (b blocking) Run(ctx context.Context, request checks.Request, _ func(execution.Event) error) ([]checks.Result, uint64, error) {
	select {
	case <-b.release:
	case <-ctx.Done():
	}
	return []checks.Result{passing(request.Commands[0])}, 0, nil
}

func askedFor(asked []string, prefix string) bool {
	for _, question := range asked {
		if strings.HasPrefix(question, prefix) {
			return true
		}
	}
	return false
}

// realGit runs the tests below against a real repository with real Git.
func realGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// realFixture is a Check over a real repository with one commit and a fake
// check runner, whose Git is the real process runner.
func realFixture(t *testing.T) (*fixture, string, string) {
	t.Helper()
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	realGit(t, repo, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("a"), 0o600); err != nil {
		t.Fatal(err)
	}
	realGit(t, repo, "add", ".")
	realGit(t, repo, "commit", "-q", "-m", "one")
	commit := realGit(t, repo, "rev-parse", "HEAD")
	f := newFixture(t, root)
	f.check.Repository = repo
	f.check.Git = execution.OSProcessRunner{}
	f.check.WorkRoot = filepath.Join(root, "state", "main-check")
	f.checks.results = []checks.Result{passing("make race")}
	return f, repo, commit
}

func assertCheckedAndClean(t *testing.T, f *fixture, repo string) {
	t.Helper()
	outcome, ran := f.look(t)
	if !ran || outcome.Run.Outcome != runstate.MainCheckPassed {
		t.Fatalf("outcome = %+v; want the run to check after clearing the leftover", outcome)
	}
	if len(f.checks.requests) != 1 {
		t.Fatalf("checks were asked %d times, want once", len(f.checks.requests))
	}
	if _, err := os.Stat(filepath.Join(f.check.WorkRoot, "main")); err == nil {
		t.Fatal("the checkout is still there after the run")
	}
	// Only the repository's own checkout may be listed. The listing is read by
	// its entries rather than searched for "main-check": the checks a run on
	// main starts are given a temporary folder named after their run id, which
	// begins "main-check-", so under them every path in it carries those words.
	listed := realGit(t, repo, "worktree", "list", "--porcelain")
	if worktrees := listedWorktrees(listed); len(worktrees) != 1 {
		t.Fatalf("a worktree record is left behind; want only the repository's own:\n%s", listed)
	}
}

// listedWorktrees is the path of every worktree in `git worktree list
// --porcelain` output, the repository's own checkout first.
func listedWorktrees(porcelain string) []string {
	var paths []string
	for _, line := range strings.Split(porcelain, "\n") {
		if path, found := strings.CutPrefix(line, "worktree "); found {
			paths = append(paths, path)
		}
	}
	return paths
}

func TestARealLockedHalfWrittenCheckoutIsClearedAndTheNextRunChecks(t *testing.T) {
	f, repo, commit := realFixture(t)
	path := filepath.Join(f.check.WorkRoot, "main")
	if err := os.MkdirAll(f.check.WorkRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	// What an interrupted `git worktree add` leaves: registered, locked as
	// initializing, and a partly written tree.
	realGit(t, repo, "worktree", "add", "--detach", path, commit)
	if err := os.WriteFile(filepath.Join(repo, ".git", "worktrees", "main", "locked"), []byte("initializing"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(path, "a.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "partial.go"), []byte("package x"), 0o600); err != nil {
		t.Fatal(err)
	}
	assertCheckedAndClean(t, f, repo)
}

func TestARealLeftoverGitNoLongerListsIsClearedAndTheNextRunChecks(t *testing.T) {
	f, repo, commit := realFixture(t)
	path := filepath.Join(f.check.WorkRoot, "main")
	realGit(t, repo, "worktree", "add", "--detach", path, commit)
	// The record is gone but the directory, whose .git file points at it, stays.
	if err := os.RemoveAll(filepath.Join(repo, ".git", "worktrees")); err != nil {
		t.Fatal(err)
	}
	assertCheckedAndClean(t, f, repo)
}

const queueFailure = "=== RUN   TestQueue\n--- FAIL: TestQueue (0.01s)\n    --- FAIL: TestQueue/empty (0.00s)\nFAIL\tgithub.com/example/queue\t0.2s\n"

func TestATestThatFailsAndThenPassesWhenRunOnceMoreIsReportedAsFailingUnderLoad(t *testing.T) {
	f := newFixture(t, t.TempDir())
	f.checks.results = []checks.Result{passing("make race")}
	f.look(t)

	f.now = f.now.Add(4 * time.Hour)
	f.git.head = brokenCommit
	f.checks.then = [][]checks.Result{{passing("make vet"), failing("make race", queueFailure)}, {passing("make race")}}
	f.check.Commands = []string{"make vet", "make race"}
	outcome, ran := f.look(t)
	if !ran || !outcome.Recorded || outcome.Run.Outcome != runstate.MainCheckPassed {
		t.Fatalf("outcome = %+v; want a run that passed once its failing tests passed a second time", outcome)
	}

	// Only the failing check runs again, on the same commit in the same
	// worktree, told only the tests that failed.
	if len(f.checks.requests) != 3 {
		t.Fatalf("checks were asked %d times; want the earlier pass, the run and one second run", len(f.checks.requests))
	}
	first, again := f.checks.requests[1], f.checks.requests[2]
	// Both runs take the machine's spare time rather than the tracker's: at
	// their own priority every tracker call ran about seven times as long
	// while they ran.
	if !first.Yield || !again.Yield {
		t.Fatalf("run yields %v, second run yields %v; want both started at a lower priority", first.Yield, again.Yield)
	}
	if len(again.Commands) != 1 || again.Commands[0] != "make race" || again.Directory != first.Directory || again.Permit.Commit != brokenCommit {
		t.Fatalf("second run = %+v; want make race alone in %s on %s", again, first.Directory, brokenCommit)
	}
	want := maincheck.FailingTestsVariable + "=TestQueue\nTestQueue/empty\ngithub.com/example/queue"
	if len(again.Env) != 1 || again.Env[0] != want {
		t.Fatalf("second run's environment = %q; want %q", again.Env, want)
	}

	check := outcome.Run.Checks[1]
	if check.Outcome != runstate.MainCheckPassed || check.FirstRun == nil || strings.Join(check.FirstRun.FailingTests, ",") != "TestQueue,TestQueue/empty,github.com/example/queue" {
		t.Fatalf("recorded check = %+v; want a pass that keeps the first run's failing tests", check)
	}
	filed, err := f.reports.List()
	if err != nil || len(filed) != 1 {
		t.Fatalf("reports = %+v, %v; want one", filed, err)
	}
	got := filed[0]
	if got.Severity != report.SeverityWarning || outcome.Run.ReportID != got.ID {
		t.Fatalf("report = %+v, run's report %q; want a warning recorded on the run", got, outcome.Run.ReportID)
	}
	for _, want := range []string{"failing under load", brokenCommit, "TestQueue", "failed in", "passed in", "when only those tests were run once more", "usual time"} {
		if !strings.Contains(got.Message, want) {
			t.Errorf("report message does not say %q:\n%s", want, got.Message)
		}
	}
	if strings.Contains(got.Message, "blocks reliable execution") {
		t.Errorf("a test failing under load once is reported as a broken branch:\n%s", got.Message)
	}

	// A pass on the second run is not a clean run: the last clean commit stays
	// the one that passed first time.
	runs, err := f.runs.List()
	if err != nil {
		t.Fatal(err)
	}
	if clean := runstate.ReadMainCheckStanding(runs, runstate.MainCheckFromHere).LatestPassed; clean == nil || clean.Commit != cleanCommit {
		t.Fatalf("last clean run = %+v; want the run on %s, not the second-try pass on %s", clean, cleanCommit, brokenCommit)
	}

	// The next run is due at the usual interval, and runs once the branch
	// moves; a failure there names the commit that passed first time as the
	// last clean one.
	if due := f.check.NextDue(); !due.Equal(f.now.Add(4 * time.Hour)) {
		t.Fatalf("next run due %s; want the usual interval after %s", due, f.now)
	}
	f.now = f.now.Add(4 * time.Hour)
	f.git.head = "3333333333333333333333333333333333333333"
	f.checks.then = [][]checks.Result{{passing("make vet"), failing("make race", queueFailure)}, {failing("make race", queueFailure)}}
	outcome, ran = f.look(t)
	if !ran || outcome.Run.Outcome != runstate.MainCheckFailed {
		t.Fatalf("outcome = %+v; want the next run to run as usual and fail", outcome)
	}
	filed, err = f.reports.List()
	if err != nil || len(filed) != 2 {
		t.Fatalf("reports = %+v, %v; want the warning and one critical report", filed, err)
	}
	critical := filed[1]
	if critical.Severity != report.SeverityCritical || !strings.Contains(critical.Message, "The last commit they passed on is "+cleanCommit) {
		t.Fatalf("critical report does not name %s as the last clean commit:\n%s", cleanCommit, critical.Message)
	}
	if strings.Contains(critical.Message, brokenCommit) {
		t.Fatalf("critical report names the second-try pass %s:\n%s", brokenCommit, critical.Message)
	}
}

func TestATestThatFailsTwiceIsReportedAsCriticalWithBothResults(t *testing.T) {
	f := newFixture(t, t.TempDir())
	f.git.head = brokenCommit
	f.checks.then = [][]checks.Result{
		{failing("make race", queueFailure)},
		{failing("make race", "--- FAIL: TestQueue (0.01s)\nFAIL\tgithub.com/example/queue\t0.1s\n")},
	}
	outcome, ran := f.look(t)
	if !ran || outcome.Run.Outcome != runstate.MainCheckFailed {
		t.Fatalf("outcome = %+v; want a failed run", outcome)
	}
	if len(f.checks.requests) != 2 {
		t.Fatalf("checks were asked %d times; want the run and one second run", len(f.checks.requests))
	}
	check := outcome.Run.Checks[0]
	if check.FirstRun == nil || len(check.FirstRun.FailingTests) != 3 || strings.Join(check.FailingTests, ",") != "TestQueue,github.com/example/queue" {
		t.Fatalf("recorded check = %+v; want both runs' failing tests", check)
	}
	filed, err := f.reports.List()
	if err != nil || len(filed) != 1 || filed[0].Severity != report.SeverityCritical {
		t.Fatalf("reports = %+v, %v; want one critical report", filed, err)
	}
	for _, want := range []string{"first run failed in", "TestQueue/empty", "it failed again in", "not a test failing under load", "the Lead Product Manager's to set"} {
		if !strings.Contains(filed[0].Message, want) {
			t.Errorf("report message does not say %q:\n%s", want, filed[0].Message)
		}
	}
}

func TestAFailureNamingNoTestIsNotRunAgainAndIsCritical(t *testing.T) {
	f := newFixture(t, t.TempDir())
	f.git.head = brokenCommit
	f.checks.results = []checks.Result{failing("make race", "something broke\n")}
	outcome, ran := f.look(t)
	if !ran || outcome.Run.Outcome != runstate.MainCheckFailed || len(f.checks.requests) != 1 {
		t.Fatalf("outcome = %+v after %d requests; want a failure not run again", outcome, len(f.checks.requests))
	}
	filed, _ := f.reports.List()
	if len(filed) != 1 || filed[0].Severity != report.SeverityCritical || !strings.Contains(filed[0].Message, "so it was not run again") {
		t.Fatalf("reports = %+v; want one critical report saying it was not run again", filed)
	}
}

func TestAFailureWhoseSecondRunCouldNotRunIsCriticalAndSaysSo(t *testing.T) {
	f := newFixture(t, t.TempDir())
	f.git.head = brokenCommit
	f.checks.then = [][]checks.Result{
		{failing("make race", queueFailure)},
		{{Command: "make race", CouldNotRun: "no space left for the second run", Process: execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 3}}},
	}
	outcome, ran := f.look(t)
	if !ran || outcome.Run.Outcome != runstate.MainCheckFailed || len(f.checks.requests) != 2 {
		t.Fatalf("outcome = %+v after %d requests; want a failure whose second run was tried and could not run", outcome, len(f.checks.requests))
	}
	check := outcome.Run.Checks[0]
	if check.FirstRun == nil || check.FirstRun.NotRunAgain == "" {
		t.Fatalf("recorded check = %+v; want the first run's failure kept with why it was not run again", check)
	}
	filed, _ := f.reports.List()
	if len(filed) != 1 || filed[0].Severity != report.SeverityCritical {
		t.Fatalf("reports = %+v; want one critical report", filed)
	}
	for _, want := range []string{"TestQueue/empty", "running those tests once more could not be done", "no space left for the second run", "whether it fails under load is not known"} {
		if !strings.Contains(filed[0].Message, want) {
			t.Errorf("report message does not say %q:\n%s", want, filed[0].Message)
		}
	}
	if strings.Contains(filed[0].Message, "could not be named") {
		t.Errorf("a second run that could not run is reported as tests that could not be named:\n%s", filed[0].Message)
	}
}

func TestAFailureWhoseTestsCannotBeNamedSaysSoAndLeavesThePriorityToTheLeadProductManager(t *testing.T) {
	f := newFixture(t, t.TempDir())
	f.git.head = brokenCommit
	f.checks.results = []checks.Result{failing("make race", "something broke\n")}
	f.look(t)
	filed, _ := f.reports.List()
	if len(filed) != 1 || filed[0].Severity != report.SeverityCritical {
		t.Fatalf("reports = %+v; want one critical report", filed)
	}
	message := filed[0].Message
	for _, want := range []string{"its failing tests could not be named from its output", "the Lead Product Manager's to set"} {
		if !strings.Contains(message, want) {
			t.Errorf("report message does not say %q:\n%s", want, message)
		}
	}
	for _, unwanted := range []string{"priority 0", "running those tests once more could not be done"} {
		if strings.Contains(message, unwanted) {
			t.Errorf("report message says %q:\n%s", unwanted, message)
		}
	}
}

// failsThenPassesOn has the next run on commit fail TestQueue and pass it when
// run once more, and returns what it came to.
func (f *fixture) failsThenPassesOn(t *testing.T, commit string) maincheck.Outcome {
	t.Helper()
	f.git.head = commit
	f.checks.then = [][]checks.Result{{failing("make race", queueFailure)}, {passing("make race")}}
	outcome, ran := f.look(t)
	if !ran || outcome.Run.Outcome != runstate.MainCheckPassed || outcome.Run.Checks[0].FirstRun == nil {
		t.Fatalf("outcome = %+v; want a pass on the second run", outcome)
	}
	return outcome
}

func TestATestFailingThenPassingTwiceWithinSevenDaysIsCriticalNamingBothOccasions(t *testing.T) {
	f := newFixture(t, t.TempDir())
	f.checks.results = []checks.Result{passing("make race")}
	f.look(t)

	f.now = f.now.Add(4 * time.Hour)
	firstAt := f.now
	first := f.failsThenPassesOn(t, brokenCommit)

	f.now = f.now.Add(6 * 24 * time.Hour)
	third := "3333333333333333333333333333333333333333"
	second := f.failsThenPassesOn(t, third)

	filed, err := f.reports.List()
	if err != nil || len(filed) != 2 {
		t.Fatalf("reports = %+v, %v; want the first occasion's warning and the second's critical report", filed, err)
	}
	if filed[0].Severity != report.SeverityWarning || filed[0].ID != first.Run.ReportID {
		t.Fatalf("first report = %+v; want the first occasion at warning", filed[0])
	}
	got := filed[1]
	if got.Severity != report.SeverityCritical || got.ID != second.Run.ReportID {
		t.Fatalf("second report = %+v, run's report %q; want the second occasion at critical, recorded on the run", got, second.Run.ReportID)
	}
	for _, want := range []string{"second time within seven days", third, brokenCommit, runstate.LocalStamp(firstAt), "TestQueue/empty", first.Run.ReportID, "the Lead Product Manager's to set", "not as clean", "The last commit they passed on is " + cleanCommit, "2 commit(s) landed between them", "1234567 Tidy the queue"} {
		if !strings.Contains(got.Message, want) {
			t.Errorf("report message does not say %q:\n%s", want, got.Message)
		}
	}
	// The run still passed, and the last clean commit stays the one that
	// passed on its first try.
	runs, _ := f.runs.List()
	if clean := runstate.ReadMainCheckStanding(runs, runstate.MainCheckFromHere).LatestPassed; clean == nil || clean.Commit != cleanCommit {
		t.Fatalf("last clean run = %+v; want %s", clean, cleanCommit)
	}
}

func TestATestFailingThenPassingAgainAfterSevenDaysIsAWarning(t *testing.T) {
	f := newFixture(t, t.TempDir())
	f.failsThenPassesOn(t, brokenCommit)
	f.now = f.now.Add(7*24*time.Hour + time.Minute)
	f.failsThenPassesOn(t, "3333333333333333333333333333333333333333")
	filed, _ := f.reports.List()
	if len(filed) != 2 || filed[0].Severity != report.SeverityWarning || filed[1].Severity != report.SeverityWarning {
		t.Fatalf("reports = %+v; want two warnings, the occasions being more than seven days apart", filed)
	}
}

func TestADifferentTestFailingThenPassingWithinSevenDaysIsAWarning(t *testing.T) {
	f := newFixture(t, t.TempDir())
	f.failsThenPassesOn(t, brokenCommit)
	f.now = f.now.Add(24 * time.Hour)
	f.git.head = "3333333333333333333333333333333333333333"
	f.checks.then = [][]checks.Result{
		{failing("make race", "--- FAIL: TestScheduler (0.01s)\nFAIL\tgithub.com/example/scheduler\t0.2s\n")},
		{passing("make race")},
	}
	f.look(t)
	filed, _ := f.reports.List()
	if len(filed) != 2 || filed[1].Severity != report.SeverityWarning {
		t.Fatalf("reports = %+v; want the other test's occasion at warning", filed)
	}
}

type refusingShell struct{}

func (refusingShell) Run(context.Context, execution.Command, execution.OutputObserver) (execution.ProcessResult, error) {
	return execution.ProcessResult{ExitCode: -1}, fmt.Errorf("%w: start %q: fork/exec /bin/sh: resource temporarily unavailable", execution.ErrProcessNotStarted, "/bin/sh")
}

type shortMachine struct{}

func (shortMachine) Read(execution.CheckProcesses) execution.MachineReading {
	return execution.MachineReading{Processes: 3900, ProcessLimit: 4000}
}

// A check of main whose shell the machine had no room to start says nothing
// about main: it is recorded as could not run, with the one warning such a run
// earns and no report that main is broken.
func TestACheckOfMainTheMachineCouldNotStartIsNotAFailureOfMain(t *testing.T) {
	f := newFixture(t, t.TempDir())
	f.check.Checks = checks.Runner{Process: refusingShell{}, Machine: shortMachine{}}
	outcome, _ := f.look(t)
	if outcome.Run.Outcome != runstate.MainCheckCouldNotRun {
		t.Fatalf("outcome = %+v; want could not run", outcome)
	}
	filed, err := f.reports.List()
	if err != nil || len(filed) != 1 || filed[0].Severity != report.SeverityWarning {
		t.Fatalf("reports = %+v, %v; want only the warning that the checks could not run", filed, err)
	}
}
