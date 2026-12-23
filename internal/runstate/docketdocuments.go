package runstate

// Document runs on the development manager's list, worked out from run records.
//
// A document run is its owning conversation's until it is handed to her, or
// until it leaves a pull request open that its conversation is not going to
// land (internal/orchestrator/documentdocket.go says which). The handover is
// saved after the stop it follows, so the mark on a stop is never set for it,
// and an open publication records no stop of its own. So the run index names
// such runs by a field of their own (runIndexEntry.DocumentListed), decided by
// DocumentMayBeListed, and DocketStore.List lists each one from its record where
// no line was written for it (docs/designs/stopped-runs-list.md, three more
// kinds the docket build still writes lines for, point 1); the build writes
// none for them, and a line written before that is still read. What the record
// alone cannot say, whether a later attempt of the same document is the latest
// or has landed since, is read from the index entries of the runs naming the
// same document (runIndexEntry.DocumentWrite), not from their records.

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// DocumentMayBeListed reports a document run whose record alone says the
// development manager's list may show it: one she has still to decide
// (DocumentDecidable) that was handed to her, or whose pull request is still
// open (OpenDocumentPublication), and whose publication has not finished or
// been handed back to its owner. It is the one rule for the run index's field
// naming such runs (runIndexEntry.DocumentListed); the docket's build writes no
// line for a document run.
// Like the publication field, the answer goes back to no once the record says
// the publication finished or was handed back.
func DocumentMayBeListed(state State) bool {
	if !state.DocumentDecidable() {
		return false
	}
	if published := state.PullRequest; published != nil && (published.Merged || published.Superseded != "" || published.HandedBack != nil) {
		return false
	}
	return DocumentHandedOver(state) || OpenDocumentPublication(state)
}

// DocumentHandedOver reports a document run that is the development manager's
// to decide about: the last of its document's attempts, every one of which
// stopped without judging the document.
func DocumentHandedOver(state State) bool {
	return state.Document != nil && state.DocumentRetry != nil && state.DocumentRetry.HandedOver
}

// OpenDocumentPublication reports a document run whose pull request is still
// open as far as its record says.
func OpenDocumentPublication(state State) bool {
	published := state.PullRequest
	if published == nil || published.Number <= 0 || published.Merged || published.Superseded != "" || published.HandedBack != nil {
		return false
	}
	open := strings.ToUpper(strings.TrimSpace(published.State))
	return open == "" || open == "OPEN"
}

// documentLanded reports a document run that landed its document.
func documentLanded(state State) bool {
	return state.Document != nil && state.Status == StatusSucceeded && state.Integration != nil
}

// DocumentStopSays is why a document run stopped, in a sentence, as its entry
// on the development manager's list carries it.
func DocumentStopSays(state State) string {
	if said := strings.TrimSpace(StopReason(state.RecordedStopClass(), state.Failure)); said != "" {
		return oneline.Fold(said, 600)
	}
	phase := strings.TrimSpace(string(state.Phase))
	if phase == "" {
		phase = "unrecorded"
	}
	return fmt.Sprintf("it ended %s at its %s step and recorded no reason", state.Status, phase)
}

// documentEndedAt is when a document run's work stopped moving, which its
// entry is dated from and its age measured by.
func documentEndedAt(state State) time.Time {
	if state.CompletedAt != nil {
		return state.CompletedAt.UTC()
	}
	return state.UpdatedAt.UTC()
}

// documentListable reports a document run the list shows, as the docket's
// build dockets one: handed over to her; or with its pull request open, where
// it is not its conversation's latest word on the document, a later run has
// landed the document since it started, or it has stood stopped for the stuck
// merge age. Which run is the latest and which have landed is read from the
// index entries of the runs naming the same document.
func documentListable(state State, index *runIndex, now time.Time, stuckMergeAge time.Duration) bool {
	if !DocumentMayBeListed(state) {
		return false
	}
	if DocumentHandedOver(state) {
		return true
	}
	if index != nil {
		if !latestDocumentWrite(state, index) || documentLandedSince(state, index) {
			return true
		}
	}
	return stuckMergeAge > 0 && now.Sub(documentEndedAt(state)) >= stuckMergeAge
}

