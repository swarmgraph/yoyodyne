package orchestrator

// A failed code candidate of several entries, halved until the entry at fault
// is found: sections 6.2, "When a
// candidate fails", and 6.3, "The order while a split runs, and a restart", in
// docs/designs/merge-queue-design.md.
//
// A code candidate of several entries that fails a check, changes protected
// paths, or is refused as a whole by its reviewer names no change at fault.
// After the reruns a failed check is already given, Recover cuts its entries
// into two parts in order, the first the larger half
// (MergeQueuePromoter.splitCodeCandidate). No entry is handed back and none is
// charged. Each part is chosen next as a candidate of its own, built on the
// target as it stands at its turn, and checked and reviewed afresh: a part that
// passes lands; a part of several that fails is cut again; a part of one entry
// that fails is that entry's own failure, handed back with a repair charged,
// exactly as any candidate of one entry is. A review refusing named entries
// hands back only those, and makes the rest one part (handBackRefused).
//
// The parts take the next candidates ahead of every numbered rule but priority
// 0 code, and behind a code entry brought up to date after a conflict
// (MergeQueueRuleSplit in rank). A part never takes a new entry, and no
// ordinary candidate takes an entry of a part (queueOrder.share). Who is in a
// part is decided by the first candidate built for it after the split: an
// entry that was superseded, withdrawn or held when it was built has left the
// part and waits in the order as any entry does (queueOrder.splitPart).
//
// Nothing about the split is held in memory: the split on the failed
// generation and the marks on its entries' landing records are read at every
// choice, so a restart goes on with the first part neither landed nor handed
// back. A mark whose split cannot be read leaves its entry waiting in the
// order, with nothing charged, and the choice names it.

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// splitPart is the part of a split a waiting entry is in.
type splitPart struct {
	mark  runstate.MergeQueueSplitMark
	split runstate.MergeQueueSplit
	// part is the part's index in the split, and index the entry's place in
	// the part.
	part, index int
}

// samePart reports two entries in the same part of the same split.
func (s splitPart) samePart(other splitPart) bool {
	return s.mark.Names(other.mark.EntryID, other.mark.Generation) && s.part == other.part
}

// before says s's part is tried before other's: the newer split's parts first,
// so a failing part is narrowed down before the parts after it in the batch
// are tried, which keeps the batch's own order; within one split, by part and
// then by place in the part.
func (s splitPart) before(other splitPart) bool {
	switch {
	case !s.mark.At.Equal(other.mark.At):
		return s.mark.At.After(other.mark.At)
	case s.mark.EntryID != other.mark.EntryID:
		return s.mark.EntryOrder < other.mark.EntryOrder
	case s.part != other.part:
		return s.part < other.part
	}
	return s.index < other.index
}

// splitPart is the part of a split the waiting entry is in, and nil where it
// is in none. unread says, for an entry marked as in a part whose split cannot
// be read, why it waits in the order instead.
func (o queueOrder) splitPart(entry runstate.MergeQueueEntry) (*splitPart, string) {
	if o.records == nil {
		return nil, ""
	}
	key := entry.Key()
	landing, found, err := o.records.Landing(key, entry.EntryID)
	if err != nil || !found || landing.Split == nil {
		return nil, ""
	}
	mark := *landing.Split
	unread := func(why string) (*splitPart, string) {
		return nil, fmt.Sprintf("entry %s is marked as in a part of candidate %d of entry %d, which was split, and %s, so it waits in the order as any entry does and nothing is charged",
			entry.EntryID, mark.Generation, mark.EntryOrder, why)
	}
	generations, err := o.records.Generations(key, mark.EntryID)
	if err != nil {
		return unread(fmt.Sprintf("the record of that split could not be read (%v)", err))
	}
	if mark.Generation == 0 || int(mark.Generation) > len(generations) || generations[mark.Generation-1].Split == nil {
		return unread("no split is recorded on that candidate")
	}
	split := *generations[mark.Generation-1].Split
	part, ok := split.PartOf(entry.EntryID)
	if !ok {
		return unread("that split does not name it")
	}
	// The first candidate built for the part after the split decides who is in
	// it; one that did not carry this entry built the part without it.
	var first *runstate.MergeQueueGeneration
	for _, id := range split.Parts[part] {
		built := generations
		if id != mark.EntryID {
			if built, err = o.records.Generations(key, id); err != nil {
				return unread(fmt.Sprintf("the candidates of entry %s, in the same part, could not be read (%v)", id, err))
			}
		}
		for index := range built {
			if built[index].CreatedAt.After(mark.At) && (first == nil || built[index].CreatedAt.Before(first.CreatedAt)) {
				first = &built[index]
			}
		}
	}
	if first != nil && !slices.ContainsFunc(first.Entries, func(c runstate.MergeQueueCandidateEntry) bool { return c.EntryID == entry.EntryID }) &&
		first.EntryID != entry.EntryID {
		return nil, ""
	}
	return &splitPart{mark: mark, split: split, part: part, index: slices.Index(split.Parts[part], entry.EntryID)}, ""
}

