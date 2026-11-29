package runstate

// A candidate of several entries: docs/designs/integration-through-a-merge-queue.md,
// "A candidate of several entries". A generation records the entries its
// candidate carries as an ordered list, in the order their heads are applied on
// the target, beside the single entry field it always had. That field is kept
// and always names the first entry of the list, so code that only names one
// entry keeps working; code that decides what lands, what is confirmed, or what
// is handed back reads the list (CandidateEntries).
//
// A generation recorded before the list was kept has none, and is read as a
// list of one: the entry its single field names, with its one head. Nothing
// rewrites such a record.
//
// The landing of a candidate of several entries is held on the first entry's
// landing record, whose completion names every other entry and records the run
// and the work item of each as they are made (MergeQueueLandedEntry). Each
// other entry's own landing record says it landed with that candidate
// (MergeQueueLandedWith), which ends its turn in the queue as a completion does.

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// maxMergeQueueCandidateEntries bounds the entries one candidate carries. A
// document candidate carries at most eight; this leaves room for a code
// candidate's own limit without letting a record grow without end.
const maxMergeQueueCandidateEntries = 64

// MergeQueueCandidateEntry is one entry a candidate carries: the entry, its
// run, its work item, and the head applied for it, which is the resolved head
// where the entry has one.
type MergeQueueCandidateEntry struct {
	EntryID    string `json:"entry_id"`
	EntryOrder uint64 `json:"entry_order"`
	// RunID and WorkItemID are empty only on the list of one read from a
	// generation recorded before the list was kept; the entry's own record
	// names them.
	RunID      string `json:"run_id,omitempty"`
	WorkItemID string `json:"work_item_id,omitempty"`
	Head       string `json:"head"`
}

// NewMergeQueueCandidateEntry is the item of a candidate's list for entry,
// applied at head.
func NewMergeQueueCandidateEntry(entry MergeQueueEntry, head string) MergeQueueCandidateEntry {
	return MergeQueueCandidateEntry{EntryID: entry.EntryID, EntryOrder: entry.Order, RunID: entry.RunID, WorkItemID: entry.WorkItemID, Head: head}
}

// CandidateEntries is every entry the generation's candidate carries, in the
// order they were applied. A generation recorded before the list was kept is a
// list of one. A list that is empty, or whose first entry is not the one the
// generation's single field names, is an error naming the generation, and
// such a candidate is never landed (Gate).
func (g MergeQueueGeneration) CandidateEntries() ([]MergeQueueCandidateEntry, error) {
	if g.Entries == nil {
		head := ""
		if len(g.Heads) > 0 {
			head = g.Heads[0]
		}
		return []MergeQueueCandidateEntry{{EntryID: g.EntryID, EntryOrder: g.EntryOrder, Head: head}}, nil
	}
	if err := g.validateEntries(); err != nil {
		return nil, err
	}
	return append([]MergeQueueCandidateEntry(nil), g.Entries...), nil
}

// validateEntries checks that the generation's list holds together with the
// rest of it. A generation with no list has nothing to check. It is asked
// before a generation is written and before one is landed, and not when a
// record is read, so a list that does not hold together is named by the
// generation it is on rather than making the entry's whole record unreadable.
func (g MergeQueueGeneration) validateEntries() error {
	if g.Entries == nil {
		return nil
	}
	refuse := func(format string, args ...any) error {
		return fmt.Errorf("merge queue generation %d of entry %s: %s", g.Number, g.EntryID, fmt.Sprintf(format, args...))
	}
	switch {
	case len(g.Entries) == 0:
		return refuse("its list of entries is empty")
	case len(g.Entries) > maxMergeQueueCandidateEntries:
		return refuse("its %d entries exceed the %d a candidate carries", len(g.Entries), maxMergeQueueCandidateEntries)
	case g.Entries[0].EntryID != g.EntryID || g.Entries[0].EntryOrder != g.EntryOrder:
		return refuse("its first entry is %s (order %d), and its single entry field names %s (order %d)",
			g.Entries[0].EntryID, g.Entries[0].EntryOrder, g.EntryID, g.EntryOrder)
	case len(g.Entries) != len(g.Heads):
		return refuse("it lists %d entries and merges %d heads", len(g.Entries), len(g.Heads))
	}
	var problems []error
	seen := map[string]bool{}
	for index, entry := range g.Entries {
		if !mergeQueueEntryIDPattern.MatchString(entry.EntryID) || entry.EntryOrder == 0 {
			problems = append(problems, fmt.Errorf("entry %d of its list names no merge queue entry", index+1))
		}
		if seen[entry.EntryID] {
			problems = append(problems, fmt.Errorf("entry %s is listed twice", entry.EntryID))
		}
		seen[entry.EntryID] = true
		if !ValidRunID(entry.RunID) || mergeQueueText("work item", entry.WorkItemID, true) != nil {
			problems = append(problems, fmt.Errorf("entry %s of its list names no run or no work item", entry.EntryID))
		}
		if entry.Head != g.Heads[index] {
			problems = append(problems, fmt.Errorf("entry %s of its list was applied at %s, and head %d it merges is %s", entry.EntryID, entry.Head, index+1, g.Heads[index]))
		}
	}
	if g.CallsRecordedUnder != "" && g.CallsRecordedUnder != g.Entries[0].RunID {
		problems = append(problems, fmt.Errorf("its calls are recorded under run %s, and its first entry's run is %s", g.CallsRecordedUnder, g.Entries[0].RunID))
	}
	if err := errors.Join(problems...); err != nil {
		return refuse("%v", err)
	}
	return nil
}

