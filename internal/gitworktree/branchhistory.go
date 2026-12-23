package gitworktree

import (
	"context"
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// BranchHistory is every commit in a local branch's history, listed by one
// `git rev-list`, with contains' rule that only a clean listing is an answer.
// It is how one reading of the read model answers ContainsCommit for every
// commit recorded for an epic's members from one command a branch, rather
// than a merge-base process a commit (internal/readmodel, found.go). Nothing
// is fetched.
func (m *Manager) BranchHistory(ctx context.Context, branch string) (map[string]bool, error) {
	if err := validateTargetBranch(branch); err != nil {
		return nil, err
	}
	result, err := m.run(ctx, "-C", m.repositoryRoot, "rev-list", "refs/heads/"+branch)
	if err != nil {
		return nil, err
	}
	if result.Status != execution.ProcessSucceeded {
		return nil, fmt.Errorf("list the history of %s failed with exit code %d: %s", branch, result.ExitCode, strings.TrimSpace(result.Stderr))
	}
	if result.OutputTruncation != "" {
		return nil, fmt.Errorf("the history of %s is longer than one listing keeps", branch)
	}
	history := map[string]bool{}
	for _, commit := range strings.Fields(result.Stdout) {
		if !commitPattern.MatchString(commit) {
			return nil, fmt.Errorf("listing the history of %s printed %q, not a commit", branch, commit)
		}
		history[commit] = true
	}
	return history, nil
}
