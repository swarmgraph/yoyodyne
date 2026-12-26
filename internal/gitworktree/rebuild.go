package gitworktree

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// RebuildOnto replaces the commits a run's branch carries above onto with one
// harness-owned commit of the same files, and reports that commit. The
// worktree's files and index are not touched: the new commit carries exactly
// the tree the branch already stood at, so only the branch moves.
//
// It is how a change the forge refused for what it carried is pushed again
// once its developer repaired it. The forge reads every commit a push brings,
// so the repair pushed on top of the refused commit would bring the secret it
// removed back with it; rebuilt onto the last commit the remote accepted, the
// refused commit is never offered again.
//
// onto has to be the base or a commit between the base and the branch's tip.
// The branch is moved by a compare-and-swap on the tip verifyOwnedHead proved,
// so a branch that moved in between is refused rather than overwritten. A
// branch carrying a merge the harness made (Worktree.MergedCommit) is refused
// too: its shape is what the ownership check holds it to, and a rebuild would
// lose it.
func (m *Manager) RebuildOnto(ctx context.Context, worktree Worktree, onto, message string) (string, error) {
	if !commitPattern.MatchString(onto) {
		return "", fmt.Errorf("commit to rebuild onto %q is invalid", onto)
	}
	if worktree.MergedCommit != "" {
		return "", errors.New("a branch carrying a merge the harness made is not rebuilt")
	}
	message = strings.TrimSpace(message)
	if message == "" {
		message = defaultCommitMessage(worktree)
	}
	path, head, err := m.verifyOwnedHead(ctx, worktree)
	if err != nil {
		return "", err
	}
	if head == onto {
		return head, nil
	}
	for _, pair := range [][2]string{{worktree.BaseCommit, onto}, {onto, head}} {
		within, err := m.descendsFrom(ctx, pair[0], pair[1])
		if err != nil {
			return "", err
		}
		if !within {
			return "", fmt.Errorf("%s is not between the base %s and the branch's tip %s, so the branch is not rebuilt onto it", onto, worktree.BaseCommit, head)
		}
	}
	tree, err := m.resolveCommit(ctx, head+"^{tree}")
	if err != nil {
		return "", err
	}
	made, err := m.runWithEnvironment(ctx, harnessCommitEnvironment(), "-C", path,
		"-c", "core.hooksPath="+os.DevNull,
		"-c", "user.name="+harnessCommitAuthorName,
		"-c", "user.email="+harnessCommitAuthorEmail,
		"commit-tree", "--no-gpg-sign", tree, "-p", onto, "-m", message)
	if err != nil {
		return "", err
	}
	if made.Status != execution.ProcessSucceeded {
		return "", fmt.Errorf("rebuild the branch onto %s %s", onto, execution.DescribeEnding(made, nil, strings.TrimSpace(made.Stderr)))
	}
	commit := strings.TrimSpace(made.Stdout)
	if !commitPattern.MatchString(commit) {
		return "", fmt.Errorf("rebuilt commit %q is invalid", commit)
	}
	moved, err := m.run(ctx, "-C", path,
		"-c", "core.hooksPath="+os.DevNull,
		"update-ref", "refs/heads/"+worktree.Branch, commit, head)
	if err != nil {
		return "", err
	}
	if moved.Status != execution.ProcessSucceeded {
		return "", fmt.Errorf("move %s onto the rebuilt commit %s", worktree.Branch, execution.DescribeEnding(moved, nil, strings.TrimSpace(moved.Stderr)))
	}
	return commit, nil
}
