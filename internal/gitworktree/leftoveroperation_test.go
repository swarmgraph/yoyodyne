package gitworktree

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

// A developer who brings another commit into the checkout with a merge or a
// cherry-pick that stopped part-way, and leaves it unfinished because commits
// are the harness's, leaves Git's record of that operation behind. The commit
// the harness then makes of the checkout is still its own: one parent, the
// commit the branch stood at, and the harness identity, so the next commit
// step accepts it. Finishing the developer's merge instead would bring the
// merged commit's history in with it, and finishing the cherry-pick would take
// the picked commit's author, and either is refused at the next commit step as
// a recorded commit that does not carry the harness identity.
func TestTheCommitStepCommitsOnlyTheCheckoutWhateverOperationTheDeveloperLeftInProgress(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		resolved bool
		start    func(t *testing.T, path, conflicting, clean string)
	}{
		{
			name: "an unfinished merge",
			start: func(t *testing.T, path, _, clean string) {
				runGit(t, path, "merge", "--no-commit", "--no-ff", clean)
			},
		},
		{
			name:     "a merge stopped on a conflict and resolved by hand",
			resolved: true,
			start: func(t *testing.T, path, conflicting, _ string) {
				gitStops(t, path, "merge", conflicting)
				writeFile(t, path, "shared.txt", "both sides, resolved by hand\n")
			},
		},
		{
			name:     "a cherry-pick stopped on a conflict and resolved by hand",
			resolved: true,
			start: func(t *testing.T, path, conflicting, _ string) {
				gitStops(t, path, "cherry-pick", conflicting)
				writeFile(t, path, "shared.txt", "both sides, resolved by hand\n")
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			repository := newRepository(t)
			conflicting, clean := somebodyElsesCommits(t, repository)
			manager := newManager(t, repository, filepath.Join(t.TempDir(), "worktrees"))
			worktree, err := manager.Create(ctx, CreateRequest{RunID: testRunID, WorkItemID: "yoyodyne-left-merging", BaseRef: "HEAD", TargetBranch: "main"})
			if err != nil {
				t.Fatalf("Create() error = %v", err)
			}

			tc.start(t, worktree.Path, conflicting, clean)
			writeFile(t, worktree.Path, "work.txt", "the developer's change\n")

			first, err := manager.CommitAttempt(ctx, worktree, "")
			if err != nil {
				t.Fatalf("first CommitAttempt() error = %v", err)
			}
			worktree.HarnessCommit = first

			// The next attempt's commit step reads the recorded commit back, which
			// is where the refusal came.
			writeFile(t, worktree.Path, "more.txt", "the next attempt's change\n")
			second, err := manager.CommitAttempt(ctx, worktree, "")
			if err != nil {
				t.Fatalf("second CommitAttempt() error = %v", err)
			}
			if parents := strings.Fields(gitOutput(t, worktree.Path, "log", "-1", "--format=%P", first)); len(parents) != 1 || parents[0] != worktree.BaseCommit {
				t.Fatalf("the harness's commit has parents %v, want only the base %s", parents, worktree.BaseCommit)
			}
			if identity := strings.TrimSpace(gitOutput(t, worktree.Path, "log", "-1", "--format=%ae %ce", first)); identity != harnessCommitAuthorEmail+" "+harnessCommitAuthorEmail {
				t.Fatalf("the harness's commit carries %q, want the harness identity", identity)
			}
			if got := strings.TrimSpace(gitOutput(t, worktree.Path, "show", first+":shared.txt")); tc.resolved && got != "both sides, resolved by hand" {
				t.Fatalf("the harness's commit holds shared.txt = %q, want what the developer left", got)
			}
			if parents := strings.Fields(gitOutput(t, worktree.Path, "log", "-1", "--format=%P", second)); len(parents) != 1 || parents[0] != first {
				t.Fatalf("the second commit has parents %v, want only %s", parents, first)
			}
		})
	}
}

