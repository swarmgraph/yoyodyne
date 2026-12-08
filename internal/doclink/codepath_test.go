package doclink

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The rule for paths written in code formatting (docs/designs/documents-pass.md,
// decision 2): in a guide, a part description, README.md or docs/README.md, a
// span in backticks that is a repository path has to name something that is
// there.

// codePathRepository is a fixture with the folders a path's first segment is
// matched against, and one file and one folder each path below can name.
func codePathRepository(t *testing.T) string {
	t.Helper()

	root := newRepository(t)
	write(t, root, "internal/doclink/doclink.go", "package doclink\n")
	write(t, root, "docs/configuration.md", "# Configuration\n\n## Checks\n")
	return root
}

func TestABrokenPathInCodeFormattingIsReportedInEachDocumentHeldToTheRule(t *testing.T) {
	t.Parallel()

	for _, document := range []string{"README.md", "docs/README.md", "docs/parts/checks.md", "docs/guides/setup.md", "docs/guides/configuration/runs.md"} {
		t.Run(document, func(t *testing.T) {
			t.Parallel()

			root := codePathRepository(t)
			write(t, root, document, "# Title\n\nThe code is in `internal/doclink/gone.go` now.\n")

			problems := check(t, root)
			if len(problems) != 1 {
				t.Fatalf("problems = %v", problems)
			}
			problem := problems[0]
			if problem.Path != document || problem.Line != 3 || problem.Target != "internal/doclink/gone.go" {
				t.Fatalf("problem = %#v", problem)
			}
			if !strings.Contains(problem.Reason, "internal/doclink/gone.go is not in the repository") {
				t.Fatalf("reason = %q", problem.Reason)
			}
		})
	}
}

func TestAPathInCodeFormattingThatIsThereIsNotReported(t *testing.T) {
	t.Parallel()

	root := codePathRepository(t)
	write(t, root, "docs/parts/checks.md", "# Checks\n\n"+
		"A file `internal/doclink/doclink.go`, a folder `internal/doclink` and `internal/doclink/`,\n"+
		"a heading `docs/configuration.md#checks`, and this description itself, `docs/parts/checks.md`.\n")

	if problems := check(t, root); len(problems) != 0 {
		t.Fatalf("problems = %v", problems)
	}
}

func TestAPathInCodeFormattingNamingAMissingHeadingIsReported(t *testing.T) {
	t.Parallel()

	root := codePathRepository(t)
	write(t, root, "README.md", "# Readme\n\nSee `docs/configuration.md#product-specifications`.\n")

	problems := check(t, root)
	if len(problems) != 1 || problems[0].Target != "docs/configuration.md#product-specifications" {
		t.Fatalf("problems = %v", problems)
	}
	if !strings.Contains(problems[0].Reason, "carries no heading") {
		t.Fatalf("reason = %q", problems[0].Reason)
	}
}

// A placeholder, a pattern, a command and anything whose first segment is not a
// folder at the repository root is not a path in this repository, so none of
// them is reported, however little of it exists.
func TestPlaceholdersPatternsAndOtherSpansAreNotReported(t *testing.T) {
	t.Parallel()

	root := codePathRepository(t)
	write(t, root, "docs/guides/setup.md", "# Setup\n\n"+
		"A placeholder `docs/<id>.md`, a pattern `internal/*/missing.go`, a variable `$TMPDIR/internal/x`,\n"+
		"a command `go test ./internal/missing`, a remote `origin/main`, a module `github.com/owner/repo`,\n"+
		"a path in the reader's project `src/app/main.py`, a relative one `./internal/missing`,\n"+
		"an absolute one `/internal/missing`, and a word with no slash `missing.go`.\n")

	if problems := check(t, root); len(problems) != 0 {
		t.Fatalf("problems = %v", problems)
	}
}

// A path under .git, .dolt, dist or node_modules is passed over whatever the
// checkout holds there, so a guide naming one gets the same answer in a
// worktree, where .git is a file, and in a fresh clone, where it is a folder;
// a missing path anywhere else on the same line is still reported.
func TestPathsUnderUntrackedFoldersAreNotReportedWhetherGitIsAFileOrAFolder(t *testing.T) {
	t.Parallel()

	for _, checkout := range []struct {
		name string
		make func(t *testing.T, root string)
	}{
		{"git is a folder", func(t *testing.T, root string) {
			write(t, root, ".git/HEAD", "ref: refs/heads/main\n")
		}},
		{"git is a file", func(t *testing.T, root string) {
			write(t, root, ".git", "gitdir: /elsewhere/.git/worktrees/run\n")
		}},
	} {
		t.Run(checkout.name, func(t *testing.T) {
			t.Parallel()

			root := codePathRepository(t)
			checkout.make(t, root)
			for _, folder := range []string{".dolt", "dist", "node_modules"} {
				write(t, root, folder+"/present", "\n")
			}
			write(t, root, "docs/guides/setup.md", "# Setup\n\n"+
				"The lock is `.git/index.lock`, the store `.dolt/noms/LOCK`, the build `dist/yoyo_darwin_arm64.tar.gz`,\n"+
				"and a package `node_modules/playwright/README.md`; the code is in `internal/doclink/gone.go`.\n")

			problems := check(t, root)
			if len(problems) != 1 || problems[0].Target != "internal/doclink/gone.go" {
				t.Fatalf("problems = %v", problems)
			}
		})
	}
}

// In a Git checkout a path counts as there only when Git carries it: tracked,
// or untracked and not ignored, as a run's own new file is before the harness
// commits it. A built file on this machine's disk, ignored as bin/yoyo is, is
// reported missing exactly as it is on GitHub, where nobody built it; so is a
// committed file since deleted, and a folder whose only files are ignored is
// not a repository folder at all.
func TestAPathInCodeFormattingCountsOnlyWhenGitCarriesIt(t *testing.T) {
	t.Parallel()

	root := codePathRepository(t)
	write(t, root, ".gitignore", "/bin/*\n!/bin/yoyo-account\n/build/\n")
	write(t, root, "bin/yoyo-account", "#!/bin/sh\n")
	write(t, root, "internal/doclink/removed.go", "package doclink\n")
	gitIn(t, root, "init", "--quiet")
	gitIn(t, root, "add", "--all")
	gitIn(t, root, "-c", "user.name=test", "-c", "user.email=test@example.invalid", "commit", "--quiet", "-m", "fixture")

	// Built after the commit, as `make build` does: on disk, ignored, uncommitted.
	write(t, root, "bin/yoyo", "binary\n")
	write(t, root, "build/output.txt", "built\n")
	// A new file the change adds, not yet committed: in the change's commit.
	write(t, root, "internal/doclink/added.go", "package doclink\n")
	if err := os.Remove(filepath.Join(root, "internal", "doclink", "removed.go")); err != nil {
		t.Fatalf("Remove() error = %v", err)
	}
	write(t, root, "docs/guides/setup.md", "# Setup\n\n"+
		"Run `bin/yoyo` or `bin/yoyo-account`, read `internal/doclink/added.go` and `internal/doclink/removed.go`,\n"+
		"and see `build/output.txt`.\n")

	problems := check(t, root)
	if len(problems) != 2 {
		t.Fatalf("problems = %v", problems)
	}
	if problems[0].Target != "bin/yoyo" || problems[1].Target != "internal/doclink/removed.go" {
		t.Fatalf("problems = %v", problems)
	}
	if !strings.Contains(problems[0].Reason, "bin/yoyo is not in the repository: Git neither tracks it nor would commit it") {
		t.Fatalf("reason = %q", problems[0].Reason)
	}
}

func gitIn(t *testing.T, root string, arguments ...string) {
	t.Helper()

	command := exec.Command("git", append([]string{"-C", root}, arguments...)...)
	command.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", arguments, err, output)
	}
}

