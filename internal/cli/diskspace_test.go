package cli

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/timemachine"
)

// tmutilStandIn answers for tmutil with what the test gives it, and remembers
// what it was asked.
type tmutilStandIn struct {
	result execution.ProcessResult
	asked  [][]string
}

func (s *tmutilStandIn) Run(_ context.Context, command execution.Command, _ execution.OutputObserver) (execution.ProcessResult, error) {
	s.asked = append(s.asked, append([]string{command.Name}, command.Args...))
	return s.result, nil
}

// The status reading's snapshot reader says how many local snapshots the disk
// has and the oldest's date from tmutil listlocalsnapshotdates, says no size,
// and says why where tmutil refuses.
func TestLocalSnapshotReaderSaysWhatTmutilLists(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	runner := &tmutilStandIn{result: execution.ProcessResult{Status: execution.ProcessSucceeded,
		Stdout: "Snapshot dates for all disks:\n2026-12-25-080011\n2026-12-24-130000\n"}}
	reader := localSnapshotReader{tool: timemachine.Tool{Runner: runner, LookPath: func(string) (string, error) { return "/usr/bin/tmutil", nil }}}
	said := reader.LocalSnapshots(folder)
	if !strings.Contains(said, "has 2 local snapshots, the oldest from 13:00 ") || !strings.Contains(said, "December 24, 2026") {
		t.Fatalf("LocalSnapshots = %q", said)
	}
	if strings.Contains(said, "GB") {
		t.Errorf("LocalSnapshots = %q, says a size tmutil does not report", said)
	}
	if len(runner.asked) != 1 || runner.asked[0][1] != "listlocalsnapshotdates" {
		t.Fatalf("asked %q, want one listlocalsnapshotdates", runner.asked)
	}

	runner.result = execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 1, Stderr: "Operation not permitted\n"}
	if said := reader.LocalSnapshots(folder); !strings.Contains(said, "could not be read: tmutil listlocalsnapshotdates refused: Operation not permitted") {
		t.Fatalf("on a refusal LocalSnapshots = %q", said)
	}
}

// Where the machine has no tmutil, the reader says nothing and runs nothing.
func TestLocalSnapshotReaderSaysNothingWithoutTmutil(t *testing.T) {
	t.Parallel()
	runner := &tmutilStandIn{}
	reader := localSnapshotReader{tool: timemachine.Tool{Runner: runner, LookPath: func(string) (string, error) { return "", errors.New("not found") }}}
	if said := reader.LocalSnapshots(t.TempDir()); said != "" || len(runner.asked) != 0 {
		t.Fatalf("LocalSnapshots = %q, asked %q; want nothing", said, runner.asked)
	}
}
