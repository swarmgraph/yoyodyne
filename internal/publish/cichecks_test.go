package publish

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

const (
	ciCommit  = "0123456789abcdef0123456789abcdef01234567"
	ciOther   = "fedcba9876543210fedcba9876543210fedcba98"
	ciBranch  = "yoyodyne/task/abcd1234"
	ciRemote  = "https://example.invalid/acme/thing\n"
	succeeded = execution.ProcessSucceeded
)

func ciRunner() *scriptedRunner {
	runner := &scriptedRunner{}
	runner.reply("remote get-url", execution.ProcessResult{Status: succeeded, Stdout: ciRemote})
	return runner
}

func ciRequest() Request {
	return Request{Head: ciBranch, Base: "main", Title: "task", Body: "opened by the harness", Mark: testMark}
}

func TestPushBranchPushesTheExactCommitAndProvesItArrived(t *testing.T) {
	t.Parallel()

	runner := ciRunner()
	runner.reply("ls-remote", execution.ProcessResult{Status: succeeded, Stdout: ciCommit + "\trefs/heads/" + ciBranch + "\n"})
	forge := GitHub{Runner: runner, Dir: t.TempDir()}
	if err := forge.PushBranch(context.Background(), PushRequest{Branch: ciBranch, Commit: ciCommit}); err != nil {
		t.Fatalf("PushBranch() error = %v", err)
	}
	pushed := runner.matching(" push ")
	if len(pushed) != 1 {
		t.Fatalf("pushes = %v", pushed)
	}
	joined := strings.Join(pushed[0], " ")
	if !strings.Contains(joined, "origin "+ciCommit+":refs/heads/"+ciBranch) || strings.Contains(joined, "force") {
		t.Errorf("push = %s, want the full refspec for the exact commit and no force", joined)
	}
}

func TestPushBranchReplacesOnlyUnderALeaseOnThePreviousCommit(t *testing.T) {
	t.Parallel()

	runner := ciRunner()
	runner.reply("ls-remote", execution.ProcessResult{Status: succeeded, Stdout: ciCommit + "\trefs/heads/" + ciBranch + "\n"})
	forge := GitHub{Runner: runner, Dir: t.TempDir()}
	if err := forge.PushBranch(context.Background(), PushRequest{Branch: ciBranch, Commit: ciCommit, Previous: ciOther}); err != nil {
		t.Fatalf("PushBranch() error = %v", err)
	}
	if joined := strings.Join(runner.matching(" push ")[0], " "); !strings.Contains(joined, "--force-with-lease=refs/heads/"+ciBranch+":"+ciOther) {
		t.Errorf("push = %s, want a lease on the previous commit", joined)
	}
}

func TestPushBranchReportsARefusalAndABranchThatDidNotMove(t *testing.T) {
	t.Parallel()

	refused := ciRunner()
	refused.reply(" push ", execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 1, Stderr: "remote: protected branch\n"})
	forge := GitHub{Runner: refused, Dir: t.TempDir()}
	if err := forge.PushBranch(context.Background(), PushRequest{Branch: ciBranch, Commit: ciCommit}); err == nil || !strings.Contains(err.Error(), "protected branch") {
		t.Errorf("refused push error = %v", err)
	}

	stale := ciRunner()
	stale.reply("ls-remote", execution.ProcessResult{Status: succeeded, Stdout: ciOther + "\trefs/heads/" + ciBranch + "\n"})
	if err := (GitHub{Runner: stale, Dir: t.TempDir()}).PushBranch(context.Background(), PushRequest{Branch: ciBranch, Commit: ciCommit}); err == nil {
		t.Error("a push the remote does not show returned no error")
	}
	if err := forge.PushBranch(context.Background(), PushRequest{Branch: ciBranch, Commit: "not-a-commit"}); err == nil {
		t.Error("a push of no commit returned no error")
	}
}

// A push refused for what the change carries keeps every line GitHub printed,
// because the lines after the first say which secret and where, and those are
// what the developer is handed. Any other refusal keeps its first line only.
func TestPushBranchKeepsAllOfARefusalForTheChangesContent(t *testing.T) {
	t.Parallel()

	refused := ciRunner()
	refused.reply(" push ", execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 1,
		Stderr: "remote: error: GH013: Repository rule violations found for refs/heads/run.\nremote:   - Push cannot contain secrets\nremote:       path: scrub_test.go:12\n"})
	err := (GitHub{Runner: refused, Dir: t.TempDir()}).PushBranch(context.Background(), PushRequest{Branch: ciBranch, Commit: ciCommit})
	if err == nil || !strings.Contains(err.Error(), "Push cannot contain secrets") || !strings.Contains(err.Error(), "path: scrub_test.go:12") {
		t.Errorf("refused push error = %v, want every line of GitHub's refusal", err)
	}

	other := ciRunner()
	other.reply(" push ", execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 1, Stderr: "remote: protected branch\nremote: second line\n"})
	err = (GitHub{Runner: other, Dir: t.TempDir()}).PushBranch(context.Background(), PushRequest{Branch: ciBranch, Commit: ciCommit})
	if err == nil || strings.Contains(err.Error(), "second line") {
		t.Errorf("refused push error = %v, want only its first line", err)
	}
}

