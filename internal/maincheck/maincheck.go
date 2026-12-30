// Package maincheck is the supervisor's run of the project's main_checks on the
// head of the target branch, every execution.main_check_interval, whenever the
// branch has moved since the last run.
//
// It exists for a check a project has taken off each change and runs on what
// has landed instead. In this repository that is the race check: race point 4
// of guarantee 9 in docs/designs/one-owner-for-each-guarantee.md, and the
// precondition the merge queue's declared check list waits on in
// docs/designs/merge-queue-design.md, section 7.1. The harness knows nothing about
// what the commands are; it runs the ones the project lists.
//
// A run reads where the branch stands on the remote, fetches it, and checks it
// out detached in a worktree of its own under the product's state directory,
// never in the operator's checkout and never moving a branch. Every check runs
// whole there through the shared checks runner, heavy-check permits included,
// at a lower priority than the harness's own processes (checks.Request.Yield),
// and the worktree is removed afterwards however the run ended. The run is
// recorded with the commit, the time and how each check ended
// (runstate.MainCheckStore). A check that fails has its failing tests run once
// more on the same commit (runFailingAgain). A test that passes then fails
// only under load, and is reported at warning as that, unless it did the same
// in an earlier run within seven days, which is reported at critical naming
// both occasions (reportUnderLoad). One that fails again, a failure that names
// no test, or one whose second run could not be made, files a critical report
// naming the commit, both runs' failing tests, the last commit that passed and
// the commits between, and leaves its priority to the Lead Product Manager. Before the worktree goes, each failing test's output from both runs
// is kept, masked, in one file per run that the record and either report name
// (keepOutput, in output.go). Either way the next run waits for the branch to
// move.
//
// The schedule is kept in that record rather than in memory, so the supervisor
// restarting into a new build neither starts a run early nor forgets one is
// due: the next run is due an interval after the latest one started, or, after
// a run that could not run, ten minutes after it ended. A run
// under way holds the supervisor's move onto a new build back until it ends
// (Underway), as a release cut does, because a whole race suite takes longer
// than the gap between two landings.
//
// Where the project names main_forge_checks, the same resident also reads the
// forge's result for those checks on the head (forge.go). That reading is a
// second source in the same record, read for its standing on its own, and it
// runs nothing here. A project may use either source or both; one that names
// no forge checks behaves exactly as it did before the forge source existed.
package maincheck

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/repowrite"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// Name is how the run is named in what the supervisor says.
const Name = "checks on main"

// gitTimeout bounds each local Git question, and fetchTimeout each one that
// reaches the remote. checkoutTimeout bounds writing a whole tree into a new
// worktree, which on a loaded machine takes far longer than a small question.
const (
	gitTimeout      = time.Minute
	fetchTimeout    = 5 * time.Minute
	checkoutTimeout = 10 * time.Minute
)

// FailingTestsVariable is the environment variable a check run a second time
// is given, naming the tests and packages its first run's output named
// failing, one to a line (checks.FailingNames). A check that reads it runs
// only those; one that does not runs as it always does. It is the variable a
// run's one rerun of a failure confined to untouched tests is given too
// (checks.FailingTestsVariable).
const FailingTestsVariable = checks.FailingTestsVariable

// retryAfter is how soon after a run that could not run the next is tried,
// instead of waiting out the whole interval. The regular schedule is unchanged.
const retryAfter = 10 * time.Minute

// maxCommitsBetween bounds how many commits a report lists between the last
// commit that passed and the one that failed.
const maxCommitsBetween = 20

// CheckRunner runs one list of checks. It is satisfied by checks.Runner.
type CheckRunner interface {
	Run(ctx context.Context, request checks.Request, sink func(execution.Event) error) ([]checks.Result, uint64, error)
}

// Runs is the record of runs. It is satisfied by *runstate.MainCheckStore.
type Runs interface {
	List() ([]runstate.MainCheckRun, error)
	Append(runstate.MainCheckRun) error
}

// Reports is where a failure's report is filed. It is satisfied by
// *runstate.ReportStore.
type Reports interface {
	Append(report.Report) error
}

// Check is the run on main as a resident of the supervisor.
type Check struct {
	// Every is the interval, from execution.main_check_interval, and Commands
	// the checks, from main_checks.
	Every    time.Duration
	Commands []string
	// Repository is the primary checkout, which the worktree is made from and
	// Git is asked in. Remote is the remote the branch is read from. Branch is
	// the target branch; empty reads the branch the primary checkout is on at
	// each run, which is the branch runs land on.
	Repository string
	Remote     string
	Branch     string
	// WorkRoot is the directory under the product's state the run's worktree
	// is made in.
	WorkRoot string
	// OutputRoot is the directory under the product's state each run's file of
	// failing test output is kept in (keepOutput), and empty keeps none.
	// RedactValues are the values masked in that output, the ones the checks
	// runner masks; every secret recognized by its shape is masked as well.
	OutputRoot   string
	RedactValues []string
	// Git runs Git, and Checks runs the checks.
	Git    execution.ProcessRunner
	Checks CheckRunner
	// CheckTimeout is the budget each check gets; there is no bound on the
	// list, as for landing checks.
	CheckTimeout time.Duration
	Runs         Runs
	Reports      Reports
	Product      domain.ProductID
	RepositoryID string
	Build        string
	Now          func() time.Time
	Log          func(format string, args ...any)
	// ForgeChecks are the checks named in main_forge_checks, read from Forge
	// for the head of the branch every forgeLookEvery, and ForgeWaitLimit
	// execution.main_forge_wait_limit (forge.go). Empty reads nothing from the
	// forge.
	ForgeChecks    []string
	ForgeWaitLimit time.Duration
	Forge          Forge
	// Moving, where wired, is read before a run or a reading of the forge
	// starts: while the state is being moved to the new home, or whether it is
	// cannot be read, neither starts and both stay due until the move has ended.
	Moving runstate.MovingReader
	// Passages, where wired, is each agreed passage that names one of the given
	// checks as its evidence in the documents at a commit, in words, for the
	// report of a failure to name. An error comes beside whatever could be read.
	Passages func(ctx context.Context, commit string, failed []string) ([]string, error)

	held    runstate.MovingHold
	nextDue time.Time
	running *underway
	// forgeNextDue and forgeRunning are the forge reading's own schedule and
	// look under way. askedFor is the commit asked holds, for each check the
	// forge was asked to run again on it, what asking came to.
	forgeNextDue time.Time
	forgeRunning chan Outcome
	askedFor     string
	asked        map[string]string
	// recording keeps the two sources' writes to the record one at a time.
	recording sync.Mutex
}

