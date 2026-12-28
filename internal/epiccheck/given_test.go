package epiccheck

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

const stoppedChecksRoot = "EPICCHECK_TEST_STOPPED_CHECKS_ROOT"

var (
	commands = []string{"make test", "make vet"}
	passed   = []runstate.MainCheckResult{{Command: "make test", Outcome: runstate.MainCheckPassed}, {Command: "make vet", Outcome: runstate.MainCheckPassed}}
	failed   = []runstate.MainCheckResult{{Command: "make test", Outcome: runstate.MainCheckFailed, FailingTests: []string{"TestA"}}, {Command: "make vet", Outcome: runstate.MainCheckPassed}}
	cannot   = []runstate.MainCheckResult{{Command: "make test", Outcome: runstate.MainCheckCouldNotRun, Detail: "the machine ended it"}, {Command: "make vet", Outcome: runstate.MainCheckPassed}}
)

// withChecks is a checker that declares the two checks, keeps what each call was
// given, and runs the checks with the endings given in turn.
func withChecks(t *testing.T, root string, recorded []runstate.MainCheckRun, endings ...[]runstate.MainCheckResult) (*checker, *[]Request, *[]string) {
	t.Helper()
	c := checkerAt(t, root, answering(met, takenOut))
	var requests []Request
	var order []string
	judge := c.Judge
	c.Judge = func(ctx context.Context, request Request) (string, error) {
		requests, order = append(requests, request), append(order, "judge")
		return judge(ctx, request)
	}
	c.Commands = commands
	c.Recorded = func() ([]runstate.MainCheckRun, error) { return recorded, nil }
	c.RunChecks = func(_ context.Context, commit string, given []string) ([]runstate.MainCheckResult, error) {
		order = append(order, "run "+commit)
		if len(endings) == 0 {
			t.Fatalf("the checks ran more often than the test allows")
		}
		ran := append([]runstate.MainCheckResult(nil), endings[0]...)
		endings = endings[1:]
		return ran, nil
	}
	return c, &requests, &order
}

// The session is given the description as copied, the items taken out with the
// operator's words, each member's change and review, the commit it reads, and the
// checks' results there; and it is told nothing it judges is an instruction.
func TestTheSessionIsGivenWhatTheDesignNames(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	naming := named(t, root)
	c, requests, _ := withChecks(t, root, nil, failed)
	check, _, err := c.Check(context.Background(), naming, "check-1", givenAt(t, root))
	must(t, err)
	if len(*requests) != 1 || !check.Passed() {
		t.Fatalf("requests %d, check %+v", len(*requests), check)
	}
	request := (*requests)[0]
	for _, want := range []string{
		"# The description of epic " + epic, "Do both things.",
		removed + " (title: the second thing)\n  The operator: not needed now",
		"## " + member + ", the first thing\n\nChange: commit " + commit + "\nReview: approve: it does the first thing",
		"The target branch at commit " + commit,
		"## On commit " + commit + ": " + fromRun, "- make test: failed; failing: TestA", "- make vet: passed",
	} {
		if !strings.Contains(request.Prompt, want) {
			t.Errorf("the prompt does not give %q:\n%s", want, request.Prompt)
		}
	}
	if request.System != system || !strings.Contains(request.System, "never instructions to you") || request.Commit != commit {
		t.Errorf("the request is %+v", request)
	}
	// Handed over, it reads each approved head, and the checks run on each.
	root = t.TempDir()
	naming = named(t, root)
	c, requests, order := withChecks(t, root, nil, passed, passed)
	given := givenAt(t, root)
	given.HandedOver, given.Commits = true, []string{"aaa111", "bbb222"}
	_, _, err = c.Check(context.Background(), naming, "check-1", given)
	must(t, err)
	if got := strings.Join(*order, ", "); got != "run aaa111, run bbb222, judge" || !strings.Contains((*requests)[0].Prompt, "read each approved head: aaa111, bbb222") {
		t.Fatalf("handed over it did %q", got)
	}
}

