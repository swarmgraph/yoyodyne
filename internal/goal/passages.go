package goal

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The line a work item's notes keep for each agreed passage it serves
// (docs/designs/delivery-made-real.md, rulings 2, 3 and 12), beside the line
// they keep for its goal. Like that line it is only ever added, so the newest
// one for a passage is the item's current claim.

// PassagePrefix opens the line.
const PassagePrefix = "Serves passage:"

// MaxServedPassages is the most passages one item is read as serving, and the
// most one tracker action may name.
const MaxServedPassages = 10

// ServedPassage is one agreed passage an item serves: its document, its
// identity in that document's header, and the revision the document stood at
// when the link was recorded.
type ServedPassage struct {
	Document string
	Passage  string
	Revision int
}

var passageLine = regexp.MustCompile(`^` + PassagePrefix + ` (\S+) (p[0-9]{1,9}\.[0-9]{1,9}) at revision ([0-9]{1,9})$`)

// Note is the line that records the link. Everything that writes one goes
// through here, so what is written is always what PassagesIn reads back.
func (p ServedPassage) Note() string {
	return fmt.Sprintf("%s %s %s at revision %d", PassagePrefix, p.Document, p.Passage, p.Revision)
}

// Same reports whether both name one passage, at whatever revision.
func (p ServedPassage) Same(other ServedPassage) bool {
	return p.Document == other.Document && p.Passage == other.Passage
}

// PassagesIn is the passages a work item's notes say it serves, newest line
// first: only the newest line for each passage counts, and only the
// MaxServedPassages passages recorded most recently.
func PassagesIn(notes string) []ServedPassage {
	var serving []ServedPassage
	lines := strings.Split(notes, "\n")
	for _, line := range slices.Backward(lines) {
		found := passageLine.FindStringSubmatch(strings.TrimSpace(line))
		if found == nil {
			continue
		}
		revision, err := strconv.Atoi(found[3])
		if err != nil {
			continue
		}
		passage := ServedPassage{Document: found[1], Passage: found[2], Revision: revision}
		if slices.ContainsFunc(serving, passage.Same) {
			continue
		}
		if serving = append(serving, passage); len(serving) == MaxServedPassages {
			break
		}
	}
	return serving
}
