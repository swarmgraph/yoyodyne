package gitworktree

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const testBaseRun = "run-0123456789abcdef0123456789abcdef"

// A run's base checkout holds the base commit and nothing of the change, sits
// beside the run's worktree, and is removed whole; a path that is not one is
// refused.
func TestARunBaseCheckoutIsTheBaseCommitAndIsRemovedWhole(t *testing.T) {
	t.Parallel()

	repository, _ := queueRepository(t)
	root := filepath.Join(t.TempDir(), "worktrees")
	manager := newManager(t, repository, root)
	ctx := context.Background()
	base := gitLine(t, repository, "rev-parse", "main")

	path, err := manager.CheckoutRunBase(ctx, testBaseRun, base)
	if err != nil {
		t.Fatalf("CheckoutRunBase() error = %v", err)
	}
	if filepath.Base(filepath.Dir(path)) != filepath.Base(root) || gitLine(t, path, "rev-parse", "HEAD") != base {
		t.Fatalf("checkout at %s, want a checkout of %s under %s", path, base, root)
	}
	if _, err := os.Lstat(filepath.Join(path, "change.txt")); !os.IsNotExist(err) {
		t.Fatalf("the base checkout holds the change: %v", err)
	}
	// A checkout an earlier process left is cut again rather than refused.
	again, err := manager.CheckoutRunBase(ctx, testBaseRun, base)
	if err != nil || again != path {
		t.Fatalf("CheckoutRunBase() again = %s, %v", again, err)
	}
	if err := manager.RemoveRunBase(ctx, repository); err == nil {
		t.Fatal("RemoveRunBase() removed a path that is not a base checkout")
	}
	if err := manager.RemoveRunBase(ctx, path); err != nil {
		t.Fatalf("RemoveRunBase() error = %v", err)
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("Lstat() after removal = %v, want the checkout gone", err)
	}
	if listed := gitLine(t, repository, "worktree", "list", "--porcelain"); slices.Contains(strings.Split(listed, "\n"), "worktree "+path) {
		t.Fatalf("worktree list after removal still names %s:\n%s", path, listed)
	}
	if _, err := manager.CheckoutRunBase(ctx, "not-a-run", base); err == nil {
		t.Fatal("CheckoutRunBase() accepted a run id that is not one")
	}
}