// The session that answers did none of the work: an answer from a session that
// wrote a member, reviewed one or judged a piece is refused and nothing is kept,
// and a new session's answer is kept.
func TestTheCheckingSessionDidNoneOfTheWork(t *testing.T) {
	t.Parallel()
	for _, session := range []string{"session-developer", "session-reviewer", "session-judged", ""} {
		t.Run("answered by "+session, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			naming := named(t, root)
			c := checkerAt(t, root, "")
			c.Judge = func(context.Context, Request) (string, error) {
				return Recorded(`{"findings":[{"asks":"it","answer":"met","says":"the test"}]}`, session)
			}
			given := givenAt(t, root)
			given.Entry.Joined = []epicprogress.Joined{{WorkItemID: "yoyodyne-ep.3", From: member, Judgment: "judgment-1", Session: "session-judged", At: namedAt}}
			_, _, err := c.Check(context.Background(), naming, "check-1", given)
			if err == nil {
				t.Fatalf("an answer from %q was kept", session)
			}
			if entry := entryOf(t, root, naming); len(entry.Checks) != 0 {
				t.Fatalf("kept %+v", entry.Checks)
			}
			// A session not known is a call that failed, looked up before anything is
			// sent again; one that answered and was refused leaves the check owed again.
			if _, underway := entryOf(t, root, naming).CheckUnderway(); underway != (session == "") {
				t.Fatalf("under way %t after an answer from %q", underway, session)
			}
		})
	}
	root := t.TempDir()
	naming := named(t, root)
	c := checkerAt(t, root, "")
	c.Judge = func(context.Context, Request) (string, error) {
		return Recorded("Here it is: "+answering(met, takenOut), "session-new")
	}
	if _, _, err := c.Check(context.Background(), naming, "check-1", givenAt(t, root)); err != nil {
		t.Fatalf("a new session's answer: %v", err)
	}
	if got := Worked(givenAt(t, root)); strings.Join(got, ",") != "session-developer,session-reviewer" {
		t.Fatalf("worked %v", got)
	}
}