func TestEnsureDraftOpensADraftAndUpdatesTheSameRequestLater(t *testing.T) {
	t.Parallel()

	runner := ciRunner()
	runner.reply("pr list", execution.ProcessResult{Status: succeeded, Stdout: "[]\n"})
	runner.replyAfter("pr list", 1, execution.ProcessResult{Status: succeeded,
		Stdout: `[{"number":7,"url":"https://example.invalid/pull/7","state":"OPEN","mergedAt":""}]`})
	forge := GitHub{Runner: runner, Dir: t.TempDir()}

	opened, err := forge.EnsureDraft(context.Background(), ciRequest())
	if err != nil || opened.Number != 7 {
		t.Fatalf("EnsureDraft() = %#v, %v", opened, err)
	}
	created := runner.matching("pr create")
	if len(created) != 1 || !contains(created[0], "--draft") {
		t.Fatalf("pr create calls = %v, want one, as a draft", created)
	}

	again, err := forge.EnsureDraft(context.Background(), ciRequest())
	if err != nil || again.Number != 7 {
		t.Fatalf("EnsureDraft() again = %#v, %v", again, err)
	}
	if created := runner.matching("pr create"); len(created) != 1 {
		t.Errorf("pull requests created = %d after a second call, want the one", len(created))
	}
	edited := runner.matching("pr edit 7")
	if len(edited) != 1 || contains(edited[0], "--draft") || contains(edited[0], "--ready") {
		t.Errorf("pr edit calls = %v, want one that leaves the draft state alone", edited)
	}
}

func TestEnsureDraftRefusesARequestThatIsNoLongerOpen(t *testing.T) {
	t.Parallel()

	runner := ciRunner()
	runner.reply("pr list", execution.ProcessResult{Status: succeeded,
		Stdout: `[{"number":9,"url":"https://example.invalid/pull/9","state":"MERGED","mergedAt":"2026-08-16T00:00:00Z"}]`})
	if _, err := (GitHub{Runner: runner}).EnsureDraft(context.Background(), ciRequest()); err == nil || !strings.Contains(err.Error(), "cannot be republished into") {
		t.Fatalf("EnsureDraft() merged error = %v", err)
	}
}

func checkRunsAnswer(runs ...string) string {
	return fmt.Sprintf(`{"total_count":%d,"check_runs":[%s]}`, len(runs), strings.Join(runs, ","))
}

func checkRun(id int, name, sha, status, conclusion string) string {
	return fmt.Sprintf(`{"id":%d,"name":%q,"head_sha":%q,"status":%q,"conclusion":%q,"html_url":"https://example.invalid/runs/%d"}`,
		id, name, sha, status, conclusion, id)
}

func TestRequiredChecksReturnsNameResultAndCommitOfEachRequiredCheckOnly(t *testing.T) {
	t.Parallel()

	runner := ciRunner()
	runner.reply("/check-runs?", execution.ProcessResult{Status: succeeded, Stdout: checkRunsAnswer(
		checkRun(1, "test", ciCommit, "completed", "success"),
		checkRun(2, "race", ciCommit, "completed", "failure"),
		checkRun(3, "vet", ciCommit, "in_progress", ""),
		checkRun(4, "lint", ciCommit, "completed", "failure"),
	)})
	reading, err := (GitHub{Runner: runner}).RequiredChecks(context.Background(), ciCommit, []string{"test", "race", "vet", "build"})
	if err != nil {
		t.Fatalf("RequiredChecks() error = %v", err)
	}
	want := map[string]CheckResult{"test": CheckPassed, "race": CheckFailed, "vet": CheckPending, "build": CheckNotStarted}
	if len(reading.Checks) != len(want) || reading.AllPassed() {
		t.Fatalf("reading = %#v", reading)
	}
	for _, check := range reading.Checks {
		if check.Result != want[check.Name] {
			t.Errorf("check %q = %q, want %q", check.Name, check.Result, want[check.Name])
		}
		if check.Result != CheckNotStarted && check.Commit != ciCommit {
			t.Errorf("check %q commit = %q, want %q", check.Name, check.Commit, ciCommit)
		}
	}
	if got := runner.matching("check-runs")[0]; !strings.Contains(strings.Join(got, " "), "commits/"+ciCommit+"/check-runs") {
		t.Errorf("the forge was asked %v, want the named commit", got)
	}
}

