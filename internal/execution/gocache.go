package execution

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/repowrite"
)

// A run's sandbox grants writes to its worktree and temporary directory. The
// provider must also admit the shared build cache and the run's own scratch
// folder, both in the harness's state directory (scratch.go,
// PrepareDeveloperDirectories); Codex is given them as explicit, confined roots,
// and Claude Code as its sandbox's added write paths. The Go toolchain's build
// cache defaults to none of those -- it is under the user's home -- so the first
// Go command a run makes dies at setup with "operation not permitted" before it
// compiles anything. What that reads like is a broken toolchain rather than a
// directory nobody granted, which is why five reports across four work items
// each rediscovered it and each worked around it by hand.
//
// So the harness points the cache at somewhere the run may actually write, for
// every run it makes: the developer's own execution probe and the check runner
// the harness applies to the change both get it, and neither has to know it
// happened. An environment the harness did not make is the Makefile's to warn --
// `make check` refuses with the redirect named rather than with the setup
// failure alone.
//
// Only GOCACHE is redirected. GOTMPDIR defaults to the temporary directory the
// sandbox already grants, and the Go command refuses a GOTMPDIR that does not
// exist, so naming one would add a way for a run to fail rather than remove one.
const goBuildCacheVariable = "GOCACHE"

// harnessGitSubdirectory is where the harness kept what it put in a
// repository's Git directory: the per-run scratch directories in scratch.go and
// the build cache, before both moved to the state directory. Only the clearing
// of what is left there still names it.
const harnessGitSubdirectory = "yoyodyne"

// BuildCacheDirectoryName is the folder under the harness's state directory
// that holds the caches every run and check of every worktree share, and
// GoBuildCacheDirectoryName the Go build cache's folder inside it.
const (
	BuildCacheDirectoryName   = "cache"
	GoBuildCacheDirectoryName = "go-build"
)

// GoBuildCacheDirectory names the shared Go build cache under the harness's
// state directory stateRoot, cache/go-build/, and whether there is one to name:
// a blank state root has none. It creates nothing. The state root's own links
// are resolved where it exists, as the confined writer resolves them, so the
// path a command is handed is the path PrepareGoBuildCache made and a sandbox
// granted.
//
// It is in the state directory rather than the repository's Git directory
// (docs/decisions/shared-build-cache-outside-git.md): a git server a project
// declares checks the whole of `.git` before it answers each call, and a build
// cache of many thousands of files was most of what that check read. It is one
// folder for every worktree, so a run's own probe and the checks the harness
// then applies compile against one cache rather than paying for the same
// packages again; the supervisor holds it under execution.build_cache_limit_gib
// (TrimBuildCache). It is outside every working tree, so it can never be
// untracked content in somebody's change.
//
// Concurrent runs writing one cache was suspected of crossing their verdicts and
// is not doing so: the entries are keyed by the content compiled, so two
// worktrees at different content are two sets of entries.
// `docs/history/diagnoses/yoyodyne-ifd-238-probe-verdict-crosstalk.md` is the
// evidence, and it is what to reopen this against rather than the suspicion
// alone.
func GoBuildCacheDirectory(stateRoot string) (string, bool) {
	trimmed := strings.TrimSpace(stateRoot)
	if trimmed == "" {
		return "", false
	}
	root := filepath.Clean(trimmed)
	if absolute, err := filepath.Abs(root); err == nil {
		root = absolute
	}
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		root = resolved
	}
	return filepath.Join(root, BuildCacheDirectoryName, GoBuildCacheDirectoryName), true
}

// PrepareGoBuildCache creates the shared Go build cache under the state
// directory stateRoot through the confined writer, with the state directory as
// its root, and reports where it is with its links resolved. One already there
// is used as it is. A cache, or a `cache` folder, that is a link is refused
// rather than followed: a sandbox granted it would be granted wherever it
// points, which might be the rest of the state directory.
func PrepareGoBuildCache(stateRoot string) (string, error) {
	if strings.TrimSpace(stateRoot) == "" {
		return "", fmt.Errorf("no state directory was given to keep the shared build cache in")
	}
	root, err := repowrite.NewRoot(stateRoot)
	if err != nil {
		return "", fmt.Errorf("confine the shared build cache to the state directory: %w", err)
	}
	relative := path.Join(BuildCacheDirectoryName, GoBuildCacheDirectoryName)
	want := filepath.Join(root.Path(), BuildCacheDirectoryName, GoBuildCacheDirectoryName)
	if resolved, err := root.Resolve(relative); err != nil {
		return "", fmt.Errorf("confine the shared build cache: %w", err)
	} else if resolved != want {
		return "", fmt.Errorf("the shared build cache %s is redirected by a symlink to %s", want, resolved)
	}
	created, err := prepareDirectory(root, relative)
	if err != nil {
		return "", fmt.Errorf("create the shared build cache %s: %w", want, err)
	}
	if created != want {
		return "", fmt.Errorf("the shared build cache %s is redirected by a symlink to %s", want, created)
	}
	return created, nil
}

