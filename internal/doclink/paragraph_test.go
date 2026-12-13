package doclink

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// Links are read a paragraph at a time: a link whose text wraps onto the next
// line is found by the broken-link check and by the tree check alike, and is
// reported at the line its address starts on.

func TestAWrappedLinkIsFoundByBothChecks(t *testing.T) {
	t.Parallel()

	root := newRepository(t)
	write(t, root, "docs/parts/queue.md", `# Queue

See [the design that
says why](../designs/queue.md) and the rest.
`)
	write(t, root, "docs/designs/queue.md", "# Queue design\n")

	if problems := check(t, root); len(problems) != 0 {
		t.Fatalf("problems = %v", problems)
	}
	content := contentOf(t, root, "docs/parts/queue.md")
	if got := LinkTargets(root, "docs/parts/queue.md", content); !reflect.DeepEqual(got, []string{"docs/designs/queue.md"}) {
		t.Fatalf("LinkTargets() = %v, want the wrapped link's target", got)
	}
}

func TestAWrappedLinkToAMissingFileIsReportedWhereItsAddressStarts(t *testing.T) {
	t.Parallel()

	root := newRepository(t)
	write(t, root, "docs/guide.md", `# Guide

A paragraph with [a link whose
text runs onto a third
line](designs/gone.md), and then [a second
one](
designs/also-gone.md).
`)

	problems := check(t, root)
	if len(problems) != 2 {
		t.Fatalf("problems = %v", problems)
	}
	if problems[0].Target != "designs/gone.md" || problems[0].Line != 5 || !problems[0].Gone() {
		t.Fatalf("first problem = %#v, want designs/gone.md at line 5", problems[0])
	}
	if problems[1].Target != "designs/also-gone.md" || problems[1].Line != 7 {
		t.Fatalf("second problem = %#v, want designs/also-gone.md at line 7, where its address starts", problems[1])
	}
}

func TestALinkInsideACodeBlockOrACodeSpanIsNotALink(t *testing.T) {
	t.Parallel()

	root := newRepository(t)
	write(t, root, "docs/guide.md", "# Guide\n\n"+
		"```markdown\n[an example](designs/gone.md)\n[one that\nwraps](designs/gone.md)\n```\n\n"+
		"A span that wraps `[an\nexample](designs/gone.md)` is not a link either.\n")

	if problems := check(t, root); len(problems) != 0 {
		t.Fatalf("problems = %v", problems)
	}
	if got := LinkTargets(root, "docs/guide.md", contentOf(t, root, "docs/guide.md")); len(got) != 0 {
		t.Fatalf("LinkTargets() = %v, want none", got)
	}
}

func TestAnAddressThatBreaksAcrossLinesIsNotALink(t *testing.T) {
	t.Parallel()

	root := newRepository(t)
	write(t, root, "docs/guide.md", `# Guide

A [plain address](designs/
gone.md) and an [angled one](<designs/
gone.md>) are not read as links.
`)

	if problems := check(t, root); len(problems) != 0 {
		t.Fatalf("problems = %v", problems)
	}
	if got := LinkTargets(root, "docs/guide.md", contentOf(t, root, "docs/guide.md")); len(got) != 0 {
		t.Fatalf("LinkTargets() = %v, want none", got)
	}
}

func TestABlankLineEndsAParagraphSoTextCannotWrapAcrossIt(t *testing.T) {
	t.Parallel()

	got := linksIn("[text that\n\nbreaks](designs/gone.md)\n\n[whole](a.md)\n")
	want := []writtenLink{{line: 5, written: "a.md"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("linksIn() = %v, want %v", got, want)
	}
}

func contentOf(t *testing.T, root, relative string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(relative)))
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}
