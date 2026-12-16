package orchestrator

// A review that refused named entries of a candidate of several:
// docs/designs/merge-queue-design.md, section 6.2, "When a candidate fails".
// Those entries are handed back exactly as each would be if it had been
// refused alone: each on its own landing record, to its own run, with its own
// run's repair counters deciding what follows (decide). No other entry of the
// candidate is handed back or charged. Where the candidate's first entry is
// not among them, the generation, which is held on that entry's record, is set
// aside as one that can no longer land (runstate.MergeQueueEntriesRefused), so
// the first entry and the rest are built again without the refused ones and
// earn their checks and review afresh. For a code candidate the rest are one
// part of a split (mergequeuesplit.go), so they are built again together as
// the next candidate, whether or not the first entry was refused.
//
// Every refused entry's hand-back is written before the generation is set
// aside, because once it is set aside the failure no longer reads as one. A
// process that stops between the two finds the same refusal on the next pass,
// passes over the hand-backs already written, and finishes the rest.

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// handBackRefused hands back each entry the failure's review refused by name,
// and sets the candidate aside where its first entry, q's, was not refused.
// recovered is told the first hand-back written for the pass's account. A
// hand-back recorded and not yet given to its run is returned as
// MergeQueueHandbackUndelivered, and is given at a later pass as any other is
// (pendingHandback).
func (p MergeQueuePromoter) handBackRefused(ctx context.Context, q *queuePromotion, failure MergeQueueFailure, recovered *MergeQueueRecovery) error {
	entries, err := p.Queue.Entries(q.key)
	if err != nil {
		return fmt.Errorf("read the entries generation %d's review refused: %w", failure.Generation.Number, err)
	}
	byID := map[string]runstate.MergeQueueEntry{}
	for _, entry := range entries {
		byID[entry.EntryID] = entry
	}
	firstRefused := false
	var given []*queuePromotion
	for _, refused := range failure.RefusedEntries {
		target := q
		if refused.EntryID == q.entry.EntryID {
			firstRefused = true
		} else {
			entry, found := byID[refused.EntryID]
			if !found {
				return fmt.Errorf("entry %s, which generation %d's review refused, is not in the queue's record", refused.EntryID, failure.Generation.Number)
			}
			landing, found, err := p.Queue.Landing(q.key, entry.EntryID)
			if err != nil {
				return fmt.Errorf("read the landing record of entry %d, which generation %d's review refused: %w", entry.Order, failure.Generation.Number, err)
			}
			if !found {
				landing = runstate.NewMergeQueueLanding(entry)
			}
			target = &queuePromotion{p: p, worker: q.worker, key: q.key, entry: entry, landing: landing}
		}
		if target.landing.Completion != nil || target.landing.LandedWith != nil || target.landing.PassedOver != nil {
			// An entry that landed, or that the development manager passed over,
			// has nothing to hand back.
			continue
		}
		if target.landing.Handback == nil {
			own := failure
			own.Attributed = true
			own.Reason = refusedEntryReason(failure, refused)
			target.landing.Handback = target.decide(own)
			if err := target.save(); err != nil {
				target.landing.Handback = nil
				return err
			}
		}
		if recovered.Handback == nil {
			recovered.Entry, recovered.Handback = target.entry, target.landing.Handback
		}
		given = append(given, target)
	}
	if rest := unrefused(failure); len(rest) > 0 && !selectedDocument(failure.Generation.Selection) {
		why := fmt.Sprintf("the independent reviewer of generation %d's candidate refused %d of its %d changes by name, and the rest are built again together without them", failure.Generation.Number, len(failure.RefusedEntries), len(failure.Generation.Entries))
		if err := p.writeSplit(q, failure.Generation, runstate.MergeQueueSplitRefusedEntries, "", why, [][]string{rest}, runstate.MergeQueueEntriesRefused); err != nil {
			return err
		}
	} else if !firstRefused && failure.Generation.Invalidated == nil {
		generation := failure.Generation
		generation.Invalidated = &runstate.MergeQueueInvalidation{Reason: runstate.MergeQueueEntriesRefused, At: q.now()}
		if err := p.Queue.RecordGeneration(q.worker, q.key, generation); err != nil {
			return fmt.Errorf("set generation %d aside, whose review refused %d of its entries by name: %w", generation.Number, len(failure.RefusedEntries), err)
		}
	}
	var undelivered error
	for _, target := range given {
		if err := target.handBack(ctx); err != nil {
			if errors.As(err, new(MergeQueueHandbackUndelivered)) {
				if undelivered == nil {
					undelivered = err
				}
				continue
			}
			return err
		}
	}
	return undelivered
}

