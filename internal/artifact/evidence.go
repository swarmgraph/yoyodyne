package artifact

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
)

// The evidence a document's header names for its agreed passages
// (docs/designs/verification-made-real.md, rulings 1 and 2). The owning role
// adds and takes away entries in a document write (Write.Evidence), and a
// revision that names none keeps them as read. What an entry's result is, is
// read from the records of checks, judgments and observations and never kept
// here (readmodel's passageverification.go).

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

// EvidenceNamed is the entry names an already-true outcome gives: one or more
// short names separated by commas, which no written name may contain.
func EvidenceNamed(names string) []string {
	var named []string
	for _, name := range strings.Split(names, ",") {
		if name = strings.TrimSpace(name); name != "" {
			named = append(named, name)
		}
	}
	return named
}

// writtenEvidenceProblems reports what makes the evidence of a write unusable
// whatever document it names. As in outcomes, a passage may be an address,
// because the role cannot know the identity of one the revision adds.
func writtenEvidenceProblems(changes []EvidenceChange) []error {
	var problems []error
	if limit := 2 * MaxEvidence; len(changes) > limit {
		problems = append(problems, fmt.Errorf("evidence has %d entries, limit is %d in one write", len(changes), limit))
	}
	for index, change := range changes {
		entry := change.trimmed()
		var err error
		switch {
		case change.Remove && entry.Name == "":
			err = errors.New("name is required, saying which entry to remove")
		case change.Remove && len(entry.Name) > MaxReasonBytes:
			err = fmt.Errorf("name is %d bytes, limit is %d", len(entry.Name), MaxReasonBytes)
		case change.Remove:
		case strings.ContainsAny(entry.Name+entry.Names+entry.Test, "\r\n"):
			err = errors.New("name, names and test are each one line")
		case strings.Contains(entry.Name, ","):
			err = errors.New("name holds a comma, which separates the names an outcome gives")
		default:
			if strings.Contains(entry.Passage, "/") && len(entry.Passage) <= MaxPassageAddressBytes {
				entry.Passage = "p0.0"
			}
			if err = entry.problem(); err == nil && entry.Kind == EvidenceOutside && !entry.Reader.Valid() {
				err = fmt.Errorf("reader %q is not a role; the roles are %s", entry.Reader, strings.Join(domain.RoleNames(), ", "))
			}
		}
		if err != nil {
			problems = append(problems, fmt.Errorf("evidence[%d], named %q: %w", index, oneline.Bound(change.Name, passageLabelBytes), err))
		}
	}
	return problems
}

func (e EvidenceEntry) trimmed() EvidenceEntry {
	e.Name, e.Passage, e.Names, e.Test = strings.TrimSpace(e.Name), strings.TrimSpace(e.Passage), strings.TrimSpace(e.Names), strings.TrimSpace(e.Test)
	return e
}

