package mergequeuetests

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/testharness"
)

// slowFirstCheckout ends the first `git worktree add` it is handed as a loaded
// machine ends one at its time limit, and leaves every later add and every
// other command on the limit the manager gave it.
//
// Where the add is ended is fixed rather than timed. The tree it checks out
// passes every file under slow/ through a filter (holdFirstCheckout) that, on
// the first add, marks that the checkout has begun writing files and then
// waits; this runner waits for that mark and ends the add there, reporting it
// exactly as the time limit would. A limit measured on the clock would land
// wherever the machine's load put Git's start-up, and so would test a
// different stop on every run.
type slowFirstCheckout struct {
	delegate execution.ProcessRunner
	// started is the file the filter writes once the first add is writing the
	// tree, and released the one this runner writes once that add has ended,
	// which lets every later add's filter pass its file straight through.
	started  string
	released string

	mu   sync.Mutex
	adds int
}

func (r *slowFirstCheckout) Run(ctx context.Context, command execution.Command, observer execution.OutputObserver) (execution.ProcessResult, error) {
	if index := slices.Index(command.Args, "worktree"); index < 0 || index+1 >= len(command.Args) || command.Args[index+1] != "add" {
		return r.delegate.Run(ctx, command, observer)
	}
	r.mu.Lock()
	r.adds++
	first := r.adds == 1
	r.mu.Unlock()
	if !first {
		return r.delegate.Run(ctx, command, observer)
	}
	limited := &stoppedAtItsLimit{Context: ctx, done: make(chan struct{})}
	finished := make(chan struct{})
	go limited.endOnceWriting(r.started, finished)
	result, err := r.delegate.Run(limited, command, observer)
	close(finished)
	if writeErr := os.WriteFile(r.released, nil, 0o644); writeErr != nil && err == nil {
		err = writeErr
	}
	return result, err
}

func (r *slowFirstCheckout) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.adds
}

// stoppedAtItsLimit is a command's context that ends once the checkout has
// begun writing the tree, and then reads as a deadline that passed, which is
// what the process runner reports a command stopped at its time limit by.
type stoppedAtItsLimit struct {
	context.Context
	done chan struct{}
	once sync.Once
}

func (c *stoppedAtItsLimit) Done() <-chan struct{} { return c.done }

func (c *stoppedAtItsLimit) Err() error {
	select {
	case <-c.done:
		if err := c.Context.Err(); err != nil {
			return err
		}
		return context.DeadlineExceeded
	default:
		return nil
	}
}

// endOnceWriting ends the context when the started file appears or the caller's
// own context ends, and stops looking once the command has finished.
func (c *stoppedAtItsLimit) endOnceWriting(started string, finished <-chan struct{}) {
	end := func() { c.once.Do(func() { close(c.done) }) }
	for {
		if _, err := os.Stat(started); err == nil {
			end()
			return
		}
		select {
		case <-finished:
			return
		case <-c.Context.Done():
			end()
			return
		case <-time.After(5 * time.Millisecond):
		}
	}
}

// holdFirstCheckout is the smudge filter for slow/: until released exists it
// writes started and waits, longer than any test here runs, for the add it is
// part of to be ended; after that it passes the file through. It starts no
// process once it has written started, replacing itself with the wait instead:
// on macOS a process being started at the instant its group is killed can be
// missed by the kill, and a wait missed that way holds the add's output open,
// so the add is not seen to end until the wait does.
func holdFirstCheckout(started, released string) string {
	return fmt.Sprintf("[ -e '%s' ] && exec cat; : > '%s'; exec sleep 300", released, started)
}

// A candidate checkout cut off at its time limit is cleared and asked for again
// within the same call, so the candidate is built and its checks run without
// waiting for the queue's next round, and the cut-off is said in plain words on
// the outcome rather than charged to the change.
func TestACandidateCheckoutCutOffByItsLimitIsRetriedAndItsChecksStartInTheSamePass(t *testing.T) {
	t.Parallel()

	f := testharness.NewQueueFixture(t)
	// The target's tree is slow to check out: every file under slow/ passes
	// through a filter that holds the first checkout until it is ended.
	testharness.WriteQueueFile(t, f.Repository, ".gitattributes", "slow/* filter=slow\n")
	for index := 0; index < 20; index++ {
		testharness.WriteQueueFile(t, f.Repository, fmt.Sprintf("slow/file-%02d.txt", index), "slowly written\n")
	}
	testharness.RunPipelineGit(t, f.Repository, "add", "--all")
	testharness.RunPipelineGit(t, f.Repository, "commit", "-m", "a tree that is slow to check out")
	marks := t.TempDir()
	runner := &slowFirstCheckout{delegate: execution.OSProcessRunner{}, started: filepath.Join(marks, "started"), released: filepath.Join(marks, "released")}
	testharness.RunPipelineGit(t, f.Repository, "config", "filter.slow.smudge", holdFirstCheckout(runner.started, runner.released))
	testharness.RunPipelineGit(t, f.Repository, "config", "filter.slow.clean", "cat")
	candidates, err := gitworktree.New(gitworktree.Options{
		Runner:         runner,
		RepositoryRoot: f.Repository,
		WorktreeRoot:   filepath.Join(t.TempDir(), "queue"),
		Timeout:        testharness.TestGitBudget,
	})
	if err != nil {
		t.Fatalf("gitworktree.New() error = %v", err)
	}
	f.Worker.Candidates = candidates

	verification, err := f.Work()
	if err != nil {
		t.Fatalf("Work() error = %v, want the cut-off checkout retried and the candidate verified", err)
	}
	if !verification.Verified || verification.Generation.Number != 1 || verification.Generation.CheckRun == nil {
		t.Fatalf("Work() = %#v, want the first generation built and verified in this call", verification)
	}
	if runner.count() != 2 {
		t.Fatalf("checkout asked for %d times, want the cut-off one and its retry", runner.count())
	}
	if f.Checks.Calls() != 1 || f.Checks.Directory() != verification.Generation.Checkout {
		t.Fatalf("checks ran %d times in %s, want once in the retried checkout %s", f.Checks.Calls(), f.Checks.Directory(), verification.Generation.Checkout)
	}
	if testharness.ReadQueueFile(t, verification.Generation.Checkout, "slow/file-19.txt") != "slowly written\n" {
		t.Fatal("the retried checkout does not hold the whole tree")
	}
	if len(verification.CheckoutRetries) != 1 {
		t.Fatalf("checkout retries = %q, want the one cut-off said", verification.CheckoutRetries)
	}
	said := verification.CheckoutRetries[0]
	if !strings.Contains(said, "attempt 1 of 3") || !strings.Contains(said, "stopped at its time limit of") ||
		!strings.Contains(said, "removed and tried again at once") || strings.Contains(said, "exit code") {
		t.Fatalf("checkout retry said %q, want the attempt, the time limit, and that it was removed and tried again", said)
	}
}