type underway struct {
	started time.Time
	done    chan Outcome
}

// Outcome is what one look's run came to.
type Outcome struct {
	// Run is the run recorded, and Recorded whether there was one: a branch
	// that had not moved records nothing.
	Run      runstate.MainCheckRun
	Recorded bool
	// Said is what the supervisor's log says about it.
	Said string
}

// Name is how the run is named in what the supervisor says.
func (c *Check) Name() string { return Name }

// Describe is the run's line: its interval, and what the latest run came to.
func (c *Check) Describe() string {
	var said []string
	if len(c.Commands) > 0 {
		here := fmt.Sprintf("every %s, whenever the branch has moved: %s", c.every(), strings.Join(c.Commands, "; "))
		if c.running != nil {
			here += fmt.Sprintf("; a run has been under way since %s", runstate.LocalStamp(c.running.started))
		}
		said = append(said, here)
	}
	if len(c.ForgeChecks) > 0 {
		said = append(said, fmt.Sprintf("from the forge, looked at every %s, waiting up to %s from each head's commit: %s", forgeLookEvery, c.forgeWaitLimit(), strings.Join(c.ForgeChecks, ", ")))
	}
	return strings.Join(said, "; and ")
}

// Underway is what holds the supervisor's move onto a new build back while a
// run is under way, in words that finish "it moves onto it", and empty when no
// run is.
func (c *Check) Underway() string {
	c.collect()
	if c.running == nil {
		return ""
	}
	return fmt.Sprintf("once the run of the checks on main under way since %s has finished", runstate.LocalStamp(c.running.started))
}

// Look starts a run when one is due and none is under way. It never returns an
// error: a run that could not be made is recorded and said, and the next one
// is due ten minutes after it ended (see finish); any other run is followed by
// one at the ordinary interval.
func (c *Check) Look(ctx context.Context, now time.Time) {
	c.collect()
	c.collectForge()
	c.lookForge(ctx, now)
	if len(c.Commands) == 0 && len(c.ForgeChecks) > 0 {
		return
	}
	if c.running != nil {
		return
	}
	if c.nextDue.IsZero() {
		c.nextDue = c.dueFromRecord()
	}
	if !c.nextDue.IsZero() && now.Before(c.nextDue) {
		return
	}
	if c.held.Holds(c.Moving, "a run of the checks on main was", c.log) {
		return
	}
	c.nextDue = now.Add(c.every())
	if len(c.Commands) == 0 || c.Git == nil || c.Checks == nil || c.Runs == nil {
		c.log("the checks on main have no commands, Git, check runner or record wired, so nothing is run")
		return
	}
	started := &underway{started: now, done: make(chan Outcome, 1)}
	c.running = started
	go func() { started.done <- c.run(ctx, now) }()
}

// Wait blocks until a run under way has ended, and collects it. It is for a
// test, and for nothing that holds the supervisor's looks.
func (c *Check) Wait(ctx context.Context) (Outcome, bool) {
	if c.running == nil {
		return Outcome{}, false
	}
	select {
	case outcome := <-c.running.done:
		c.running = nil
		c.finish(outcome)
		return outcome, true
	case <-ctx.Done():
		return Outcome{}, false
	}
}

// NextDue is when the next run is due, zero before the first look.
func (c *Check) NextDue() time.Time { return c.nextDue }

func (c *Check) collect() {
	if c.running == nil {
		return
	}
	select {
	case outcome := <-c.running.done:
		c.running = nil
		c.finish(outcome)
	default:
	}
}

func (c *Check) finish(outcome Outcome) {
	if outcome.Said != "" {
		c.log("%s", outcome.Said)
	}
	if outcome.Recorded && outcome.Run.Outcome == runstate.MainCheckCouldNotRun {
		c.nextDue = outcome.Run.EndedAt.Add(c.retryAfter())
	}
}

// retryAfter is the wait before a run that could not run is tried again, never
// longer than the interval.
func (c *Check) retryAfter() time.Duration {
	return min(retryAfter, c.every())
}

// dueFromRecord is an interval after the latest recorded run started, and zero
// where none is recorded or the record cannot be read.
func (c *Check) dueFromRecord() time.Time {
	runs, err := c.Runs.List()
	if err != nil {
		c.log("the record of checks on main could not be read, so a run is due now: %v", err)
		return time.Time{}
	}
	latest := runstate.ReadMainCheckStanding(runs, runstate.MainCheckFromHere).Latest
	if latest == nil {
		return time.Time{}
	}
	if latest.Outcome == runstate.MainCheckCouldNotRun {
		return latest.EndedAt.Add(c.retryAfter())
	}
	return latest.StartedAt.Add(c.every())
}