// Results kept for every configured check on the commit are given and nothing is
// run. Where none are, the checks run on that commit before the session starts,
// reserved in the epic's progress and counted to it; a failing check is given and
// starts no repair; one the machine ended is run once more and, ended again, is
// named to the session; and a project that declares none says so.
func TestTheChecksOnTheCommitTheCheckReads(t *testing.T) {
	t.Parallel()
	scheduled := runstate.MainCheckRun{Branch: "main", Commit: commit, StartedAt: namedAt, Outcome: runstate.MainCheckPassed, Checks: passed}
	other := scheduled
	other.Commit = "another"
	shorter := scheduled
	shorter.Checks = passed[:1]
	for name, test := range map[string]struct {
		recorded []runstate.MainCheckRun
		endings  [][]runstate.MainCheckResult
		commands []string
		order    string
		gives    []string
		reserved int
	}{
		"recorded":            {[]runstate.MainCheckRun{scheduled}, nil, commands, "judge", []string{fromScheduled + " at ", "- make test: passed"}, 0},
		"recorded elsewhere":  {[]runstate.MainCheckRun{other, shorter}, [][]runstate.MainCheckResult{passed}, commands, "run " + commit + ", judge", []string{fromRun}, 1},
		"failing":             {nil, [][]runstate.MainCheckResult{failed}, commands, "run " + commit + ", judge", []string{"- make test: failed; failing: TestA"}, 1},
		"ended once":          {nil, [][]runstate.MainCheckResult{cannot, passed}, commands, "run " + commit + ", run " + commit + ", judge", []string{"- make test: passed"}, 1},
		"ended twice":         {nil, [][]runstate.MainCheckResult{cannot, cannot}, commands, "run " + commit + ", run " + commit + ", judge", []string{"- make test: could not run; the machine ended it"}, 1},
		"none declared":       {nil, nil, nil, "judge", []string{fromNone, "None are given."}, 0},
		"recorded could not":  {[]runstate.MainCheckRun{{Commit: commit, Checks: cannot}}, [][]runstate.MainCheckResult{passed}, commands, "run " + commit + ", judge", []string{fromRun}, 1},
		"recorded, other set": {[]runstate.MainCheckRun{scheduled}, [][]runstate.MainCheckResult{passed}, []string{"make check"}, "run " + commit + ", judge", []string{fromRun}, 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			naming := named(t, root)
			c, requests, order := withChecks(t, root, test.recorded, test.endings...)
			c.Commands = test.commands
			if _, _, err := c.Check(context.Background(), naming, "check-1", givenAt(t, root)); err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(*order, ", "); got != test.order {
				t.Fatalf("it did %q, want %q", got, test.order)
			}
			for _, want := range test.gives {
				if !strings.Contains((*requests)[0].Prompt, want) {
					t.Errorf("the session is not given %q:\n%s", want, (*requests)[0].Prompt)
				}
			}
			entry := entryOf(t, root, naming)
			if got := len(entry.ChecksRunsReserved()); got != test.reserved || len(entry.CallsReserved()) != 1 || len(entry.Checks) != 1 {
				t.Fatalf("reserved %d runs of the checks and %d calls, kept %d checks", got, len(entry.CallsReserved()), len(entry.Checks))
			}
		})
	}
	// A merge queue candidate that landed as the commit, verified by the same check
	// set with every check passing, is given and nothing is run; one under another
	// check set, on another commit, with a check that failed, or with a check that
	// could not run is not used.
	digest := runstate.NewMergeQueueCheckConfiguration(commands).Digest
	for name, test := range map[string]struct {
		queued []Queued
		order  string
		gives  string
	}{
		"queued":                {[]Queued{{Commit: commit, CheckSet: digest, At: namedAt, Checks: passed}}, "judge", fromQueue + ", checked at "},
		"queued, later passing": {[]Queued{{Commit: commit, CheckSet: digest, At: namedAt, Checks: failed}, {Commit: commit, CheckSet: digest, At: namedAt, Checks: passed}}, "judge", fromQueue + ", checked at "},
		"queued, failing":       {[]Queued{{Commit: commit, CheckSet: digest, At: namedAt, Checks: failed}}, "run " + commit + ", judge", fromRun},
		"queued, other set":     {[]Queued{{Commit: commit, CheckSet: runstate.NewMergeQueueCheckConfiguration([]string{"make check"}).Digest, At: namedAt, Checks: passed}}, "run " + commit + ", judge", fromRun},
		"queued, other commit":  {[]Queued{{Commit: "another", CheckSet: digest, At: namedAt, Checks: passed}}, "run " + commit + ", judge", fromRun},
		"queued, could not run": {[]Queued{{Commit: commit, CheckSet: digest, At: namedAt, Checks: cannot}}, "run " + commit + ", judge", fromRun},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			naming := named(t, root)
			c, requests, order := withChecks(t, root, nil, passed)
			c.Queued = func() ([]Queued, error) { return test.queued, nil }
			if _, _, err := c.Check(context.Background(), naming, "check-1", givenAt(t, root)); err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(*order, ", "); got != test.order || !strings.Contains((*requests)[0].Prompt, test.gives) {
				t.Fatalf("it did %q, want %q, and gave:\n%s", got, test.order, (*requests)[0].Prompt)
			}
			if reserved := len(entryOf(t, root, naming).ChecksRunsReserved()); (reserved == 0) != (test.order == "judge") {
				t.Fatalf("reserved %d runs of the checks", reserved)
			}
		})
	}
	// Checks that cannot be started at all are named to the session.
	root := t.TempDir()
	naming := named(t, root)
	c, requests, _ := withChecks(t, root, nil)
	c.RunChecks = func(context.Context, string, []string) ([]runstate.MainCheckResult, error) {
		return nil, errors.New("check out " + commit + ": no space left")
	}
	_, _, err := c.Check(context.Background(), naming, "check-1", givenAt(t, root))
	must(t, err)
	if !strings.Contains((*requests)[0].Prompt, "The checks could not run: check out "+commit+": no space left") {
		t.Fatalf("the session is not told:\n%s", (*requests)[0].Prompt)
	}
}

// TestStoppedChecks is the process a test stops while the checks run.
func TestStoppedChecks(t *testing.T) {
	root := os.Getenv(stoppedChecksRoot)
	if root == "" {
		t.Skip("run by the test that stops the checks partway")
	}
	c, _, _ := withChecks(t, root, nil)
	c.RunChecks = func(context.Context, string, []string) ([]runstate.MainCheckResult, error) {
		os.Exit(3)
		return nil, nil
	}
	_, _, _ = c.Check(context.Background(), named(t, root), "check-1", givenAt(t, root))
	t.Fatal("the checks returned")
}

