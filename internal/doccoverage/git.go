package doccoverage

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// DefaultGitTimeout bounds each Git command the map runs. Every one is a read
// of the local repository, so anything slower than this is stuck.
const DefaultGitTimeout = 30 * time.Second

// maxGitOutput bounds what one command's answer may be: the list of every
// tracked file in a large repository fits well inside it.
const maxGitOutput = 32 << 20

// Git reads the repository the map is worked out from. Every command reads;
// nothing here changes the repository.
type Git struct {
	Process execution.ProcessRunner
	// Directory is the checkout whose HEAD is the target branch: the primary
	// checkout, or a candidate built on it when the header check runs there.
	Directory string
	// Timeout bounds each command; zero takes DefaultGitTimeout.
	Timeout time.Duration
}

// Commit is one commit on the target branch that changed covered code.
type Commit struct {
	ID string    `json:"id"`
	At time.Time `json:"at"`
}

// errNotFound is a Git answer meaning the object asked about is not there.
var errNotFound = errors.New("not found")

func (g Git) run(ctx context.Context, args ...string) (string, error) {
	if g.Process == nil {
		return "", errors.New("the map has no way to run Git")
	}
	timeout := g.Timeout
	if timeout <= 0 {
		timeout = DefaultGitTimeout
	}
	result, err := g.Process.Run(ctx, execution.Command{
		Name:           "git",
		Args:           args,
		Dir:            g.Directory,
		Env:            execution.GitEnvironment(nil),
		Timeout:        timeout,
		MaxOutputBytes: maxGitOutput,
	}, nil)
	if err != nil {
		return "", fmt.Errorf("run git %s: %w", args[0], err)
	}
	switch result.Status {
	case execution.ProcessSucceeded:
		return result.Stdout, nil
	case execution.ProcessTimedOut, execution.ProcessStalled:
		return "", fmt.Errorf("git %s did not answer within %s", args[0], timeout)
	case execution.ProcessCancelled:
		return "", fmt.Errorf("git %s was stopped before it answered", args[0])
	}
	if result.ExitCode == 1 {
		return "", errNotFound
	}
	detail := strings.TrimSpace(result.Stderr)
	if detail == "" {
		detail = fmt.Sprintf("exit code %d", result.ExitCode)
	}
	return "", fmt.Errorf("git %s failed: %s", args[0], detail)
}

// Head is the full id of the commit HEAD names.
func (g Git) Head(ctx context.Context) (string, error) {
	out, err := g.run(ctx, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// TrackedFiles lists every file the commit holds, by repository path.
func (g Git) TrackedFiles(ctx context.Context, commit string) ([]string, error) {
	out, err := g.run(ctx, "ls-tree", "-r", "--name-only", "-z", commit)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, name := range strings.Split(out, "\x00") {
		if name != "" {
			files = append(files, name)
		}
	}
	return files, nil
}

// Exists reports whether the commit holds a file or folder at path.
func (g Git) Exists(ctx context.Context, commit, path string) (bool, error) {
	out, err := g.run(ctx, "ls-tree", commit, "--", path)
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(out) != "", nil
}

// ErrShallowHistory is OnBranch's answer when it cannot tell: the checkout's
// history is cut short, as a CI checkout made without its history is, so a
// commit missing from it, or not found below head, may still be on the target
// branch.
var ErrShallowHistory = errors.New("this checkout's history is cut short (a shallow clone), so a commit missing from it may still be on the target branch; fetch the whole history, with git fetch --unshallow or fetch-depth: 0 on actions/checkout, and check again")

// OnBranch reports whether commit is a commit this repository holds that head
// descends from, which is what being on the target branch means here. Where
// the answer would be no and the checkout's history is cut short, it returns
// ErrShallowHistory instead, because the missing history is the reason rather
// than the commit.
func (g Git) OnBranch(ctx context.Context, commit, head string) (bool, error) {
	if _, err := g.run(ctx, "cat-file", "-e", commit+"^{commit}"); err != nil {
		return false, g.cannotTell(ctx, commit)
	}
	_, err := g.run(ctx, "merge-base", "--is-ancestor", commit, head)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, errNotFound):
		return false, g.cannotTell(ctx, commit)
	}
	return false, err
}

