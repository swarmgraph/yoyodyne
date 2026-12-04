package buildpieces

import (
	"slices"
	"testing"
)

// pageDesign is shaped as the dashboard page design was: a section of fixes
// with bold names and expected sizes, and other lists around it that are not
// pieces.
const pageDesign = "# One design pass over the page\n\n" +
	"## What is wrong\n\n- **Not a piece.** The tiles repeat the sections.\n\n" +
	"## The fixes, in order\n\nEach is sized to the work item size rule.\n\n" +
	"1. **Merge queue entries and the read model's times (about 400 lines, Go).** A handed back entry counted as finished.\n" +
	"2. **One folding control, ten rows on load, one column (about 550 lines).** The heading button on every list.\n" +
	"   - an indented detail line, not a piece\n" +
	"3. Words and times on the page. The problem kind labels.\n\n" +
	"```\n1. **Inside a code block.** Not a piece.\n```\n\n" +
	"## How to tell the work is done\n\n1. Not a piece either.\n"

func TestOfReadsTheSectionOfPiecesInTheDocumentsOwnWords(t *testing.T) {
	t.Parallel()

	want := []string{
		"Merge queue entries and the read model's times",
		"One folding control, ten rows on load, one column",
		"Words and times on the page",
	}
	if got := Of(pageDesign); !slices.Equal(got, want) {
		t.Fatalf("Of() = %q, want %q", got, want)
	}
	numbered := "## 7. Build pieces, for the Lead Product Manager to admit\n\n- The overlap list: worked out from the records.\n### A sub-heading stays inside\n- A second piece\n## Next\n- outside\n"
	if got := Of(numbered); !slices.Equal(got, []string{"The overlap list", "A second piece"}) {
		t.Fatalf("Of(numbered heading) = %q", got)
	}
	for _, none := range []string{"# Title\n\n## Why\n\n1. A reason, not a piece.\n", "## Which cause explains it, and what fixes it\n\n1. Not a piece.\n", ""} {
		if got := Of(none); len(got) != 0 {
			t.Fatalf("Of(%q) = %q, want no pieces", none, got)
		}
	}
}

// A revision names as new only the pieces the revision before it did not,
// whatever their punctuation.
func TestNewLeavesOutThePiecesTheEarlierRevisionNamed(t *testing.T) {
	t.Parallel()

	if got := New(pageDesign+"\nA later paragraph.\n", pageDesign); len(got) != 0 {
		t.Fatalf("New(unchanged pieces) = %q, want none", got)
	}
	added := pageDesign + "\n## Build pieces\n\n- **Merge queue entries, and the read model's times.**\n- A fourth piece\n"
	if got := New(added, pageDesign); !slices.Equal(got, []string{"A fourth piece"}) {
		t.Fatalf("New(one piece added) = %q, want only the added piece", got)
	}
	if got := New(pageDesign, ""); len(got) != 3 {
		t.Fatalf("New(new document) = %q, want all three", got)
	}
}
