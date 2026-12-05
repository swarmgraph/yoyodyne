package review

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// Checks this process ran are each shown with their result, how long they
// took, and where their whole output is kept.
func TestRenderChecksSaysHowLongEachCheckTookAndWhereItsOutputIs(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 4, 17, 0, 0, 0, time.UTC)
	rendered := renderChecks([]checks.Result{
		{Command: "make test", Passed: true, Process: execution.ProcessResult{Status: execution.ProcessSucceeded, StartedAt: at, FinishedAt: at.Add(83 * time.Second)}},
		{Command: "make vet", Passed: true, Process: execution.ProcessResult{Status: execution.ProcessSucceeded, StartedAt: at, FinishedAt: at.Add(250 * time.Millisecond)}},
	}, nil, "/state/events/run-1.jsonl", nil)
	for _, want := range []string{
		"- make test: passed=true status=succeeded exit=0 took=1m23s; its whole output is in /state/events/run-1.jsonl",
		"- make vet: passed=true status=succeeded exit=0 took=250ms; its whole output is in /state/events/run-1.jsonl",
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("rendered checks lack %q:\n%s", want, rendered)
		}
	}
}

// Where this process ran no checks, the run's record of those that passed over
// the change is shown instead: every check, its result, how long it took, and
// where its output is, with the closing lines of each stream the record kept
// quoted under it.
func TestRenderChecksShowsTheChecksTheRecordHolds(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 4, 17, 0, 0, 0, time.UTC)
	recorded := &runstate.ChecksPassed{
		Content: "content", Commit: "abc",
		Commands: []string{"make test", "make race"},
		Ran: []runstate.RecordedCheck{
			{Command: "make test", Status: execution.ProcessSucceeded, StartedAt: at, FinishedAt: at.Add(2 * time.Minute),
				Stdout: "dashboard browser tests: 2 tests ran: 2 passed\n  on the long sample: 1 test ran: 1 passed\n", Stderr: "a closing warning"},
			{Command: "make race", Status: execution.ProcessSucceeded, StartedAt: at.Add(2 * time.Minute), FinishedAt: at.Add(7 * time.Minute)},
			{Command: "make dashboard-browser", Status: execution.ProcessFailed, ExitCode: 3, StartedAt: at, FinishedAt: at.Add(time.Second)},
		},
		CouldNotRun: []runstate.CheckCouldNotRun{{Command: "make dashboard-browser", Reason: "no browser is installed"}},
		At:          at.Add(7 * time.Minute),
	}
	rendered := renderChecks(nil, nil, "/state/events/run-1.jsonl", recorded)
	for _, want := range []string{
		"These checks ran over the change under review before this review",
		"by " + runstate.LocalStamp(recorded.At),
		"the closing lines of each stream it printed, at most the last 2048 bytes cut at a line",
		"A check with nothing quoted under it printed nothing, or was recorded before the record kept output.",
		"  stdout (closing lines kept on the run's record, 90 bytes; ",
		"dashboard browser tests: 2 tests ran: 2 passed\n  on the long sample: 1 test ran: 1 passed\n",
		"  stderr (closing lines kept on the run's record, 17 bytes; ",
		"a closing warning\n",
		"- make test: passed=true status=succeeded exit=0 took=2m0s; its whole output is in /state/events/run-1.jsonl",
		"- make race: passed=true status=succeeded exit=0 took=5m0s; its whole output is in /state/events/run-1.jsonl",
		"- make dashboard-browser: passed=false status=failed exit=3 took=1s; its whole output is in /state/events/run-1.jsonl",
		"could not run, so it judged nothing about this change: no browser is installed",
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("rendered checks lack %q:\n%s", want, rendered)
		}
	}
	if strings.Contains(rendered, "What each check printed is not on the record") {
		t.Errorf("the reviewer was told no output is on the record beside the output it holds:\n%s", rendered)
	}
	if strings.Contains(rendered, "No checks were configured or run.") {
		t.Errorf("the reviewer was told no check ran beside the record's checks:\n%s", rendered)
	}

	// Evidence written before each check was kept names only the commands.
	old := &runstate.ChecksPassed{Content: "content", Commands: []string{"make test"}, At: at}
	if rendered := renderChecks(nil, nil, "", old); !strings.Contains(rendered, "- make test: passed=true; how long it took was not recorded; its whole output is in the run's event log") ||
		!strings.Contains(rendered, "What each check printed is not on the record, so none of it is quoted here") {
		t.Errorf("older evidence rendered as:\n%s", rendered)
	}
}

// Where neither this process nor the record shows a check ran, the reviewer is
// told so plainly.
func TestRenderChecksSaysPlainlyWhenNoCheckRan(t *testing.T) {
	t.Parallel()
	for name, recorded := range map[string]*runstate.ChecksPassed{
		"no record":        nil,
		"a record of none": {Content: "content"},
	} {
		if rendered := renderChecks(nil, nil, "", recorded); rendered != "No checks were configured or run.\n" {
			t.Errorf("%s: rendered = %q, want the plain statement that no check ran", name, rendered)
		}
	}
}
