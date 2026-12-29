package runstate

// The hold and the wait of a change handed back for a conflict, by the merge
// queue or by its own run before it joined, which then has a hold and no wait:
// section 4.2 of docs/designs/merge-queue-design.md. Each
// hand-back gives the change MaxConflictWait of holding the files it changes,
// counted only while it holds (HoldUsed and HoldingSince, written only by
// ConflictHoldRecorded). The attempt to bring it up to date starts once it holds
// them, waiting only for a candidate on those files already under way and for an
// entry its item depends on (Ahead), and while a change ahead of it in the list
// of returned changes keeps it from holding, it waits for that one
// (WaitsToHold). The run holds no developer slot while it waits, because it has
// already ended waiting on the queue.
//
// The record is written before it decides anything, so a process that takes the
// queue over goes on from it. A record that cannot be read never refuses the run
// it is on: it reads as one that has ended, the change holds nothing, and the
// attempt starts.

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

const (
	// MaxConflictWait is how long each hand-back for a conflict lets the change
	// hold its files, counted only while it holds.
	MaxConflictWait = 2 * time.Hour
	// MaxConflictWaitAhead bounds how many entries one wait names.
	MaxConflictWaitAhead = 32
	// MaxConflictWaitTextBytes bounds each text a wait records.
	MaxConflictWaitTextBytes = 1 << 10
	// ConflictSlotAskHeld is how long a returned change's request for a developer
	// slot keeps a free one from fresh work, unless it is made again. A change
	// that something else has stopped asking for keeps no slot empty.
	ConflictSlotAskHeld = 5 * time.Minute
)

// ConflictWaitEntry is one entry waited for, and which of the conflicting files
// it changes.
type ConflictWaitEntry struct {
	EntryID    string   `json:"entry_id"`
	Order      uint64   `json:"order"`
	WorkItemID string   `json:"work_item_id"`
	Title      string   `json:"title"`
	Paths      []string `json:"paths"`
}

// ConflictWait is the hold and the wait of the change handed back as EntryID:
// the queue's entry, or the id of a conflict the run found itself.
type ConflictWait struct {
	EntryID string    `json:"entry_id"`
	Since   time.Time `json:"since"`
	// Until is the latest the change's hold ends, as worked out when its spell of
	// holding under way began.
	Until time.Time `json:"until"`
	// HoldUsed is how much of its holding time earlier spells used, and
	// HoldingSince when the spell under way began, where one is.
	HoldUsed     time.Duration `json:"hold_used,omitempty"`
	HoldingSince *time.Time    `json:"holding_since,omitempty"`
	// HoldEndedAt is when the last spell of holding ended, where one has.
	HoldEndedAt *time.Time `json:"hold_ended_at,omitempty"`
	// WaitsToHold is the returned change ahead of it in the list that keeps it
	// from holding, with the files they share.
	WaitsToHold *ConflictWaitEntry `json:"waits_to_hold,omitempty"`
	// Ahead are the entries the attempt waits for, and Omitted how many more
	// there were. It is empty on a hand-back nothing had to be waited for.
	Ahead   []ConflictWaitEntry `json:"ahead,omitempty"`
	Omitted int                 `json:"omitted,omitempty"`
	// EndedAt is when the wait ended and Ended why. A wait that ended is never
	// begun again for the same hand-back.
	EndedAt *time.Time `json:"ended_at,omitempty"`
	Ended   string     `json:"ended,omitempty"`
	// SlotAskedAt is when the change, its wait over, last found every developer
	// slot taken.
	SlotAskedAt *time.Time `json:"slot_asked_at,omitempty"`
	// Rejoined is the queue entry the change rejoined as, where it merged again
	// and no attempt was made.
	Rejoined string `json:"rejoined,omitempty"`
	// Unreadable is why the recorded wait could not be read.
	Unreadable string `json:"unreadable,omitempty"`
}

// UnmarshalJSON reads a wait, or records why it could not be read.
func (w *ConflictWait) UnmarshalJSON(encoded []byte) error {
	type recorded ConflictWait
	var read recorded
	err := json.Unmarshal(encoded, &read)
	if err == nil {
		err = ConflictWait(read).Validate()
	}
	if err != nil {
		*w = ConflictWait{Unreadable: boundRecordedText(err.Error(), MaxConflictWaitTextBytes, "…")}
		return nil
	}
	*w = ConflictWait(read)
	return nil
}

