package gitworktree

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
)

// A checkout of the base commit a run's change was built on, made so the
// tests that failed on the change, and failed again when run once more, can be
// run on the base as it stood (internal/orchestrator/untouchedbase.go). It is
// a detached checkout of its own beside the run's worktree, never the run's
// worktree, and the caller removes it with RemoveRunBase however the run on it
// ends.

// runBasePrefix opens the directory name of every base checkout, which is how
// RemoveRunBase tells one apart from any other checkout under the root.
const runBasePrefix = "run-base-"

// CheckoutRunBase cuts a detached checkout of base for the run runID, under
// the same root as the run's own worktree. A checkout an earlier process left
// at the same place is removed first.
func (m *Manager) CheckoutRunBase(ctx context.Context, runID, base string) (string, error) {
	if !runIDPattern.MatchString(runID) {
		return "", fmt.Errorf("run %q is not one a base checkout can be named for", runID)
	}
	if !commitPattern.MatchString(base) {
		return "", fmt.Errorf("base %q is not a full commit id", base)
	}
	return m.cutCheckout(ctx, runBaseDirectoryName(runID), base)
}

func runBaseDirectoryName(runID string) string {
	return runBasePrefix + strings.TrimPrefix(runID, "run-")[:12]
}

// RemoveRunBase removes a base checkout CheckoutRunBase made. It refuses a
// path that is not one, so a wrong path never removes a run's worktree.
func (m *Manager) RemoveRunBase(ctx context.Context, path string) error {
	if filepath.Dir(path) != m.worktreeRoot || !strings.HasPrefix(filepath.Base(path), runBasePrefix) {
		return fmt.Errorf("%s is not a base checkout under %s", path, m.worktreeRoot)
	}
	ctx, lease, err := m.leaseRegistry(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = lease.release() }()
	return m.removeCheckout(ctx, path)
}
