package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The run on the base commit that follows a rerun of untouched tests that
// failed again (untouchedrerun.go). It is step 3 of "What the harness does" in
// section 2 of docs/designs/waiting-out-failures.md: the tests that failed again
// are run once on the base commit the candidate was built on, in a checkout
// made for it and removed afterwards, recorded on the run before it starts.
//
//   - Passing on the base makes the failure the change's: the developer is
//     handed an ordinary failed check carrying the first failure's output and
//     the rerun's, and one repair attempt is spent as for any failed check.
//   - Failing on the base too makes it the target branch's own: the change is
//     not integrated and is kept, nothing is spent, and the run stops outside
//     the work (runstate.StopBaseFailing) onto the development manager's list,
//     with one warning report for each test that fails on the base.
//   - A base run stopped by its time limit, or one that could not start or be
//     recorded, settles nothing, and the first failure is an ordinary failed
//     check.

// RunBaseCheckouts is the part of the worktree manager that cuts and removes a
// checkout of a run's base commit. It is satisfied by *gitworktree.Manager; a
// manager that is not one cannot run tests on the base, so the first failure
// stands as an ordinary failed check.
type RunBaseCheckouts interface {
	CheckoutRunBase(ctx context.Context, runID, base string) (string, error)
	RemoveRunBase(ctx context.Context, path string) error
}

// installBeforeBaseRun is what a base checkout's install steps run ahead of.
const installBeforeBaseRun = "before the failing tests were run on the base commit"

// baseFailing is a stop because the tests a change does not touch failed,
// failed again, and fail on the base commit too. It is not repair input: no
// change the developer could make fixes the target branch.
type baseFailing struct {
	command string
	base    string
	target  string
	failing []checks.FailingTest
}

func (b baseFailing) Error() string {
	return fmt.Sprintf("the tests %s, which the change does not touch, failed in %s, failed again when run once more, and also fail on the base commit %s, so the target branch itself is failing",
		testList(b.failing), b.command, b.base)
}

// settleOnBase runs the rerun's failing tests on the base commit and says what
// the stage's results are to be judged as. record is the rerun as recorded,
// ended failed; again is its result. An error is a baseFailing stop, or the
// runner's own.
func (a *activeRun) settleOnBase(ctx context.Context, request checks.Request, position int, results, again []checks.Result, record runstate.UntouchedRerun, last uint64) ([]checks.Result, uint64, error) {
	p := a.pipeline
	checkouts, ok := p.Worktrees.(RunBaseCheckouts)
	base := strings.TrimSpace(a.state.BaseCommit)
	if !ok || base == "" || len(again) == 0 || ctx.Err() != nil {
		return results, last, nil
	}
	tests := record.Tests
	if named := again[0].FailingTests; named != nil && named.Named() && len(named.Tests) <= checks.MaxUntouchedFailingTests {
		tests = slices.Clone(named.Tests)
	}
	record.Base = &runstate.UntouchedBaseRun{Commit: base, Tests: tests, StartedAt: p.clock().Now().UTC()}
	// Recorded before it starts, as the rerun is, so a restart finds it begun.
	if err := a.recordUntouchedRerun(ctx, record); err != nil {
		return results, last, nil
	}
	onBase, reached, runErr, removeErr := a.runTestsOnBase(ctx, checkouts, request, position, base, tests, last)
	if reached > last {
		last = reached
	}
	outcome, detail, failing := untouchedBaseEnding(onBase, runErr)
	if removeErr != nil {
		detail = strings.TrimSpace(detail + "; the base checkout could not be removed afterwards: " + removeErr.Error())
	}
	ended := p.clock().Now().UTC()
	// A copy, so the record written before the base run began is never changed
	// under whoever holds it.
	settled := *record.Base
	settled.Outcome, settled.Detail, settled.EndedAt, settled.Failing = outcome, detail, &ended, failing
	if len(onBase) > 0 {
		settled.Output = boundedCheckOutput(onBase[0])
	}
	record.Base = &settled
	// A base run whose ending the record cannot keep settles nothing.
	recordErr := a.recordUntouchedRerun(ctx, record)
	var short machineCouldNotStart
	if errors.As(runErr, &short) {
		return results, last, short
	}
	if runErr == nil && len(onBase) > 0 && onBase[0].NotLaunched {
		return append(slices.Clone(results[:position]), onBase[0]), last, nil
	}
	if recordErr != nil {
		return results, last, nil
	}
	switch outcome {
	case runstate.UntouchedRerunPassed:
		judged := slices.Clone(results)
		judged[position] = withBothFailures(results[position], again[0], base)
		return judged, last, nil
	case runstate.UntouchedRerunFailed:
		return results, last, baseFailing{command: record.Command, base: base, target: a.worktree.TargetBranch, failing: record.Base.FailingOnBase()}
	}
	return results, last, nil
}

