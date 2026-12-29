package execution

import (
	"errors"
	"os"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// watchedTable is a process list a test controls: a paused process starts
// nothing more, and a killed one is gone. onList is called with the number of
// each full reading before it is answered, so a test can start a process
// between one and the next.
type watchedTable struct {
	mu        sync.Mutex
	entries   map[int]processEntry
	lists     int
	briefs    int
	onList    func(reading int, table *watchedTable)
	unkilled  map[int]bool
	argued    map[int][]string
	signalled map[int][]syscall.Signal
}

func newWatchedTable(entries ...processEntry) *watchedTable {
	table := &watchedTable{entries: map[int]processEntry{}, unkilled: map[int]bool{}, argued: map[int][]string{}, signalled: map[int][]syscall.Signal{}}
	for _, entry := range entries {
		table.put(entry)
	}
	return table
}

func (w *watchedTable) put(entry processEntry) {
	if entry.Start == "" {
		entry.Start = "first"
	}
	w.entries[entry.PID] = entry
}

func (w *watchedTable) all() []processEntry {
	listed := make([]processEntry, 0, len(w.entries))
	for _, entry := range w.entries {
		listed = append(listed, entry)
	}
	return listed
}

func (w *watchedTable) list() ([]processEntry, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.lists++
	if w.onList != nil {
		w.onList(w.lists, w)
	}
	return w.all(), nil
}

func (w *watchedTable) brief() ([]processEntry, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.briefs++
	return w.all(), nil
}

func (w *watchedTable) arguments(pid int) []string { return w.argued[pid] }

func (w *watchedTable) send(pid int, signal syscall.Signal) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if _, runs := w.entries[pid]; !runs {
		return syscall.ESRCH
	}
	w.signalled[pid] = append(w.signalled[pid], signal)
	if signal == syscall.SIGKILL && !w.unkilled[pid] {
		delete(w.entries, pid)
	}
	return nil
}

func (w *watchedTable) running() []int {
	w.mu.Lock()
	defer w.mu.Unlock()
	pids := make([]int, 0, len(w.entries))
	for pid := range w.entries {
		pids = append(pids, pid)
	}
	slices.Sort(pids)
	return pids
}

func markedFor(run string) []string { return []string{RunIdentityVariable + "=" + run} }

// watchOver is a watch over the table that looks only when a test has it look.
func watchOver(table *watchedTable, machine int) *runWatch {
	return &runWatch{
		table: table, signal: table.send, machineLimit: func() int { return machine },
		every: time.Hour, goneWithin: 50 * time.Millisecond,
	}
}

func onlyStop(t *testing.T, process *watchedProcess) (ProcessStop, bool) {
	t.Helper()
	notices := process.notices()
	if len(notices) != 1 || notices[0].stop == nil {
		t.Fatalf("notices = %+v, want one stop", notices)
	}
	return *notices[0].stop, notices[0].end
}

// startMany puts count processes under parent, in group, numbered from first.
func startMany(table *watchedTable, first, count, parent, group int, command string, environment []string) {
	for pid := first; pid < first+count; pid++ {
		table.put(processEntry{PID: pid, Parent: parent, Group: group, Command: command, Environment: environment})
	}
}

// sessionTable is a session of run-a, the script that starts its provider's
// program included, with a command of 12 in a group of its own and another of 3,
// beside a process of another run and one that carries no sign.
func sessionTable() *watchedTable {
	table := newWatchedTable(
		processEntry{PID: 100, Parent: 1, Group: 100, Command: "sh", Environment: markedFor("run-a")},
		processEntry{PID: 101, Parent: 100, Group: 100, Command: "claude", Environment: markedFor("run-a")},
		processEntry{PID: 200, Parent: 101, Group: 200, Command: "zsh"},
		processEntry{PID: 300, Parent: 101, Group: 300, Command: "zsh"},
		processEntry{PID: 400, Parent: 1, Group: 400, Command: "git", Environment: markedFor("run-b")},
		processEntry{PID: 401, Parent: 200, Group: 200, Command: "git", Environment: markedFor("run-b")},
		processEntry{PID: 500, Parent: 1, Group: 500, Command: "git"},
	)
	startMany(table, 201, 11, 200, 200, "git", nil)
	startMany(table, 301, 2, 300, 300, "go", nil)
	table.argued[200] = []string{"/bin/zsh", "-c", "source snapshot.sh && eval 'make test' < /dev/null"}
	return table
}