// changeEvidence takes away and adds the entries a revision names, removals
// first so one write can replace an entry, and refuses, with each problem
// named, what would leave the header's evidence naming nothing: an entry for a
// passage that is not agreed, a name used twice, a removal of a name the header
// does not hold, a passage that stopped being agreed with entries left, and an
// already-true outcome without its entry. It runs once the revision's passages,
// outcomes and settled edits are recorded. existing is the document before it.
func (a *Artifact) changeEvidence(existing Artifact, changes []EvidenceChange, settled []SettledEdit) error {
	var problems []error
	kept := slices.Clone(a.Evidence)
	named := func(name string) int {
		return slices.IndexFunc(kept, func(entry EvidenceEntry) bool { return entry.Name == name })
	}
	for _, change := range changes {
		if !change.Remove {
			continue
		}
		name := strings.TrimSpace(change.Name)
		at := named(name)
		if at < 0 {
			problems = append(problems, fmt.Errorf("evidence removes %q, and the document names no evidence called that", name))
			continue
		}
		kept = slices.Delete(kept, at, at+1)
	}
	for _, change := range changes {
		if change.Remove {
			continue
		}
		entry := change.trimmed()
		at := slices.IndexFunc(a.Passages, func(passage PassageEntry) bool {
			return passage.ID == entry.Passage || passage.At == entry.Passage
		})
		switch {
		case at < 0:
			problems = append(problems, fmt.Errorf("evidence %q names passage %s, and this document has no agreed passage of that name", entry.Name, entry.Passage))
			continue
		case named(entry.Name) >= 0:
			problems = append(problems, fmt.Errorf("evidence uses the name %q twice; a name is used once in a document", entry.Name))
			continue
		}
		entry.Passage = a.Passages[at].ID
		kept = append(kept, entry)
	}
	if len(kept) == 0 {
		// None reads back from the header as none.
		kept = nil
	}
	a.Evidence = kept
	agreed := map[string]bool{}
	for _, passage := range a.Passages {
		agreed[passage.ID] = true
	}
	for _, passage := range existing.Passages {
		if left := a.EvidenceFor(passage.ID); !agreed[passage.ID] && len(left) > 0 {
			problems = append(problems, fmt.Errorf("passage %s is no longer agreed in this document and still has evidence; remove %s in the same write", passage.ID, quotedNames(left)))
		}
	}
	answered := map[string]Outcome{}
	alreadyTrue := func(label, passage string, outcome Outcome, names string) {
		answered[passage] = outcome
		if outcome != OutcomeAlreadyTrue {
			return
		}
		for _, name := range EvidenceNamed(names) {
			if at := named(name); at < 0 || kept[at].Passage != passage {
				problems = append(problems, fmt.Errorf("%s for %s says \"already-true\" and names %q, which is no evidence entry of that passage; add the entry in \"evidence\", or name one it has", label, passage, name))
			}
		}
	}
	for _, entry := range a.Revisions[len(a.Revisions)-1].Outcomes {
		alreadyTrue("outcomes", entry.Passage, entry.Outcome, entry.Names)
	}
	for _, edit := range settled {
		alreadyTrue("settle", strings.TrimSpace(edit.Passage), edit.Outcome, edit.Names)
	}
	for passage, names := range existing.standingEvidence() {
		if now, said := answered[passage]; !agreed[passage] || said && now != OutcomeWordingOnly {
			continue
		}
		for _, entry := range existing.EvidenceFor(passage) {
			if at := named(entry.Name); slices.Contains(names, entry.Name) && (at < 0 || kept[at].Passage != passage) {
				problems = append(problems, fmt.Errorf("evidence removes %q, which the \"already-true\" outcome of passage %s still names", entry.Name, passage))
			}
		}
	}
	return errors.Join(problems...)
}

func quotedNames(entries []EvidenceEntry) string {
	var names []string
	for _, entry := range entries {
		names = append(names, fmt.Sprintf("%q", entry.Name))
	}
	return strings.Join(names, ", ")
}

// standingEvidence is what the already-true outcomes the header holds name, by
// passage, leaving out one a later outcome replaced. Outcomes that left the
// header are in the file's Git history, which whoever takes a write from a role
// asks (chat's documentevidence.go).
func (a Artifact) standingEvidence() map[string][]string {
	outcomes, names := map[string]Outcome{}, map[string][]string{}
	record := func(passage string, outcome Outcome, given string) {
		if outcome == OutcomeWordingOnly {
			return
		}
		outcomes[passage], names[passage] = outcome, nil
		if outcome == OutcomeAlreadyTrue {
			names[passage] = EvidenceNamed(given)
		}
	}
	revisions := a.Revisions
	if a.Base != nil {
		kept := []Revision{a.Base.Changed}
		if a.Base.Amended != nil {
			kept = []Revision{*a.Base.Amended, a.Base.Changed}
		}
		revisions = append(kept, revisions...)
	}
	for _, revision := range revisions {
		for _, entry := range revision.Outcomes {
			record(entry.Passage, entry.Outcome, entry.Names)
		}
	}
	changed := map[string]int{}
	for _, passage := range a.Passages {
		changed[passage.ID] = passage.Changed
	}
	for _, edit := range a.Settled {
		if now, said := outcomes[edit.Passage]; (!said || now == OutcomeOpen) && changed[edit.Passage] <= edit.Revision {
			record(edit.Passage, edit.Outcome, edit.Names)
		}
	}
	return names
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