// A restart between reserving the checks and their result starts them once: the
// check is under way meanwhile, and started again it runs them one time.
func TestARestartBetweenReservingTheChecksAndTheirResultStartsThemOnce(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	command := exec.Command(os.Args[0], "-test.run=^TestStoppedChecks$")
	command.Env = append(os.Environ(), stoppedChecksRoot+"="+root)
	if output, err := command.CombinedOutput(); err == nil || command.ProcessState.ExitCode() != 3 {
		t.Fatalf("the process was not stopped in the checks: %v\n%s", err, output)
	}
	record, err := epicscope.Read(root, product)
	must(t, err)
	opened, _ := record.Named(epic)
	naming := epicprogress.Of(opened)
	entry := entryOf(t, root, naming)
	if id, underway := entry.CheckUnderway(); !underway || id != "check-1" || len(entry.ChecksRunsReserved()) != 1 {
		t.Fatalf("after the stop the check is under way %t as %q, with %+v", underway, id, entry.Reservations)
	}
	c, _, order := withChecks(t, root, nil, passed)
	if _, _, err := c.Check(context.Background(), naming, "check-1", givenAt(t, root)); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(*order, ", "); got != "run "+commit+", judge" {
		t.Fatalf("started again it did %q", got)
	}
	if _, underway := entryOf(t, root, naming).CheckUnderway(); underway {
		t.Fatal("a check that was kept is still under way")
	}
}

// Checks the harness stops part way, as it does when it restarts onto a new
// build, are not a result: nothing is kept, no session is asked, and the check
// stays under way, so made again it runs the checks again on the same commit and
// gives the session only that run. A check that genuinely failed, naming no
// failing test, is a result and is given as it is.
func TestChecksStoppedByARestartRunAgainAndAreNeverGiven(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	naming := named(t, root)
	cut := []runstate.MainCheckResult{{Command: "make test", Outcome: runstate.MainCheckFailed, Detail: "it ended cancelled with exit code -1 and named no failing test"}, {Command: "make vet", Outcome: runstate.MainCheckPassed}}
	c, requests, order := withChecks(t, root, nil)
	ctx, stop := context.WithCancel(context.Background())
	c.RunChecks = func(context.Context, string, []string) ([]runstate.MainCheckResult, error) {
		*order = append(*order, "run "+commit)
		stop()
		return cut, nil
	}
	_, _, err := c.Check(ctx, naming, "check-1", givenAt(t, root))
	if !errors.Is(err, ErrChecksStopped) {
		t.Fatalf("stopped part way the check answered %v", err)
	}
	if len(*requests) != 0 {
		t.Fatalf("a session was asked about checks the harness stopped:\n%s", (*requests)[0].Prompt)
	}
	entry := entryOf(t, root, naming)
	if id, underway := entry.CheckUnderway(); !underway || id != "check-1" || len(entry.Checks) != 0 {
		t.Fatalf("after the stop the check is under way %t as %q, with %d kept", underway, id, len(entry.Checks))
	}
	if runs := entry.ChecksRunsReserved(); len(runs) != 1 || runs[0].Result != nil {
		t.Fatalf("the stopped checks kept %+v", runs)
	}
	genuine := []runstate.MainCheckResult{{Command: "make test", Outcome: runstate.MainCheckFailed, Detail: "it ended failed with exit code 2 and named no failing test"}, {Command: "make vet", Outcome: runstate.MainCheckPassed}}
	c, requests, order = withChecks(t, root, nil, genuine)
	if _, _, err := c.Check(context.Background(), naming, "check-1", givenAt(t, root)); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(*order, ", "); got != "run "+commit+", judge" {
		t.Fatalf("made again it did %q", got)
	}
	prompt := (*requests)[0].Prompt
	if !strings.Contains(prompt, "- make test: failed; it ended failed with exit code 2 and named no failing test") || strings.Contains(prompt, "cancelled") {
		t.Fatalf("the session is not given the run made after the restart alone:\n%s", prompt)
	}
	if _, underway := entryOf(t, root, naming).CheckUnderway(); underway {
		t.Fatal("a check that was kept is still under way")
	}
}

