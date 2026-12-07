package epiccheck

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The tests here are of the ruling "An environment's test, such as the browser
// test" in docs/designs/epic-mode-second-part.md: where a member's run passed an
// environment's test and no such pass stands for the commit the check reads, the
// harness runs that test on that commit itself before the session.

// memberBrowserPass is a member's run whose browser test passed on ran.
func memberBrowserPass(ran string) []Environment {
	test := browser("harness", runstate.EnvironmentPassed, namedAt.Add(time.Hour))
	test.Commit = ran
	return EnvironmentsPassed(member, []runstate.State{{RunID: "run-08b34d05", EnvironmentTests: []runstate.EnvironmentCheck{test}}})
}

// testedWith is a checker whose environment tests end as endings give in turn,
// each call written into order as "test <commit> <name>".
func testedWith(t *testing.T, root string, endings ...runstate.MainCheckResult) (*checker, *[]Request, *[]string) {
	t.Helper()
	c, requests, order := withChecks(t, root, nil, passed)
	c.TestEnvironment = func(_ context.Context, commit, name string) (runstate.MainCheckResult, string, error) {
		*order = append(*order, "test "+commit+" "+name)
		if len(endings) == 0 {
			t.Fatalf("the environment's test ran more often than the test allows")
		}
		ended := endings[0]
		endings = endings[1:]
		return ended, "line one\nline two\n12 passed, 1 failed", nil
	}
	return c, requests, order
}

var (
	browserPassed = runstate.MainCheckResult{Command: "make dashboard-browser", Outcome: runstate.MainCheckPassed}
	browserFailed = runstate.MainCheckResult{Command: "make dashboard-browser", Outcome: runstate.MainCheckFailed,
		Detail: "it was stopped after 15m0s because it reached its time limit of 15m0s, and named no failing test"}
	browserCannot = runstate.MainCheckResult{Command: "make dashboard-browser", Outcome: runstate.MainCheckCouldNotRun,
		Detail: `install step "dashboard browser packages", which this environment needs, did not pass: it ended killed with exit code -1 and named no failing test`}
)

// Where a member's pass of the test stands for the commit read, it is given as
// now and nothing is run.
func TestAnEnvironmentWhosePassStandsIsNotRunAgain(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	naming := named(t, root)
	c, requests, order := testedWith(t, root)
	given := givenAt(t, root)
	given.Environments = memberBrowserPass(commit)
	_, _, err := c.Check(context.Background(), naming, "check-1", given)
	must(t, err)
	if got := strings.Join(*order, ", "); got != "run "+commit+", judge" {
		t.Fatalf("with a pass that stands the check did %q", got)
	}
	if strings.Contains((*requests)[0].Prompt, "# The environment tests the harness ran for this check") {
		t.Errorf("the session is given a test the harness ran:\n%s", (*requests)[0].Prompt)
	}
	for _, reserved := range entryOf(t, root, naming).Reservations {
		if strings.HasPrefix(reserved.ID, "environment-test:") {
			t.Errorf("a test run was reserved: %+v", reserved)
		}
	}
}

// Where no member's pass stands for the commit read, the test is run once on that
// commit before the session, reserved in the epic's progress and charged to it,
// and its pass is given to the session as a pass on that commit.
func TestAnEnvironmentWhosePassDoesNotStandIsRunOnceOnTheCommitRead(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	naming := named(t, root)
	c, requests, order := testedWith(t, root, browserPassed)
	given := givenAt(t, root)
	given.Environments = memberBrowserPass("aaaaaaa")
	_, _, err := c.Check(context.Background(), naming, "check-1", given)
	must(t, err)
	if got := strings.Join(*order, ", "); got != "run "+commit+", test "+commit+" dashboard browser, judge" {
		t.Fatalf("with a pass that does not stand the check did %q", got)
	}
	prompt := (*requests)[0].Prompt
	want := "# The environment tests the harness ran for this check\n\nNo member's pass of these tests stands for the commit read, so the harness ran each on it, after the install steps it needs.\n\n" +
		"- the test of environment dashboard browser (make dashboard-browser), run by the harness on commit " + commit + " for this check: passed. Count it as passing on commit " + commit + ".\n"
	if !strings.Contains(prompt, want) {
		t.Errorf("the session is not given the pass:\nwant %q\n%s", want, prompt)
	}
	entry := entryOf(t, root, naming)
	id := epicprogress.EnvironmentTestRun("check-1", commit, "dashboard browser")
	reserved, found := entry.Reservation(id)
	if !found || reserved.Result == nil || !strings.Contains(reserved.Result.Says, `"outcome":"passed"`) {
		t.Fatalf("the test's run is not kept on the epic: %+v", entry.Reservations)
	}
	if runs := entry.ChecksRunsReserved(); len(runs) != 2 {
		t.Errorf("the epic is charged %d runs of checks, not the configured checks and the test: %+v", len(runs), runs)
	}
	for _, call := range entry.CallsReserved() {
		if call.ID == id {
			t.Errorf("the test's run is counted as a paid call")
		}
	}
	if !strings.Contains(system, "A pass there is the test passing on the commit you read.") {
		t.Errorf("the session is not told how to read the test the harness ran:\n%s", system)
	}
}

