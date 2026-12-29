package execution

import (
	"context"
	"errors"
	"runtime"
	"testing"
)

type listedProcesses struct {
	processTable
	entries []processEntry
	err     error
}

func (l listedProcesses) list() ([]processEntry, error) { return l.entries, l.err }

func TestTheMachineIsShortAtFourFifthsOfTheUsersProcessLimit(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		reading       MachineReading
		short, filled bool
	}{
		{MachineReading{Processes: 79, ProcessLimit: 100, Held: 79}, false, false},
		{MachineReading{Processes: 80, ProcessLimit: 100, Held: 40}, true, false},
		{MachineReading{Processes: 80, ProcessLimit: 100, Held: 41}, true, true},
		{MachineReading{Processes: 5000}, false, false},
		{MachineReading{Processes: 10, ProcessLimit: 100, Held: 9, MemoryShort: true}, true, false},
	} {
		if test.reading.Short() != test.short || test.reading.FilledByCheck() != test.filled {
			t.Errorf("%#v: short %t, filled by the check %t; want %t and %t", test.reading, test.reading.Short(), test.reading.FilledByCheck(), test.short, test.filled)
		}
	}
}

// A check's processes are its group, those carrying its run's identifier, and
// whatever either started; a process under another run is not among them.
func TestAChecksProcessesAreItsGroupItsRunsAndWhatTheyStarted(t *testing.T) {
	t.Parallel()

	mine, other := []string{RunIdentityVariable + "=run-a"}, []string{RunIdentityVariable + "=run-b"}
	machine := Machine{processes: listedProcesses{entries: []processEntry{
		{PID: 10, Parent: 1, Group: 10},
		{PID: 20, Parent: 10, Group: 20},
		{PID: 21, Parent: 20, Group: 21},
		{PID: 30, Parent: 1, Group: 30, Environment: mine},
		{PID: 31, Parent: 30, Group: 31},
		{PID: 40, Parent: 10, Group: 40, Environment: other},
		{PID: 41, Parent: 40, Group: 41},
		{PID: 50, Parent: 1, Group: 50},
	}}}
	reading := machine.Read(CheckProcesses{RunID: "run-a", ProcessGroup: 20})
	if reading.Processes != 8 || reading.Held != 4 {
		t.Fatalf("reading = %#v, want 8 processes with 4 held: the group, the run's, and what each started", reading)
	}
}

func TestAReadingThatCannotBeMadeIsNoSignOfShortage(t *testing.T) {
	t.Parallel()

	reading := Machine{processes: listedProcesses{err: errors.New("refused")}}.Read(CheckProcesses{})
	if reading.ShortOfProcesses() || reading.Processes != 0 {
		t.Fatalf("reading = %#v, want nothing said", reading)
	}
}

func TestThisMachineIsReadAndASmallProgramStarts(t *testing.T) {
	t.Parallel()

	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("the machine is read on macOS and Linux only")
	}
	if reading := (Machine{}).Read(CheckProcesses{}); reading.Processes == 0 {
		t.Fatalf("reading = %#v, want this user's processes counted", reading)
	}
	if err := (Machine{}).TrialStart(context.Background()); err != nil {
		t.Fatalf("TrialStart() = %v", err)
	}
}
