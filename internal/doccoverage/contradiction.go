package doccoverage

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
)

// Contradiction is a passage of one document that contradicts a passage of a
// document above it in the document tree, as the question asked after a
// document lands found it (internal/doccheck, contradiction.go;
// docs/designs/documents-pass.md, decision 15). It marks the lower of the two
// as needs update and refuses nothing.
type Contradiction struct {
	// Lower is the document marked needs update: the one further down the
	// tree, except that an overview contradicting a product document is the
	// one that is wrong (LowerOf).
	Lower string `json:"lower"`
	// Upper is the other document of the two.
	Upper string `json:"upper"`
	// LowerPassage and UpperPassage are the two passages, quoted.
	LowerPassage string `json:"lower_passage"`
	UpperPassage string `json:"upper_passage"`
	// Commit is the landing both documents were read at, and At when the
	// question was answered.
	Commit string    `json:"commit"`
	At     time.Time `json:"at"`
}

// Says is the contradiction in one sentence, quoting both passages.
func (c Contradiction) Says() string {
	return fmt.Sprintf("%s contradicts %s at %s: %s says %q, where %s says %q",
		c.Lower, c.Upper, short(c.Commit), c.Lower, c.LowerPassage, c.Upper, c.UpperPassage)
}

// productKinds are the kinds the product manager owns. Where the overview and
// one of them disagree, the overview is wrong, although the product home sits
// below it in the tree (docs/designs/documents-pass.md, decision 11).
func productKind(kind string) bool {
	switch artifact.Kind(kind) {
	case artifact.KindBrief, artifact.KindGoals, artifact.KindNonGoals, artifact.KindRules:
		return true
	}
	return false
}

// LowerOf says which of two documents that contradict each other is marked
// needs update, upper being the one higher in the tree: the lower, unless the
// upper is the overview and the lower a product document.
func LowerOf(upper, lower Document) (marked, other Document) {
	if upper.Kind == string(artifact.KindOverview) && productKind(lower.Kind) {
		return upper, lower
	}
	return lower, upper
}

// Ancestors is the chain of documents above document, its parent first, read
// from each document's parent. A parent that names no document in force, or a
// loop, ends the chain.
func Ancestors(documents []Document, document Document) []Document {
	byID := make(map[string]Document, len(documents))
	for _, each := range documents {
		byID[each.ID] = each
	}
	seen := map[string]bool{document.ID: true}
	var chain []Document
	for parent := document.Parent; parent != "" && !seen[parent]; {
		above, found := byID[parent]
		if !found {
			break
		}
		seen[parent] = true
		chain = append(chain, above)
		parent = above.Parent
	}
	return chain
}

// Children is every document whose parent is document, in the order given.
func Children(documents []Document, document Document) []Document {
	var children []Document
	for _, each := range documents {
		if each.Parent == document.ID && each.ID != document.ID {
			children = append(children, each)
		}
	}
	return children
}

// standingContradictions is what the check holds of the document as the lower
// of two, less what the document's own revision since has answered.
func standingContradictions(document Document, check CheckResult) []Contradiction {
	var standing []Contradiction
	for _, found := range check.Contradictions {
		if !found.At.Before(document.Revised) {
			standing = append(standing, found)
		}
	}
	return standing
}

// Contradicted is every document in force that a standing contradiction marks
// needs update, with what it contradicts, in id order. It reads only the
// headers and the record of document checks, so a role's turn and a developer
// run can name them without reading the target branch's history; Stand puts
// the same documents at needs update.
func Contradicted(documents []Document, checks map[string]CheckResult) []ContradictedDocument {
	var found []ContradictedDocument
	for _, document := range documents {
		if standing := standingContradictions(document, checks[document.ID]); len(standing) > 0 {
			found = append(found, ContradictedDocument{Document: document, Contradictions: standing})
		}
	}
	sort.SliceStable(found, func(i, j int) bool { return found[i].Document.ID < found[j].Document.ID })
	return found
}

// ContradictedDocument is one document a standing contradiction marks needs
// update.
type ContradictedDocument struct {
	Document       Document
	Contradictions []Contradiction
	// Held says epic mode is on and no open epic covers the document, so it is
	// held until epic mode ends (held.go). The reader of the open epics sets
	// it; Contradicted leaves it false.
	Held bool
}

// maxNamedInLine bounds how many documents the count at the top of a turn
// names; the rest are counted.
const maxNamedInLine = 10

// ContradictionLine is the count of contradicted documents in one line, for
// the top of a role's turn, naming those that cover code and what each
// contradicts, and how many are held until epic mode ends. It is empty where
// none is contradicted.
func ContradictionLine(found []ContradictedDocument) string {
	if len(found) == 0 {
		return ""
	}
	var named []string
	covering, held := 0, 0
	for _, each := range found {
		if each.Held {
			held++
		}
		if !each.Document.DescribesCode() {
			continue
		}
		covering++
		if len(named) < maxNamedInLine {
			var uppers []string
			for _, contradiction := range each.Contradictions {
				uppers = append(uppers, contradiction.Upper)
			}
			mark := ""
			if each.Held {
				mark = ", " + HeldLabel
			}
			named = append(named, fmt.Sprintf("%s (against %s%s)", each.Document.ID, strings.Join(uppers, ", "), mark))
		}
	}
	said := fmt.Sprintf("Documents contradicting another document in the document tree: %d, each marked needs update; nothing is refused for them, and the document upkeep run revises them.", len(found))
	switch {
	case covering == 0:
		said += " None of them covers code."
	case covering > len(named):
		said += fmt.Sprintf(" Those covering code: %s, and %d more.", strings.Join(named, "; "), covering-len(named))
	default:
		said += " Those covering code: " + strings.Join(named, "; ") + "."
	}
	switch held {
	case 0:
		return said
	case 1:
		return said + " 1 of them is " + HeldLabel + ", because no open epic covers it; it is " + strings.TrimPrefix(HeldReleaseAny, "each is ") + "."
	}
	return said + fmt.Sprintf(" %d of them are %s, because no open epic covers them; %s.", held, HeldLabel, HeldReleaseAny)
}

// contradicted puts a document a standing contradiction marks on the list at
// needs update, saying what it contradicts beside whatever else was found.
func contradicted(standing Standing, listed bool, document Document, found []Contradiction) Standing {
	if !listed {
		standing = Standing{Document: document, CheckedAt: document.CheckedAt}
	}
	standing.Contradictions = found
	var says []string
	for _, contradiction := range found {
		says = append(says, contradiction.Says())
	}
	finding := strings.Join(says, "; ")
	if standing.State != StateNeedsUpdate {
		earliest := found[0].At
		for _, contradiction := range found[1:] {
			if contradiction.At.Before(earliest) {
				earliest = contradiction.At
			}
		}
		standing.State, standing.DueSince, standing.BuiltOnly = StateNeedsUpdate, earliest, false
	}
	if standing.Finding != "" {
		finding += "; " + standing.Finding
	}
	standing.Finding = finding
	return standing
}