// CallShares is the shares every provider call made for the candidate lists
// on its one line of the cost log, beside the run that line is recorded under:
// one over the number of entries for each entry's run, and none for a
// candidate of one entry, which is charged whole (spendshares.go).
func (g MergeQueueGeneration) CallShares() ([]SpendShare, error) {
	entries, err := g.CandidateEntries()
	if err != nil {
		return nil, err
	}
	return EqualSpendShares(entries), nil
}

// MergeQueueLandedEntry is one other entry a candidate's landing landed, on
// the completion of the entry whose landing record holds it: which entry, and
// when its run and its work item were each told.
type MergeQueueLandedEntry struct {
	EntryID    string     `json:"entry_id"`
	EntryOrder uint64     `json:"entry_order"`
	RunID      string     `json:"run_id"`
	WorkItemID string     `json:"work_item_id"`
	RunAt      *time.Time `json:"run_at,omitempty"`
	WorkItemAt *time.Time `json:"work_item_at,omitempty"`
	// Carries is set only on the list given to another entry's run, on the
	// entry whose landing record holds the candidate. It is never stored.
	Carries bool `json:"-"`
	// WorkItemTitle is the work item's title, filled from the queue's record
	// of the entry when a run or work item is told, so a note can name the
	// item in words. It is never stored: the queue's record already holds it.
	WorkItemTitle string `json:"-"`
}

// MergeQueueLandedWith is an entry that landed in another entry's candidate:
// the entry whose landing record holds the landing, the generation, and the
// commit that landed. It ends the entry's turn in the queue as a completion
// does; its run and its work item are recorded on that other entry's
// completion.
type MergeQueueLandedWith struct {
	EntryID     string    `json:"entry_id"`
	EntryOrder  uint64    `json:"entry_order"`
	Generation  uint64    `json:"generation"`
	Landed      string    `json:"landed"`
	RemoteMerge string    `json:"remote_merge,omitempty"`
	At          time.Time `json:"at"`
}

func (w MergeQueueLandedWith) validate(entryID string) []error {
	var problems []error
	if !mergeQueueEntryIDPattern.MatchString(w.EntryID) || w.EntryOrder == 0 || w.Generation == 0 || w.EntryID == entryID {
		problems = append(problems, errors.New("the candidate it landed with names no generation of another entry"))
	}
	if !commitPattern.MatchString(w.Landed) || (w.RemoteMerge != "" && !commitPattern.MatchString(w.RemoteMerge)) {
		problems = append(problems, errors.New("the candidate it landed with names no commit that landed"))
	}
	if w.At.IsZero() {
		problems = append(problems, errors.New("the time it landed with another entry is required"))
	}
	return problems
}

// MergeQueueTryAlone marks an entry that was in a document candidate of
// several entries that failed a check or was refused as a whole by its
// review: the candidate held on EntryID's landing record, generation
// Generation, which applied this entry at Index (zero for the first). The
// entry is tried as a candidate of its own, ahead of the other waiting
// documents and in the failed candidate's order, until a generation of its own
// is built after At; only a failure of that candidate is charged to it.
type MergeQueueTryAlone struct {
	EntryID    string    `json:"entry_id"`
	EntryOrder uint64    `json:"entry_order"`
	Generation uint64    `json:"generation"`
	Index      int       `json:"index"`
	Reason     string    `json:"reason"`
	At         time.Time `json:"at"`
}

func (t MergeQueueTryAlone) validate() []error {
	var problems []error
	if !mergeQueueEntryIDPattern.MatchString(t.EntryID) || t.EntryOrder == 0 || t.Generation == 0 || t.Index < 0 || t.Index >= maxMergeQueueCandidateEntries {
		problems = append(problems, errors.New("the mark to try the entry alone names no generation of a failed candidate"))
	}
	if t.At.IsZero() {
		problems = append(problems, errors.New("the mark to try the entry alone records no time"))
	}
	if err := mergeQueueText("reason to try the entry alone", t.Reason, true); err != nil {
		problems = append(problems, err)
	}
	return problems
}

func (t MergeQueueTryAlone) same(other MergeQueueTryAlone) bool {
	return t.EntryID == other.EntryID && t.EntryOrder == other.EntryOrder && t.Generation == other.Generation &&
		t.Index == other.Index && t.Reason == other.Reason && t.At.Equal(other.At)
}

// Pending reports a mark not yet answered: no generation of the entry's own,
// among generations, was built after the mark was made.
func (t MergeQueueTryAlone) Pending(generations []MergeQueueGeneration) bool {
	for _, generation := range generations {
		if generation.CreatedAt.After(t.At) {
			return false
		}
	}
	return true
}

