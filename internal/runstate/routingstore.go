package runstate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// UpdateRouting applies one routing change to the run as it is stored, under
// the run's write lock, and returns the run as written. It is the only way a
// run's routing changes; see routing.go.
//
// change is applied to a copy of the stored routing (an empty record for a run
// that has none) and reports whether it changed anything. A change that
// changes nothing is a repeated request and returns the stored run whatever
// copy the caller held, so retrying after a restart or a lost reply is safe. A
// change that does change something is written only if the caller's copy holds
// the stored routing exactly: a copy read before another routing change is
// refused with StaleRoutingError and nothing is written.
//
// What is written is the stored run with the new routing, not the caller's
// copy, so no field the caller did not mean to change is touched — the repair
// and review counters among them. A caller holding unsaved changes to other
// fields saves them first.
func (s *Store) UpdateRouting(ctx context.Context, held State, change func(*RunRouting) (bool, error)) (State, error) {
	unlock, err := s.lockRunWrites(ctx, held.RunID)
	if err != nil {
		return State{}, err
	}
	defer unlock()
	stored, err := s.Load(held.RunID)
	if err != nil {
		return State{}, err
	}
	routing := stored.Routing.clone()
	changed, err := change(routing)
	if err != nil {
		return State{}, err
	}
	if !changed {
		return stored, nil
	}
	if !equalRouting(held.Routing, stored.Routing) {
		return State{}, StaleRoutingError{RunID: held.RunID, Held: held.Routing.generation(), Stored: stored.Routing.generation()}
	}
	routing.Version = RoutingVersion
	routing.Generation = stored.Routing.generation() + 1
	next := stored
	next.Routing = routing
	if err := s.validateState(next); err != nil {
		return State{}, err
	}
	if err := s.writeState(next); err != nil {
		return State{}, err
	}
	s.adoptionWentOn(held.RunID)
	return next, nil
}

// SlotOccupiedError is a developer slot another run in flight already holds.
type SlotOccupiedError struct {
	Slot  int
	RunID string
}

func (e SlotOccupiedError) Error() string {
	return fmt.Sprintf("developer slot %d is occupied by run %s", e.Slot, e.RunID)
}

// ClaimSlot records the developer slot a run occupies, under the reservation
// lock so that no two runs holding a slot record one number. The slot has to lie
// within the configured capacity and be recorded by no other run that holds a
// developer slot now (slotNumberHolder). A run holding none that records the
// number may be taken up again later; it is then moved to a free slot, or waits
// for the number where it keeps that slot's endpoint pair (Store.takeUpSlot).
// The record is routing identity only: whether the
// run holds execution capacity is still what Reserve and ReclaimSlot count.
func (s *Store) ClaimSlot(ctx context.Context, held State, number, capacity int, at time.Time) (State, error) {
	if number < 1 || number > capacity {
		return State{}, fmt.Errorf("developer slot %d is outside the configured capacity of %d", number, capacity)
	}
	release, err := s.lockReservations(ctx)
	if err != nil {
		return State{}, err
	}
	defer release()
	active, err := s.Incomplete()
	if err != nil {
		return State{}, fmt.Errorf("discover incomplete runs while claiming a developer slot: %w", err)
	}
	now := time.Now()
	for _, existing := range active {
		if s.slotNumberHolder(existing, held.RunID, now) == number {
			return State{}, SlotOccupiedError{Slot: number, RunID: existing.RunID}
		}
	}
	return s.UpdateRouting(ctx, held, func(routing *RunRouting) (bool, error) {
		return routing.ClaimSlot(number, RoutingClaimed, at)
	})
}

