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

// A command given a stop grace is asked to stop at its limit rather than
// killed, so a yoyo command hosting a run can end the sessions it started and
// say so before it exits.
func TestACommandGivenAStopGraceIsAskedToStopAtItsLimit(t *testing.T) {
	t.Parallel()

	started := time.Now()
	result, err := OSProcessRunner{}.Run(context.Background(), Command{
		Name: "sh",
		// The loop ends by itself after thirty seconds, however the test ends.
		Args:      []string{"-c", `trap 'echo asked; exit 0' TERM; echo ready; i=0; while [ $i -lt 300 ]; do sleep 0.1; i=$((i+1)); done`},
		Timeout:   300 * time.Millisecond,
		StopGrace: 20 * time.Second,
	}, nil)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.Status != ProcessTimedOut {
		t.Fatalf("Run() status = %s, want timed out", result.Status)
	}
	if !strings.Contains(result.Stdout, "asked") {
		t.Fatalf("Run() stdout = %q, want the command to have been asked to stop and to have answered", result.Stdout)
	}
	if took := time.Since(started); took >= 10*time.Second {
		t.Fatalf("Run() took %s, so the command was not asked to stop at its limit but waited out the grace", took)
	}
}

// A command that does not answer the request is killed, with everything in
// its group, once the grace has passed.
func TestACommandThatIgnoresTheRequestIsKilledAfterTheGrace(t *testing.T) {
	t.Parallel()

	grace := 700 * time.Millisecond
	started := time.Now()
	result, err := OSProcessRunner{}.Run(context.Background(), Command{
		Name:      "sh",
		Args:      []string{"-c", `trap '' TERM; echo "group $$"; sleep 30`},
		Timeout:   200 * time.Millisecond,
		StopGrace: grace,
	}, nil)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	took := time.Since(started)
	if result.Status != ProcessTimedOut {
		t.Fatalf("Run() status = %s, want timed out", result.Status)
	}
	if took < grace {
		t.Fatalf("Run() took %s, under the %s grace, so the command was killed without being given it", took, grace)
	}
	if took >= 15*time.Second {
		t.Fatalf("Run() took %s, so the command was not killed once the grace had passed", took)
	}
	group, err := strconv.Atoi(strings.TrimPrefix(strings.TrimSpace(result.Stdout), "group "))
	if err != nil {
		t.Fatalf("stdout %q names no process group", result.Stdout)
	}
	if err := syscall.Kill(-group, 0); !errors.Is(err, syscall.ESRCH) {
		t.Fatalf("process group %d still has a member after the command ended (%v)", group, err)
	}
}

// Cancelling the caller's context asks too, the same way the limit does.
func TestACommandGivenAStopGraceIsAskedToStopWhenItsCallerCancels(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(300*time.Millisecond, cancel)
	result, err := OSProcessRunner{}.Run(ctx, Command{
		Name:      "sh",
		Args:      []string{"-c", `trap 'echo asked; exit 0' TERM; i=0; while [ $i -lt 300 ]; do sleep 0.1; i=$((i+1)); done`},
		Timeout:   time.Minute,
		StopGrace: 20 * time.Second,
	}, nil)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.Status != ProcessCancelled || !strings.Contains(result.Stdout, "asked") {
		t.Fatalf("Run() = status %s stdout %q, want cancelled after the command was asked to stop", result.Status, result.Stdout)
	}
}
