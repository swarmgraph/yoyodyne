package orchestrator

// Waiting document entries landing together: "Waiting documents land
// together" in docs/designs/integration-through-a-merge-queue.md.
//
// The document rule chooses the first document entry: an entry still to be
// tried alone after a failed document candidate first, in that candidate's
// order; then entries whose items were placed first, earliest placement first;
// then the rest in admission order. Further waiting document entries are added
// in that same order until the candidate carries maxDocumentBatch entries,
// passing over one that changes a file already in the candidate, one that would
// take the candidate past the reviewer's size limit on a change, one held for a
// returned change, one whose item depends on the item of an entry not yet
// landed, one whose files cannot be read, one still to be tried alone, and one
// admitted after a code entry that is still waiting. Each
// entry passed over waits for the next document candidate, and the choice
// names it with the reason.
//
// The worker builds the candidate from every entry chosen, in order; the
// document checks and one review run once on it; one landing records every
// entry. A candidate that fails a check or is refused as a whole is set aside
// and each of its entries is marked to be tried alone, with no repair charged
// (MergeQueuePromoter.splitDocumentCandidate); a review that refuses named
// entries hands back only those (mergequeuerefusedentries.go).

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// maxDocumentBatch is the most entries one document candidate carries.
const maxDocumentBatch = 8

// tryAlone is the mark on entry's landing record that it is to be tried alone
// after a failed document candidate, where no generation of its own has been
// built since. A record that cannot be read marks nothing, so the entry is
// chosen as any other document is.
func (o queueOrder) tryAlone(entry runstate.MergeQueueEntry) *runstate.MergeQueueTryAlone {
	if o.records == nil {
		return nil
	}
	landing, found, err := o.records.Landing(entry.Key(), entry.EntryID)
	if err != nil || !found || landing.TryAlone == nil {
		return nil
	}
	generations, err := o.records.Generations(entry.Key(), entry.EntryID)
	if err != nil || !landing.TryAlone.Pending(generations) {
		return nil
	}
	mark := *landing.TryAlone
	return &mark
}

// documentsInOrder is the document entries among ranked, which is given in
// admission order, in the order the document rule takes them.
func documentsInOrder(ranked []rankedEntry) []rankedEntry {
	var documents []rankedEntry
	for _, r := range ranked {
		if r.document {
			documents = append(documents, r)
		}
	}
	sort.SliceStable(documents, func(i, j int) bool {
		a, b := documents[i], documents[j]
		switch {
		case (a.alone != nil) != (b.alone != nil):
			return a.alone != nil
		case a.alone != nil:
			if !a.alone.At.Equal(b.alone.At) {
				return a.alone.At.Before(b.alone.At)
			}
			return a.alone.Index < b.alone.Index
		case (a.placed != nil) != (b.placed != nil):
			return a.placed != nil
		case a.placed != nil:
			return a.placed.Before(*b.placed)
		}
		return false
	})
	return documents
}

// notBehindCode is the documents no waiting code entry among ranked was
// admitted before: a document never starts ahead of code already waiting
// when it was admitted, whether it heads a candidate or shares one.
func notBehindCode(documents, ranked []rankedEntry) []rankedEntry {
	var kept []rankedEntry
	for _, d := range documents {
		if !behindCode(d, ranked) {
			kept = append(kept, d)
		}
	}
	return kept
}

// behindCode says a code entry among ranked was admitted before d and is
// still waiting.
func behindCode(d rankedEntry, ranked []rankedEntry) bool {
	return slices.ContainsFunc(ranked, func(r rankedEntry) bool { return !r.document && r.entry.Order < d.entry.Order })
}

// documentPlacementDecided says a placement put the first of documents ahead
// of a document entry admitted earlier.
func documentPlacementDecided(documents []rankedEntry) bool {
	first := documents[0]
	if first.alone != nil || first.placed == nil {
		return false
	}
	return slices.ContainsFunc(documents[1:], func(r rankedEntry) bool { return r.entry.Order < first.entry.Order })
}