// MigrateRouting establishes routing for a run recorded before routing
// existed, at a point where nothing of the run can still be executing; the
// caller establishes that before calling. A slot the record already names is
// kept. Otherwise the lowest slot within capacity that no run holding a slot
// now records (slotNumberHolder) is allocated now, under the reservation lock,
// and marked as migrated; when
// none is free the run waits with a CapacityError rather than becoming a worker
// beyond capacity. snapshotFor resolves the current validated pair for the
// slot. operation, where the run has an unfinished operation, is recorded with
// unknown history and no switch allowance.
func (s *Store) MigrateRouting(ctx context.Context, held State, capacity int, snapshotFor func(slot int) (RoutingSnapshot, error), operation *OperationRequest, at time.Time) (State, error) {
	if capacity < 1 {
		return State{}, errors.New("max concurrent developers must be greater than zero")
	}
	release, err := s.lockReservations(ctx)
	if err != nil {
		return State{}, err
	}
	defer release()
	active, err := s.Incomplete()
	if err != nil {
		return State{}, fmt.Errorf("discover incomplete runs while migrating routing: %w", err)
	}
	slot := held.RecordedSlot()
	if slot == 0 {
		taken := map[int]bool{}
		now := time.Now()
		for _, existing := range active {
			if slot := s.slotNumberHolder(existing, held.RunID, now); slot != 0 {
				taken[slot] = true
			}
		}
		for number := 1; number <= capacity; number++ {
			if !taken[number] {
				slot = number
				break
			}
		}
		if slot == 0 {
			return State{}, CapacityError{Limit: capacity, Active: len(taken)}
		}
	}
	snapshot, err := snapshotFor(slot)
	if err != nil {
		return State{}, err
	}
	return s.UpdateRouting(ctx, held, func(routing *RunRouting) (bool, error) {
		return routing.migrate(slot, Migration{Snapshot: snapshot, Operation: operation, At: at})
	})
}

// slotNumberHolder is the developer slot number another run keeps from being
// claimed, and zero where it keeps none. A number is kept only by a run that
// holds a developer slot now, by the one rule the count uses
// (HoldsDeveloperSlotNow): a run whose worker is gone, whose slot the harness
// released, or which is paused on work its item waits on records its number
// and keeps nobody out of it. Counting such a run here while the scheduler
// counted its slot free was how a pull could hand out a slot that every claim
// then refused. self is the run claiming, whose own number never counts.
func (s *Store) slotNumberHolder(existing State, self string, now time.Time) int {
	if existing.RunID == self || existing.RecordedSlot() == 0 || !s.HoldsDeveloperSlotNow(existing, now) {
		return 0
	}
	return existing.RecordedSlot()
}

// CapacityReductionProblem refuses a developer capacity that would leave a run
// in flight recording a slot beyond it. Lowering capacity under such a run
// would otherwise have to renumber it or let it overflow silently; the change
// waits until that run has finished instead.
func CapacityReductionProblem(inFlight []State, capacity int) error {
	var beyond []string
	for _, state := range inFlight {
		if slot := state.RecordedSlot(); slot > capacity && state.Status.InFlight() {
			beyond = append(beyond, fmt.Sprintf("run %s occupies developer slot %d", state.RunID, slot))
		}
	}
	if len(beyond) == 0 {
		return nil
	}
	sort.Strings(beyond)
	return fmt.Errorf("developer capacity %d is below a slot in use: %s", capacity, strings.Join(beyond, "; "))
}

// lockRunWrites serializes every write of one run record within and across
// processes. It is held only for the read-compare-write of one record, never
// while anything else is locked after it, so it cannot deadlock against the
// reservation lock taken before it.
func (s *Store) lockRunWrites(ctx context.Context, runID string) (func(), error) {
	if !runIDPattern.MatchString(runID) {
		return nil, errors.New("run id is invalid")
	}
	if err := os.MkdirAll(s.root, 0o700); err != nil {
		return nil, fmt.Errorf("create run state directory: %w", err)
	}
	lock, err := os.OpenFile(filepath.Join(s.root, runID+".write.lock"), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open run write lock: %w", err)
	}
	if err := lockStateFile(ctx, lock); err != nil {
		lock.Close()
		return nil, fmt.Errorf("lock run %s for writing: %w", runID, err)
	}
	return func() { _ = releaseStateFile(lock) }, nil
}