// cannotTell is nil where the checkout holds its whole history, so a no from
// OnBranch stands, and says why OnBranch cannot tell where it does not.
func (g Git) cannotTell(ctx context.Context, commit string) error {
	out, err := g.run(ctx, "rev-parse", "--is-shallow-repository")
	if err != nil {
		return fmt.Errorf("cannot tell whether %s is on the target branch: reading whether this checkout holds its whole history failed: %w", short(commit), err)
	}
	if strings.TrimSpace(out) == "true" {
		return fmt.Errorf("cannot tell whether %s is on the target branch: %w", short(commit), ErrShallowHistory)
	}
	return nil
}

// ChangesSince lists the commits after from, up to and including to, that
// changed any of paths, newest first.
func (g Git) ChangesSince(ctx context.Context, from, to string, paths []string) ([]Commit, error) {
	args := append([]string{"log", "--format=%H %ct", from + ".." + to, "--"}, paths...)
	out, err := g.run(ctx, args...)
	if err != nil {
		return nil, err
	}
	var commits []Commit
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		id, seconds, found := strings.Cut(strings.TrimSpace(line), " ")
		if !found {
			continue
		}
		unix, err := strconv.ParseInt(seconds, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("read the time of commit %s: %w", id, err)
		}
		commits = append(commits, Commit{ID: id, At: time.Unix(unix, 0).UTC()})
	}
	return commits, nil
}

// ChangedBetween lists the files that differ between from and to, by
// repository path: what a run's change touched, from the commit it started on
// to its last. ChangedFiles below is the one-commit form.
func (g Git) ChangedBetween(ctx context.Context, from, to string) ([]string, error) {
	out, err := g.run(ctx, "diff", "--name-only", "-z", from, to, "--")
	if err != nil {
		return nil, err
	}
	var files []string
	for _, name := range strings.Split(out, "\x00") {
		if name != "" {
			files = append(files, name)
		}
	}
	return files, nil
}

// Show returns the content of path as commit holds it.
func (g Git) Show(ctx context.Context, commit, path string) ([]byte, error) {
	out, err := g.run(ctx, "show", commit+":"+path)
	if err != nil {
		return nil, err
	}
	return []byte(out), nil
}

// RemoteURL is the URL configured for the named remote, empty where there is
// no such remote.
func (g Git) RemoteURL(ctx context.Context, remote string) string {
	out, err := g.run(ctx, "remote", "get-url", remote)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// FirstParents lists the commits after from, up to and including to, along
// the first-parent line of to, oldest first: one commit for each landing on
// the target branch, whatever the landing merged.
func (g Git) FirstParents(ctx context.Context, from, to string) ([]string, error) {
	out, err := g.run(ctx, "rev-list", "--first-parent", "--reverse", from+".."+to)
	if err != nil {
		return nil, err
	}
	return strings.Fields(out), nil
}

// ChangedFiles lists the files commit changed against its first parent. A
// commit with no parent changed nothing anybody could have described before
// it, so it lists none.
func (g Git) ChangedFiles(ctx context.Context, commit string) ([]string, error) {
	out, err := g.run(ctx, "diff-tree", "--no-commit-id", "--name-only", "-r", "-z", commit+"^1", commit)
	if errors.Is(err, errNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var files []string
	for _, name := range strings.Split(out, "\x00") {
		if name != "" {
			files = append(files, name)
		}
	}
	return files, nil
}

// Diff is the change commit made to paths against its first parent, as Git
// shows a patch.
func (g Git) Diff(ctx context.Context, commit string, paths []string) (string, error) {
	args := append([]string{"diff", "--no-color", "--no-ext-diff", commit + "^1", commit, "--"}, paths...)
	return g.run(ctx, args...)
}

// DiffBetween is the change from from to to made to paths, as Git shows a
// patch.
func (g Git) DiffBetween(ctx context.Context, from, to string, paths []string) (string, error) {
	args := append([]string{"diff", "--no-color", "--no-ext-diff", from, to, "--"}, paths...)
	return g.run(ctx, args...)
}
