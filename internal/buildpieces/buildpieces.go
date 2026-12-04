// Package buildpieces reads the pieces to build that an architect's design or
// ruling names, in the document's own words.
//
// A section of pieces is one whose heading opens "Build pieces", "Pieces" or
// "Fixes", after any section number and a leading "The"; it runs to the next
// heading of the same level or higher, and its pieces are the lines in it that
// open a numbered or bulleted list item without indentation. A piece is called
// by its bold opening where it has one, and otherwise by its first sentence,
// without a closing aside such as an expected size.
//
// The run store reads it to say which landed documents name pieces the Lead
// Product Manager has not been woken for (runstate.State.DesignPiecesWaiting),
// and her wake reads it to list them (internal/orchestrator,
// designlandingwake.go).
package buildpieces

import (
	"regexp"
	"strings"
	"unicode"
)

// maxNameBytes bounds how long a piece's name is kept.
const maxNameBytes = 200

var (
	headingLine   = regexp.MustCompile(`^(#{2,6})\s+(.+?)\s*#*\s*$`)
	sectionNumber = regexp.MustCompile(`^\d+(\.\d+)*[.)]?\s+`)
	pieceLine     = regexp.MustCompile(`^(?:\d+[.)]|[-*+])\s+(.+)$`)
	trailingAside = regexp.MustCompile(`\s*\([^()]*\)[\s.:;,]*$`)
)

// Of is the pieces content names, in the order it names them, and none where
// it has no section of pieces.
func Of(content string) []string {
	var pieces []string
	inSection, level, fenced := false, 0, false
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimRight(line, " \t\r")
		if strings.HasPrefix(strings.TrimSpace(trimmed), "```") {
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}
		if heading := headingLine.FindStringSubmatch(trimmed); heading != nil {
			depth := len(heading[1])
			if inSection && depth <= level {
				inSection = false
			}
			if !inSection && piecesHeading(heading[2]) {
				inSection, level = true, depth
			}
			continue
		}
		if !inSection {
			continue
		}
		if item := pieceLine.FindStringSubmatch(trimmed); item != nil {
			if name := pieceName(item[1]); name != "" {
				pieces = append(pieces, name)
			}
		}
	}
	return pieces
}

// New is the pieces content names that before, the revision it replaces, did
// not. A new document's pieces are all new.
func New(content, before string) []string {
	earlier := map[string]bool{}
	for _, piece := range Of(before) {
		earlier[Words(piece)] = true
	}
	var pieces []string
	for _, piece := range Of(content) {
		if !earlier[Words(piece)] {
			pieces = append(pieces, piece)
		}
	}
	return pieces
}

// Words is text in lower case with everything but letters and digits read as
// a space, so wording is compared whatever its punctuation and spacing.
func Words(text string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}), " ")
}

// piecesHeading reports a heading that opens a section of pieces.
func piecesHeading(text string) bool {
	text = strings.ToLower(sectionNumber.ReplaceAllString(strings.TrimSpace(text), ""))
	text = strings.TrimPrefix(text, "the ")
	for _, opening := range []string{"build pieces", "pieces", "fixes"} {
		if text == opening || strings.HasPrefix(text, opening+" ") || strings.HasPrefix(text, opening+",") || strings.HasPrefix(text, opening+":") {
			return true
		}
	}
	return false
}

// pieceName is what a piece is called.
func pieceName(text string) string {
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "**") {
		if end := strings.Index(text[2:], "**"); end > 0 {
			text = text[2 : 2+end]
		}
	} else {
		for _, stop := range []string{". ", ": ", " — "} {
			if at := strings.Index(text, stop); at > 0 {
				text = text[:at]
			}
		}
	}
	text = trailingAside.ReplaceAllString(text, "")
	text = strings.Join(strings.Fields(strings.TrimRight(strings.TrimSpace(text), ".:;,")), " ")
	if len(text) > maxNameBytes {
		cut := strings.LastIndex(text[:maxNameBytes], " ")
		if cut <= 0 {
			cut = maxNameBytes
		}
		text = strings.ToValidUTF8(text[:cut], "") + " …"
	}
	return text
}
