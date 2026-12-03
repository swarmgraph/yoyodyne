package gitworktree

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// The architect's conversation reads the code in one clean checkout of the
// target branch, kept beside the run worktrees and moved forward only between
// its turns (docs/decisions/architect-reads-a-clean-checkout.md, decisions 2
// and 3). It is never the primary checkout, which may hold changes nobody has
// committed and files Git does not track, and it holds only what Git tracks:
// a checkout found holding anything else, or found missing, is rebuilt from
// the commit before the turn rather than read as it stands.
//
// It is detached for the reason a landing checkout is (landing.go): nothing is
// ever promoted from it, so a branch would be one more ref to account for.
//
// A turn holds the checkout for as long as it runs, through an advisory lock
// on a file in the common Git directory beside the registry's. A turn that
// finds nobody else holding it takes the lock alone, repairs and moves the
// checkout, and then shares the lock; a turn that finds it held shares it at
// once and reads at whatever commit the holder left it, because moving it
// would change what the other turn is reading. The lock belongs to the open
// file, so a turn whose process dies lets go of it with the process.

const (
	// readCheckoutName is the checkout's directory under the worktree root. A
	// worktree root serves one repository, so one name is one checkout per
	// product.
	readCheckoutName = "architect-main"
	// readCheckoutLockName is the file turns hold the checkout through. Like the
	// registry's it is never removed, so nobody can take a lock on a new file
	// while another holds the old one.
	readCheckoutLockName = "yoyodyne-architect-checkout.lock"
)

// ReadCheckout is the checkout one turn reads, held until Release.
type ReadCheckout struct {
	// Path is where the checkout is, and Branch the target branch it follows.
	Path   string
	Branch string
	// Commit is the commit the checkout is at for the whole of the turn.
	Commit string
	// Previous is the commit the checkout was at before this turn moved it, and
	// empty where it was not moved.
	Previous string
	// Repaired says why the checkout was rebuilt before this turn, and is empty
	// where it was found sound.
	Repaired string
	// Shared is true where another turn held the checkout when this one began,
	// so this turn reads at the commit that turn left it and moved nothing.
	Shared bool

	hold *os.File
}

// Release lets go of the checkout, after which another turn may move it.
func (c *ReadCheckout) Release() error {
	if c == nil || c.hold == nil {
		return nil
	}
	err := c.hold.Close()
	c.hold = nil
	return err
}

// ReadCheckoutPath is where the architect's checkout is kept.
func (m *Manager) ReadCheckoutPath() string {
	return filepath.Join(m.worktreeRoot, readCheckoutName)
}

// PrepareReadCheckout readies the architect's checkout for one turn and holds
// it for that turn: rebuilt where it is missing or holds anything Git does not
// track at its commit, then moved to the target branch's current commit, unless
// another turn holds it, in which case it is read where it stands. The caller
// releases what it returns when the turn ends.
func (m *Manager) PrepareReadCheckout(ctx context.Context) (*ReadCheckout, error) {
	branch, err := m.CurrentBranch(ctx)
	if err != nil {
		return nil, fmt.Errorf("find the target branch for the architect's checkout: %w", err)
	}
	target, err := m.TargetCommit(ctx, branch)
	if err != nil {
		return nil, fmt.Errorf("resolve %s for the architect's checkout: %w", branch, err)
	}
	file, err := m.openReadCheckoutLock(ctx)
	if err != nil {
		return nil, err
	}
	checkout := &ReadCheckout{Path: m.ReadCheckoutPath(), Branch: branch, hold: file}
	alone, err := tryLockExclusive(file)
	if err != nil {
		file.Close()
		return nil, fmt.Errorf("hold the architect's checkout: %w", err)
	}
	if !alone {
		return m.shareReadCheckout(ctx, checkout)
	}
	if err := m.readyReadCheckout(ctx, checkout, target); err != nil {
		file.Close()
		return nil, err
	}
	// Shared from here, so a turn that starts now reads beside this one. The
	// change from sole to shared is not one step, and another turn could move
	// the checkout in between, so the commit is read again under the shared
	// hold: that is the commit nothing can move until this turn ends.
	if err := lockRegistryFileShared(ctx, file); err != nil {
		file.Close()
		return nil, fmt.Errorf("share the architect's checkout: %w", err)
	}
	head, reason, err := m.inspectReadCheckout(ctx, checkout.Path)
	if err != nil || reason != "" {
		file.Close()
		if err == nil {
			err = errors.New(reason)
		}
		return nil, fmt.Errorf("read the architect's checkout after readying it: %w", err)
	}
	checkout.Commit = head
	return checkout, nil
}

// shareReadCheckout reads the checkout at the commit the turn already holding
// it left it, waiting for a turn still readying it to finish. Nothing is moved
// or repaired: the other turn is reading it.
func (m *Manager) shareReadCheckout(ctx context.Context, checkout *ReadCheckout) (*ReadCheckout, error) {
	waitCtx, cancel := context.WithTimeout(ctx, registryQueueWait)
	defer cancel()
	if err := lockRegistryFileShared(waitCtx, checkout.hold); err != nil {
		checkout.hold.Close()
		return nil, fmt.Errorf("wait to share the architect's checkout with the turn readying it: %w", err)
	}
	head, reason, err := m.inspectReadCheckout(ctx, checkout.Path)
	if err != nil || reason != "" {
		checkout.hold.Close()
		if err == nil {
			err = fmt.Errorf("%s, and another turn is reading it, so it is not rebuilt now", reason)
		}
		return nil, fmt.Errorf("read the architect's checkout beside another turn: %w", err)
	}
	checkout.Commit = head
	checkout.Shared = true
	return checkout, nil
}