// splitPartOthers is the entries among candidates in chosen's part, after it,
// in the part's order: what the part's candidate carries besides its first.
func splitPartOthers(chosen rankedEntry, candidates []rankedEntry) []runstate.MergeQueueEntry {
	var members []rankedEntry
	for _, r := range candidates {
		if r.split != nil && r.entry.EntryID != chosen.entry.EntryID && r.split.samePart(*chosen.split) {
			members = append(members, r)
		}
	}
	sort.SliceStable(members, func(i, j int) bool { return members[i].split.index < members[j].split.index })
	others := make([]runstate.MergeQueueEntry, 0, len(members))
	for _, r := range members {
		others = append(others, r.entry)
	}
	return others
}

// splitSays is the part a choice took, in ordinary words.
func (c MergeQueueChoice) splitSays() string {
	part := c.SplitPart
	if part == nil {
		return ""
	}
	said := fmt.Sprintf("; it heads part %d of %d of the split of candidate %d of entry %d, which was split because %s; the parts of a split take the next candidates, behind only priority 0 code and code brought up to date after a conflict, so changes already checked once are not sent behind new work, and each part is checked and reviewed afresh",
		part.part+1, len(part.split.Parts), part.mark.Generation, part.mark.EntryOrder, part.split.Says())
	if n := len(c.SharedWith); n > 0 {
		ids := make([]string, 0, n)
		for _, entry := range c.SharedWith {
			ids = append(ids, entry.EntryID)
		}
		said += fmt.Sprintf("; the part carries %d further changes of that candidate (%s) and takes no new entry", n, strings.Join(ids, ", "))
	}
	return said
}

// splitsCodeCandidate reports a failure of a code candidate of several
// entries that names none of them: a failing check, a refusal of the candidate
// as a whole, or protected paths. Nothing says which change failed, so the
// candidate is cut into parts (splitCodeCandidate).
func splitsCodeCandidate(failure MergeQueueFailure) bool {
	generation := failure.Generation
	return failure.Class == runstate.MergeQueueCandidateDefect && len(failure.RefusedEntries) == 0 &&
		len(generation.Entries) > 1 && !selectedDocument(generation.Selection)
}

// splitCodeCandidate cuts a failed code candidate of several entries into two
// parts in its order, the first the larger half. Each entry still waiting is
// marked as in its part, then the split is written on the generation with its
// invalidation, so the split stands before the first part is built. No entry
// is handed back, and none is charged a repair.
func (p MergeQueuePromoter) splitCodeCandidate(q *queuePromotion, failure MergeQueueFailure) error {
	generation := failure.Generation
	kind := runstate.MergeQueueSplitCheck
	switch {
	case failure.Review != nil:
		kind = runstate.MergeQueueSplitReview
	case failure.Check == "" && generation.Paths != nil && len(generation.Paths.Refused) > 0:
		kind = runstate.MergeQueueSplitPaths
	}
	why := fmt.Sprintf("generation %d's candidate of %d code changes failed, and nothing said which change was at fault: %s", generation.Number, len(generation.Entries), failure.Reason)
	return p.writeSplit(q, generation, kind, failure.Check, why, runstate.HalveEntries(generation.Entries), runstate.MergeQueueCandidateSplit)
}

