package doclink_test

// A change that moves or deletes a file other documents still link to. The
// guides move once took docs/team-mode-scope.md into docs/guides/team-mode/
// while two designs still linked to the old path, and the check let it land:
// both links were found, but they were written in documents no developer's
// change may edit, so each was escalated to the architect and `make test` stayed
// green. These tests replay that move on a Git repository of their own and hold
// the check to failing it, and to failing only the change that made the move.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/doclink"
)

// artifactHomes is the configuration the repository's own test routes by, with
// the default homes, so a design is a document a developer's change may not
// edit.
func artifactHomes() config.Config {
	return config.Config{Product: config.Product{
		ID:             "example",
		Specifications: "docs/product",
		Designs:        "docs/designs",
		Decisions:      "docs/decisions",
		Invariants:     "docs/decisions/invariants",
	}}
}

// writeFiles writes each file under root, making the folders it needs.
func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// git runs one Git command in root, reading none of the machine's own Git
// settings, so a signing or hook setting there cannot change what it does.
func git(t *testing.T, root string, args ...string) {
	t.Helper()
	command := exec.Command("git", append([]string{"-C", root,
		"-c", "user.name=Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false"}, args...)...)
	command.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, output)
	}
}

// commitAll records everything in root as one commit on the branch checked out.
func commitAll(t *testing.T, root, message string) {
	t.Helper()
	git(t, root, "add", "-A")
	git(t, root, "commit", "-q", "-m", message)
}

// moveScopeGuide moves the scope guide where the guides move put it.
func moveScopeGuide(t *testing.T, root string) {
	t.Helper()
	moved := filepath.Join(root, "docs", "guides", "team-mode")
	if err := os.MkdirAll(moved, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(root, "docs", "team-mode-scope.md"), filepath.Join(moved, "team-mode-scope.md")); err != nil {
		t.Fatal(err)
	}
	// The move's own change repoints the link it may edit; the designs are the
	// ones it may not.
	writeFiles(t, root, map[string]string{"README.md": "# Example\n\nThe [scope](docs/guides/team-mode/team-mode-scope.md).\n"})
}

// teamModeRepository is the shape of the repository before the move, committed
// on main: the scope guide at the top of docs, and the two designs linking to
// it, each on the line given.
func teamModeRepository(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"docs/team-mode-scope.md": "# Team mode scope\n\n## What a team shares\n",
		"docs/designs/integrating-to-a-local-branch.md": "# Integrating to a local branch\n\n" +
			"Who works on the branch is [the team mode scope](../team-mode-scope.md).\n",
		"docs/designs/working-alongside-other-contributors.md": "# Working alongside other contributors\n\nSome prose.\n\n" +
			"See [what a team shares](../team-mode-scope.md#what-a-team-shares).\n",
		"README.md": "# Example\n\nThe [scope](docs/team-mode-scope.md).\n",
	})
	git(t, root, "init", "-q", "-b", "main")
	commitAll(t, root, "before the move")
	return root
}

// route runs the routing the repository's own test uses, with the change read
// from main as it reads it from origin/main, and returns what it failed and
// what it escalated.
func route(t *testing.T, root string) (failed, escalated []string) {
	t.Helper()
	problems, err := doclink.Check(root)
	if err != nil {
		t.Fatalf("Check() error = %v", err)
	}
	movedHere, found := movedByChange(root)
	if !found {
		t.Fatal("no commit the change starts from was found in a repository with a main branch")
	}
	reportLinkProblems(artifactHomes(), problems, movedHere,
		func(format string, args ...any) { failed = append(failed, fmt.Sprintf(format, args...)) },
		func(format string, args ...any) { escalated = append(escalated, fmt.Sprintf(format, args...)) },
	)
	return failed, escalated
}

// containsAll reports whether one report names every one of the wanted pieces.
func containsAll(reports []string, wanted ...string) bool {
	for _, report := range reports {
		found := true
		for _, want := range wanted {
			if !strings.Contains(report, want) {
				found = false
				break
			}
		}
		if found {
			return true
		}
	}
	return false
}

