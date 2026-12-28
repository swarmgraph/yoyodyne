package maincheck

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// InstallStep is one of the project's install steps an environment needs, as
// TestOn runs it: its name, its command and its own time limit.
type InstallStep struct {
	Name      string
	Command   string
	TimeLimit time.Duration
}

// EnvironmentTest is one environment's test as TestOn runs it: the install
// steps it needs, in the order the project declares them, the package cache
// folder they are told, and the test's command and time limit.
type EnvironmentTest struct {
	Installs  []InstallStep
	Cache     string
	Command   string
	TimeLimit time.Duration
}

// TestOn runs one environment's test on commit the way a developer run runs it,
// in a worktree of the commit's own named name inside WorkRoot, removed
// afterwards however it ended: each install step the environment needs first,
// then the test, each through the shared checks runner, so each is held to its
// own time limit and to the machine's limit on how many of the same heavy
// command run at once. It answers how the test ended and the end of what it
// printed, masked, and a test that failed names the file its failing tests'
// output is kept in under OutputRoot. A worktree that cannot be made, or an install step that does
// not pass, is a test that could not run, saying why. Only the caller's stop is
// an error.
func (c *Check) TestOn(ctx context.Context, commit, name string, test EnvironmentTest) (runstate.MainCheckResult, string, error) {
	couldNotRun := func(why string) (runstate.MainCheckResult, string, error) {
		return runstate.MainCheckResult{Command: test.Command, Outcome: runstate.MainCheckCouldNotRun, Detail: runstate.BoundMainCheckText(why)}, "", nil
	}
	if strings.TrimSpace(test.Command) == "" {
		return couldNotRun("the project declares no test for this environment")
	}
	if err := os.MkdirAll(c.WorkRoot, 0o700); err != nil {
		return couldNotRun(fmt.Sprintf("its checkout could not be made: create %s: %v", c.WorkRoot, err))
	}
	path := filepath.Join(c.WorkRoot, name)
	if err := c.clearLeftover(ctx, path); err != nil {
		return couldNotRun("its checkout could not be made: " + err.Error())
	}
	if _, err := c.git(ctx, checkoutTimeout, "worktree", "add", "--detach", path, commit); err != nil {
		if ctx.Err() != nil {
			return runstate.MainCheckResult{}, "", context.Cause(ctx)
		}
		return couldNotRun(fmt.Sprintf("its checkout could not be made: check out %s: %v", short(commit), err))
	}
	defer func() {
		cleanup := context.WithoutCancel(ctx)
		_, _ = c.git(cleanup, gitTimeout, "worktree", "remove", "--force", path)
	}()
	var output []string
	sink := func(event execution.Event) error {
		if event.Type != execution.EventProcessOutput {
			return nil
		}
		var payload struct {
			Text string `json:"text"`
		}
		if json.Unmarshal(event.Payload, &payload) == nil {
			output = append(output, payload.Text)
			if len(output) > 2*runstate.InstallOutputLines {
				output = append(output[:0], output[len(output)-runstate.InstallOutputLines:]...)
			}
		}
		return nil
	}
	said := func() string { return c.redactor().Redact(runstate.InstallOutputTail(output)) }
	runID := "epic-environment-test-" + short(commit)
	permit := checks.PermitRequest{Commit: commit}
	for _, step := range test.Installs {
		output = output[:0]
		result, _, err := checks.RunInstallWith(ctx, c.Checks, checks.InstallRequest{
			RunID: runID, Directory: path, Command: step.Command, TimeLimit: step.TimeLimit, Cache: test.Cache, Permit: permit,
		}, sink)
		if ctx.Err() != nil {
			return runstate.MainCheckResult{}, "", context.Cause(ctx)
		}
		if err != nil || !result.Passed {
			why := fmt.Sprintf("install step %q, which this environment needs, did not pass", step.Name)
			switch {
			case err != nil:
				why += ": " + err.Error()
			default:
				why += ": " + endingSays(result)
			}
			check, _, _ := couldNotRun(why)
			return check, said(), nil
		}
	}
	output = output[:0]
	startedAt := c.now()
	captured := newOutputCaptures(c.redactor(), MaxOutputPerCheck)
	result, _, err := checks.RunEnvironmentCheckWith(ctx, c.Checks, checks.EnvironmentRequest{
		RunID: runID, Directory: path, Command: test.Command, TimeLimit: test.TimeLimit, Permit: permit,
	}, func(event execution.Event) error { return errors.Join(sink(event), captured.sink(event)) })
	if ctx.Err() != nil {
		return runstate.MainCheckResult{}, "", context.Cause(ctx)
	}
	if err != nil && result.Command == "" {
		check, _, _ := couldNotRun("the test could not be run: " + err.Error())
		return check, said(), nil
	}
	if result.Command == "" {
		result.Command = test.Command
	}
	ended := []runstate.MainCheckResult{ending(result)}
	if ended[0].Outcome == runstate.MainCheckFailed {
		c.keepFor(ctx, commit, startedAt, ended, &failingOutput{checks: []*checkOutput{{command: result.Command, first: captured.result(result)}}})
	}
	return ended[0], said(), nil
}

// endingSays is how a command that did not pass ended, in words: why it could
// not run, or what ending gives a failure that names no failing test.
func endingSays(result checks.Result) string {
	if result.CouldNotRun != "" {
		return result.CouldNotRun
	}
	if result.NotLaunched {
		return "it was stopped before it started"
	}
	return endedNamingNoTest(result)
}