// writeSplit marks every entry of parts still waiting as in its part of the
// split on generation, and then records the split with the generation's
// invalidation for reason. A mark already naming this generation is passed
// over, so a process that stopped part-way finishes the same split.
func (p MergeQueuePromoter) writeSplit(q *queuePromotion, generation runstate.MergeQueueGeneration, kind runstate.MergeQueueSplitKind, check, why string, parts [][]string, reason runstate.MergeQueueInvalidationReason) error {
	at := q.now()
	split := runstate.MergeQueueSplit{Kind: kind, Check: oneline.Bound(check, runstate.MaxMergeQueueTextBytes), Why: oneline.Bound(why, runstate.MaxMergeQueueTextBytes), Parts: parts, At: at}
	// A candidate built as a part of an earlier split says which.
	if from := q.landing.Split; from != nil && generation.CreatedAt.After(from.At) && !from.Names(generation.EntryID, generation.Number) {
		mark := *from
		split.From = &mark
	}
	mark := runstate.MergeQueueSplitMark{EntryID: generation.EntryID, EntryOrder: generation.EntryOrder, Generation: generation.Number, At: at}
	for _, part := range parts {
		for _, id := range part {
			target, err := p.promotionOf(q, id)
			if err != nil {
				return fmt.Errorf("mark entry %s, which generation %d's candidate carried, as in a part of its split: %w", id, generation.Number, err)
			}
			if !target.landing.Waiting() || (target.landing.Split != nil && target.landing.Split.Names(generation.EntryID, generation.Number)) {
				continue
			}
			was := target.landing.Split
			marked := mark
			target.landing.Split = &marked
			if err := target.save(); err != nil {
				target.landing.Split = was
				return err
			}
		}
	}
	if generation.Invalidated == nil {
		generation.Invalidated = &runstate.MergeQueueInvalidation{Reason: reason, At: at}
		generation.Split = &split
		if err := p.Queue.RecordGeneration(q.worker, q.key, generation); err != nil {
			return fmt.Errorf("write the split of generation %d, whose candidate of %d entries failed: %w", generation.Number, len(generation.Entries), err)
		}
	}
	return nil
}

// promotionOf is q for its own entry, and for another entry of the same queue
// a promotion reading that entry's landing record.
func (p MergeQueuePromoter) promotionOf(q *queuePromotion, entryID string) (*queuePromotion, error) {
	if entryID == q.entry.EntryID {
		return q, nil
	}
	entries, err := p.Queue.Entries(q.key)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if entry.EntryID != entryID {
			continue
		}
		landing, found, err := p.Queue.Landing(q.key, entry.EntryID)
		if err != nil {
			return nil, err
		}
		if !found {
			landing = runstate.NewMergeQueueLanding(entry)
		}
		return &queuePromotion{p: p, worker: q.worker, key: q.key, entry: entry, landing: landing}, nil
	}
	return nil, fmt.Errorf("entry %s is not in the queue's record", entryID)
}

// entriesLeft is each entry after the first that generation's candidate
// carries and that has left the queue since it was built: no longer in the
// queue's record, admitted again with another head, or no longer waiting —
// superseded, withdrawn, handed back or landed some other way. held names
// entries a hold now covers, which leave too. Such a candidate never lands:
// it is built again without them.
func entriesLeft(records queueLandingRecords, key runstate.MergeQueueKey, generation runstate.MergeQueueGeneration, held map[string]bool) ([]string, error) {
	if len(generation.Entries) < 2 {
		return nil, nil
	}
	entries, err := records.Entries(key)
	if err != nil {
		return nil, fmt.Errorf("read the entries generation %d's candidate carries: %w", generation.Number, err)
	}
	byID := make(map[string]runstate.MergeQueueEntry, len(entries))
	for _, entry := range entries {
		byID[entry.EntryID] = entry
	}
	var left []string
	for _, listed := range generation.Entries[1:] {
		entry, found := byID[listed.EntryID]
		if !found || entry.Head() != listed.Head || held[listed.EntryID] {
			left = append(left, listed.EntryID)
			continue
		}
		landing, found, err := records.Landing(key, listed.EntryID)
		if err != nil {
			return nil, fmt.Errorf("read the landing record of entry %s, which generation %d's candidate carries: %w", listed.EntryID, generation.Number, err)
		}
		if found && !landing.Waiting() {
			left = append(left, listed.EntryID)
		}
	}
	return left, nil
}

// heldEntries is the set of entries the choice found held.
func heldEntries(choice MergeQueueChoice) map[string]bool {
	held := map[string]bool{}
	for _, entry := range choice.Held {
		held[entry.EntryID] = true
	}
	return held
}

// leftInvalidation sets a candidate aside because entries it carries left the
// queue. Its reason is one every build reads (MergeQueueEntriesRefused), which
// builds the entry again without them and charges nothing.
func leftInvalidation(left []string, at time.Time) *runstate.MergeQueueInvalidation {
	return &runstate.MergeQueueInvalidation{Reason: runstate.MergeQueueEntriesRefused, At: at, Left: slices.Clone(left)}
}