// run is one run, off the supervisor's goroutine. It touches nothing of the
// resident's but its own channel.
func (c *Check) run(ctx context.Context, startedAt time.Time) Outcome {
	branch, err := c.branch(ctx)
	if err != nil {
		return c.record(ctx, runstate.MainCheckRun{Branch: "unknown", StartedAt: startedAt, Outcome: runstate.MainCheckCouldNotRun,
			Detail: fmt.Sprintf("which branch runs land on could not be read: %v", err)})
	}
	commit, readFrom, err := c.head(ctx, branch)
	if err != nil {
		return c.record(ctx, runstate.MainCheckRun{Branch: branch, StartedAt: startedAt, Outcome: runstate.MainCheckCouldNotRun,
			Detail: fmt.Sprintf("the head of %s could not be read: %v", branch, err)})
	}
	runs, err := c.Runs.List()
	if err != nil {
		return c.record(ctx, runstate.MainCheckRun{Branch: branch, Commit: commit, StartedAt: startedAt, Outcome: runstate.MainCheckCouldNotRun,
			Detail: fmt.Sprintf("the record of earlier runs could not be read, so whether %s has moved is not known: %v", branch, err)})
	}
	standing := runstate.ReadMainCheckStanding(runs, runstate.MainCheckFromHere)
	if last := standing.LatestResult; last != nil && last.Commit == commit && last.Branch == branch {
		return Outcome{Said: fmt.Sprintf("the checks on main did not run: %s is still at %s, which they %s on at %s", branch, short(commit), last.Outcome.Words(), runstate.LocalStamp(last.StartedAt))}
	}
	run := runstate.MainCheckRun{Branch: branch, Commit: commit, StartedAt: startedAt, Detail: readFrom}
	ended, kept, err := c.checkOut(ctx, commit)
	if err != nil {
		run.Outcome = runstate.MainCheckCouldNotRun
		run.Detail = joinDetail(run.Detail, err.Error())
		return c.record(ctx, run)
	}
	run.Checks, run.Outcome = ended, overall(ended)
	// The file is written before any report, so the report can name it.
	if path, err := c.keepOutput(run, kept); err != nil {
		run.Detail = joinDetail(run.Detail, fmt.Sprintf("the failing tests' output could not be kept: %v", err))
	} else {
		run.OutputFile = path
	}
	switch {
	case run.Outcome == runstate.MainCheckFailed:
		id, err := c.report(ctx, run, standing)
		if err != nil {
			run.Detail = joinDetail(run.Detail, fmt.Sprintf("the report of this failure could not be filed: %v", err))
		}
		run.ReportID = id
	case len(passedOnSecondRun(run.Checks)) > 0:
		id, err := c.reportUnderLoad(ctx, run, standing, repeatsUnderLoad(run, runs))
		if err != nil {
			run.Detail = joinDetail(run.Detail, fmt.Sprintf("the report of the tests that passed only on a second run could not be filed: %v", err))
		}
		// A run that could not run files its own report in record, which a
		// report id here would stop.
		if run.Outcome == runstate.MainCheckPassed {
			run.ReportID = id
		}
	}
	return c.record(ctx, run)
}

// record writes the run down and says what it came to.
func (c *Check) record(ctx context.Context, run runstate.MainCheckRun) Outcome {
	c.recording.Lock()
	defer c.recording.Unlock()
	run.SchemaVersion, run.ProductID = runstate.MainCheckRunSchemaVersion, c.Product
	// A forge result carries the end its checks gave; a run here ends now.
	if run.EndedAt.IsZero() {
		run.EndedAt = c.now()
	}
	run.StartedAt, run.EndedAt = run.StartedAt.UTC(), run.EndedAt.UTC()
	run.Detail = runstate.BoundMainCheckText(run.Detail)
	if run.Outcome == runstate.MainCheckCouldNotRun && run.ReportID == "" {
		if id, err := c.reportCouldNotRun(run); err != nil {
			run.Detail = runstate.BoundMainCheckText(joinDetail(run.Detail, fmt.Sprintf("the report of this could not be filed: %v", err)))
		} else {
			run.ReportID = id
		}
	}
	said := fmt.Sprintf("the checks on main %s", run.Outcome.Words())
	if run.Commit != "" {
		said += fmt.Sprintf(" on %s at %s", run.Branch, short(run.Commit))
	}
	if run.Detail != "" {
		said += ": " + run.Detail
	}
	if err := c.Runs.Append(run); err != nil {
		return Outcome{Run: run, Said: said + fmt.Sprintf("; the run could not be recorded: %v", err)}
	}
	return Outcome{Run: run, Recorded: true, Said: said}
}