func sessionWatch(limit int) ProcessWatch {
	return ProcessWatch{RunID: "run-a", Limit: limit, Whose: "developer", OwnPrograms: []string{"claude"}}
}

func TestTheCommandHoldingTheMostIsStoppedAndNothingElse(t *testing.T) {
	t.Parallel()

	table := sessionTable()
	watching := watchOver(table, 0)
	process := watching.add(sessionWatch(15), StartedProcess{PID: 100})
	watching.look()

	if got, want := table.running(), []int{100, 101, 300, 301, 302, 400, 401, 500}; !slices.Equal(got, want) {
		t.Fatalf("running afterwards: %v, want %v", got, want)
	}
	if got := table.signalled[205]; !slices.Equal(got, []syscall.Signal{pauseSignal, syscall.SIGKILL}) {
		t.Fatalf("signals to a stopped process = %v, want a pause and then a kill", got)
	}
	stop, ended := onlyStop(t, process)
	if ended || stop.Held != 12 || stop.RunHeld != 17 || stop.Limit != 15 || stop.UserTotal != 20 || stop.Command != "make test" {
		t.Fatalf("stop = %+v, ended %t", stop, ended)
	}
	if want := []ProgramCount{{"git", 11}, {"zsh", 1}}; !slices.Equal(stop.Programs, want) {
		t.Fatalf("programs = %v, want %v", stop.Programs, want)
	}
}

func TestARunUnderItsLimitHasNothingStopped(t *testing.T) {
	t.Parallel()

	for _, replied := range []bool{false, true} {
		table := sessionTable()
		watching := watchOver(table, 0)
		process := watching.add(sessionWatch(17), StartedProcess{PID: 100})
		if replied {
			watching.afterReply(process)
		}
		watching.look()
		if len(table.signalled) != 0 || len(process.notices()) != 0 {
			t.Fatalf("replied %t: signalled %v at the limit, want nothing", replied, table.signalled)
		}
	}
}

// Each process outlives the one that started it, so none descends from the
// session: in the session's group, in one group of the command's own, and each
// in a group of its own.
func TestProcessesWhoseParentsHaveEndedAreOneCommand(t *testing.T) {
	t.Parallel()

	for name, group := range map[string]func(pid int) int{
		"in the session's group":     func(int) int { return 100 },
		"in a group of the command":  func(int) int { return 200 },
		"each in a group of its own": func(pid int) int { return pid },
	} {
		table := newWatchedTable(
			processEntry{PID: 100, Parent: 1, Group: 100, Command: "claude", Environment: markedFor("run-a")},
			processEntry{PID: 101, Parent: 100, Group: 100, Command: "claude"},
		)
		for pid := 201; pid < 221; pid++ {
			table.put(processEntry{PID: pid, Parent: 1, Group: group(pid), Command: "relay", Environment: markedFor("run-a")})
		}
		watching := watchOver(table, 0)
		process := watching.add(sessionWatch(10), StartedProcess{PID: 100})
		watching.look()
		if got, want := table.running(), []int{100, 101}; !slices.Equal(got, want) {
			t.Fatalf("%s: running afterwards %v, want %v", name, got, want)
		}
		if stop, ended := onlyStop(t, process); ended || stop.Held != 20 {
			t.Fatalf("%s: stop = %+v, ended %t", name, stop, ended)
		}
	}
}

// macOS withholds a system program's environment, so with its parents ended
// only the group the harness made says whose it is.
func TestTheGroupAloneShowsWhoseAProcessIs(t *testing.T) {
	t.Parallel()

	table := newWatchedTable(processEntry{PID: 100, Parent: 1, Group: 100, Command: "claude", Environment: markedFor("run-a")})
	startMany(table, 201, 20, 1, 100, "bash", nil)
	startMany(table, 301, 20, 1, 300, "bash", nil)
	watching := watchOver(table, 0)
	watching.add(sessionWatch(10), StartedProcess{PID: 100})
	watching.look()
	if got := table.running(); len(got) != 21 || got[0] != 100 || got[1] != 301 {
		t.Fatalf("running afterwards %v, want the session and the group that is nobody's", got)
	}
}

