package readmodel

// A candidate that carries several entries, as status shows it: the entry
// whose record holds the candidate lists every change in it, each by work
// item, title and run, and says which its reviewer refused by name; every
// other entry it carries says which candidate it is in.

import (
	"fmt"
	"slices"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// QueueCandidateEntry is one change a candidate of several carries.
type QueueCandidateEntry struct {
	EntryID    string `json:"entry_id"`
	Order      uint64 `json:"order"`
	WorkItemID string `json:"work_item_id"`
	// Title is the work item's title as the queue recorded it when the entry
	// was admitted, and empty where the entry is no longer listed.
	Title string `json:"title,omitempty"`
	RunID string `json:"run_id"`
	// Refused is set where the candidate's reviewer refused this change by
	// name.
	Refused bool `json:"refused,omitempty"`
}

// candidateEntriesOf is every change the generation's candidate carries, and
// nil for a candidate of one entry, which the entry's own line already names.
func candidateEntriesOf(generation runstate.MergeQueueGeneration) []QueueCandidateEntry {
	if len(generation.Entries) < 2 {
		return nil
	}
	var refused []string
	if generation.Review != nil {
		refused = generation.Review.RefusedEntries
	}
	carried := make([]QueueCandidateEntry, 0, len(generation.Entries))
	for _, entry := range generation.Entries {
		carried = append(carried, QueueCandidateEntry{
			EntryID: entry.EntryID, Order: entry.EntryOrder, WorkItemID: entry.WorkItemID, RunID: entry.RunID,
			Refused: slices.Contains(refused, entry.EntryID),
		})
	}
	return carried
}

// carriesOnLanding gives an entry being landed the changes its candidate
// carries. A candidate record that cannot be read leaves it without them: the
// landing record has already placed the entry.
func carriesOnLanding(queues MergeQueues, key runstate.MergeQueueKey, read *QueueEntryStanding, landing runstate.MergeQueueLanding) {
	if landing.Completion != nil || landing.Handback != nil || read.Generation == 0 {
		return
	}
	generations, err := queues.Generations(key, read.EntryID)
	if err != nil {
		return
	}
	for _, generation := range generations {
		if generation.Number == read.Generation {
			read.Carries = candidateEntriesOf(generation)
		}
	}
}

// sayCarried names each carried change by its title where the queue lists
// it, and tells every other open entry a candidate carries that it is in that
// candidate, so status does not say it waits for a candidate of its own.
func sayCarried(open []QueueEntryStanding) {
	byID := map[string]int{}
	for index, entry := range open {
		byID[entry.EntryID] = index
	}
	for c := range open {
		carrier := &open[c]
		for index := range carrier.Carries {
			carried := &carrier.Carries[index]
			at, listed := byID[carried.EntryID]
			if !listed {
				continue
			}
			carried.Title = open[at].Title
			if carried.EntryID == carrier.EntryID || open[at].State != QueueEntryWaiting {
				continue
			}
			open[at].CarriedIn = carrier.EntryID
			open[at].Why = fmt.Sprintf("carried in candidate %d of entry %d (%s), with %d other changes; that candidate: %s",
				carrier.Generation, carrier.Order, carrier.WorkItemID, len(carrier.Carries)-1, carrier.Why)
		}
	}
}

// carriesSays is the changes a candidate of several carries, in one line, and
// empty for a candidate of one entry.
func carriesSays(carried []QueueCandidateEntry) string {
	if len(carried) < 2 {
		return ""
	}
	names := make([]string, 0, len(carried))
	for _, entry := range carried {
		name := entry.WorkItemID
		if title := strings.TrimSpace(entry.Title); title != "" {
			name += " " + title
		}
		name += fmt.Sprintf(" (entry %d, run %s)", entry.Order, entry.RunID)
		if entry.Refused {
			name += ", refused by its reviewer"
		}
		names = append(names, name)
	}
	return fmt.Sprintf("%d changes: %s", len(carried), strings.Join(names, "; "))
}

// invalidationWords is why a candidate stopped being one that could land, in
// ordinary words.
func invalidationWords(reason runstate.MergeQueueInvalidationReason) string {
	switch reason {
	case runstate.MergeQueueTargetMoved:
		return "the target branch moved off its base"
	case runstate.MergeQueueChecksChanged:
		return "the project's configured checks changed"
	case runstate.MergeQueueCandidateLost:
		return "the repository no longer holds its commit"
	case runstate.MergeQueueBaseNotLanded:
		return "the candidate it was built on did not land"
	case runstate.MergeQueueReviewedFilesDiffer:
		return "its files differ from the approved head its review stood on"
	case runstate.MergeQueueEntriesRefused:
		return "its reviewer refused some of the changes it carried, and the rest are built again without them"
	case runstate.MergeQueueCandidateSplit:
		return "it carried several documents and failed with nothing saying which one was at fault, so each document is tried as a candidate of its own, and only one that fails alone is handed back"
	}
	return string(reason)
}
