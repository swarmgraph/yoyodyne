//go:build darwin || linux

package execution

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// These start real processes, on macOS and on Linux, each with a limit of a
// dozen or so, a bound on how many it ever starts, and an end of its own after
// a minute at most, so none of them loads the machine.

const watchHelperVariable = "GO_WANT_WATCH_HELPER"

// TestRunWatchHelper is the test binary as a helper. "relay" starts sleepers
// one after another, each through a launcher that ends at once, so that no
// sleeper has a running parent of the run; "launch" is that launcher, and puts
// its sleeper in a session of its own; "grouped" runs the shell command in CHAIN
// in a process group of its own; "host" is a harness that dies part way through
// a stop; "sleep" sleeps for a minute.
func TestRunWatchHelper(t *testing.T) {
	again := func(mode string, attributes *syscall.SysProcAttr) *exec.Cmd {
		command := exec.Command(os.Args[0], "-test.run=^TestRunWatchHelper$")
		command.Env = append(os.Environ(), watchHelperVariable+"="+mode)
		command.SysProcAttr = attributes
		return command
	}
	switch os.Getenv(watchHelperVariable) {
	case "relay":
		for range 16 {
			_ = again("launch", nil).Run()
		}
		os.Exit(0)
	case "launch":
		if err := again("sleep", &syscall.SysProcAttr{Setsid: true}).Start(); err != nil {
			os.Exit(2)
		}
		os.Exit(0)
	case "grouped":
		command := exec.Command("/bin/sh", "-c", os.Getenv("CHAIN"), "chain", "0")
		command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		_ = command.Run()
		os.Exit(0)
	case "host":
		watching := quickWatch()
		watching.signal = func(pid int, signal syscall.Signal) error {
			err := sendSignal(pid, signal)
			time.Sleep(500 * time.Millisecond) // for the pause to take hold
			os.Exit(0)
			return err
		}
		_, _ = (OSProcessRunner{watch: watching}).Run(context.Background(),
			watchedSession(`echo $$ > "$SESSION_PID"; ( `+growing(20)+` ) & wait $!; sleep 60`, 12), nil)
		os.Exit(2)
	case "sleep":
		time.Sleep(time.Minute)
		os.Exit(0)
	}
}

// growing is a shell command that starts up to count sleepers, one after
// another, and then sleeps itself.
func growing(count int) string {
	return "i=0; while [ $i -lt " + strconv.Itoa(count) + " ]; do sleep 60 & i=$((i+1)); sleep 0.02; done; sleep 60"
}

func quickWatch() *runWatch {
	return &runWatch{every: 20 * time.Millisecond, fullEvery: 40 * time.Millisecond, machineLimit: func() int { return 0 }}
}

// watchedRun is this test process's own, so another running beside it is
// another run.
var watchedRun = "run-watch-test-" + strconv.Itoa(os.Getpid())

// watchedSession is a session of a shell running script.
func watchedSession(script string, limit int) Command {
	return Command{
		Name: "/bin/sh", Args: []string{"-c", script},
		Env:     WithRunIdentity(append(os.Environ(), "WATCH_TEST_BINARY="+os.Args[0]), watchedRun),
		Timeout: time.Minute,
		Watch:   &ProcessWatch{RunID: watchedRun, Limit: limit, Whose: "developer"},
	}
}

// bystander starts a sleeper outside the run, for another run or for nobody.
func bystander(t *testing.T, run string) int {
	t.Helper()
	command := exec.Command(os.Args[0], "-test.run=^TestRunWatchHelper$")
	command.Env = []string{watchHelperVariable + "=sleep"}
	if run != "" {
		command.Env = WithRunIdentity(command.Env, run)
	}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = command.Process.Kill(); _ = command.Wait() })
	return command.Process.Pid
}

// stillHeld is how many processes the run has after its command ended.
func stillHeld(t *testing.T) int {
	t.Helper()
	entries, err := (systemProcessTable{}).list()
	if err != nil {
		t.Fatal(err)
	}
	held := 0
	for _, entry := range entries {
		if run, found := runIdentityIn(entry.Environment); found && run == watchedRun && !entry.Gone {
			held++
		}
	}
	return held
}

