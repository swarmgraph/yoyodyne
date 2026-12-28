package doccoverage

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
)

// Contradiction is a passage of one document that contradicts a passage of
// another it is joined to, by the document tree, by what its header supports
// or by a link, as the question asked after a document lands found it
// (internal/doccheck, contradiction.go; docs/designs/documents-pass.md,
// decision 15; docs/designs/contradictions-across-branches.md). It marks one
// of the two as needs update and refuses nothing.
type Contradiction struct {
	// Lower is the document marked needs update, as Place decides it: of two
	// joined by the tree, usually the one further down.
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
	// Related is how the two are joined, said of Lower. Empty is a finding
	// written before it was recorded, which was always of two joined by the
	// tree.
	Related Relation `json:"related,omitempty"`
}

// Says is the contradiction in one sentence, quoting both passages.
func (c Contradiction) Says() string {
	said := fmt.Sprintf("%s contradicts %s at %s: %s says %q, where %s says %q",
		c.Lower, c.Upper, short(c.Commit), c.Lower, c.LowerPassage, c.Upper, c.UpperPassage)
	if !c.Related.InTree() {
		said += "; " + c.Related.Says(c.Lower, c.Upper)
	}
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

// Relation is how one document is joined to another it is compared with, in
// the words the record keeps, where "it" is the document the relation is said
// of and "the other" the document it is joined to.
type Relation string

const (
	// RelationAbove and RelationBelow say where the other stands in the tree.
	RelationAbove Relation = "above it in the tree"
	RelationBelow Relation = "below it in the tree"
	// RelationSupports is the other named under supports in its header, and
	// RelationLinks a link in its text to the other.
	RelationSupports Relation = "it names the other as supporting it"
	RelationLinks    Relation = "it links to the other"
	// RelationSupportedBy and RelationLinkedBy are those two seen from the
	// other document.
	RelationSupportedBy Relation = "the other names it as supporting it"
	RelationLinkedBy    Relation = "the other links to it"
)

// Turned is the same relation, said of the other document.
func (r Relation) Turned() Relation {
	switch r {
	case RelationAbove:
		return RelationBelow
	case RelationBelow:
		return RelationAbove
	case RelationSupports:
		return RelationSupportedBy
	case RelationSupportedBy:
		return RelationSupports
	case RelationLinks:
		return RelationLinkedBy
	case RelationLinkedBy:
		return RelationLinks
	}
	return r
}

// InTree says the two are joined by the tree, as they were wherever no
// relation was recorded.
func (r Relation) InTree() bool {
	return r == "" || r == RelationAbove || r == RelationBelow
}

// Says is the relation with both documents named, it being the one the
// relation is said of.
func (r Relation) Says(it, other string) string {
	switch r {
	case "":
		return fmt.Sprintf("%s and %s sit one above the other in the tree", it, other)
	case RelationAbove:
		return fmt.Sprintf("%s is above %s in the tree", other, it)
	case RelationBelow:
		return fmt.Sprintf("%s is below %s in the tree", other, it)
	case RelationSupports:
		return fmt.Sprintf("%s names %s as supporting it", it, other)
	case RelationSupportedBy:
		return fmt.Sprintf("%s names %s as supporting it", other, it)
	case RelationLinks:
		return fmt.Sprintf("%s links to %s", it, other)
	case RelationLinkedBy:
		return fmt.Sprintf("%s links to %s", other, it)
	}
	return string(r)
}

// Related is one document a landed document is compared with, and how the
// landed document is joined to it.
type Related struct {
	Document Document
	Relation Relation
}

// RelatedTo is every document among documents that document is compared with
// after it lands, in the order they are sent: those above it, nearest first;
// those directly below it; those its header names under supports; and those
// its text links to, links being the paths it links to in the order written.
// Each is listed once, under the first of these that names it, and a path or
// an id that is no document in force is passed over. A document that only
// names document is not listed: about ninety designs support the v1 goals,
// which no one question holds
// (docs/designs/contradictions-across-branches.md, section 2).
func RelatedTo(documents []Document, document Document, links []string) []Related {
	byID, byPath := make(map[string]Document, len(documents)), make(map[string]Document, len(documents))
	for _, each := range documents {
		byID[each.ID] = each
		if each.Path != "" {
			byPath[each.Path] = each
		}
	}
	seen := map[string]bool{document.ID: true}
	var related []Related
	add := func(other Document, relation Relation) {
		if other.ID == "" || seen[other.ID] {
			return
		}
		seen[other.ID] = true
		related = append(related, Related{Document: other, Relation: relation})
	}
	for _, above := range Ancestors(documents, document) {
		add(above, RelationAbove)
	}
	for _, below := range Children(documents, document) {
		add(below, RelationBelow)
	}
	for _, id := range document.Supports {
		add(byID[id], RelationSupports)
	}
	for _, linked := range links {
		other := byPath[linked]
		// A linked document that supports the landed one serves it, which says
		// more of the two than the link does.
		if slices.Contains(other.Supports, document.ID) {
			add(other, RelationSupportedBy)
		} else {
			add(other, RelationLinks)
		}
	}
	return related
}

// authority ranks a kind where a link alone joins two documents, the highest
// first at zero. The overview ranks with the guides because it restates what
// the documents under it decide.
func authority(kind string) int {
	switch artifact.Kind(kind) {
	case artifact.KindBrief, artifact.KindGoals, artifact.KindNonGoals, artifact.KindRules:
		return 0
	case artifact.KindInvariant:
		return 1
	case artifact.KindDecision:
		return 2
	case artifact.KindOverview, artifact.KindGuide:
		return 4
	}
	return 3
}

// Place says which of a landed document and one it was compared with is
// marked needs update where the two contradict each other, and how the marked
// one is joined to the other. In the tree LowerOf decides. Outside it, the
// one that supports the other is marked; joined only by a link, the one whose
// kind ranks lower, and the landed one where they rank the same. A product
// document is never marked, so its other is marked instead, and placed is
// false where both are product documents.
func Place(landed Document, with Related) (marked, other Document, relation Relation, placed bool) {
	marked, other, relation = landed, with.Document, with.Relation
	swap := false
	switch with.Relation {
	case RelationAbove:
		lower, _ := LowerOf(with.Document, landed)
		swap = lower.ID != landed.ID
	case RelationBelow:
		lower, _ := LowerOf(landed, with.Document)
		swap = lower.ID != landed.ID
	case RelationSupportedBy:
		swap = true
	case RelationLinks:
		swap = authority(landed.Kind) < authority(with.Document.Kind)
	}
	if swap {
		marked, other, relation = other, marked, relation.Turned()
	}
	if ProductKind(marked.Kind) {
		marked, other, relation = other, marked, relation.Turned()
	}
	return marked, other, relation, !ProductKind(marked.Kind)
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
