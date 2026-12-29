package maincheck_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/maincheck"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// forge stands in for the forge adapter: each commit's checks are what the
// test sets, and every question asked is kept.
type forge struct {
	mu       sync.Mutex
	checks   map[string][]publish.RequiredCheck
	err      error
	output   publish.CheckOutput
	asked    []string
	again    []string
	readLogs []string
}

func (f *forge) RequiredChecks(_ context.Context, commit string, names []string) (publish.RequiredCheckReading, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, commit)
	if f.err != nil {
		return publish.RequiredCheckReading{}, f.err
	}
	return publish.RequiredCheckReading{Commit: commit, Checks: f.checks[commit]}, nil
}

func (f *forge) CheckOutput(_ context.Context, check publish.RequiredCheck) (publish.CheckOutput, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.readLogs = append(f.readLogs, check.Name)
	return f.output, nil
}

func (f *forge) AskChecksAgain(_ context.Context, commit string, run int64) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.again = append(f.again, commit)
	return "asked GitHub to run it again", nil
}

func forgeCheck(name string, result publish.CheckResult, at time.Time) publish.RequiredCheck {
	check := publish.RequiredCheck{Name: name, Result: result, ID: 7, URL: "https://github.com/o/r/actions/runs/1/job/" + name}
	if result == publish.CheckPassed || result == publish.CheckFailed {
		check.StartedAt, check.CompletedAt = at, at.Add(20*time.Minute)
	}
	return check
}

// newForgeFixture is a project that reads race and test from the forge and
// runs nothing here.
func newForgeFixture(t *testing.T) (*fixture, *forge) {
	t.Helper()
	f := newFixture(t, t.TempDir())
	f.check.Commands = nil
	reader := &forge{checks: map[string][]publish.RequiredCheck{}}
	f.check.ForgeChecks = []string{"race", "test"}
	f.check.ForgeWaitLimit = 2 * time.Hour
	f.check.Forge = reader
	f.git.committed = f.now.Add(-30 * time.Minute)
	return f, reader
}

func (f *fixture) lookForge(t *testing.T) (maincheck.Outcome, bool) {
	t.Helper()
	f.check.Look(context.Background(), f.now)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	return f.check.WaitForge(ctx)
}

func (f *fixture) forgeRuns(t *testing.T) []runstate.MainCheckRun {
	t.Helper()
	runs, err := f.runs.List()
	if err != nil {
		t.Fatal(err)
	}
	return runs
}

func TestAForgePassIsRecordedFromTheForgeWithItsLinksAndRunsNothingHere(t *testing.T) {
	f, reader := newForgeFixture(t)
	started := f.now.Add(-25 * time.Minute)
	reader.checks[cleanCommit] = []publish.RequiredCheck{forgeCheck("race", publish.CheckPassed, started), forgeCheck("test", publish.CheckPassed, started.Add(time.Minute))}
	outcome, looked := f.lookForge(t)
	if !looked || !outcome.Recorded {
		t.Fatalf("outcome = %+v, looked %v; want a recorded reading", outcome, looked)
	}
	runs := f.forgeRuns(t)
	if len(runs) != 1 {
		t.Fatalf("runs = %+v", runs)
	}
	run := runs[0]
	if run.From != runstate.MainCheckFromForge || run.Outcome != runstate.MainCheckPassed || run.Commit != cleanCommit {
		t.Fatalf("run = %+v; want a forge pass on %s", run, cleanCommit)
	}
	if !run.StartedAt.Equal(started) || !run.EndedAt.Equal(started.Add(21*time.Minute)) {
		t.Fatalf("run spans %s to %s; want the earliest start and the latest end", run.StartedAt, run.EndedAt)
	}
	if run.Checks[0].URL == "" || run.Checks[0].Took != 20*time.Minute || run.Checks[0].Command != "race" {
		t.Fatalf("checks = %+v", run.Checks)
	}
	if len(f.checks.requests) != 0 || askedFor(f.git.worktree, "worktree add") {
		t.Fatal("a forge reading ran a check here")
	}
	if f.check.Underway() != "" {
		t.Fatal("a forge reading holds back the move onto a new build")
	}

	// A later look at the same commit asks the forge nothing and records nothing.
	f.now = f.now.Add(10 * time.Minute)
	f.lookForge(t)
	if len(reader.asked) != 1 || len(f.forgeRuns(t)) != 1 {
		t.Fatalf("the forge was asked %d times and %d runs recorded; want one of each", len(reader.asked), len(f.forgeRuns(t)))
	}
}