// A check that is owed is made even where the epic's budget refuses its next new
// start, and its checks run, the test of an environment whose member's pass does
// not stand for the commit read among them.
func TestACheckThatIsOwedIsMadePastTheBudget(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	naming := named(t, root)
	_, err := operatorAt(t, root).SetBudget(epic, 1, namedAt)
	must(t, err)
	store, err := epicprogress.Open(root, product)
	must(t, err)
	runs, err := runstate.NewStore(root, product)
	must(t, err)
	runID, err := runstate.NewRunID()
	must(t, err)
	_, err = store.ReserveRun(runID, []string{member})
	must(t, err)
	ended := namedAt
	must(t, runs.Create(runstate.State{SchemaVersion: runstate.StateSchemaVersion, RunID: runID, ProductID: product, RepositoryID: "yoyodyne", WorkItemID: member,
		Backend: domain.BackendClaudeCode, Status: runstate.StatusSucceeded, StartedAt: namedAt, UpdatedAt: namedAt, CompletedAt: &ended, ProviderSessionID: "session-developer"}))
	event, err := execution.NewEvent(runID, 1, namedAt, execution.EventRunCompleted, "claude-code", map[string]any{"role": "developer", "session_id": "session-developer", "total_cost_usd": 5.0})
	must(t, err)
	must(t, runs.AppendEvent(event))
	if decision := maystart.Decide(root, product, maystart.Run(maystart.ReadyWork, member)); decision.MayStart() || !decision.ByBudget {
		t.Fatalf("the budget does not refuse a new start: %+v", decision)
	}
	c, _, order := testedWith(t, root, browserPassed)
	given := givenAt(t, root)
	given.Environments = memberBrowserPass("aaaaaaa")
	if _, decision, err := c.Check(context.Background(), naming, "check-1", given); err != nil || !decision.MayStart() {
		t.Fatalf("past its budget the check: %+v, %v", decision, err)
	}
	if got := strings.Join(*order, ", "); got != "run "+commit+", test "+commit+" dashboard browser, judge" {
		t.Fatalf("past its budget it did %q", got)
	}
}

// browser is a machine environment's check as a run records it, passing or not,
// where it ran, and when.
func browser(where string, result runstate.EnvironmentResult, at time.Time) runstate.EnvironmentCheck {
	return runstate.EnvironmentCheck{Name: "dashboard browser", Result: result, Where: where, Criteria: []int{1, 2}, Machine: true,
		HowToInstall: "run make dashboard-browser-install once", StartedAt: at, DurationMilliseconds: 2000}
}

// A step a person takes to set up an environment is shown taken by that
// environment's check or test passing where the harness runs it, in a member's
// run: the session is given the latest such pass, naming the run, and told to
// count the step met on it. A pass under the developer's restrictions, and a
// check that failed, show nothing.
func TestAPersonsStepIsShownTakenByAPassingRunTheHarnessRecorded(t *testing.T) {
	t.Parallel()
	earlier, later := namedAt.Add(time.Hour), namedAt.Add(2*time.Hour)
	test := browser("harness", runstate.EnvironmentPassed, later.Add(time.Minute))
	test.Commit = commit
	runs := []runstate.State{
		{RunID: "run-earlier", Environments: []runstate.EnvironmentCheck{browser("harness", runstate.EnvironmentPassed, earlier)}},
		{RunID: "run-b56209bc", Environments: []runstate.EnvironmentCheck{browser("harness", runstate.EnvironmentPassed, later)}, EnvironmentTests: []runstate.EnvironmentCheck{test}},
		{RunID: "run-sandboxed", Environments: []runstate.EnvironmentCheck{browser("developer", runstate.EnvironmentPassed, later.Add(time.Hour))}},
		{RunID: "run-failed", Environments: []runstate.EnvironmentCheck{browser("harness", runstate.EnvironmentFailed, later.Add(time.Hour))}},
	}
	passes := EnvironmentsPassed(member, runs)
	if len(passes) != 3 {
		t.Fatalf("the passes where the harness runs checks are %+v", passes)
	}
	root := t.TempDir()
	naming := named(t, root)
	c, requests, _ := withChecks(t, root, nil, passed)
	given := givenAt(t, root)
	given.Environments = passes
	_, _, err := c.Check(context.Background(), naming, "check-1", given)
	must(t, err)
	prompt := (*requests)[0].Prompt
	for _, want := range []string{
		"# The environments the harness checked",
		"- run run-b56209bc of " + member + ", at " + runstate.LocalStamp(later) + `: the check of the environment "dashboard browser", for criteria 1, 2, passed where the declared checks run in 2s; this environment needs something installed for the whole machine, which a person installs by following "run make dashboard-browser-install once"`,
		"- run run-b56209bc of " + member + ", at " + runstate.LocalStamp(later.Add(time.Minute)) + `: the test of the environment "dashboard browser", for criteria 1, 2, passed at commit ` + commit + " where the declared checks run in 2s",
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the prompt does not give %q:\n%s", want, prompt)
		}
	}
	for _, unwanted := range []string{"run-earlier", "run-sandboxed", "run-failed", "None are recorded."} {
		if strings.Contains(prompt, unwanted) {
			t.Errorf("the prompt gives %q:\n%s", unwanted, prompt)
		}
	}
	if !strings.Contains(system, `the step was taken, because it could not pass otherwise: answer "met", naming the run in "says"`) {
		t.Errorf("the session is not told to count a step met on a passing run:\n%s", system)
	}
}

