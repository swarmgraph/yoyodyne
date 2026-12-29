package runstate

// Which waiting merge queue entries the Lead Product Manager has been told
// about for waiting a day.
//
// The queue takes entries in the backlog's order and never moves a long wait
// forward itself (docs/designs/merge-queue-design.md, section 3,
// "The order the queue takes entries in"). Once an entry has waited 24 hours since
// admission the harness files one report for the Lead Product Manager, and
// this record is what keeps it to one: it is kept beside the queue's own, so a
// process started after a restart reads it and does not file the report again.
//
// The same record keeps the queue's own long wait, for a machine that cannot
// start programs. It is the queue's rather than one candidate's, so it stands
// whichever entry is first and however often its candidate is built again.

import (
	"context"
	"errors"
	"fmt"
	"time"
)

const mergeQueueLongWaitsName = "long-waits.json"

// MergeQueueLongWaits is when each waiting entry's long wait was reported, and
// the wait for the machine that holds the queue. Only the queue's worker
// writes it, under its lease.
type MergeQueueLongWaits struct {
	Reported map[string]time.Time `json:"reported"`
	// Machine is the check whose whole time for waiting on the machine was
	// spent. While it is set the queue starts no candidate; it is cleared once
	// the machine has room. Nil is a queue not held.
	Machine *MachineWait `json:"machine,omitempty"`
}

func (w MergeQueueLongWaits) validate() error {
	var problems []error
	for entryID, at := range w.Reported {
		if !mergeQueueEntryIDPattern.MatchString(entryID) {
			problems = append(problems, fmt.Errorf("entry id %q is not a merge queue entry id", entryID))
		}
		if at.IsZero() {
			problems = append(problems, fmt.Errorf("entry %s records no time its wait was reported", entryID))
		}
	}
	if w.Machine != nil {
		problems = append(problems, validateMachineWaits([]MachineWait{*w.Machine})...)
	}
	return errors.Join(problems...)
}

// LongWaits is the record of which entries' long waits were reported, and an
// empty record where none has been written.
func (s *MergeQueueStore) LongWaits(key MergeQueueKey) (MergeQueueLongWaits, error) {
	var waits MergeQueueLongWaits
	if _, err := s.readSide(key, mergeQueueLongWaitsName, &waits); err != nil {
		return MergeQueueLongWaits{}, err
	}
	if waits.Reported == nil {
		waits.Reported = map[string]time.Time{}
	}
	return waits, nil
}

// RecordLongWaits replaces the record of which entries' long waits were
// reported.
func (s *MergeQueueStore) RecordLongWaits(ctx context.Context, key MergeQueueKey, waits MergeQueueLongWaits) error {
	reported := make(map[string]time.Time, len(waits.Reported))
	for entryID, at := range waits.Reported {
		reported[entryID] = at.UTC()
	}
	waits.Reported = reported
	if err := errors.Join(key.validate(), waits.validate()); err != nil {
		return fmt.Errorf("merge queue long waits: %w", err)
	}
	return s.writeSide(ctx, key, mergeQueueLongWaitsName, waits)
}