func TestAForgeFailureFilesACriticalReportWithTheLinkTheTestsAndTheLastCleanCommit(t *testing.T) {
	f, reader := newForgeFixture(t)
	at := f.now.Add(-25 * time.Minute)
	reader.checks[cleanCommit] = []publish.RequiredCheck{forgeCheck("race", publish.CheckPassed, at), forgeCheck("test", publish.CheckPassed, at)}
	f.lookForge(t)

	f.now = f.now.Add(time.Hour)
	f.git.head = brokenCommit
	reader.checks[brokenCommit] = []publish.RequiredCheck{forgeCheck("race", publish.CheckFailed, f.now.Add(-20*time.Minute)), forgeCheck("test", publish.CheckPassed, f.now.Add(-20*time.Minute))}
	reader.output = publish.CheckOutput{FailingTests: []string{"TestQueue"}, Tail: "--- FAIL: TestQueue (0.01s)\n    queue_test.go:12: boom\n"}
	outcome, _ := f.lookForge(t)
	if outcome.Run.Outcome != runstate.MainCheckFailed || outcome.Run.ReportID == "" {
		t.Fatalf("outcome = %+v; want a failure with a report", outcome)
	}
	filed, err := f.reports.List()
	if err != nil || len(filed) != 1 || filed[0].Severity != report.SeverityCritical {
		t.Fatalf("reports = %+v, %v; want one critical report", filed, err)
	}
	for _, want := range []string{brokenCommit, "https://github.com/o/r/actions/runs/1/job/race", "TestQueue", "The last commit on which they all passed is " + cleanCommit, "commit(s) landed between them", "the Lead Product Manager's to set"} {
		if !strings.Contains(filed[0].Message, want) {
			t.Fatalf("the report does not say %q:\n%s", want, filed[0].Message)
		}
	}
	if outcome.Run.OutputFile == "" {
		t.Fatal("the failing check's output was not kept")
	}
	kept, err := os.ReadFile(outcome.Run.OutputFile)
	if err != nil || !strings.Contains(string(kept), "boom") {
		t.Fatalf("kept output = %q, %v", kept, err)
	}
	if len(f.checks.requests) != 0 {
		t.Fatal("the forge's failure was run again here")
	}
}

