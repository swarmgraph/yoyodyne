package checks

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// readings answers each reading of the machine with the next one given, and
// with an empty reading past them.
type readings struct {
	given []execution.MachineReading
	asked []execution.CheckProcesses
}

func (r *readings) Read(of execution.CheckProcesses) execution.MachineReading {
	r.asked = append(r.asked, of)
	if len(r.given) < len(r.asked) {
		return execution.MachineReading{}
	}
	return r.given[len(r.asked)-1]
}

const (
	goCannotStart    = "    git_test.go:12: fork/exec /usr/bin/git: resource temporarily unavailable"
	shellCannotStart = "/bin/sh: fork: Resource temporarily unavailable"
)

var (
	outOfProcesses = execution.MachineReading{Processes: 3900, ProcessLimit: 4000, Held: 12}
	withRoom       = execution.MachineReading{Processes: 400, ProcessLimit: 4000, Held: 12}
	filledByCheck  = execution.MachineReading{Processes: 3900, ProcessLimit: 4000, Held: 3000}
)

// runSaying runs a check that names a failing test, prints line, and fails.
func runSaying(t *testing.T, line string, machine MachineReader) Result {
	t.Helper()
	results, _, err := (Runner{Process: execution.OSProcessRunner{}, Machine: machine}).Run(context.Background(),
		Request{TellMachineFailures: true, RunID: "run-0123456789abcdef0123456789abcdef", Directory: t.TempDir(), Commands: []string{
			fmt.Sprintf("echo '--- FAIL: TestGit (0.00s)'; echo '%s'; exit 1", line), "true",
		}}, nil)
	if err != nil || len(results) != 1 || results[0].Passed {
		t.Fatalf("Run() = %#v, %v; want the list stopped at the failed check", results, err)
	}
	return results[0]
}

func TestAFailureTheMachineCausedIsToldFromTheChanges(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name    string
		line    string
		given   []execution.MachineReading
		machine bool
	}{
		{"Go's words on a machine out of processes", goCannotStart, []execution.MachineReading{outOfProcesses, outOfProcesses}, true},
		{"a shell's words on a machine out of processes", shellCannotStart, []execution.MachineReading{outOfProcesses, outOfProcesses}, true},
		{"a shortage gone by the time the check ended", goCannotStart, []execution.MachineReading{outOfProcesses, withRoom}, true},
		{"a shortage seen only once the check ended", goCannotStart, []execution.MachineReading{withRoom, outOfProcesses}, true},
		{"short of memory", "fork/exec /usr/bin/git: cannot allocate memory", []execution.MachineReading{{MemoryShort: true}, {}}, true},
		{"the words on a machine with room", goCannotStart, []execution.MachineReading{withRoom, withRoom}, false},
		{"the words where the machine could not be read", shellCannotStart, nil, false},
		{"other words on a machine out of processes", "read: resource temporarily unavailable", []execution.MachineReading{outOfProcesses, outOfProcesses}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			result := runSaying(t, test.line, &readings{given: test.given})
			if (result.MachineShort != nil) != test.machine || result.FilledMachine != "" || result.CouldNotRun != "" {
				t.Fatalf("result = %#v, want the machine's failure %t", result, test.machine)
			}
			if names := FailingNames(result); len(names) != 1 || names[0] != "TestGit" {
				t.Fatalf("failing names = %v, want the named test kept", names)
			}
		})
	}
}

func TestACheckThatFilledTheMachineIsTheChangesFailureWithTheNumberItHeld(t *testing.T) {
	t.Parallel()

	machine := &readings{given: []execution.MachineReading{filledByCheck, withRoom}}
	result := runSaying(t, shellCannotStart, machine)
	if result.MachineShort != nil || result.Process.Status != execution.ProcessFailed {
		t.Fatalf("result = %#v, want an ordinary failure", result)
	}
	if !strings.Contains(result.FailureOutput, "it held 3000 of the 3900 processes") || !strings.Contains(result.FailureOutput, "allows one user 4000") {
		t.Fatalf("failure output = %q, want the number held and the machine's limit", result.FailureOutput)
	}
	if of := machine.asked[0]; of.ProcessGroup <= 0 || of.RunID == "" {
		t.Fatalf("the machine was read for %#v, want the check's own group and run", of)
	}
}

type refusingProcess struct{}

func (refusingProcess) Run(context.Context, execution.Command, execution.OutputObserver) (execution.ProcessResult, error) {
	return execution.ProcessResult{ExitCode: -1}, fmt.Errorf("%w: start %q: fork/exec /bin/sh: resource temporarily unavailable", execution.ErrProcessNotStarted, "/bin/sh")
}