// reportCouldNotRun files the report a run that could not run owes, once for
// each stretch of runs that could not run on one commit: a retry that finds the
// same trouble files nothing more, and the first run that could not run after
// one that did, or on another commit, does. It files nothing where no report
// pile is wired or the earlier runs cannot be read, and says why.
func (c *Check) reportCouldNotRun(run runstate.MainCheckRun) (string, error) {
	if c.Reports == nil {
		return "", errors.New("no report pile is wired")
	}
	runs, err := c.Runs.List()
	if err != nil {
		return "", fmt.Errorf("the record of earlier runs could not be read: %w", err)
	}
	if latest := runstate.LatestMainCheckRun(runs, run.From); latest != nil &&
		latest.Outcome == runstate.MainCheckCouldNotRun && latest.Commit == run.Commit && latest.Branch == run.Branch {
		return "", nil
	}
	subject := "the head of " + run.Branch
	if run.Commit != "" {
		subject = run.Branch + " at " + run.Commit
	}
	reason := run.Detail
	for _, check := range run.Checks {
		if check.Outcome == runstate.MainCheckCouldNotRun {
			reason = joinDetail(reason, check.Command+": "+check.Detail)
		}
	}
	message := fmt.Sprintf("The checks on main could not run on %s: %s. Main has no check coverage until a run finishes; the next try is within %s.",
		subject, firstOf(reason, "no reason was given"), c.retryAfter())
	if run.From == runstate.MainCheckFromForge {
		message = fmt.Sprintf("The forge's result for the checks on main could not be read on %s: %s. It is not taken as passed; the forge is looked at again within %s, and a later commit is read when the branch moves.",
			subject, firstOf(reason, "no reason was given"), forgeLookEvery)
	}
	id, err := report.NewID()
	if err != nil {
		return "", err
	}
	return id, c.Reports.Append(report.Report{
		SchemaVersion: report.SchemaVersion, ID: id, Role: report.HarnessReporter,
		RunID: "main-check:" + firstOf(run.Commit, run.Branch), Build: c.Build,
		ProductID: c.Product, RepositoryID: c.RepositoryID, Severity: report.SeverityWarning,
		Message: oneline.Fold(message, report.MaxMessageBytes-len(oneline.Marker)), RecordedAt: c.now().UTC(),
	})
}

// summarize is how each check ended.
func summarize(results []checks.Result) []runstate.MainCheckResult {
	ended := make([]runstate.MainCheckResult, 0, len(results))
	for _, result := range results {
		ended = append(ended, ending(result))
	}
	return ended
}

// ending is how one check ended.
func ending(result checks.Result) runstate.MainCheckResult {
	check := runstate.MainCheckResult{Command: result.Command, Took: max(result.Elapsed(), 0)}
	switch {
	case result.Passed:
		check.Outcome = runstate.MainCheckPassed
	case result.CouldNotRun != "" || result.NotLaunched:
		check.Outcome = runstate.MainCheckCouldNotRun
		check.Detail = runstate.BoundMainCheckText(firstOf(result.CouldNotRun, "it was stopped before it started"))
	default:
		check.Outcome = runstate.MainCheckFailed
		check.FailingTests = runstate.BoundMainCheckFailingTests(checks.FailingNames(result))
		if len(check.FailingTests) == 0 {
			check.Detail = runstate.BoundMainCheckText(endedNamingNoTest(result))
		}
	}
	return check
}

// endedNamingNoTest says how a check that failed naming no failing test ended:
// what stopped it, where something did, and its exit code only where it
// exited by itself. A stopped process's exit code is -1 whatever stopped it,
// so the code alone tells a reader nothing.
func endedNamingNoTest(result checks.Result) string {
	ran := max(result.Elapsed(), 0).Round(time.Second)
	if of, limit, ok := result.TimeLimit(); ok {
		switch of {
		case checks.LimitOfStage:
			return fmt.Sprintf("it was stopped after %s because the checks together reached their time limit of %s, and named no failing test", ran, limit)
		case checks.LimitOfRun:
			return fmt.Sprintf("it was stopped after %s because the work that started the checks reached its deadline, which left it %s, and named no failing test", ran, limit)
		default:
			return fmt.Sprintf("it was stopped after %s because it reached its time limit of %s, and named no failing test", ran, limit)
		}
	}
	switch {
	case result.StoppedByCaller:
		return fmt.Sprintf("it was stopped after %s because the work that started the checks was stopped, as the harness stops its work when it stops or restarts, and named no failing test", ran)
	case result.Process.Status == execution.ProcessStalled:
		return fmt.Sprintf("it was stopped after %s because it printed nothing for longer than a check may stay silent, and named no failing test", ran)
	case result.Process.Status == execution.ProcessCancelled:
		return fmt.Sprintf("it was cancelled after %s, though neither a time limit nor the work that started the checks stopped it, and named no failing test", ran)
	case result.Process.Status == execution.ProcessTimedOut:
		return fmt.Sprintf("it was reported out of time after %s, before any time limit it was given had run out, and named no failing test", ran)
	}
	return "it " + execution.Ending(result.Process, nil) + " and named no failing test"
}

// overall is the run's ending: failed where any check failed, could not run
// where none failed and one could not run or none ran at all, and passed only
// where every check passed, a check that passed on its second run included.
func overall(ended []runstate.MainCheckResult) runstate.MainCheckOutcome {
	outcome := runstate.MainCheckPassed
	if len(ended) == 0 {
		outcome = runstate.MainCheckCouldNotRun
	}
	for _, check := range ended {
		switch check.Outcome {
		case runstate.MainCheckFailed:
			return runstate.MainCheckFailed
		case runstate.MainCheckCouldNotRun:
			outcome = runstate.MainCheckCouldNotRun
		}
	}
	return outcome
}

