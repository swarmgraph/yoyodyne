package artifact

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// What became of each edit to an agreed passage, as a document's header
// records it (docs/designs/edit-outcomes.md, rulings 1 to 4): `outcomes` on a
// revision's own line, and `open_edits` and `settled` beside `passages`. This
// build reads the three, keeps them and writes them back as read; no write
// adds, changes or removes an entry. Outcomes belong to the revision that
// carries them, so they leave the header with its line when a later revision
// replaces it, and stay in the file's Git history.

// Outcome is the one word an edit to an agreed passage ends with.
type Outcome string

const (
	OutcomeAlreadyTrue  Outcome = "already-true"
	OutcomeExistingWork Outcome = "existing-work"
	OutcomeNewWork      Outcome = "new-work"
	OutcomeReplaced     Outcome = "replaced"
	OutcomeDeclined     Outcome = "declined"
	OutcomeWordingOnly  Outcome = "wording-only"
	OutcomeOpen         Outcome = "open"
)

// Outcomes lists the seven words.
func Outcomes() []Outcome {
	return []Outcome{OutcomeAlreadyTrue, OutcomeExistingWork, OutcomeNewWork, OutcomeReplaced, OutcomeDeclined, OutcomeWordingOnly, OutcomeOpen}
}

// Valid reports one of the seven words.
func (o Outcome) Valid() bool { return slices.Contains(Outcomes(), o) }

const (
	// MaxOutcomeEntries bounds the outcomes of one revision and the settled
	// entries: a revision can remove every passage a header may hold and add
	// as many new ones, each with an entry.
	MaxOutcomeEntries = 2 * MaxPassageEntries
	// MaxOpenEdits is the most edits one document holds open.
	MaxOpenEdits = 50
)

// PassageOutcome is what became of a revision's edit to one agreed passage.
// Names is what the word names: a work item, a passage or revision, the
// evidence or reason in words, or the role that moves an open edit next.
type PassageOutcome struct {
	Passage string  `yaml:"passage" json:"passage"`
	Outcome Outcome `yaml:"outcome" json:"outcome"`
	Names   string  `yaml:"names,omitempty" json:"names,omitempty"`
}

// OpenEdit is an edit with no outcome yet: the revision that made it, the
// passage, the role that moves it next and when it was opened.
type OpenEdit struct {
	Revision int              `yaml:"revision" json:"revision"`
	Passage  string           `yaml:"passage" json:"passage"`
	Next     domain.AgentRole `yaml:"next" json:"next"`
	Opened   time.Time        `yaml:"opened" json:"opened"`
}

// SettledEdit is the outcome recorded later for an edit that was open:
// the revision that made the edit, and what became of it.
type SettledEdit struct {
	Revision int     `yaml:"revision" json:"revision"`
	Passage  string  `yaml:"passage" json:"passage"`
	Outcome  Outcome `yaml:"outcome" json:"outcome"`
	Names    string  `yaml:"names,omitempty" json:"names,omitempty"`
}

// passageOutcomeProblem is what makes one entry's passage, word or text
// unusable. Only shape and size are held here; whether an entry names work, a
// passage or a role that exists is for whatever writes one to check. Size is
// asked first, so an entry wrong in another way never hides one over its bound.
func passageOutcomeProblem(passage string, outcome Outcome, names string) error {
	switch {
	case len(names) > MaxReasonBytes:
		return fmt.Errorf("names is %d bytes, limit is %d", len(names), MaxReasonBytes)
	case !passageID.MatchString(passage):
		return fmt.Errorf("passage %q must be p, a revision number, a dot and a number, such as p12.3", passage)
	case !outcome.Valid():
		return fmt.Errorf("outcome %q must be one of %q", outcome, Outcomes())
	}
	return nil
}

// outcomeProblems reports what makes a revision's outcomes unusable.
func outcomeProblems(entries []PassageOutcome) []error {
	var problems []error
	if len(entries) > MaxOutcomeEntries {
		problems = append(problems, fmt.Errorf("outcomes has %d entries, limit is %d", len(entries), MaxOutcomeEntries))
	}
	for index, entry := range entries {
		if err := passageOutcomeProblem(entry.Passage, entry.Outcome, entry.Names); err != nil {
			problems = append(problems, fmt.Errorf("outcomes[%d] %w", index, err))
		}
	}
	return problems
}

// editProblems reports what makes the header's open_edits and settled fields
// unusable.
func (a Artifact) editProblems() []error {
	var problems []error
	if len(a.OpenEdits) > MaxOpenEdits {
		problems = append(problems, fmt.Errorf("open_edits has %d entries, limit is %d", len(a.OpenEdits), MaxOpenEdits))
	}
	for index, entry := range a.OpenEdits {
		err := domain.ValidateIdentifier("next", string(entry.Next))
		switch {
		case entry.Revision < 0:
			err = fmt.Errorf("revision is %d; a revision number is never negative", entry.Revision)
		case !passageID.MatchString(entry.Passage):
			err = fmt.Errorf("passage %q must be p, a revision number, a dot and a number, such as p12.3", entry.Passage)
		case entry.Opened.IsZero():
			err = errors.New("opened is required")
		}
		if err != nil {
			problems = append(problems, fmt.Errorf("open_edits[%d] %w", index, err))
		}
	}
	if len(a.Settled) > MaxOutcomeEntries {
		problems = append(problems, fmt.Errorf("settled has %d entries, limit is %d", len(a.Settled), MaxOutcomeEntries))
	}
	for index, entry := range a.Settled {
		err := passageOutcomeProblem(entry.Passage, entry.Outcome, entry.Names)
		if entry.Revision < 0 {
			err = fmt.Errorf("revision is %d; a revision number is never negative", entry.Revision)
		}
		if err != nil {
			problems = append(problems, fmt.Errorf("settled[%d] %w", index, err))
		}
	}
	return problems
}
