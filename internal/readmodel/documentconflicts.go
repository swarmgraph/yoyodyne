package readmodel

// The contradictions the Conflicts view on the page for one document lists
// (docs/designs/document-tree-as-the-specification.md, sections 6 and 7): each
// one the document checks recorded that this document is on either side of,
// with both passages, when it was found, what is still not known, and who moves
// it next. The view's other kinds are read apart from this: the agreed passages
// the product breaks and the ones not checked, with the state of each side of a
// contradiction, in documentstandings.go, and work based on an older revision
// in passagedelivery.go.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// DocumentConflict is one recorded contradiction, as the document being read
// is on one side of it. Here and There are the two passages as they were
// quoted when it was found.
type DocumentConflict struct {
	Here string `json:"here"`
	// Passage is the address, in the text read, of the passage Here comes
	// from, empty where the text no longer holds those words.
	Passage string `json:"passage,omitempty"`
	// Other names the other document, and OtherAddress is where its passage is
	// read, or the document where its text no longer holds the words. An
	// invariant has no page, so its OtherAddress is empty and OtherSays says
	// what it is and where it is filed.
	Other        string `json:"other"`
	OtherAddress string `json:"other_address"`
	OtherSays    string `json:"other_says,omitempty"`
	There        string `json:"there"`
	// Commit is what both were read at, and At when it was found. Moved is why
	// it was later placed on the document now marked, empty for most.
	Commit string    `json:"commit"`
	At     time.Time `json:"at"`
	Moved  string    `json:"moved,omitempty"`
	// Related says in words how the two documents are joined, which is why
	// they were compared.
	Related string `json:"related"`
	// Unmarked says neither document is marked as needing an update, because
	// both are product documents.
	Unmarked bool `json:"unmarked,omitempty"`
	// MarksThis says the document being read is the one marked, so it is the
	// one labelled as disagreeing with another.
	MarksThis bool `json:"marks_this,omitempty"`
	// Evidence is each side whose passage has evidence named for it, for the
	// page to link to how it is checked. The side with none is said in Unknown.
	Evidence []ConflictEvidence `json:"evidence,omitempty"`
	sides    []conflictSide
	// Unknown is what is still not known, and Next who moves it next, in words.
	Unknown []string `json:"unknown"`
	Next    string   `json:"next"`
}

// ConflictEvidence is one side of a contradiction whose passage has evidence
// named for it. Passage is its identity where it is this document's own, and
// Address the page that shows how it is checked where it is the other's.
type ConflictEvidence struct {
	Says    string `json:"says"`
	Passage string `json:"passage,omitempty"`
	Address string `json:"address,omitempty"`
}

// conflictSide is the document and passage one of those is, by the key
// ReadDocumentStandings gives its state under: the identity of this document's
// own passage, or the address of the other's.
type conflictSide struct {
	key, identity string
	line          TreeDocument
}

// evidencedPassage is a document's header as read at the reading's commit, asked
// whether the passage at an address has evidence named for it. It gives that
// passage's identity, and empty where none is named.
func evidencedPassage(ctx context.Context, reading DesignDocuments, line TreeDocument, address string, read func(ctx context.Context, commit, path string) ([]byte, error)) (string, error) {
	version := readVersion(ctx, reading.Commit, line, read)
	if problem := version.problem + version.headerProblem; problem != "" {
		return "", errors.New(problem)
	}
	passage, found := version.passageNamed(address)
	if !found || len(version.header.EvidenceFor(passage.ID)) == 0 {
		return "", nil
	}
	return passage.ID, nil
}

