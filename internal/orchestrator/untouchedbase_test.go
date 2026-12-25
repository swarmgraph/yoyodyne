package orchestrator

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

const rerunBase = "fedcba9876543210fedcba9876543210fedcba98"

// baseCheckouts cuts and removes base checkouts by name only, and keeps what
// it was asked.
type baseCheckouts struct {
	WorktreeManager
	refuse  error
	cut     []string
	removed []string
}

func (b *baseCheckouts) CheckoutRunBase(_ context.Context, runID, base string) (string, error) {
	if b.refuse != nil {
		return "", b.refuse
	}
	path := "/worktrees/run-base-" + runID + "-" + base[:7]
	b.cut = append(b.cut, path)
	return path, nil
}

func (b *baseCheckouts) RemoveRunBase(_ context.Context, path string) error {
	b.removed = append(b.removed, path)
	return nil
}

// baseFixture is rerunFixture with a base commit and a manager that cuts base
// checkouts.
func baseFixture(answers ...scriptedAnswer) (*activeRun, *scriptedChecks, *baseCheckouts, checks.Request, []checks.Result) {
	a, runner, _, request, stage := rerunFixture(answers...)
	checkouts := &baseCheckouts{}
	a.pipeline.Worktrees = checkouts
	a.state.BaseCommit = rerunBase
	a.worktree.TargetBranch = "main"
	return a, runner, checkouts, request, stage
}

func failedAgain() scriptedAnswer {
	again := failedCheckNaming("make test", alphaTest)
	again.FailureOutput = "--- FAIL: TestTotals (0.00s)\n    alpha_test.go:7: total = 5, want 4\n"
	return scriptedAnswer{results: []checks.Result{again}}
}

// A test that fails again is run once on the base commit, in a checkout made
// for it, told only that test, and never kept as a passed check of the change.
// Passing there makes the failure the change's: an ordinary failed check
// carrying both failing outputs, with the base run on the record.
func TestATestThatPassesOnTheBaseIsTheChangesFailureWithBothOutputs(t *testing.T) {
	t.Parallel()

	a, runner, checkouts, request, stage := baseFixture(failedAgain(), scriptedAnswer{results: []checks.Result{passedCheck("make test")}})
	request.Finished = func(checks.Result) {}
	results, _, err := a.rerunUntouched(context.Background(), request, stage, 0, []string{"feature.txt"})
	if err != nil {
		t.Fatalf("rerunUntouched() error = %v, want an ordinary failed check", err)
	}
	if len(results) != 2 || results[1].Passed || results[1].Process.Status != execution.ProcessFailed {
		t.Fatalf("results = %#v, want the stage ending on the failure", results)
	}
	handed := results[1].FailureOutput
	for _, want := range []string{"total = 3, want 4", "total = 5, want 4", "passed when run on the base commit " + rerunBase, "the failure is the change's"} {
		if !strings.Contains(handed, want) {
			t.Errorf("the failure handed to the developer = %q, want it to contain %q", handed, want)
		}
	}
	if len(handed) > runstate.MaxCheckOutputBytes {
		t.Fatalf("the failure handed is %d bytes, over the %d a recorded output may hold", len(handed), runstate.MaxCheckOutputBytes)
	}
	if len(runner.requests) != 2 {
		t.Fatalf("runs = %d, want the rerun and the base run", len(runner.requests))
	}
	onBase := runner.requests[1]
	if onBase.Directory != checkouts.cut[0] || !slices.Equal(onBase.Commands, []string{"make test"}) ||
		!slices.Contains(onBase.Env, "YOYODYNE_FAILING_TESTS=TestTotals\n./internal/alpha") || onBase.Finished != nil {
		t.Fatalf("base request = %#v, want only the failing check, in the base checkout, told its failing test, keeping nothing", onBase)
	}
	if recorded := runner.atAsked[1]; len(recorded) != 1 || recorded[0].Base == nil || recorded[0].Base.Outcome != "" || recorded[0].Base.Commit != rerunBase {
		t.Fatalf("record when the base run was asked = %#v, want it on the run before it started", recorded)
	}
	assertRemoved(t, checkouts)
	if base := a.state.UntouchedReruns[0].Base; base == nil || base.Outcome != runstate.UntouchedRerunPassed || base.EndedAt == nil {
		t.Fatalf("base run on the record = %#v, want it passed", base)
	}
}

