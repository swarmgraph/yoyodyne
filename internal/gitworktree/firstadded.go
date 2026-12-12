package gitworktree

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// FirstAdded is the commit that first brought path into the history of commit:
// the oldest commit reachable from it, merges left out, whose own change adds
// the file. A merge is left out because what it adds came from the side it
// merged, and that side's own commit is the one that wrote the file. It is
// empty where nothing in that history adds the path.
//
// It is how the read model tells a document's first landing from a later
// revision of it: only the write whose change holds this commit brought the
// document to the branch (internal/readmodel, epicdocuments.go).
func (m *Manager) FirstAdded(ctx context.Context, commit, path string) (string, error) {
	if !commitPattern.MatchString(commit) {
		return "", fmt.Errorf("commit %q is invalid", commit)
	}
	if strings.TrimSpace(path) == "" {
		return "", errors.New("a path is required to find the commit that added it")
	}
	result, err := m.run(ctx, "-C", m.repositoryRoot, "log", "--diff-filter=A", "--no-merges", "--topo-order", "--reverse", "--format=%H", commit, "--", path)
	if err != nil {
		return "", err
	}
	if result.Status != execution.ProcessSucceeded {
		return "", fmt.Errorf("find the commit that added %s from %s failed with exit code %d: %s", path, commit, result.ExitCode, strings.TrimSpace(result.Stderr))
	}
	added := strings.Fields(result.Stdout)
	if len(added) == 0 {
		return "", nil
	}
	return added[0], nil
}

// CommitDescendsFrom reports whether ancestor is in descendant's history, the
// commit itself included, with contains' rule that only a clean yes is a yes.
func (m *Manager) CommitDescendsFrom(ctx context.Context, ancestor, descendant string) (bool, error) {
	for _, commit := range []string{ancestor, descendant} {
		if !commitPattern.MatchString(commit) {
			return false, fmt.Errorf("commit %q is invalid", commit)
		}
	}
	return m.descendsFrom(ctx, ancestor, descendant)
}