// evidenceNamed records which side of a contradiction has evidence named for
// its passage, and says of the others that none is. A side whose words its text
// no longer holds, and an invariant, have no passage evidence could be named
// for. other is empty where the other document is not in the tree.
func (c *DocumentConflict) evidenceNamed(ctx context.Context, reading DesignDocuments, line, other TreeDocument, there string, read func(ctx context.Context, commit, path string) ([]byte, error)) {
	var without []string
	side := func(of TreeDocument, title, address string, link func(identity string) ConflictEvidence) {
		if address == "" {
			without = append(without, title)
			return
		}
		identity, err := evidencedPassage(ctx, reading, of, address, read)
		switch {
		case err != nil:
			c.Unknown = append(c.Unknown, fmt.Sprintf("Whether a test, check or review is named against the passage in %s: its header could not be read.", title))
		case identity == "":
			without = append(without, title)
		default:
			named := link(identity)
			c.sides = append(c.sides, conflictSide{key: named.Passage + named.Address, identity: identity, line: of})
			named.Says = fmt.Sprintf("Evidence is named for the passage in %s.", title)
			c.Evidence = append(c.Evidence, named)
		}
	}
	side(line, shortTitle(line), c.Passage, func(identity string) ConflictEvidence { return ConflictEvidence{Passage: identity} })
	side(other, c.Other, there, func(identity string) ConflictEvidence {
		return ConflictEvidence{Address: passageCheckedAddress(other, identity)}
	})
	switch len(without) {
	case 1:
		c.Unknown = append(c.Unknown, fmt.Sprintf("What the product does about the passage in %s: no test, check or review is named against it.", without[0]))
	case 2:
		c.Unknown = append(c.Unknown, "What the product does: no test, check or review is named against either passage.")
	}
}

// passageCheckedAddress is the page for a document with one passage open and
// the panel saying how it is checked beside it.
func passageCheckedAddress(line TreeDocument, identity string) string {
	return line.Address + "?panel=verification#" + identity
}

// documentConflicts is every contradiction the reading records with line on
// either side. passages is line's text as read; the other document's is what
// the reading kept, or read at its commit.
func documentConflicts(ctx context.Context, reading DesignDocuments, line TreeDocument, passages []artifact.PassageReading, read func(ctx context.Context, commit, path string) ([]byte, error)) []DocumentConflict {
	conflicts := []DocumentConflict{}
	read = readOnce(read)
	for _, found := range reading.contradictions() {
		if found.Lower == line.ID || found.Upper == line.ID {
			conflicts = append(conflicts, documentConflict(ctx, reading, line, passages, found, read))
		}
	}
	return conflicts
}

// contradictions is every contradiction the reading shows: those that mark a
// document, then those that mark neither of two.
func (d DesignDocuments) contradictions() []doccoverage.Contradiction {
	var found []doccoverage.Contradiction
	for _, listed := range d.Documents {
		found = append(found, listed.Contradictions...)
	}
	return append(found, d.Unmarked...)
}

// unmarkedShown is the contradictions between two product documents that are
// shown, texts being each document's text as it is read now. Neither being
// marked, no revision settles one by itself, so one is left out once either
// document has been revised since it was found and no longer holds the words
// quoted from it (docs/designs/contradictions-across-branches.md, section 3).
// A text that could not be read leaves nothing out.
func unmarkedShown(documents []doccoverage.Document, checks map[string]doccoverage.CheckResult, texts map[string]string) []doccoverage.Contradiction {
	byID := make(map[string]doccoverage.Document, len(documents))
	for _, document := range documents {
		byID[document.ID] = document
	}
	gone := func(id, quoted string, at time.Time) bool {
		document := byID[id]
		text, read := texts[id]
		if !read || !at.Before(document.Revised) {
			return false
		}
		// The check cuts a long quotation short with three dots.
		quoted = strings.TrimSuffix(quoted, "...")
		_, held := passageQuoted(artifact.ReadPassages(artifact.Kind(document.Kind), text), quoted)
		return !held && !strings.Contains(plainWords(text), plainWords(quoted))
	}
	return slices.DeleteFunc(doccoverage.Unmarked(documents, checks), func(found doccoverage.Contradiction) bool {
		return gone(found.Lower, found.LowerPassage, found.At) || gone(found.Upper, found.UpperPassage, found.At)
	})
}