// Validate reports every contract violation in the record at once.
func (w ConflictWait) Validate() error {
	var problems []error
	if len(w.Ended) > MaxConflictWaitTextBytes || len(w.Unreadable) > MaxConflictWaitTextBytes {
		problems = append(problems, fmt.Errorf("ended and unreadable are at most %d bytes each", MaxConflictWaitTextBytes))
	}
	for _, ahead := range w.Ahead {
		if len(ahead.Title) > MaxConflictWaitTextBytes {
			problems = append(problems, fmt.Errorf("the title of %s is %d bytes, which exceeds the %d byte bound", ahead.EntryID, len(ahead.Title), MaxConflictWaitTextBytes))
		}
	}
	if held := w.WaitsToHold; held != nil && len(held.Title) > MaxConflictWaitTextBytes {
		problems = append(problems, fmt.Errorf("the title of %s is %d bytes, which exceeds the %d byte bound", held.EntryID, len(held.Title), MaxConflictWaitTextBytes))
	}
	if w.Unreadable != "" {
		return errors.Join(problems...)
	}
	if !validConflictID(w.EntryID) {
		problems = append(problems, fmt.Errorf("entry_id %q is neither a merge queue entry nor a conflict its run found", w.EntryID))
	}
	if w.Since.IsZero() || w.Until.Before(w.Since) {
		problems = append(problems, errors.New("a wait ends after its hand-back"))
	}
	if w.HoldUsed < 0 || w.HoldUsed > MaxConflictWait || (w.HoldingSince != nil && w.HoldingSince.Before(w.Since)) {
		problems = append(problems, fmt.Errorf("a change holds its files for at most %s, after its hand-back", MaxConflictWait))
	}
	if held := w.WaitsToHold; held != nil && (!validConflictID(held.EntryID) || len(held.Paths) == 0 || len(held.Paths) > MaxConflictedPaths) {
		problems = append(problems, fmt.Errorf("the change waited for %q does not name its entry and files", held.EntryID))
	}
	if len(w.Ahead) > MaxConflictWaitAhead || w.Omitted < 0 {
		problems = append(problems, fmt.Errorf("%d entries and %d omitted are not what a wait keeps", len(w.Ahead), w.Omitted))
	}
	for _, ahead := range w.Ahead {
		if !mergeQueueEntryIDPattern.MatchString(ahead.EntryID) || len(ahead.Paths) == 0 || len(ahead.Paths) > MaxConflictedPaths {
			problems = append(problems, fmt.Errorf("the entry waited for %q does not name its entry and files", ahead.EntryID))
		}
	}
	if (w.EndedAt == nil) != (strings.TrimSpace(w.Ended) == "") {
		problems = append(problems, errors.New("a wait that ended says when and why"))
	}
	if w.EndedAt == nil && (w.SlotAskedAt != nil || w.Rejoined != "") {
		problems = append(problems, errors.New("a change whose wait has not ended asks for no slot and rejoins nothing"))
	}
	return errors.Join(problems...)
}

// HoldLeft is how much holding time the hand-back has left at now.
func (w ConflictWait) HoldLeft(now time.Time) time.Duration {
	used := w.HoldUsed
	if w.HoldingSince != nil && now.After(*w.HoldingSince) {
		used += now.Sub(*w.HoldingSince)
	}
	return max(MaxConflictWait-used, 0)
}

// Says is what the change holds, or waits to hold, and what bringing it up to
// date waits for, and empty for a record that could not be read or says none
// of them.
func (w ConflictWait) Says() string {
	if w.Unreadable != "" {
		return ""
	}
	var said []string
	if w.HoldingSince != nil {
		said = append(said, fmt.Sprintf("it holds the files it changes until %s at the latest, so the queue chooses no other entry that changes any of them", w.Until.Local().Format("2006-01-02 15:04 MST")))
	} else if held := w.WaitsToHold; held != nil {
		said = append(said, fmt.Sprintf("it waits to hold the files it changes until %s (%s), handed back for a conflict before it, no longer holds %s", held.Title, held.WorkItemID, strings.Join(held.Paths, ", ")))
	}
	if w.EndedAt == nil && len(w.Ahead) > 0 {
		var entries []string
		for _, ahead := range w.Ahead {
			entries = append(entries, fmt.Sprintf("%s (%s), entry %d, which changes %s", ahead.Title, ahead.WorkItemID, ahead.Order, strings.Join(ahead.Paths, ", ")))
		}
		if w.Omitted > 0 {
			entries = append(entries, fmt.Sprintf("and %d more", w.Omitted))
		}
		said = append(said, "bringing it up to date waits for "+strings.Join(entries, "; "))
	}
	return strings.Join(said, "; ")
}