func TestMovingAFileFailsWhileADesignStillLinksToTheOldPath(t *testing.T) {
	t.Parallel()

	root := teamModeRepository(t)
	if failed, escalated := route(t, root); len(failed)+len(escalated) != 0 {
		t.Fatalf("before the move: failed = %v, escalated = %v, want nothing", failed, escalated)
	}

	// Committed on a branch of its own, as a change is when it is checked before
	// it lands.
	git(t, root, "checkout", "-q", "-b", "the-guides-move")
	moveScopeGuide(t, root)
	commitAll(t, root, "move the guides")

	failed, escalated := route(t, root)
	if len(escalated) != 0 {
		t.Errorf("escalated = %v, want each link to the moved file failed rather than escalated", escalated)
	}
	if len(failed) != 2 {
		t.Fatalf("failed = %v, want one failure for each design still linking to the old path", failed)
	}
	for _, want := range [][]string{
		{"docs/designs/integrating-to-a-local-branch.md line 3", "docs/team-mode-scope.md is not in the repository"},
		{"docs/designs/working-alongside-other-contributors.md line 5", "docs/team-mode-scope.md is not in the repository"},
	} {
		if !containsAll(failed, want...) {
			t.Errorf("no failure names %q:\n%s", want, strings.Join(failed, "\n"))
		}
	}
	// What to do about it has to be said, and editing the design is not it.
	if !containsAll(failed, "put docs/team-mode-scope.md back", "once the architect has pointed the link") {
		t.Errorf("the failure does not say to put the file back until the design's owner repoints the link:\n%s", strings.Join(failed, "\n"))
	}
}

func TestDeletingAFileFailsWhereverALinkToItIsWrittenOutsideTheHistory(t *testing.T) {
	t.Parallel()

	root := teamModeRepository(t)
	writeFiles(t, root, map[string]string{
		// A file in the history folder rightly points at what was there when it
		// was written, so its link is not one this fails over.
		"docs/history/an-old-account.md": "# An old account\n\nIt read [the scope](../team-mode-scope.md).\n",
		"README.md":                      "# Example\n",
	})
	if err := os.Remove(filepath.Join(root, "docs", "team-mode-scope.md")); err != nil {
		t.Fatal(err)
	}

	failed, escalated := route(t, root)
	if len(escalated) != 0 || len(failed) != 2 {
		t.Fatalf("failed = %v, escalated = %v, want the two designs' links failed and nothing else", failed, escalated)
	}
	if containsAll(failed, "docs/history/") {
		t.Errorf("a link in the history folder was failed:\n%s", strings.Join(failed, "\n"))
	}
}

// The other half: a heading missing from a file that is there is still the
// owner's to fix when the link is in a document only the owner may edit, so
// nothing about a protected document's other defects turns red here.
func TestAMissingHeadingInADesignIsStillEscalated(t *testing.T) {
	t.Parallel()

	root := teamModeRepository(t)
	writeFiles(t, root, map[string]string{"docs/team-mode-scope.md": "# Team mode scope\n\n## What the team holds in common\n"})

	failed, escalated := route(t, root)
	if len(failed) != 0 {
		t.Errorf("failed = %v, want a fragment in a design escalated rather than failed", failed)
	}
	if len(escalated) != 1 || !strings.Contains(escalated[0], "docs/designs/working-alongside-other-contributors.md") {
		t.Errorf("escalated = %v, want the one design whose fragment names a heading that is gone", escalated)
	}
}

// A link the change may edit, broken by the same move, fails as it always did,
// and says where to point it.
func TestALinkTheChangeMayEditToAMovedFileStillFails(t *testing.T) {
	t.Parallel()

	root := teamModeRepository(t)
	writeFiles(t, root, map[string]string{
		"docs/designs/integrating-to-a-local-branch.md":        "# Integrating to a local branch\n",
		"docs/designs/working-alongside-other-contributors.md": "# Working alongside other contributors\n",
	})
	if err := os.Remove(filepath.Join(root, "docs", "team-mode-scope.md")); err != nil {
		t.Fatal(err)
	}

	failed, escalated := route(t, root)
	if len(escalated) != 0 || len(failed) != 1 || !containsAll(failed, "README.md line 3", "This change moved or deleted docs/team-mode-scope.md: point the link at where it went") {
		t.Fatalf("failed = %v, escalated = %v, want the README's link failed with what to do", failed, escalated)
	}
}

// A link an earlier change already broke is not the change in hand's doing.
// The move is on main here, as a move that landed before this check existed is,
// so a later change that never touched the scope guide is checked: the designs'
// links are reported to their owner as before, and nothing fails, because
// failing them would stop every change until the architect repointed them.
func TestALinkBrokenByAMoveAlreadyOnMainIsNotTheNextChangesToFail(t *testing.T) {
	t.Parallel()

	root := teamModeRepository(t)
	moveScopeGuide(t, root)
	commitAll(t, root, "the guides move, already landed")
	git(t, root, "checkout", "-q", "-b", "an-unrelated-change")
	writeFiles(t, root, map[string]string{"docs/notes.md": "# Notes\n"})
	commitAll(t, root, "an unrelated change")

	failed, escalated := route(t, root)
	if len(failed) != 0 {
		t.Errorf("failed = %v, want nothing failed on a change that moved nothing", failed)
	}
	if len(escalated) != 2 || !containsAll(escalated, "docs/designs/integrating-to-a-local-branch.md") ||
		!containsAll(escalated, "docs/designs/working-alongside-other-contributors.md") {
		t.Errorf("escalated = %v, want both designs' links reported to their owner", escalated)
	}
}
