package gitworktree

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func prepareReadCheckout(t *testing.T, manager *Manager) *ReadCheckout {
	t.Helper()
	checkout, err := manager.PrepareReadCheckout(context.Background())
	if err != nil {
		t.Fatalf("PrepareReadCheckout() error = %v", err)
	}
	return checkout
}

// prepareSoleReadCheckout prepares a turn that the test means to be the only
// one holding the checkout, after every earlier turn has released it. A
// release closes the lock file, but a process another parallel test is
// starting at that moment holds a copy of every open file until it executes
// its program, so the lock can outlive the close by a moment and the turn
// would read beside a turn that has already ended: it reads where the checkout
// stands, or, where the checkout needs rebuilding, is refused because another
// turn is reading it. Such a turn is released and asked again until it holds
// the checkout alone. No deadline bounds the asking, because a loaded machine
// can keep the copy open for any length of time
// (docs/guides/developing-yoyo/what-the-checks-hold.md); a lock that is never
// let go is left to go test's own -timeout. Any other refusal fails the test
// at once.
func prepareSoleReadCheckout(t *testing.T, manager *Manager) *ReadCheckout {
	t.Helper()
	for {
		checkout, err := manager.PrepareReadCheckout(context.Background())
		switch {
		case err == nil && !checkout.Shared:
			return checkout
		case err == nil:
			releaseReadCheckout(t, checkout)
		case !strings.Contains(err.Error(), readBesideAnotherTurn):
			t.Fatalf("PrepareReadCheckout() error = %v", err)
		}
		// A pause between asks so the loop does not spin; how long it is
		// decides nothing.
		time.Sleep(10 * time.Millisecond)
	}
}

// readBesideAnotherTurn is the words shareReadCheckout refuses a checkout with
// when another turn is reading it.
const readBesideAnotherTurn = "read the architect's checkout beside another turn"

func releaseReadCheckout(t *testing.T, checkout *ReadCheckout) {
	t.Helper()
	if err := checkout.Release(); err != nil {
		t.Fatalf("Release() error = %v", err)
	}
}

func commitOnMain(t *testing.T, repository, name string) string {
	t.Helper()
	writeFile(t, repository, name, name+"\n")
	runGit(t, repository, "add", name)
	runGit(t, repository, "commit", "-m", "add "+name)
	return strings.TrimSpace(gitOutput(t, repository, "rev-parse", "HEAD"))
}

// The first turn finds no checkout and builds one: detached at main's commit,
// outside the primary checkout, holding what the commit holds.
func TestTheArchitectsCheckoutIsBuiltAtMainWhenMissing(t *testing.T) {
	t.Parallel()

	repository := newRepository(t)
	manager := newManager(t, repository, filepath.Join(t.TempDir(), "worktrees"))
	main := strings.TrimSpace(gitOutput(t, repository, "rev-parse", "HEAD"))

	checkout := prepareReadCheckout(t, manager)
	defer releaseReadCheckout(t, checkout)
	if checkout.Path != manager.ReadCheckoutPath() || filepath.Dir(checkout.Path) != manager.worktreeRoot {
		t.Fatalf("checkout at %s, want %s under the worktree root", checkout.Path, manager.ReadCheckoutPath())
	}
	if checkout.Commit != main || checkout.Branch != "main" {
		t.Fatalf("checkout at %s of %q, want main's commit %s", checkout.Commit, checkout.Branch, main)
	}
	if checkout.Repaired != "it was missing" || checkout.Shared || checkout.Previous != "" {
		t.Fatalf("checkout = %+v, want it recorded as built because it was missing", checkout)
	}
	if branch := strings.TrimSpace(gitOutput(t, checkout.Path, "rev-parse", "--abbrev-ref", "HEAD")); branch != "HEAD" {
		t.Fatalf("checkout is on branch %q, want it detached", branch)
	}
	if content := readFile(t, checkout.Path, "README.txt"); content != "test\n" {
		t.Fatalf("checkout README = %q, want the commit's content", content)
	}
}

// Between turns the checkout follows main forward, and the turn records where
// it was moved from.
func TestTheArchitectsCheckoutMovesToMainBetweenTurns(t *testing.T) {
	t.Parallel()

	repository := newRepository(t)
	manager := newManager(t, repository, filepath.Join(t.TempDir(), "worktrees"))
	first := prepareReadCheckout(t, manager)
	before := first.Commit
	releaseReadCheckout(t, first)

	again := prepareSoleReadCheckout(t, manager)
	if again.Commit != before || again.Previous != "" || again.Repaired != "" {
		t.Fatalf("checkout = %+v, want it left where it was while main has not moved", again)
	}
	releaseReadCheckout(t, again)

	after := commitOnMain(t, repository, "landed.txt")
	moved := prepareSoleReadCheckout(t, manager)
	defer releaseReadCheckout(t, moved)
	if moved.Commit != after || moved.Previous != before || moved.Repaired != "" {
		t.Fatalf("checkout = %+v, want it moved from %s to %s", moved, before, after)
	}
	if content := readFile(t, moved.Path, "landed.txt"); content != "landed.txt\n" {
		t.Fatalf("moved checkout landed.txt = %q, want main's content", content)
	}
}