// documentBatch is the further document entries chosen to share first's
// candidate, in the order they were chosen, and each waiting document entry
// passed over with the reason. ranked holds what the order read of every
// waiting entry, and blocked the entries whose work item depends on the item of
// another entry that has not landed.
//
// The first entry goes alone where it is still to be tried alone after a
// failed candidate, where its candidate is already being checked or reviewed,
// and where its files or its size cannot be read, since nothing could then be
// kept apart from it. A choice that only needs to know which entry is next
// (o.sizes nil) adds nothing.
func (o queueOrder) documentBatch(ctx context.Context, first rankedEntry, rule string, ranked []rankedEntry, blocked map[string]bool) ([]runstate.MergeQueueEntry, []runstate.MergeQueueNotSharedWith) {
	if rule != MergeQueueRuleDocument || o.sizes == nil || first.alone != nil || first.inProgress || !first.pathsRead {
		return nil, nil
	}
	limits := o.pipeline.reviewDiffLimits()
	bound := limits.WithDefaults().MaxTotalBytes
	size, err := o.changeSize(ctx, first, limits)
	if err != nil {
		return nil, nil
	}
	files := map[string]bool{}
	for _, path := range first.paths {
		files[path] = true
	}
	// The code that holds a document back is code that could be chosen now:
	// neither held for a returned change nor waiting on another entry's item,
	// as the document rule reads it (rank).
	var waitingCode []rankedEntry
	for _, r := range ranked {
		if !r.document && !blocked[r.entry.EntryID] && (o.heldFor == nil || o.heldFor(r.entry) == "") {
			waitingCode = append(waitingCode, r)
		}
	}
	var shared []runstate.MergeQueueEntry
	var passed []runstate.MergeQueueNotSharedWith
	for _, r := range documentsInOrder(ranked) {
		if r.entry.EntryID == first.entry.EntryID {
			continue
		}
		reason := ""
		switch {
		case len(shared)+1 >= maxDocumentBatch:
			reason = fmt.Sprintf("the candidate already carries %d entries, the most a document candidate carries", maxDocumentBatch)
		case r.alone != nil:
			reason = fmt.Sprintf("it was in generation %d of entry %d's document candidate, which failed, and each of that candidate's entries is tried as a candidate of its own first", r.alone.Generation, r.alone.EntryOrder)
		case r.inProgress:
			reason = "its own candidate is already being checked or reviewed"
		case o.heldFor != nil && o.heldFor(r.entry) != "":
			reason = fmt.Sprintf("it is held for the returned change %s", o.heldFor(r.entry))
		case !r.pathsRead:
			reason = "its files could not be read"
		case blocked[r.entry.EntryID]:
			reason = "its work item depends on the work item of an entry not yet landed"
		case behindCode(r, waitingCode):
			reason = "code admitted before it is still waiting, and a document never starts ahead of code already waiting"
		}
		if reason == "" {
			if common := sharedFiles(r.paths, files); len(common) > 0 {
				reason = "it changes " + nameFiles(common) + ", which an entry already in the candidate changes"
			}
		}
		var added int
		if reason == "" {
			added, err = o.changeSize(ctx, r, limits)
			switch {
			case errors.Is(err, errOverReviewLimit):
				reason = fmt.Sprintf("its change alone is past the reviewer's limit of %d bytes on a change", bound)
			case err != nil:
				reason = fmt.Sprintf("its size against the reviewer's limit on a change could not be measured: %v", err)
			case size+added > bound:
				reason = fmt.Sprintf("adding its %d bytes to the candidate's %d would take the candidate past the reviewer's limit of %d bytes on a change", added, size, bound)
			}
		}
		if reason != "" {
			passed = append(passed, runstate.MergeQueueNotSharedWith{EntryID: r.entry.EntryID, Reason: reason})
			continue
		}
		shared = append(shared, r.entry)
		size += added
		for _, path := range r.paths {
			files[path] = true
		}
	}
	return shared, passed
}