func TestARunawayCommandIsStoppedAndItsSessionGoesOn(t *testing.T) {
	theirs, nobodys := bystander(t, "run-watch-test-other"), bystander(t, "")
	relay := watchHelperVariable + "=relay \"$WATCH_TEST_BINARY\" -test.run='^TestRunWatchHelper$'; sleep 1"
	// The relay's processes are Go programs, whose threads are what Linux counts.
	relayLimit := 12
	if runtime.GOOS == "linux" {
		relayLimit = 60
	}
	for name, command := range map[string]string{
		"it keeps starting processes":              growing(60),
		"each new process outlives its parent":     relay,
		"only the process group shows whose it is": "i=0; while [ $i -lt 20 ]; do (env -i sleep 60 &); i=$((i+1)); done; sleep 1",
	} {
		t.Run(name, func(t *testing.T) {
			script := "( " + command + " ) & wait $!; echo the session went on"
			limit := 12
			if command == relay {
				limit = relayLimit
			}
			result, err := (OSProcessRunner{watch: quickWatch()}).Run(context.Background(), watchedSession(script, limit), nil)
			if err != nil || result.Status != ProcessSucceeded && len(result.Stops) == 0 {
				t.Fatalf("result = %+v, %v", result, err)
			}
			if len(result.Stops) == 0 || result.EndedForProcesses {
				t.Fatalf("stops = %+v, ended %t, want the command stopped alone", result.Stops, result.EndedForProcesses)
			}
			if stop := result.Stops[0]; stop.RunHeld <= limit || stop.Limit != limit || len(stop.Left) != 0 {
				t.Fatalf("stop = %+v", stop)
			}
			if !strings.Contains(result.Stdout, "the session went on") {
				t.Fatalf("the session said %q, want it to have gone on", result.Stdout)
			}
			// The relay goes on for a moment after a stop, so what it starts then
			// is under the limit, and is the ordinary stop's.
			if held := stillHeld(t); held > limit {
				t.Fatalf("%d processes of the run are still running, more than its limit", held)
			}
			(RunProcesses{TermWait: 5 * time.Second}).Stop(context.Background(), RunProcessesRequest{RunID: watchedRun})
			if !alive(theirs) || !alive(nobodys) {
				t.Fatalf("another run's process runs: %t; one that is nobody's: %t", alive(theirs), alive(nobodys))
			}
		})
	}
}

