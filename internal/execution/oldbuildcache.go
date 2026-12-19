package execution

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"syscall"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/repowrite"
)

// OldGoBuildCache is what one look at the Go build cache the harness used to
// keep in the repository's Git directory came to. Path is empty where there is
// none to look at.
type OldGoBuildCache struct {
	Path string
	// Size is the bytes of the files and links in it when it was looked at.
	Size int64
	// Link says the folder was itself a link, which is removed as a link and
	// what it points at left alone.
	Link    bool
	Removed bool
	// Why says why a cache that is there was left, and is empty otherwise.
	Why string
}

// OldGoBuildCacheDirectory names the folder that held the shared Go build cache
// before it moved to cache/go-build/ under the state directory: yoyodyne/go-build
// in the Git directory every worktree of the repository at repositoryRoot
// shares. It creates nothing, and nothing but the removal below names it.
func OldGoBuildCacheDirectory(repositoryRoot string) (string, bool) {
	gitDirectory, found := repositoryGitDirectory(repositoryRoot)
	if !found {
		return "", false
	}
	return filepath.Join(gitDirectory, harnessGitSubdirectory, GoBuildCacheDirectoryName), true
}

// RemoveOldGoBuildCache removes the Go build cache the harness used to keep in
// the repository's Git directory (OldGoBuildCacheDirectory), once, and says
// what it removed and how large it was. It is the clearing the decision on the
// build cache outside Git names as its fifth point
// (docs/decisions/shared-build-cache-outside-git.md): nothing names the folder
// any more, so once it is gone a declared git server's check of `.git` no
// longer reads its many thousands of files on every call.
//
// inUse is asked first, with the folder's path, whether anything still points
// at it -- a run or a check handed the old path, a GOCACHE set to it -- and
// where it answers yes, the folder is left and why is reported. A later pass
// asks again.
//
// The removal goes through held directories and never follows a link: the
// folder, if it is a link, is removed as that link, a link inside it is removed
// as a link, and a `yoyodyne` folder on the way that is a link is not entered.
// A `yoyodyne` folder left empty is removed too.
func RemoveOldGoBuildCache(ctx context.Context, repositoryRoot string, inUse func(folder string) (bool, string)) (OldGoBuildCache, error) {
	var cache OldGoBuildCache
	repositoryGit, found := repositoryGitDirectory(repositoryRoot)
	if !found {
		return cache, fmt.Errorf("no Git directory holds the repository %q", repositoryRoot)
	}
	root, err := repowrite.NewRoot(repositoryGit)
	if err != nil {
		return cache, fmt.Errorf("confine the removal of the old build cache to the Git directory %s: %w", repositoryGit, err)
	}
	gitDirectory, err := repowrite.OpenPinnedRoot(root.Path())
	if err != nil {
		return cache, fmt.Errorf("open the repository's Git directory %s: %w", repositoryGit, err)
	}
	defer gitDirectory.Close()
	harness, err := gitDirectory.OpenDirectory(harnessGitSubdirectory)
	if errors.Is(err, fs.ErrNotExist) {
		return cache, nil
	}
	if err != nil {
		return cache, fmt.Errorf("open %s: %w", filepath.Join(gitDirectory.Path(), harnessGitSubdirectory), err)
	}
	defer harness.Close()
	info, err := harness.Lstat(GoBuildCacheDirectoryName)
	if errors.Is(err, fs.ErrNotExist) {
		return cache, nil
	}
	cache.Path = filepath.Join(harness.Path(), GoBuildCacheDirectoryName)
	if err != nil {
		return cache, fmt.Errorf("look at %s: %w", cache.Path, err)
	}
	if used, why := inUse(cache.Path); used {
		cache.Why = why
		return cache, nil
	}
	if info.IsDir() {
		folder, err := harness.OpenDirectory(GoBuildCacheDirectoryName)
		if err != nil {
			return cache, fmt.Errorf("open %s: %w", cache.Path, err)
		}
		// A zero cutoff marks nothing removable: only the size is wanted.
		scan := buildCacheScan{cutoff: time.Time{}}
		err = scan.read(ctx, folder, ".")
		folder.Close()
		if err != nil {
			return cache, fmt.Errorf("measure %s: %w", cache.Path, err)
		}
		cache.Size = scan.size
		if err := harness.RemoveAll(GoBuildCacheDirectoryName); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return cache, fmt.Errorf("remove %s: %w", cache.Path, err)
		}
	} else {
		cache.Link = info.Mode()&fs.ModeSymlink != 0
		cache.Size = info.Size()
		if err := harness.Remove(GoBuildCacheDirectoryName); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return cache, fmt.Errorf("remove %s: %w", cache.Path, err)
		}
	}
	cache.Removed = true
	// Remove refuses a folder that is not empty, so old scratch folders still
	// waiting on their runs keep it.
	if err := gitDirectory.Remove(harnessGitSubdirectory); err != nil && !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, syscall.ENOTEMPTY) && !errors.Is(err, syscall.EEXIST) {
		return cache, fmt.Errorf("remove the emptied %s: %w", harness.Path(), err)
	}
	return cache, nil
}