func TestRequiredChecksPassesOnlyWhenEveryRequiredCheckPassed(t *testing.T) {
	t.Parallel()

	runner := ciRunner()
	runner.reply("/check-runs?", execution.ProcessResult{Status: succeeded, Stdout: checkRunsAnswer(
		checkRun(1, "test", ciCommit, "completed", "success"),
		checkRun(2, "race", ciCommit, "completed", "success"),
	)})
	reading, err := (GitHub{Runner: runner}).RequiredChecks(context.Background(), ciCommit, []string{"test", "race"})
	if err != nil || !reading.AllPassed() {
		t.Fatalf("reading = %#v, %v", reading, err)
	}
}

// A result the forge recorded for another commit is never this commit's: a
// forge that answers with one is an error, and one that has only another
// commit's results reads as not started.
func TestRequiredChecksNeverReturnsAnotherCommitsResult(t *testing.T) {
	t.Parallel()

	mixed := ciRunner()
	mixed.reply("/check-runs?", execution.ProcessResult{Status: succeeded, Stdout: checkRunsAnswer(
		checkRun(1, "test", ciOther, "completed", "success"),
	)})
	if reading, err := (GitHub{Runner: mixed}).RequiredChecks(context.Background(), ciCommit, []string{"test"}); err == nil {
		t.Fatalf("a result for another commit was read as %#v", reading)
	}

	none := ciRunner()
	none.reply("/check-runs?", execution.ProcessResult{Status: succeeded, Stdout: checkRunsAnswer()})
	reading, err := (GitHub{Runner: none}).RequiredChecks(context.Background(), ciCommit, []string{"test"})
	if err != nil || reading.AllPassed() || reading.Checks[0].Result != CheckNotStarted {
		t.Fatalf("no runs read as %#v, %v", reading, err)
	}

	if _, err := (GitHub{Runner: none}).RequiredChecks(context.Background(), "0123456", []string{"test"}); err == nil {
		t.Error("a commit named by a prefix was accepted")
	}
}

func TestRequiredChecksTakesTheLatestRunOfAName(t *testing.T) {
	t.Parallel()

	runner := ciRunner()
	runner.reply("/check-runs?", execution.ProcessResult{Status: succeeded, Stdout: checkRunsAnswer(
		checkRun(5, "test", ciCommit, "completed", "failure"),
		checkRun(9, "test", ciCommit, "completed", "success"),
	)})
	reading, err := (GitHub{Runner: runner}).RequiredChecks(context.Background(), ciCommit, []string{"test"})
	if err != nil || !reading.AllPassed() || reading.Checks[0].ID != 9 {
		t.Fatalf("reading = %#v, %v", reading, err)
	}
}

// When GitHub says a check began running is read for one running or ended,
// and left out for one still queued, whose start time GitHub sets when it is
// queued rather than when it runs.
func TestRequiredChecksSaysWhenEachRunningCheckStartedAndNoneForAQueuedOne(t *testing.T) {
	t.Parallel()

	started := func(run, at string) string {
		return strings.TrimSuffix(run, "}") + fmt.Sprintf(`,"started_at":%q}`, at)
	}
	runner := ciRunner()
	runner.reply("/check-runs?", execution.ProcessResult{Status: succeeded, Stdout: checkRunsAnswer(
		started(checkRun(1, "test", ciCommit, "completed", "success"), "2026-11-28T03:15:02Z"),
		started(checkRun(2, "race", ciCommit, "in_progress", ""), "2026-11-28T03:15:40Z"),
		started(checkRun(3, "vet", ciCommit, "queued", ""), "2026-11-28T03:11:20Z"),
		checkRun(4, "build", ciCommit, "in_progress", ""),
	)})
	reading, err := (GitHub{Runner: runner}).RequiredChecks(context.Background(), ciCommit, []string{"test", "race", "vet", "build", "lint"})
	if err != nil {
		t.Fatalf("RequiredChecks() error = %v", err)
	}
	want := map[string]time.Time{
		"test": time.Date(2026, 11, 28, 3, 15, 2, 0, time.UTC),
		"race": time.Date(2026, 11, 28, 3, 15, 40, 0, time.UTC),
	}
	for _, check := range reading.Checks {
		if !check.StartedAt.Equal(want[check.Name]) {
			t.Errorf("check %q started at %v, want %v", check.Name, check.StartedAt, want[check.Name])
		}
	}
}

