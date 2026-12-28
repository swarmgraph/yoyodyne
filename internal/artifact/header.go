package artifact

// What a short header keeps of a document's revisions and approvals, and how
// it is worked out (docs/designs/documents-pass.md, decision 4).
//
// A short header keeps the latest revision's number; the latest revision that
// said something, as `changed` (neither an identity revision nor a placement
// is one); the latest amendment, supersession or retirement, as `amended`,
// where that is not the `changed` one; the latest approval; and `since`, how many revisions after the approved one changed
// what the document says without being delegated. The stale report and the
// approval state read these lines rather than a revision log, so they read
// as they did when every revision was listed.
//
// In memory a document read from a short header carries that header as Base
// and holds no revisions of its own; a revision or approval recorded on it is
// appended after Base, and Summary folds the two into the header the next
// write renders. A document read from a long header has no Base and holds
// every revision. The store is the only thing that works these lines out.

import (
	"errors"
	"fmt"
)

// Summary is what a short header records of a document's revisions and
// approvals.
type Summary struct {
	// Revision is the latest revision's number, counting from zero.
	Revision int `json:"revision"`
	// Changed is the latest revision that said something: every revision but
	// one that only gave a goals document's goals their identifiers, and one
	// that only placed the document in the tree (placement.go).
	Changed Revision `json:"changed"`
	// Amended is the latest amendment, supersession or retirement, where it is
	// not Changed; nil where it is, or where the document has never had one.
	Amended *Revision `json:"amended,omitempty"`
	// Approved is the latest approval, and Since how many revisions after the
	// one it names changed what the document says without being delegated.
	Approved *Approval `json:"approved,omitempty"`
	Since    int       `json:"since,omitempty"`
}

// amends reports the actions a downstream document has to answer: an
// amendment, a supersession or a retirement.
func amends(action Action) bool {
	return action == ActionAmended || action == ActionSuperseded || action == ActionRetired
}

func (s Summary) validate() []error {
	var problems []error
	if s.Revision < 0 {
		problems = append(problems, fmt.Errorf("revision %d is not a revision number", s.Revision))
	}
	if err := s.Changed.Validate(); err != nil {
		problems = append(problems, fmt.Errorf("changed: %w", err))
	}
	switch s.Changed.Action {
	case ActionIdentified:
		problems = append(problems, errors.New("changed records a revision that only gave goals their identifiers; it names the latest revision that said something"))
	case ActionSettled:
		problems = append(problems, errors.New("changed records a revision that only settled open edits; it names the latest revision that said something"))
	case ActionPlaced:
		problems = append(problems, errors.New("changed records a revision that only placed the document in the tree; it names the latest revision that said something"))
	}
	if s.Amended != nil {
		if err := s.Amended.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("amended: %w", err))
		}
		if !amends(s.Amended.Action) {
			problems = append(problems, fmt.Errorf("amended records a %q revision; it names the latest amendment, supersession or retirement", s.Amended.Action))
		}
		if amends(s.Changed.Action) {
			problems = append(problems, errors.New("amended is written only where changed is not itself an amendment, supersession or retirement"))
		}
	}
	switch {
	case s.Approved == nil && s.Since != 0:
		problems = append(problems, errors.New("since counts revisions after an approval, and this header records none"))
	case s.Since < 0:
		problems = append(problems, fmt.Errorf("since %d is not a count", s.Since))
	case s.Approved != nil:
		if err := s.Approved.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("approved: %w", err))
		}
		if s.Approved.Revision > s.Revision {
			problems = append(problems, fmt.Errorf("approved names revision %d, and this artifact records %d", s.Approved.Revision, s.Revision+1))
		}
	}
	return problems
}

// firstHeld is the number of Revisions[0].
func (a Artifact) firstHeld() int {
	if a.Base != nil {
		return a.Base.Revision + 1
	}
	return 0
}

// RevisionNumber is the number of the latest revision, counting from zero:
// the number a header's revision line records and an approval of the document
// as it stands names. It is -1 for a document that records none.
func (a Artifact) RevisionNumber() int {
	return a.firstHeld() + len(a.Revisions) - 1
}

// RevisionAt returns the revision with a number, and false where this copy
// does not hold it: a number past the latest, or one a short header left to
// the file's Git history.
func (a Artifact) RevisionAt(number int) (Revision, bool) {
	index := number - a.firstHeld()
	if index < 0 || index >= len(a.Revisions) {
		return Revision{}, false
	}
	return a.Revisions[index], true
}