// latestDocumentWrite reports a document run being its conversation's latest
// word on its document, among the runs the index names for that document: the
// last attempt of each write, and of those the latest turn, then the greatest
// write, which is how a retry's write comes after the one it retries. A run the
// index does not hold a write for is taken as the latest, which lists it only
// once its age passes.
func latestDocumentWrite(state State, index *runIndex) bool {
	type handoff struct{ conversation, write string }
	type end struct {
		runID         string
		turn, attempt int
	}
	ends := make(map[handoff]end)
	for runID, entry := range index.Runs {
		written := entry.DocumentWrite
		if entry.Document != documentOf(state) || written == nil || written.Conversation != state.Document.ConversationID {
			continue
		}
		key := handoff{written.Conversation, written.Write}
		if seen, ok := ends[key]; !ok || seen.attempt < written.Attempt {
			ends[key] = end{runID: runID, turn: written.Turn, attempt: written.Attempt}
		}
	}
	if len(ends) == 0 {
		return true
	}
	var latest handoff
	found := false
	for key, last := range ends {
		if !found || last.turn > ends[latest].turn || (last.turn == ends[latest].turn && key.write > latest.write) {
			latest, found = key, true
		}
	}
	return ends[latest].runID == state.RunID
}

// documentLandedSince reports a run the index names for the same document that
// landed it after this run started. A landing whose moment the index does not
// hold counts, which lists the run rather than hiding it.
func documentLandedSince(state State, index *runIndex) bool {
	for runID, entry := range index.Runs {
		if runID == state.RunID || entry.Document != documentOf(state) || entry.DocumentWrite == nil || !entry.DocumentWrite.Landed {
			continue
		}
		if entry.EndedAt.IsZero() || entry.EndedAt.After(state.StartedAt) {
			return true
		}
	}
	return false
}

// documentEntryOf is the stopped-run entry of a document run the list shows
// from its record, keyed as a line the docket's build once wrote for one, so
// such a line names the same entry, and dated when the run stopped. What the
// other copies of the document say, what the repository holds of the change
// and the item's counters are joined by the docket's build; until then the
// counters say they were not read. A record that cannot make a valid entry
// makes none.
func documentEntryOf(state State) (triage.Entry, bool) {
	entry := StoppedRunEntry(state, documentEndedAt(state), "")
	document := state.Document
	entry.Document = &triage.Document{
		ID:      document.Candidate.Artifact.ID,
		Title:   oneline.Bound(document.Candidate.Artifact.Title, triage.MaxMessageBytes),
		Path:    document.Candidate.Artifact.Path,
		Origin:  oneline.Bound(document.Origin(), triage.MaxMessageBytes),
		Stopped: oneline.Fold(DocumentStopSays(state), triage.MaxMessageBytes),
	}
	if state.PullRequest != nil {
		entry.Document.PullRequest, entry.Document.PullRequestURL = state.PullRequest.Number, state.PullRequest.URL
	}
	entry.Counters = triage.Counters{RepairAttempts: state.RepairAttempts}
	entry.CountersProblem = stopCountersUnread
	if err := entry.Validate(); err != nil {
		return triage.Entry{}, false
	}
	return entry, true
}

// unlinedDocuments is the entries of the document runs read for the list that
// the list shows (documentListable) and no line for a stopped run of theirs
// names, in the order each stopped, then by run. A run whose stops were already
// placed from its record is not listed again.
func (s *DocketStore) unlinedDocuments(runs map[string]State, recorded []triage.Entry, placed map[string]bool, now time.Time) []triage.Entry {
	var candidates []State
	for runID, state := range runs {
		if placed[runID] || state.Document == nil || !DocumentMayBeListed(state) {
			continue
		}
		lined := slices.ContainsFunc(recorded, func(line triage.Entry) bool {
			return line.Class == triage.ClassStoppedRun && line.SetAside == nil && strings.TrimSpace(line.RunID) == runID
		})
		if !lined {
			candidates = append(candidates, state)
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	// The index is read once for every candidate; one that cannot be read leaves
	// only the handed-over runs and those past their age.
	var index *runIndex
	if read, err := s.runs.runIndex(); err == nil {
		index = &read
	}
	var entries []triage.Entry
	for _, state := range candidates {
		if !documentListable(state, index, now, s.stuckMergeAge) {
			continue
		}
		if entry, made := documentEntryOf(state); made {
			placed[state.RunID] = true
			entries = append(entries, entry)
		}
	}
	slices.SortFunc(entries, func(a, b triage.Entry) int {
		if order := a.RecordedAt.Compare(b.RecordedAt); order != 0 {
			return order
		}
		return strings.Compare(a.RunID, b.RunID)
	})
	return entries
}
