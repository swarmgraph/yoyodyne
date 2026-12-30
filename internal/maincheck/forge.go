package maincheck

// The forge as a second source of main's checks
// (section 2 of docs/designs/checks-design.md).
//
// Where a project names main_forge_checks, the check of main reads the
// forge's result for those checks on the head of the target branch instead of
// running anything here for them. It looks every forgeLookEvery, a time held in
// code: it reads the head as the local run does, stops there where the record
// already holds a forge result for that commit, and otherwise asks the forge
// once for the named checks on that exact commit.
//
//   - Every named check ended passed or failed: the commit is recorded, from
//     the forge, with each check's link. A failure has its output read through
//     the forge adapter, kept masked in the run's output file, and files the
//     critical report a failure on main files.
//   - A check queued or running: nothing is recorded until the wait limit,
//     measured from the head commit's own commit time, has passed.
//   - A check cancelled, skipped, never started or ended in any other state
//     that judges nothing: the forge is asked once to run it again. Past the
//     wait limit the commit is recorded as could not run, naming which checks
//     and why, and never as passed.
//   - The forge cannot be read: could not run, with the forge's error, once
//     for each stretch on one commit; the next look tries again.
//
// A head that moves on before its checks finish is passed over: the newer
// head holds everything it held. Waiting is never written down. The wait limit
// is counted from the commit's time, which Git holds, so a restart starts no
// wait from zero; only which checks were asked to run again is held in
// memory, and after a restart one may be asked once more. The forge reading
// runs nothing here, so it holds no permit and never holds back the move onto
// a new build (Underway).

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// forgeLookEvery is how often the forge is looked at. It is held in code: the
// design fixes it, and a look at a commit already recorded asks the forge
// nothing.
const forgeLookEvery = 10 * time.Minute

// notStartedGrace is how long after the head's commit time a check the forge
// has not started at all is left before the forge is asked to run it: right
// after a push the forge has often not created its checks yet, and asking then
// would cancel and restart work it was about to begin.
const notStartedGrace = 30 * time.Minute

// Forge reads the forge's checks on a commit. It is satisfied by
// publish.GitHub.
type Forge interface {
	RequiredChecks(ctx context.Context, commit string, required []string) (publish.RequiredCheckReading, error)
	CheckOutput(ctx context.Context, check publish.RequiredCheck) (publish.CheckOutput, error)
	AskChecksAgain(ctx context.Context, commit string, checkRun int64) (string, error)
}

// lookForge starts a look at the forge when one is due and none is under way.
func (c *Check) lookForge(ctx context.Context, now time.Time) {
	if len(c.ForgeChecks) == 0 || c.forgeRunning != nil {
		return
	}
	if !c.forgeNextDue.IsZero() && now.Before(c.forgeNextDue) {
		return
	}
	if c.held.Holds(c.Moving, "a reading of the forge's checks on main was", c.log) {
		return
	}
	c.forgeNextDue = now.Add(forgeLookEvery)
	if c.Forge == nil || c.Git == nil || c.Runs == nil {
		c.log("the checks on main from the forge have no forge, Git or record wired, so nothing is read")
		return
	}
	done := make(chan Outcome, 1)
	c.forgeRunning = done
	go func() { done <- c.readForge(ctx, now) }()
}

// WaitForge blocks until a look at the forge under way has ended, and collects
// it. It is for a test.
func (c *Check) WaitForge(ctx context.Context) (Outcome, bool) {
	if c.forgeRunning == nil {
		return Outcome{}, false
	}
	select {
	case outcome := <-c.forgeRunning:
		c.forgeRunning = nil
		c.finishForge(outcome)
		return outcome, true
	case <-ctx.Done():
		return Outcome{}, false
	}
}

func (c *Check) collectForge() {
	if c.forgeRunning == nil {
		return
	}
	select {
	case outcome := <-c.forgeRunning:
		c.forgeRunning = nil
		c.finishForge(outcome)
	default:
	}
}

func (c *Check) finishForge(outcome Outcome) {
	if outcome.Said != "" {
		c.log("%s", outcome.Said)
	}
}

func (c *Check) forgeWaitLimit() time.Duration {
	if c.ForgeWaitLimit <= 0 {
		return config.DefaultMainForgeWaitLimit.Duration()
	}
	return c.ForgeWaitLimit
}