func TestACheckWhoseOwnShellCouldNotBeStartedIsTheMachinesFailure(t *testing.T) {
	t.Parallel()

	request := Request{TellMachineFailures: true, RunID: "run-0123456789abcdef0123456789abcdef", Directory: t.TempDir(), Commands: []string{"true"}}
	results, _, err := (Runner{Process: refusingProcess{}, Machine: &readings{given: []execution.MachineReading{outOfProcesses}}}).Run(context.Background(), request, nil)
	if err != nil || len(results) != 1 || results[0].MachineShort == nil {
		t.Fatalf("Run() = %#v, %v; want the machine's failure", results, err)
	}
	if _, _, err := (Runner{Process: refusingProcess{}, Machine: &readings{}}).Run(context.Background(), request, nil); err == nil {
		t.Fatal("Run() on a machine with room returned no error, want the refusal to start reported as before")
	}
}

// A caller that does not wait for the machine is told of neither sign: a check
// is judged on its exit and output alone, one whose shell never started is an
// error with no result, and the machine is not read.
func TestACallerThatDoesNotAskHasItsChecksJudgedWithoutTheMachine(t *testing.T) {
	t.Parallel()

	machine := &readings{given: []execution.MachineReading{outOfProcesses, outOfProcesses}}
	request := Request{RunID: "run-0123456789abcdef0123456789abcdef", Directory: t.TempDir(), Commands: []string{"echo '" + shellCannotStart + "'; exit 1"}}
	results, _, err := (Runner{Process: refusingProcess{}, Machine: machine}).Run(context.Background(), request, nil)
	if !errors.Is(err, execution.ErrProcessNotStarted) || len(results) != 0 {
		t.Fatalf("Run() = %#v, %v; want the refusal to start as an error and no result", results, err)
	}
	results, _, err = (Runner{Process: execution.OSProcessRunner{}, Machine: machine}).Run(context.Background(), request, nil)
	if err != nil || len(results) != 1 || results[0].Passed || results[0].MachineShort != nil || len(machine.asked) != 0 {
		t.Fatalf("Run() = %#v, %v with %d readings; want an ordinary failure and none", results, err, len(machine.asked))
	}
}

// stoppedProcess is a check the harness stopped for the processes its run held.
type stoppedProcess struct{}

func (stoppedProcess) Run(_ context.Context, command execution.Command, observer execution.OutputObserver) (execution.ProcessResult, error) {
	observer(execution.Output{Stream: execution.StreamStderr, Text: shellCannotStart})
	stop := execution.ProcessStop{Whose: command.Watch.Whose, Command: command.Watch.Text, Held: 1400, RunHeld: 1400, Limit: 1333, Ended: execution.EndedWithIt}
	command.Watch.Stopped(stop)
	return execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: -1, Stops: []execution.ProcessStop{stop}, EndedForProcesses: true}, nil
}

// The harness knows why a check it stopped has failed, so neither the words in
// its output, nor the machine read as short, nor the small share of the
// processes it held makes that the machine's failure.
func TestACheckTheHarnessStoppedIsTheChangesFailure(t *testing.T) {
	t.Parallel()

	var told []execution.ProcessStop
	var logged []string
	request := Request{
		TellMachineFailures: true, RunID: "run-0123456789abcdef0123456789abcdef", Directory: t.TempDir(), Commands: []string{"make test"},
		Watch: &execution.ProcessWatch{Limit: 1333, Stopped: func(stop execution.ProcessStop) { told = append(told, stop) }},
	}
	machine := &readings{given: []execution.MachineReading{outOfProcesses, outOfProcesses}}
	results, _, err := (Runner{Process: stoppedProcess{}, Machine: machine}).Run(context.Background(), request, func(event execution.Event) error {
		logged = append(logged, string(event.Payload))
		return nil
	})
	if err != nil || len(results) != 1 {
		t.Fatalf("Run() = %#v, %v", results, err)
	}
	const words = "The harness stopped this check, because it held 1,400 processes and one run may hold 1,333. The check was: make test."
	result := results[0]
	if result.Passed || result.MachineShort != nil || result.CouldNotRun != "" || !strings.Contains(result.FilledMachine, words) || !strings.Contains(result.FailureOutput, words) {
		t.Fatalf("result = %#v, want the change's failure with the words", result)
	}
	if len(told) != 1 || !strings.Contains(strings.Join(logged, "\n"), words) {
		t.Fatalf("told %d times and logged %q, want the stop told once and in the run's log", len(told), logged)
	}
}