// runFailingAgain runs each check that failed naming its failing tests once
// more, on the same commit in the same worktree, told only those tests, and
// records how that second run ended in place of the first, which it keeps as
// the check's FirstRun.
//
// The harness knows nothing of a project's test runner, so it cannot narrow a
// check itself. It names the failing tests to the check in
// FailingTestsVariable, and a check that reads it runs only them; this
// repository's `make race` does (scripts/rerun-failing.sh). A check that does
// not read it runs whole again, which still answers the same question. A
// check whose output named no failing test is not run again, because there is
// nothing to narrow it to, and it stays failed.
//
// Its purpose is the test that fails only on a loaded machine: the whole race
// suite on main runs beside everything else the machine is doing, and a test
// that fails there and passes on its own is reported at warning as failing
// under load (reportUnderLoad) rather than as a broken branch. A test that
// fails both times is the critical failure it always was.
func (c *Check) runFailingAgain(ctx context.Context, path, commit string, ended []runstate.MainCheckResult, kept *failingOutput) {
	for i, check := range ended {
		if check.Outcome != runstate.MainCheckFailed || len(check.FailingTests) == 0 {
			continue
		}
		first := runstate.MainCheckFirstRun{Took: check.Took, FailingTests: append([]string(nil), check.FailingTests...)}
		budget := MaxOutputPerCheck
		if output := kept.find(check.Command); output != nil {
			budget -= output.first.spent()
		}
		captured := newOutputCaptures(c.redactor(), budget)
		results, _, err := c.Checks.Run(ctx, checks.Request{
			RunID:     "main-check-" + short(commit) + "-again",
			Directory: path,
			Commands:  []string{check.Command},
			Env:       []string{FailingTestsVariable + "=" + strings.Join(check.FailingTests, "\n")},
			Timeout:   c.CheckTimeout,
			Unbounded: true,
			Permit:    checks.PermitRequest{Commit: commit},
			Yield:     true,
		}, captured.sink)
		// A second run that could not be made leaves the first run's failure
		// standing, with the reason it was not run again.
		again := check
		switch {
		case len(results) == 0:
			first.NotRunAgain = "it was not started"
			if err != nil {
				first.NotRunAgain = runstate.BoundMainCheckText(err.Error())
			}
		case ending(results[0]).Outcome == runstate.MainCheckCouldNotRun:
			first.NotRunAgain = ending(results[0]).Detail
		default:
			again = ending(results[0])
			again.Command = check.Command
			if output := kept.find(check.Command); output != nil {
				output.second = captured.result(results[0])
			}
		}
		again.FirstRun = &first
		ended[i] = again
	}
}

// passedOnSecondRun is the checks that failed and then passed when their
// failing tests were run once more.
func passedOnSecondRun(ended []runstate.MainCheckResult) []runstate.MainCheckResult {
	var passed []runstate.MainCheckResult
	for _, check := range ended {
		if check.FirstRun != nil && check.Outcome == runstate.MainCheckPassed {
			passed = append(passed, check)
		}
	}
	return passed
}

// repeatWindow is how far back a test that failed and then passed on a second
// run is looked for in earlier runs. Doing so twice within it makes the
// second occasion critical (reportUnderLoad).
const repeatWindow = 7 * 24 * time.Hour

// repeat is a name that failed and then passed on a second run in this run,
// and the latest earlier run on this machine, within repeatWindow, in which it
// did the same.
type repeat struct {
	name    string
	earlier runstate.MainCheckRun
}

// repeatsUnderLoad is each name this run failed and then passed on a second
// run that an earlier run on this machine, started within repeatWindow before
// this one, also failed and then passed on a second run. Names are matched as
// the check's output gave them, so a package a runner names beside its
// failing tests matches as well as a test does.
func repeatsUnderLoad(run runstate.MainCheckRun, earlier []runstate.MainCheckRun) []repeat {
	since := run.StartedAt.Add(-repeatWindow)
	var found []repeat
	seen := map[string]bool{}
	for _, check := range passedOnSecondRun(run.Checks) {
		for _, name := range check.FirstRun.FailingTests {
			if seen[name] {
				continue
			}
			seen[name] = true
			var latest *runstate.MainCheckRun
			for i := range earlier {
				candidate := &earlier[i]
				if candidate.From != runstate.MainCheckFromHere || candidate.Branch != run.Branch ||
					!candidate.StartedAt.Before(run.StartedAt) || candidate.StartedAt.Before(since) ||
					!passedOnSecondRunNaming(candidate.Checks, name) {
					continue
				}
				if latest == nil || candidate.StartedAt.After(latest.StartedAt) {
					latest = candidate
				}
			}
			if latest != nil {
				found = append(found, repeat{name: name, earlier: *latest})
			}
		}
	}
	return found
}

// passedOnSecondRunNaming reports whether one of the checks failed naming name
// and then passed when its failing tests were run once more.
func passedOnSecondRunNaming(ended []runstate.MainCheckResult, name string) bool {
	for _, check := range passedOnSecondRun(ended) {
		for _, failed := range check.FirstRun.FailingTests {
			if failed == name {
				return true
			}
		}
	}
	return false
}

