package claudecode

import (
	"context"
	"slices"
	"strings"
	"testing"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/backend/claudecode/claudecodetest"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// endingRunner is a session the harness ends for the processes its run held,
// after a line on standard error that names a lost login.
type endingRunner struct{ command execution.Command }

func (r *endingRunner) Run(_ context.Context, command execution.Command, observer execution.OutputObserver) (execution.ProcessResult, error) {
	if claudecodetest.IsReadingGuardCheck(command) {
		return claudecodetest.AnswerReadingGuardCheck(command, false), nil
	}
	r.command = command
	observer(execution.Output{Stream: execution.StreamStdout, Text: `{"type":"system","subtype":"init","session_id":"session-1"}`})
	observer(execution.Output{Stream: execution.StreamStderr, Text: "Not logged in · Please run /login"})
	stop := execution.ProcessStop{Whose: command.Watch.Whose, Command: "make test", Held: 1412, RunHeld: 1412, Limit: 1333, Ended: execution.EndedThirdTime}
	command.Watch.Stopped(stop)
	return execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: -1, Stops: []execution.ProcessStop{stop}, EndedForProcesses: true}, nil
}

// A Claude Code session goes on after a stop, a developer's and a reviewer's
// alike. One ended for its processes is no lost login and no lost connection.
func TestASessionIsWatchedAndOneEndedForItsProcessesSaysSo(t *testing.T) {
	t.Parallel()

	worktree := t.TempDir()
	for _, role := range []domain.AgentRole{domain.RoleDeveloper, domain.RoleReviewer} {
		runner := &endingRunner{}
		told := 0
		var logged strings.Builder
		request := backendapi.RunRequest{RunID: testRunID, Role: role, WorkingDirectory: worktree, Prompt: "work",
			Watch:     &execution.ProcessWatch{Limit: 900, Stopped: func(execution.ProcessStop) { told++ }},
			EventSink: func(event execution.Event) error { logged.Write(event.Payload); return nil },
		}
		if role == domain.RoleDeveloper {
			request.ScratchDirectory = testScratch
		}
		result, err := (Backend{StateRoot: testState, Runner: runner, Clock: fixedClock{}}).Run(context.Background(), request)
		if err != nil {
			t.Fatalf("%s: Run() error = %v", role, err)
		}
		watch := runner.command.Watch
		if watch.RunID != testRunID || watch.Limit != 900 || watch.Whose != string(role) || watch.EndOnStop || watch.Check {
			t.Fatalf("%s: watched as %+v", role, watch)
		}
		for _, program := range []string{"claude"} {
			if !slices.Contains(watch.OwnPrograms, program) {
				t.Errorf("%s: own programs = %v, want %s among them", role, watch.OwnPrograms, program)
			}
		}
		const words = "it held 1,412 processes and one run may hold 1,333"
		if told != 1 || !strings.Contains(logged.String(), words) {
			t.Fatalf("%s: told %d times, logged %s", role, told, logged.String())
		}
		if !result.IsError || !strings.Contains(result.DescribeFailure(), words) || result.TransientFailure != nil || result.ProviderOutage != nil {
			t.Fatalf("%s: result = %+v, want a failure that says why and nothing of the provider", role, result)
		}
	}
}
