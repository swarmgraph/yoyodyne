package orchestrator

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// A run that waited for the forge's checks ran its short check before the wait
// and comes to review in a later process, which ran no check itself. Its record
// shows the check passed, and the reviewer is given that check with its result,
// how long it took, and where its output is kept, rather than being told no
// check ran.
func TestAReviewAfterTheForgeWaitIsGivenTheChecksTheRecordShowsPassed(t *testing.T) {
	t.Parallel()
	f := newCIFixture(t)
	_, parked := f.park(t)
	short := "echo short >> '" + f.shortLog + "'"
	if parked.ChecksPassed == nil || len(parked.ChecksPassed.Ran) != 1 {
		t.Fatalf("parked evidence = %#v, want the short check kept on it", parked.ChecksPassed)
	}
	if ran := parked.ChecksPassed.Ran[0]; ran.Command != short || ran.Status != execution.ProcessSucceeded || ran.StartedAt.IsZero() || ran.FinishedAt.Before(ran.StartedAt) {
		t.Fatalf("kept check = %#v, want the short check, succeeded, with its times", ran)
	}
	f.forge.setResult(publish.CheckPassed)

	if _, err := f.pipeline(t, true).Run(context.Background(), f.tracker.Item.ID); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if f.reviewed() != 1 {
		t.Fatalf("reviews = %d, want 1", f.reviewed())
	}
	prompts := f.reviewerPrompts()
	record := execution.EventLogOf(parked.RunID)
	for _, want := range []string{
		"These checks ran over the change under review before this review, in an earlier part of this run",
		"- " + short + ": passed=true status=succeeded exit=0 took=",
		"its whole output is in " + record,
	} {
		if !strings.Contains(prompts, want) {
			t.Errorf("the reviewer was not shown %q:\n%s", want, prompts)
		}
	}
	if strings.Contains(prompts, "No checks were configured or run.") {
		t.Errorf("the reviewer was told no check ran although the record shows one passed:\n%s", prompts)
	}
}

// The record's checks reach the reviewer only where this process ran none and
// they are for exactly the attempt and commit under review.
func TestReviewedRecordedChecksAreForTheChangeUnderReviewOnly(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)
	evidence := &runstate.ChecksPassed{
		Content: "content", Attempt: 1, Commit: "abc", Commands: []string{"make test"},
		Ran: []runstate.RecordedCheck{{Command: "make test", Status: execution.ProcessSucceeded, StartedAt: at, FinishedAt: at.Add(time.Minute)}},
		At:  at.Add(time.Minute),
	}
	run := func(mutate func(*activeRun)) *activeRun {
		a := &activeRun{state: runstate.State{RunID: "run-1", RepairAttempts: 1, HarnessCommit: "abc", ChecksPassed: evidence}}
		mutate(a)
		return a
	}
	if got := run(func(*activeRun) {}).reviewedRecordedChecks(); got == nil || len(got.Ran) != 1 {
		t.Fatalf("recorded checks = %#v, want the record's evidence", got)
	}
	for name, mutate := range map[string]func(*activeRun){
		"this process ran the checks": func(a *activeRun) { a.outcome.Checks = []checks.Result{{Command: "make test", Passed: true}} },
		"another attempt":             func(a *activeRun) { a.state.RepairAttempts = 2 },
		"another commit":              func(a *activeRun) { a.state.HarnessCommit = "def" },
		"no evidence":                 func(a *activeRun) { a.state.ChecksPassed = nil },
	} {
		if got := run(mutate).reviewedRecordedChecks(); got != nil {
			t.Errorf("%s: recorded checks = %#v, want none", name, got)
		}
	}
}

// Each check of the stage is kept with how it ended and when, a check that
// said it could not run among them.
func TestRecordChecksKeepsEveryCheckAsItEnded(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 4, 9, 0, 0, 0, time.FixedZone("PST", -8*60*60))
	recorded := recordChecks([]checks.Result{
		{Command: "make test", Passed: true, Process: execution.ProcessResult{Status: execution.ProcessSucceeded, StartedAt: at, FinishedAt: at.Add(90 * time.Second)}},
		{Command: "make browser", CouldNotRun: "no browser", Process: execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 3, StartedAt: at, FinishedAt: at.Add(time.Second)}},
	})
	if len(recorded) != 2 || recorded[0].Command != "make test" || recorded[0].FinishedAt.Sub(recorded[0].StartedAt) != 90*time.Second ||
		recorded[1].ExitCode != 3 || recorded[1].Status != execution.ProcessFailed || recorded[0].StartedAt.Location() != time.UTC {
		t.Fatalf("recorded = %#v, want both checks as they ended, in UTC", recorded)
	}
	if recordChecks(nil) != nil {
		t.Fatal("no checks recorded something")
	}
}