// LatestRevision returns the latest revision this copy holds: the one just
// recorded on a document being written, or a short header's changed line.
// It is false for a document that records none.
func (a Artifact) LatestRevision() (Revision, bool) {
	if len(a.Revisions) > 0 {
		return a.Revisions[len(a.Revisions)-1], true
	}
	if a.Base != nil {
		return a.Base.Changed, true
	}
	return Revision{}, false
}

// ChangedRevision is the latest revision that said something, the one a
// short header's changed line records.
func (a Artifact) ChangedRevision() (Revision, bool) {
	summary, ok := a.Summary()
	return summary.Changed, ok
}

// AmendedRevision is the latest amendment, supersession or retirement, and
// false for a document that has never had one.
func (a Artifact) AmendedRevision() (Revision, bool) {
	summary, ok := a.Summary()
	switch {
	case !ok:
		return Revision{}, false
	case summary.Amended != nil:
		return *summary.Amended, true
	case amends(summary.Changed.Action):
		return summary.Changed, true
	}
	return Revision{}, false
}

// Summary is the short header this document's revisions and approvals come
// to, and false for one that records no revision.
func (a Artifact) Summary() (Summary, bool) {
	return a.fold(a.RevisionNumber() + 1)
}

// fold is the summary of the revisions numbered below limit and the
// approvals of them.
func (a Artifact) fold(limit int) (Summary, bool) {
	summary, started := Summary{Revision: -1}, false
	if a.Base != nil {
		summary, started = *a.Base, true
		if summary.Amended == nil && amends(summary.Changed.Action) {
			amended := summary.Changed
			summary.Amended = &amended
		}
	}
	approve := func(number int) {
		for _, approval := range a.Approvals {
			if approval.Revision == number && number < limit {
				approved := approval
				summary.Approved, summary.Since = &approved, 0
			}
		}
	}
	if a.Base != nil {
		approve(a.Base.Revision)
	}
	for index, revision := range a.Revisions {
		number := a.firstHeld() + index
		if number >= limit {
			break
		}
		standing := summary.Approved != nil && summary.Since == 0
		summary.Revision, started = number, true
		if !saysNothing(revision.Action) {
			summary.Changed = revision
		}
		if amends(revision.Action) {
			amended := revision
			summary.Amended = &amended
		}
		if summary.Approved != nil && !saysNothing(revision.Action) && !a.delegated(revision, standing) {
			summary.Since++
		}
		approve(number)
	}
	if summary.Amended != nil && amends(summary.Changed.Action) {
		summary.Amended = nil
	}
	return summary, started
}

// delegated is DelegatedAt for a revision whose document stood approved, or
// did not, as standing says.
func (a Artifact) delegated(revision Revision, standing bool) bool {
	if delegated, _ := a.Rewording(revision); !delegated {
		return false
	}
	return !StatesGoals(a.Kind) || standing
}

// revisionLabel names the revision held at index in a message.
func (a Artifact) revisionLabel(index int) string {
	if a.Base == nil && len(a.Revisions) > 1 {
		return fmt.Sprintf("revisions[%d]", index)
	}
	return fmt.Sprintf("revision %d", a.firstHeld()+index)
}

// Short is the artifact as a short header records it: its revisions and
// approvals folded into Base. Every write renders this, and a document read
// back from what was written is equal to it.
func (a Artifact) Short() Artifact {
	summary, ok := a.Summary()
	if !ok {
		return a
	}
	short := a
	short.Base, short.Revisions, short.Approvals = &summary, nil, nil
	return short
}

// SaidRevisions are the revisions this copy holds a record of: a short
// header's amended and changed lines, then the revisions recorded on top of
// it, or every revision of a long header.
func (a Artifact) SaidRevisions() []Revision {
	var said []Revision
	if a.Base != nil {
		if a.Base.Amended != nil {
			said = append(said, *a.Base.Amended)
		}
		said = append(said, a.Base.Changed)
	}
	return append(said, a.Revisions...)
}

// latestRevision is LatestRevision for a caller that has already required one,
// as every document Validate accepts records.
func latestRevision(a Artifact) Revision {
	revision, _ := a.LatestRevision()
	return revision
}