// runTestsOnBase cuts the base checkout, puts the project's dependencies in
// it, runs the one check told only tests, and removes the checkout however
// that ended.
func (a *activeRun) runTestsOnBase(ctx context.Context, checkouts RunBaseCheckouts, request checks.Request, position int, base string, tests []checks.FailingTest, last uint64) (results []checks.Result, reached uint64, runErr, removeErr error) {
	path, err := checkouts.CheckoutRunBase(ctx, a.state.RunID, base)
	if err != nil {
		return nil, last, fmt.Errorf("check out the base commit %s: %w", base, err), nil
	}
	defer func() {
		removeErr = checkouts.RemoveRunBase(context.WithoutCancel(ctx), path)
	}()
	if err := a.installWhereDue(ctx, path, installBeforeBaseRun, heavyCheckPriority(a.state), false); err != nil {
		return nil, last, fmt.Errorf("install the project's dependencies in the base checkout: %w", err), nil
	}
	onBase := request
	onBase.Directory = path
	onBase.Commands = []string{request.Commands[position]}
	onBase.ProviderCLIs = shiftedProviderCLIs(request.ProviderCLIs, position, position+1)
	onBase.Env = append(slices.Clone(request.Env), checks.FailingTestsEnv(checks.RerunNames(tests)))
	onBase.LastSequence = last
	// A check passing on the base is no evidence about the change, so it is
	// never kept as one of the change's passed checks.
	onBase.Finished = nil
	results, reached, runErr = a.pipeline.runChecks(ctx, onBase, a.sink, a.machineLedger(ctx))
	return results, reached, runErr, nil
}

// untouchedBaseEnding is how the base run ended, why in ordinary words where
// it settled nothing, and the tests that failed there where its output named
// them.
func untouchedBaseEnding(results []checks.Result, err error) (runstate.UntouchedRerunOutcome, string, []checks.FailingTest) {
	switch {
	case err != nil:
		return runstate.UntouchedRerunUnfinished, "the tests could not be run on the base commit, so the first failure stands: " + err.Error(), nil
	case len(results) == 0:
		return runstate.UntouchedRerunUnfinished, "the tests were not run on the base commit, so the first failure stands", nil
	}
	result := results[0]
	switch {
	case result.Passed:
		return runstate.UntouchedRerunPassed, "", nil
	case result.CouldNotRun != "":
		return runstate.UntouchedRerunUnfinished, "the tests could not run on the base commit, so the first failure stands: " + result.CouldNotRun, nil
	case result.Process.Status == execution.ProcessFailed:
		var failing []checks.FailingTest
		if named := result.FailingTests; named != nil && named.Named() && len(named.Tests) <= checks.MaxUntouchedFailingTests {
			failing = slices.Clone(named.Tests)
		}
		return runstate.UntouchedRerunFailed, "", failing
	case result.Process.Status == execution.ProcessTimedOut:
		return runstate.UntouchedRerunUnfinished, fmt.Sprintf("the run on the base commit was stopped by its time limit after %s, so the first failure stands", result.Elapsed().Round(time.Second)), nil
	default:
		return runstate.UntouchedRerunUnfinished, fmt.Sprintf("the run on the base commit was %s and did not finish, so the first failure stands", result.Process.Status), nil
	}
}

