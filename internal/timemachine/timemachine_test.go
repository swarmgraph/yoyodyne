package timemachine

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// standIn answers for tmutil with whatever the test says, and remembers what
// it was asked.
type standIn struct {
	result execution.ProcessResult
	asked  [][]string
}

func (s *standIn) Run(_ context.Context, command execution.Command, _ execution.OutputObserver) (execution.ProcessResult, error) {
	s.asked = append(s.asked, append([]string{command.Name}, command.Args...))
	return s.result, nil
}

func toolWith(result execution.ProcessResult) (Tool, *standIn) {
	runner := &standIn{result: result}
	return Tool{Runner: runner, LookPath: func(string) (string, error) { return "/usr/bin/tmutil", nil }}, runner
}

func TestExcludedReadsTmutilsAnswer(t *testing.T) {
	t.Parallel()
	for output, want := range map[string]bool{
		"[Excluded]    /state/scratch\n": true,
		"[Included]    /state/scratch\n": false,
	} {
		tool, runner := toolWith(execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: output})
		got, err := tool.Excluded(context.Background(), "/state/scratch")
		if err != nil || got != want {
			t.Errorf("Excluded() with %q = %v, %v; want %v", output, got, err, want)
		}
		if asked := strings.Join(runner.asked[0], " "); asked != "/usr/bin/tmutil isexcluded /state/scratch" {
			t.Errorf("asked %q", asked)
		}
	}
	tool, _ := toolWith(execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: "something else\n"})
	if _, err := tool.Excluded(context.Background(), "/state/scratch"); err == nil {
		t.Error("Excluded() read an answer that says neither excluded nor included")
	}
}

func TestAnExclusionTmutilRefusesSaysWhatItSaid(t *testing.T) {
	t.Parallel()
	tool, runner := toolWith(execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 1, Stderr: "Error (100002): Operation not permitted\n"})
	err := tool.Exclude(context.Background(), "/state/cache")
	if err == nil || !strings.Contains(err.Error(), "Operation not permitted") {
		t.Fatalf("Exclude() error = %v, want tmutil's own words", err)
	}
	if asked := strings.Join(runner.asked[0], " "); asked != "/usr/bin/tmutil addexclusion /state/cache" {
		t.Errorf("asked %q, want the form that needs no administrator password", asked)
	}
}

func TestLocalSnapshotsCountsThemAndFindsTheOldest(t *testing.T) {
	t.Parallel()
	tool, runner := toolWith(execution.ProcessResult{Status: execution.ProcessSucceeded,
		Stdout: "Snapshot dates for disk /:\n2026-12-25-080011\n2026-12-24-130000\n2026-12-25-090010\n"})
	snapshots, err := tool.LocalSnapshots(context.Background(), "/")
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 12, 24, 13, 0, 0, 0, time.Local)
	if snapshots.Count != 3 || !snapshots.Oldest.Equal(want) {
		t.Fatalf("snapshots = %+v, want 3 with the oldest at %s", snapshots, want)
	}
	if asked := strings.Join(runner.asked[0], " "); asked != "/usr/bin/tmutil listlocalsnapshotdates /" {
		t.Errorf("asked %q", asked)
	}
	said := snapshots.Describe()
	if !strings.HasPrefix(said, "3 local snapshots, the oldest from 13:00 ") || !strings.HasSuffix(said, " on December 24, 2026") {
		t.Errorf("Describe() = %q", said)
	}

	none, _ := toolWith(execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: "Snapshot dates for disk /:\n"})
	if snapshots, err := none.LocalSnapshots(context.Background(), "/"); err != nil || snapshots.Count != 0 || snapshots.Describe() != "no local snapshots" {
		t.Errorf("no snapshots = %+v, %v (%q)", snapshots, err, snapshots.Describe())
	}
}

func TestWithoutTmutilNothingIsAsked(t *testing.T) {
	t.Parallel()
	runner := &standIn{}
	tool := Tool{Runner: runner, LookPath: func(string) (string, error) { return "", errors.New("not found") }}
	if _, present := tool.Present(); present {
		t.Fatal("Present() with no tmutil on the path")
	}
	if err := tool.Exclude(context.Background(), "/state/cache"); err == nil {
		t.Error("Exclude() succeeded with no tmutil")
	}
	if len(runner.asked) != 0 {
		t.Errorf("asked %v with no tmutil", runner.asked)
	}
}

func TestFoldersNameTheFactorysChurningFolders(t *testing.T) {
	t.Parallel()
	resolved := config.Resolved{Path: "/project/.yoyodyne/config.yaml"}
	resolved.Config.Product.ID = "calc"
	resolved.Config.Execution.WorktreeRoot = "../checkouts"
	if got := WorktreeRoot(resolved, "/state"); got != filepath.Clean("/checkouts") {
		t.Errorf("WorktreeRoot() = %q, want a relative root resolved against the project directory", got)
	}
	folders := Folders("/state", "/checkouts", "/tmp")
	want := []string{"/checkouts", "/state/scratch", "/state/cache", "/tmp/yoyodyne"}
	if len(folders) != len(want) {
		t.Fatalf("Folders() = %+v", folders)
	}
	for index, folder := range folders {
		if folder.Path != want[index] || folder.What == "" {
			t.Errorf("folder %d = %+v, want %s", index, folder, want[index])
		}
	}
}