// A group's number handed on after the whole group ended is somebody else's.
func TestAReusedGroupNumberIsNotTheRuns(t *testing.T) {
	t.Parallel()

	table := newWatchedTable(processEntry{PID: 100, Parent: 1, Group: 100, Command: "claude"})
	watching := watchOver(table, 0)
	watching.add(sessionWatch(10), StartedProcess{PID: 100})
	table.put(processEntry{PID: 100, Parent: 1, Group: 100, Start: "later", Command: "editor"})
	startMany(table, 201, 20, 100, 100, "editor", nil)
	watching.look()
	if len(table.signalled) != 0 {
		t.Fatalf("signalled %v, want nothing of a group handed to somebody else", table.signalled)
	}
}

func TestAProcessThatAppearsBeforeThePauseIsStoppedToo(t *testing.T) {
	t.Parallel()

	table := sessionTable()
	table.onList = func(reading int, table *watchedTable) {
		switch reading {
		case 2: // after the first reading: a child of the command, and one whose parent has gone
			table.put(processEntry{PID: 250, Parent: 205, Group: 200, Command: "git"})
			table.put(processEntry{PID: 251, Parent: 1, Group: 200, Command: "git", Environment: markedFor("run-a")})
		case 3: // after the first round of pauses, one that slipped past it
			table.put(processEntry{PID: 252, Parent: 250, Group: 252, Command: "git"})
		}
	}
	watching := watchOver(table, 0)
	watching.add(sessionWatch(15), StartedProcess{PID: 100})
	watching.look()
	if got, want := table.running(), []int{100, 101, 300, 301, 302, 400, 401, 500}; !slices.Equal(got, want) {
		t.Fatalf("running afterwards: %v, want %v", got, want)
	}
	for _, pid := range []int{250, 251, 252} {
		if got := table.signalled[pid]; !slices.Equal(got, []syscall.Signal{pauseSignal, syscall.SIGKILL}) {
			t.Fatalf("signals to %d = %v, want a pause and then a kill", pid, got)
		}
	}
}

func TestANumberHandedToAnotherProcessIsLeftAlone(t *testing.T) {
	t.Parallel()

	table := sessionTable()
	table.onList = func(reading int, table *watchedTable) {
		if reading == 2 {
			table.put(processEntry{PID: 205, Parent: 1, Group: 205, Start: "later", Command: "editor"})
		}
	}
	watching := watchOver(table, 0)
	watching.add(sessionWatch(15), StartedProcess{PID: 100})
	watching.look()
	if got := table.signalled[205]; got != nil {
		t.Fatalf("signals to a number handed on = %v, want none", got)
	}
}

func TestACheckIsStoppedWhole(t *testing.T) {
	t.Parallel()

	table := newWatchedTable(processEntry{PID: 100, Parent: 1, Group: 100, Command: "sh", Environment: markedFor("run-a")})
	startMany(table, 201, 8, 100, 100, "make", nil)
	startMany(table, 301, 3, 1, 300, "git", markedFor("run-a"))
	watching := watchOver(table, 0)
	process := watching.add(ProcessWatch{RunID: "run-a", Limit: 10, Whose: StoppedCheck, Check: true, Text: "make test"}, StartedProcess{PID: 100})
	watching.look()
	if got := table.running(); len(got) != 0 {
		t.Fatalf("running afterwards %v, want the whole check stopped", got)
	}
	if stop, ended := onlyStop(t, process); !ended || stop.Held != 12 || stop.Command != "make test" || stop.EndedTheSession() {
		t.Fatalf("stop = %+v, ended %t", stop, ended)
	}
}

