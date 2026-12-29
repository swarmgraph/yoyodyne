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
// they keep for its goal, and the line that says it no longer serves one (Ending
// a link). Like the goal's, both are only ever added, so the newest of either
// kind for a passage is the item's current claim.

// PassagePrefix opens the line that records a link, and EndedPrefix the one that
// ends it.
const (
	PassagePrefix = "Serves passage:"
	EndedPrefix   = "No longer serves passage:"
)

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

var (
	passageLine = regexp.MustCompile(`^` + PassagePrefix + ` (\S+) (p[0-9]{1,9}\.[0-9]{1,9}) at revision ([0-9]{1,9})$`)
	endedLine   = regexp.MustCompile(`^` + EndedPrefix + ` (\S+) (p[0-9]{1,9}\.[0-9]{1,9})$`)
)

// Note is the line that records the link. Everything that writes one goes
// through here, so what is written is always what PassagesIn reads back.
func (p ServedPassage) Note() string {
	return fmt.Sprintf("%s %s %s at revision %d", PassagePrefix, p.Document, p.Passage, p.Revision)
}

// EndedNote is the line that records that the item no longer serves the
// passage, at whatever revision. Everything that writes one goes through here.
func (p ServedPassage) EndedNote() string {
	return fmt.Sprintf("%s %s %s", EndedPrefix, p.Document, p.Passage)
}

// Same reports whether both name one passage, at whatever revision.
func (p ServedPassage) Same(other ServedPassage) bool {
	return p.Document == other.Document && p.Passage == other.Passage
}

// PassagesIn is the passages a work item's notes say it serves, newest line
// first: only the newest line of either kind for each passage counts, and only
// the MaxServedPassages passages recorded most recently. One it no longer serves
// takes none of those places.
func PassagesIn(notes string) []ServedPassage {
	var serving []ServedPassage
	for _, claim := range passageClaims(notes) {
		if claim.ended {
			continue
		}
		if serving = append(serving, claim.ServedPassage); len(serving) == MaxServedPassages {
			break
		}
	}
	return serving
}

// PassageEnded reports whether a work item's notes say it once served the
// passage and no longer does.
func PassageEnded(notes, document, passage string) bool {
	return slices.ContainsFunc(passageClaims(notes), func(claim passageClaim) bool {
		return claim.ended && claim.Same(ServedPassage{Document: document, Passage: passage})
	})
}

// HoldsPassageLine reports whether text holds a line of either kind.
func HoldsPassageLine(text string) bool { return len(passageClaims(text)) > 0 }

// passageClaim is what the newest line for one passage says: that the item
// serves it, or that it no longer does, which names no revision.
type passageClaim struct {
	ServedPassage
	ended bool
}

// passageClaims is the claim for each passage the notes name, newest first.
func passageClaims(notes string) []passageClaim {
	var claims []passageClaim
	for _, line := range slices.Backward(strings.Split(notes, "\n")) {
		line = strings.TrimSpace(line)
		var claim passageClaim
		if found := endedLine.FindStringSubmatch(line); found != nil {
			claim = passageClaim{ServedPassage{Document: found[1], Passage: found[2]}, true}
		} else if found := passageLine.FindStringSubmatch(line); found != nil {
			revision, err := strconv.Atoi(found[3])
			if err != nil {
				continue
			}
			claim = passageClaim{ServedPassage{Document: found[1], Passage: found[2], Revision: revision}, false}
		} else {
			continue
		}
		if !slices.ContainsFunc(claims, func(newer passageClaim) bool { return newer.Same(claim.ServedPassage) }) {
			claims = append(claims, claim)
		}
	}
	return claims
}
