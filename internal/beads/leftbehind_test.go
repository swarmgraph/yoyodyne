package beads

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// leftCallerVariable names the directory a helper caller works in: it starts a
// tracker listing there and exits without waiting for it (callAndLeave).
const leftCallerVariable = "YOYODYNE_BEADS_TEST_LEFT_CALLER"

// leftCallerLimit is the limit the left caller's client gives each tracker
// call. It is long enough that the caller has gone well before it passes.
const leftCallerLimit = 2 * time.Second

// leftBehindBD is a stand-in for bd that never answers: it writes its own
// process number and its child's to the file named pids, and waits on a child
// that would run for five minutes.
const leftBehindBD = "#!/bin/sh\n" +
	"sleep 300 &\n" +
	"printf '%s\\n%s\\n' \"$$\" \"$!\" > \"$(dirname \"$0\")/pids.tmp\"\n" +
	"mv -f \"$(dirname \"$0\")/pids.tmp\" \"$(dirname \"$0\")/pids\"\n" +
	"wait\n"

// callAndLeave is the helper caller: it starts a listing in the background,
// waits until bd has started, and exits, so the listing loses its caller and
// every timer its caller held, long before its limit.
func callAndLeave(directory string) {
	client := Client{Runner: execution.OSProcessRunner{}, Binary: filepath.Join(directory, "bd"), Dir: directory, Timeout: leftCallerLimit}
	go func() { _, _ = client.List(context.Background(), "in_progress") }()
	for range 200 {
		if _, err := os.Stat(filepath.Join(directory, "pids")); err == nil {
			os.Exit(0)
		}
		time.Sleep(25 * time.Millisecond)
	}
	os.Exit(5)
}

// A tracker command whose caller has gone is still ended at its limit, with
// every process it started, rather than holding the store with nothing left to
// stop it.
func TestTrackerCommandLeftByItsCallerIsEndedAtItsLimit(t *testing.T) {
	t.Parallel()

	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "bd"), []byte(leftBehindBD), 0o700); err != nil {
		t.Fatal(err)
	}
	caller := exec.Command(os.Args[0])
	caller.Env = append(os.Environ(), leftCallerVariable+"="+directory)
	started := time.Now()
	if err := caller.Run(); err != nil {
		t.Fatalf("the caller did not start its listing and leave: %v", err)
	}
	left := time.Since(started)
	raw, err := os.ReadFile(filepath.Join(directory, "pids"))
	if err != nil {
		t.Fatal(err)
	}
	var pids []int
	for _, field := range strings.Fields(string(raw)) {
		pid, err := strconv.Atoi(field)
		if err != nil {
			t.Fatalf("bd wrote %q, want process numbers", raw)
		}
		pids = append(pids, pid)
	}
	if len(pids) != 2 {
		t.Fatalf("bd wrote %q, want its own process number and its child's", raw)
	}
	t.Cleanup(func() {
		for _, pid := range pids {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	})
	if left >= leftCallerLimit {
		t.Skipf("the caller took %s to leave, past the %s limit, so this machine is too slow to show a command outliving its caller", left, leftCallerLimit)
	}
	for _, pid := range pids {
		if !alive(pid) {
			t.Fatalf("process %d was gone as soon as its caller left, so nothing here shows the limit ending it", pid)
		}
	}

	// The limit, the grace the command's own watcher gives it past the limit,
	// and a margin for a loaded machine.
	deadline := started.Add(leftCallerLimit + 5*time.Second + 5*time.Second)
	for time.Now().Before(deadline) {
		if !alive(pids[0]) && !alive(pids[1]) {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	for _, pid := range pids {
		if alive(pid) {
			t.Errorf("process %d was still running %s after its caller left, past its %s limit", pid, time.Since(started).Round(time.Second), leftCallerLimit)
		}
	}
}

// alive reports a process this test may signal is still running.
func alive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