// When a check ended is read only for one GitHub reports finished.
func TestRequiredChecksSaysWhenEachFinishedCheckEnded(t *testing.T) {
	t.Parallel()

	completed := func(run, at string) string {
		return strings.TrimSuffix(run, "}") + fmt.Sprintf(`,"completed_at":%q}`, at)
	}
	runner := ciRunner()
	runner.reply("/check-runs?", execution.ProcessResult{Status: succeeded, Stdout: checkRunsAnswer(
		completed(checkRun(1, "test", ciCommit, "completed", "success"), "2026-11-28T03:35:02Z"),
		completed(checkRun(2, "race", ciCommit, "in_progress", ""), "2026-11-28T03:15:40Z"),
		completed(checkRun(3, "vet", ciCommit, "completed", "failure"), "not a time"),
	)})
	reading, err := (GitHub{Runner: runner}).RequiredChecks(context.Background(), ciCommit, []string{"test", "race", "vet"})
	if err != nil {
		t.Fatalf("RequiredChecks() error = %v", err)
	}
	want := map[string]time.Time{"test": time.Date(2026, 11, 28, 3, 35, 2, 0, time.UTC)}
	for _, check := range reading.Checks {
		if !check.CompletedAt.Equal(want[check.Name]) {
			t.Errorf("check %q ended at %v, want %v", check.Name, check.CompletedAt, want[check.Name])
		}
	}
}

func TestRequiredChecksMapsEveryOtherEndingAwayFromPassed(t *testing.T) {
	t.Parallel()

	for conclusion, want := range map[string]CheckResult{
		"cancelled": CheckCancelled, "skipped": CheckSkipped, "timed_out": CheckFailed,
		"action_required": CheckFailed, "neutral": CheckOther, "stale": CheckOther, "": CheckOther,
	} {
		if got := checkResult("completed", conclusion); got != want {
			t.Errorf("conclusion %q = %q, want %q", conclusion, got, want)
		}
	}
	if got := checkResult("queued", ""); got != CheckPending {
		t.Errorf("queued = %q", got)
	}
}

// A forge the harness cannot read is an error, never an empty or passing
// reading.
func TestRequiredChecksOnAForgeItCannotReadIsAnError(t *testing.T) {
	t.Parallel()

	unreachable := ciRunner()
	unreachable.reply("/check-runs?", execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 1, Stderr: "HTTP 502: bad gateway"})
	garbled := ciRunner()
	garbled.reply("/check-runs?", execution.ProcessResult{Status: succeeded, Stdout: "<html>"})
	unsized := ciRunner()
	unsized.reply("/check-runs?", execution.ProcessResult{Status: succeeded, Stdout: `{"check_runs":[]}`})
	truncated := ciRunner()
	truncated.reply("/check-runs?", execution.ProcessResult{Status: succeeded, Stdout: checkRunsAnswer(), OutputTruncation: "stopped at 1 MiB"})
	partial := ciRunner()
	partial.reply("/check-runs?", execution.ProcessResult{Status: succeeded, Stdout: `{"total_count":150,"check_runs":[` + checkRun(1, "test", ciCommit, "completed", "success") + `]}`})
	failed := ciRunner()
	failed.fail("/check-runs?", errors.New("spawn gh: no such file"))

	for name, runner := range map[string]*scriptedRunner{"unreachable": unreachable, "garbled": garbled, "unsized": unsized, "truncated": truncated, "partial": partial, "no gh": failed} {
		reading, err := (GitHub{Runner: runner}).RequiredChecks(context.Background(), ciCommit, []string{"test"})
		if err == nil {
			t.Errorf("%s: read %#v with no error", name, reading)
		}
		if reading.AllPassed() || len(reading.Checks) != 0 {
			t.Errorf("%s: returned a reading %#v beside the error", name, reading)
		}
	}
	if _, err := (GitHub{Runner: ciRunner()}).RequiredChecks(context.Background(), ciCommit, nil); err == nil {
		t.Error("no required checks returned no error")
	}
}

func TestCheckOutputNamesFailingTestsAndKeepsTheEndOfTheOutput(t *testing.T) {
	t.Parallel()

	var log strings.Builder
	for i := 0; i < 500; i++ {
		fmt.Fprintf(&log, "2026-11-17T10:00:00.0000000Z line %d\n", i)
	}
	log.WriteString("2026-11-17T10:00:01.0000000Z --- FAIL: TestOne (0.00s)\n")
	log.WriteString("2026-11-17T10:00:01.0000000Z     --- FAIL: TestOne/sub (0.00s)\n")
	log.WriteString("2026-11-17T10:00:01.0000000Z --- FAIL: TestOne (0.00s)\n")
	log.WriteString("2026-11-17T10:00:02.0000000Z FAIL\tgithub.com/acme/thing/pkg\t0.1s\n")
	log.WriteString("2026-11-17T10:00:03.0000000Z ##[error]Process completed with exit code 1.\n")
	runner := ciRunner()
	runner.reply("actions/jobs/42/logs", execution.ProcessResult{Status: succeeded, Stdout: log.String()})

	output, err := (GitHub{Runner: runner}).CheckOutput(context.Background(), RequiredCheck{Name: "test", ID: 42})
	if err != nil {
		t.Fatalf("CheckOutput() error = %v", err)
	}
	if strings.Join(output.FailingTests, ",") != "TestOne,TestOne/sub" {
		t.Errorf("failing tests = %v", output.FailingTests)
	}
	lines := strings.Split(output.Tail, "\n")
	if len(lines) != MaxCIOutputLines || !strings.Contains(lines[len(lines)-1], "Process completed") {
		t.Errorf("tail has %d lines ending %q, want %d ending at the error", len(lines), lines[len(lines)-1], MaxCIOutputLines)
	}
}