// The merge the harness starts itself, to bring the team's branch in, is the
// one operation in progress the commit step finishes rather than clears: the
// worktree names it, and the commit is the merge of the base and that commit.
func TestTheCommitStepStillFinishesTheMergeTheHarnessStarted(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repository := newRepository(t)
	conflicting, _ := somebodyElsesCommits(t, repository)
	manager := newManager(t, repository, filepath.Join(t.TempDir(), "worktrees"))
	worktree, err := manager.Create(ctx, CreateRequest{RunID: testRunID, WorkItemID: "yoyodyne-team-merge", BaseRef: "HEAD", TargetBranch: "main"})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	worktree.MergedCommit = conflicting
	paths, err := manager.StartMerge(ctx, worktree, conflicting, "yoyodyne: bring the team's branch in")
	if err != nil {
		t.Fatalf("StartMerge() error = %v", err)
	}
	if len(paths) == 0 || paths[0] != "shared.txt" {
		t.Fatalf("StartMerge() conflicts = %v, want shared.txt", paths)
	}
	writeFile(t, worktree.Path, "shared.txt", "both sides, resolved by hand\n")

	merge, err := manager.CommitAttempt(ctx, worktree, "")
	if err != nil {
		t.Fatalf("CommitAttempt() error = %v", err)
	}
	if parents := strings.Fields(gitOutput(t, worktree.Path, "log", "-1", "--format=%P", merge)); len(parents) != 2 || parents[0] != worktree.BaseCommit || parents[1] != conflicting {
		t.Fatalf("the harness's commit has parents %v, want the base %s and the merged %s", parents, worktree.BaseCommit, conflicting)
	}
	worktree.HarnessCommit = merge
	if err := manager.VerifyOwnedHead(ctx, worktree); err != nil {
		t.Fatalf("VerifyOwnedHead() on the finished merge error = %v", err)
	}
}

// A recorded commit whose history holds somebody else's commit is still
// refused: the fix makes the harness's commit its own, and leaves the check
// exactly as strict.
func TestARecordedMergeOfSomebodyElsesCommitIsStillRefused(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repository := newRepository(t)
	_, clean := somebodyElsesCommits(t, repository)
	manager := newManager(t, repository, filepath.Join(t.TempDir(), "worktrees"))
	worktree, err := manager.Create(ctx, CreateRequest{RunID: testRunID, WorkItemID: "yoyodyne-foreign-merge", BaseRef: "HEAD", TargetBranch: "main"})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	runGit(t, worktree.Path, "-c", "user.name="+harnessCommitAuthorName, "-c", "user.email="+harnessCommitAuthorEmail,
		"merge", "--quiet", "--no-ff", "-m", "a merge in the harness's name", clean)
	worktree.HarnessCommit = strings.TrimSpace(gitOutput(t, worktree.Path, "rev-parse", "HEAD"))
	writeFile(t, worktree.Path, "work.txt", "the developer's change\n")

	if _, err := manager.CommitAttempt(ctx, worktree, ""); err == nil || !strings.Contains(err.Error(), "does not carry the harness identity") {
		t.Fatalf("CommitAttempt() error = %v, want the refusal of a history holding somebody else's commit", err)
	}
}

// somebodyElsesCommits makes two commits by the repository's own identity,
// which is not the harness's, on branches beside main and forked before main's
// last commit, as main moving under a run is: one that conflicts with main in
// shared.txt and one that merges cleanly. main is checked out again afterwards.
func somebodyElsesCommits(t *testing.T, repository string) (conflicting, clean string) {
	t.Helper()
	commit := func(branch, file, content string) string {
		runGit(t, repository, "checkout", "--quiet", "-b", branch, "main")
		writeFile(t, repository, file, content)
		runGit(t, repository, "add", file)
		runGit(t, repository, "commit", "--quiet", "-m", "somebody else's "+file)
		return strings.TrimSpace(gitOutput(t, repository, "rev-parse", "HEAD"))
	}
	conflicting = commit("conflicting", "shared.txt", "somebody else's side\n")
	clean = commit("clean", "other.txt", "somebody else's file\n")
	runGit(t, repository, "checkout", "--quiet", "main")
	writeFile(t, repository, "shared.txt", "main's side\n")
	runGit(t, repository, "add", "shared.txt")
	runGit(t, repository, "commit", "--quiet", "-m", "main's shared.txt")
	return conflicting, clean
}

// gitStops runs a Git command the test expects to stop part-way, such as a
// merge that meets a conflict.
func gitStops(t *testing.T, repository string, args ...string) {
	t.Helper()
	if output, err := attemptGit(repository, args...); err == nil {
		t.Fatalf("git %s succeeded, want it to stop part-way: %s", strings.Join(args, " "), output)
	}
}