// Failing on the base too is a stop outside the work, naming each test that
// fails on the base and the base commit.
func TestATestThatFailsOnTheBaseTooStopsTheRunOutsideTheWork(t *testing.T) {
	t.Parallel()

	onBase := failedCheckNaming("make test", alphaTest)
	a, _, checkouts, request, stage := baseFixture(failedAgain(), scriptedAnswer{results: []checks.Result{onBase}})
	_, _, err := a.rerunUntouched(context.Background(), request, stage, 0, []string{"feature.txt"})
	var failing baseFailing
	if !errors.As(err, &failing) || failing.base != rerunBase || len(failing.failing) != 1 || failing.failing[0] != alphaTest {
		t.Fatalf("rerunUntouched() error = %v, want the base-failing stop naming the test and the base", err)
	}
	assertRemoved(t, checkouts)
	if base := a.state.UntouchedReruns[0].Base; base == nil || base.Outcome != runstate.UntouchedRerunFailed {
		t.Fatalf("base run on the record = %#v, want it failed", base)
	}

	reports := &collectedReports{}
	a.pipeline.Reports = reports
	a.pipeline.Config.Product.ID = "yoyodyne"
	a.pipeline.Config.Product.RepositoryID = "yoyodyne"
	tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Status: "in_progress"}}
	a.pipeline.Tracker = tracker
	a.state.WorkItemID = "yoyodyne-task"
	stop := a.blockOnBaseFailing(failing)
	if class, ok := recordedStopIn(stop); !ok || class != runstate.StopBaseFailing {
		t.Fatalf("blockOnBaseFailing() = %v, want a stop recorded as %s", stop, runstate.StopBaseFailing)
	}
	if !runstate.StopKeptOutOfHold(runstate.StopBaseFailing) || runstate.StopSideOf(runstate.StopBaseFailing) != runstate.StopSideOutside {
		t.Fatal("the base-failing stop counts toward the hold on new work, or is read as about the work")
	}
	if len(reports.reported) != 1 {
		t.Fatalf("reports = %#v (problem %q), want one for the one test that fails on the base", reports.reported, a.outcome.ReportProblem)
	}
	filed := reports.reported[0]
	if filed.Severity != report.SeverityWarning || filed.For != "development-manager" {
		t.Fatalf("report = %#v, want a warning for the development manager", filed)
	}
	for _, want := range []string{"TestTotals", "internal/alpha/alpha_test.go", rerunBase, "main"} {
		if !strings.Contains(filed.Message, want) {
			t.Errorf("report message = %q, want it to name %q", filed.Message, want)
		}
	}
	if !tracker.Blocked || !strings.Contains(tracker.BlockReason, "also fail on the base commit "+rerunBase) || !strings.Contains(tracker.BlockReason, "TestTotals (internal/alpha/alpha_test.go)") {
		t.Fatalf("blocker = %q, want it to name the base and the test", tracker.BlockReason)
	}

	// A second run meeting the same test says it in the same plain words, so it
	// is counted on the standing report rather than filed again.
	other := *a
	other.state.RunID = "run-other"
	again := &collectedReports{}
	other.pipeline.Reports = again
	other.reportBaseFailing(failing)
	if len(again.reported) != 1 || report.PlainForm(again.reported[0].Message) != report.PlainForm(filed.Message) {
		t.Fatalf("a second run's report = %#v, want the same message in plain form as %q", again.reported, filed.Message)
	}
}

