package maincheck

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// A check that failed naming no failing test says what stopped it, and never
// only that it ended with exit code -1; one that exited by itself keeps its
// exit code.
func TestACheckThatNamedNoFailingTestSaysWhatStoppedIt(t *testing.T) {
	t.Parallel()
	started := time.Date(2026, 12, 6, 15, 45, 0, 0, time.UTC)
	process := func(status execution.ProcessStatus, exit int, ran time.Duration) execution.ProcessResult {
		return execution.ProcessResult{Status: status, ExitCode: exit, StartedAt: started, FinishedAt: started.Add(ran)}
	}
	for name, test := range map[string]struct {
		result checks.Result
		says   string
	}{
		"stopped by whatever started it": {
			checks.Result{Process: process(execution.ProcessCancelled, -1, 3*time.Minute), StoppedByCaller: true},
			"it was stopped after 3m0s because the work that started the checks was stopped, as the harness stops its work when it stops or restarts",
		},
		"its own time limit": {
			checks.Result{Process: process(execution.ProcessTimedOut, -1, 2*time.Hour), Timeout: 2 * time.Hour},
			"it was stopped after 2h0m0s because it reached its time limit of 2h0m0s",
		},
		"the stage's time limit": {
			checks.Result{Process: process(execution.ProcessTimedOut, -1, time.Minute), StoppedByStage: true, StageTimeout: 30 * time.Minute, StageElapsed: 30 * time.Minute},
			"because the checks together reached their time limit of 30m0s",
		},
		"the deadline of what started it": {
			checks.Result{Process: process(execution.ProcessTimedOut, -1, 10*time.Minute), StoppedByCaller: true, LimitOf: checks.LimitOfRun, Limit: 10 * time.Minute},
			"because the work that started the checks reached its deadline, which left it 10m0s",
		},
		"silent too long": {
			checks.Result{Process: process(execution.ProcessStalled, -1, 20*time.Minute)},
			"because it printed nothing for longer than a check may stay silent",
		},
		"cancelled by nothing recorded": {
			checks.Result{Process: process(execution.ProcessCancelled, -1, 5*time.Second)},
			"it was cancelled after 5s, though neither a time limit nor the work that started the checks stopped it",
		},
		"exited by itself": {
			checks.Result{Process: process(execution.ProcessFailed, 2, time.Minute)},
			"it ended failed with exit code 2 and named no failing test",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			test.result.Command = "make test"
			check := ending(test.result)
			if check.Outcome != runstate.MainCheckFailed || !strings.Contains(check.Detail, test.says) || !strings.HasSuffix(check.Detail, "named no failing test") {
				t.Fatalf("it says %q (%s), want %q", check.Detail, check.Outcome, test.says)
			}
			if test.result.Process.ExitCode == -1 && strings.Contains(check.Detail, "exit code") {
				t.Fatalf("a stopped check is described by its exit code: %q", check.Detail)
			}
		})
	}
}