// unrefused is the ids of the entries of the failure's candidate its review
// did not refuse, in the candidate's order.
func unrefused(failure MergeQueueFailure) []string {
	var rest []string
	for _, entry := range failure.Generation.Entries {
		if !slices.ContainsFunc(failure.RefusedEntries, func(r runstate.MergeQueueCandidateEntry) bool { return r.EntryID == entry.EntryID }) {
			rest = append(rest, entry.EntryID)
		}
	}
	return rest
}

// refusedEntryReason is why one refused entry is handed back: the reviewer
// refused its change by name, naming every entry the candidate carried.
func refusedEntryReason(failure MergeQueueFailure, refused runstate.MergeQueueCandidateEntry) string {
	generation := failure.Generation
	summary := "no summary was given"
	if failure.Review != nil && failure.Review.Summary != "" {
		summary = failure.Review.Summary
	}
	return fmt.Sprintf("the independent reviewer of generation %d's candidate, %s at %s, refused this change (%s, entry %d) by name; %s; the changes it did not refuse are built again without the refused ones, and none of them is charged: %s",
		generation.Number, generation.TargetBranch, generation.TargetBase, refused.WorkItemID, refused.EntryOrder, generation.CandidateSays(), summary)
}

// splitsDocumentCandidate reports a failure of a document candidate of
// several entries that names none of them: a failing check, a refusal of
// the candidate as a whole, or a protected path. Nothing says which change
// failed, so each entry is tried alone (splitDocumentCandidate).
func splitsDocumentCandidate(failure MergeQueueFailure) bool {
	generation := failure.Generation
	return failure.Class == runstate.MergeQueueCandidateDefect && len(failure.RefusedEntries) == 0 &&
		len(generation.Entries) > 1 && selectedDocument(generation.Selection)
}

// splitDocumentCandidate sets aside a document candidate of several entries
// that failed with nothing naming the change at fault, and marks every entry
// it carried to be tried as a candidate of its own, in the order it applied
// them (sections 5.1, "Waiting documents land together", and 6.2 of
// docs/designs/merge-queue-design.md). No entry is handed back
// and none is charged a repair: only an entry whose own candidate then fails is.
//
// Every mark is written before the generation is set aside, because once it
// is set aside the failure no longer reads as one. A process that stops
// between the two finds the same failure on the next pass, passes over the
// marks already written, and finishes the rest.
func (p MergeQueuePromoter) splitDocumentCandidate(q *queuePromotion, failure MergeQueueFailure) error {
	generation := failure.Generation
	entries, err := p.Queue.Entries(q.key)
	if err != nil {
		return fmt.Errorf("read the entries of generation %d's document candidate, which failed: %w", generation.Number, err)
	}
	byID := map[string]runstate.MergeQueueEntry{}
	for _, entry := range entries {
		byID[entry.EntryID] = entry
	}
	at := q.now()
	reason := oneline.Bound(fmt.Sprintf("generation %d's document candidate of %d entries failed, and nothing said which change was at fault: %s",
		generation.Number, len(generation.Entries), failure.Reason), runstate.MaxMergeQueueTextBytes)
	for index, listed := range generation.Entries {
		target := q
		if listed.EntryID != q.entry.EntryID {
			entry, found := byID[listed.EntryID]
			if !found {
				return fmt.Errorf("entry %s, which generation %d's document candidate carried, is not in the queue's record", listed.EntryID, generation.Number)
			}
			landing, found, err := p.Queue.Landing(q.key, entry.EntryID)
			if err != nil {
				return fmt.Errorf("read the landing record of entry %d, which generation %d's document candidate carried: %w", entry.Order, generation.Number, err)
			}
			if !found {
				landing = runstate.NewMergeQueueLanding(entry)
			}
			target = &queuePromotion{p: p, worker: q.worker, key: q.key, entry: entry, landing: landing}
		}
		if !target.landing.Waiting() || target.landing.TryAlone != nil {
			continue
		}
		target.landing.TryAlone = &runstate.MergeQueueTryAlone{
			EntryID: generation.EntryID, EntryOrder: generation.EntryOrder, Generation: generation.Number,
			Index: index, Reason: reason, At: at,
		}
		if err := target.save(); err != nil {
			target.landing.TryAlone = nil
			return err
		}
	}
	if generation.Invalidated == nil {
		generation.Invalidated = &runstate.MergeQueueInvalidation{Reason: runstate.MergeQueueCandidateSplit, At: at}
		if err := p.Queue.RecordGeneration(q.worker, q.key, generation); err != nil {
			return fmt.Errorf("set generation %d aside, whose document candidate of %d entries failed: %w", generation.Number, len(generation.Entries), err)
		}
	}
	return nil
}
