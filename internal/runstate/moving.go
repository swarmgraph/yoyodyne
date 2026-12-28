package runstate

// The record that holds every product's new work while the state is moved to
// the new home: moving.json, at the top of the home a process resolved
// (docs/designs/machine-home.md, "The record that holds every product's work
// during the move", which is the ruling the rule on new records of waiting work
// asks for).
//
// While it is in any phase but ended, no part of any product whose state is in
// this home starts new work: the scheduler starts no run, re-run, pass or
// delivery, the dispatchers start no wakeup, a Slack message waits in the
// Slack sink's queue, a message typed at a terminal is refused with one line,
// and an act from the dashboard or the command line that would write state is
// refused. What is already running finishes. Every reader goes through
// MovingStore.Underway, which reads a file in the phase ended exactly as no
// file.
//
// It has three writers, all supervisors, and all write through the one
// function here, MovingStore.Write: the supervisor carrying an attempt, which
// starts it, sets its later phases and marks it ended; a supervisor taking over
// an attempt from one that is gone, which then carries it; and each product's
// supervisor recording its children stopped. Write holds a lock on the file,
// reads it, checks the one of four conditions its caller names, and writes only
// if that condition holds. Nothing else writes the file; the scheduler, the
// dispatchers, the conversations, the dashboard, the command line and the
// Slack sink only read it.
//
// An attempt that gives up marks the file ended rather than removing it, so the
// count of attempts in a row that gave up, and when the next may start, stay in
// the one record every product already reads.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/home"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/recordjson"
)

// MovingFileName is the record's name at the top of the home.
const MovingFileName = home.MovingFileName

// movingLockFileName is the lock Write holds while it reads and writes.
const movingLockFileName = home.MovingLockFileName

// MovingReason is the reason a pull records for ready work it did not start
// because the state is being moved, from the closed list the forward progress
// design keeps.
const MovingReason = "the state is being moved to the new home"

// MovingPhase is where an attempt to move stands.
type MovingPhase string

const (
	// MovingDraining is no new work starting while what runs finishes.
	MovingDraining MovingPhase = "draining"
	// MovingStopping is each product's supervisor stopping its children.
	MovingStopping MovingPhase = "stopping"
	// MovingMoving is the steps of the move being carried out.
	MovingMoving MovingPhase = "moving"
	// MovingEnded is an attempt over, whether the move was made or given up. A
	// file in this phase is read exactly as no file.
	MovingEnded MovingPhase = "ended"
)

// Valid reports one of the four phases.
func (p MovingPhase) Valid() bool {
	switch p {
	case MovingDraining, MovingStopping, MovingMoving, MovingEnded:
		return true
	}
	return false
}

// MovingSupervisor names a supervisor by its product and its process.
type MovingSupervisor struct {
	ProductID domain.ProductID `json:"product_id"`
	Process   int              `json:"process"`
}

// Says is the supervisor in words.
func (s MovingSupervisor) Says() string {
	return fmt.Sprintf("the supervisor of %s (process %d)", s.ProductID, s.Process)
}

// MovingGaveUp is one attempt that gave up: when, and what was still running.
type MovingGaveUp struct {
	At           time.Time `json:"at"`
	StillRunning []string  `json:"still_running,omitempty"`
}

// RecordKey is the attempt's identity in the list, so a save by an older build
// finds each attempt again whatever was added.
func (g MovingGaveUp) RecordKey() string { return g.At.UTC().Format(time.RFC3339Nano) }

// Moving is the record: the phase, the supervisor that created it, when, the
// drain limit it was created with, the products whose supervisors recorded
// their children stopped, and, kept across attempts, each attempt that gave
// up, how many gave up in a row, and when the next may start.
type Moving struct {
	Phase      MovingPhase      `json:"phase"`
	CreatedBy  MovingSupervisor `json:"created_by"`
	CreatedAt  time.Time        `json:"created_at"`
	DrainLimit time.Duration    `json:"drain_limit_ns"`
	// ChildrenStopped is the products whose supervisors have recorded that
	// their children are stopped, in step 5 of the move.
	ChildrenStopped []domain.ProductID `json:"children_stopped,omitempty"`
	GaveUp          []MovingGaveUp     `json:"gave_up,omitempty"`
	GaveUpInARow    int                `json:"gave_up_in_a_row,omitempty"`
	NextAttemptAt   time.Time          `json:"next_attempt_at,omitzero"`
}

// Underway reports a record holding new work back: any phase but ended.
func (m Moving) Underway() bool { return m.Phase != MovingEnded }

// ForTheMove reports an account of empty slots kept empty by the move to the
// new home, which leaves no ready work waiting through any fault of the line.
func (e EmptySlots) ForTheMove() bool {
	return e.Cause == ownership.EmptySlotRule && strings.Contains(e.Reason, MovingReason)
}