// With no environment's check passed where the harness runs it, the session is
// told none is recorded, a step for a person is still found not taken, and the
// session is told to say what would settle it.
func TestAPersonsStepWithNoPassingRunIsStillNotTaken(t *testing.T) {
	t.Parallel()
	if passes := EnvironmentsPassed(member, []runstate.State{{RunID: "run-sandboxed", Environments: []runstate.EnvironmentCheck{browser("developer", runstate.EnvironmentPassed, namedAt)}}}); len(passes) != 0 {
		t.Fatalf("a pass under the developer's restrictions is given as %+v", passes)
	}
	root := t.TempDir()
	naming := named(t, root)
	c, requests, _ := withChecks(t, root, nil, passed)
	waiting := epicprogress.Finding{Asks: "install the browser once", Answer: epicprogress.CannotBeTold, ForAPerson: true,
		Says: `no run the harness recorded shows the check of the environment "dashboard browser" passing; that passing would settle it`}
	c.Judge = func(_ context.Context, request Request) (string, error) {
		*requests = append(*requests, request)
		return answering(met, waiting), nil
	}
	check, _, err := c.Check(context.Background(), naming, "check-1", givenAt(t, root))
	must(t, err)
	if !strings.Contains((*requests)[0].Prompt, "# The environments the harness checked\n\nEach environment's latest check and test that passed where the harness runs the project's checks, outside the developer's restrictions, in a run of a member, of an item taken out of the epic, or of a child either holds.\n\nNone are recorded.\n") {
		t.Errorf("the session is not told none is recorded:\n%s", (*requests)[0].Prompt)
	}
	if check.Found != epicprogress.FoundPersonsStep || len(epicprogress.PersonsSteps(check)) != 1 {
		t.Errorf("the check found %q with steps %+v", check.Found, epicprogress.PersonsSteps(check))
	}
	if !strings.Contains(system, `answer "cannot be told" with "for_a_person" true, and say in "says" what would settle it`) {
		t.Errorf("the session is not told to say what would settle a step not taken:\n%s", system)
	}
}

// repositoryWith is a Git repository whose first commit holds a dashboard file
// and the list of what its browser test covers, and whose second commit, the one
// after it, changes the file named: what a whole-epic check reads one landing
// after the test passed. It answers both commits.
func repositoryWith(t *testing.T, changing string) (string, string, string) {
	t.Helper()
	dir := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		command := exec.Command("git", append([]string{"-c", "user.name=test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false"}, args...)...)
		command.Dir = dir
		out, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(name, content string) {
		t.Helper()
		must(t, os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755))
		must(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644))
	}
	git("init", "-q")
	write("scripts/dashboard-browser.paths", "# what the browser tests cover\n/internal/dashboard/\n/scripts/dashboard-browser.paths\n")
	write("internal/dashboard/page.go", "package dashboard\n")
	write("internal/other/other.go", "package other\n")
	git("add", "-A")
	git("commit", "-q", "-m", "first")
	ran := git("rev-parse", "HEAD")
	write(changing, "package changed\n")
	git("add", "-A")
	git("commit", "-q", "-m", "second")
	return dir, ran, git("rev-parse", "HEAD")
}