// ConflictWaitFor is the run's wait for one entry's hand-back, where it records
// one. A record that cannot be read answers for every entry, since which one it
// was for is not known.
func (s State) ConflictWaitFor(entryID string) (ConflictWait, bool) {
	if s.ConflictWait == nil || (s.ConflictWait.EntryID != entryID && s.ConflictWait.Unreadable == "") {
		return ConflictWait{}, false
	}
	return *s.ConflictWait, true
}

// ConflictWaitRecorded writes a wait on the run as stored. It is refused on a
// run that is not waiting on the merge queue.
type ConflictWaitRecorded struct {
	Wait ConflictWait
	At   time.Time
}

func (u ConflictWaitRecorded) apply(state *State) (bool, error) {
	if !state.AwaitingMergeQueue() {
		return false, fmt.Errorf("run %s is not waiting on the merge queue, so no wait for the entries ahead of it is recorded", state.RunID)
	}
	if err := u.Wait.Validate(); err != nil {
		return false, fmt.Errorf("the wait of run %s: %w", state.RunID, err)
	}
	wait := u.Wait
	wait.Ahead = slices.Clone(wait.Ahead)
	keepHold(state.ConflictWait, &wait)
	state.ConflictWait = &wait
	state.UpdatedAt = u.At
	return true, nil
}

// keepHold carries the holding time the stored record has for the same
// hand-back into one about to replace it, because only ConflictHoldRecorded
// writes it.
func keepHold(stored *ConflictWait, next *ConflictWait) {
	if stored == nil || stored.Unreadable != "" || stored.EntryID != next.EntryID {
		return
	}
	next.HoldUsed, next.HoldingSince, next.HoldEndedAt = stored.HoldUsed, stored.HoldingSince, stored.HoldEndedAt
	if stored.HoldingSince != nil {
		next.Until = stored.Until
	}
}

// sameHold says two records of one hand-back hold the same way.
func sameHold(a, b ConflictWait) bool {
	sameTime := func(x, y *time.Time) bool { return (x == nil) == (y == nil) && (x == nil || x.Equal(*y)) }
	sameWaited := func(x, y *ConflictWaitEntry) bool {
		return (x == nil) == (y == nil) && (x == nil || (x.EntryID == y.EntryID && slices.Equal(x.Paths, y.Paths)))
	}
	return a.HoldUsed == b.HoldUsed && sameTime(a.HoldingSince, b.HoldingSince) && sameTime(a.HoldEndedAt, b.HoldEndedAt) && sameWaited(a.WaitsToHold, b.WaitsToHold)
}

// ConflictHoldRecorded records that the change handed back as EntryID, at
// Since, began or ended a spell of holding its files at At, and, while it does
// not hold, the change ahead of it it waits for (WaitsToHold). It is refused on
// a run not waiting on the merge queue, whose record another writer holds, and
// on a record that could not be read, which holds nothing.
type ConflictHoldRecorded struct {
	EntryID     string
	Since       time.Time
	Holding     bool
	WaitsToHold *ConflictWaitEntry
	At          time.Time
}