// A whole suite's log ends with the packages that passed, so the end the
// harness keeps carries the failing test's name nowhere near what it said.
// The failing tests' own lines are read from the whole log and kept beside it:
// the test's message, its package, and a test binary that ran out of time.
func TestCheckOutputKeepsTheFailingTestsOwnLinesFromTheWholeLog(t *testing.T) {
	t.Parallel()

	stamp := "2026-12-19T13:19:09.2198546Z "
	var log strings.Builder
	log.WriteString(stamp + "go test -timeout 43m ./...\n")
	log.WriteString(stamp + "--- FAIL: TestNoRunRecordWriterOutsideThisPackageIsUnlisted (1.42s)\n")
	log.WriteString(stamp + "    runrecordwriters_audit_test.go:462: internal/orchestrator/testharness/mergequeuerecovery.go sets a run's saved status\n")
	log.WriteString(stamp + "FAIL\n")
	log.WriteString(stamp + "FAIL\tgithub.com/acme/thing/internal/runstate\t1.841s\n")
	log.WriteString(stamp + "panic: test timed out after 43m0s\n")
	log.WriteString(stamp + "running tests:\n")
	log.WriteString(stamp + "\tTestASlowOne (43m0s)\n")
	log.WriteString(stamp + "\n")
	log.WriteString(stamp + "goroutine 1 [running]:\n")
	log.WriteString(stamp + "FAIL\tgithub.com/acme/thing/internal/orchestrator\t2580.004s\n")
	for i := 0; i < 500; i++ {
		fmt.Fprintf(&log, "%sok  \tgithub.com/acme/thing/internal/package%d\t0.01s\n", stamp, i)
	}
	log.WriteString(stamp + "FAIL\n")
	log.WriteString(stamp + "##[error]Process completed with exit code 2.\n")
	runner := ciRunner()
	runner.reply("actions/jobs/42/logs", execution.ProcessResult{Status: succeeded, Stdout: log.String()})

	output, err := (GitHub{Runner: runner}).CheckOutput(context.Background(), RequiredCheck{Name: "test", ID: 42})
	if err != nil {
		t.Fatalf("CheckOutput() error = %v", err)
	}
	if strings.Contains(output.Tail, "runrecordwriters_audit_test.go") {
		t.Fatalf("the end of this log should not reach the failing test; the test proves nothing: %q", output.Tail[:200])
	}
	want := strings.Join([]string{
		"--- FAIL: TestNoRunRecordWriterOutsideThisPackageIsUnlisted (1.42s)",
		"    runrecordwriters_audit_test.go:462: internal/orchestrator/testharness/mergequeuerecovery.go sets a run's saved status",
		"FAIL\tgithub.com/acme/thing/internal/runstate\t1.841s",
		"panic: test timed out after 43m0s",
		"running tests:",
		"\tTestASlowOne (43m0s)",
		"FAIL\tgithub.com/acme/thing/internal/orchestrator\t2580.004s",
	}, "\n")
	if output.Failures != want || output.FailuresCut {
		t.Errorf("failures = %q (cut %v), want %q", output.Failures, output.FailuresCut, want)
	}
}

func TestCheckOutputKeepsTheFirstFailingLinesWithinItsBound(t *testing.T) {
	t.Parallel()

	var log strings.Builder
	for i := 0; i < 400; i++ {
		fmt.Fprintf(&log, "--- FAIL: TestNumber%d (0.00s)\n    number_test.go:%d: %s\n", i, i, strings.Repeat("y", 60))
	}
	runner := ciRunner()
	runner.reply("actions/jobs/42/logs", execution.ProcessResult{Status: succeeded, Stdout: log.String()})
	output, err := (GitHub{Runner: runner}).CheckOutput(context.Background(), RequiredCheck{Name: "test", ID: 42})
	if err != nil {
		t.Fatal(err)
	}
	if len(output.Failures) > MaxCIFailureBytes || !output.FailuresCut || !strings.HasPrefix(output.Failures, "--- FAIL: TestNumber0 ") {
		t.Errorf("failures are %d bytes, cut %v, starting %q", len(output.Failures), output.FailuresCut, output.Failures[:min(len(output.Failures), 30)])
	}
}