func TestAForgeCheckNotReportedInTimeIsRecordedAsCouldNotRunAndNeverAsPassed(t *testing.T) {
	f, reader := newForgeFixture(t)
	at := f.now.Add(-25 * time.Minute)
	reader.checks[cleanCommit] = []publish.RequiredCheck{forgeCheck("race", publish.CheckPending, at), forgeCheck("test", publish.CheckPassed, at)}
	outcome, _ := f.lookForge(t)
	if outcome.Recorded || len(f.forgeRuns(t)) != 0 {
		t.Fatalf("a check still running inside the wait limit recorded %+v", outcome)
	}

	f.now = f.now.Add(2 * time.Hour)
	outcome, _ = f.lookForge(t)
	if !outcome.Recorded || outcome.Run.Outcome != runstate.MainCheckCouldNotRun {
		t.Fatalf("outcome = %+v; want could not run past the wait limit", outcome)
	}
	if !strings.Contains(outcome.Run.Checks[1].Detail, "had not finished within 2h0m0s") || outcome.Run.Checks[1].Command != "race" {
		t.Fatalf("checks = %+v; want race named as not finished in time", outcome.Run.Checks)
	}
	filed, _ := f.reports.List()
	if len(filed) != 1 || filed[0].Severity != report.SeverityWarning || outcome.Run.ReportID != filed[0].ID {
		t.Fatalf("reports = %+v; want one warning, named on the run", filed)
	}
	for _, want := range []string{cleanCommit, "the forge was read, but not every check named in main_forge_checks (race, test) passed or failed within 2h0m0s of the commit",
		"race: it had not finished within 2h0m0s of the commit", "will not be read again; a later commit is read when the branch moves"} {
		if !strings.Contains(filed[0].Message, want) {
			t.Fatalf("the warning does not say %q:\n%s", want, filed[0].Message)
		}
	}
	for _, untrue := range []string{"could not be read", "looked at again"} {
		if strings.Contains(filed[0].Message, untrue) {
			t.Fatalf("the warning says %q, which is untrue for a forge that was read:\n%s", untrue, filed[0].Message)
		}
	}

	// The commit is settled: later looks neither ask nor record again.
	f.now = f.now.Add(10 * time.Minute)
	asked := len(reader.asked)
	f.lookForge(t)
	if len(reader.asked) != asked || len(f.forgeRuns(t)) != 1 {
		t.Fatal("a commit recorded past its wait limit was read again")
	}
}

func TestACancelledForgeCheckIsAskedToRunAgainOnceAndThenRecordedAsCouldNotRun(t *testing.T) {
	f, reader := newForgeFixture(t)
	at := f.now.Add(-25 * time.Minute)
	reader.checks[cleanCommit] = []publish.RequiredCheck{forgeCheck("race", publish.CheckCancelled, at), forgeCheck("test", publish.CheckPassed, at)}
	f.lookForge(t)
	f.now = f.now.Add(10 * time.Minute)
	f.lookForge(t)
	if len(reader.again) != 1 || len(f.forgeRuns(t)) != 0 {
		t.Fatalf("asked again %d times with %d runs recorded; want once and nothing yet", len(reader.again), len(f.forgeRuns(t)))
	}
	f.now = f.now.Add(2 * time.Hour)
	outcome, _ := f.lookForge(t)
	if outcome.Run.Outcome != runstate.MainCheckCouldNotRun || !strings.Contains(outcome.Run.Checks[1].Detail, "cancelled, after one request to run it again") {
		t.Fatalf("outcome = %+v", outcome.Run)
	}
	if len(reader.again) != 1 {
		t.Fatalf("asked again %d times, want once", len(reader.again))
	}
}

func TestAForgeCheckTheForgeSkippedIsRecordedAsSkipped(t *testing.T) {
	f, reader := newForgeFixture(t)
	at := f.now.Add(-25 * time.Minute)
	reader.checks[cleanCommit] = []publish.RequiredCheck{forgeCheck("race", publish.CheckSkipped, at), forgeCheck("test", publish.CheckCancelled, at)}
	f.now = f.now.Add(3 * time.Hour)
	f.lookForge(t)
	runs := f.forgeRuns(t)
	if len(runs) != 1 || len(runs[0].Checks) != 2 || !runs[0].Checks[0].Skipped || runs[0].Checks[1].Skipped || runs[0].Checks[0].Outcome != runstate.MainCheckCouldNotRun {
		t.Fatalf("runs = %+v, want race alone recorded as skipped", runs)
	}
}

