package artifact

// What a part description has to be: six sections in one order, and small
// enough to read whole.
//
// A part description says how one part of the product works now, for a
// developer or reviewer about to change it (docs/designs/design-document-upkeep.md,
// section 3). Every run is handed the ones covering the code it touches, so the
// shape is fixed and the size is bounded: a reader always finds the same six
// questions answered in the same place, and what a run is handed stays small.
// A part that cannot be described within the limit is split into two parts.
//
// The architect creates one and decides what it covers. A developer whose
// change makes one untrue corrects it in that same change, and may change
// every section but RulesSection, which records design decisions: a correction
// there is refused by the reviewer and proposed to the architect instead. That
// half is the reviewer's judgment rather than a check here, because only the
// change says who edited the file and why.

import (
	"errors"
	"fmt"
	"strings"
)

// MaxPartBytes bounds a part description below its header. The header is left
// out because its revision log grows with every amendment, and a description
// that stayed the same length must not be pushed over by its own history.
const MaxPartBytes = 16 << 10

// RulesSection is the section of a part description that records design
// decisions: the one a developer's correction may not change.
const RulesSection = "Rules that must hold"

// PartSections are the headings every part description carries, in the order
// it carries them.
func PartSections() []string {
	return []string{
		"What the part does",
		RulesSection,
		"What it connects to",
		"Where its code is",
		"How to test it",
		"Known traps",
	}
}

// PartProblems reports what keeps body, the document below a part
// description's header, from being one: a size over MaxPartBytes, and each
// section that is missing or out of order. A section is a heading at any level
// whose words are the section's name, compared without regard to case or a
// closing full stop; other headings may stand between them.
func PartProblems(body string) error {
	var problems []error
	if size := len(strings.TrimSpace(body)); size > MaxPartBytes {
		problems = append(problems, fmt.Errorf("a part description is %d bytes below its header, limit is %d; split the part into two", size, MaxPartBytes))
	}
	headings := documentHeadings(body)
	next := 0
	for _, section := range PartSections() {
		found := -1
		for index := next; index < len(headings); index++ {
			if sameSection(headings[index].text, section) {
				found = index
				break
			}
		}
		if found < 0 {
			if earlier := findSection(headings[:next], section); earlier {
				problems = append(problems, fmt.Errorf("a part description's section %q comes after the sections that follow it; the sections are, in order: %s", section, renderSections()))
			} else {
				problems = append(problems, fmt.Errorf("a part description has no section %q; the sections are, in order: %s", section, renderSections()))
			}
			continue
		}
		next = found + 1
	}
	return errors.Join(problems...)
}

// checkPart holds a document of the part kind to PartProblems, and passes
// every other kind.
func checkPart(kind Kind, body string) error {
	if kind != KindPart {
		return nil
	}
	return PartProblems(body)
}

func findSection(headings []documentHeading, section string) bool {
	for _, heading := range headings {
		if sameSection(heading.text, section) {
			return true
		}
	}
	return false
}

func sameSection(text, section string) bool {
	return strings.EqualFold(strings.TrimSuffix(strings.TrimSpace(text), "."), section)
}

func renderSections() string {
	quoted := make([]string, 0, len(PartSections()))
	for _, section := range PartSections() {
		quoted = append(quoted, fmt.Sprintf("%q", section))
	}
	return strings.Join(quoted, ", ")
}