func TestCheckOutputIsBoundedTo16KiB(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("x", 1000)
	var log strings.Builder
	for i := 0; i < 100; i++ {
		fmt.Fprintf(&log, "%s %d\n", long, i)
	}
	runner := ciRunner()
	runner.reply("actions/jobs/42/logs", execution.ProcessResult{Status: succeeded, Stdout: log.String()})
	output, err := (GitHub{Runner: runner}).CheckOutput(context.Background(), RequiredCheck{Name: "test", ID: 42})
	if err != nil {
		t.Fatal(err)
	}
	if len(output.Tail) > MaxCIOutputBytes || !output.Cut || !strings.HasSuffix(output.Tail, " 99") {
		t.Errorf("tail is %d bytes, cut %v, ending %q", len(output.Tail), output.Cut, output.Tail[max(len(output.Tail)-8, 0):])
	}
}

// Secrets are removed before anything is returned for a caller to write: the
// values the harness holds, and ones recognized by their shape.
func TestCheckOutputRemovesSecretsFromTheOutputAndTheTestNames(t *testing.T) {
	t.Parallel()

	const held = "hunter2-held-secret"
	const shaped = "ghp_abcdefghijklmnopqrstuvwxyz0123456789"
	log := "--- FAIL: TestUses_" + held + " (0.00s)\n" +
		"token " + held + " and " + shaped + "\n" +
		"##[error]Process completed with exit code 1.\n"
	runner := ciRunner()
	runner.reply("actions/jobs/42/logs", execution.ProcessResult{Status: succeeded, Stdout: log})
	output, err := (GitHub{Runner: runner, RedactValues: []string{held}}).CheckOutput(context.Background(), RequiredCheck{Name: "test", ID: 42})
	if err != nil {
		t.Fatal(err)
	}
	everything := output.Tail + strings.Join(output.FailingTests, "\n")
	if strings.Contains(everything, held) || strings.Contains(everything, shaped) {
		t.Errorf("a secret survived: %q", everything)
	}
	if len(output.FailingTests) != 1 {
		t.Errorf("failing tests = %v, want the one test still named", output.FailingTests)
	}
}

// ghLogRunner answers the log read the way gh does: a gh that knows the
// escape-sequence flag refuses to print a log carrying escape sequences
// without it, and an older gh refuses the flag itself.
type ghLogRunner struct {
	log      string
	knowFlag bool
	commands [][]string
}

func (r *ghLogRunner) Run(_ context.Context, command execution.Command, _ execution.OutputObserver) (execution.ProcessResult, error) {
	r.commands = append(r.commands, append([]string(nil), command.Args...))
	if contains(command.Args, "get-url") {
		return execution.ProcessResult{Status: succeeded, Stdout: ciRemote}, nil
	}
	flagged := contains(command.Args, "--allow-escape-sequences")
	switch {
	case flagged && !r.knowFlag:
		return execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 1, Stderr: "unknown flag: --allow-escape-sequences\n\nUsage:  gh api <endpoint> [flags]"}, nil
	case !flagged && r.knowFlag && strings.Contains(r.log, "\x1b"):
		return execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 1, Stderr: "the response contains terminal escape sequences; pass --allow-escape-sequences to print them"}, nil
	}
	return execution.ProcessResult{Status: succeeded, Stdout: r.log}, nil
}

// colouredLog is a failing Go test job's log as GitHub keeps it, with the
// colour codes and the other terminal sequences the runner printed.
const colouredLog = "2026-11-19T15:11:00.0000000Z \x1b[36;1mmake test\x1b[0m\n" +
	"2026-11-19T15:11:01.0000000Z \x1b]0;window title\x07=== RUN   TestWidget\n" +
	"2026-11-19T15:11:02.0000000Z \x1b[31m--- FAIL\x1b[0m: \x1b[1mTestWidget\x1b[0m (0.01s)\n" +
	"2026-11-19T15:11:02.0000000Z     widget_test.go:12: got 1, want 2\x1b[K\r\n" +
	"2026-11-19T15:11:03.0000000Z \x1b[31mFAIL\x1b[0m\tgithub.com/acme/thing/widget\t0.2s\n" +
	"2026-11-19T15:11:03.0000000Z ##[error]Process completed with exit code 1.\n"