// reportUnderLoad files the report a run owes for the tests that failed on
// its first run and passed when run once more on the same commit. Once, they
// fail under load rather than on that commit's code, so the report is a
// warning: nobody has to drop what they are doing, but each is a fix of its
// own. Where any of them did the same in an earlier run within repeatWindow,
// the report is critical and names both occasions, the last clean commit and
// the commits between, as every critical report of a run here does, because a test that keeps
// doing this is either a race or a test that cannot be trusted, and either
// blocks reliable execution. The run counts as passed either way, and not as
// clean, so the last clean commit stays where it was.
func (c *Check) reportUnderLoad(ctx context.Context, run runstate.MainCheckRun, standing runstate.MainCheckStanding, repeats []repeat) (string, error) {
	if c.Reports == nil {
		return "", errors.New("no report pile is wired")
	}
	var said []string
	for _, check := range passedOnSecondRun(run.Checks) {
		said = append(said, fmt.Sprintf("%q failed in %s naming %s, and passed in %s when only those tests were run once more",
			check.Command, check.FirstRun.Took.Round(time.Second), strings.Join(check.FirstRun.FailingTests, ", "), check.Took.Round(time.Second)))
	}
	severity := report.SeverityWarning
	message := fmt.Sprintf("Tests failing under load on %s at commit %s, in the run of the checks on main started at %s%s: %s. "+
		"They passed on the same commit when run again, so the branch is not broken by them, and the next run of the checks on main is at its usual time. "+
		"Each still fails when the machine is busy and is a reliability fix of its own.",
		run.Branch, run.Commit, runstate.LocalStamp(run.StartedAt), outputPointer(run), strings.Join(said, "; "))
	if len(repeats) > 0 {
		severity = report.SeverityCritical
		var before []string
		for _, earlier := range repeats {
			occasion := fmt.Sprintf("%s also failed and then passed when run once more on commit %s, in the run started at %s",
				earlier.name, earlier.earlier.Commit, runstate.LocalStamp(earlier.earlier.StartedAt))
			if earlier.earlier.ReportID != "" {
				occasion += fmt.Sprintf(" (report %s)", earlier.earlier.ReportID)
			}
			before = append(before, occasion)
		}
		message = fmt.Sprintf("The same tests failed and then passed when run once more for the second time within seven days on %s. "+
			"This time it was commit %s, in the run of the checks on main started at %s%s: %s. Before that, %s.%s "+
			"A test that keeps doing this is either a race or a test that cannot be trusted, and either blocks reliable execution, so it is reliability work; "+
			"its priority is the Lead Product Manager's to set under the operating rules. "+
			"The run counts as passed but not as clean, so the last clean commit stays where it was, and the next run of the checks on main is at its usual time.",
			run.Branch, run.Commit, runstate.LocalStamp(run.StartedAt), outputPointer(run), strings.Join(said, "; "), strings.Join(before, "; "), c.lastClean(ctx, run, standing))
	}
	id, err := report.NewID()
	if err != nil {
		return "", err
	}
	return id, c.Reports.Append(report.Report{
		SchemaVersion: report.SchemaVersion, ID: id, Role: report.HarnessReporter,
		RunID: "main-check:" + run.Commit, Build: c.Build,
		ProductID: c.Product, RepositoryID: c.RepositoryID, Severity: severity,
		Message: oneline.Fold(message, report.MaxMessageBytes-len(oneline.Marker)), RecordedAt: c.now().UTC(),
	})
}

// report files the critical report a failed run owes.
func (c *Check) report(ctx context.Context, run runstate.MainCheckRun, standing runstate.MainCheckStanding) (string, error) {
	if c.Reports == nil {
		return "", errors.New("no report pile is wired")
	}
	message := c.failureMessage(ctx, run, standing)
	id, err := report.NewID()
	if err != nil {
		return "", err
	}
	return id, c.Reports.Append(report.Report{
		SchemaVersion: report.SchemaVersion, ID: id, Role: report.HarnessReporter,
		RunID: "main-check:" + run.Commit, Build: c.Build,
		ProductID: c.Product, RepositoryID: c.RepositoryID, Severity: report.SeverityCritical,
		Message: oneline.Fold(message, report.MaxMessageBytes-len(oneline.Marker)), RecordedAt: c.now().UTC(),
	})
}

// failureMessage says which checks failed on which commit, naming the failing
// tests, the last commit that passed and the commits between.
func (c *Check) failureMessage(ctx context.Context, run runstate.MainCheckRun, standing runstate.MainCheckStanding) string {
	var failed []string
	again, once := false, false
	for _, check := range run.Checks {
		if check.Outcome != runstate.MainCheckFailed {
			continue
		}
		named := "its failing tests could not be named from its output"
		if len(check.FailingTests) > 0 {
			named = "failing: " + strings.Join(check.FailingTests, ", ")
		}
		switch first := check.FirstRun; {
		case first == nil:
			once = true
			failed = append(failed, fmt.Sprintf("%q (%s, so it was not run again)", check.Command, named))
		case first.NotRunAgain != "":
			once = true
			failed = append(failed, fmt.Sprintf("%q (%s; running those tests once more could not be done: %s)",
				check.Command, named, first.NotRunAgain))
		default:
			again = true
			failed = append(failed, fmt.Sprintf("%q (first run failed in %s, failing: %s; run again with only those tests, it failed again in %s, %s)",
				check.Command, first.Took.Round(time.Second), strings.Join(first.FailingTests, ", "), check.Took.Round(time.Second), named))
		}
	}
	message := c.withPassages(ctx, run, fmt.Sprintf("The checks run on %s failed on commit %s, in the run started at %s%s: %s.",
		run.Branch, run.Commit, runstate.LocalStamp(run.StartedAt), outputPointer(run), strings.Join(failed, "; ")))
	if subject := c.subject(ctx, run.Commit); subject != "" {
		message += fmt.Sprintf(" That commit is %q.", subject)
	}
	message += c.lastClean(ctx, run, standing)
	if previous := standing.LatestResult; previous != nil && previous.Outcome == runstate.MainCheckFailed {
		message += fmt.Sprintf(" The run before this one, on %s, failed too.", short(previous.Commit))
	}
	if again {
		message += " Failing twice on the same commit, it is not a test failing under load."
	}
	if once {
		message += " Where a failure was not run again, whether it fails under load is not known."
	}
	message += " It blocks reliable execution, so it is reliability work; its priority is the Lead Product Manager's to set under the operating rules. More work landing on this branch lands on it."
	return message
}

// maxPassagesBytes bounds the passages a failure's report names, so the rest of
// the report keeps its room.
const maxPassagesBytes = 1500

