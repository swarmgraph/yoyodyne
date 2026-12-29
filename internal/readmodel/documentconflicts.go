package readmodel

// The contradictions the Conflicts view on the page for one document lists
// (docs/designs/document-tree-as-the-specification.md, sections 6 and 7): each
// one the document checks recorded that this document is on either side of,
// with both passages, when it was found, what is still not known, and who moves
// it next. The view's other kinds of conflict have no record to be read from
// yet, and the page says so itself.

import (
	"context"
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
	// Unknown is what is still not known, and Next who moves it next, in words.
	Unknown []string `json:"unknown"`
	Next    string   `json:"next"`
}

// documentConflicts is every contradiction the reading records with line on
// either side. passages is line's text as read; the other document's is what
// the reading kept, or read at its commit.
func documentConflicts(ctx context.Context, reading DesignDocuments, line TreeDocument, passages []artifact.PassageReading, read func(ctx context.Context, commit, path string) ([]byte, error)) []DocumentConflict {
	conflicts := []DocumentConflict{}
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
	conflict := DocumentConflict{Here: here, There: there, Commit: found.Commit, At: found.At, Moved: found.Moved, Unmarked: found.Unmarked, Unknown: []string{}}
	gone := func(title string) {
		conflict.Unknown = append(conflict.Unknown, fmt.Sprintf("Whether the two still disagree: the words quoted from %s are no longer in its text, and no check has compared the two since.", title))
	}
	if passage, held := passageQuoted(passages, here); held {
		conflict.Passage = passage.Address
	} else {
		gone(shortTitle(line))
	}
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
				conflict.OtherAddress = passageAddress(other, passage.Address)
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
		"Which of the two is meant: "+which+", and nobody has settled it yet.",
		"What the product does: no test, check or review is named against either passage.")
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