// Says is the record as one sentence, for a refusal, a status line, or a
// pull's account of an empty slot.
func (m Moving) Says() string {
	return fmt.Sprintf("%s: %s began the move at %s and nothing new starts until it ends", MovingReason, m.CreatedBy.Says(), m.CreatedAt.Local().Format("2006-01-02 15:04 MST"))
}

// Validate refuses a record no reader could act on.
func (m Moving) Validate() error {
	var problems []error
	if !m.Phase.Valid() {
		problems = append(problems, fmt.Errorf("phase %q is not one of draining, stopping, moving and ended", m.Phase))
	}
	if err := domain.ValidateIdentifier("the product of the supervisor that created it", string(m.CreatedBy.ProductID)); err != nil {
		problems = append(problems, err)
	}
	if m.CreatedBy.Process <= 0 {
		problems = append(problems, fmt.Errorf("the process of the supervisor that created it must be positive, and is %d", m.CreatedBy.Process))
	}
	if m.CreatedAt.IsZero() {
		problems = append(problems, errors.New("the time it was created is required"))
	}
	if m.DrainLimit <= 0 {
		problems = append(problems, errors.New("the drain limit must be more than zero"))
	}
	if m.GaveUpInARow < 0 {
		problems = append(problems, errors.New("the count of attempts in a row that gave up cannot be negative"))
	}
	return errors.Join(problems...)
}

// MovingCondition is what has to hold of the file for Write to write it. There
// are four, made by the functions below, and each write names exactly one.
type MovingCondition struct {
	kind  movingConditionKind
	named MovingSupervisor
}

type movingConditionKind int

const (
	movingAbsentOrEnded movingConditionKind = iota + 1
	movingCarriedBy
	movingStillNaming
	movingStopping
)

// MovingAbsentOrEnded holds where there is no file or the one there is ended:
// the supervisor starting an attempt.
func MovingAbsentOrEnded() MovingCondition { return MovingCondition{kind: movingAbsentOrEnded} }

// MovingStillCarriedBy holds where the file is not ended and still names me
// as the supervisor carrying the attempt: setting stopping from draining,
// setting moving from stopping, and marking the attempt ended when it gives up
// or once the move is done. It no longer holds once another supervisor has
// taken the attempt over.
func MovingStillCarriedBy(me MovingSupervisor) MovingCondition {
	return MovingCondition{kind: movingCarriedBy, named: me}
}

// MovingStillNaming holds where the file is not ended and still names gone as
// the supervisor that created it: a supervisor taking over from one that is no
// longer running. The write may change only the supervisor it names, so a wait
// already under way is neither lost nor restarted.
func MovingStillNaming(gone MovingSupervisor) MovingCondition {
	return MovingCondition{kind: movingStillNaming, named: gone}
}

// MovingInStopping holds where the file is in the phase stopping: a product's
// supervisor recording that its children are stopped.
func MovingInStopping() MovingCondition { return MovingCondition{kind: movingStopping} }

// holds reports whether the condition holds of what the file holds now.
func (c MovingCondition) holds(current Moving, found bool) bool {
	switch c.kind {
	case movingAbsentOrEnded:
		return !found || current.Phase == MovingEnded
	case movingCarriedBy, movingStillNaming:
		return found && current.Underway() && current.CreatedBy == c.named
	case movingStopping:
		return found && current.Phase == MovingStopping
	}
	return false
}

var movingKind = recordjson.Kind{Name: "the record of the move to the new home", Version: 1}

// MovingStore is moving.json at the top of one home.
type MovingStore struct {
	root, anchor string
}

// NewMovingStore is the record at the top of root, the home a process
// resolved.
func NewMovingStore(root string) (*MovingStore, error) {
	root, anchor, err := confinedStateRoot(root)
	if err != nil {
		return nil, err
	}
	return &MovingStore{root: root, anchor: anchor}, nil
}

// Moving is the record of the move for the state this store's runs are in. It
// is at the top of the state, not in the product's folder of runs (Root).
func (s *Store) Moving() (*MovingStore, error) { return NewMovingStore(s.stateRoot) }

// Path is where the record is, so a refusal can say.
func (s *MovingStore) Path() string { return filepath.Join(s.root, MovingFileName) }

// Underway reports the record where it holds new work back. No file, and a
// file in the phase ended, are both reported as nothing under way. A file that
// cannot be read is an error, never nothing, because starting work through a
// move nobody can read would be the one thing the record is there to stop.
func (s *MovingStore) Underway() (Moving, bool, error) {
	if s == nil {
		return Moving{}, false, nil
	}
	encoded, err := readCleanupFile(s.Path())
	if errors.Is(err, fs.ErrNotExist) {
		return Moving{}, false, nil
	}
	if err != nil {
		return Moving{}, false, fmt.Errorf("read the record of the move to the new home %s: %w", s.Path(), err)
	}
	var moving Moving
	if err := movingKind.Decide(s.Path(), encoded, &moving); err != nil {
		return Moving{}, false, fmt.Errorf("read the record of the move to the new home %s: %w", s.Path(), err)
	}
	if err := moving.Validate(); err != nil {
		return Moving{}, false, fmt.Errorf("read the record of the move to the new home %s: %w", s.Path(), err)
	}
	if !moving.Underway() {
		return Moving{}, false, nil
	}
	return moving, true, nil
}