func documentConflict(ctx context.Context, reading DesignDocuments, line TreeDocument, passages []artifact.PassageReading, found doccoverage.Contradiction, read func(ctx context.Context, commit, path string) ([]byte, error)) DocumentConflict {
	otherID, here, there := found.Upper, found.LowerPassage, found.UpperPassage
	if found.Upper == line.ID {
		otherID, here, there = found.Lower, found.UpperPassage, found.LowerPassage
	}
	other, known := reading.FindTreeDocument(otherID)
	invariant := false
	if !known {
		at := slices.IndexFunc(reading.invariants, func(each TreeDocument) bool { return each.ID == otherID })
		if invariant = at >= 0; invariant {
			other, known = reading.invariants[at], true
		}
	}
	conflict := DocumentConflict{Here: here, There: there, Commit: found.Commit, At: found.At, Moved: found.Moved, Unmarked: found.Unmarked, MarksThis: found.Lower == line.ID && !found.Unmarked, Unknown: []string{}}
	gone := func(title string) {
		conflict.Unknown = append(conflict.Unknown, fmt.Sprintf("Whether the two still disagree: the words quoted from %s are no longer in its text, and no check has compared the two since.", title))
	}
	if passage, held := passageQuoted(passages, here); held {
		conflict.Passage = passage.Address
	} else {
		gone(shortTitle(line))
	}
	otherPassage := ""
	if !known {
		conflict.Other = otherID
		conflict.Unknown = append(conflict.Unknown, fmt.Sprintf("Whether it still matters: %s is no longer in the document tree.", otherID))
	} else {
		conflict.Other, conflict.OtherAddress = shortTitle(other), other.Address
		if invariant {
			conflict.OtherSays = fmt.Sprintf("%s is an active architectural invariant, which has no page of its own here. It is filed at %s.", conflict.Other, other.Path)
		}
		text, kept := reading.texts[other.ID]
		if !kept {
			if content, err := read(ctx, reading.Commit, other.Path); err != nil {
				conflict.Unknown = append(conflict.Unknown, fmt.Sprintf("Whether %s still says so: its text could not be read.", conflict.Other))
			} else if text, err = artifact.DocumentBody(content); err != nil {
				text, kept = string(content), true
			} else {
				kept = true
			}
		}
		if kept {
			if passage, held := passageQuoted(artifact.ReadPassages(artifact.Kind(other.Kind), text), there); !held {
				gone(conflict.Other)
			} else if !invariant {
				otherPassage, conflict.OtherAddress = passage.Address, passageAddress(other, passage.Address)
			}
		}
	}
	marked, markedTitle := line, shortTitle(line)
	if found.Lower != line.ID {
		marked, markedTitle = other, conflict.Other
	}
	otherTitle := conflict.Other
	if marked.ID != line.ID {
		otherTitle = shortTitle(line)
	}
	conflict.Related = found.Related.Says(markedTitle, otherTitle)
	which := fmt.Sprintf("the check marks %s as the one to update %s", markedTitle, markedBecause(found))
	if found.Unmarked {
		which = "neither is marked as the one to update, because both are product documents"
	}
	conflict.Unknown = append(conflict.Unknown,
		"Which of the two is meant: "+which+", and nobody has settled it yet.")
	conflict.evidenceNamed(ctx, reading, line, other, otherPassage, read)
	if found.Unmarked {
		conflict.Next = fmt.Sprintf("The %s, who owns both.", domain.RoleProductManager.Title())
		return conflict
	}
	conflict.Next = fmt.Sprintf("The owner of %s, which is marked as needing an update.", markedTitle)
	if owner, owned := artifact.Owner(artifact.Kind(marked.Kind)); owned {
		conflict.Next = fmt.Sprintf("The %s, who owns %s, which is marked as needing an update.", owner.Title(), markedTitle)
	}
	return conflict
}

// markedBecause says why the marked document is the one marked, by the rule
// for how the two are joined (doccoverage.Place), or that it was moved there.
func markedBecause(found doccoverage.Contradiction) string {
	switch {
	case found.Moved != "":
		return "because the document upkeep turn on the other found this one wrong"
	case found.Related.InTree():
		return "by where it sits in the tree"
	case found.Related == doccoverage.RelationSupports:
		return "because it says in its header that it supports the other"
	case found.Related == doccoverage.RelationSupportedBy:
		return "because the other is a product document, which is never marked"
	}
	return "by what kind of document each is and which links to the other"
}
