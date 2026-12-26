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
	// Moved is set where the contradiction was first found against Upper, and
	// a document upkeep turn on Upper answered that Lower is the one that is
	// wrong (internal/doccheck, upkeep.go): it says why. Empty where the
	// question asked after a landing placed the contradiction.
	Moved string `json:"moved,omitempty"`
}

// Says is the contradiction in one sentence, quoting both passages.
func (c Contradiction) Says() string {
	said := fmt.Sprintf("%s contradicts %s at %s: %s says %q, where %s says %q",
		c.Lower, c.Upper, short(c.Commit), c.Lower, c.LowerPassage, c.Upper, c.UpperPassage)
	if c.Moved != "" {
		said += fmt.Sprintf(", and the document upkeep turn on %s found %s the one that is wrong: %s", c.Upper, c.Lower, c.Moved)
	}
	return said
}

// ProductKind says kind is one the product manager owns. Where the overview
// and one of them disagree, the overview is wrong, although the product home
// sits below it in the tree (docs/designs/documents-pass.md, decision 11), so
// no contradiction is ever marked on such a document.
func ProductKind(kind string) bool {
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
	if upper.Kind == string(artifact.KindOverview) && ProductKind(lower.Kind) {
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
// the top of a role's turn. It names the ones the document upkeep run will
// revise that cover code, and, apart from them, every document held until epic
// mode ends, with why it is held and how it is released, since the upkeep run
// does not revise those. Each named document says what it contradicts. It is
// empty where none is contradicted.
func ContradictionLine(found []ContradictedDocument) string {
	if len(found) == 0 {
		return ""
	}
	var revised, held []ContradictedDocument
	for _, each := range found {
		if each.Held {
			held = append(held, each)
		} else {
			revised = append(revised, each)
		}
	}
	said := fmt.Sprintf("Documents contradicting another document in the document tree: %d, each marked needs update; nothing is refused for them", len(found))
	if len(held) == 0 {
		said += ", and the document upkeep run revises them."
		return said + coveringSentence(revised, "Those covering code", "None of them covers code.")
	}
	said += fmt.Sprintf(". The document upkeep run revises %d of them.", len(revised))
	if len(revised) > 0 {
		said += coveringSentence(revised, "Those it revises that cover code", "None of those it revises covers code.")
	}
	named := make([]string, 0, min(len(held), maxNamedInLine))
	for _, each := range held[:min(len(held), maxNamedInLine)] {
		named = append(named, againstWhat(each))
	}
	list := strings.Join(named, "; ")
	if len(held) > len(named) {
		list += fmt.Sprintf(", and %d more", len(held)-len(named))
	}
	if len(held) == 1 {
		return said + fmt.Sprintf(" 1 of them is %s and is not revised until then, because no open epic covers it: %s. It is %s.",
			HeldLabel, list, strings.TrimPrefix(HeldReleaseAny, "each is "))
	}
	return said + fmt.Sprintf(" %d of them are %s and are not revised until then, because no open epic covers them: %s. %s%s.",
		len(held), HeldLabel, list, strings.ToUpper(HeldReleaseAny[:1]), HeldReleaseAny[1:])
}

// coveringSentence names the documents among these that cover code, up to
// maxNamedInLine and counting the rest, opening with lead; none is said where
// none covers code.
func coveringSentence(documents []ContradictedDocument, lead, none string) string {
	var named []string
	covering := 0
	for _, each := range documents {
		if !each.Document.DescribesCode() {
			continue
		}
		covering++
		if len(named) < maxNamedInLine {
			named = append(named, againstWhat(each))
		}
	}
	switch {
	case covering == 0:
		return " " + none
	case covering > len(named):
		return fmt.Sprintf(" %s: %s, and %d more.", lead, strings.Join(named, "; "), covering-len(named))
	}
	return " " + lead + ": " + strings.Join(named, "; ") + "."
}

// againstWhat is one document and what it contradicts, as the line names it.
func againstWhat(each ContradictedDocument) string {
	var uppers []string
	for _, contradiction := range each.Contradictions {
		uppers = append(uppers, contradiction.Upper)
	}
	return fmt.Sprintf("%s (against %s)", each.Document.ID, strings.Join(uppers, ", "))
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
