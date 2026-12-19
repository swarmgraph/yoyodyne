package gitworktree

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// slowedQueueRepository is queueRepository with a tree whose first checkout
// cannot finish: every file under slow/ passes through a filter that, until
// runner.released exists, writes runner.started and waits longer than any test
// here runs. runner ends that checkout there, and every later checkout's filter
// passes its files straight through. The filter starts no process once it has
// written started, replacing itself with the wait instead: on macOS a process
// being started at the instant its group is killed can be missed by the kill,
// and a wait missed that way holds the add's output open, so the add is not
// seen to end until the wait does.
func slowedQueueRepository(t *testing.T, runner *firstCheckoutCut) (repository, head string) {
	t.Helper()
	repository, head = queueRepository(t)
	writeFile(t, repository, ".gitattributes", "slow/* filter=slow\n")
	for index := 0; index < 20; index++ {
		writeFile(t, repository, fmt.Sprintf("slow/file-%02d.txt", index), "slowly written\n")
	}
	runGit(t, repository, "add", "--all")
	runGit(t, repository, "commit", "-m", "a tree that is slow to check out")
	marks := t.TempDir()
	runner.started, runner.released = filepath.Join(marks, "started"), filepath.Join(marks, "released")
	runGit(t, repository, "config", "filter.slow.smudge",
		fmt.Sprintf("[ -e '%s' ] && exec cat; : > '%s'; exec sleep 300", runner.released, runner.started))
	runGit(t, repository, "config", "filter.slow.clean", "cat")
	return repository, head
}

// firstCheckoutCut ends the first `git worktree add` it is handed as a loaded
// machine ends one at its time limit, and leaves every later add, and every
// other command, on the limit the manager gave it. It keeps the limit the
// manager gave each add.
//
// Where the add is ended is fixed rather than timed: once the checkout has
// begun writing the tree, which the filter slowedQueueRepository sets up marks
// by writing started. The add is then reported exactly as its time limit would
// report it. A limit measured on the clock would land wherever the machine's
// load put Git's start-up, and so would test a different stop on every run.
type firstCheckoutCut struct {
	delegate execution.ProcessRunner
	started  string
	released string

	mu     sync.Mutex
	limits []time.Duration
}

func (r *firstCheckoutCut) Run(ctx context.Context, command execution.Command, observer execution.OutputObserver) (execution.ProcessResult, error) {
	if !containsArguments(command.Args, "worktree", "add") {
		return r.delegate.Run(ctx, command, observer)
	}
	r.mu.Lock()
	r.limits = append(r.limits, command.Timeout)
	first := len(r.limits) == 1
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

func (r *firstCheckoutCut) addLimits() []time.Duration {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]time.Duration(nil), r.limits...)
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