// A base run stopped by its time limit, one whose checkout cannot be made, and
// one the runner cannot start all leave the first failure standing as an
// ordinary failed check; a checkout that was made is removed in every case.
func TestABaseRunThatSettlesNothingLeavesTheFirstFailureStanding(t *testing.T) {
	t.Parallel()

	timedOut := checks.Result{Command: "make test", Process: execution.ProcessResult{Status: execution.ProcessTimedOut, ExitCode: -1}}
	for name, tc := range map[string]struct {
		answer  *scriptedAnswer
		refuse  error
		says    string
		removes bool
	}{
		"stopped on time":        {answer: &scriptedAnswer{results: []checks.Result{timedOut}}, says: "stopped by its time limit", removes: true},
		"cannot be started":      {answer: &scriptedAnswer{err: errors.New("fork: resource unavailable")}, says: "could not be run on the base commit", removes: true},
		"checkout cannot be cut": {refuse: errors.New("git worktree add refused"), says: "check out the base commit"},
	} {
		t.Run(name, func(t *testing.T) {
			answers := []scriptedAnswer{failedAgain()}
			if tc.answer != nil {
				answers = append(answers, *tc.answer)
			}
			a, _, checkouts, request, stage := baseFixture(answers...)
			checkouts.refuse = tc.refuse
			results, _, err := a.rerunUntouched(context.Background(), request, stage, 0, []string{"feature.txt"})
			if err != nil {
				t.Fatalf("rerunUntouched() error = %v, want the first failure to stand", err)
			}
			if len(results) != 2 || results[1].Passed || results[1].FailureOutput != stage[1].FailureOutput {
				t.Fatalf("results = %#v, want the first failure, as it was", results)
			}
			base := a.state.UntouchedReruns[0].Base
			if base == nil || base.Outcome != runstate.UntouchedRerunUnfinished || !strings.Contains(base.Detail, tc.says) || !strings.Contains(base.Detail, "first failure stands") {
				t.Fatalf("base run on the record = %#v, want it unfinished saying %q", base, tc.says)
			}
			if tc.removes {
				assertRemoved(t, checkouts)
			} else if len(checkouts.cut) != 0 || len(checkouts.removed) != 0 {
				t.Fatalf("cut %v, removed %v; want nothing", checkouts.cut, checkouts.removed)
			}
		})
	}

	// With no base commit recorded, or no manager that cuts base checkouts,
	// nothing is run on the base.
	a, runner, checkouts, request, stage := baseFixture(failedAgain())
	a.state.BaseCommit = ""
	if results, _, err := a.rerunUntouched(context.Background(), request, stage, 0, []string{"feature.txt"}); err != nil || len(runner.requests) != 1 || len(checkouts.cut) != 0 || results[1].Passed {
		t.Fatalf("with no base commit: results %#v, %v, runs %d; want the first failure standing", results, err, len(runner.requests))
	}
}

func assertRemoved(t *testing.T, checkouts *baseCheckouts) {
	t.Helper()
	if len(checkouts.cut) != 1 || !slices.Equal(checkouts.removed, checkouts.cut) {
		t.Fatalf("cut %v, removed %v; want the one base checkout removed", checkouts.cut, checkouts.removed)
	}
}

// baseRunCheck is a check that prints a Go test failure for TestTotals and
// fails wherever broken.txt stands in its directory, or everywhere where
// always is set, and records the directory of each run in calls.
func baseRunCheck(calls string, always bool) string {
	fail := `printf -- '--- FAIL: TestTotals (0.00s)\n    alpha_test.go:7: total = 3, want 4\nFAIL\nFAIL\texample.com/shop/internal/alpha\t0.2s\n'; exit 1`
	when := `[ -e broken.txt ]`
	if always {
		when = `true`
	}
	return `basename "$PWD" >> '` + calls + `'; if ` + when + `; then ` + fail + `; fi`
}

// leftBaseCheckouts names any base checkout left under the worktree root.
func leftBaseCheckouts(t *testing.T, worktreePath string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Dir(worktreePath))
	if err != nil {
		t.Fatal(err)
	}
	var left []string
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "run-base-") {
			left = append(left, entry.Name())
		}
	}
	return left
}