// readForge is one look, off the supervisor's goroutine. It touches nothing of
// the resident's but its own channel and the record of which checks it asked
// to run again, which only one look at a time reads.
func (c *Check) readForge(ctx context.Context, now time.Time) Outcome {
	couldNot := func(branch, commit, detail string) runstate.MainCheckRun {
		return runstate.MainCheckRun{From: runstate.MainCheckFromForge, Branch: branch, Commit: commit, StartedAt: now, Outcome: runstate.MainCheckCouldNotRun, Detail: detail}
	}
	branch, err := c.branch(ctx)
	if err != nil {
		return c.recordForgeTrouble(couldNot("unknown", "", fmt.Sprintf("which branch runs land on could not be read: %v", err)))
	}
	commit, readFrom, err := c.head(ctx, branch)
	if err != nil {
		return c.recordForgeTrouble(couldNot(branch, "", fmt.Sprintf("the head of %s could not be read: %v", branch, err)))
	}
	runs, err := c.Runs.List()
	if err != nil {
		return c.recordForgeTrouble(couldNot(branch, commit, fmt.Sprintf("the record of earlier results could not be read, so whether %s was already read is not known: %v", short(commit), err)))
	}
	committed, err := c.commitTime(ctx, commit)
	if err != nil {
		return c.recordForgeTrouble(couldNot(branch, commit, fmt.Sprintf("when %s was committed could not be read, so the wait for its checks cannot be measured: %v", short(commit), err)))
	}
	deadline := committed.Add(c.forgeWaitLimit())
	if said := forgeAlreadyRead(runs, branch, commit, deadline); said != "" {
		return Outcome{Said: said}
	}
	if c.askedFor != commit {
		c.askedFor, c.asked = commit, map[string]string{}
	}
	reading, err := c.Forge.RequiredChecks(ctx, commit, c.ForgeChecks)
	if err != nil {
		run := couldNot(branch, commit, joinDetail(readFrom, fmt.Sprintf("the forge could not be read: %v", err)))
		if !now.Before(deadline) {
			run.Detail = joinDetail(run.Detail, fmt.Sprintf("and the %s the checks are waited for has passed", c.forgeWaitLimit()))
			return c.recordForge(c.reportForgeSettled(run, "the forge could not be read for it, and"))
		}
		return c.recordForgeTrouble(run)
	}
	var ended, open []runstate.MainCheckResult
	var failed []publish.RequiredCheck
	var waiting []string
	for _, check := range reading.Checks {
		result := runstate.MainCheckResult{Command: check.Name, URL: check.URL}
		if !check.StartedAt.IsZero() && !check.CompletedAt.IsZero() {
			result.Took = max(check.CompletedAt.Sub(check.StartedAt), 0)
		}
		switch check.Result {
		case publish.CheckPassed:
			result.Outcome = runstate.MainCheckPassed
			ended = append(ended, result)
		case publish.CheckFailed:
			result.Outcome = runstate.MainCheckFailed
			ended = append(ended, result)
			failed = append(failed, check)
		case publish.CheckPending:
			waiting = append(waiting, check.Name)
			result.Outcome = runstate.MainCheckCouldNotRun
			result.Detail = fmt.Sprintf("it had not finished within %s of the commit", c.forgeWaitLimit())
			open = append(open, result)
		default:
			result.Outcome = runstate.MainCheckCouldNotRun
			result.Skipped = check.Result == publish.CheckSkipped
			result.Detail = c.askAgain(ctx, commit, check, now.Sub(committed))
			waiting = append(waiting, check.Name+" ("+string(check.Result)+")")
			open = append(open, result)
		}
	}
	if len(open) > 0 && now.Before(deadline) {
		return Outcome{Said: fmt.Sprintf("the checks on main from the forge are waited for on %s at %s until %s: %s", branch, short(commit), runstate.LocalStamp(deadline), strings.Join(waiting, ", "))}
	}
	run := runstate.MainCheckRun{From: runstate.MainCheckFromForge, Branch: branch, Commit: commit, Checks: append(ended, open...)}
	run.StartedAt, run.EndedAt = forgeSpan(reading.Checks, now)
	run.Detail = joinDetail(readFrom, "read from the forge at "+runstate.LocalStamp(now))
	if len(open) > 0 {
		// Recorded at the look, so the record shows the wait limit had passed.
		run.EndedAt = now
		run.Outcome = runstate.MainCheckCouldNotRun
		run.Detail = joinDetail(run.Detail, fmt.Sprintf("not every check passed or failed within %s of the commit, so it is not taken as passed", c.forgeWaitLimit()))
		// A failure the forge did report still stands as a failure.
		if overall(ended) == runstate.MainCheckFailed {
			run.Outcome = runstate.MainCheckFailed
		}
	} else {
		run.Outcome = overall(ended)
	}
	if len(failed) > 0 {
		kept := c.readFailures(ctx, run.Checks, failed)
		if path, err := c.keepOutput(run, kept); err != nil {
			run.Detail = joinDetail(run.Detail, fmt.Sprintf("the failing checks' output could not be kept: %v", err))
		} else {
			run.OutputFile = path
		}
	}
	if run.Outcome == runstate.MainCheckFailed {
		id, err := c.reportForgeFailure(ctx, run, runstate.ReadMainCheckStanding(runs, runstate.MainCheckFromForge))
		if err != nil {
			run.Detail = joinDetail(run.Detail, fmt.Sprintf("the report of this failure could not be filed: %v", err))
		}
		run.ReportID = id
	}
	if run.Outcome == runstate.MainCheckCouldNotRun {
		run = c.reportForgeSettled(run, "the forge was read, but")
	}
	return c.recordForge(run)
}

