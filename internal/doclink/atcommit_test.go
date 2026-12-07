package doclink

import (
	"context"
	"os/exec"
	"strings"
	"testing"
)

// A document checked against a commit is checked against what the commit
// holds, never the checkout: a guide only on disk is missing there, and once a
// later commit carries it, with the heading linked, the same link resolves.
func TestADocumentCheckedAtACommitReadsTheCommitNotTheCheckout(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	write(t, root, "docs/designs/old.md", "# Old\n\n## Kept\n")
	gitIn(t, root, "init", "--quiet")
	gitIn(t, root, "add", "--all")
	gitIn(t, root, "-c", "user.name=test", "-c", "user.email=test@example.invalid", "commit", "--quiet", "-m", "first")
	first := headOf(t, root)

	// On disk, not in the first commit.
	write(t, root, "docs/guides/moved.md", "# Moved\n\n## Publishing\n")
	body := "# Design\n\nSee [the guide](../guides/moved.md#publishing) and [the old one](old.md#kept).\n"

	problems, err := CheckDocumentAtCommit(context.Background(), root, first, "docs/designs/new.md", body)
	if err != nil {
		t.Fatalf("CheckDocumentAtCommit() error = %v", err)
	}
	if len(problems) != 1 || problems[0].Line != 3 || problems[0].Target != "../guides/moved.md#publishing" || !strings.Contains(problems[0].Reason, "docs/guides/moved.md is not in the repository") {
		t.Fatalf("problems at the first commit = %v", problems)
	}

	gitIn(t, root, "add", "--all")
	gitIn(t, root, "-c", "user.name=test", "-c", "user.email=test@example.invalid", "commit", "--quiet", "-m", "move")
	problems, err = CheckDocumentAtCommit(context.Background(), root, headOf(t, root), "docs/designs/new.md", body)
	if err != nil || len(problems) != 0 {
		t.Fatalf("problems at the second commit = %v, %v", problems, err)
	}

	// A heading the commit's copy does not carry is still found missing.
	problems, err = CheckDocumentAtCommit(context.Background(), root, headOf(t, root), "docs/designs/new.md", "[gone](../guides/moved.md#no-such-heading)\n")
	if err != nil || len(problems) != 1 {
		t.Fatalf("problems for a missing heading = %v, %v", problems, err)
	}
}

// A commit the repository does not have is a check that could not be run, not
// a document with no broken links.
func TestACommitTheRepositoryLacksIsAnError(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	write(t, root, "README.md", "# Readme\n")
	gitIn(t, root, "init", "--quiet")
	gitIn(t, root, "add", "--all")
	gitIn(t, root, "-c", "user.name=test", "-c", "user.email=test@example.invalid", "commit", "--quiet", "-m", "first")

	if _, err := CheckDocumentAtCommit(context.Background(), root, "no-such-branch", "docs/new.md", "[x](../README.md)\n"); err == nil {
		t.Fatal("CheckDocumentAtCommit() error = nil, want an error for a commit the repository lacks")
	}
	if _, err := CheckDocumentAtCommit(context.Background(), root, "--all", "docs/new.md", "x\n"); err == nil {
		t.Fatal("CheckDocumentAtCommit() error = nil, want an error for an option given as a commit")
	}
}

func headOf(t *testing.T, root string) string {
	t.Helper()

	output, err := exec.Command("git", "-C", root, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatalf("rev-parse: %v", err)
	}
	return strings.TrimSpace(string(output))
}
