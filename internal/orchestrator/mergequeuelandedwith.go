package orchestrator

// Completing the landing of a candidate that carried several entries:
// docs/designs/integration-through-a-merge-queue.md, "A candidate of several
// entries". The candidate's landing is held on its first entry's landing
// record, whose completion names every other entry it carried. Each other
// entry's own landing record is then marked as landed with that candidate,
// which ends its turn in the queue; then every entry's run is told the merge
// commit and the other entries landed with it; then every entry's work item is
// confirmed. A candidate of one entry names no other entry, and every step
// here does nothing for it.

import (
	"context"
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// landedWith is the other entries the landed generation's candidate carried,
// in the order it applied them, and nil for a candidate of one entry or a
// landing the forge's own queue built.
func (q *queuePromotion) landedWith(number uint64) ([]runstate.MergeQueueLandedEntry, error) {
	if number == 0 {
		return nil, nil
	}
	generations, err := q.p.Queue.Generations(q.key, q.entry.EntryID)
	if err != nil {
		return nil, err
	}
	for _, generation := range generations {
		if generation.Number != number {
			continue
		}
		entries, err := generation.CandidateEntries()
		if err != nil {
			return nil, err
		}
		var with []runstate.MergeQueueLandedEntry
		for _, entry := range entries[1:] {
			with = append(with, runstate.MergeQueueLandedEntry{EntryID: entry.EntryID, EntryOrder: entry.EntryOrder, RunID: entry.RunID, WorkItemID: entry.WorkItemID})
		}
		return with, nil
	}
	return nil, fmt.Errorf("generation %d of entry %s, which landed, is not on its record", number, q.entry.EntryID)
}

// otherEntries is the queue's record of each other entry the completion
// names, by entry id.
func (q *queuePromotion) otherEntries(completion runstate.MergeQueueCompletion) (map[string]runstate.MergeQueueEntry, error) {
	if len(completion.With) == 0 {
		return nil, nil
	}
	entries, err := q.p.Queue.Entries(q.key)
	if err != nil {
		return nil, fmt.Errorf("read the entries landed with entry %d: %w", q.entry.Order, err)
	}
	byID := map[string]runstate.MergeQueueEntry{}
	for _, entry := range entries {
		byID[entry.EntryID] = entry
	}
	others := map[string]runstate.MergeQueueEntry{}
	for _, other := range completion.With {
		entry, found := byID[other.EntryID]
		if !found {
			return nil, fmt.Errorf("entry %s, landed with entry %d, is not in the queue's record", other.EntryID, q.entry.Order)
		}
		others[other.EntryID] = entry
	}
	return others, nil
}

// endOtherTurns marks each other entry's landing record as landed with this
// candidate, where it is not marked already, so the queue never builds or
// lands any of them again.
func (q *queuePromotion) endOtherTurns(completion runstate.MergeQueueCompletion, others map[string]runstate.MergeQueueEntry) error {
	for _, other := range completion.With {
		landing, found, err := q.p.Queue.Landing(q.key, other.EntryID)
		if err != nil {
			return fmt.Errorf("read the landing record of entry %d, landed with entry %d: %w", other.EntryOrder, q.entry.Order, err)
		}
		if !found {
			landing = runstate.NewMergeQueueLanding(others[other.EntryID])
		}
		if landing.LandedWith != nil {
			continue
		}
		landing.LandedWith = &runstate.MergeQueueLandedWith{
			EntryID: q.entry.EntryID, EntryOrder: q.entry.Order, Generation: completion.Generation,
			Landed: completion.Landed, RemoteMerge: completion.RemoteMerge, At: q.now(),
		}
		if err := q.p.Queue.RecordLanding(q.worker, q.key, landing); err != nil {
			return fmt.Errorf("record entry %d as landed with entry %d: %w", other.EntryOrder, q.entry.Order, err)
		}
	}
	return nil
}

// completionFor is the completion as another entry's run and work item are
// told it: the same landing, naming as landed with it this record's entry,
// which carries the candidate, and every other entry but its own.
func completionFor(completion runstate.MergeQueueCompletion, carrier runstate.MergeQueueEntry, entryID string) runstate.MergeQueueCompletion {
	told := completion
	told.With = []runstate.MergeQueueLandedEntry{{EntryID: carrier.EntryID, EntryOrder: carrier.Order, RunID: carrier.RunID, WorkItemID: carrier.WorkItemID, WorkItemTitle: carrier.WorkItemTitle, Carries: true}}
	for _, other := range completion.With {
		if other.EntryID != entryID {
			told.With = append(told.With, other)
		}
	}
	return told
}

// recordRun writes the landing onto one entry's run.
func (q *queuePromotion) recordRun(ctx context.Context, entry runstate.MergeQueueEntry, completion runstate.MergeQueueCompletion) error {
	review, err := q.resolvedApproval(entry, completion)
	if err != nil {
		return fmt.Errorf("record the landing on run %s: %w", entry.RunID, err)
	}
	if err := q.p.Completion.RecordRun(ctx, entry, completion, review); err != nil {
		return fmt.Errorf("record the landing on run %s: %w", entry.RunID, err)
	}
	return nil
}

// recordWorkItem confirms the landing on one entry's work item, within the
// bound a tracker read has. One not recorded in time is said on the outcome
// and reports false, and the next call tries it again (Promote). Each other
// entry named is given its work item's title from the queue's record of it, so
// the item's note names them in words.
func (q *queuePromotion) recordWorkItem(ctx context.Context, entry runstate.MergeQueueEntry, completion runstate.MergeQueueCompletion, others map[string]runstate.MergeQueueEntry) (bool, error) {
	completion.With = append([]runstate.MergeQueueLandedEntry(nil), completion.With...)
	for index := range completion.With {
		if other, found := others[completion.With[index].EntryID]; found && completion.With[index].WorkItemTitle == "" {
			completion.With[index].WorkItemTitle = other.WorkItemTitle
		}
	}
	bound := q.p.WorkItemBound
	if bound <= 0 {
		bound = mergeQueueWorkItemBound
	}
	itemCtx, cancel := context.WithTimeout(ctx, bound)
	err := q.p.Completion.RecordWorkItem(itemCtx, entry, completion)
	cancel()
	if err == nil {
		return true, nil
	}
	if ctx.Err() != nil {
		return false, fmt.Errorf("record the landing on %s: %w", entry.WorkItemID, err)
	}
	q.outcome.Unrecorded = fmt.Sprintf("entry %d landed, and recording that on %s has not finished (%v); it is tried again at the next pass",
		entry.Order, entry.WorkItemID, err)
	return false, nil
}

// landedWithSentence names, for a work item's note, the other changes that
// landed in the same merge, and is empty for a change that landed alone.
func landedWithSentence(with []runstate.MergeQueueLandedEntry) string {
	if len(with) == 0 {
		return ""
	}
	names := make([]string, 0, len(with))
	for _, other := range with {
		if title := strings.TrimSpace(other.WorkItemTitle); title != "" {
			names = append(names, fmt.Sprintf("%q (%s, run %s)", title, other.WorkItemID, other.RunID))
			continue
		}
		names = append(names, fmt.Sprintf("%s (run %s)", other.WorkItemID, other.RunID))
	}
	return " It landed in the same merge as " + strings.Join(names, ", ") + "."
}