func TestWhenASessionIsEndedToo(t *testing.T) {
	t.Parallel()

	pass := func(watching *runWatch, table *watchedTable) {
		startMany(table, 1000, 20, 101, 1000, "git", nil)
		watching.lastFull = time.Time{}
		watching.look()
	}
	t.Run("the third time", func(t *testing.T) {
		table := sessionTable()
		watching := watchOver(table, 0)
		process := watching.add(sessionWatch(20), StartedProcess{PID: 100})
		for time := 1; time <= 3; time++ {
			pass(watching, table)
			stop, ended := onlyStop(t, process)
			if ended != (time == 3) || ended && stop.Ended != EndedThirdTime {
				t.Fatalf("time %d: stop = %+v, ended %t", time, stop, ended)
			}
		}
	})
	t.Run("a session that cannot be told", func(t *testing.T) {
		table := sessionTable()
		watching := watchOver(table, 0)
		request := sessionWatch(20)
		request.EndOnStop = true
		process := watching.add(request, StartedProcess{PID: 100})
		pass(watching, table)
		if stop, ended := onlyStop(t, process); !ended || stop.Ended != EndedNotTold {
			t.Fatalf("stop = %+v, ended %t", stop, ended)
		}
	})
	t.Run("a run still over its limit", func(t *testing.T) {
		table := sessionTable()
		for pid := 1000; pid < 1021; pid++ {
			table.unkilled[pid] = true
		}
		watching := watchOver(table, 0)
		process := watching.add(sessionWatch(15), StartedProcess{PID: 100})
		pass(watching, table)
		stop, ended := onlyStop(t, process)
		if !ended || stop.Ended != EndedStillOver || len(stop.Left) != 20 {
			t.Fatalf("stop = %+v, ended %t, want it ended with 20 named as still running", stop, ended)
		}
	})
	t.Run("a session whose own programs pass the limit", func(t *testing.T) {
		table := newWatchedTable(processEntry{PID: 100, Parent: 1, Group: 100, Command: "claude"})
		startMany(table, 101, 20, 100, 100, "claude", nil)
		watching := watchOver(table, 0)
		process := watching.add(sessionWatch(15), StartedProcess{PID: 100})
		watching.look()
		if stop, ended := onlyStop(t, process); !ended || stop.Command != "" || len(table.signalled) != 0 {
			t.Fatalf("stop = %+v, ended %t, signalled %v", stop, ended, table.signalled)
		}
	})
}

// After the last reply everything the session left goes at once, not only
// enough of it to bring the run under half its limit.
func TestAfterTheLastReplyEveryLeftoverIsStopped(t *testing.T) {
	t.Parallel()

	table := sessionTable()
	watching := watchOver(table, 0)
	process := watching.add(sessionWatch(15), StartedProcess{PID: 100})
	watching.lastFull = time.Now() // none is due but for the reply
	watching.afterReply(process)
	watching.look()
	if got, want := table.running(), []int{100, 101, 400, 401, 500}; !slices.Equal(got, want) {
		t.Fatalf("running afterwards: %v, want %v", got, want)
	}
	if stop, ended := onlyStop(t, process); !ended || !stop.AfterReply || stop.OtherCommands != 1 || stop.EndedTheSession() {
		t.Fatalf("stop = %+v, ended %t", stop, ended)
	}
}

func TestAFullReadingIsMadeWhenDueOrTheCountRises(t *testing.T) {
	t.Parallel()

	table := sessionTable()
	watching := watchOver(table, 0)
	watching.add(sessionWatch(5000), StartedProcess{PID: 100})
	watching.look()
	watching.look()
	startMany(table, 2000, watchRise-1, 1, 2000, "other", nil)
	watching.look()
	if table.lists != 1 {
		t.Fatalf("%d full readings, want only the first: none is due and the count rose by too little", table.lists)
	}
	startMany(table, 3000, 1, 1, 3000, "other", nil)
	watching.look()
	if table.lists != 2 {
		t.Fatalf("%d full readings after a rise of %d, want a second", table.lists, watchRise)
	}
}

func TestAMachineNearItsLimitIsSaidOnceToEachRun(t *testing.T) {
	t.Parallel()

	table := sessionTable()
	watching := watchOver(table, 25)
	request := sessionWatch(0)
	request.RunID = "run-b"
	process := watching.add(request, StartedProcess{PID: 400})
	for range 2 {
		watching.lastFull = time.Time{}
		watching.look()
	}
	notices := process.notices()
	if len(notices) != 1 || notices[0].crowd == nil || len(table.signalled) != 0 {
		t.Fatalf("notices = %+v, signalled %v, want one line and nothing stopped", notices, table.signalled)
	}
	if got, want := notices[0].crowd.Describe(), "This machine is running short of processes: 20 of the 25 it allows one user are running. This run holds 2 and may hold 3, so nothing of it was stopped."; got != want {
		t.Fatalf("said %q, want %q", got, want)
	}
}