func TestAForgeThatCannotBeReadIsRecordedOnceForTheStretchAndTriedAgain(t *testing.T) {
	f, reader := newForgeFixture(t)
	reader.err = errors.New("HTTP 502: bad gateway")
	outcome, _ := f.lookForge(t)
	if !outcome.Recorded || outcome.Run.Outcome != runstate.MainCheckCouldNotRun || !strings.Contains(outcome.Run.Detail, "bad gateway") {
		t.Fatalf("outcome = %+v", outcome)
	}
	f.now = f.now.Add(10 * time.Minute)
	f.lookForge(t)
	if len(reader.asked) != 2 || len(f.forgeRuns(t)) != 1 {
		t.Fatalf("asked %d times with %d runs; want tried again and recorded once", len(reader.asked), len(f.forgeRuns(t)))
	}
	filed, _ := f.reports.List()
	if len(filed) != 1 || filed[0].Severity != report.SeverityWarning {
		t.Fatalf("reports = %+v; want one warning for the stretch", filed)
	}

	reader.err = nil
	at := f.now.Add(-5 * time.Minute)
	reader.checks[cleanCommit] = []publish.RequiredCheck{forgeCheck("race", publish.CheckPassed, at), forgeCheck("test", publish.CheckPassed, at)}
	f.now = f.now.Add(10 * time.Minute)
	if outcome, _ := f.lookForge(t); outcome.Run.Outcome != runstate.MainCheckPassed {
		t.Fatalf("a readable forge after an unreadable one read %+v", outcome.Run)
	}
}

func TestAHeadThatMovedIsPassedOverAndALaterHeadDoesNotCoverAnEarlierFailure(t *testing.T) {
	f, reader := newForgeFixture(t)
	at := f.now.Add(-25 * time.Minute)
	reader.checks[cleanCommit] = []publish.RequiredCheck{forgeCheck("race", publish.CheckFailed, at), forgeCheck("test", publish.CheckPassed, at)}
	f.lookForge(t)

	// The next head is still running when a newer one lands.
	f.now = f.now.Add(10 * time.Minute)
	f.git.head = brokenCommit
	reader.checks[brokenCommit] = []publish.RequiredCheck{forgeCheck("race", publish.CheckPending, at), forgeCheck("test", publish.CheckCancelled, at)}
	f.lookForge(t)
	third := strings.Repeat("3", 40)
	f.now = f.now.Add(10 * time.Minute)
	f.git.head = third
	reader.checks[third] = []publish.RequiredCheck{forgeCheck("race", publish.CheckPending, f.now)}
	f.lookForge(t)

	runs := f.forgeRuns(t)
	if len(runs) != 1 || runs[0].Commit != cleanCommit {
		t.Fatalf("runs = %+v; want only the failure, with the passed-over head unrecorded", runs)
	}
	standing := runstate.ReadMainCheckStanding(runs, runstate.MainCheckFromForge)
	if standing.LatestResult == nil || standing.LatestResult.Outcome != runstate.MainCheckFailed {
		t.Fatalf("standing = %+v; want the failure to stand", standing)
	}
}

// With no forge checks named, nothing is read from the forge and the run here
// goes on exactly as before; with both, each source keeps its own record.
func TestAProjectWithNoForgeChecksBehavesAsBeforeAndBothSourcesStandApart(t *testing.T) {
	f := newFixture(t, t.TempDir())
	reader := &forge{checks: map[string][]publish.RequiredCheck{}}
	f.check.Forge = reader
	f.checks.results = []checks.Result{passing("make race")}
	if outcome, ran := f.look(t); !ran || !outcome.Recorded || outcome.Run.From != runstate.MainCheckFromHere {
		t.Fatalf("outcome = %+v", outcome)
	}
	if _, looked := f.check.WaitForge(context.Background()); looked || len(reader.asked) != 0 {
		t.Fatal("a project with no forge checks read the forge")
	}

	f.check.ForgeChecks = []string{"race"}
	f.git.committed = f.now
	reader.checks[cleanCommit] = []publish.RequiredCheck{forgeCheck("race", publish.CheckFailed, f.now)}
	f.now = f.now.Add(10 * time.Minute)
	f.lookForge(t)
	runs := f.forgeRuns(t)
	here := runstate.ReadMainCheckStanding(runs, runstate.MainCheckFromHere)
	if here.LatestPassed == nil || here.Latest.Outcome != runstate.MainCheckPassed {
		t.Fatalf("the forge's failure changed this machine's standing: %+v", here)
	}
}