// A code block is an example rather than a sentence about the repository, so a
// path inside one is passed over; only spans in running text are checked.
func TestAPathInsideAFencedBlockIsNotReported(t *testing.T) {
	t.Parallel()

	root := codePathRepository(t)
	write(t, root, "README.md", "# Readme\n\n```sh\ncat `internal/doclink/gone.go`\n```\n")

	if problems := check(t, root); len(problems) != 0 {
		t.Fatalf("problems = %v", problems)
	}
}

// Designs, decisions, release notes, accounts of past failures and every other
// document not named by the rule keep the paths they name, because they record
// what was true when they were written.
func TestDocumentsOutsideTheRuleAreNotHeldToIt(t *testing.T) {
	t.Parallel()

	root := codePathRepository(t)
	for _, document := range []string{"docs/designs/old.md", "docs/decisions/old.md", "docs/releases/v0.1.0.md", "docs/diagnoses/old.md", "docs/history/diagnoses/old.md", "docs/operations.md", "internal/doclink/README.md"} {
		write(t, root, document, "# Old\n\nThe code was in `internal/doclink/gone.go`.\n")
	}

	if problems := check(t, root); len(problems) != 0 {
		t.Fatalf("problems = %v", problems)
	}
}

// A role's document is checked before it is filed, so a part description
// written from a conversation is held to the rule at that point too.
func TestADocumentCheckedBeforeItIsFiledIsHeldToTheRule(t *testing.T) {
	t.Parallel()

	root := codePathRepository(t)
	problems, err := CheckDocument(root, "docs/parts/checks.md", "# Checks\n\nIn `internal/doclink/gone.go`, and in `docs/parts/checks.md`.\n")
	if err != nil {
		t.Fatalf("CheckDocument() error = %v", err)
	}
	if len(problems) != 1 || problems[0].Target != "internal/doclink/gone.go" {
		t.Fatalf("problems = %v", problems)
	}
}
