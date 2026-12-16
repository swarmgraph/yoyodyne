package runstate

// A code candidate of several entries that failed, cut into parts:
// docs/designs/merge-queue-design.md, section 6.2, "When a candidate fails",
// and section 6.3, "The order while a split runs, and a restart". The split is written on the failed candidate's generation
// (MergeQueueGeneration.Split), beside its invalidation, before the first part
// is built: the parts in order, and why the candidate was split. Each entry it
// cut has a mark on its own landing record naming that generation
// (MergeQueueSplitMark), which is how the order finds the parts still to try
// after a restart without reading every entry's candidates. The marks are
// written first and the generation last, so a process that stops between the
// two finds the same failure on its next pass and finishes the split.

import (
	"errors"
	"fmt"
	"slices"
	"time"
)

// MergeQueueSplitKind says what made the queue split a candidate.
type MergeQueueSplitKind string

const (
	// MergeQueueSplitCheck is a configured check, or GitHub's required checks,
	// failing on the candidate.
	MergeQueueSplitCheck MergeQueueSplitKind = "check_failed"
	// MergeQueueSplitReview is the candidate's reviewer refusing it as a whole.
	MergeQueueSplitReview MergeQueueSplitKind = "review_refused"
	// MergeQueueSplitPaths is the candidate changing protected paths its work
	// items do not grant.
	MergeQueueSplitPaths MergeQueueSplitKind = "protected_paths"
	// MergeQueueSplitRefusedEntries is the candidate's reviewer refusing some
	// of its entries by name: those were handed back, and the rest are one part,
	// built again together without them.
	MergeQueueSplitRefusedEntries MergeQueueSplitKind = "entries_refused"
)

func (k MergeQueueSplitKind) valid() bool {
	return k == MergeQueueSplitCheck || k == MergeQueueSplitReview || k == MergeQueueSplitPaths || k == MergeQueueSplitRefusedEntries
}

// MergeQueueSplit is the record of a failed code candidate cut into parts.
type MergeQueueSplit struct {
	Kind MergeQueueSplitKind `json:"kind"`
	// Check is the check that failed, for a split made for a failing check.
	Check string `json:"check,omitempty"`
	// Why is what failed, in ordinary words.
	Why string `json:"why"`
	// Parts are the entry ids of each part, in the order the parts are tried
	// and the order each part applies its entries: two parts, the first the
	// larger half, or one part for the entries a review did not refuse.
	Parts [][]string `json:"parts"`
	// From is the split this candidate was itself a part of, and nil for a
	// candidate the order chose as any other.
	From *MergeQueueSplitMark `json:"from,omitempty"`
	At   time.Time            `json:"at"`
}

// MergeQueueSplitMark names the split an entry is in a part of: the
// generation of EntryID that carries the split, made at At.
type MergeQueueSplitMark struct {
	EntryID    string    `json:"entry_id"`
	EntryOrder uint64    `json:"entry_order"`
	Generation uint64    `json:"generation"`
	At         time.Time `json:"at"`
}

// HalveEntries is the two parts a candidate's entries are cut into, in their
// order, the first part taking the larger half where the number is odd.
func HalveEntries(entries []MergeQueueCandidateEntry) [][]string {
	ids := make([]string, 0, len(entries))
	for _, entry := range entries {
		ids = append(ids, entry.EntryID)
	}
	first := (len(ids) + 1) / 2
	return [][]string{ids[:first], ids[first:]}
}

// Says is why the candidate was split, in ordinary words, naming the check
// that failed or the review's refusal, as every surface says it.
func (s MergeQueueSplit) Says() string {
	switch s.Kind {
	case MergeQueueSplitCheck:
		if s.Check != "" {
			return "the check " + s.Check + " failed on it"
		}
		return "its checks failed"
	case MergeQueueSplitReview:
		return "its reviewer refused it as a whole"
	case MergeQueueSplitPaths:
		return "it changed protected paths its work items do not grant"
	case MergeQueueSplitRefusedEntries:
		return "its reviewer refused some of its changes by name, which were handed back, and the rest are built again together"
	}
	return string(s.Kind)
}