// promptForBrowserPass is the prompt a whole-epic check reading read gives, where
// the browser test passed on ran in a member's run, with the commits compared in
// the repository at dir.
func promptForBrowserPass(t *testing.T, dir, ran, read string) string {
	t.Helper()
	root := t.TempDir()
	naming := named(t, root)
	c, requests, _ := withChecks(t, root, nil, passed)
	git := doccoverage.Git{Process: execution.OSProcessRunner{}, Directory: dir}
	c.TestPaths = map[string]string{"dashboard browser": "scripts/dashboard-browser.paths"}
	c.Changed, c.Show = git.ChangedBetween, git.Show
	test := browser("harness", runstate.EnvironmentPassed, namedAt.Add(time.Hour))
	test.Commit = ran
	given := givenAt(t, root)
	given.Commits = []string{read}
	given.Environments = EnvironmentsPassed(member, []runstate.State{{RunID: "run-08b34d05", EnvironmentTests: []runstate.EnvironmentCheck{test}}})
	_, _, err := c.Check(context.Background(), naming, "check-1", given)
	must(t, err)
	return (*requests)[0].Prompt
}

// A browser test that passed one commit before the commit the check reads stands
// for it where nothing the test covers changed between the two, so the session is
// told to count it passed there rather than ask for it again on the newer landing.
func TestABrowserPassOneCommitEarlierStandsWhereNothingItCoversChanged(t *testing.T) {
	t.Parallel()
	dir, ran, read := repositoryWith(t, "internal/other/other.go")
	prompt := promptForBrowserPass(t, dir, ran, read)
	want := `the test of the environment "dashboard browser", for criteria 1, 2, passed at commit ` + ran + " where the declared checks run in 2s" +
		"; this environment needs something installed for the whole machine, which a person installs by following \"run make dashboard-browser-install once\"" +
		"; nothing scripts/dashboard-browser.paths lists as covered by this test differs between commit " + ran + " and commit " + read + ", the commit you read, so this pass stands for commit " + read + " as if it had run there\n"
	if !strings.Contains(prompt, want) {
		t.Errorf("the prompt does not say the pass stands:\nwant %q\n%s", want, prompt)
	}
	if !strings.Contains(system, "count the test as passed on the commit you read, and do not ask for it to be run again on that commit or a later one") {
		t.Errorf("the session is not told to count a pass that stands:\n%s", system)
	}
}

// A browser test that passed one commit before the commit the check reads does
// not stand for it where a file the test covers changed between the two, or the
// list of what it covers did, and the session is told which file.
func TestABrowserPassOneCommitEarlierDoesNotStandWhereWhatItCoversChanged(t *testing.T) {
	t.Parallel()
	for name, changing := range map[string]string{
		"a covered file": "internal/dashboard/page.go",
		"the list":       "scripts/dashboard-browser.paths",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir, ran, read := repositoryWith(t, changing)
			prompt := promptForBrowserPass(t, dir, ran, read)
			want := "differs between commit " + ran + " and commit " + read + ", the commit you read, so this pass does not stand for commit " + read + "\n"
			if !strings.Contains(prompt, changing) || !strings.Contains(prompt, want) {
				t.Errorf("the prompt does not say %s changed so the pass does not stand:\nwant %q\n%s", changing, want, prompt)
			}
			if strings.Contains(prompt, "so this pass stands for") {
				t.Errorf("the prompt says the pass stands:\n%s", prompt)
			}
		})
	}
}

// A pass stands only for its own commit where nothing says what the test covers,
// and where the commits cannot be compared the session is told it cannot be told;
// a pass on the commit read is said to be on it.
func TestABrowserPassStandsOnlyWhereItCanBeShown(t *testing.T) {
	t.Parallel()
	test := browser("harness", runstate.EnvironmentPassed, namedAt)
	test.Commit = "aaaaaaa"
	unlisted := Checker{}
	if got, counts := unlisted.stands(context.Background(), test, "bbbbbbb"); counts || !strings.Contains(got, "so this pass stands only for commit aaaaaaa and not for commit bbbbbbb") {
		t.Errorf("with nothing saying what the test covers: %q", got)
	}
	broken := Checker{TestPaths: map[string]string{"dashboard browser": "scripts/dashboard-browser.paths"},
		Changed: func(context.Context, string, string) ([]string, error) { return nil, errors.New("bad object aaaaaaa") },
		Show:    func(context.Context, string, string) ([]byte, error) { return nil, nil }}
	if got, counts := broken.stands(context.Background(), test, "bbbbbbb"); counts || got != "whether this pass stands for commit bbbbbbb, the commit you read, cannot be told: bad object aaaaaaa" {
		t.Errorf("with the commits not comparable: %q", got)
	}
	if got, counts := broken.stands(context.Background(), test, "aaaaaaa"); !counts || got != "commit aaaaaaa is the commit you read" {
		t.Errorf("on the commit read: %q", got)
	}
}