// withPassages is the opening of a failure's report, which says what failed,
// with the agreed passages the failing checks are evidence for after it
// (docs/designs/verification-made-real.md, ruling 7). A long opening is cut
// rather than losing them.
func (c *Check) withPassages(ctx context.Context, run runstate.MainCheckRun, opening string) string {
	if c.Passages == nil {
		return opening
	}
	var failed []string
	for _, check := range run.Checks {
		if check.Outcome == runstate.MainCheckFailed {
			failed = append(failed, check.Command)
		}
	}
	passages, err := c.Passages(ctx, run.Commit, failed)
	said := ""
	if len(passages) > 0 {
		named := 0
		list := ""
		for _, passage := range passages {
			next := oneline.Fold(passage, 400)
			if named > 0 {
				next = "; " + next
			}
			if len(list)+len(next) > maxPassagesBytes {
				break
			}
			list += next
			named++
		}
		if left := len(passages) - named; left > 0 {
			list += fmt.Sprintf("; and %d more", left)
		}
		said = " What failed is the evidence for these agreed passages, which the product now breaks: " + list + "."
	}
	if err != nil {
		said += " Which agreed passages it is evidence for could not all be read: " + strings.TrimSuffix(oneline.Fold(err.Error(), 300), ".") + "."
	}
	if room := report.MaxMessageBytes - len(oneline.Marker) - len(said); said != "" && len(opening) > room {
		opening = oneline.Fold(opening, room-len(oneline.Marker))
	}
	return opening + said
}

// lastClean is the sentences every critical report of a run here ends its
// account with: the last commit whose run passed on its first try, and the
// commits that landed between it and run's, or that there is none.
func (c *Check) lastClean(ctx context.Context, run runstate.MainCheckRun, standing runstate.MainCheckStanding) string {
	clean := standing.LatestPassed
	if clean == nil || clean.Branch != run.Branch {
		return " No earlier run on this branch passed on its first try, so there is no last clean commit to compare with."
	}
	said := fmt.Sprintf(" The last commit they passed on is %s, at %s.", clean.Commit, runstate.LocalStamp(clean.StartedAt))
	if between := c.between(ctx, clean.Commit, run.Commit); between != "" {
		said += " " + between
	}
	return said
}

// outputPointer is the clause a failure's report names the run's file of
// failing test output in, and empty where none was kept. It comes straight
// after the commit and the time, so it survives the cut an admission makes of
// a report's words into the notes of the work admitted from it, which are
// what the developer run that takes that work is given.
func outputPointer(run runstate.MainCheckRun) string {
	if run.OutputFile == "" {
		return ""
	}
	return fmt.Sprintf(" (each failing test's output from both runs is kept in %s)", run.OutputFile)
}

// between lists the commits after clean up to and including failed.
func (c *Check) between(ctx context.Context, clean, failed string) string {
	count, err := c.git(ctx, gitTimeout, "rev-list", "--count", clean+".."+failed)
	if err != nil {
		return ""
	}
	listed, err := c.git(ctx, gitTimeout, "log", "--format=%h %s", "-n", strconv.Itoa(maxCommitsBetween), clean+".."+failed)
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(listed), "\n")
	said := fmt.Sprintf("%s commit(s) landed between them: %s", strings.TrimSpace(count), strings.Join(lines, "; "))
	if n, err := strconv.Atoi(strings.TrimSpace(count)); err == nil && n > len(lines) {
		said += fmt.Sprintf("; and %d earlier", n-len(lines))
	}
	return said + "."
}

