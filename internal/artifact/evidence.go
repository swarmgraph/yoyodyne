package artifact

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// The evidence a document's header names for its agreed passages
// (docs/designs/verification-made-real.md, rulings 1 and 2). This build reads
// the entries, keeps them, and writes them back as read on every revision; no
// role can write one yet (Write.Evidence). What an entry's result is, is read
// from the records of checks and never kept here (readmodel's
// passageverification.go).

// EvidenceKind is what sort of evidence an entry names.
type EvidenceKind string

const (
	// EvidenceCheck names one check of main_checks or main_forge_checks.
	EvidenceCheck EvidenceKind = "check"
	// EvidenceJudgment names what a person or reviewer is to look at.
	EvidenceJudgment EvidenceKind = "judgment"
	// EvidenceOutside names a system outside the repository.
	EvidenceOutside EvidenceKind = "outside"
)

// EvidenceKinds lists the three kinds.
func EvidenceKinds() []EvidenceKind {
	return []EvidenceKind{EvidenceCheck, EvidenceJudgment, EvidenceOutside}
}

const (
	// MaxPassageEvidence is the most entries one passage may have, and
	// MaxEvidence the most one document may.
	MaxPassageEvidence = 10
	MaxEvidence        = 100
)

// EvidenceEntry is one piece of evidence named for one agreed passage. Name is
// unique in the document, and Passage is the passage's identity. Names is what
// the kind names: a check exactly as configured, what is to be looked at, or
// the outside system. Test is a test inside the check, in the owning role's
// words, and Reader the role that can read the outside system.
type EvidenceEntry struct {
	Name    string           `yaml:"name" json:"name"`
	Passage string           `yaml:"passage" json:"passage"`
	Kind    EvidenceKind     `yaml:"kind" json:"kind"`
	Names   string           `yaml:"names" json:"names"`
	Test    string           `yaml:"test,omitempty" json:"test,omitempty"`
	Reader  domain.AgentRole `yaml:"reader,omitempty" json:"reader,omitempty"`
}

// EvidenceChange is one entry a write adds, or with Remove set takes away by
// its name.
type EvidenceChange struct {
	EvidenceEntry
	Remove bool `json:"remove,omitempty"`
}

// EvidenceBytes is what a write's evidence takes in a conversation's record.
func EvidenceBytes(changes []EvidenceChange) int {
	total := 0
	for _, change := range changes {
		total += len(change.Name) + len(change.Passage) + len(change.Names) + len(change.Test) + len(change.Reader)
	}
	return total
}

// EvidenceFor is the entries the header names for the passage with an identity.
func (a Artifact) EvidenceFor(passage string) []EvidenceEntry {
	var entries []EvidenceEntry
	for _, entry := range a.Evidence {
		if passage != "" && entry.Passage == passage {
			entries = append(entries, entry)
		}
	}
	return entries
}

// evidenceProblems reports what makes the header's evidence unusable: shape and
// size only, as for open_edits. Whether a passage or a check exists is for
// whatever writes an entry.
func (a Artifact) evidenceProblems() []error {
	var problems []error
	if len(a.Evidence) > MaxEvidence {
		problems = append(problems, fmt.Errorf("evidence has %d entries, limit is %d", len(a.Evidence), MaxEvidence))
	}
	names, held := map[string]bool{}, map[string]int{}
	for index, entry := range a.Evidence {
		err := entry.problem()
		if err == nil && names[entry.Name] {
			err = fmt.Errorf("name %q is used twice", entry.Name)
		}
		if err != nil {
			problems = append(problems, fmt.Errorf("evidence[%d] %w", index, err))
		}
		names[entry.Name] = true
		if held[entry.Passage]++; held[entry.Passage] == MaxPassageEvidence+1 {
			problems = append(problems, fmt.Errorf("evidence[%d] is one more than the %d entries passage %q may have", index, MaxPassageEvidence, entry.Passage))
		}
	}
	return problems
}

func (e EvidenceEntry) problem() error {
	for _, text := range []struct{ field, value string }{{"name", e.Name}, {"names", e.Names}, {"test", e.Test}} {
		if len(text.value) > MaxReasonBytes {
			return fmt.Errorf("%s is %d bytes, limit is %d", text.field, len(text.value), MaxReasonBytes)
		}
	}
	switch {
	case strings.TrimSpace(e.Name) == "":
		return errors.New("name is required")
	case !passageID.MatchString(e.Passage):
		return fmt.Errorf("passage %q must be p, a revision number, a dot and a number, such as p12.3", e.Passage)
	case !slices.Contains(EvidenceKinds(), e.Kind):
		return fmt.Errorf("kind %q must be one of %q", e.Kind, EvidenceKinds())
	case strings.TrimSpace(e.Names) == "":
		return errors.New("names is required")
	case e.Test != "" && e.Kind != EvidenceCheck:
		return errors.New("test is only for a check")
	case (e.Reader != "") != (e.Kind == EvidenceOutside):
		return errors.New("reader is required for outside evidence, and only for it")
	case e.Kind == EvidenceOutside:
		return domain.ValidateIdentifier("reader", string(e.Reader))
	}
	return nil
}
