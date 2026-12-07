package gitworktree

import (
	"context"
	"strings"
	"testing"
)

// The local target branch is read where it holds the commit; where it is
// behind, the last copy fetched from the remote is read instead; and where no
// copy holds the commit yet, none is named.
func TestTargetHoldingReadsTheNewestCopyThatHoldsTheCommit(t *testing.T) {
	t.Parallel()
	repository := newRepository(t)
	manager := newManager(t, repository, t.TempDir())
	local := strings.TrimSpace(gitOutput(t, repository, "rev-parse", "main"))
	runGit(t, repository, "checkout", "-b", "landed")
	writeFile(t, repository, "landed.txt", "landed\n")
	runGit(t, repository, "add", "landed.txt")
	runGit(t, repository, "commit", "-m", "landed on the remote")
	landed := strings.TrimSpace(gitOutput(t, repository, "rev-parse", "HEAD"))
	runGit(t, repository, "checkout", "main")
	ctx := context.Background()

	if commit, found, err := manager.TargetHolding(ctx, "main", local); err != nil || !found || commit != local {
		t.Fatalf("for a commit main holds TargetHolding() = %q, %v, %v, want main", commit, found, err)
	}
	if commit, found, err := manager.TargetHolding(ctx, "main", landed); err != nil || found {
		t.Fatalf("with no copy holding it TargetHolding() = %q, %v, %v, want none", commit, found, err)
	}
	// Git's remote-tracking branch has the landing; the local branch does not.
	runGit(t, repository, "update-ref", "refs/remotes/origin/main", landed)
	if commit, found, err := manager.TargetHolding(ctx, "main", landed); err != nil || !found || commit != landed {
		t.Fatalf("from the fetched copy TargetHolding() = %q, %v, %v, want %s", commit, found, err, landed)
	}
	if _, _, err := manager.TargetHolding(ctx, "main", "not-a-commit"); err == nil {
		t.Fatal("TargetHolding() accepted a commit that is not a full commit id")
	}
}
