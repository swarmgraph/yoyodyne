package checks

import (
	"errors"
	"fmt"
	"strings"
	"sync/atomic"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// A check that failed because the machine could not start a program, told
// apart from one the change failed by two signs together:
//
//   - its output holds a line saying a program could not be started for want of
//     processes or memory (cannotStartLine); and
//   - the machine itself, read when the first such line arrived or when the
//     check ended, was short of processes or memory (execution.MachineReading).
//
// The words alone decide nothing, because a test may print them on a machine
// with room, and then the check is judged as it always was. With both signs the
// failure is the machine's, whatever tests the output names, unless the check's
// own processes were more than half of the user's: then the change filled the
// machine and the failure is the change's (Result.FilledMachine). A check the
// harness stopped because its run held too many processes is the change's
// failure too, and is never asked about here: neither its output, nor the
// machine's reading, nor its share of the processes changes that. What is done
// about a machine's failure is the caller's
// (internal/orchestrator/machineshort.go), so none of this is asked for a caller
// that does nothing about it (Request.TellMachineFailures).

// watchCheck is the watch one check is started with, from what its request asks
// for: the check named, and each thing the watch says given to say before the
// caller has it. Nil asks for none.
func watchCheck(asked *execution.ProcessWatch, runID, command string, say func(string)) *execution.ProcessWatch {
	if asked == nil {
		return nil
	}
	watch := *asked
	watch.RunID, watch.Whose, watch.Check, watch.Text = runID, execution.StoppedCheck, true, command
	watch.Stopped = func(stop execution.ProcessStop) {
		say(stop.Describe())
		if asked.Stopped != nil {
			asked.Stopped(stop)
		}
	}
	watch.Crowded = func(crowding execution.ProcessCrowding) {
		say(crowding.Describe())
		if asked.Crowded != nil {
			asked.Crowded(crowding)
		}
	}
	return &watch
}

// cannotStartReasons are the operating system's words for having no room for
// another process, in lower case. The list is closed: a line holding neither,
// or not naming fork, is no sign of the machine.
var cannotStartReasons = []string{"resource temporarily unavailable", "cannot allocate memory"}

// cannotStartLine reports a line of output saying a program could not be
// started for want of processes or memory.
func cannotStartLine(line string) bool {
	line = strings.ToLower(line)
	if !strings.Contains(line, "fork") {
		return false
	}
	for _, reason := range cannotStartReasons {
		if strings.Contains(line, reason) {
			return true
		}
	}
	return false
}

// MachineReader reads whether this machine has room to start a program. It is
// satisfied by execution.Machine.
type MachineReader interface {
	Read(of execution.CheckProcesses) execution.MachineReading
}

// MachineShortage is why a failed check is the machine's failure: the line of
// its output that said a program could not be started, and the two readings.
type MachineShortage struct {
	Line string `json:"line"`
	// AtLine is the reading made when the line arrived, and AtEnd the one made
	// once the check had ended.
	AtLine execution.MachineReading `json:"at_line"`
	AtEnd  execution.MachineReading `json:"at_end"`
}

// Says is the shortage in words, as a sentence without its full stop.
func (m MachineShortage) Says() string {
	return fmt.Sprintf("the check's output said %q, when the machine had %s; when the check ended it had %s", m.Line, m.AtLine.Says(), m.AtEnd.Says())
}

// machineWatch makes the first of a check's two readings, once, as its output
// arrives, and judges both once it has ended. A nil watch, which is that of a
// request that did not ask, sees nothing.
type machineWatch struct {
	machine MachineReader
	runID   string
	// group is the check's process group, set as the check starts and read
	// where its output is.
	group  atomic.Int64
	line   string
	atLine execution.MachineReading
}

func (r Runner) watchMachine(runID string) *machineWatch {
	machine := r.Machine
	if machine == nil {
		machine = execution.Machine{}
	}
	return &machineWatch{machine: machine, runID: runID}
}

func (w *machineWatch) read() execution.MachineReading {
	return w.machine.Read(execution.CheckProcesses{RunID: w.runID, ProcessGroup: int(w.group.Load())})
}

// started notes the check's process group.
func (w *machineWatch) started(process execution.StartedProcess) {
	if w != nil {
		w.group.Store(int64(process.ProcessGroup))
	}
}

// add looks for the first line saying a program could not be started.
func (w *machineWatch) add(text string) {
	if w == nil || w.line != "" {
		return
	}
	for _, line := range strings.Split(text, "\n") {
		if cannotStartLine(line) {
			line = strings.TrimSpace(line)
			if len(line) > maxCouldNotRunReason {
				line = strings.ToValidUTF8(line[:maxCouldNotRunReason], "") + "…"
			}
			w.line, w.atLine = line, w.read()
			return
		}
	}
}

// notStarted reports a check whose own process the machine had no room to
// start, which prints nothing: the refusal to start it is the line.
func (w *machineWatch) notStarted(err error) bool {
	if w == nil || !errors.Is(err, execution.ErrProcessNotStarted) {
		return false
	}
	w.add(err.Error())
	return w.line != "" && w.atLine.Short()
}

// judge is what the two signs say of a check that failed: the machine's
// shortage, or, where the check's own processes filled the machine, that in
// words for whoever is handed the failure. Both are empty for every other
// failure.
func (w *machineWatch) judge() (*MachineShortage, string) {
	if w == nil || w.line == "" {
		return nil, ""
	}
	atEnd := w.read()
	for _, reading := range []execution.MachineReading{w.atLine, atEnd} {
		if reading.FilledByCheck() {
			return nil, fmt.Sprintf("This check filled the machine itself: it held %d of the %d processes this user was running, and the machine allows one user %d. Programs then could not be started: %s",
				reading.Held, reading.Processes, reading.ProcessLimit, w.line)
		}
	}
	if !w.atLine.Short() && !atEnd.Short() {
		return nil, ""
	}
	return &MachineShortage{Line: w.line, AtLine: w.atLine, AtEnd: atEnd}, ""
}