// A log carrying terminal colour codes is read, and the codes are gone from
// everything returned: the failing test is named through them, and the end of
// the output keeps its words without them.
func TestCheckOutputReadsALogCarryingColourCodes(t *testing.T) {
	t.Parallel()

	runner := &ghLogRunner{log: colouredLog, knowFlag: true}
	output, err := (GitHub{Runner: runner}).CheckOutput(context.Background(), RequiredCheck{Name: "test", ID: 42})
	if err != nil {
		t.Fatalf("CheckOutput() error = %v", err)
	}
	if strings.Join(output.FailingTests, ",") != "TestWidget" {
		t.Errorf("failing tests = %v, want TestWidget", output.FailingTests)
	}
	if strings.ContainsAny(output.Tail, "\x1b\x07") {
		t.Errorf("the end of the output still carries terminal sequences: %q", output.Tail)
	}
	for _, want := range []string{"--- FAIL: TestWidget (0.01s)", "widget_test.go:12: got 1, want 2", "=== RUN   TestWidget", "Process completed with exit code 1."} {
		if !strings.Contains(output.Tail, want) {
			t.Errorf("the end of the output lacks %q:\n%s", want, output.Tail)
		}
	}
	reads := 0
	for _, command := range runner.commands {
		if contains(command, "api") {
			reads++
			if !contains(command, "--allow-escape-sequences") {
				t.Errorf("the log was asked for without the escape-sequence flag: %v", command)
			}
		}
	}
	if reads != 1 {
		t.Errorf("the log was read %d times, want once", reads)
	}
}

// A gh older than the escape-sequence flag refuses the flag and never refuses
// escape sequences, so the log is read again without it.
func TestCheckOutputReadsTheLogWithAGhThatLacksTheFlag(t *testing.T) {
	t.Parallel()

	runner := &ghLogRunner{log: colouredLog}
	output, err := (GitHub{Runner: runner}).CheckOutput(context.Background(), RequiredCheck{Name: "test", ID: 42})
	if err != nil {
		t.Fatalf("CheckOutput() error = %v", err)
	}
	if strings.Join(output.FailingTests, ",") != "TestWidget" || strings.Contains(output.Tail, "\x1b") {
		t.Errorf("output = %#v", output)
	}
}

// The other readers of a job's log — the failing step the merge queue and a red
// target branch record, and the end of a job's log — read a coloured log the
// same way and get it without terminal sequences.
func TestEveryJobLogReaderReadsALogCarryingColourCodes(t *testing.T) {
	t.Parallel()

	tail, err := (GitHub{Runner: &ghLogRunner{log: colouredLog, knowFlag: true}}).JobLogTail(context.Background(), 42, 50)
	if err != nil || strings.Contains(tail, "\x1b") || !strings.Contains(tail, "--- FAIL: TestWidget") {
		t.Errorf("JobLogTail() = %q, %v, want the log read without terminal sequences", tail, err)
	}
	failure, err := (GitHub{Runner: &ghLogRunner{log: colouredLog, knowFlag: true}}).FailedStep(context.Background(), 42, 4096)
	if err != nil || strings.Contains(failure.Output, "\x1b") || !strings.Contains(failure.Output, "--- FAIL: TestWidget") {
		t.Errorf("FailedStep() = %#v, %v, want the log read without terminal sequences", failure, err)
	}
}

func TestPlainLogRemovesWhatATerminalWouldActOn(t *testing.T) {
	t.Parallel()

	for _, test := range []struct{ log, want string }{
		{"plain text\twith a tab\r\n", "plain text\twith a tab\r\n"},
		{"\x1b[1;31mred\x1b[0m and \x1b[38;5;208morange\x1b[m", "red and orange"},
		{"\x1b]0;title\x07after", "after"},
		{"\x1b]8;;https://example.com\x1b\\link\x1b]8;;\x1b\\", "link"},
		{"\x1bPdevice\x1b\\kept", "kept"},
		{"\x1b(Bcharset \x1b=keypad", "charset keypad"},
		{"\u009b31meight-bit\u009b0m", "eight-bit"},
		{"bell\x07 backspace\x08 nul\x00", "bell backspace nul"},
		{"naïve – unicode stays", "naïve – unicode stays"},
	} {
		if got := PlainLog(test.log); got != test.want {
			t.Errorf("PlainLog(%q) = %q, want %q", test.log, got, test.want)
		}
	}
}

func TestCheckOutputOnALogItCannotReadIsAnError(t *testing.T) {
	t.Parallel()

	refused := ciRunner()
	refused.reply("actions/jobs/42/logs", execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 1, Stderr: "HTTP 403: Resource not accessible by integration"})
	if _, err := (GitHub{Runner: refused}).CheckOutput(context.Background(), RequiredCheck{Name: "test", ID: 42}); !errors.Is(err, ErrForgeAccessRefused) {
		t.Errorf("refused log error = %v", err)
	}
	cut := ciRunner()
	cut.reply("actions/jobs/42/logs", execution.ProcessResult{Status: succeeded, Stdout: "start", OutputTruncation: "stopped"})
	if _, err := (GitHub{Runner: cut}).CheckOutput(context.Background(), RequiredCheck{Name: "test", ID: 42}); err == nil {
		t.Error("a log whose end was not kept returned no error")
	}
	if _, err := (GitHub{Runner: ciRunner()}).CheckOutput(context.Background(), RequiredCheck{Name: "test"}); err == nil {
		t.Error("a check with no run returned no error")
	}
}