// WithGoBuildCache returns environment with the Go build cache pointed at the
// shared cache under the state directory stateRoot (GoBuildCacheDirectory). A
// nil environment starts from this process's own, which is what a command that
// would otherwise have inherited it needs; a blank state root leaves the
// environment exactly as it was, because there is nowhere known to be writable
// to point the cache at.
//
// An inherited GOCACHE is replaced rather than honored. That value is the one a
// run's sandbox refuses -- an operator who set it set it for this machine, not
// for a sandbox -- so carrying it through would reintroduce the failure on
// exactly the machines most likely to have one.
//
// Nothing here writes. Whoever hands the path to a sandboxed command makes the
// folder first, through PrepareGoBuildCache, so the folder the sandbox grants
// exists.
func WithGoBuildCache(environment []string, stateRoot string) []string {
	cache, found := GoBuildCacheDirectory(stateRoot)
	if !found {
		return environment
	}
	return WithGoBuildCacheFolder(environment, cache)
}

// WithGoBuildCacheFolder returns environment with GOCACHE set to folder, which
// is the path a caller already prepared and granted, replacing any GOCACHE the
// environment carried. A nil environment starts from this process's own.
func WithGoBuildCacheFolder(environment []string, folder string) []string {
	if environment == nil {
		environment = os.Environ()
	}
	kept := make([]string, 0, len(environment)+1)
	for _, entry := range environment {
		if strings.HasPrefix(entry, goBuildCacheVariable+"=") {
			continue
		}
		kept = append(kept, entry)
	}
	return append(kept, goBuildCacheVariable+"="+folder)
}

// repositoryGitDirectory resolves the Git directory of the repository a working
// directory belongs to, which is the one every worktree of that repository
// shares.
func repositoryGitDirectory(workingDirectory string) (string, bool) {
	directory, found := WorktreeGitDirectory(workingDirectory)
	if !found {
		return "", false
	}
	common, err := os.ReadFile(filepath.Join(directory, "commondir"))
	if err != nil {
		// A worktree whose administrative directory records no common directory
		// is one this cannot share a cache across, which is slower and not wrong.
		return directory, true
	}
	if resolved := resolveGitPath(strings.TrimSpace(string(common)), directory); resolved != "" {
		return resolved, true
	}
	return directory, true
}

// WorktreeGitDirectory resolves the Git directory belonging to one working
// directory, and whether it is in a repository at all. It reads the files Git
// itself writes rather than running Git: this is asked on the way to building
// one command's environment, and a subprocess per invocation to learn a path
// that is written down is a cost with nothing to show for it.
//
// A checkout carries `.git` as a directory, which is the repository's own. A
// worktree carries it as a file naming that worktree's administrative directory,
// which belongs to that worktree alone and which Git removes along with it —
// that is the difference from repositoryGitDirectory above, which goes on to
// follow `commondir` to the directory every worktree shares. Which of the two a
// caller wants is decided by whether what it puts there is the repository's or
// one worktree's.
func WorktreeGitDirectory(workingDirectory string) (string, bool) {
	if strings.TrimSpace(workingDirectory) == "" {
		return "", false
	}
	path := filepath.Join(workingDirectory, ".git")
	info, err := os.Stat(path)
	if err != nil {
		return "", false
	}
	if info.IsDir() {
		return path, true
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	administrative, named := strings.CutPrefix(strings.TrimSpace(string(content)), "gitdir:")
	if !named {
		return "", false
	}
	directory := resolveGitPath(strings.TrimSpace(administrative), workingDirectory)
	if directory == "" {
		return "", false
	}
	return directory, true
}

// resolveGitPath reads one of the paths Git writes into these files, which is
// absolute or is relative to the file that named it.
func resolveGitPath(path, against string) string {
	if path == "" {
		return ""
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(against, path)
	}
	return filepath.Clean(path)
}
