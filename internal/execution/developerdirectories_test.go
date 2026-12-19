package execution

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDeveloperDirectoriesAreTheBuildCacheAndTheRunsOwnScratch(t *testing.T) {
	t.Parallel()
	checkout, worktree := repositoryWithWorktree(t)
	state := resolve(t, t.TempDir())
	scratch, err := PrepareScratchDirectory(state, "run-one")
	if err != nil {
		t.Fatal(err)
	}
	// The state directory is found from the scratch folder, so a caller naming
	// another one cannot split the two grants.
	directories, err := PrepareDeveloperDirectories(t.TempDir(), checkout, "run-one", scratch)
	if err != nil {
		t.Fatal(err)
	}
	cache := filepath.Join(state, "cache", "go-build")
	if len(directories) != 2 || directories[0] != cache || directories[1] != scratch {
		t.Fatalf("PrepareDeveloperDirectories() = %q, want cache %q and scratch %q", directories, cache, scratch)
	}
	// Native policies must be able to resolve both roots on their first launch.
	for _, directory := range directories {
		if info, err := os.Stat(directory); err != nil || !info.IsDir() {
			t.Fatalf("stat developer directory %q = %v, %v", directory, info, err)
		}
	}
	// Nothing is made in the Git directory: neither a scratch folder nor a
	// build cache.
	for _, inGit := range []string{
		filepath.Join(checkout, ".git", "yoyodyne"),
		filepath.Join(checkout, ".git", "worktrees", "one", "yoyodyne"),
	} {
		if _, err := os.Lstat(inGit); !os.IsNotExist(err) {
			t.Fatalf("%s was made inside the Git directory (err = %v)", inGit, err)
		}
	}
	// A replaced commondir changes nothing: the grants do not come from Git.
	administrative, _ := WorktreeGitDirectory(worktree)
	writeFile(t, filepath.Join(administrative, "commondir"), t.TempDir())
	resumed, err := PrepareDeveloperDirectories("", checkout, "run-one", scratch)
	if err != nil || len(resumed) != 2 || resumed[0] != directories[0] || resumed[1] != scratch {
		t.Fatalf("resumed directories = %q, %v, want the original grants", resumed, err)
	}
	// No scratch named is no scratch granted, and the cache is the state
	// directory's named instead.
	if only, err := PrepareDeveloperDirectories(state, checkout, "run-one", ""); err != nil || len(only) != 1 || only[0] != cache {
		t.Fatalf("PrepareDeveloperDirectories() with no scratch = %q, %v, want the cache alone", only, err)
	}
}

func TestDeveloperDirectoriesRefuseRedirectedGrants(t *testing.T) {
	t.Parallel()
	for _, change := range []string{"cache outside", "cache to the state directory", "dangling cache", "run id", "another run's scratch", "the state directory"} {
		t.Run(change, func(t *testing.T) {
			t.Parallel()
			checkout, _ := repositoryWithWorktree(t)
			state := resolve(t, t.TempDir())
			scratch, err := PrepareScratchDirectory(state, "run-one")
			if err != nil {
				t.Fatal(err)
			}
			outside := t.TempDir()
			run := "run-one"
			cache := filepath.Join(state, "cache", "go-build")
			switch change {
			case "cache outside", "cache to the state directory", "dangling cache":
				makeDirectory(t, filepath.Dir(cache))
				target := outside
				if change == "cache to the state directory" {
					target = state
				} else if change == "dangling cache" {
					target = filepath.Join(outside, "missing")
				}
				if err := os.Symlink(target, cache); err != nil {
					t.Fatal(err)
				}
			case "run id":
				run = "../another-run"
			case "another run's scratch":
				run = "run-two"
			case "the state directory":
				scratch = state
			}
			if paths, err := PrepareDeveloperDirectories(state, checkout, run, scratch); err == nil || paths != nil {
				t.Fatalf("PrepareDeveloperDirectories() = %q, %v, want a refusal for %s", paths, err, change)
			}
		})
	}
}

func TestDeveloperDirectoriesGrantNothingWithoutAStateDirectory(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	paths, err := PrepareDeveloperDirectories("", directory, "run-one", "")
	if err != nil || len(paths) != 0 {
		t.Fatalf("PrepareDeveloperDirectories() = %q, %v, want no additional roots", paths, err)
	}
}