func (u ConflictHoldRecorded) apply(state *State) (bool, error) {
	if !state.AwaitingMergeQueue() {
		return false, fmt.Errorf("run %s is not waiting on the merge queue, so its hold is not recorded", state.RunID)
	}
	wait, recorded := state.ConflictWaitFor(u.EntryID)
	if recorded && wait.Unreadable != "" {
		return false, fmt.Errorf("the hold of run %s could not be read: %s", state.RunID, wait.Unreadable)
	}
	if !recorded {
		since := u.Since.UTC()
		wait = ConflictWait{EntryID: u.EntryID, Since: since, Until: since.Add(MaxConflictWait)}
	}
	at := u.At.UTC()
	if at.Before(wait.Since) {
		// A clock behind the one that recorded the hand-back starts no spell
		// before it.
		at = wait.Since
	}
	before := wait
	switch {
	case u.Holding && wait.HoldingSince == nil && wait.HoldLeft(at) > 0:
		wait.Until, wait.HoldingSince = at.Add(wait.HoldLeft(at)), &at
	case !u.Holding && wait.HoldingSince != nil:
		ended := u.At.UTC()
		if ended.Before(*wait.HoldingSince) {
			ended = *wait.HoldingSince
		}
		wait.HoldUsed, wait.HoldingSince, wait.HoldEndedAt = MaxConflictWait-wait.HoldLeft(ended), nil, &ended
	}
	if u.Holding {
		wait.WaitsToHold = nil
	} else if u.WaitsToHold != nil {
		held := *u.WaitsToHold
		held.Paths = slices.Clone(held.Paths)
		wait.WaitsToHold = &held
	} else {
		wait.WaitsToHold = nil
	}
	if !recorded && wait.HoldingSince == nil && wait.WaitsToHold == nil {
		return false, nil
	}
	if recorded && sameHold(before, wait) {
		return false, nil
	}
	if err := wait.Validate(); err != nil {
		return false, fmt.Errorf("the hold of run %s: %w", state.RunID, err)
	}
	wait.Ahead = slices.Clone(wait.Ahead)
	state.ConflictWait = &wait
	state.UpdatedAt = u.At
	return true, nil
}

// RejoinedMergeQueue records that a change handed back for a conflict merges
// again and is back in the queue at the same approved head. It names the new
// entry, keeps the hand-back among the run's conflicts, and uses no attempt; the
// run's spending is for what it was before, since nothing is spent on the
// conflict. It changes nothing on a run whose record has moved past the entry
// that was handed back.
type RejoinedMergeQueue struct {
	From     string
	Record   MergeQueueAdmissionRecord
	Handback ConflictHandback
	// Wait is the ended wait, naming the entry rejoined as.
	Wait ConflictWait
	At   time.Time
}

func (u RejoinedMergeQueue) apply(state *State) (bool, error) {
	if !state.AwaitingMergeQueue() || state.MergeQueue.EntryID != u.From {
		return false, nil
	}
	if u.Wait.EndedAt == nil || u.Wait.Rejoined != u.Record.EntryID {
		return false, fmt.Errorf("run %s rejoins the merge queue only with its wait ended, naming the entry", state.RunID)
	}
	if err := u.Wait.Validate(); err != nil {
		return false, fmt.Errorf("the wait of run %s: %w", state.RunID, err)
	}
	record, wait, spending := u.Record, u.Wait, state.ConflictSpending
	keepHold(state.ConflictWait, &wait)
	state.RecordConflictHandback(u.Handback)
	state.ConflictSpending = spending
	state.MergeQueue, state.ConflictWait = &record, &wait
	state.UpdatedAt = u.At
	return true, nil
}

// conflictSlotAsked is when a run still waiting on the queue last asked for a
// developer slot to bring its change up to date, and zero for any other.
func conflictSlotAsked(state State) time.Time {
	if !state.AwaitingMergeQueue() || state.ConflictWait == nil || state.ConflictWait.SlotAskedAt == nil || state.ConflictWait.Rejoined != "" {
		return time.Time{}
	}
	return state.ConflictWait.SlotAskedAt.UTC()
}

// ConflictSlotsAsked is every run whose returned change is owed the next free
// developer slot: its wait is over, and it found every slot taken within
// ConflictSlotAskHeld. A record that will not read is left out.
func (s *Store) ConflictSlotsAsked(now time.Time) ([]State, error) {
	since := now.Add(-ConflictSlotAskHeld)
	return s.indexed("owed a developer slot for a returned change",
		func(entry runIndexEntry) bool { return entry.SlotAskedAt.After(since) },
		func(unreadableRun) bool { return false },
		func(state State) bool { return conflictSlotAsked(state).After(since) })
}