// MovingReader reads the record. It is satisfied by *MovingStore.
type MovingReader interface {
	Underway() (Moving, bool, error)
}

// MovingHold is one schedule of a supervisor holding its work back for the
// move. A schedule asks it when something is due and before anything about that
// changes, so what is held stays due and starts once the move has ended. It
// says why once for as long as the reason stands, however often it is asked.
type MovingHold struct{ said string }

// Holds reports whether nothing may start now: the state is being moved, or
// whether it is cannot be read. what names what was not started, for say. A
// nil reader holds nothing back.
func (h *MovingHold) Holds(reader MovingReader, what string, say func(format string, args ...any)) bool {
	why := ""
	if reader != nil {
		moving, underway, err := reader.Underway()
		switch {
		case err != nil:
			why = fmt.Sprintf("whether the state is being moved to the new home could not be read: %v", err)
		case underway:
			why = moving.Says()
		}
	}
	if why != "" && why != h.said {
		say("%s not started, because %s", what, why)
	}
	h.said = why
	return why != ""
}

// Write is the one way the record is written. It holds the lock on the file,
// reads it, and where condition holds of what it read, writes what change
// makes of it. It reports the record as it stands afterwards and whether it
// wrote. A condition that does not hold is not an error: it is the answer that
// another writer got there first.
//
// change is given the record as read, and whether there was one; a file in the
// phase ended is given as found, because its count of attempts that gave up is
// kept across attempts. A file that cannot be read is an error and is left as
// it is.
func (s *MovingStore) Write(ctx context.Context, condition MovingCondition, change func(current Moving, found bool) Moving) (Moving, bool, error) {
	if condition.kind == 0 {
		return Moving{}, false, errors.New("writing the record of the move needs a condition")
	}
	root, err := pinStateRoot(s.root, s.anchor)
	if err != nil {
		return Moving{}, false, err
	}
	defer root.Close()
	lock, err := root.OpenLock(movingLockFileName, 0o600)
	if err != nil {
		return Moving{}, false, fmt.Errorf("open the lock on the record of the move: %w", err)
	}
	defer closeStateFile(lock)
	if err := lockStateFile(ctx, lock); err != nil {
		return Moving{}, false, fmt.Errorf("wait for the lock on the record of the move: %w", err)
	}
	defer unlockStateFile(lock)

	encoded, err := root.ReadFile(MovingFileName)
	found := err == nil
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Moving{}, false, fmt.Errorf("read the record of the move to the new home %s: %w", s.Path(), err)
	}
	var current Moving
	kept, err := movingKind.Load(s.Path(), encoded, &current)
	if err != nil {
		return Moving{}, false, fmt.Errorf("read the record of the move to the new home %s: %w", s.Path(), err)
	}
	if found {
		if err := current.Validate(); err != nil {
			return Moving{}, false, fmt.Errorf("read the record of the move to the new home %s: %w", s.Path(), err)
		}
	}
	if !condition.holds(current, found) {
		return current, false, nil
	}
	next := change(cloneMoving(current), found)
	if err := next.Validate(); err != nil {
		return current, false, fmt.Errorf("the record of the move to the new home was not written: %w", err)
	}
	if condition.kind == movingCarriedBy && next.CreatedBy != current.CreatedBy {
		return current, false, errors.New("the record of the move to the new home was not written: the supervisor carrying an attempt may not rename the supervisor it names; taking an attempt over is its own write")
	}
	if condition.kind == movingStillNaming {
		taken := cloneMoving(next)
		taken.CreatedBy = current.CreatedBy
		if !sameMoving(taken, current) {
			return current, false, errors.New("the record of the move to the new home was not written: taking over an attempt may change only the supervisor it names")
		}
	}
	next.CreatedAt = next.CreatedAt.UTC()
	saved, err := kept.Save(next)
	if err != nil {
		return current, false, fmt.Errorf("the record of the move to the new home was not written: %w", err)
	}
	if err := root.WriteFile(MovingFileName, saved, 0o600, false); err != nil {
		return current, false, fmt.Errorf("write the record of the move to the new home %s: %w", s.Path(), err)
	}
	return next, true, nil
}

func cloneMoving(m Moving) Moving {
	m.ChildrenStopped = slices.Clone(m.ChildrenStopped)
	m.GaveUp = slices.Clone(m.GaveUp)
	for index := range m.GaveUp {
		m.GaveUp[index].StillRunning = slices.Clone(m.GaveUp[index].StillRunning)
	}
	return m
}

func sameMoving(left, right Moving) bool {
	a, errA := json.Marshal(left)
	b, errB := json.Marshal(right)
	return errA == nil && errB == nil && bytes.Equal(a, b)
}
