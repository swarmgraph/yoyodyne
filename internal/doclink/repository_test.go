package doclink

// The check itself, run over this repository rather than over a fixture. This
// is the whole point of the package: the fixtures above prove the checker works,
// and this is what makes a broken link in this project's documentation fail a
// declared check instead of costing a reviewer a paragraph saying they could not
// verify it.
//
// It runs under `make test`, which is one of this project's declared checks, so
// it is checked on every verify pass of every run — including each repair — for
// the same reason the artifact and goals gates beside it are.
//
// Where the broken link is decides what happens about it. Most of this
// repository's Markdown is a developer's to edit, and a link broken there still
// fails here. A link written inside an artifact home is in a document every
// developer's diff refuses, so a fragment there naming a heading its file does
// not carry is escalated to the role that owns that home and fails `yoyo
// artifact check` instead — see internal/governeddoc. A link there naming a file
// the change in hand moved or deleted still fails here, because that change is
// the one to stop (repository_links_test.go, reportLinkProblems).

import (
	"path/filepath"
	"strings"
	"testing"
)

// repositoryRoot is the checkout these tests run in, reached from the package
// directory. The documents are read where they actually live rather than from a
// copy, because a copy is exactly what cannot have the link that is broken.
const repositoryRoot = "../.."

// releasePreamble is appended to every release's notes by scripts/release-body.sh
// and handed to `gh release create --notes-file` by .github/workflows/release.yml.
const releasePreamble = ".github/release-notes-preamble.md"

// The one link in this repository that a later change here cannot correct. The
// preamble points a newcomer at the README's getting-started section as the
// repo-root URL, because release notes are read on the forge rather than in a
// checkout, and that text is published: every release already out carries it,
// and nothing this repository does afterwards rewrites those notes. So the
// anchor is frozen — docs/docs-map.md records it as Tier 1 — and the test above
// is what holds the freeze, by resolving the URL against the README the same as
// any other link.
//
// This asserts the coverage rather than the link: the test above already fails
// when the heading moves, and would go on passing in silence if the URL spelling
// stopped being resolved at all. What is checked here is that the preamble's
// fragments are still being looked for in the README, so the freeze cannot be
// lost by a change to the checker any more than by a change to the README.
func TestThePublishedReleaseNotesLinkIntoTheReadmeIsHeldByThisChecker(t *testing.T) {
	t.Parallel()

	content, err := read(filepath.Join(repositoryRoot, filepath.FromSlash(releasePreamble)))
	if err != nil {
		t.Fatalf("read %s: %v", releasePreamble, err)
	}
	home := forgeHome(repositoryRoot)
	if home == "" {
		t.Fatal("this repository's forge home could not be derived from go.mod, so no link written as a URL into it is resolved")
	}
	// A README with no headings at all is the restructure this guards against,
	// arrived at without touching the checkout: every fragment the preamble points
	// into the README is then a fragment the README does not carry.
	moved := map[string]map[string]bool{"README.md": {}, releasePreamble: {}}
	carried, err := carriedBy(repositoryRoot)
	if err != nil {
		t.Fatalf("carriedBy() error = %v", err)
	}
	problems := problemsIn(repositoryRoot, home, releasePreamble, content, moved, carried)
	if len(problems) == 0 {
		t.Fatalf("%s makes no link into the README that this checker resolves, so a heading it names could move and every published release's notes would point at nothing with no check to say so", releasePreamble)
	}
	for _, problem := range problems {
		if !strings.Contains(problem.Reason, "README.md carries no heading") {
			t.Errorf("a problem reported against a README with no headings names something else: %s", problem)
		}
	}
}
