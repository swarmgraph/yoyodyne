package claudecode

import (
	"context"
	"encoding/json"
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

// toldRunner hands a session's lines to the adapter as the process runner does.
type toldRunner struct {
	command execution.Command
	lines   []string
}

func (r *toldRunner) Run(_ context.Context, command execution.Command, observer execution.OutputObserver) (execution.ProcessResult, error) {
	r.command = command
	for _, line := range r.lines {
		observer(execution.Output{Stream: execution.StreamStdout, Text: line})
	}
	return execution.ProcessResult{Status: execution.ProcessSucceeded}, nil
}

func sentLine(id, tool string) string {
	return `{"type":"assistant","message":{"id":"m-` + id + `","content":[{"type":"tool_use","id":"` + id + `","name":"` + tool + `","input":{"command":"ls"}}]}}`
}

// refusedLine is a refused command's result as Claude Code 2.1 writes it: the
// hook's reason after its own opening words, marked as an error.
func refusedLine(id string, stop execution.ProcessStop) string {
	content, _ := json.Marshal("PreToolUse:Bash hook error: " + stop.Refusal())
	return `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"` + id + `","is_error":true,"content":` + string(content) + `}]}}`
}

func TestARefusedCommandTellsTheHarnessTheDeveloperWasTold(t *testing.T) {
	t.Parallel()

	first := execution.ProcessStop{Number: 1, Whose: "developer", Command: "make test", Held: 1412, Limit: 1333}
	second := first
	second.Number = 2
	type call struct {
		number int
		again  bool
	}
	printed, _ := json.Marshal(first.Refusal())
	for name, test := range map[string]struct {
		lines []string
		want  []call
	}{
		"one refused":                   {[]string{sentLine("a", "Bash"), refusedLine("a", first)}, []call{{1, false}}},
		"two sent together":             {[]string{sentLine("a", "Bash"), sentLine("b", "Bash"), refusedLine("a", first), refusedLine("b", first)}, []call{{1, false}}},
		"another sent after the answer": {[]string{sentLine("a", "Bash"), refusedLine("a", first), sentLine("b", "Bash"), refusedLine("b", first)}, []call{{1, false}, {1, true}}},
		"a later stop":                  {[]string{sentLine("a", "Bash"), refusedLine("a", first), sentLine("b", "Bash"), refusedLine("b", second)}, []call{{1, false}, {2, false}}},
		"another tool's result":         {[]string{sentLine("a", "Read"), refusedLine("a", first)}, nil},
		"a command that ran and printed the words": {[]string{sentLine("a", "Bash"),
			`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"a","is_error":false,"content":` + string(printed) + `}]}}`}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var calls []call
			runner := &toldRunner{lines: append(append([]string{toolStreamInit}, test.lines...), toolStreamResult)}
			if _, err := (Backend{StateRoot: testState, Runner: runner, Clock: fixedClock{}}).Run(context.Background(), backendapi.RunRequest{
				RunID: testRunID, Role: domain.RoleDeveloper, WorkingDirectory: t.TempDir(), ScratchDirectory: testScratch, Prompt: "work",
				Watch: &execution.ProcessWatch{Record: "/state of/run.json", Told: func(number int, again bool) *execution.ProcessStop {
					calls = append(calls, call{number, again})
					return nil
				}},
			}); err != nil {
				t.Fatalf("Run() error = %v", err)
			}
			if !slices.Equal(calls, test.want) {
				t.Fatalf("told = %v, want %v", calls, test.want)
			}
			settings, _ := optionValue(runner.command.Args, "--settings")
			if !strings.Contains(settings, execution.RunRecordVariable+"='/state of/run.json' ") {
				t.Fatalf("the check before a command is not given the run's record: %s", settings)
			}
		})
	}
}
