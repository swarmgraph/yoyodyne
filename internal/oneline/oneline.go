// Package oneline folds prose into one bounded line. It is its own package
// because the fold is wanted by packages that cannot import one another —
// internal/backend and internal/cli among them — and a fold copied into each is
// a fix that has to be made in every copy.
package oneline

import (
	"strings"
	"unicode/utf8"
)

// Marker is what a folded line ends with when it was cut.
const Marker = "..."

// Fold collapses every run of whitespace in value to a single space, so a
// multi-line message becomes one line, and bounds the result to limit bytes
// before Marker. The cut falls on a rune boundary, because what is folded here
// is prose somebody wrote and half a rune is not a shorter line but a broken
// one. A value that already fits comes back folded and unmarked.
func Fold(value string, limit int) string {
	folded := strings.Join(strings.Fields(value), " ")
	if len(folded) <= limit {
		return folded
	}
	return cut(folded, limit) + Marker
}

// Bound is Fold without the marker: the folded line cut on a rune boundary to at
// most limit bytes, for a record whose bound leaves no room for one or whose
// reader is told some other way that it was cut.
func Bound(value string, limit int) string {
	folded := strings.Join(strings.Fields(value), " ")
	if len(folded) <= limit {
		return folded
	}
	return cut(folded, limit)
}

// Shortened opens the note Shorten ends a shortened line on.
const Shortened = "[shortened here; "

// Shorten is Fold for prose a reader may need the rest of: where the folded
// line is longer than limit bytes, it is cut at the last space that leaves room
// for a note, never inside a word, and ends on that note, which says it was
// shortened and then says rest, where the whole text is and how to read it. A
// value that already fits comes back folded and unmarked. Where not even its
// first word fits, the note is all that is left.
func Shorten(value, rest string, limit int) string {
	folded := strings.Join(strings.Fields(value), " ")
	if len(folded) <= limit {
		return folded
	}
	note := Shortened + strings.TrimSpace(rest) + "]"
	room := limit - len(note) - 1
	if room <= 0 {
		if len(note) <= limit {
			return note
		}
		return cut(note, limit)
	}
	// kept is a prefix of folded; it ends inside a word where the byte after it
	// is not the space between two words, and then that part of a word is
	// dropped.
	kept := cut(folded, room)
	if len(kept) < len(folded) && folded[len(kept)] != ' ' {
		kept = strings.TrimRightFunc(kept, func(r rune) bool { return r != ' ' })
	}
	kept = strings.TrimRight(kept, " ,;:")
	if kept == "" {
		return note
	}
	return kept + " " + note
}

func cut(folded string, limit int) string {
	end := max(limit, 0)
	for end > 0 && !utf8.RuneStart(folded[end]) {
		end--
	}
	return strings.TrimSpace(folded[:end])
}