// documentSharing says in ordinary words which document entries the chosen
// document's candidate carries with it and which were passed over and why, or
// that the chosen document is tried alone after a failed candidate.
func (c MergeQueueChoice) documentSharing() string {
	why := ""
	if mark := c.TriedAlone; mark != nil {
		why += fmt.Sprintf("; it was in generation %d of entry %d's document candidate, which failed, so it is built, checked and reviewed as a candidate of its own, and only a failure of that candidate is charged to it", mark.Generation, mark.EntryOrder)
	}
	if n := len(c.SharedWith); n > 0 {
		ids := make([]string, 0, n)
		for _, entry := range c.SharedWith {
			ids = append(ids, entry.EntryID)
		}
		noun := "entries"
		if n == 1 {
			noun = "entry"
		}
		why += fmt.Sprintf("; its candidate carries %d further document %s with it (%s), which are checked, reviewed and landed together", n, noun, strings.Join(ids, ", "))
	}
	if len(c.NotShared) > 0 {
		reasons := make([]string, 0, len(c.NotShared))
		for _, passed := range c.NotShared {
			reasons = append(reasons, passed.EntryID+" because "+passed.Reason)
		}
		why += "; left for the next document candidate: " + strings.Join(reasons, "; ")
	}
	return why
}

// entryLister is what the queue's record of its entries is read from.
type entryLister interface {
	Entries(key runstate.MergeQueueKey) ([]runstate.MergeQueueEntry, error)
}

// carriedEntries is the queue's record of every entry generation's candidate
// carries, in the order it applied them, first being the generation's own
// entry. A candidate of one entry carries first alone.
func carriedEntries(records entryLister, key runstate.MergeQueueKey, generation runstate.MergeQueueGeneration, first runstate.MergeQueueEntry) ([]runstate.MergeQueueEntry, error) {
	if len(generation.Entries) < 2 {
		return []runstate.MergeQueueEntry{first}, nil
	}
	entries, err := records.Entries(key)
	if err != nil {
		return nil, fmt.Errorf("read the entries generation %d's candidate carries: %w", generation.Number, err)
	}
	byID := map[string]runstate.MergeQueueEntry{}
	for _, entry := range entries {
		byID[entry.EntryID] = entry
	}
	carried := []runstate.MergeQueueEntry{first}
	for _, listed := range generation.Entries[1:] {
		entry, found := byID[listed.EntryID]
		if !found {
			return nil, fmt.Errorf("entry %s, which generation %d's candidate carries, is not in the queue's record", listed.EntryID, generation.Number)
		}
		carried = append(carried, entry)
	}
	return carried, nil
}

// maxCandidateTitleBytes bounds the title of a pull request carrying a
// candidate of several entries, which names every work item: eight item ids
// fit, and the forge takes far more.
const maxCandidateTitleBytes = 250

// candidatePullRequestTitle is the title of the pull request that carries a
// candidate: its one work item, or every work item a candidate of several
// carries.
func candidatePullRequestTitle(carried []runstate.MergeQueueEntry) string {
	if len(carried) == 1 {
		return fmt.Sprintf("%s: %s", carried[0].WorkItemID, carried[0].WorkItemTitle)
	}
	ids := make([]string, 0, len(carried))
	for _, entry := range carried {
		ids = append(ids, entry.WorkItemID)
	}
	return oneline.Fold(fmt.Sprintf("%d changes: %s", len(carried), strings.Join(ids, ", ")), maxCandidateTitleBytes)
}

// candidatePullRequestItems names, for the body of a candidate's pull
// request, each entry a candidate of several carries with its work item, and
// is empty for a candidate of one entry, whose body already names its own.
func candidatePullRequestItems(carried []runstate.MergeQueueEntry) string {
	if len(carried) < 2 {
		return ""
	}
	lines := []string{fmt.Sprintf("This candidate carries %d changes, applied in this order:", len(carried))}
	for _, entry := range carried {
		lines = append(lines, fmt.Sprintf("- %s: %s (entry %s, run %s, %s)", entry.WorkItemID, entry.WorkItemTitle, entry.EntryID, entry.RunID, headNamed(entry)))
	}
	return strings.Join(lines, "\n") + "\n\n"
}
