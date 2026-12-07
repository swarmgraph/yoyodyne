package artifact

// The built field, the parent a document sits under, and the revision numbers
// a short header keeps (docs/designs/documents-pass.md, decisions 3, 4 and 11).

import (
	"errors"
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// BuiltValues lists the three values built accepts (the Built type, in
// artifact.go), in the order a document moves through them. There is no
// fourth: a document that is no longer a guide to the code is retired rather
// than marked.
func BuiltValues() []Built { return []Built{BuiltProposed, BuiltPartly, BuiltBuilt} }

// CarriesBuilt reports the kinds that say whether they are built: the ones
// that describe how code is, or is to be, built. The brief, the goals, the
// non-goals and the rules state intent, and an invariant keeps its own form.
func CarriesBuilt(kind Kind) bool {
	switch kind {
	case KindDesign, KindSpecification, KindDecision, KindPart, KindGuide:
		return true
	}
	return false
}

// builtValueProblem is the refusal of a built value that is not one of the
// three, naming them.
func builtValueProblem(built Built) error {
	return fmt.Errorf("built %q must be %q, %q, or %q, or left out", built, BuiltProposed, BuiltPartly, BuiltBuilt)
}

// builtProblems refuses a built value that is not one of the three, and one on
// a kind that does not carry it.
func (a Artifact) builtProblems() []error {
	if a.Built == "" {
		return nil
	}
	var problems []error
	if !a.Built.Valid() {
		problems = append(problems, builtValueProblem(a.Built))
	}
	if !CarriesBuilt(a.Kind) {
		problems = append(problems, fmt.Errorf("built says how much of a document's code is built, and a %s describes no code; leave built out", a.Kind))
	}
	return problems
}

// parentProblems refuses a parent that is not an id or names the document
// itself. Whether the id names a document needs the whole set, and is checked
// where a document is written (partof.go).
func (a Artifact) parentProblems() []error {
	parent := strings.TrimSpace(a.Parent)
	if parent == "" {
		return nil
	}
	if err := domain.ValidateIdentifier("parent", parent); err != nil {
		return []error{err}
	}
	if parent == strings.TrimSpace(a.ID) {
		return []error{errors.New("parent names this document itself; a document is never its own parent")}
	}
	if a.Kind == KindOverview {
		return []error{errors.New("parent is refused on the overview, which is the top of the document tree")}
	}
	return nil
}