// reportForgeSettled files the warning a commit owes once its wait limit has
// passed without every named check passing or failing, and answers the run
// with the report named on it, so the warning for a forge that could not be
// read is not filed in its place. That warning would say the commit is read
// again, which is untrue here: the commit is settled and only a later commit
// is read. how says what the forge's answer was, ahead of the wait limit.
func (c *Check) reportForgeSettled(run runstate.MainCheckRun, how string) runstate.MainCheckRun {
	if c.Reports == nil {
		run.Detail = joinDetail(run.Detail, "the report of this could not be filed: no report pile is wired")
		return run
	}
	var reasons []string
	for _, check := range run.Checks {
		if check.Outcome == runstate.MainCheckCouldNotRun {
			reasons = append(reasons, check.Command+": "+check.Detail)
		}
	}
	said := ""
	if len(reasons) > 0 {
		said = " Not settled: " + strings.Join(reasons, "; ") + "."
	}
	message := fmt.Sprintf("The forge's checks on %s at commit %s have no result: %s not every check named in main_forge_checks (%s) passed or failed within %s of the commit.%s "+
		"The commit is not taken as passed and will not be read again; a later commit is read when the branch moves.",
		run.Branch, run.Commit, how, strings.Join(c.ForgeChecks, ", "), c.forgeWaitLimit(), said)
	id, err := report.NewID()
	if err == nil {
		err = c.Reports.Append(report.Report{
			SchemaVersion: report.SchemaVersion, ID: id, Role: report.HarnessReporter,
			RunID: "main-check:" + run.Commit, Build: c.Build,
			ProductID: c.Product, RepositoryID: c.RepositoryID, Severity: report.SeverityWarning,
			Message: oneline.Fold(message, report.MaxMessageBytes-len(oneline.Marker)), RecordedAt: c.now().UTC(),
		})
	}
	if err != nil {
		run.Detail = joinDetail(run.Detail, fmt.Sprintf("the report of this could not be filed: %v", err))
		return run
	}
	run.ReportID = id
	return run
}

// forgeAlreadyRead is what a look says where the record already settles the
// commit, and empty where the forge is to be asked: a forge result that passed
// or failed, or a could not run recorded once the wait limit had passed.
func forgeAlreadyRead(runs []runstate.MainCheckRun, branch, commit string, deadline time.Time) string {
	for index := len(runs) - 1; index >= 0; index-- {
		run := runs[index]
		if run.From != runstate.MainCheckFromForge || run.Commit != commit || run.Branch != branch {
			continue
		}
		if run.Outcome != runstate.MainCheckCouldNotRun || !run.EndedAt.Before(deadline) {
			return fmt.Sprintf("the checks on main from the forge were not read again: %s is still at %s, whose result %s is recorded", branch, short(commit), run.Outcome.Words())
		}
	}
	return ""
}

// askAgain asks the forge once to run a check that ended without judging the
// commit, and says why the check stands as it does. A check the forge has not
// started at all is left notStartedGrace from the commit first.
func (c *Check) askAgain(ctx context.Context, commit string, check publish.RequiredCheck, sinceCommit time.Duration) string {
	state := "the forge reports it " + string(check.Result)
	if said, asked := c.asked[check.Name]; asked {
		return state + ", after one request to run it again: " + said
	}
	if check.Result == publish.CheckNotStarted && sinceCommit < notStartedGrace {
		return state
	}
	said, err := c.Forge.AskChecksAgain(ctx, commit, check.ID)
	if err != nil {
		said = fmt.Sprintf("asking the forge to run it again failed: %v", err)
	}
	c.asked[check.Name] = runstate.BoundMainCheckText(said)
	c.log("the checks on main from the forge: %s on %s; %s", state, short(commit), said)
	return state + ", after one request to run it again: " + said
}

// readFailures reads each failing check's output through the forge adapter,
// records the failing tests it names on the check's result, and answers what
// is kept of it for the run's output file.
func (c *Check) readFailures(ctx context.Context, results []runstate.MainCheckResult, failed []publish.RequiredCheck) *failingOutput {
	kept := &failingOutput{}
	for _, check := range failed {
		index := -1
		for i := range results {
			if results[i].Command == check.Name {
				index = i
			}
		}
		output, err := c.Forge.CheckOutput(ctx, check)
		if err != nil {
			if index >= 0 {
				results[index].Detail = runstate.BoundMainCheckText(fmt.Sprintf("its output could not be read; the forge's page for it is %s: %v", firstOf(check.URL, "not given"), err))
			}
			continue
		}
		if index >= 0 {
			results[index].FailingTests = runstate.BoundMainCheckFailingTests(output.FailingTests)
			if len(output.FailingTests) == 0 {
				results[index].Detail = "the forge's output for it named no failing test"
			}
		}
		capture := newOutputCapture(c.redactor(), MaxOutputPerCheck)
		capture.add(output.Tail)
		kept.checks = append(kept.checks, &checkOutput{command: check.Name, first: capture, forge: true})
	}
	return kept
}

