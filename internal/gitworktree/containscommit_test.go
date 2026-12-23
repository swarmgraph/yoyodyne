package gitworktree

import (
	"context"
	"strings"
	"testing"
)

// A commit fast-forwarded onto the target by hand is in its history, and one on
// a branch the target never took is not.
func TestContainsCommitReadsTheLocalTargetBranch(t *testing.T) {
	t.Parallel()
	repository := newRepository(t)
	manager := newManager(t, repository, t.TempDir())
	runGit(t, repository, "checkout", "-b", "work")
	writeFile(t, repository, "work.txt", "work\n")
	runGit(t, repository, "add", "work.txt")
	runGit(t, repository, "commit", "-m", "work")
	head := strings.TrimSpace(gitOutput(t, repository, "rev-parse", "HEAD"))
	runGit(t, repository, "checkout", "main")

	contained, err := manager.ContainsCommit(context.Background(), head, "main")
	if err != nil || contained {
		t.Fatalf("before the fast-forward ContainsCommit() = %v, %v, want false", contained, err)
	}
	runGit(t, repository, "merge", "--ff-only", "work")
	if contained, err = manager.ContainsCommit(context.Background(), head, "main"); err != nil || !contained {
		t.Fatalf("after the fast-forward ContainsCommit() = %v, %v, want true", contained, err)
	}
	if _, err := manager.ContainsCommit(context.Background(), "not-a-commit", "main"); err == nil {
		t.Fatal("ContainsCommit() accepted a commit that is not a full commit id")
	}
	if contained, err := manager.ContainsCommit(context.Background(), strings.Repeat("a", 40), "main"); err != nil || contained {
		t.Fatalf("for a commit the repository lacks ContainsCommit() = %v, %v, want false", contained, err)
	}
}

// A branch's history, listed in one command, holds exactly the commits
// ContainsCommit says are on it.
func TestBranchHistoryHoldsWhatContainsCommitSaysIsOnTheBranch(t *testing.T) {
	t.Parallel()
	repository := newRepository(t)
	manager := newManager(t, repository, t.TempDir())
	base := strings.TrimSpace(gitOutput(t, repository, "rev-parse", "HEAD"))
	runGit(t, repository, "checkout", "-b", "work")
	writeFile(t, repository, "work.txt", "work\n")
	runGit(t, repository, "add", "work.txt")
	runGit(t, repository, "commit", "-m", "work")
	head := strings.TrimSpace(gitOutput(t, repository, "rev-parse", "HEAD"))
	runGit(t, repository, "checkout", "main")

	history, err := manager.BranchHistory(context.Background(), "main")
	if err != nil {
		t.Fatal(err)
	}
	for _, commit := range []string{base, head} {
		contained, err := manager.ContainsCommit(context.Background(), commit, "main")
		if err != nil || contained != history[commit] {
			t.Fatalf("for %s ContainsCommit() = %v, %v and the history holds it = %v", commit, contained, err, history[commit])
		}
	}
	if !history[base] || history[head] {
		t.Fatalf("the history of main holds base = %v and the unmerged head = %v", history[base], history[head])
	}
	if _, err := manager.BranchHistory(context.Background(), "-not-a-branch"); err == nil {
		t.Fatal("BranchHistory() accepted a branch name that is not one")
	}
}
