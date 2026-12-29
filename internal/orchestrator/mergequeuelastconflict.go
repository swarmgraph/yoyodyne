package orchestrator

// The latest conflict each queued change met, which the next turn
// (mergequeueorder.go) and the holds on files (mergequeuehold.go) both read
// from here, so that a change owed the next turn is never held for another.
//
// A conflict counts the same wherever it was found: by the queue, whose landing
// record has it before the run's does, or by the change's own run before it
// joined, which only the run's record has (runstate.ConflictFromLanding).

import (
	"slices"
	"sort"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// queueConflict is one hand-back of a change for a conflict.
type queueConflict struct {
	// id is the entry the queue handed back, or the run's own id for a conflict
	// it found itself; the run's record of the hold is kept under it.
	id string
	at time.Time
	// base is the target the change conflicted with and head the change that
	// did. Either is empty where the record does not say.
	base, head string
	// foundByRun says the run found the conflict before the change joined.
	foundByRun bool
	// order is the queue's number for the entry handed back, where there is one.
	order uint64
}

// queueConflicts is one queue's entries by run with their landing records, read
// once for a choice.
type queueConflicts struct {
	records  queueLandingRecords
	key      runstate.MergeQueueKey
	runs     []string
	byRun    map[string][]runstate.MergeQueueEntry
	landings map[string]queueLandingRead
}

type queueLandingRead struct {
	landing runstate.MergeQueueLanding
	waiting bool
	err     error
}

// readConflicts reads key's queue, and is nil where its records cannot be read,
// which gives no change a turn or a hold.
func (o queueOrder) readConflicts(key runstate.MergeQueueKey) *queueConflicts {
	if o.records == nil {
		return nil
	}
	entries, err := o.records.Entries(key)
	if err != nil {
		return nil
	}
	entries = slices.Clone(entries)
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].Order < entries[j].Order })
	q := &queueConflicts{records: o.records, key: key, byRun: map[string][]runstate.MergeQueueEntry{}, landings: map[string]queueLandingRead{}}
	for _, entry := range entries {
		if _, seen := q.byRun[entry.RunID]; !seen {
			q.runs = append(q.runs, entry.RunID)
		}
		q.byRun[entry.RunID] = append(q.byRun[entry.RunID], entry)
		landing, found, err := o.records.Landing(key, entry.EntryID)
		q.landings[entry.EntryID] = queueLandingRead{landing: landing, waiting: err == nil && (!found || landing.Waiting()), err: err}
	}
	return q
}

// handedBack is entry's hand-back for a conflict as the queue's landing record
// has it, and false where it records none or cannot be read.
func (q *queueConflicts) handedBack(entry runstate.MergeQueueEntry) (queueConflict, bool) {
	read := q.landings[entry.EntryID]
	back := read.landing.Handback
	if read.err != nil || back == nil || back.Conflict == nil {
		return queueConflict{}, false
	}
	return queueConflict{id: entry.EntryID, at: back.At.UTC(), base: back.Conflict.TargetBase, head: entry.Head(), order: entry.Order}, true
}

// latest is the latest conflict run's change met on this queue's target,
// wherever it was found, and false where it met none.
//
// A conflict the queue found is on its landing record and, once the attempt
// begins, on the run's as well. It is one conflict, met when the landing record
// says: the run's copy can carry the later time its attempt began, and counts
// only where the landing record cannot answer.
func (q *queueConflicts) latest(run runstate.State) (queueConflict, bool) {
	if q == nil {
		return queueConflict{}, false
	}
	var last queueConflict
	fromLanding := map[string]bool{}
	for _, entry := range q.byRun[run.RunID] {
		if conflict, found := q.handedBack(entry); found {
			fromLanding[conflict.id] = true
			if !conflict.at.Before(last.at) {
				last = conflict
			}
		}
	}
	for _, back := range run.ConflictHandbacks {
		if !fromLanding[back.ID] && back.TargetBranch == q.key.TargetBranch && !back.At.Before(last.at) {
			last = queueConflict{id: back.ID, at: back.At.UTC(), base: back.TargetCommit, head: back.HeadCommit, foundByRun: back.From == runstate.ConflictFromLanding}
		}
	}
	return last, !last.at.IsZero()
}

// since is what became of run's change after a conflict: the entry it waits in
// the queue as, where it has joined, and whether an entry of it admitted since
// has landed or been handed back, or cannot be read, which ends its hold.
func (q *queueConflicts) since(runID string, conflict queueConflict) (*runstate.MergeQueueEntry, bool) {
	var joined *runstate.MergeQueueEntry
	for _, entry := range q.byRun[runID] {
		if entry.EntryID == conflict.id || entry.AdmittedAt.Before(conflict.at) {
			continue
		}
		if !q.landings[entry.EntryID].waiting {
			return nil, true
		}
		joined = &entry
	}
	return joined, false
}

// mayHold is the runs of this queue whose change may hold files: those with an
// entry waiting, and those whose newest entry was handed back for a conflict.
// It keeps a choice from loading the run of every entry the queue ever held.
func (q *queueConflicts) mayHold() []string {
	var runs []string
	for _, runID := range q.runs {
		entries := q.byRun[runID]
		newest := q.landings[entries[len(entries)-1].EntryID]
		if newest.waiting || (newest.err == nil && newest.landing.Handback != nil && newest.landing.Handback.Conflict != nil) {
			runs = append(runs, runID)
		}
	}
	return runs
}

// turn is when entry's change last met a conflict, where the entry holds the
// next turn that gives, and zero where it does not: section 4.1 of
// docs/designs/merge-queue-design.md, and the last of the rules that hold
// whatever the order says, in section 3 of the same design.
//
// A code entry holds it when it was admitted at or after its change's latest
// conflict, and no earlier entry of the same run admitted since that conflict
// has had a candidate built. The turn is kept through any repair before the
// change rejoins, because a repair builds no candidate. It is spent when the
// change's candidate is built: if that candidate conflicts, the new hand-back
// gives a new turn; if it fails a check or its review, the entry admitted after
// it finds the turn spent and goes under the ordinary order. The entry whose
// candidate was built keeps the turn while it still waits, so a candidate
// rebuilt only because the target moved does not lose it.
//
// Everything the turn depends on is already durable before the choice it
// decides: the hand-back is written on the run's record when it is made, the
// entry's admission on the queue's, and a candidate's generation on the queue's
// before it is checked. So the turn is worked out afresh at every choice, and a
// restart reads the same records and goes on. A queue whose records cannot be
// read gives no turn, so the ordinary order decides.
func (q *queueConflicts) turn(entry runstate.MergeQueueEntry, run runstate.State) time.Time {
	conflict, met := q.latest(run)
	if !met || entry.AdmittedAt.Before(conflict.at) {
		return time.Time{}
	}
	for _, earlier := range q.byRun[entry.RunID] {
		if earlier.Order >= entry.Order || earlier.AdmittedAt.Before(conflict.at) {
			continue
		}
		generations, err := q.records.Generations(q.key, earlier.EntryID)
		if err != nil || len(generations) > 0 {
			// Its candidate was built, so the turn is spent; a record that will
			// not read is taken the same way, so it gives no turn it may not owe.
			return time.Time{}
		}
	}
	return conflict.at
}
