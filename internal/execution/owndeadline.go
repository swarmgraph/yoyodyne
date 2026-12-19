package execution

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// A command whose time limit is carried by its own process group, so the
// limit holds even after the process that started it has gone.
//
// The runner ends a command at its Timeout from a timer in this process, and
// every command leads a process group of its own (configureProcessTree), so
// the group kill that ends whatever started this process does not reach it. A
// yoyo process that is killed, or exits, while a command it started is still
// running therefore leaves that command running with nothing left to stop it,
// which for the tracker's command means the store held for every other caller.
//
// So a command marked EndsOnItsOwn is started as a small shell that starts a
// watcher in the background and then replaces itself with the command. The
// watcher is in the command's group, sleeps for the command's Timeout and
// ownDeadlineGrace, writes one line to the system log saying what it is ending
// and how long it ran, and kills the whole group, itself included. While this
// runner is still waiting, its own timer fires first and the group kill that
// follows takes the watcher with it; once the command ends, the reap that
// follows every command (reapProcessTree) does the same, so a watcher outlives
// its command only where nobody was left to reap it, and then only until its
// deadline.

// ownDeadlineGrace is how long past its Timeout a command marked EndsOnItsOwn
// is given before its own watcher ends it. It keeps the watcher behind this
// runner's timer, so a command whose caller is still waiting is ended by the
// runner and accounted for by it, and keeps it short, so a command left behind
// is gone shortly after its limit.
const ownDeadlineGrace = 5 * time.Second

// ownDeadlineScript starts the watcher and replaces the shell with the
// command. Its words are: the seconds to wait, the sleep and logger programs
// (an empty logger logs nothing), the line to log, and then the command. The
// watcher's output goes nowhere, so it never holds open the pipes this runner
// reads to the end, and a sleep that did not finish its wait kills nothing.
const ownDeadlineScript = `seconds=$1 sleep=$2 logger=$3 words=$4; shift 4; ( "$sleep" "$seconds" || exit 0; [ -z "$logger" ] || "$logger" -t yoyo "$words"; kill -KILL 0 ) </dev/null >/dev/null 2>&1 & exec "$@"`

// ownDeadlineShell is the shell the watcher and the command start in.
const ownDeadlineShell = "/bin/sh"

// ownDeadlineWordsLimit bounds how much of the command's arguments the logged
// line carries, which keeps it within one system log message however long a
// note or description the command was given.
const ownDeadlineWordsLimit = 512

// prepareOwnDeadline rewrites process to start behind its own watcher. The
// command name is resolved here, as exec.Command would have resolved it, so a
// name found on this process's PATH runs the same program. A command with no
// Timeout has no limit for a watcher to carry, so it starts as it would have
// without one, as a caller that deliberately runs a command without a limit
// asks.
func prepareOwnDeadline(process *exec.Cmd, command Command, started time.Time) error {
	if command.Timeout <= 0 {
		return nil
	}
	if command.Gate != nil {
		return errors.New("a command started behind a launch gate cannot also carry its own time limit")
	}
	if !gateSupported {
		// Where a command leads no process group of its own there is no group
		// for a watcher to end, and no shell to start one in.
		return nil
	}
	resolved, err := exec.LookPath(command.Name)
	if err != nil {
		return err
	}
	sleep, err := exec.LookPath("sleep")
	if err != nil {
		sleep = "/bin/sleep"
	}
	logger, err := exec.LookPath("logger")
	if err != nil {
		logger = ""
	}
	ends := command.Timeout + ownDeadlineGrace
	seconds := int64((ends + time.Second - 1) / time.Second)
	words := ownDeadlineWords(command, started, time.Duration(seconds)*time.Second)
	process.Path = ownDeadlineShell
	process.Args = append([]string{ownDeadlineShell, "-c", ownDeadlineScript, "yoyo-deadline",
		fmt.Sprint(seconds), sleep, logger, words, resolved}, command.Args...)
	process.Err = nil
	return nil
}

// ownDeadlineWords is the line the watcher logs when it ends the command: what
// was run, with its arguments, who started it and when, and how long it ran
// against its limit.
func ownDeadlineWords(command Command, started time.Time, ran time.Duration) string {
	called := strings.Join(append([]string{filepath.Base(command.Name)}, command.Args...), " ")
	called = command.Redactor.Redact(called)
	if len(called) > ownDeadlineWordsLimit {
		called = called[:ownDeadlineWordsLimit] + "..."
	}
	return fmt.Sprintf("ended %q and every process it started after it had run %s, past its %s limit, "+
		"because the yoyo process %d that started it at %s had not ended it",
		called, ran, command.Timeout, os.Getpid(), started.Local().Format("15:04:05 MST on Jan 2"))
}