// The kernel sends SIGHUP to every process of a group it counts as orphaned
// while one of them is paused, the session that ran the command included
// (configureOwnSession). On macOS launchd taking over the command's processes
// brings that about only for a harness in launchd's own login session, which a
// test cannot put itself in. The harness ending while a process is paused
// orphans the same group by the same rule, anywhere.
func TestASessionOutlivesItsGroupLosingItsParentWhileACommandIsPaused(t *testing.T) {
	file := filepath.Join(t.TempDir(), "session")
	host := exec.Command(os.Args[0], "-test.run=^TestRunWatchHelper$")
	host.Env = append(os.Environ(), watchHelperVariable+"=host", "SESSION_PID="+file)
	if err := host.Run(); err != nil {
		t.Fatalf("the harness did not get as far as pausing a process: %v", err)
	}
	written, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	session, err := strconv.Atoi(strings.TrimSpace(string(written)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Kill(-session, syscall.SIGKILL) })
	for range 20 {
		if !alive(session) {
			t.Fatal("the session was ended while one of its command's processes was paused")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// In a login session of its own, no process outside the group, launchd among
// them, is counted for it.
func TestAWatchedCommandLeadsALoginSessionOfItsOwn(t *testing.T) {
	command := watchedSession("read -r line", 12)
	input, hold, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer input.Close()
	defer hold.Close()
	command.Stdin = input
	command.Started = func(started StartedProcess) {
		defer hold.Close()
		if login, err := unix.Getsid(started.PID); err != nil || login != started.PID || started.ProcessGroup != started.PID {
			t.Errorf("process %d is in login session %d (%v) and group %d, want it to lead both", started.PID, login, err, started.ProcessGroup)
		}
	}
	if _, err := (OSProcessRunner{watch: quickWatch()}).Run(context.Background(), command, nil); err != nil {
		t.Fatal(err)
	}
}

// stillMarked is the running processes, other than except, that show mark in
// what they were started with.
func stillMarked(t *testing.T, mark string, except int) []string {
	t.Helper()
	entries, err := (systemProcessTable{}).list()
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, entry := range entries {
		started := strings.Join(append((systemProcessTable{}).arguments(entry.PID), entry.Environment...), " ")
		if entry.PID != except && !entry.Gone && strings.Contains(started, mark) {
			found = append(found, strconv.Itoa(entry.PID)+" "+entry.Command)
		}
	}
	return found
}

// Each process of the chain is the child of the last, and shows the chain's own
// mark, so any the stop left is found while the session is still going, before
// the runner ends the session's group. One that outlived the
// stop would hold the session's output open for a minute and time it out. The
// chain is tried a few times, because one part way through starting another as
// it is paused is a matter of timing.
func TestACommandThatCallsItselfIsStoppedWhole(t *testing.T) {
	mark := "60.0" + strconv.Itoa(os.Getpid())
	chain := `export CHAIN='[ $1 -lt 60 ] && /bin/sh -c "$CHAIN" chain $(($1+1)); sleep ` + mark + `'; `
	for name, start := range map[string]string{
		"in its session's group": `/bin/sh -c "$CHAIN" chain 0`,
		// As both providers run a command.
		"in a group of its own": watchHelperVariable + `=grouped "$WATCH_TEST_BINARY" -test.run='^TestRunWatchHelper$'`,
	} {
		t.Run(name, func(t *testing.T) {
			for range 4 {
				script := "( " + chain + start + " ) & wait $!; echo the session went on"
				command, session := watchedSession(script, 30), 0
				command.Started = func(started StartedProcess) { session = started.PID }
				seen := 0
				command.Watch.Stopped = func(ProcessStop) {
					seen++
					if left := stillMarked(t, mark, session); len(left) != 0 {
						t.Errorf("the command left running: %v", left)
					}
				}
				result, err := (OSProcessRunner{watch: quickWatch()}).Run(context.Background(), command, nil)
				if err != nil || seen == 0 || result.Status != ProcessSucceeded || len(result.Stops) == 0 || !strings.Contains(result.Stdout, "the session went on") {
					t.Fatalf("result = %+v, %v, want the whole chain stopped and the session gone on", result, err)
				}
			}
		})
	}
}

func TestACommandUnderTheLimitIsLeftToFinish(t *testing.T) {
	result, err := (OSProcessRunner{watch: quickWatch()}).Run(context.Background(), watchedSession("i=0; while [ $i -lt 5 ]; do sleep 0.5 & i=$((i+1)); done; wait; echo finished", 40), nil)
	if err != nil || result.Status != ProcessSucceeded || len(result.Stops) != 0 || !strings.Contains(result.Stdout, "finished") {
		t.Fatalf("result = %+v, %v", result, err)
	}
}

// The session starts its next command only once it is told of the last stop.
// One started sooner can pass the limit itself while the stop is still counting
// what is left, on a machine slow to list its processes, and the session is
// then rightly ended as still over at its first stop.
func TestASessionThatPassesTheLimitThreeTimesIsEnded(t *testing.T) {
	told := filepath.Join(t.TempDir(), "told")
	script := ""
	for number := 1; number <= 3; number++ {
		script += "( " + growing(60) + ` ) & wait $!; while [ ! -e "${TOLD}` + strconv.Itoa(number) + `" ]; do sleep 0.02; done; `
	}
	command, stops := watchedSession(script+"sleep 60", 12), 0
	command.Env = append(command.Env, "TOLD="+told)
	command.Watch.Stopped = func(ProcessStop) {
		stops++
		if err := os.WriteFile(told+strconv.Itoa(stops), nil, 0o600); err != nil {
			t.Error(err)
		}
	}
	result, err := (OSProcessRunner{watch: quickWatch()}).Run(context.Background(), command, nil)
	if err != nil || result.Status != ProcessFailed || !result.EndedForProcesses || len(result.Stops) != 3 {
		t.Fatalf("result = %+v, %v, want it ended at its third stop", result, err)
	}
	if stop, ended := result.EndingStop(); !ended || stop.Ended != EndedThirdTime || !stop.EndedTheSession() {
		t.Fatalf("ending stop = %+v, %t", stop, ended)
	}
}

func TestARunawayCheckIsStoppedWhole(t *testing.T) {
	command := watchedSession("trap 'exit 0' TERM; "+growing(60), 12)
	command.Watch.Check, command.Watch.Text, command.Watch.Whose = true, "make test", StoppedCheck
	result, err := (OSProcessRunner{watch: quickWatch()}).Run(context.Background(), command, nil)
	if stop, ended := result.EndingStop(); err != nil || result.Status != ProcessFailed || !ended || stop.Command != "make test" {
		t.Fatalf("result = %+v, %v", result, err)
	}
}

// The check ends as soon as it is stopped, while processes its relay was still
// starting, which carry the run's identifier, go on appearing.
func TestACheckThatEndsDuringItsStopLeavesNothingOverTheLimit(t *testing.T) {
	limit := 12
	if runtime.GOOS == "linux" {
		limit = 60
	}
	for range 4 {
		command := watchedSession(watchHelperVariable+"=relay \"$WATCH_TEST_BINARY\" -test.run='^TestRunWatchHelper$'; sleep 60", limit)
		command.Watch.Check, command.Watch.Text, command.Watch.Whose = true, "make test", StoppedCheck
		result, err := (OSProcessRunner{watch: quickWatch()}).Run(context.Background(), command, nil)
		if _, ended := result.EndingStop(); err != nil || !ended {
			t.Fatalf("result = %+v, %v, want the check stopped", result, err)
		}
		if held := stillHeld(t); held > limit {
			t.Fatalf("%d processes of the run are still running, more than its limit", held)
		}
		(RunProcesses{TermWait: 5 * time.Second}).Stop(context.Background(), RunProcessesRequest{RunID: watchedRun})
	}
}

func TestWhatASessionLeavesAfterItsReply(t *testing.T) {
	leaving := func(count int) Command {
		command := watchedSession("i=0; while [ $i -lt "+strconv.Itoa(count)+" ]; do sleep 60 & i=$((i+1)); done; echo done", 12)
		command.LaunchCheck = true // a stand-in for a provider, which no budget is asked about
		command.Replied = func() bool { return true }
		return command
	}
	t.Run("over the limit it is stopped at once", func(t *testing.T) {
		command := leaving(20)
		command.AfterReplyTimeout = 50 * time.Second
		// No look is made until the reply is in. One made while the session is
		// still starting its processes stops them before the reply, as it should,
		// and leaves nothing over the limit after it.
		watching := quickWatch()
		watching.passing.Lock()
		go func() {
			defer watching.passing.Unlock()
			for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
				watching.mu.Lock()
				replied := watching.due
				watching.mu.Unlock()
				if replied {
					return
				}
			}
		}()
		result, err := (OSProcessRunner{watch: watching}).Run(context.Background(), command, nil)
		if err != nil || result.Status != ProcessSucceeded || result.EndedForProcesses || len(result.Stops) == 0 {
			t.Fatalf("result = %+v, %v", result, err)
		}
		if after := result.AfterReply; after == nil || !after.OverLimit || after.WaitedSeconds >= 50 {
			t.Fatalf("after the reply: %+v, want what was left stopped at once", result.AfterReply)
		}
	})
	t.Run("under it the usual wait stands", func(t *testing.T) {
		command := leaving(3)
		command.AfterReplyTimeout = time.Second
		result, err := (OSProcessRunner{watch: quickWatch()}).Run(context.Background(), command, nil)
		if err != nil || len(result.Stops) != 0 {
			t.Fatalf("result = %+v, %v", result, err)
		}
		if after := result.AfterReply; after == nil || after.OverLimit || after.Outcome != AfterReplyEnded || after.WaitedSeconds < 1 {
			t.Fatalf("after the reply: %+v, want the whole wait given", result.AfterReply)
		}
	})
}

// Counting and stopping work on a machine that can start nothing. Every program
// a Go process starts is started under syscall.ForkLock held for writing, so a
// stop that finishes while the test holds it for reading started none.
func TestCountingAndStoppingStartNoProgram(t *testing.T) {
	watching := &runWatch{every: time.Hour, machineLimit: func() int { return 0 }}
	finished := make(chan ProcessResult, 1)
	go func() {
		result, _ := (OSProcessRunner{watch: watching}).Run(context.Background(), watchedSession("( "+growing(20)+" ) & wait $!; echo went on", 12), nil)
		finished <- result
	}()
	// Only one look is made, so the command has to be well past its limit first:
	// the count includes the shell's own short sleep, which may be gone by the
	// time of the look.
	const wellPast = 16
	deadline := time.Now().Add(30 * time.Second)
	for {
		reading, err := watching.reading()
		if err != nil {
			t.Fatal(err)
		}
		if reading.held[watchedRun] > wellPast {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the command never got well past the limit")
		}
		time.Sleep(20 * time.Millisecond)
	}
	looked := make(chan struct{})
	syscall.ForkLock.RLock()
	go func() { watching.look(); close(looked) }()
	select {
	case <-looked:
		syscall.ForkLock.RUnlock()
	case <-time.After(20 * time.Second):
		syscall.ForkLock.RUnlock()
		t.Fatal("the stop did not finish while no program could be started")
	}
	if result := <-finished; len(result.Stops) != 1 || !strings.Contains(result.Stdout, "went on") {
		t.Fatalf("result = %+v, want the command stopped", result)
	}
}

// A session that could not be recorded as told is ended by the runner, as one
// over the limit is, with the stop it was told of.
func TestASessionIsEndedWithTheStopToldAsksFor(t *testing.T) {
	command := watchedSession("echo refused; sleep 60", 1000)
	watch := command.Watch
	watch.Told = func(number int, again bool) *ProcessStop {
		if !again {
			return nil
		}
		return &ProcessStop{Number: number, Whose: "developer", Limit: 1000, Ended: EndedToldUnsaved}
	}
	result, err := (OSProcessRunner{watch: quickWatch()}).Run(context.Background(), command, func(output Output) {
		if output.Text == "refused" {
			watch.SessionTold(3, false)
			watch.SessionTold(3, true)
		}
	})
	if err != nil || result.Status != ProcessFailed {
		t.Fatalf("result = %+v, %v, want the session ended", result, err)
	}
	if stop, ended := result.EndingStop(); !ended || stop.Number != 3 || !stop.EndedTheSession() {
		t.Fatalf("ending stop = %+v, %t", stop, ended)
	}
}
