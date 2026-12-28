package orchestrator

// Starting nothing new while the state is being moved to the new home
// (docs/designs/machine-home.md, step 2 of the move, and runstate/moving.go).
//
// While moving.json is in any phase but ended, a pull of the scheduler starts
// no run, re-run, recurring pass, merge queue pass or delivery, and records
// "the state is being moved to the new home" as why its free slots are empty;
// the recurring trigger and the tracker-refusal corrector start no wakeup.
// A merge queue pass already going when the move begins finishes, and one that
// ends waiting does not go round again by itself (mergeQueuePasses.work): the
// first pull after the move starts the queue again.
// Runs already going carry on and are collected as they end, and the claims this
// machine holds on the shared remote go on being renewed. The orchestrator
// only reads the record: its one writer is runstate.MovingStore.Write, and only
// supervisors call it.
//
// Where several products' supervisors run on one machine, each product's
// scheduler reads the same file at the top of the home they share, so each
// starts nothing new for its own product.

import (
	"fmt"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// MovingRecords says whether the state is being moved to the new home. It is
// satisfied by *runstate.MovingStore. A nil one is a process that reads no such
// record, which starts work as before.
type MovingRecords interface {
	Underway() (runstate.Moving, bool, error)
}

// movingUnderway reads the record. A record that cannot be read is an error,
// which every caller treats as it treats an operator's pause it cannot read:
// nothing is started through it.
func movingUnderway(records MovingRecords) (runstate.Moving, bool, error) {
	if records == nil {
		return runstate.Moving{}, false, nil
	}
	moving, underway, err := records.Underway()
	if err != nil {
		return runstate.Moving{}, false, fmt.Errorf("read whether the state is being moved to the new home: %w", err)
	}
	return moving, underway, nil
}
