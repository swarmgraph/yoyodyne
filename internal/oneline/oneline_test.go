package oneline

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestFoldCollapsesWhitespaceAndLeavesAFittingLineUnmarked(t *testing.T) {
	got := Fold("  git failed:\n\tnot a repository  \n", 160)
	if got != "git failed: not a repository" {
		t.Fatalf("Fold = %q", got)
	}
}

func TestFoldCutsOnARuneBoundaryAndMarksTheCut(t *testing.T) {
	// Every em dash is three bytes, so a ten-byte bound lands inside one.
	got := Fold(strings.Repeat("—", 10), 10)
	if !utf8.ValidString(got) {
		t.Fatalf("Fold cut mid-rune: %q", got)
	}
	if got != "———"+Marker {
		t.Fatalf("Fold = %q, want three whole dashes and the marker", got)
	}
}

func TestFoldTrimsTheSpaceTheCutLeavesBeforeTheMarker(t *testing.T) {
	got := Fold("abcd efgh", 5)
	if got != "abcd"+Marker {
		t.Fatalf("Fold = %q", got)
	}
}

func TestFoldAtAZeroBoundIsTheMarkerAlone(t *testing.T) {
	if got := Fold("anything", 0); got != Marker {
		t.Fatalf("Fold = %q", got)
	}
	if got := Fold("", 0); got != "" {
		t.Fatalf("Fold of nothing = %q", got)
	}
}

func TestShortenCutsBetweenWordsAndSaysWhereTheRestIs(t *testing.T) {
	rest := "the record keeps it whole"
	value := "finding a: the guide says one thing; finding b: the design says another"
	for limit := len(Shortened) + len(rest) + 2; limit < len(value); limit++ {
		got := Shorten(value, rest, limit)
		if len(got) > limit {
			t.Fatalf("Shorten at %d = %q, %d bytes", limit, got, len(got))
		}
		if !strings.HasSuffix(got, Shortened+rest+"]") {
			t.Fatalf("Shorten at %d = %q, want it to end saying where the rest is", limit, got)
		}
		kept := strings.TrimSuffix(strings.TrimSuffix(got, Shortened+rest+"]"), " ")
		if kept != "" && !strings.HasPrefix(value, kept) {
			t.Fatalf("Shorten at %d kept %q, which is not the start of the value", limit, kept)
		}
		if kept != "" && len(kept) < len(value) && value[len(kept)] != ' ' && !strings.ContainsAny(value[len(kept):len(kept)+1], ",;:") {
			t.Fatalf("Shorten at %d = %q, which ends inside a word", limit, got)
		}
	}
	if got := Shorten(" fits\n here ", rest, 40); got != "fits here" {
		t.Fatalf("Shorten of a fitting line = %q", got)
	}
	if got := Shorten(strings.Repeat("—", 40), rest, len(Shortened)+len(rest)+10); !utf8.ValidString(got) {
		t.Fatalf("Shorten of one long word cut mid-rune: %q", got)
	}
}

func TestBoundCutsOnARuneBoundaryAndLeavesNoMarker(t *testing.T) {
	got := Bound("ab "+strings.Repeat("—", 10), 10)
	if !utf8.ValidString(got) {
		t.Fatalf("Bound cut mid-rune: %q", got)
	}
	if got != "ab ——" {
		t.Fatalf("Bound = %q, want two whole dashes and no marker", got)
	}
	if got := Bound("  fits\n", 10); got != "fits" {
		t.Fatalf("Bound of a fitting line = %q", got)
	}
}
