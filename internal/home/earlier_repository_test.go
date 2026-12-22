package home

import (
	"os"
	"path/filepath"
	"testing"
)

// earlierWorktree lays out, under a home kept the earlier way, one worktree of
// a product cut from repository, as Git records a linked worktree.
func earlierWorktree(t *testing.T, root, productID, repository, name string) {
	t.Helper()
	gitDirectory := filepath.Join(repository, ".git", "worktrees", name)
	if err := os.MkdirAll(gitDirectory, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gitDirectory, "commondir"), []byte("../..\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	worktree := filepath.Join(root, earlierWorktreesDirectoryName, productID, "repo-1", name)
	if err := os.MkdirAll(worktree, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(worktree, ".git"), []byte("gitdir: "+gitDirectory+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A product kept the earlier way has no binding, and a worktree kept for it
// names its repository; one with no worktree, or whose worktree names a
// repository that is gone, names none.
func TestEarlierRepositoryIsTheRepositoryAWorktreeNames(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, earlierProductsDirectoryName, "calc"), 0o755); err != nil {
		t.Fatal(err)
	}
	repository := filepath.Join(t.TempDir(), "calc")
	earlierWorktree(t, root, "calc", repository, "calc-1-abc")
	gone := filepath.Join(t.TempDir(), "gone")
	earlierWorktree(t, root, "web", gone, "web-1-abc")
	if err := os.RemoveAll(gone); err != nil {
		t.Fatal(err)
	}

	if got := EarlierRepository(root, "calc"); !SameDirectory(got, repository) {
		t.Fatalf("EarlierRepository(calc) = %q, want %q", got, repository)
	}
	if got := EarlierRepository(root, "web"); got != "" {
		t.Fatalf("EarlierRepository(web) = %q, want nothing for a repository that is gone", got)
	}
	if got := EarlierRepository(root, "api"); got != "" {
		t.Fatalf("EarlierRepository(api) = %q, want nothing for a product with no worktree", got)
	}
}
