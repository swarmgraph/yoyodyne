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

// Each script installs its handling of the stop signal before it prints its
// first line. The limits are long enough that a shell started on a busy machine
// has printed that line long before they are reached, and the tests read the
// line before judging anything, so what is measured is the runner's stop and
// never the shell's start-up.

// A command given a stop grace is asked to stop at its limit rather than
// killed, so a yoyo command hosting a run can end the sessions it started and
// say so before it exits.
func TestACommandGivenAStopGraceIsAskedToStopAtItsLimit(t *testing.T) {
	t.Parallel()

	limit := 5 * time.Second
	started := time.Now()
	result, err := OSProcessRunner{}.Run(context.Background(), Command{
		Name: "sh",
		// The loop ends by itself after sixty seconds, however the test ends.
		Args:      []string{"-c", `trap 'echo asked; exit 0' TERM; echo ready; i=0; while [ $i -lt 600 ]; do sleep 0.1; i=$((i+1)); done`},
		Timeout:   limit,
		StopGrace: 2 * time.Minute,
	}, nil)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if !strings.HasPrefix(result.Stdout, "ready\n") {
		t.Fatalf("Run() stdout = %q, want the script to have said it was ready before its limit", result.Stdout)
	}
	if result.Status != ProcessTimedOut {
		t.Fatalf("Run() status = %s, want timed out", result.Status)
	}
	if !strings.Contains(result.Stdout, "asked") {
		t.Fatalf("Run() stdout = %q, want the command to have been asked to stop and to have answered", result.Stdout)
	}
	if took := time.Since(started); took >= limit+50*time.Second {
		t.Fatalf("Run() took %s, so the command was not asked to stop at its %s limit but waited out the grace", took, limit)
	}
}

// A command that does not answer the request is killed, with everything in
// its group, once the grace has passed.
func TestACommandThatIgnoresTheRequestIsKilledAfterTheGrace(t *testing.T) {
	t.Parallel()

	limit, grace := 3*time.Second, 2*time.Second
	started := time.Now()
	result, err := OSProcessRunner{}.Run(context.Background(), Command{
		Name: "sh",
		// An ignored signal stays ignored in the sleep the shell starts, and the
		// sleep ends by itself after a minute, however the test ends.
		Args:      []string{"-c", `trap '' TERM; echo "group $$"; sleep 60`},
		Timeout:   limit,
		StopGrace: grace,
	}, nil)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	took := time.Since(started)
	group, err := strconv.Atoi(strings.TrimPrefix(strings.TrimSpace(result.Stdout), "group "))
	if err != nil {
		t.Fatalf("stdout %q names no process group, so the script never said it was ready", result.Stdout)
	}
	if result.Status != ProcessTimedOut {
		t.Fatalf("Run() status = %s, want timed out", result.Status)
	}
	if took < limit+grace {
		t.Fatalf("Run() took %s, under its %s limit and %s grace, so the command was killed without being given the grace", took, limit, grace)
	}
	if took >= limit+grace+40*time.Second {
		t.Fatalf("Run() took %s, so the command was not killed once the grace had passed", took)
	}
	// A member this test started could always be signalled, so a group that is
	// refused rather than missing is a number some other process now has, which
	// the sandbox a test may run in does not let it see.
	deadline := time.Now().Add(10 * time.Second)
	for {
		err := syscall.Kill(-group, 0)
		if errors.Is(err, syscall.ESRCH) || errors.Is(err, syscall.EPERM) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("process group %d still has a member after the command ended (%v)", group, err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// Cancelling the caller's context asks too, the same way the limit does. The
// context is cancelled once the script says it is ready, never on a timer.
func TestACommandGivenAStopGraceIsAskedToStopWhenItsCallerCancels(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result, err := OSProcessRunner{}.Run(ctx, Command{
		Name:      "sh",
		Args:      []string{"-c", `trap 'echo asked; exit 0' TERM; echo ready; i=0; while [ $i -lt 600 ]; do sleep 0.1; i=$((i+1)); done`},
		Timeout:   5 * time.Minute,
		StopGrace: 2 * time.Minute,
	}, func(output Output) {
		if output.Stream == StreamStdout && output.Text == "ready" {
			cancel()
		}
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.Status != ProcessCancelled || !strings.Contains(result.Stdout, "asked") {
		t.Fatalf("Run() = status %s stdout %q, want cancelled after the command was asked to stop", result.Status, result.Stdout)
	}
}
