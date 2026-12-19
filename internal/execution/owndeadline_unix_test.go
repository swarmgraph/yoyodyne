//go:build darwin || linux

package execution

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A command carrying its own limit is the same command to its caller: what it
// reads, writes, and exits with pass through the watcher's shell unchanged, and
// nothing of the watcher is left once the command has been waited for.
func TestCommandEndingOnItsOwnRunsAsItselfAndLeavesNothingBehind(t *testing.T) {
	t.Parallel()

	result, err := OSProcessRunner{}.Run(context.Background(), Command{
		Name:         "sh",
		Args:         []string{"-c", `echo "group $$"; read -r line; echo "read $line"; echo "args $#" >&2; exit 3`, "named", "one", "two"},
		Stdin:        strings.NewReader("hello\n"),
		Timeout:      time.Minute,
		EndsOnItsOwn: true,
	}, nil)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.Status != ProcessFailed || result.ExitCode != 3 {
		t.Fatalf("Run() = status %s exit %d, want failed with exit 3", result.Status, result.ExitCode)
	}
	lines := strings.Split(strings.TrimSpace(result.Stdout), "\n")
	if len(lines) != 2 || lines[1] != "read hello" || strings.TrimSpace(result.Stderr) != "args 2" {
		t.Fatalf("Run() stdout %q stderr %q, want the group, the line read, and two arguments", result.Stdout, result.Stderr)
	}
	group, err := strconv.Atoi(strings.TrimPrefix(lines[0], "group "))
	if err != nil {
		t.Fatalf("first line %q names no process", lines[0])
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		err := syscall.Kill(-group, 0)
		if errors.Is(err, syscall.ESRCH) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("process group %d still has a member after the command ended (%v), so its watcher was left running", group, err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// While its caller still waits, the runner's own timer ends the command at its
// limit and says so, ahead of the watcher.
func TestCommandEndingOnItsOwnIsStillTimedOutByAWaitingCaller(t *testing.T) {
	t.Parallel()

	started := time.Now()
	result, err := OSProcessRunner{}.Run(context.Background(), Command{
		Name:         "sleep",
		Args:         []string{"30"},
		Timeout:      200 * time.Millisecond,
		EndsOnItsOwn: true,
	}, nil)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.Status != ProcessTimedOut {
		t.Fatalf("Run() status = %s, want timed out", result.Status)
	}
	if took := time.Since(started); took >= ownDeadlineGrace {
		t.Fatalf("Run() took %s, so the runner's timer did not end it before its watcher", took)
	}
}

// A command started behind a launch gate cannot also carry its own limit, and
// is refused before it starts rather than run without one.
func TestCommandEndingOnItsOwnCannotBeGated(t *testing.T) {
	t.Parallel()

	command := Command{Name: "true", Timeout: time.Second, EndsOnItsOwn: true, Gate: &LaunchGate{}}
	if _, err := (OSProcessRunner{}).Run(context.Background(), command, nil); !errors.Is(err, ErrProcessNotStarted) {
		t.Errorf("Run() error = %v, want it refused before starting", err)
	}
}

// A caller that takes the limit off a command, as a test bounding its waits by
// go test's own timeout does, gets the command run as it asked, with no
// watcher, rather than a refusal.
func TestCommandEndingOnItsOwnWithNoLimitRunsWithoutAWatcher(t *testing.T) {
	t.Parallel()

	result, err := OSProcessRunner{}.Run(context.Background(), Command{
		Name:         "sh",
		Args:         []string{"-c", "echo ran"},
		EndsOnItsOwn: true,
	}, nil)
	if err != nil {
		t.Fatalf("Run() error = %v, want the command run without a limit", err)
	}
	if result.Status != ProcessSucceeded || strings.TrimSpace(result.Stdout) != "ran" {
		t.Fatalf("Run() = status %s stdout %q, want it to have run", result.Status, result.Stdout)
	}
}

// The line a watcher logs names the command with its arguments, how long it
// ran against its limit, and who started it, with secrets taken out.
func TestOwnDeadlineWordsSayWhatWasEndedAndHowLongItRan(t *testing.T) {
	t.Parallel()

	command := Command{Name: "/usr/local/bin/bd", Args: []string{"list", "--status", "in_progress", "token-123"}, Timeout: 2 * time.Minute, Redactor: NewRedactor("token-123")}
	words := ownDeadlineWords(command, time.Date(2026, 11, 21, 21, 11, 0, 0, time.Local), 125*time.Second)
	for _, want := range []string{`ended "bd list --status in_progress `, "had run 2m5s, past its 2m0s limit", "started it at 21:11:00"} {
		if !strings.Contains(words, want) {
			t.Errorf("words = %q, want %q in them", words, want)
		}
	}
	if strings.Contains(words, "token-123") {
		t.Errorf("words = %q, carry a secret", words)
	}
	long := Command{Name: "bd", Args: []string{"update", strings.Repeat("x", 4*ownDeadlineWordsLimit)}, Timeout: time.Second}
	if words := ownDeadlineWords(long, time.Now(), time.Second); len(words) > 2*ownDeadlineWordsLimit {
		t.Errorf("words for a long command are %d bytes, want them cut near %d", len(words), ownDeadlineWordsLimit)
	}
}