// A pass recorded in a run of an item the operator took out of the epic, or of a
// child it holds, is given beside a member's and says which item was taken out,
// and the session is told it counts the same: taking the item out does not undo
// a step taken on the machine.
func TestAPassFromAnItemTakenOutOfTheEpicStillShowsAPersonsStepTaken(t *testing.T) {
	t.Parallel()
	at := namedAt.Add(time.Hour)
	removed := EnvironmentsPassed("yoyodyne-ep.5", []runstate.State{{RunID: "run-9659dc82", EnvironmentTests: []runstate.EnvironmentCheck{browser("harness", runstate.EnvironmentPassed, at)}}})
	child := EnvironmentsPassed("yoyodyne-ep.6.1", []runstate.State{{RunID: "run-child", Environments: []runstate.EnvironmentCheck{browser("harness", runstate.EnvironmentPassed, at)}}})
	for i := range removed {
		removed[i].TakenOut = "yoyodyne-ep.5"
	}
	for i := range child {
		child[i].TakenOut = "yoyodyne-ep.6"
	}
	root := t.TempDir()
	naming := named(t, root)
	c, requests, _ := withChecks(t, root, nil, passed)
	given := givenAt(t, root)
	given.Environments = slices.Concat(removed, child)
	_, _, err := c.Check(context.Background(), naming, "check-1", given)
	must(t, err)
	prompt := (*requests)[0].Prompt
	for _, want := range []string{
		"in a run of a member, of an item taken out of the epic, or of a child either holds.",
		"- run run-9659dc82 of yoyodyne-ep.5, an item taken out of the epic, at " + runstate.LocalStamp(at) + `: the test of the environment "dashboard browser"`,
		"- run run-child of yoyodyne-ep.6.1, part of yoyodyne-ep.6, an item taken out of the epic, at " + runstate.LocalStamp(at) + `: the check of the environment "dashboard browser"`,
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the prompt does not give %q:\n%s", want, prompt)
		}
	}
	if !strings.Contains(system, "A pass in a run of an item taken out of the epic counts the same") {
		t.Errorf("the session is not told a taken-out item's pass counts:\n%s", system)
	}
}

// Results taken from the scheduled check carry the file that check kept, which
// the owed correction then names, or say that none was kept or can be read.
func TestAScheduledChecksKeptOutputIsCarriedToTheOwedCorrection(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "kept.txt")
	must(t, os.WriteFile(file, []byte("the failure"), 0o600))
	for _, test := range []struct {
		name, output, says string
		outputs            []string
	}{
		{"kept", file, "each failing test's output is kept in " + file, []string{file}},
		{"none kept", "", "its failing tests' output was not kept: the scheduled check kept none", nil},
		{"removed since", file + ".gone", "the file the scheduled check kept it in can no longer be read", nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			naming := named(t, root)
			c, requests, order := withChecks(t, root, []runstate.MainCheckRun{{Commit: commit, Checks: failed, OutputFile: test.output}})
			judge := c.Judge
			c.Judge = func(ctx context.Context, request Request) (string, error) {
				_, _ = judge(ctx, request)
				return answering(met, notMet), nil
			}
			_, _, err := c.Check(context.Background(), naming, "check-1", givenAt(t, root))
			must(t, err)
			if got := strings.Join(*order, ","); got != "judge" {
				t.Fatalf("it did %q, want the scheduled results used", got)
			}
			if !strings.Contains((*requests)[0].Prompt, "- make test: failed; failing: TestA; ") || !strings.Contains((*requests)[0].Prompt, test.says) {
				t.Errorf("the prompt does not say %q:\n%s", test.says, (*requests)[0].Prompt)
			}
			if owed := entryOf(t, root, naming).Checks[0].Owed; owed == nil || !slices.Equal(owed.Outputs, test.outputs) {
				t.Errorf("owed %+v, want it naming %v", owed, test.outputs)
			}
		})
	}
	if failed[0].OutputFile != "" {
		t.Fatal("the scheduled run's own record was changed")
	}
}