// readyReadCheckout rebuilds the checkout where it is unsound and moves it to
// the target commit, under the sole hold.
func (m *Manager) readyReadCheckout(ctx context.Context, checkout *ReadCheckout, target string) error {
	head, reason, err := m.inspectReadCheckout(ctx, checkout.Path)
	if err != nil {
		return err
	}
	if reason == "" && head == target {
		return nil
	}
	if reason == "" {
		moved, err := m.run(ctx, "-C", checkout.Path, "checkout", "--quiet", "--detach", target)
		if err != nil {
			return err
		}
		if moved.Status == execution.ProcessSucceeded {
			checkout.Previous = head
			return nil
		}
		reason = fmt.Sprintf("it could not be moved from %s to %s: %s", head, target, strings.TrimSpace(moved.Stderr))
	}
	if err := m.rebuildReadCheckout(ctx, checkout.Path, target); err != nil {
		return fmt.Errorf("rebuild the architect's checkout, because %s: %w", reason, err)
	}
	checkout.Repaired = reason
	return nil
}

// inspectReadCheckout answers the commit the checkout is at, or why it cannot
// be read as it stands: missing, not a checkout of this repository, or holding
// anything other than what Git tracks at that commit. An error is a Git that
// could not be asked, not a checkout found wanting.
func (m *Manager) inspectReadCheckout(ctx context.Context, path string) (string, string, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", "it was missing", nil
	}
	if err != nil {
		return "", "", fmt.Errorf("inspect the architect's checkout: %w", err)
	}
	if !info.IsDir() {
		return "", "something other than a directory stood in its place", nil
	}
	// Asked from inside the checkout, Git answers for whichever repository
	// encloses it, so the answer is held to this repository's common directory:
	// a directory Git does not know as one of ours is not the checkout.
	common, err := m.commonGitDirectory(ctx)
	if err != nil {
		return "", "", err
	}
	found, err := m.run(ctx, "-C", path, "rev-parse", "--path-format=absolute", "--git-common-dir", "--show-toplevel")
	if err != nil {
		return "", "", err
	}
	lines := strings.Split(strings.TrimSpace(found.Stdout), "\n")
	if found.Status != execution.ProcessSucceeded || len(lines) != 2 ||
		!samePath(lines[0], common) || !samePath(lines[1], path) {
		return "", "it was not a checkout of this repository", nil
	}
	head, err := m.run(ctx, "-C", path, "rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	if err != nil {
		return "", "", err
	}
	if head.Status != execution.ProcessSucceeded {
		return "", "it was at no commit", nil
	}
	// Ignored files count: the checkout holds only what Git tracks, and a build
	// product the ignore rules hide is still something the commit does not hold.
	status, err := m.run(ctx, "-C", path, "status", "--porcelain=v1", "--untracked-files=all", "--ignored")
	if err != nil {
		return "", "", err
	}
	if status.Status != execution.ProcessSucceeded {
		return "", fmt.Sprintf("Git could not say what it held: %s", strings.TrimSpace(status.Stderr)), nil
	}
	if changed := changedEntryNames(status.Stdout); len(changed) > 0 {
		return "", "it held changes: " + describeChanged(changed), nil
	}
	return strings.TrimSpace(head.Stdout), "", nil
}

// rebuildReadCheckout removes whatever stands at the checkout's path, and any
// registration Git keeps for it, and cuts it again at the commit. What it held
// is not kept: it is nobody's change.
func (m *Manager) rebuildReadCheckout(ctx context.Context, path, commit string) error {
	if err := os.MkdirAll(m.worktreeRoot, 0o700); err != nil {
		return fmt.Errorf("create worktree root: %w", err)
	}
	ctx, lease, err := m.leaseRegistry(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = lease.release() }()
	if err := m.removeCheckout(ctx, path); err != nil {
		return fmt.Errorf("remove what stood at %s: %w", path, err)
	}
	// Something that is not a checkout at all is not removed by Git, and a file
	// is not removed by the directory removal behind it either.
	if err := os.RemoveAll(path); err != nil {
		return fmt.Errorf("remove what stood at %s: %w", path, err)
	}
	result, err := m.run(ctx, "-C", m.repositoryRoot, "worktree", "add", "--detach", path, commit)
	if err != nil {
		return err
	}
	if result.Status != execution.ProcessSucceeded {
		failed := fmt.Errorf("git worktree add failed with exit code %d: %s", result.ExitCode, strings.TrimSpace(result.Stderr))
		if err := m.removeCheckout(ctx, path); err != nil {
			return errors.Join(failed, fmt.Errorf("remove the half-made checkout at %s: %w", path, err))
		}
		return failed
	}
	return nil
}

// openReadCheckoutLock opens the file turns hold the checkout through.
func (m *Manager) openReadCheckoutLock(ctx context.Context) (*os.File, error) {
	directory, err := m.commonGitDirectory(ctx)
	if err != nil {
		return nil, err
	}
	file, err := os.OpenFile(filepath.Join(directory, readCheckoutLockName), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open the architect's checkout lock: %w", err)
	}
	return file, nil
}

// changedEntryNames reads the paths out of `git status --porcelain=v1`.
func changedEntryNames(output string) []string {
	var names []string
	for _, line := range strings.Split(output, "\n") {
		if len(line) > 3 {
			names = append(names, line[3:])
		}
	}
	return names
}

// describeChanged names the first few changed paths and counts the rest.
func describeChanged(names []string) string {
	const shown = 5
	if len(names) <= shown {
		return strings.Join(names, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(names[:shown], ", "), len(names)-shown)
}