// withBothFailures is the first failure as the developer is handed it once
// the tests passed on the base: its output, then the rerun's, each given half
// of what a recorded check output may hold, under a line saying what each is.
func withBothFailures(first, again checks.Result, base string) checks.Result {
	half := runstate.MaxCheckOutputBytes/2 - 256
	firstSays := "The first run of this check failed:\n" + boundedTail(boundedCheckOutput(first), half)
	againSays := fmt.Sprintf("Its failing tests failed again when run once more on the same commit, and passed when run on the base commit %s, so the failure is the change's. The run once more said:\n", base) +
		boundedTail(boundedCheckOutput(again), half)
	first.FailureOutput = firstSays + "\n\n" + againSays
	return first
}

// blockOnBaseFailing ends a run whose untouched tests also fail on the base
// commit. The change is kept and not integrated, nothing is handed back to the
// developer, and the item is blocked so the stop reaches the development
// manager's list; one warning report is filed for each test that fails on the
// base.
func (a *activeRun) blockOnBaseFailing(failing baseFailing) error {
	a.state.ChecksPassed = nil
	a.state.KeptChecks = nil
	a.reportBaseFailing(failing)
	if err := a.block(renderBaseFailingBlockerNotes(a.outcome, failing)); err != nil {
		return stoppedBy(runstate.StopBaseFailing, withFailedRecord(failing, fmt.Errorf("record that the tests also fail on the base commit as a blocker: %w", err)))
	}
	return stoppedBy(runstate.StopBaseFailing, failing)
}

// renderBaseFailingBlockerNotes describes a run stopped because its failing
// tests also fail on the base commit.
func renderBaseFailingBlockerNotes(outcome Outcome, failing baseFailing) string {
	lines := []string{
		"Yoyodyne did not integrate this item's change: tests it does not touch failed, failed again when run once more, and also fail on the base commit " + failing.base + " the change was built on.",
		"The failure is the target branch's own, not the change's, so nothing was handed back to the developer and no repair attempt was spent.",
		"Run: " + outcome.RunID,
		"Branch: " + outcome.Branch,
		"Worktree: " + outcome.WorktreePath,
		"The branch and worktree are preserved. Once the tests pass on the target branch again, the change can be run again from where it stopped.",
		"Check: " + failing.command,
		"Tests that fail on the base commit:",
	}
	for _, test := range failing.failing {
		lines = append(lines, fmt.Sprintf("- %s (%s)", test.Name, test.File))
	}
	return strings.Join(lines, "\n")
}

// reportBaseFailing files one warning report for each test that fails on the
// base commit, for the development manager. Each message names only the test,
// its file, the check, the branch and the base commit, so a later run that
// meets the same test is counted on the standing report as a repeat
// (report.Match compares messages in plain form) rather than filing another.
func (a *activeRun) reportBaseFailing(failing baseFailing) {
	target := failing.target
	if target == "" {
		target = "the target branch"
	}
	entries := make([]report.Entry, 0, len(failing.failing))
	for _, test := range failing.failing {
		entries = append(entries, report.Entry{
			Severity: report.SeverityWarning,
			For:      domain.RoleDevelopmentManager,
			Message: fmt.Sprintf("The test %s (in %s) fails on commit %s of %s itself: a change that does not touch it failed in %s, failed again when the test was run once more, and failed when the test was run on that commit alone. "+
				"Until the test is fixed on %s, every run whose checks reach it stops without landing its change, so the test needs fixing on %s.",
				test.Name, test.File, failing.base, target, failing.command, target, target),
		})
	}
	a.collectReportsWithoutToolAudit(report.HarnessReporter, entries)
}

// testList names tests with their files, in one line.
func testList(tests []checks.FailingTest) string {
	parts := make([]string, 0, len(tests))
	for _, test := range tests {
		parts = append(parts, fmt.Sprintf("%s (%s)", test.Name, test.File))
	}
	return strings.Join(parts, ", ")
}
