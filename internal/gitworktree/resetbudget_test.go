package gitworktree

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// conflictedWorktree is a worktree whose change conflicts with a target that
// carries files extra files, with the replay already refused, so
// ReplayForRepair has a change to move.
func conflictedWorktree(t *testing.T, runner execution.ProcessRunner, files int) (*Manager, Worktree, string) {
	t.Helper()
	repository := newRepository(t)
	manager, err := New(Options{
		Runner:         runner,
		RepositoryRoot: repository,
		WorktreeRoot:   filepath.Join(t.TempDir(), "worktrees"),
		Timeout:        testGitBudget,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	worktree, err := manager.Create(context.Background(), CreateRequest{
		RunID: testRunID, WorkItemID: "yoyodyne-reset", BaseRef: "main", TargetBranch: "main",
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	writeFile(t, worktree.Path, "README.txt", "this run's answer\n")
	writeFile(t, repository, "README.txt", "somebody else's answer\n")
	for index := 0; index < files; index++ {
		writeFile(t, repository, fmt.Sprintf("target/file-%03d.txt", index), "content\n")
	}
	runGit(t, repository, "add", "--all")
	runGit(t, repository, "commit", "-m", "conflicting target change with a tree to write")
	target := gitLine(t, repository, "rev-parse", "refs/heads/main")
	refused, err := manager.RebaseOntoTarget(context.Background(), worktree, "")
	if !errors.Is(err, ErrRebaseConflict) {
		t.Fatalf("RebaseOntoTarget() error = %v, want ErrRebaseConflict", err)
	}
	worktree.HarnessCommit = refused.HeadCommit
	return manager, worktree, target
}

// The hard reset that puts a change onto the target writes out every file the
// target changed, so it is given the time a checkout of the target is given
// rather than a plain Git command's: a reset held to the plain figure was killed
// with exit -1 while bringing a change level with main.
func TestTheResetOntoTheTargetIsGivenACheckoutsTimePerFile(t *testing.T) {
	t.Parallel()

	runner := &recordingProcessRunner{delegate: execution.OSProcessRunner{}}
	manager, worktree, target := conflictedWorktree(t, runner, 200)
	runner.bounds = nil

	if _, err := manager.ReplayForRepair(context.Background(), worktree, ""); err != nil {
		t.Fatalf("ReplayForRepair() error = %v", err)
	}
	files, counted, err := manager.checkoutFiles(context.Background(), target)
	if err != nil || !counted {
		t.Fatalf("checkoutFiles() = %d, %v, %v; want the target's tree counted", files, counted, err)
	}
	var reset, plain time.Duration
	for _, command := range runner.bounds {
		switch {
		case containsArguments(command.Args, "reset", "--hard") && command.Args[len(command.Args)-1] == target:
			reset = command.Timeout
		case containsArguments(command.Args, "cherry-pick", "--no-commit"):
			plain = command.Timeout
		}
	}
	if reset == 0 || plain == 0 {
		t.Fatalf("reset bound = %s, apply bound = %s; want both recorded", reset, plain)
	}
	if want := testGitBudget + time.Duration(files)*checkoutFileBudget; reset != want {
		t.Fatalf("reset bound = %s, want %s: the named budget plus %d file(s) at a checkout's rate", reset, want, files)
	}
	if reset <= plain {
		t.Fatalf("reset bound = %s, apply bound = %s; want the reset given more than a plain command", reset, plain)
	}
}

// endingRunner ends the hard reset as told rather than running it, and runs
// every other command.
type endingRunner struct {
	delegate execution.ProcessRunner
	result   execution.ProcessResult
	before   func()
}

func (r *endingRunner) Run(ctx context.Context, command execution.Command, observer execution.OutputObserver) (execution.ProcessResult, error) {
	if r.before != nil && containsArguments(command.Args, "reset", "--hard") {
		r.before()
		return r.result, nil
	}
	return r.delegate.Run(ctx, command, observer)
}

// A move whose Git step ends without succeeding says how it ended, never only
// exit -1: what Git wrote where it wrote something, and what cut it off where
// something did.
func TestAMoveOntoTheTargetThatFailsSaysHowItsGitStepEnded(t *testing.T) {
	t.Parallel()

	t.Run("Git refused", func(t *testing.T) {
		t.Parallel()
		runner := &endingRunner{delegate: execution.OSProcessRunner{}}
		manager, worktree, _ := conflictedWorktree(t, runner, 1)
		runner.result = execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 128, Stderr: "fatal: unable to write new index file\n"}
		runner.before = func() {}
		_, err := manager.ReplayForRepair(context.Background(), worktree, "")
		if err == nil || !strings.Contains(err.Error(), "exit code 128: fatal: unable to write new index file") {
			t.Fatalf("ReplayForRepair() error = %v, want Git's exit code and its own words", err)
		}
	})

	t.Run("cut off by a restart", func(t *testing.T) {
		t.Parallel()
		runner := &endingRunner{delegate: execution.OSProcessRunner{}}
		manager, worktree, _ := conflictedWorktree(t, runner, 1)
		ctx, cancel := context.WithCancelCause(context.Background())
		defer cancel(nil)
		runner.result = execution.ProcessResult{Status: execution.ProcessCancelled, ExitCode: -1}
		runner.before = func() { cancel(errors.New("the watch session restarted into a new build")) }
		_, err := manager.ReplayForRepair(ctx, worktree, "")
		if err == nil {
			t.Fatal("ReplayForRepair() cut off succeeded")
		}
		for _, want := range []string{"exit code -1", "writing nothing to its error output", "cut off before it finished: the watch session restarted into a new build"} {
			if !strings.Contains(err.Error(), want) {
				t.Fatalf("ReplayForRepair() error = %v, want it to say %q", err, want)
			}
		}
	})

	t.Run("ended at its time limit", func(t *testing.T) {
		t.Parallel()
		runner := &endingRunner{delegate: execution.OSProcessRunner{}}
		manager, worktree, _ := conflictedWorktree(t, runner, 1)
		runner.result = execution.ProcessResult{Status: execution.ProcessTimedOut, ExitCode: -1}
		runner.before = func() {}
		_, err := manager.ReplayForRepair(context.Background(), worktree, "")
		if err == nil || !strings.Contains(err.Error(), "the harness ended it because it was still running at its time limit of") {
			t.Fatalf("ReplayForRepair() error = %v, want the time limit named", err)
		}
	})
}