// storedHead reads only what a whole-record write has to compare or keep: the
// stored record's schema version, its revision, its routing, its phase, and its worker. It reads past
// every other field, so a write can still replace a record it could not
// otherwise decode, as it always could; what it refuses is a record whose
// routing or schema this build does not understand.
func (s *Store) storedHead(runID string) (storedRunHead, error) {
	path, err := s.statePath(runID)
	if err != nil {
		return storedRunHead{}, err
	}
	encoded, err := os.ReadFile(path)
	if err != nil {
		return storedRunHead{}, fmt.Errorf("load existing run state before save: %w", err)
	}
	var stored struct {
		SchemaVersion int                    `json:"schema_version"`
		Revision      uint64                 `json:"revision"`
		Status        Status                 `json:"status"`
		Phase         Phase                  `json:"phase"`
		PhaseSince    *time.Time             `json:"phase_since"`
		Routing       *RunRouting            `json:"routing"`
		Worker        *WorkerIdentity        `json:"worker"`
		StopClass     StopClass              `json:"stop_class"`
		CompletedAt   *time.Time             `json:"completed_at"`
		Stops         []RunStop              `json:"stops"`
		StopsDropped  int                    `json:"stops_dropped"`
		StopDecisions []RecordedStopDecision `json:"stop_decisions"`
		Integration   json.RawMessage        `json:"integration"`
	}
	if err := json.Unmarshal(encoded, &stored); err != nil {
		return storedRunHead{}, RefusedStateError{Problem: fmt.Errorf("the stored run %s cannot be read to compare its routing: %w", runID, err)}
	}
	if stored.SchemaVersion > StateSchemaVersion {
		return storedRunHead{}, RefusedStateError{Problem: fmt.Errorf("the stored run %s has schema version %d, newer than this build's %d", runID, stored.SchemaVersion, StateSchemaVersion)}
	}
	if stored.Routing != nil && stored.Routing.Version > RoutingVersion {
		return storedRunHead{}, RefusedStateError{Problem: fmt.Errorf("%w: run %s has routing version %d and this build reads %d", ErrUnsupportedRouting, runID, stored.Routing.Version, RoutingVersion)}
	}
	// Whether the stored record is stopped is read as State.stoppedNow reads it,
	// short of the outcome: a terminal record is stopped unless it succeeded,
	// integrated, with no stop reason.
	integrated := len(stored.Integration) > 0 && string(stored.Integration) != "null"
	stops := stopHistory{
		stopped:     stored.Status.Terminal() && (stored.StopClass != "" || stored.Status != StatusSucceeded || !integrated),
		completedAt: stored.CompletedAt,
		stops:       stored.Stops,
		dropped:     stored.StopsDropped,
	}
	return storedRunHead{routing: stored.Routing, worker: stored.Worker, status: stored.Status, phase: stored.Phase, phaseSince: stored.PhaseSince, revision: stored.Revision, stops: stops, stopDecisions: stored.StopDecisions}, nil
}

// storedRunHead is what storedHead reads of the stored record.
type storedRunHead struct {
	routing  *RunRouting
	worker   *WorkerIdentity
	status   Status
	revision uint64
	// phase and phaseSince are the stored record's phase and when it began,
	// which a write that keeps the phase keeps.
	phase      Phase
	phaseSince *time.Time
	// stops is the stored record's stops, which a whole save keeps (runstop.go).
	stops stopHistory
	// stopDecisions is the stored record's decisions on its stops, which a whole
	// save keeps too (stopdecisionrecord.go).
	stopDecisions []RecordedStopDecision
}

// checkRoutingWrite refuses a whole-record write whose routing is not what is
// stored: a stale copy, or a caller that changed routing other than through
// UpdateRouting.
//
// It hands back what it read of the stored record: the worker, which the write
// keeps, the status, which says whether the write would make a run live, and
// the revision, which the write's copy has to hold (checkRevision).
func (s *Store) checkRoutingWrite(state State) (storedRunHead, error) {
	head, err := s.storedHead(state.RunID)
	if err != nil {
		return storedRunHead{}, err
	}
	stored := head.routing
	if equalRouting(stored, state.Routing) {
		return head, nil
	}
	if stored.generation() != state.Routing.generation() || (stored == nil) != (state.Routing == nil) {
		return storedRunHead{}, StaleRoutingError{RunID: state.RunID, Held: state.Routing.generation(), Stored: stored.generation()}
	}
	return storedRunHead{}, RefusedStateError{Problem: fmt.Errorf("%w: run %s routing changes only through UpdateRouting", ErrRoutingConflict, state.RunID)}
}