// PartOf is the index of the part entryID is in, and false where it is in
// none.
func (s MergeQueueSplit) PartOf(entryID string) (int, bool) {
	for index, part := range s.Parts {
		if slices.Contains(part, entryID) {
			return index, true
		}
	}
	return 0, false
}

// Names reports a mark naming this generation of this entry.
func (m MergeQueueSplitMark) Names(entryID string, generation uint64) bool {
	return m.EntryID == entryID && m.Generation == generation
}

func (m MergeQueueSplitMark) validate() []error {
	var problems []error
	if !mergeQueueEntryIDPattern.MatchString(m.EntryID) || m.EntryOrder == 0 || m.Generation == 0 {
		problems = append(problems, errors.New("the mark of a split names no generation of a failed candidate"))
	}
	if m.At.IsZero() {
		problems = append(problems, errors.New("the mark of a split records no time"))
	}
	return problems
}

// validate checks a split against the generation it is written on: a known
// kind with its words, one or two parts that are not empty, and only entries
// the generation's candidate carried, each once.
func (s MergeQueueSplit) validate(g MergeQueueGeneration) error {
	var problems []error
	if !s.Kind.valid() {
		problems = append(problems, fmt.Errorf("split kind %q is not one this build knows", s.Kind))
	}
	if err := mergeQueueText("reason for the split", s.Why, true); err != nil {
		problems = append(problems, err)
	}
	if err := mergeQueueText("check the split names", s.Check, false); err != nil {
		problems = append(problems, err)
	}
	if s.At.IsZero() {
		problems = append(problems, errors.New("the split records no time"))
	}
	want := 2
	if s.Kind == MergeQueueSplitRefusedEntries {
		want = 1
	}
	if len(s.Parts) != want {
		problems = append(problems, fmt.Errorf("it has %d parts, and a split of kind %s has %d", len(s.Parts), s.Kind, want))
	}
	carried := map[string]bool{}
	for _, entry := range g.Entries {
		carried[entry.EntryID] = true
	}
	seen := map[string]bool{}
	for index, part := range s.Parts {
		if len(part) == 0 {
			problems = append(problems, fmt.Errorf("part %d is empty", index+1))
		}
		for _, id := range part {
			if !carried[id] || seen[id] {
				problems = append(problems, fmt.Errorf("part %d names %q, which is not an entry the candidate carried once", index+1, id))
			}
			seen[id] = true
		}
	}
	if s.From != nil {
		problems = append(problems, s.From.validate()...)
	}
	if g.Invalidated == nil || (g.Invalidated.Reason != MergeQueueCandidateSplit && g.Invalidated.Reason != MergeQueueEntriesRefused) {
		problems = append(problems, errors.New("a split is written only beside the invalidation that sets its candidate aside"))
	}
	if err := errors.Join(problems...); err != nil {
		return fmt.Errorf("its split: %w", err)
	}
	return nil
}

func (s MergeQueueSplit) same(other MergeQueueSplit) bool {
	if s.Kind != other.Kind || s.Check != other.Check || s.Why != other.Why || !s.At.Equal(other.At) || len(s.Parts) != len(other.Parts) {
		return false
	}
	for index := range s.Parts {
		if !slices.Equal(s.Parts[index], other.Parts[index]) {
			return false
		}
	}
	return (s.From == nil) == (other.From == nil) && (s.From == nil || s.From.same(*other.From))
}

func (m MergeQueueSplitMark) same(other MergeQueueSplitMark) bool {
	return m.EntryID == other.EntryID && m.EntryOrder == other.EntryOrder && m.Generation == other.Generation && m.At.Equal(other.At)
}

// sameInvalidation reports two invalidations that say the same thing.
func sameInvalidation(a, b MergeQueueInvalidation) bool {
	return a.Reason == b.Reason && a.ObservedTarget == b.ObservedTarget && a.At.Equal(b.At) && slices.Equal(a.Left, b.Left)
}