func (c MergeQueueCompletion) validateWith(entryID string) []error {
	var problems []error
	if len(c.With) > maxMergeQueueCandidateEntries {
		problems = append(problems, fmt.Errorf("the completion names %d other entries, past the %d a candidate carries", len(c.With), maxMergeQueueCandidateEntries))
	}
	seen := map[string]bool{entryID: true}
	for _, other := range c.With {
		if !mergeQueueEntryIDPattern.MatchString(other.EntryID) || other.EntryOrder == 0 || seen[other.EntryID] {
			problems = append(problems, fmt.Errorf("the completion names entry %q, which is not another entry of its candidate", other.EntryID))
		}
		seen[other.EntryID] = true
		if !ValidRunID(other.RunID) || mergeQueueText("work item", other.WorkItemID, true) != nil {
			problems = append(problems, fmt.Errorf("the completion names entry %s with no run or no work item", other.EntryID))
		}
	}
	return problems
}

// sameLandedWith reports two lists of other entries naming the same entries
// in the same order, with no part once made since withdrawn.
func sameLandedWith(recorded, revised []MergeQueueLandedEntry) bool {
	if len(recorded) != len(revised) {
		return false
	}
	for index, was := range recorded {
		now := revised[index]
		if now.EntryID != was.EntryID || now.EntryOrder != was.EntryOrder || now.RunID != was.RunID || now.WorkItemID != was.WorkItemID {
			return false
		}
		if (was.RunAt != nil && !sameTime(was.RunAt, now.RunAt)) || (was.WorkItemAt != nil && !sameTime(was.WorkItemAt, now.WorkItemAt)) {
			return false
		}
	}
	return true
}

// RefusedCandidateEntries is the entries of the candidate its finished review
// refused by name, in the order the candidate applied them, and nil where the
// review refused none by name: an approval, a repair of the candidate as a
// whole, a review not finished, or a candidate of one entry. A candidate of
// one entry is never refused by name, because refusing its one entry is
// refusing it as a whole, which is what its review has always done.
func (g MergeQueueGeneration) RefusedCandidateEntries() ([]MergeQueueCandidateEntry, error) {
	if g.Review == nil || g.Review.FinishedAt == nil || len(g.Review.RefusedEntries) == 0 {
		return nil, nil
	}
	if err := g.validateRefusedEntries(); err != nil {
		return nil, err
	}
	entries, err := g.CandidateEntries()
	if err != nil {
		return nil, err
	}
	var refused []MergeQueueCandidateEntry
	for _, entry := range entries {
		if slices.Contains(g.Review.RefusedEntries, entry.EntryID) {
			refused = append(refused, entry)
		}
	}
	return refused, nil
}

// validateRefusedEntries checks that a review refusing entries by name is a
// repair of a candidate of several, and names only entries of its list, each
// once. The review's binding already covers the list, so a refusal recorded
// against one list of entries is never read against another.
func (g MergeQueueGeneration) validateRefusedEntries() error {
	if g.Review == nil || len(g.Review.RefusedEntries) == 0 {
		return nil
	}
	refuse := func(format string, args ...any) error {
		return fmt.Errorf("generation %d's review refuses entries by name, but %s", g.Number, fmt.Sprintf(format, args...))
	}
	if g.Review.Decision != "repair" {
		return refuse("its decision is %q rather than repair", g.Review.Decision)
	}
	if len(g.Entries) < 2 {
		return refuse("its candidate carries one entry")
	}
	listed := map[string]bool{}
	for _, entry := range g.Entries {
		listed[entry.EntryID] = true
	}
	seen := map[string]bool{}
	for _, refused := range g.Review.RefusedEntries {
		if !listed[refused] {
			return refuse("%q is not an entry its candidate carries", refused)
		}
		if seen[refused] {
			return refuse("it names %s twice", refused)
		}
		seen[refused] = true
	}
	return nil
}

// CandidateSays names the entries the generation's candidate carries, for a
// reason or a report that describes the candidate: each entry's work item and
// run, in the order the candidate applied them. It is empty for a candidate of
// one entry, which the reason around it already names.
func (g MergeQueueGeneration) CandidateSays() string {
	if len(g.Entries) < 2 {
		return ""
	}
	return fmt.Sprintf("the candidate carries %d changes: %s", len(g.Entries), DescribeCandidateEntries(g.Entries))
}

// DescribeCandidateEntries names each entry by its work item and run, in
// order, as one phrase.
func DescribeCandidateEntries(entries []MergeQueueCandidateEntry) string {
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, fmt.Sprintf("%s (entry %d, run %s)", nonEmptyText(entry.WorkItemID, "a work item not recorded"), entry.EntryOrder, nonEmptyText(entry.RunID, "not recorded")))
	}
	return strings.Join(names, ", ")
}

func nonEmptyText(text, otherwise string) string {
	if strings.TrimSpace(text) == "" {
		return otherwise
	}
	return text
}