func (c *Check) subject(ctx context.Context, commit string) string {
	out, err := c.git(ctx, gitTimeout, "log", "-1", "--format=%s", commit)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// branch is the configured target branch, or the one the primary checkout is
// on.
func (c *Check) branch(ctx context.Context) (string, error) {
	if c.Branch != "" {
		return c.Branch, nil
	}
	out, err := c.git(ctx, gitTimeout, "symbolic-ref", "--quiet", "--short", "HEAD")
	if err != nil {
		return "", err
	}
	branch := strings.TrimSpace(out)
	if branch == "" {
		return "", errors.New("the primary checkout is on no branch")
	}
	return branch, nil
}

// Head is the commit the target branch is at, read from the remote where it can
// be and fetched so it can be checked out, and from the local branch otherwise.
func (c *Check) Head(ctx context.Context) (string, error) {
	branch, err := c.branch(ctx)
	if err != nil {
		return "", fmt.Errorf("which branch runs land on could not be read: %w", err)
	}
	commit, _, err := c.head(ctx, branch)
	return commit, err
}

// head is the commit the remote has the branch at, fetched so it is here to
// check out. Where the remote cannot be read the local branch is used, and the
// second answer says so.
func (c *Check) head(ctx context.Context, branch string) (string, string, error) {
	ref := "refs/heads/" + branch
	remote := c.remote()
	out, remoteErr := c.gitWith(ctx, fetchTimeout, execution.ForgeEnvironment(nil), "ls-remote", remote, ref)
	if remoteErr == nil {
		object, _, found := strings.Cut(strings.TrimSpace(out), "\t")
		switch {
		case !found || object == "":
			remoteErr = fmt.Errorf("%s has no branch %s", remote, branch)
		default:
			if _, err := c.gitWith(ctx, fetchTimeout, execution.ForgeEnvironment(nil), "fetch", "--quiet", remote, ref); err != nil {
				remoteErr = err
			} else if _, err := c.git(ctx, gitTimeout, "cat-file", "-e", object+"^{commit}"); err != nil {
				remoteErr = fmt.Errorf("%s has %s at %s, which the fetch did not bring here", remote, branch, object)
			} else {
				return object, "", nil
			}
		}
	}
	local, err := c.git(ctx, gitTimeout, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	if err != nil {
		return "", "", errors.Join(remoteErr, err)
	}
	return strings.TrimSpace(local), fmt.Sprintf("%s could not be read (%v), so the local %s was checked", remote, remoteErr, branch), nil
}

// checkOut runs the checks in a worktree of the commit's own, runs the
// failing tests of any that failed once more there (runFailingAgain), and
// removes the worktree afterwards however they ended.
func (c *Check) checkOut(ctx context.Context, commit string) ([]runstate.MainCheckResult, *failingOutput, error) {
	return c.runOn(ctx, commit, "main")
}

// RunOn runs Commands whole on commit in a worktree of its own named name inside
// WorkRoot, removed afterwards, and answers how each check ended. A check that
// failed has its failing tests run once more, as on the target branch, and its
// result names the file its failing tests' output is kept in under OutputRoot.
// Nothing is recorded or reported: that is the caller's.
func (c *Check) RunOn(ctx context.Context, commit, name string) ([]runstate.MainCheckResult, error) {
	startedAt := c.now()
	ended, kept, err := c.runOn(ctx, commit, name)
	if err == nil {
		c.keepFor(ctx, commit, startedAt, ended, kept)
	}
	return ended, err
}

// runOn is RunOn, also answering what it kept of each failed check's output
// from both its runs, which is nil where no check failed.
func (c *Check) runOn(ctx context.Context, commit, name string) ([]runstate.MainCheckResult, *failingOutput, error) {
	if err := os.MkdirAll(c.WorkRoot, 0o700); err != nil {
		return nil, nil, fmt.Errorf("create %s: %w", c.WorkRoot, err)
	}
	path := filepath.Join(c.WorkRoot, name)
	if err := c.clearLeftover(ctx, path); err != nil {
		return nil, nil, err
	}
	if _, err := c.git(ctx, checkoutTimeout, "worktree", "add", "--detach", path, commit); err != nil {
		return nil, nil, fmt.Errorf("check out %s: %w", short(commit), err)
	}
	defer func() {
		cleanup := context.WithoutCancel(ctx)
		_, _ = c.git(cleanup, gitTimeout, "worktree", "remove", "--force", path)
	}()
	captured := newOutputCaptures(c.redactor(), maxFirstRunOutput)
	results, _, err := c.Checks.Run(ctx, checks.Request{
		RunID:     "main-check-" + short(commit),
		Directory: path,
		Commands:  append([]string(nil), c.Commands...),
		Timeout:   c.CheckTimeout,
		Unbounded: true,
		Permit:    checks.PermitRequest{Commit: commit},
		// A whole run keeps the machine busy for twenty minutes and more, and
		// at its own priority it slowed every tracker call the harness made
		// meanwhile (checks/yield.go).
		Yield: true,
	}, captured.sink)
	if err != nil && len(results) == 0 {
		return nil, nil, fmt.Errorf("the checks could not be run: %w", err)
	}
	ended := summarize(results)
	if overall(ended) != runstate.MainCheckFailed {
		return ended, nil, nil
	}
	kept := &failingOutput{}
	for index, check := range ended {
		if check.Outcome == runstate.MainCheckFailed {
			kept.checks = append(kept.checks, &checkOutput{command: check.Command, first: captured.result(results[index])})
		}
	}
	c.runFailingAgain(ctx, path, commit, ended, kept)
	return ended, kept, nil
}

// clearLeftover removes what an earlier run left at the run's own path: a
// worktree Git still lists, one an interrupted `git worktree add` left locked
// as initializing, and a half-written directory Git no longer lists. It only
// ever removes the one directory of the run inside WorkRoot, held open so
// that nothing outside WorkRoot can be reached through it.
func (c *Check) clearLeftover(ctx context.Context, path string) error {
	// The lock an add ended part-way leaves is never somebody's to keep, and Git
	// refuses to remove a locked worktree on one force.
	_, _ = c.git(ctx, gitTimeout, "worktree", "unlock", path)
	_, _ = c.git(ctx, gitTimeout, "worktree", "remove", "--force", "--force", path)
	// The directory is resolved first because the primitive refuses a link in
	// the path it is given, and the state directory may sit under one.
	resolved, err := filepath.EvalSymlinks(c.WorkRoot)
	if err != nil {
		return fmt.Errorf("resolve %s: %w", c.WorkRoot, err)
	}
	root, err := repowrite.OpenPinnedRoot(resolved)
	if err != nil {
		return fmt.Errorf("open %s: %w", c.WorkRoot, err)
	}
	defer root.Close()
	if err := root.RemoveAll(filepath.Base(path)); err != nil {
		return fmt.Errorf("%s is in the way and could not be removed: %w", path, err)
	}
	_, _ = c.git(ctx, gitTimeout, "worktree", "prune")
	return nil
}

func (c *Check) git(ctx context.Context, timeout time.Duration, args ...string) (string, error) {
	return c.gitWith(ctx, timeout, execution.GitEnvironment(nil), args...)
}

func (c *Check) gitWith(ctx context.Context, timeout time.Duration, env []string, args ...string) (string, error) {
	result, err := c.Git.Run(ctx, execution.Command{Name: "git", Args: args, Dir: c.Repository, Env: env, Timeout: timeout}, nil)
	if err != nil {
		return "", fmt.Errorf("git %s: %w", args[0], err)
	}
	if result.Status != execution.ProcessSucceeded {
		return "", fmt.Errorf("git %s %s", args[0], execution.DescribeEnding(result, nil, strings.TrimSpace(result.Stderr)))
	}
	return result.Stdout, nil
}

func (c *Check) remote() string {
	if c.Remote == "" {
		return "origin"
	}
	return c.Remote
}

func (c *Check) every() time.Duration {
	if c.Every <= 0 {
		return config.DefaultMainCheckInterval.Duration()
	}
	return c.Every
}

func (c *Check) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

func (c *Check) log(format string, args ...any) {
	if c.Log != nil {
		c.Log(format, args...)
	}
}

func short(commit string) string {
	if len(commit) > 12 {
		return commit[:12]
	}
	return commit
}

func firstOf(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func joinDetail(earlier, later string) string {
	if earlier == "" {
		return later
	}
	return earlier + "; " + later
}