// A candidate checkout stopped at its time limit is said in plain words — the
// limit and how far it got — and is removed at once, registration and all, so
// the very next attempt builds the candidate. The limit is the one a run's
// worktree creation gets, sized for the whole tree, and a retry's is doubled.
func TestACandidateCheckoutStoppedAtItsLimitIsClearedAndBuiltOnTheNextAttempt(t *testing.T) {
	t.Parallel()

	runner := &firstCheckoutCut{delegate: execution.OSProcessRunner{}}
	repository, head := slowedQueueRepository(t, runner)
	manager, err := New(Options{
		Runner:         runner,
		RepositoryRoot: repository,
		WorktreeRoot:   filepath.Join(t.TempDir(), "worktrees"),
		Timeout:        testGitBudget,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	ctx := context.Background()
	request := QueueCandidateRequest{Entry: testQueueEntry, TargetBranch: "main", Heads: []string{head}}

	_, err = manager.BuildQueueCandidate(ctx, request)
	var stopped *QueueCheckoutStopped
	if !errors.As(err, &stopped) || !errors.Is(err, ErrCheckoutKilled) || !QueueCheckoutRetryable(err) {
		t.Fatalf("BuildQueueCandidate() error = %v, want the checkout reported as stopped at its time limit", err)
	}
	// The runner here ended the add short of the limit the manager gave it, so
	// the limit named is the one the manager gave, which is the one a real stop
	// happens at.
	if limits := runner.addLimits(); len(limits) != 1 || stopped.Limit != limits[0] ||
		!strings.Contains(err.Error(), "stopped at its time limit of "+limits[0].Round(time.Second).String()) {
		t.Fatalf("BuildQueueCandidate() error = %q, want the limit %v the checkout ran under named", err, limits)
	}
	if !strings.Contains(err.Error(), "files written") && !strings.Contains(err.Error(), "before Git reported writing any of it") {
		t.Fatalf("BuildQueueCandidate() error = %q, want how far the checkout got", err)
	}
	if strings.Contains(err.Error(), "exit code") || strings.Contains(err.Error(), "Updating files") {
		t.Fatalf("BuildQueueCandidate() error = %q, want the harness's own sentence rather than the runner's exit code or Git's progress meter", err)
	}
	path := filepath.Join(manager.worktreeRoot, queueCandidateDirectoryName(testQueueEntry))
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("Lstat() = %v, want the half-made checkout removed", err)
	}
	if listing := gitLine(t, repository, "worktree", "list", "--porcelain"); strings.Contains(listing, path) {
		t.Fatalf("worktree list = %q, want the half-made checkout's registration removed with it", listing)
	}

	candidate, err := manager.BuildQueueCandidate(WithQueueCheckoutRetry(ctx, 1), request)
	if err != nil {
		t.Fatalf("BuildQueueCandidate() on the retry error = %v, want the candidate built", err)
	}
	if candidate.Path != path || readFile(t, candidate.Path, "change.txt") != "the change\n" || readFile(t, candidate.Path, "slow/file-19.txt") != "slowly written\n" {
		t.Fatalf("candidate = %#v, want the whole tree with the change merged onto it", candidate)
	}

	files, counted, err := manager.checkoutFiles(ctx, candidate.BaseCommit)
	if err != nil || !counted {
		t.Fatalf("checkoutFiles() = %d, %t, %v", files, counted, err)
	}
	first := testGitBudget + time.Duration(files)*checkoutFileBudget
	if limits := runner.addLimits(); len(limits) != 2 || limits[0] != first || limits[1] != 2*first {
		t.Fatalf("checkout limits = %v, want %s for the whole tree of %d files and then twice that for the retry", limits, first, files)
	}
}

// What Git reported of a checkout's progress is read back as how far it got,
// from the last report rather than the first.
func TestCheckoutProgressIsTheLastReportGitMade(t *testing.T) {
	t.Parallel()

	written, total, ok := checkoutProgress("Preparing worktree (detached HEAD 1234567)\nUpdating files:   0% (1/2671)\rUpdating files:   1% (37/2671)\r")
	if !ok || written != 37 || total != 2671 {
		t.Fatalf("checkoutProgress() = %d, %d, %t; want 37 of 2671", written, total, ok)
	}
	if _, _, ok := checkoutProgress("Preparing worktree (detached HEAD 1234567)\n"); ok {
		t.Fatal("checkoutProgress() read progress from output that reported none")
	}
	stopped := &QueueCheckoutStopped{Limit: 2*time.Minute + 43*time.Second, Files: 2671, Counted: true, Written: 37, Total: 2671}
	if got, want := stopped.Error(), "the checkout was stopped at its time limit of 2m43s, 1% of the way through (37 of 2671 files written)"; got != want {
		t.Fatalf("Error() = %q, want %q", got, want)
	}
}

// A retry's limit doubles up to its cap on doublings, and a manager left to
// the default never has a doubled limit above the retry cap, nor below what
// its first attempt got.
func TestARetriedCandidateCheckoutGetsALongerLimit(t *testing.T) {
	t.Parallel()

	named := &Manager{timeout: time.Minute}
	first := named.queueCheckoutTimeout(100, true, 0)
	if want := time.Minute + 100*checkoutFileBudget; first != want {
		t.Fatalf("first limit = %s, want %s", first, want)
	}
	for retry, want := range []time.Duration{first, 2 * first, 4 * first, 4 * first} {
		if got := named.queueCheckoutTimeout(100, true, retry); got != want {
			t.Fatalf("limit on retry %d = %s, want %s", retry, got, want)
		}
	}
	unnamed := &Manager{}
	base := unnamed.queueCheckoutTimeout(1_000_000, true, 0)
	if got := unnamed.queueCheckoutTimeout(1_000_000, true, 2); got < base || (got > maxQueueCheckoutRetryLimit && got != base) {
		t.Fatalf("doubled limit = %s with a first limit of %s, want it capped at %s but never below the first", got, base, maxQueueCheckoutRetryLimit)
	}
}

// An add killed before it wrote the checkout's .git file leaves a registration
// `git worktree remove` cannot find by the path and `git worktree prune` skips
// while it is locked as initializing. Removing the checkout clears it too, so
// the next add at the same path is not refused over it.
func TestRemovingACheckoutClearsTheRegistrationOfAnAddKilledBeforeItsGitFile(t *testing.T) {
	t.Parallel()

	repository, head := queueRepository(t)
	manager, err := New(Options{
		Runner:         execution.OSProcessRunner{},
		RepositoryRoot: repository,
		WorktreeRoot:   filepath.Join(t.TempDir(), "worktrees"),
		Timeout:        testGitBudget,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	path := filepath.Join(manager.worktreeRoot, queueCandidateDirectoryName(testQueueEntry))
	runGit(t, repository, "worktree", "add", "--detach", path, head)
	// Put the entry back the way a kill early in the add leaves it: still
	// locked as initializing, no index, HEAD not yet written, and no .git file
	// in the checkout.
	entry := strings.TrimSpace(gitLine(t, path, "rev-parse", "--absolute-git-dir"))
	for _, name := range []string{"index", "HEAD"} {
		if err := os.Remove(filepath.Join(entry, name)); err != nil {
			t.Fatalf("Remove(%s) error = %v", name, err)
		}
	}
	if err := os.WriteFile(filepath.Join(entry, "HEAD"), nil, 0o644); err != nil {
		t.Fatalf("WriteFile(HEAD) error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(entry, "locked"), []byte("initializing\n"), 0o644); err != nil {
		t.Fatalf("WriteFile(locked) error = %v", err)
	}
	if err := os.Remove(filepath.Join(path, ".git")); err != nil {
		t.Fatalf("Remove(.git) error = %v", err)
	}

	ctx, lease, err := manager.leaseRegistry(context.Background())
	if err != nil {
		t.Fatalf("leaseRegistry() error = %v", err)
	}
	removeErr := manager.removeCheckout(ctx, path)
	_ = lease.release()
	if removeErr != nil {
		t.Fatalf("removeCheckout() error = %v", removeErr)
	}
	if _, err := os.Lstat(entry); !os.IsNotExist(err) {
		t.Fatalf("Lstat(%s) = %v, want the killed add's registration removed", entry, err)
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("Lstat(%s) = %v, want the half-made checkout removed", path, err)
	}
	runGit(t, repository, "worktree", "add", "--detach", path, head)
}

// A `git worktree add` killed at its time limit leaves its registration as far
// as it got, and how far that is depends on the instant the kill lands. An add
// killed before it wrote gitdir leaves an entry that names no path — an empty
// directory, or one holding only its lock — and one killed while it wrote
// commondir leaves that file empty, which every command that walks the
// registrations then dies over. Removing the checkout clears each of them, so
// the add asked for again is made under the checkout's own name rather than a
// numbered one beside a registration nobody clears.
func TestRemovingACheckoutClearsTheRegistrationAKilledAddLeftAtAnyPoint(t *testing.T) {
	t.Parallel()

	shapes := []struct {
		name string
		// leave puts the entry back the way the kill left it, from a finished
		// add of the checkout.
		leave func(t *testing.T, entry, path string)
	}{
		{"an empty registration", func(t *testing.T, entry, path string) {
			emptyRegistration(t, entry)
			removeTestFile(t, filepath.Join(path, ".git"))
		}},
		{"a registration holding only its lock", func(t *testing.T, entry, path string) {
			emptyRegistration(t, entry)
			writeTestFile(t, filepath.Join(entry, "locked"), "initializing")
			removeTestFile(t, filepath.Join(path, ".git"))
		}},
		{"a registration whose commondir was never written", func(t *testing.T, entry, path string) {
			removeTestFile(t, filepath.Join(entry, "index"))
			removeTestFile(t, filepath.Join(entry, "HEAD"))
			writeTestFile(t, filepath.Join(entry, "commondir"), "")
			writeTestFile(t, filepath.Join(entry, "locked"), "initializing\n")
		}},
	}
	for _, shape := range shapes {
		t.Run(shape.name, func(t *testing.T) {
			t.Parallel()

			repository, head := queueRepository(t)
			manager, err := New(Options{
				Runner:         execution.OSProcessRunner{},
				RepositoryRoot: repository,
				WorktreeRoot:   filepath.Join(t.TempDir(), "worktrees"),
				Timeout:        testGitBudget,
			})
			if err != nil {
				t.Fatalf("New() error = %v", err)
			}
			path := filepath.Join(manager.worktreeRoot, queueCandidateDirectoryName(testQueueEntry))
			runGit(t, repository, "worktree", "add", "--detach", path, head)
			entry := strings.TrimSpace(gitLine(t, path, "rev-parse", "--absolute-git-dir"))
			shape.leave(t, entry, path)

			ctx, lease, err := manager.leaseRegistry(context.Background())
			if err != nil {
				t.Fatalf("leaseRegistry() error = %v", err)
			}
			removeErr := manager.removeCheckout(ctx, path)
			_ = lease.release()
			if removeErr != nil {
				t.Fatalf("removeCheckout() error = %v", removeErr)
			}
			if _, err := os.Lstat(entry); !os.IsNotExist(err) {
				t.Fatalf("Lstat(%s) = %v, want the killed add's registration removed", entry, err)
			}
			if _, err := os.Lstat(path); !os.IsNotExist(err) {
				t.Fatalf("Lstat(%s) = %v, want the half-made checkout removed", path, err)
			}
			runGit(t, repository, "worktree", "add", "--detach", path, head)
			if again := strings.TrimSpace(gitLine(t, path, "rev-parse", "--absolute-git-dir")); again != entry {
				t.Fatalf("the add asked for again registered %s, want the checkout's own name %s", again, entry)
			}
		})
	}
}

// emptyRegistration removes every file from a registration, leaving the
// directory an add makes first.
func emptyRegistration(t *testing.T, entry string) {
	t.Helper()
	files, err := os.ReadDir(entry)
	if err != nil {
		t.Fatalf("ReadDir(%s) error = %v", entry, err)
	}
	for _, file := range files {
		if err := os.RemoveAll(filepath.Join(entry, file.Name())); err != nil {
			t.Fatalf("RemoveAll(%s) error = %v", file.Name(), err)
		}
	}
}

func removeTestFile(t *testing.T, path string) {
	t.Helper()
	if err := os.Remove(path); err != nil {
		t.Fatalf("Remove(%s) error = %v", path, err)
	}
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile(%s) error = %v", path, err)
	}
}