// A failure, including a test its time limit stopped, is given to the session
// plainly as what the epic lacks, and starts nothing more: the test is not run
// again and no repair is asked for.
func TestAFailedEnvironmentTestIsNamedAsWhatTheEpicLacks(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	naming := named(t, root)
	c, requests, order := testedWith(t, root, browserFailed)
	given := givenAt(t, root)
	given.Environments = memberBrowserPass("aaaaaaa")
	_, _, err := c.Check(context.Background(), naming, "check-1", given)
	must(t, err)
	if got := strings.Join(*order, ", "); got != "run "+commit+", test "+commit+" dashboard browser, judge" {
		t.Fatalf("with a failing test the check did %q", got)
	}
	prompt := (*requests)[0].Prompt
	for _, want := range []string{
		"- the test of environment dashboard browser (make dashboard-browser), run by the harness on commit " + commit + " for this check: FAILED; it was stopped after 15m0s because it reached its time limit of 15m0s, and named no failing test.",
		"This is what the epic lacks: the test of environment dashboard browser (make dashboard-browser) does not pass on commit " + commit + ".",
		"  It ended on:\n    line one\n    line two\n    12 passed, 1 failed\n",
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the prompt does not say %q:\n%s", want, prompt)
		}
	}
	if !strings.Contains(system, `A failure there is what the epic lacks: answer "not met" for what that test shows`) {
		t.Errorf("the session is not told a failure is what the epic lacks:\n%s", system)
	}
}

// A test that could not run is run once more; where it then runs, that result is
// given, and where it cannot run again the session is told it could not run and
// why, so what rests on it cannot be told.
func TestAnEnvironmentTestThatCouldNotRunIsRunOnceMore(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		endings []runstate.MainCheckResult
		want    string
	}{
		"then passes": {[]runstate.MainCheckResult{browserCannot, browserPassed}, ": passed. Count it as passing on commit " + commit + "."},
		"twice": {[]runstate.MainCheckResult{browserCannot, browserCannot}, ": could not run, twice: " + browserCannot.Detail +
			". Whatever the description asks that rests on this test cannot be told."},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			naming := named(t, root)
			c, requests, order := testedWith(t, root, tc.endings...)
			given := givenAt(t, root)
			given.Environments = memberBrowserPass("aaaaaaa")
			_, _, err := c.Check(context.Background(), naming, "check-1", given)
			must(t, err)
			if got := strings.Count(strings.Join(*order, ", "), "test "+commit); got != 2 {
				t.Fatalf("the test ran %d times: %v", got, *order)
			}
			if prompt := (*requests)[0].Prompt; !strings.Contains(prompt, tc.want) {
				t.Errorf("the prompt does not say %q:\n%s", tc.want, prompt)
			}
		})
	}
}

// An environment whose test no member's run passed is not run: a check alone, or
// a test passed only in a run of an item the operator took out, asks for none.
func TestAnEnvironmentNoMembersRunPassedIsNotRun(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	naming := named(t, root)
	c, _, order := testedWith(t, root)
	given := givenAt(t, root)
	checked := EnvironmentsPassed(member, []runstate.State{{RunID: "run-check", Environments: []runstate.EnvironmentCheck{browser("harness", runstate.EnvironmentPassed, namedAt)}}})
	out := memberBrowserPass("aaaaaaa")
	out[0].WorkItemID, out[0].TakenOut = removed, removed
	given.Environments = append(checked, out...)
	_, _, err := c.Check(context.Background(), naming, "check-1", given)
	must(t, err)
	if got := strings.Join(*order, ", "); got != "run "+commit+", judge" {
		t.Fatalf("with no member's test passed the check did %q", got)
	}
}

// A test whose run was kept is not run again when the check is made again under
// the same identifier, such as after a restart before its session answered.
func TestARestartAfterTheTestWasKeptDoesNotRunItAgain(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	naming := named(t, root)
	c, _, order := testedWith(t, root, browserPassed)
	judge := c.Judge
	c.Judge = func(context.Context, Request) (string, error) { return "", errors.New("the provider went away") }
	given := givenAt(t, root)
	given.Environments = memberBrowserPass("aaaaaaa")
	if _, _, err := c.Check(context.Background(), naming, "check-1", given); err == nil {
		t.Fatal("the check was kept with no answer")
	}
	c.Judge = judge
	again, _, _ := withChecks(t, root, nil)
	again.TestEnvironment = c.TestEnvironment
	if _, _, err := again.Check(context.Background(), naming, "check-1", given); err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(strings.Join(*order, ", "), "test "+commit); got != 1 {
		t.Fatalf("the test ran %d times across the restart: %v", got, *order)
	}
}

// A test the harness stops part way keeps nothing and asks no session, so the
// check stays under way and runs it again when it is next made.
func TestAnEnvironmentTestStoppedPartWayKeepsNothing(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	naming := named(t, root)
	c, requests, _ := withChecks(t, root, nil, passed)
	ctx, stop := context.WithCancel(context.Background())
	c.TestEnvironment = func(context.Context, string, string) (runstate.MainCheckResult, string, error) {
		stop()
		return runstate.MainCheckResult{}, "", context.Canceled
	}
	given := givenAt(t, root)
	given.Environments = memberBrowserPass("aaaaaaa")
	if _, _, err := c.Check(ctx, naming, "check-1", given); !errors.Is(err, ErrChecksStopped) {
		t.Fatalf("stopped part way the check answered %v", err)
	}
	if len(*requests) != 0 {
		t.Fatal("a session was asked about a test the harness stopped")
	}
	entry := entryOf(t, root, naming)
	reserved, found := entry.Reservation(epicprogress.EnvironmentTestRun("check-1", commit, "dashboard browser"))
	if !found || reserved.Result != nil {
		t.Fatalf("the stopped test kept %+v", reserved)
	}
	if id, underway := entry.CheckUnderway(); !underway || id != "check-1" {
		t.Fatalf("after the stop the check is under way %t as %q", underway, id)
	}
}