// A whole run whose untouched test fails, fails again, and fails on the base
// commit too: nothing is integrated, the change is kept, no repair attempt is
// spent, the run stops as base-failing on the development manager's list, one
// warning names the test and the base commit, and the base checkout is gone.
func TestARunWhoseUntouchedTestAlsoFailsOnTheBaseStopsOutsideTheWork(t *testing.T) {
	t.Parallel()

	calls := filepath.Join(t.TempDir(), "calls")
	tracker := newOutcomeTracker()
	provider := orchestratortest.RoleBackend(writeFeature, approveVerdict)
	pipeline, store := newAutomaticPipeline(t, pipelineRepository(t), tracker, provider, []string{baseRunCheck(calls, true)})
	pipeline.Checks = checks.Runner{Process: execution.OSProcessRunner{}, FailingTests: []checks.TestReading{goTestReading("basename")}}
	reports := &collectedReports{}
	pipeline.Reports = reports
	docket := newStoreDocket(t)
	pipeline.Docket = docketerOverStore(docket, store, pipeline.Config)

	outcome, err := pipeline.Run(context.Background(), tracker.Item.ID)
	if err == nil || !strings.Contains(err.Error(), "also fail on the base commit") {
		t.Fatalf("Run() error = %v, want the run stopped because the tests fail on the base commit", err)
	}
	if outcome.Integration != nil || tracker.Closed || !tracker.Blocked {
		t.Fatalf("integration = %#v, closed = %t, blocked = %t; want nothing integrated and the item blocked", outcome.Integration, tracker.Closed, tracker.Blocked)
	}
	if developers := len(provider.RequestsForRole(domain.RoleDeveloper)); developers != 1 {
		t.Fatalf("developer invocations = %d, want one and nothing handed back", developers)
	}
	assertSavedStopClass(t, store, outcome.RunID, runstate.StopBaseFailing)
	state, err := store.Load(outcome.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if state.RepairAttempts != 0 || state.ChecksPassed != nil || state.CheckFailure != nil {
		t.Fatalf("repairs %d, checks passed %#v, failure %#v; want nothing spent and no evidence earned", state.RepairAttempts, state.ChecksPassed, state.CheckFailure)
	}
	if len(state.UntouchedReruns) != 1 || state.UntouchedReruns[0].Base == nil || state.UntouchedReruns[0].Base.Outcome != runstate.UntouchedRerunFailed ||
		state.UntouchedReruns[0].Base.Commit != state.BaseCommit {
		t.Fatalf("reruns = %#v, want the rerun followed by a failed run on the base commit", state.UntouchedReruns)
	}
	if len(docket.Entries()) != 1 || !strings.Contains(docket.Entries()[0].Blocker, "also fail on the base commit") {
		t.Fatalf("docket = %+v, want one entry for the development manager naming the base commit", docket.Entries())
	}
	if len(reports.reported) != 1 || reports.reported[0].Severity != report.SeverityWarning ||
		!strings.Contains(reports.reported[0].Message, "TestTotals") || !strings.Contains(reports.reported[0].Message, state.BaseCommit) {
		t.Fatalf("reports = %#v (problem %q), want one warning naming the test and the base commit", reports.reported, outcome.ReportProblem)
	}
	if outcome.Preservation == nil || outcome.Preservation.Lost() || state.WorktreeRemoved || state.BranchRemoved {
		t.Fatalf("preservation = %+v, want the branch and worktree kept", outcome.Preservation)
	}
	data, err := os.ReadFile(calls)
	if err != nil {
		t.Fatal(err)
	}
	if ran := strings.Fields(string(data)); len(ran) != 3 || ran[0] != ran[1] || !strings.HasPrefix(ran[2], "run-base-") {
		t.Fatalf("check runs in %q, want the first run and the rerun in the worktree and then one in the base checkout", ran)
	}
	if left := leftBaseCheckouts(t, state.WorktreePath); len(left) != 0 {
		t.Fatalf("base checkouts left behind: %v", left)
	}
}

// A whole run whose untouched test fails, fails again, and passes on the base
// commit: the developer is handed an ordinary failed check carrying both
// outputs, one repair attempt is spent, and the repaired change lands; the
// base checkout is gone.
func TestARunWhoseUntouchedTestPassesOnTheBaseSpendsARepair(t *testing.T) {
	t.Parallel()

	calls := filepath.Join(t.TempDir(), "calls")
	tracker := newOutcomeTracker()
	attempts := 0
	develop := func(request backend.RunRequest) error {
		attempts++
		if attempts > 1 {
			return os.Remove(filepath.Join(request.WorkingDirectory, "broken.txt"))
		}
		if err := writeFeature(request); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(request.WorkingDirectory, "broken.txt"), []byte("breaks TestTotals\n"), 0o600)
	}
	provider := orchestratortest.RoleBackend(develop, approveVerdict)
	pipeline, store := newAutomaticPipeline(t, pipelineRepository(t), tracker, provider, []string{baseRunCheck(calls, false)})
	pipeline.Checks = checks.Runner{Process: execution.OSProcessRunner{}, FailingTests: []checks.TestReading{goTestReading("basename")}}

	outcome, err := pipeline.Run(context.Background(), tracker.Item.ID)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if outcome.Integration == nil || !tracker.Closed || outcome.RepairAttempts != 1 {
		t.Fatalf("outcome = %#v, want the change landed after one repair attempt", outcome)
	}
	developers := provider.RequestsForRole(domain.RoleDeveloper)
	if len(developers) != 2 {
		t.Fatalf("developer invocations = %d, want the attempt and one repair", len(developers))
	}
	for _, want := range []string{"The first run of this check failed", "passed when run on the base commit", "the failure is the change's", "total = 3, want 4"} {
		if !strings.Contains(developers[1].Prompt, want) {
			t.Errorf("the repair's prompt does not contain %q", want)
		}
	}
	state, err := store.Load(outcome.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if base := state.UntouchedReruns[0].Base; base == nil || base.Outcome != runstate.UntouchedRerunPassed {
		t.Fatalf("reruns = %#v, want the first followed by a passing run on the base commit", state.UntouchedReruns)
	}
	if left := leftBaseCheckouts(t, state.WorktreePath); len(left) != 0 {
		t.Fatalf("base checkouts left behind: %v", left)
	}
}