// The table in internal/config says what the GitHub adapter does. Each
// capability it marks is run here against a fake forge command, and a
// capability the list names that is not run here fails, so the table cannot
// claim something the adapter does not do.
func TestTheConfigurationTableMatchesWhatTheAdapterDoes(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	probes := map[config.ForgeCapability]func(t *testing.T) error{
		config.ForgePushBranch: func(t *testing.T) error {
			runner := ciRunner()
			runner.reply("ls-remote", execution.ProcessResult{Status: succeeded, Stdout: ciCommit + "\trefs/heads/" + ciBranch + "\n"})
			return (GitHub{Runner: runner, Dir: t.TempDir()}).PushBranch(ctx, PushRequest{Branch: ciBranch, Commit: ciCommit})
		},
		config.ForgeOpenDraftRequest: func(t *testing.T) error {
			runner := ciRunner()
			runner.reply("pr list", execution.ProcessResult{Status: succeeded, Stdout: "[]\n"})
			runner.replyAfter("pr list", 1, execution.ProcessResult{Status: succeeded, Stdout: `[{"number":7,"url":"u","state":"OPEN"}]`})
			if _, err := (GitHub{Runner: runner, Dir: t.TempDir()}).EnsureDraft(ctx, ciRequest()); err != nil {
				return err
			}
			if created := runner.matching("pr create"); len(created) != 1 || !contains(created[0], "--draft") {
				return fmt.Errorf("no draft was opened: %v", created)
			}
			return nil
		},
		config.ForgeReadCheckResults: func(t *testing.T) error {
			runner := ciRunner()
			runner.reply("/check-runs?", execution.ProcessResult{Status: succeeded, Stdout: checkRunsAnswer(checkRun(1, "test", ciCommit, "completed", "success"))})
			reading, err := (GitHub{Runner: runner}).RequiredChecks(ctx, ciCommit, []string{"test"})
			if err == nil && !reading.AllPassed() {
				return errors.New("a passing check did not read as passed")
			}
			return err
		},
		config.ForgeReadCheckOutput: func(t *testing.T) error {
			runner := ciRunner()
			runner.reply("actions/jobs/1/logs", execution.ProcessResult{Status: succeeded, Stdout: "--- FAIL: TestX\n"})
			output, err := (GitHub{Runner: runner}).CheckOutput(ctx, RequiredCheck{Name: "test", ID: 1})
			if err == nil && len(output.FailingTests) != 1 {
				return errors.New("a failing test was not named")
			}
			return err
		},
	}
	for _, capability := range config.CIForgeCapabilities() {
		probe, ok := probes[capability]
		if !ok {
			t.Errorf("capability %q is listed by the configuration and not exercised here: the adapter has no probe for it", capability)
			continue
		}
		if !config.ForgeAdapterCan("github", capability) {
			t.Errorf("the adapter does %q, and the configuration's table says it cannot", capability)
		}
		if err := probe(t); err != nil {
			t.Errorf("capability %q: the table says the adapter does it, and it did not: %v", capability, err)
		}
	}
}

// The digest of the workflow files at a commit changes when any workflow file's
// content changes, does not depend on the order the forge lists them, and is an
// error where there is nothing to digest.
func TestWorkflowDigestChangesWithAnyWorkflowFileAndNeedsOne(t *testing.T) {
	t.Parallel()

	digest := func(listing string) (string, error) {
		runner := ciRunner()
		runner.reply("/contents/.github/workflows?ref="+ciCommit, execution.ProcessResult{Status: succeeded, Stdout: listing})
		return (GitHub{Runner: runner}).WorkflowDigest(context.Background(), ciCommit)
	}
	a := `{"path":".github/workflows/a.yml","sha":"aaa","type":"file"}`
	b := `{"path":".github/workflows/b.yml","sha":"bbb","type":"file"}`
	first, err := digest("[" + a + "," + b + "]")
	if err != nil || first == "" {
		t.Fatalf("digest = %q, %v", first, err)
	}
	if reordered, _ := digest("[" + b + "," + a + "]"); reordered != first {
		t.Errorf("the digest depends on listing order: %q vs %q", reordered, first)
	}
	changed := `{"path":".github/workflows/b.yml","sha":"ccc","type":"file"}`
	if edited, _ := digest("[" + a + "," + changed + "]"); edited == first {
		t.Error("a changed workflow file left the digest as it was")
	}
	if _, err := digest("[]"); err == nil {
		t.Error("a commit with no workflow files was given a digest")
	}
	if _, err := (GitHub{Runner: ciRunner()}).WorkflowDigest(context.Background(), "0123456"); err == nil {
		t.Error("a commit named by a prefix was accepted")
	}
}