// forgeSpan is a forge result's start and end: its earliest check's start and
// its latest check's end, and the time of the look for either the forge did
// not give.
func forgeSpan(checks []publish.RequiredCheck, now time.Time) (time.Time, time.Time) {
	var started, ended time.Time
	for _, check := range checks {
		if !check.StartedAt.IsZero() && (started.IsZero() || check.StartedAt.Before(started)) {
			started = check.StartedAt
		}
		if check.CompletedAt.After(ended) {
			ended = check.CompletedAt
		}
	}
	if started.IsZero() {
		started = now
	}
	if ended.IsZero() || ended.Before(started) {
		ended = now
	}
	return started, ended
}

// recordForgeTrouble records a look that could not read a result, unless the
// latest forge record already says the same commit could not be read: the next
// look tries again either way, and one record and one report stand for the
// whole stretch.
func (c *Check) recordForgeTrouble(run runstate.MainCheckRun) Outcome {
	if runs, err := c.Runs.List(); err == nil {
		latest := runstate.LatestMainCheckRun(runs, runstate.MainCheckFromForge)
		if latest != nil && latest.Outcome == runstate.MainCheckCouldNotRun && latest.Commit == run.Commit && latest.Branch == run.Branch {
			return Outcome{Said: "the checks on main from the forge could not be read again, which is already recorded: " + run.Detail}
		}
	}
	return c.recordForge(run)
}

func (c *Check) recordForge(run runstate.MainCheckRun) Outcome {
	outcome := c.record(context.Background(), run)
	outcome.Said = strings.Replace(outcome.Said, "the checks on main", "the checks on main from the forge", 1)
	return outcome
}

// commitTime is when a commit was committed, as Git holds it.
func (c *Check) commitTime(ctx context.Context, commit string) (time.Time, error) {
	out, err := c.git(ctx, gitTimeout, "show", "-s", "--format=%ct", commit)
	if err != nil {
		return time.Time{}, err
	}
	seconds, err := strconv.ParseInt(strings.TrimSpace(out), 10, 64)
	if err != nil {
		return time.Time{}, fmt.Errorf("git gave %q as the commit time", strings.TrimSpace(out))
	}
	return time.Unix(seconds, 0).UTC(), nil
}

// reportForgeFailure files the critical report a failure on the forge owes.
func (c *Check) reportForgeFailure(ctx context.Context, run runstate.MainCheckRun, standing runstate.MainCheckStanding) (string, error) {
	if c.Reports == nil {
		return "", errors.New("no report pile is wired")
	}
	var failed []string
	for _, check := range run.Checks {
		if check.Outcome != runstate.MainCheckFailed {
			continue
		}
		said := fmt.Sprintf("%q (%s)", check.Command, firstOf(check.URL, "the forge gave no link"))
		switch {
		case len(check.FailingTests) > 0:
			said += " failing: " + strings.Join(check.FailingTests, ", ")
		case check.Detail != "":
			said += " " + check.Detail
		}
		failed = append(failed, said)
	}
	message := c.withPassages(ctx, run, fmt.Sprintf("The forge's checks on %s failed on commit %s, read at %s%s: %s.",
		run.Branch, run.Commit, runstate.LocalStamp(c.now()), forgeOutputPointer(run), strings.Join(failed, "; ")))
	if subject := c.subject(ctx, run.Commit); subject != "" {
		message += fmt.Sprintf(" That commit is %q.", subject)
	}
	clean := standing.LatestPassed
	if clean == nil || clean.Branch != run.Branch {
		message += " No earlier commit on this branch is recorded as passing the forge's checks, so there is no last clean commit to compare with."
	} else {
		message += fmt.Sprintf(" The last commit on which they all passed is %s.", clean.Commit)
		if between := c.between(ctx, clean.Commit, run.Commit); between != "" {
			message += " " + between
		}
	}
	message += " The forge runs each check on a machine of its own, so this is not a test failing under load here. It blocks reliable execution, so it is reliability work; its priority is the Lead Product Manager's to set under the operating rules. More work landing on this branch lands on it."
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

func forgeOutputPointer(run runstate.MainCheckRun) string {
	if run.OutputFile == "" {
		return ""
	}
	return fmt.Sprintf(" (the end of each failing check's output is kept in %s)", run.OutputFile)
}