// A turn that starts while another holds the checkout reads at the commit the
// other turn is reading, even though main has moved; the next turn alone
// moves it.
func TestTheArchitectsCheckoutNeverMovesDuringATurn(t *testing.T) {
	t.Parallel()

	repository := newRepository(t)
	manager := newManager(t, repository, filepath.Join(t.TempDir(), "worktrees"))
	reading := prepareReadCheckout(t, manager)
	held := reading.Commit
	after := commitOnMain(t, repository, "landed.txt")

	beside := prepareReadCheckout(t, manager)
	if !beside.Shared || beside.Commit != held || beside.Previous != "" {
		t.Fatalf("turn beside = %+v, want it to share the checkout at %s", beside, held)
	}
	if head := strings.TrimSpace(gitOutput(t, reading.Path, "rev-parse", "HEAD")); head != held {
		t.Fatalf("checkout HEAD = %s during a turn, want it unmoved at %s", head, held)
	}
	releaseReadCheckout(t, beside)
	releaseReadCheckout(t, reading)

	next := prepareSoleReadCheckout(t, manager)
	defer releaseReadCheckout(t, next)
	if next.Shared || next.Commit != after || next.Previous != held {
		t.Fatalf("next turn = %+v, want it to move the checkout to %s", next, after)
	}
}

// Anything in the checkout Git does not track at its commit — a changed file,
// a new one, or one the ignore rules hide — has it rebuilt before the next
// turn, and the reason is recorded.
func TestADirtyArchitectsCheckoutIsRebuiltClean(t *testing.T) {
	t.Parallel()

	for name, dirty := range map[string]func(t *testing.T, path string){
		"changed tracked file": func(t *testing.T, path string) { writeFile(t, path, "README.txt", "edited\n") },
		"untracked file":       func(t *testing.T, path string) { writeFile(t, path, "notes.txt", "secret\n") },
		"ignored file": func(t *testing.T, path string) {
			// The exclude file is the common directory's, outside the checkout, so
			// only the ignored file itself is in the checkout.
			exclude := strings.TrimSpace(gitOutput(t, path, "rev-parse", "--path-format=absolute", "--git-path", "info/exclude"))
			if err := os.MkdirAll(filepath.Dir(exclude), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(exclude, []byte("build.out\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			writeFile(t, path, "build.out", "artifact\n")
			if status := gitOutput(t, path, "status", "--porcelain"); status != "" {
				t.Fatalf("build.out is not ignored:\n%s", status)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repository := newRepository(t)
			manager := newManager(t, repository, filepath.Join(t.TempDir(), "worktrees"))
			first := prepareReadCheckout(t, manager)
			releaseReadCheckout(t, first)

			dirty(t, first.Path)
			repaired := prepareSoleReadCheckout(t, manager)
			defer releaseReadCheckout(t, repaired)
			if !strings.HasPrefix(repaired.Repaired, "it held changes: ") || repaired.Commit != first.Commit {
				t.Fatalf("checkout = %+v, want it rebuilt at %s because it held changes", repaired, first.Commit)
			}
			if status := gitOutput(t, repaired.Path, "status", "--porcelain", "--untracked-files=all", "--ignored"); status != "" {
				t.Fatalf("rebuilt checkout still holds:\n%s", status)
			}
			if content := readFile(t, repaired.Path, "README.txt"); content != "test\n" {
				t.Fatalf("rebuilt README = %q, want the commit's content", content)
			}
		})
	}
}

// A checkout whose directory was deleted, with Git's registration of it left
// standing, is rebuilt rather than refused.
func TestADeletedArchitectsCheckoutIsRebuilt(t *testing.T) {
	t.Parallel()

	repository := newRepository(t)
	manager := newManager(t, repository, filepath.Join(t.TempDir(), "worktrees"))
	first := prepareReadCheckout(t, manager)
	releaseReadCheckout(t, first)
	if err := os.RemoveAll(first.Path); err != nil {
		t.Fatalf("RemoveAll() error = %v", err)
	}
	after := commitOnMain(t, repository, "landed.txt")

	rebuilt := prepareSoleReadCheckout(t, manager)
	defer releaseReadCheckout(t, rebuilt)
	if rebuilt.Repaired != "it was missing" || rebuilt.Commit != after {
		t.Fatalf("checkout = %+v, want it rebuilt at %s because it was missing", rebuilt, after)
	}
	if content := readFile(t, rebuilt.Path, "landed.txt"); content != "landed.txt\n" {
		t.Fatalf("rebuilt checkout landed.txt = %q, want main's content", content)
	}
}

// A directory standing at the path that is no checkout of this repository is
// replaced, never read as the checkout.
func TestAForeignDirectoryInPlaceOfTheArchitectsCheckoutIsReplaced(t *testing.T) {
	t.Parallel()

	repository := newRepository(t)
	manager := newManager(t, repository, filepath.Join(t.TempDir(), "worktrees"))
	if err := os.MkdirAll(manager.ReadCheckoutPath(), 0o700); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	writeFile(t, manager.ReadCheckoutPath(), "stray.txt", "stray\n")

	checkout := prepareReadCheckout(t, manager)
	defer releaseReadCheckout(t, checkout)
	if checkout.Repaired != "it was not a checkout of this repository" {
		t.Fatalf("checkout = %+v, want it rebuilt because it was not a checkout of this repository", checkout)
	}
	if _, err := os.Lstat(filepath.Join(checkout.Path, "stray.txt")); !os.IsNotExist(err) {
		t.Fatal("the rebuilt checkout still holds the stray file")
	}
}