// A forge pass whose checks started before a look that could not read the
// forge is stored ahead of that look, since the record is ordered by when each
// run started; the pass still stands as the commit's latest result, and status
// does not say the latest run could not run.
func TestAForgePassAfterAnUnreadableLookStandsWhenItsChecksStartedFirst(t *testing.T) {
	f, reader := newForgeFixture(t)
	started := f.now.Add(-10 * time.Minute)
	reader.err = errors.New("HTTP 502: bad gateway")
	if outcome, _ := f.lookForge(t); outcome.Run.Outcome != runstate.MainCheckCouldNotRun {
		t.Fatalf("outcome = %+v; want could not run", outcome.Run)
	}

	reader.err = nil
	reader.checks[cleanCommit] = []publish.RequiredCheck{forgeCheck("race", publish.CheckPassed, started), forgeCheck("test", publish.CheckPassed, started)}
	f.now = f.now.Add(10 * time.Minute)
	if outcome, _ := f.lookForge(t); outcome.Run.Outcome != runstate.MainCheckPassed {
		t.Fatalf("outcome = %+v; want a pass", outcome.Run)
	}
	runs := f.forgeRuns(t)
	if len(runs) != 2 || runs[0].Outcome != runstate.MainCheckPassed {
		t.Fatalf("runs = %+v; want the pass stored ahead of the look that could not read the forge", runs)
	}
	standing := runstate.ReadMainCheckStanding(runs, runstate.MainCheckFromForge)
	if standing.Latest == nil || standing.Latest.Outcome != runstate.MainCheckPassed || standing.LatestPassed == nil {
		t.Fatalf("standing = %+v; want the pass as the latest run", standing)
	}
	here, forge, problem := readmodel.ReadMainChecks(f.runs)
	said := readmodel.Standing{MainChecks: here, MainForgeChecks: forge, MainChecksProblem: problem}.RenderMainChecks()
	if !strings.Contains(said, "Checks on main, from the forge: last passed on main at "+cleanCommit[:12]) || strings.Contains(said, "COULD NOT RUN") {
		t.Fatalf("status says:\n%s", said)
	}

	// The commit is settled, so later looks read nothing and record nothing.
	f.now = f.now.Add(10 * time.Minute)
	asked := len(reader.asked)
	f.lookForge(t)
	if len(reader.asked) != asked || len(f.forgeRuns(t)) != 2 {
		t.Fatal("a settled commit was read or recorded again")
	}
}

// A forge that still cannot be read once the wait limit has passed settles the
// commit too, and its warning says so rather than promising another look.
func TestAForgeUnreadablePastTheWaitLimitSettlesTheCommitAndSaysSo(t *testing.T) {
	f, reader := newForgeFixture(t)
	reader.err = errors.New("HTTP 502: bad gateway")
	f.now = f.git.committed.Add(3 * time.Hour)
	outcome, _ := f.lookForge(t)
	if outcome.Run.Outcome != runstate.MainCheckCouldNotRun || outcome.Run.ReportID == "" {
		t.Fatalf("outcome = %+v", outcome.Run)
	}
	filed, _ := f.reports.List()
	if len(filed) != 1 || !strings.Contains(filed[0].Message, "the forge could not be read for it, and not every check") ||
		!strings.Contains(filed[0].Message, "will not be read again") || strings.Contains(filed[0].Message, "looked at again") {
		t.Fatalf("reports = %+v", filed)
	}
	f.now = f.now.Add(10 * time.Minute)
	asked := len(reader.asked)
	f.lookForge(t)
	if len(reader.asked) != asked || len(f.forgeRuns(t)) != 1 {
		t.Fatal("a commit settled past its wait limit was read again")
	}
}