func TestOneRunsLimitOnAMachine(t *testing.T) {
	t.Parallel()

	for _, test := range []struct{ configured, machine, want int }{
		{0, 10666, 1333},
		{900, 10666, 900},
		{5000, 10666, 2666},
		{0, 0, 2000},
		{5000, 0, 5000},
	} {
		if got := RunProcessLimit(test.configured, test.machine); got != test.want {
			t.Errorf("RunProcessLimit(%d, %d) = %d, want %d", test.configured, test.machine, got, test.want)
		}
	}
}

func TestWhatIsSaidOfAStop(t *testing.T) {
	t.Parallel()

	stop := ProcessStop{Whose: "developer", Command: "make test", Held: 1412, RunHeld: 1430, Limit: 1333, Programs: []ProgramCount{{"git", 1377}}}
	const whole = "The harness stopped a command this session started, because it held 1,412 processes and one run may hold 1,333. The command was: make test. Most of its processes were git (1,377). It kept starting new processes, so find out why before running it again."
	if got := stop.Describe(); got != whole {
		t.Errorf("said %q\nwant %q", got, whole)
	}
	stop.Ended = EndedThirdTime
	if got := stop.Describe(); got != whole+" This was the third time in one session, so the harness ended the session." {
		t.Errorf("ended the third time, said %q", got)
	}
	shared := ProcessStop{Whose: StoppedCheck, Command: "make race", Held: 900, RunHeld: 1400, Limit: 1333, OtherCommands: 1, Programs: []ProgramCount{{"go", 300}}, Ended: EndedWithIt}
	if got, want := shared.Describe(), "The harness stopped this check, because it held 900 of the 1,400 processes this run had, and one run may hold 1,333. The check was: make race. Its most common program was go (300). One other command was stopped with it. It kept starting new processes, so find out why before running it again."; got != want {
		t.Errorf("said %q\nwant %q", got, want)
	}
}

func TestTheCommandAsItWasTyped(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		arguments []string
		want      string
	}{
		{[]string{"/bin/zsh", "-c", `source x.sh && eval 'git log --format='"'"'%h'"'"' | head' < /dev/null && pwd`}, "git log --format='%h' | head"},
		{[]string{"/bin/bash", "-lc", "make test"}, "make test"},
		{[]string{"/usr/bin/sandbox-exec", "-p", "(version 1)", "/bin/zsh", "-lc", "make test"}, "make test"},
		{[]string{"/usr/bin/git", "status"}, "git status"},
		{nil, ""},
	} {
		if got := commandText(test.arguments); got != test.want {
			t.Errorf("commandText(%q) = %q, want %q", test.arguments, got, test.want)
		}
	}
	masked := ProcessStop{Command: "deploy --key hunter2hunter2 \n" + strings.Repeat("é", 200)}.masked(NewRedactor("hunter2hunter2"))
	if strings.Contains(masked.Command, "hunter2") || len(masked.Command) > 200 || strings.Contains(masked.Command, "\n") || strings.ContainsRune(masked.Command, '\uFFFD') {
		t.Errorf("kept %q, want one line of at most 200 bytes with the secret masked", masked.Command)
	}
}

func TestAProcessListThatCannotBeReadStopsNothing(t *testing.T) {
	t.Parallel()

	watching := watchOver(sessionTable(), 0)
	process := watching.add(sessionWatch(1), StartedProcess{PID: 100})
	watching.table = unreadableWatch{}
	watching.look()
	if notices := process.notices(); len(notices) != 0 {
		t.Fatalf("notices = %+v, want none", notices)
	}
}

type unreadableWatch struct{}

func (unreadableWatch) list() ([]processEntry, error)  { return nil, errors.New("refused") }
func (unreadableWatch) brief() ([]processEntry, error) { return nil, errors.New("refused") }
func (unreadableWatch) arguments(int) []string         { return nil }

func TestASessionsOwnProgramsAreNamedByItsExecutable(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()
	installed := folder + "/2.1.358"
	if err := os.WriteFile(installed, []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(installed, folder+"/claude"); err != nil {
		t.Skip(err)
	}
	names := SessionPrograms(folder+"/claude", "claude-helper")
	for _, want := range []string{"claude-helper", "claude", "2.1.358"} {
		if !slices.Contains(names, want) {
			t.Fatalf("names = %v, want %s among them", names, want)
		}
	}
	if !namesProgram([]string{"codex-code-mode-host"}, "codex-code-mode") {
		t.Fatal("a name longer than Linux keeps is not recognised")
	}
}
