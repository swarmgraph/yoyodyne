package runstate

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/home"
)

const (
	// Both bounds include the trailing newline written by json.Encoder. Each
	// writer and reader shares its bound so durable state is always reloadable.
	maxEncodedStateBytes = 1 << 20
	maxEncodedEventBytes = 1 << 20
)

const (
	// leaseGrace bounds how long taking a lease waits on a lock that looks held
	// before reporting that a live holder owns the run. It is deliberately far
	// shorter than any real run: a genuine holder keeps its lease for as long as
	// it works on the run, so waiting one out would mean queueing behind a
	// developer rather than refusing a duplicate.
	//
	// What this waits out instead is a lease nobody holds any more. The lock
	// belongs to the open file description, not to the descriptor, so a child
	// process forked while the lease was open shares it until that child execs
	// and its close-on-exec descriptor goes away. The harness forks Git and
	// check processes constantly, so a released lease can keep answering "held"
	// for a few milliseconds afterwards. Believing that would refuse to resume a
	// run whose process is already gone, which is exactly the lost-process-handle
	// mistake recovery exists to avoid.
	leaseGrace = 250 * time.Millisecond
	// leaseGracePoll is how often the lock is retried within that grace.
	leaseGracePoll = 5 * time.Millisecond
)

type Store struct {
	root      string
	productID domain.ProductID
	// stateRoot is the state root the store was made over, which the product's
	// merge queues are read from (MergeQueueLanding).
	stateRoot string
	// sharedSpends is the team's shared record of what each item has spent, handed
	// to every triage store this store makes. It is nil with team mode off.
	sharedSpends SharedSpends
	// promotionWait bounds how long LeasePromotion waits its turn. It is a field
	// only so a test can drive the bound without spending it; every store the
	// harness builds gets promotionQueueWait.
	promotionWait time.Duration
	// promotionQueued is told, once per lease, that a promotion found the
	// branch's lease held and is waiting its turn. It is nil in every store the
	// harness builds and is a test's signal, for the reason the conversation
	// store carries one.
	promotionQueued func()
	// leaseWait bounds how long taking a run's lease waits out a lock that looks
	// held. It is a field only so a test can take the grace's end out of what it
	// asserts; every store the harness builds gets leaseGrace.
	leaseWait time.Duration
	// leaseHeld is told each time taking a run's lease finds the lock held and is
	// about to wait. It is nil in every store the harness builds and is a test's
	// signal, so the test can let the lock go at a moment it knows the wait has
	// begun rather than after a length of time it hopes is inside the grace.
	leaseHeld func()
	// signalGroup asks whether a process group still has members, as
	// syscall.Kill(-group, 0) does, and is nil in every store the harness
	// builds. It is a field only so a test can give the answer a real group
	// cannot be made to give on demand, such as a permission refusal.
	signalGroup func(group int) error
	// hostname is os.Hostname, and is nil in every store the harness builds.
	// It is a field only so a test can change the host name between a launch
	// and its recovery, as joining another network does on macOS.
	hostname func() (string, error)
	// reading, where it is set, is one reading's memory of the listings it has
	// already made (OneReading). It is nil in every store but the ones a
	// reading opens for itself.
	reading *oneReading
	// memo, where it is set, is what earlier readings decoded of each record,
	// kept between them (Remembering). It is nil in every store but the ones a
	// reader that builds the same picture every few seconds opens.
	memo *RecordMemo
	// stamps, where set, stamps each file once for one reading, for checking
	// the prices memo kept (StampingWith).
	stamps *FileStamps
}

type ExistingWorkItemError struct {
	State State
}

func (e ExistingWorkItemError) Error() string {
	return fmt.Sprintf("work item %s already has incomplete run %s", e.State.WorkItemID, e.State.RunID)
}

// ErrNoRunInFlight reports that a work item has no incomplete run to adopt, so
// the caller may reserve a fresh one.
var ErrNoRunInFlight = errors.New("work item has no run in flight")

// ErrRunHeld reports that a run's lease belongs to a live holder. Somebody is
// already acting on the run, so this process must leave it alone rather than
// decide anything about it.
var ErrRunHeld = errors.New("run is held by another process")

// Lease is exclusive ownership of something only one process may act on at a
// time: an in-flight run, held for as long as a process acts on it; a promotion
// into one target branch, held for as long as that promotion takes; or the
// account rotation, held for as long as one start takes to choose and record
// which account it spends. Only one holder exists at a time, so a run resumed by
// a second process is as singular as one a first process reserved. It is an
// advisory file lock, which the operating system releases if its holder exits
// unexpectedly: an interrupted run stays adoptable, and a crashed promotion or
// start blocks nobody, rather than any of them becoming permanently owned by a
// process that no longer exists.
type Lease struct {
	// label names what this lease owns, so a failure to release says which.
	label string
	file  *os.File
	// holder is the stamp a reader observes this lease by, on the leases that keep
	// one. It is empty on the rest: a lease nobody has to watch from outside
	// carries nothing to keep in step with the lock.
	holder string
	// watchStamp is what a watch lease last wrote to its holder stamp, so the
	// session can stamp each pull without reading its own stamp back
	// (WatchStore.StampPull). It is nil on every other lease.
	watchStamp *WatchHolder
	// scope names the one thing of its kind this lease owns, on the leases a
	// write is asked to present: a merge queue's worker lease names its queue,
	// so a worker for one queue cannot write another's generations.
	scope string
	// adoption is the developer slot a run lease taken by AdoptWithin gives back
	// if it is let go before the run goes on (adoption.go), and nil on every
	// other lease.
	adoption *pendingAdoption
}

// releaseStateFile drops a lock and closes the file it was taken on, in that
// order, and it is how every lock in this package is let go of.
//
// The order is the whole of it. Closing would drop the lock anyway, but it is
// the step that can fail with nothing left to try again: Go does not retry an
// interrupted close and marks the descriptor closed regardless, so a lock
// released only by closing could stay taken with no handle left to let go of it.
// And a close is not even the moment the lock ends when somebody else still has
// the descriptor: the lock belongs to the open file description, which a process
// forked while it was held shares until that child execs — and the harness forks
// Git and check processes constantly. Either way what the next acquirer is told
// is that another process holds something nobody holds, which is the one answer
// it cannot act on. Unlocking first makes a failed close a leaked descriptor at
// worst, never a lock nobody can see.
func releaseStateFile(file *os.File) error {
	return errors.Join(unlockStateFile(file), closeStateFile(file))
}

// Release drops the lease. Releasing twice is a no-op, so a caller can defer it
// unconditionally.
//
// The stamp a reader observes goes before the lock is dropped, so no reader
// sees a holder for a lease the next process may already own. A stamp that
// could not be removed is reported: what it leaves behind is this process
// described as still holding something it let go of.
//
// A lease AdoptWithin handed over for a run that held no developer slot before
// it was taken up, let go before this process wrote anything to the run, gives
// the slot back first, while the lease is still held (Lease.Abandon).
func (l *Lease) Release() error {
	if l == nil || l.file == nil {
		return nil
	}
	if l.adoption != nil {
		return l.Abandon(adoptionLetGo)
	}
	file := l.file
	l.file = nil
	var cleared error
	if l.holder != "" {
		releaseWorker(l.holder)
		if err := os.Remove(l.holder); err != nil && !errors.Is(err, os.ErrNotExist) {
			cleared = fmt.Errorf("clear the %s holder: %w", l.label, err)
		}
		l.holder = ""
	}
	if err := errors.Join(cleared, releaseStateFile(file)); err != nil {
		return fmt.Errorf("release %s lease: %w", l.label, err)
	}
	return nil
}

// CapacityError is every developer slot being occupied. It carries the two
// numbers rather than only refusing, because a caller that waits for a slot
// rather than failing has to be able to say what it is waiting on — and the
// fields are named in its JSON for the same reason: a state an operator reads is
// a state a machine reads too.
//
// Landings marks the refusal as the document landings' own count being full
// rather than the developer slots (see ReserveDocumentLanding).
type CapacityError struct {
	Limit    int  `json:"limit"`
	Active   int  `json:"active"`
	Landings bool `json:"landings,omitempty"`
	// OutsideFiles is a run that brings a file in refused because another is
	// in flight.
	OutsideFiles bool `json:"outside_files,omitempty"`
	// Slot and HeldBy are a run taken up again refused because the slot number
	// it records was claimed by another run while it held none, which now holds
	// it (takeUpSlot). It waits for that slot, as any refusal here waits, and
	// every other slot stays free for other work. Pinned says why it waits for
	// that one: it keeps the endpoint pair that slot is configured with.
	Slot   int    `json:"slot,omitempty"`
	HeldBy string `json:"held_by,omitempty"`
	Pinned bool   `json:"pinned,omitempty"`
}

func (e CapacityError) Error() string {
	if e.OutsideFiles {
		return fmt.Sprintf("a run bringing an outside file in is already going: %d running, limit %d", e.Active, e.Limit)
	}
	if e.Landings {
		return fmt.Sprintf("document landings are full: %d landing(s) running, limit %d", e.Active, e.Limit)
	}
	if e.Slot != 0 && e.Pinned {
		return fmt.Sprintf("developer slot %d is held by run %s, and this run waits for that slot because it keeps the endpoint pair slot %d is configured with; no other slot is held for it", e.Slot, e.HeldBy, e.Slot)
	}
	if e.Slot != 0 {
		return fmt.Sprintf("developer slot %d, which this run records, is held by run %s, so the run waits for it rather than share it", e.Slot, e.HeldBy)
	}
	return fmt.Sprintf("developer capacity is full: %d active run(s), limit %d", e.Active, e.Limit)
}

func NewStore(root string, productID domain.ProductID) (*Store, error) {
	if !filepath.IsAbs(root) {
		return nil, errors.New("state root must be an absolute path")
	}
	if err := domain.ValidateIdentifier("product id", string(productID)); err != nil {
		return nil, err
	}
	return &Store{
		root:          filepath.Join(home.ProductDirectory(root, string(productID)), "runs"),
		productID:     productID,
		stateRoot:     root,
		promotionWait: promotionQueueWait,
		leaseWait:     leaseGrace,
	}, nil
}

func (s *Store) Root() string {
	return s.root
}

// Reserve atomically checks duplicate work and global developer capacity,
// creates the pending run state, and returns the lease that makes this process
// the run's only owner. The advisory reservation lock serializes this short
// check/create critical section across Yoyodyne processes and is released by
// the operating system if a process exits unexpectedly.
func (s *Store) Reserve(ctx context.Context, state State, maxConcurrent int) (*Lease, error) {
	if maxConcurrent < 1 {
		return nil, errors.New("max concurrent developers must be greater than zero")
	}
	if state.Document != nil || state.Headers != nil {
		return nil, errors.New("a document landing is reserved against the document landings, not a developer slot")
	}
	if state.OutsideFile != nil {
		return nil, errors.New("a run that brings a file in is reserved on its own, not against a developer slot")
	}
	return s.reserve(ctx, state, func(active []State) error {
		// A run paused on work its item waits on is in flight for the duplicate
		// check and holds no slot here: see State.HoldsDeveloperSlot. Nor does a
		// run whose worker is gone: see HoldsDeveloperSlotNow.
		return s.developerSlotsFull(active, state.RunID, maxConcurrent, time.Now())
	})
}

// developerSlotsFull is the one count every way of taking a developer slot
// refuses by: the runs among active that hold a slot by HoldsDeveloperSlotNow,
// other than runID itself, against maxConcurrent. It is only meaningful under
// the reservation lock, with active read inside it, which is what makes the
// count and the write that takes the slot one act (Reserve, ReclaimSlot,
// ReserveLive).
func (s *Store) developerSlotsFull(active []State, runID string, maxConcurrent int, now time.Time) error {
	holding := 0
	for _, existing := range active {
		if existing.RunID != runID && s.HoldsDeveloperSlotNow(existing, now) {
			holding++
		}
	}
	if holding >= maxConcurrent {
		return CapacityError{Limit: maxConcurrent, Active: holding}
	}
	return nil
}

// SlotPairs resolves the endpoint pair a run is pinned to when it is taken up
// in a developer slot other than the one it recorded: the slot's explicit pair
// where it configures one, and the developer's own endpoint where it does not,
// read from the configuration as it stands now and for the run's own labels.
// The store reads no configuration, so whoever takes a run up and knows it
// hands this over on the context (WithSlotPairs).
type SlotPairs func(state State, slot int) (RoutingSnapshot, error)

type slotPairsKey struct{}

// WithSlotPairs carries the resolver for the pairs of the developer slots on
// the context a run is taken up under, so a run that keeps its slot's pair is
// moved to a free slot and pinned to that slot's pair rather than wait for its
// own (takeUpSlot).
func WithSlotPairs(ctx context.Context, pairs SlotPairs) context.Context {
	return context.WithValue(ctx, slotPairsKey{}, pairs)
}

func slotPairsOf(ctx context.Context) SlotPairs {
	pairs, _ := ctx.Value(slotPairsKey{}).(SlotPairs)
	return pairs
}

// takeUpSlot is how a run taken up again comes to record a developer slot
// number no other run holding a slot now records (slotNumberHolder). A run
// holding no slot — paused on work its item waits on, released for want of a
// live worker, or not in flight — keeps nobody out of its number, so another
// run may have claimed it meanwhile. Where that happened the run is moved to
// the lowest number free within capacity, a slot kept for one kind of work
// included, and records it, so ready work never waits behind one busy slot
// while another sits idle and work on a change already written is taken ahead
// of fresh work by the first slot to free. A run with no endpoint pair is
// renumbered (RunRouting.MoveSlot). A run pinned to its slot's pair is moved
// and pinned to the new slot's own pair (RunRouting.MoveSlotRepinned), with the
// earlier and the new pair recorded, so no slot runs another slot's pair; that
// needs the slots' pairs (WithSlotPairs), and a caller that hands none over
// leaves such a run waiting for its own slot, the refusal naming the slot.
//
// A capacity below one is a caller that does not know the configured limit
// (Adopt); it cannot choose a number within it, so the run waits for its own.
// Like developerSlotsFull it is only meaningful under the reservation lock,
// with active read inside it, which is what keeps two runs taken up at once
// from moving to one number.
func (s *Store) takeUpSlot(ctx context.Context, active []State, state State, capacity int, now time.Time) (State, error) {
	number := state.RecordedSlot()
	if number == 0 {
		return state, nil
	}
	taken := map[int]string{}
	for _, existing := range active {
		if held := s.slotNumberHolder(existing, state.RunID, now); held != 0 {
			taken[held] = existing.RunID
		}
	}
	holder, busy := taken[number]
	if !busy {
		return state, nil
	}
	pinned := state.Routing.Developer != nil
	pairs := slotPairsOf(ctx)
	refusal := CapacityError{Limit: capacity, Active: s.HoldingDeveloperSlotsNow(active, now), Slot: number, HeldBy: holder, Pinned: pinned}
	if (pinned && pairs == nil) || capacity < 1 {
		return state, refusal
	}
	for free := 1; free <= capacity; free++ {
		if _, busy := taken[free]; busy {
			continue
		}
		if pinned {
			snapshot, err := pairs(state, free)
			if err != nil {
				return state, fmt.Errorf("resolve developer slot %d's endpoints for run %s, taken up again while slot %d is held by run %s: %w", free, state.RunID, number, holder, err)
			}
			snapshot.RecordedAt = now.UTC()
			because := fmt.Sprintf("developer slot %d was held by run %s when this run was taken up again, so it runs in free developer slot %d ahead of new work, on slot %d's own endpoints (%s) instead of slot %d's (%s)",
				number, holder, free, free, snapshot.DescribePair(), number, state.Routing.Developer.DescribePair())
			moved, err := s.UpdateRouting(ctx, state, func(routing *RunRouting) (bool, error) {
				return routing.MoveSlotRepinned(free, snapshot, because, now)
			})
			if err != nil {
				return state, fmt.Errorf("record developer slot %d and its endpoints for run %s, taken up again while slot %d is held by run %s: %w", free, state.RunID, number, holder, err)
			}
			state.Routing = moved.Routing
			return state, nil
		}
		because := fmt.Sprintf("developer slot %d was held by run %s when this run was taken up again, and this run keeps no endpoint pair that would make it wait for that slot", number, holder)
		moved, err := s.UpdateRouting(ctx, state, func(routing *RunRouting) (bool, error) {
			return routing.MoveSlot(free, because, now)
		})
		if err != nil {
			return state, fmt.Errorf("record developer slot %d for run %s, taken up again while slot %d is held by run %s: %w", free, state.RunID, number, holder, err)
		}
		state.Routing = moved.Routing
		return state, nil
	}
	return state, CapacityError{Limit: capacity, Active: refusal.Active}
}

// ReserveDocumentLanding is Reserve for a confirmed document's landing, counted
// against execution.document_landings rather than the developer slots: under
// the same lock and with the same duplicate check, it refuses only where
// maxLandings landings are already in flight, however many developer runs are,
// and it is never counted against a developer run's reservation.
func (s *Store) ReserveDocumentLanding(ctx context.Context, state State, maxLandings int) (*Lease, error) {
	if maxLandings < 1 {
		return nil, errors.New("document landings must be greater than zero")
	}
	if state.Document == nil && state.Headers == nil {
		return nil, errors.New("only a confirmed document's run, or the weekly header landing, is reserved as a document landing")
	}
	return s.reserve(ctx, state, func(active []State) error {
		if holding := HoldingDocumentLandings(active); holding >= maxLandings {
			return CapacityError{Limit: maxLandings, Active: holding, Landings: true}
		}
		return nil
	})
}

// reserve is the check-and-create both reservations share, with full refusing
// the run where the count it is reserved against is full.
func (s *Store) reserve(ctx context.Context, state State, full func(active []State) error) (*Lease, error) {
	if state.Status != StatusPending {
		return nil, fmt.Errorf("reserved run state must be pending, got %q", state.Status)
	}
	state, err := state.withRecordedTextsBounded()
	if err != nil {
		return nil, err
	}
	if err := s.validateState(state); err != nil {
		return nil, err
	}
	// The index is brought up to date before the lock is taken, so whatever
	// it has to read is read with no reservation waiting on it.
	if _, err := s.runIndex(); err != nil {
		return nil, fmt.Errorf("read the run index before reserving: %w", err)
	}
	release, err := s.lockReservations(ctx)
	if err != nil {
		return nil, err
	}
	defer release()

	active, err := s.Incomplete()
	if err != nil {
		return nil, fmt.Errorf("discover incomplete runs while reserving: %w", err)
	}
	for _, existing := range active {
		if existing.WorkItemID == state.WorkItemID {
			return nil, ExistingWorkItemError{State: existing}
		}
	}
	if err := full(active); err != nil {
		return nil, err
	}
	// The lease is taken before the state exists, so no run is ever recorded as
	// in flight without an owner holding it.
	lease, held, err := s.takeLease(ctx, state.RunID)
	if err != nil {
		return nil, err
	}
	if !held {
		return nil, fmt.Errorf("run %s is already held by another process", state.RunID)
	}
	worker := thisWorker(state.RunID, 1)
	if err := s.stampLease(lease, state.RunID, worker); err != nil {
		return nil, errors.Join(err, lease.Release())
	}
	state.Worker = &worker
	if err := s.Create(state); err != nil {
		return nil, errors.Join(fmt.Errorf("create reserved run state: %w", err), lease.Release())
	}
	return lease, nil
}

// HoldingDeveloperSlots counts the runs among states that hold a developer slot,
// which is what the configured limit is measured against.
func HoldingDeveloperSlots(states []State) int {
	holding := 0
	for _, state := range states {
		if state.HoldsDeveloperSlot() {
			holding++
		}
	}
	return holding
}

// HoldsDeveloperSlotNow is State.HoldsDeveloperSlot with the run's worker
// asked as well: a run whose record says it is in flight, and whose worker's
// process has been shown to be gone, is doing no work and holds no slot.
// Counting it was how every slot came to read as full while no run was going.
//
// Only a process shown to be gone is left out (WorkerReading.ProcessGone). A
// worker that cannot be shown either way is still counted, because a reading
// the operating system could not make would otherwise let the harness start
// more runs than its configured limit; so is one still running the program
// that took the run with nothing holding its lease, which is the moment
// between one step and the next; one that stays that way past UnheldRunQuiet
// is let go by the slot release at the next pull. A run its session stopped for a redeploy is
// counted too: its worker is the program that was replaced, and the slot is
// kept for the session that comes back and picks it up, until the slot release
// lets go of one whose own blocker stands on its item (BlockedBeforeRestart).
//
// A run whose slot the harness released for the worker it names now
// (ReleaseSlotsWithNoLiveWorker) holds none either, whatever that worker reads
// as, until a new worker attempt takes it up.
func (s *Store) HoldsDeveloperSlotNow(state State, now time.Time) bool {
	if !state.HoldsDeveloperSlot() {
		return false
	}
	if state.SlotRelease.releasesWorker(state.Worker) {
		return false
	}
	if state.RedeployStop != nil {
		return true
	}
	return !s.Worker(state, now).ProcessGone()
}

// HoldingDeveloperSlotsNow counts the runs among states that hold a developer
// slot by HoldsDeveloperSlotNow, which is what a reservation is measured
// against.
func (s *Store) HoldingDeveloperSlotsNow(states []State, now time.Time) int {
	holding := 0
	for _, state := range states {
		if s.HoldsDeveloperSlotNow(state, now) {
			holding++
		}
	}
	return holding
}

// HoldingDocumentLandings counts the runs among states that are confirmed
// documents landing, which is what execution.document_landings is measured
// against.
func HoldingDocumentLandings(states []State) int {
	holding := 0
	for _, state := range states {
		if state.HoldsDocumentLanding() {
			holding++
		}
	}
	return holding
}

// ReclaimSlot is how a run paused on work its item waits on, waiting for its
// epic or on the reading guard hold, or waiting for the forge's checks on a pushed commit, takes a developer
// slot again before it continues. It is the reservation's capacity check made
// for a run that already exists: under the same lock, against the same limit,
// counting every other run that holds a slot, and it refuses with the same
// CapacityError a fresh reservation does, so a continuation waits for a slot
// exactly as a fresh pull does. On success the pause is cleared and saved in the
// same critical section, which is what makes the slot this run's rather than one
// a reservation beside it could also have counted free. A refusal changes
// nothing: the run stays paused and holds no slot.
//
// The caller holds the run's lease, as it does for every write to the run.
func (s *Store) ReclaimSlot(ctx context.Context, state State, maxConcurrent int) (State, error) {
	if maxConcurrent < 1 {
		return state, errors.New("max concurrent developers must be greater than zero")
	}
	if !state.AwaitsContinuation() {
		return state, nil
	}
	// The index is brought up to date before the lock is taken, so whatever
	// it has to read is read with no reservation waiting on it.
	if _, err := s.runIndex(); err != nil {
		return state, fmt.Errorf("read the run index before reserving: %w", err)
	}
	release, err := s.lockReservations(ctx)
	if err != nil {
		return state, err
	}
	defer release()

	active, err := s.Incomplete()
	if err != nil {
		return state, fmt.Errorf("discover incomplete runs while reclaiming a developer slot: %w", err)
	}
	now := time.Now()
	if err := s.developerSlotsFull(active, state.RunID, maxConcurrent, now); err != nil {
		return state, err
	}
	reclaimed, err := s.takeUpSlot(ctx, active, state, maxConcurrent, now)
	if err != nil {
		return state, err
	}
	reclaimed.DependencyPause = nil
	reclaimed.EpicWait = nil
	reclaimed.ReadingGuardWait = nil
	reclaimed.ContinuationWait = nil
	// A run waiting for the forge's checks takes its slot back here too, but
	// keeps the wait on its record, marked as holding the slot: what the forge
	// said is read, and the wait ended, by the run once it holds the slot
	// (activeRun.settleCIWait).
	if reclaimed.CIWait != nil {
		reclaimed.CIWait.SlotTaken = true
	}
	if err := s.Save(reclaimed); err != nil {
		return state, fmt.Errorf("clear the dependency pause: %w", err)
	}
	return reclaimed, nil
}

// ReserveLive is how a run already recorded is made live again: a repair, stall
// or check-stage continuation, an integration resumption, or the reconcile
// sweep putting a queued merge back at its promotion. It saves live — the
// record the caller built with the run in flight again — and, where that record
// holds a developer slot, takes the slot in the same act: under the reservation
// lock, against the same limit and the same count Reserve and ReclaimSlot use,
// refusing with the same CapacityError. Counting free slots first and saving
// later is two acts, and a reservation beside them can take the last slot in
// between; this is why no path that makes a run live saves it any other way.
//
// A refusal writes nothing, so the run stays as it was recorded and holds no
// slot. The caller holds the run's lease, as it does for every write to the
// run.
func (s *Store) ReserveLive(ctx context.Context, live State, maxConcurrent int) error {
	if !live.Status.InFlight() {
		return fmt.Errorf("a run made live must be in flight, got %q", live.Status)
	}
	if maxConcurrent < 1 {
		return errors.New("max concurrent developers must be greater than zero")
	}
	if live.HoldsDeveloperSlot() {
		// As in reserve, the index is brought up to date before the lock.
		if _, err := s.runIndex(); err != nil {
			return fmt.Errorf("read the run index before reserving: %w", err)
		}
	}
	release, err := s.lockReservations(ctx)
	if err != nil {
		return err
	}
	defer release()

	if live.HoldsDeveloperSlot() {
		active, err := s.Incomplete()
		if err != nil {
			return fmt.Errorf("discover incomplete runs while reserving a developer slot for run %s: %w", live.RunID, err)
		}
		now := time.Now()
		if err := s.developerSlotsFull(active, live.RunID, maxConcurrent, now); err != nil {
			return err
		}
		if live, err = s.takeUpSlot(ctx, active, live, maxConcurrent, now); err != nil {
			return err
		}
	}
	return s.save(live, true)
}

// Adopt takes exclusive ownership of the run already in flight for a work item,
// which is how a second process enters a run it did not start. It is the resume
// counterpart of Reserve and refuses the same thing Reserve refuses: two
// processes acting on one item at once. A run whose lease is already held
// belongs to a live holder and is reported as an existing run rather than
// picked up.
func (s *Store) Adopt(ctx context.Context, workItemID string) (State, *Lease, error) {
	return s.AdoptWithin(ctx, workItemID, 0)
}

// AdoptWithin is Adopt told the configured developer capacity, so a run whose
// recorded slot another run now holds is taken up in a free slot within it
// rather than waiting for its own (takeUpSlot). Adopt, which is told none,
// leaves such a run waiting for its own slot.
//
// A run that holds a developer slot by its record is refused with a
// CapacityError where every slot within capacity is held by another run, and
// otherwise takes its slot before the reservation lock is let go: the attempt
// taking it is written to its record there, so no reservation in this process
// or another can take the slot in between. The lease handed back gives the slot
// back if it is let go before the run goes on (adoption.go).
func (s *Store) AdoptWithin(ctx context.Context, workItemID string, capacity int) (State, *Lease, error) {
	if strings.TrimSpace(workItemID) == "" {
		return State{}, nil, errors.New("work item id is required")
	}
	// The index is brought up to date before the lock is taken, so whatever
	// it has to read is read with no reservation waiting on it.
	if _, err := s.runIndex(); err != nil {
		return State{}, nil, fmt.Errorf("read the run index before reserving: %w", err)
	}
	release, err := s.lockReservations(ctx)
	if err != nil {
		return State{}, nil, err
	}
	defer release()

	active, err := s.Incomplete()
	if err != nil {
		return State{}, nil, fmt.Errorf("discover incomplete runs while adopting: %w", err)
	}
	for _, existing := range active {
		if existing.WorkItemID != workItemID {
			continue
		}
		lease, held, err := s.takeLease(ctx, existing.RunID)
		if err != nil {
			return State{}, nil, err
		}
		if !held {
			return State{}, nil, ExistingWorkItemError{State: existing}
		}
		// The state is re-read under the lease, because only now is this
		// process the one entitled to act on what it reads.
		state, err := s.Load(existing.RunID)
		if err != nil {
			return State{}, nil, errors.Join(err, lease.Release())
		}
		if !state.HoldsDeveloperSlot() {
			state, err = s.beginAttempt(lease, state)
			if err != nil {
				return State{}, nil, err
			}
			return state, lease, nil
		}
		// A run taken up again holding a developer slot takes it here, under
		// this lock, as a reservation does: counted against the capacity where
		// the caller knows it, with a slot number again — its own where that is
		// free, and otherwise another free one, unless it keeps its slot's
		// endpoint pair (takeUpSlot) — and with the attempt taking it written to
		// its record before the lock is let go, so every other reservation
		// counts it from now on (adoption.go).
		now := time.Now()
		heldBefore := s.HoldsDeveloperSlotNow(state, now)
		if capacity >= 1 {
			if err := s.developerSlotsFull(active, state.RunID, capacity, now); err != nil {
				return State{}, nil, errors.Join(err, lease.Release())
			}
		}
		if state, err = s.takeUpSlot(ctx, active, state, capacity, now); err != nil {
			return State{}, nil, errors.Join(err, lease.Release())
		}
		state, err = s.beginAttempt(lease, state)
		if err != nil {
			return State{}, nil, err
		}
		if state, err = s.recordAdoption(lease, state, heldBefore); err != nil {
			return State{}, nil, errors.Join(err, lease.Release())
		}
		return state, lease, nil
	}
	return State{}, nil, ErrNoRunInFlight
}

// AdoptRun takes exclusive ownership of one recorded run by identifier. It is
// how reconciliation enters a run that no work item lookup would find: a run
// that already reached a terminal status but still owes cleanup is not in
// flight, yet it must have exactly one owner for as long as anybody acts on it.
// A run whose lease a live holder already owns is reported as held rather than
// picked up.
func (s *Store) AdoptRun(ctx context.Context, runID string) (State, *Lease, error) {
	release, err := s.lockReservations(ctx)
	if err != nil {
		return State{}, nil, err
	}
	defer release()

	lease, held, err := s.takeLease(ctx, runID)
	if err != nil {
		return State{}, nil, err
	}
	if !held {
		return State{}, nil, ErrRunHeld
	}
	// As in Adopt, the state is re-read under the lease, because only now is
	// this process the one entitled to act on what it reads.
	state, err := s.Load(runID)
	if err != nil {
		return State{}, nil, errors.Join(err, lease.Release())
	}
	state, err = s.beginAttempt(lease, state)
	if err != nil {
		return State{}, nil, err
	}
	return state, lease, nil
}

// TryIdleRun takes the lease of a run nothing holds, without waiting and
// without stamping a holder, and reports whether it got it. Every developer
// session, reviewer session and check of a run runs under the run's lease, so a
// lease nobody holds is a run with none of them going; holding it keeps any
// from starting until it is released. It is for the stop of a run's leftover
// processes (internal/maintain, leftovers.go), which must never stop a process
// while a session or check of its run is going, and holds it only for as long
// as that stop takes. A process adopting the run in that time is told the run
// is held, as it is by any live holder.
func (s *Store) TryIdleRun(runID string) (*Lease, bool, error) {
	path, err := s.leasePath(runID)
	if err != nil {
		return nil, false, err
	}
	return TryLeasePath(path, "run")
}

// lockReservations serializes the reservation and adoption critical sections
// against every other Yoyodyne process.
func (s *Store) lockReservations(ctx context.Context) (func(), error) {
	if err := os.MkdirAll(s.root, 0o700); err != nil {
		return nil, fmt.Errorf("create run state directory: %w", err)
	}
	lock, err := os.OpenFile(filepath.Join(s.root, ".reservation.lock"), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open run reservation lock: %w", err)
	}
	if err := lockStateFile(ctx, lock); err != nil {
		lock.Close()
		return nil, fmt.Errorf("lock run reservations: %w", err)
	}
	return func() { _ = releaseStateFile(lock) }, nil
}

// takeLease tries to become the owner of one run, reporting whether it did. The
// lease file outlives the run: it is the name the lock is taken on, and removing
// it while another process holds it would let a third take a lock on a file
// nobody else can see.
func (s *Store) takeLease(ctx context.Context, runID string) (*Lease, bool, error) {
	path, err := s.leasePath(runID)
	if err != nil {
		return nil, false, err
	}
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, false, fmt.Errorf("open run lease: %w", err)
	}
	held, err := acquireLease(ctx, file, s.leaseWait, s.leaseHeld)
	if err != nil {
		file.Close()
		return nil, false, fmt.Errorf("lock run %s: %w", runID, err)
	}
	if !held {
		file.Close()
		return nil, false, nil
	}
	// The caller stamps the holder under the lock, as the worker attempt it is
	// taking the run as (beginAttempt, or reserve for a run's first), so a
	// surface that only reads can say whether a process is behind the run without
	// taking the lease to find out. A lease that cannot be stamped is refused
	// rather than taken: what it would buy is a run every surface reports as
	// having no process while one works on it.
	return &Lease{label: "run", file: file}, true, nil
}

// acquireLease takes the exclusive lock on an open lease file, retrying within
// the grace before it concludes that a live holder owns the run. A lock that is
// still held after the grace belongs to somebody, so the caller is told so
// rather than made to wait for them. waiting, where it is set, is told each time
// an attempt finds the lock held.
func acquireLease(ctx context.Context, file *os.File, grace time.Duration, waiting func()) (bool, error) {
	deadline := time.Now().Add(grace)
	for {
		held, err := tryLockStateFile(file)
		if err != nil || held {
			return held, err
		}
		if waiting != nil {
			waiting()
		}
		if !time.Now().Before(deadline) {
			return false, nil
		}
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(leaseGracePoll):
		}
	}
}

func (s *Store) Create(state State) error {
	// A record copied from another run carries that run's worker, which is
	// nothing this run has had; it is dropped rather than recorded.
	if state.Worker != nil && state.Worker.RunID != state.RunID {
		state.Worker = nil
	}
	// Every free-text field is cut to its bound on the way in rather than the
	// record refused for it; see boundRecordedTexts.
	state, err := state.withRecordedTextsBounded()
	if err != nil {
		return err
	}
	if err := s.validateState(state); err != nil {
		return err
	}
	// A record created already stopped writes its stop, and nothing a caller
	// brings is taken for one (runstop.go).
	state = state.withStopRecorded(stopHistory{})
	// The phase it is created in begins with it.
	began := state.UpdatedAt
	state.PhaseSince = &began
	// Nor is anything a caller brings taken for a decision on a stop.
	state.StopDecisions = nil
	if err := os.MkdirAll(s.root, 0o700); err != nil {
		return fmt.Errorf("create run state directory: %w", err)
	}
	path, err := s.statePath(state.RunID)
	if err != nil {
		return err
	}
	// The index is kept in step in the same act (runindex.go).
	return s.writeIndexed(state, func() error {
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			if errors.Is(err, os.ErrExist) {
				return fmt.Errorf("run %s already exists", state.RunID)
			}
			return fmt.Errorf("create run state: %w", err)
		}
		if err := writeJSONFile(file, "run state", state); err != nil {
			return cleanupFailedCreate(file, path, err)
		}
		if err := file.Close(); err != nil {
			return cleanupFailedCreate(nil, path, fmt.Errorf("close run state: %w", err))
		}
		if err := syncDirectory(s.root); err != nil {
			return cleanupFailedCreate(nil, path, err)
		}
		return nil
	})
}

// Save replaces a run's whole record. Under the run's write lock it compares
// the routing the caller holds with the routing stored, and refuses the write
// if they differ: routing changes only through UpdateRouting, so a difference
// is either a copy read before a routing change or an attempt to change
// routing here, and writing either would lose or forge it. It refuses, with
// StaleRunError, a copy read at a revision other than the stored one: a narrow
// update (Store.Update) changed the record since, and writing the copy would
// lose that change (runupdate.go). Every other field is the caller's.
func (s *Store) Save(state State) error {
	return s.save(state, false)
}

// ErrMadeLiveWithoutASlot is a plain Save refused because it would make a run
// that is not in flight live again holding a developer slot. That is taking a
// slot, and a slot is only taken where it is counted, under the reservation
// lock: Store.ReserveLive is the way in.
var ErrMadeLiveWithoutASlot = errors.New("a run that is not in flight is made live only through Store.ReserveLive, which takes its developer slot")

// save is Save, with reserved set only by ReserveLive, which has already
// counted the slot the write takes under the reservation lock.
func (s *Store) save(state State, reserved bool) error {
	// The caller's worker is never what is written (see below), so it is not
	// what is validated either.
	state.Worker = nil
	state, err := state.withRecordedTextsBounded()
	if err != nil {
		return err
	}
	if err := s.validateState(state); err != nil {
		return err
	}
	unlock, err := s.lockRunWrites(context.Background(), state.RunID)
	if err != nil {
		return err
	}
	defer unlock()
	head, err := s.checkRoutingWrite(state)
	if err != nil {
		return err
	}
	if err := s.checkRevision(state, head.revision); err != nil {
		return err
	}
	if !reserved && !head.status.InFlight() && state.HoldsDeveloperSlot() {
		return RefusedStateError{Problem: fmt.Errorf("%w: run %s is recorded %s and this save would make it %s", ErrMadeLiveWithoutASlot, state.RunID, head.status, state.Status)}
	}
	// The worker is the store's to write (worker.go), whatever the caller's
	// copy says.
	state.Worker = s.workerToWrite(state.RunID, head.worker)
	// The stops are the store's to write too (runstop.go): the stored ones are
	// kept, and a record that stops the run afresh adds one.
	state = state.withStopRecorded(head.stops)
	// When the phase began is the store's to write as well.
	state = state.withPhaseSince(head.phase, head.phaseSince)
	// So are the decisions on its stops, which only a narrow update adds to.
	state.StopDecisions = slices.Clone(head.stopDecisions)
	if err := s.writeState(state); err != nil {
		return err
	}
	s.adoptionWentOn(state.RunID)
	return nil
}

// withPhaseSince is the record about to be written, with the time its phase
// began: the stored time while the phase stays as stored, absent where none is
// stored, and the time of this write where the phase changes.
func (s State) withPhaseSince(phase Phase, since *time.Time) State {
	if s.Phase != phase {
		at := s.UpdatedAt
		since = &at
	}
	s.PhaseSince = since
	return s
}

// writeState durably replaces a run record that exists. Its callers hold the
// run's write lock and have already validated the record.
func (s *Store) writeState(state State) error {
	if err := os.MkdirAll(s.root, 0o700); err != nil {
		return fmt.Errorf("create run state directory: %w", err)
	}
	path, err := s.statePath(state.RunID)
	if err != nil {
		return err
	}
	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf("load existing run state before save: %w", err)
	}
	// The index is kept in step in the same act (runindex.go).
	return s.writeIndexed(state, func() error {
		temporary, err := os.CreateTemp(s.root, ".state-*.tmp")
		if err != nil {
			return fmt.Errorf("create temporary run state: %w", err)
		}
		temporaryPath := temporary.Name()
		defer os.Remove(temporaryPath)
		if err := temporary.Chmod(0o600); err != nil {
			temporary.Close()
			return fmt.Errorf("secure temporary run state: %w", err)
		}
		if err := writeJSONFile(temporary, "run state", state); err != nil {
			temporary.Close()
			return err
		}
		if err := temporary.Close(); err != nil {
			return fmt.Errorf("close temporary run state: %w", err)
		}
		if err := os.Rename(temporaryPath, path); err != nil {
			return fmt.Errorf("replace run state: %w", err)
		}
		return syncDirectory(s.root)
	})
}

// Load reads one run record for a caller that is about to act on it, which is
// the strict door: a field this build does not know refuses the record rather
// than being stepped over, because the caller is going to save the record back
// and a field stepped over here is a field lost there. See tolerantread.go for
// the other door and why the listings go through it.
func (s *Store) Load(runID string) (State, error) {
	return s.load(runID, false)
}

// Read reads one run record for a reader that will not write it back — a
// listing, or a surface that fetches one run by id to say something about it —
// which is the tolerant door: a field this build does not know is stepped over
// and named rather than refusing the whole record, and a value of one of the
// record's closed sets this build does not know (a stop class, a landing
// outcome) is kept as written and listed in State.UnknownValues, so a surface
// shows it as unknown rather than losing the run. Nothing decided from it is
// written back — every caller that acts re-reads through Load, under the run's
// lease — so the field this steps over is one nothing here could have saved
// anyway.
func (s *Store) Read(runID string) (State, error) {
	if s.memo != nil {
		return s.memo.read(s, runID)
	}
	return s.load(runID, true)
}

func (s *Store) load(runID string, tolerateUnknownFields bool) (State, error) {
	path, err := s.statePath(runID)
	if err != nil {
		return State{}, err
	}
	file, err := os.Open(path)
	if err != nil {
		return State{}, fmt.Errorf("open run state: %w", err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return State{}, fmt.Errorf("stat run state: %w", err)
	}
	if info.Size() > maxEncodedStateBytes {
		return State{}, fmt.Errorf("run state %s is %d bytes, limit is %d", runID, info.Size(), maxEncodedStateBytes)
	}
	encoded, err := io.ReadAll(io.LimitReader(file, maxEncodedStateBytes))
	if err != nil {
		return State{}, fmt.Errorf("read run state %s: %w", runID, err)
	}
	var state State
	if tolerateUnknownFields {
		unknown, err := decodeTolerating(encoded, &state)
		if err != nil {
			return State{}, fmt.Errorf("decode run state %s: %w", runID, err)
		}
		noteUnknownFields("run record", unknown)
	} else if err := decodeStrictly(encoded, &state); err != nil {
		return State{}, fmt.Errorf("decode run state %s: %w", runID, err)
	} else if state.Routing != nil && state.Routing.Version > RoutingVersion {
		// A caller of the strict door is about to act on the run, and cannot act
		// on routing it does not understand.
		return State{}, fmt.Errorf("%w: run %s has routing version %d and this build reads %d", ErrUnsupportedRouting, runID, state.Routing.Version, RoutingVersion)
	}
	if state.RunID != runID {
		return State{}, fmt.Errorf("run state file %s belongs to run %s", runID, state.RunID)
	}
	// A record written before one of the schema's text bounds existed can hold a
	// field longer than Validate now accepts. It is cut here rather than refused
	// below, because a bound the harness added is not a reason for a run somebody
	// recorded to stop being readable — and the loader is walked by every scan, so
	// refusing one old file is a whole history nobody can list.
	state.boundRecordedTexts()
	if err := s.validateState(state); err != nil {
		// A reading for showing keeps a record whose only problems are values this
		// build does not know, and marks them unknown: such a value is most often
		// one a newer build writes, and refusing it is what blanked the dashboard's
		// running, waiting and blocked panels. Nothing read here is written back
		// (Read's comment), and a caller about to act on the run reads it through
		// Load, which still refuses it below.
		//
		// The run's status is the exception. The listings choose runs by it — which
		// are in flight, which hold a developer slot — so a status this build does
		// not know would drop a live run out of them unseen; it stays a refusal,
		// which the index already treats as a run that may still be going.
		if tolerateUnknownFields {
			if unknown, only := onlyUnknownValues(err); only && !namesStatus(unknown) {
				state.UnknownValues = unknown
				noteUnknownValues("run record", unknown)
				return state, nil
			}
		}
		// Named with the record, the field and value that refused it, and the
		// builds that bear on whose value it is (refusedrecord.go); the refusal
		// itself is unchanged and still unwraps to RefusedStateError.
		builds := ReadingBuilds()
		builds.Writer = state.Build
		return State{}, RefusedRecordError{Record: path, Problem: err, Builds: builds}
	}
	return state, nil
}

// namesStatus reports whether a run's own status is among the values a reading
// found this build does not know.
func namesStatus(unknown []UnknownValueError) bool {
	for _, value := range unknown {
		if value.Field == "status" {
			return true
		}
	}
	return false
}

// Incomplete lists every run still in flight, in the one sense Status.InFlight
// gives that word. It is what the status surface counts as running and what the
// scheduler reads for the slots and epics already taken, so the predicate is the
// status's own rather than this listing's.
//
// The index chooses the records (runindex.go), so only the runs it names as in
// flight are read, never every record kept.
func (s *Store) Incomplete() ([]State, error) {
	if s.readingPast() {
		states, unreadable, err := s.IncompleteReadable()
		s.notePast(unreadable)
		return states, err
	}
	return s.remembered(&s.readingOf().incomplete, func() ([]State, error) {
		return s.indexed("incomplete", func(entry runIndexEntry) bool { return entry.InFlight }, mayBeGoing, func(state State) bool { return state.Status.InFlight() })
	}, func(state State) bool { return state.Status.InFlight() })
}

// IncompleteReadable lists the runs in flight as Incomplete does, except that a
// record which will not read is skipped rather than refusing the whole listing,
// and is named in the second list: every record the run index holds as
// unreadable, whatever its status, so nothing is hidden. It is for a surface
// that shows the runs in flight — the dashboard's standing, `yoyo status` —
// where one record nobody can read is a reason to say so beside every other
// run, not a reason to show none of them.
//
// Nothing that acts on runs reads this listing. A skipped record may be a run
// still going, so a caller that counts slots, chooses work, or settles runs
// reads Incomplete, which refuses where it cannot say an unreadable run ended
// rather than treat its absence as the run having finished.
func (s *Store) IncompleteReadable() ([]State, []Unreadable, error) {
	if recorded, ok := s.readingOf().recorded.held(); ok {
		// Every record was read whole for this reading, so none is unreadable.
		return filterStates(recorded, func(state State) bool { return state.Status.InFlight() }), nil, nil
	}
	return s.readingOf().incompleteReadable.once(func() ([]State, []Unreadable, error) {
		return s.indexedReadable("incomplete", func(entry runIndexEntry) bool { return entry.InFlight }, func(state State) bool { return state.Status.InFlight() })
	})
}

// Outstanding lists every recorded run that still owes a step. That is a
// superset of the incomplete runs: a run can be durably terminal and still owe
// the cleanup its integration scheduled, which is exactly what an interrupted
// process leaves behind between integrating and cleaning up.
func (s *Store) Outstanding() ([]State, error) {
	return s.remembered(&s.readingOf().outstanding, func() ([]State, error) {
		if s.readingPast() {
			states, unreadable, err := s.indexedReadable("outstanding", func(entry runIndexEntry) bool { return entry.Outstanding }, func(state State) bool { return state.Outstanding() })
			s.notePast(unreadable)
			return states, err
		}
		return s.indexed("outstanding", func(entry runIndexEntry) bool { return entry.Outstanding }, mayBeGoing, func(state State) bool { return state.Outstanding() })
	}, func(state State) bool { return state.Outstanding() })
}

// KeptCheckouts lists the finished runs whose checkout the harness left
// standing on purpose (State.KeptCheckout). They owe nothing, so no sweep
// reads them; this is how a surface that names them finds them without
// decoding every record.
func (s *Store) KeptCheckouts() ([]State, error) {
	return s.indexed("kept-checkout", func(entry runIndexEntry) bool { return entry.KeptCheckout }, mayBeGoing, func(state State) bool { return state.KeptCheckout != "" })
}

// LeftRunning lists the runs, ended or not, that the harness last found a
// process still running for (State.LeftProcesses), from the index.
func (s *Store) LeftRunning() ([]State, error) {
	return s.indexed("left-processes", func(entry runIndexEntry) bool { return entry.LeftProcesses }, mayBeGoing, func(state State) bool { return len(state.LeftProcesses) > 0 })
}

// Recorded lists every run the harness holds for this product, whatever became
// of them. It is for a reader that has to notice change rather than act on it —
// the reporting sink is the first — and it decides nothing about what it reads:
// a run a live process owns is listed exactly as a finished one is.
//
// It decodes every record, so it is not for a routine question the index
// answers: Incomplete, Outstanding, and Runs are.
func (s *Store) Recorded() ([]State, error) {
	reading := s.readingOf()
	return reading.recorded.once(func() ([]State, error) {
		if s.readingPast() {
			states, unreadable, err := s.scanning("recorded", func(State) bool { return true }, true)
			s.notePast(unreadable)
			return states, err
		}
		return s.scan("recorded", func(State) bool { return true })
	})
}

// Runs lists every run recorded for one work item, most recently started first,
// whatever became of each. It is how somebody asks what the harness has done to
// a piece of work without holding, adopting, or otherwise deciding anything
// about any of it: reading a record is not acting on it, so a run a live process
// owns is as readable here as one that finished months ago.
//
// The order is the point rather than a convenience. What is true of a work
// item's change now is decided by the most recent run that says anything about
// it, and that is not always the most recent run — a re-run that produced
// nothing says nothing, and what stands is what the run before it left. A caller
// walking the item's history has to walk it in one agreed direction, and runs
// are identified by a random string, so a caller sorting them itself would be a
// second definition of "most recent" that could come to disagree with this one.
// Runs started at the same instant are ordered by identifier, so two readings of
// one directory never come back in different orders.
func (s *Store) Runs(workItemID string) ([]State, error) {
	id := strings.TrimSpace(workItemID)
	if id == "" {
		return nil, errors.New("a work item is required to find its runs")
	}
	states, err := s.itemRuns(id)
	if err != nil {
		return nil, err
	}
	NewestFirst(states)
	return states, nil
}

// NewestFirst puts runs in the order Runs lists them in, in place: most recently
// started first, and by identifier where two started at the same instant. It is
// exported so that a reader holding every recorded run walks one item's history
// in the one agreed direction rather than a second definition of "most recent".
func NewestFirst(states []State) {
	sort.SliceStable(states, func(i, j int) bool { return startedBefore(&states[j], &states[i]) })
}

// NewestFirstOrder is the order NewestFirst would put states in, as their
// positions, leaving states as they are. It is for a reader walking every
// recorded run in that order, for whom moving every record to sort them costs
// more than the walk.
func NewestFirstOrder(states []State) []int {
	order := make([]int, len(states))
	for index := range order {
		order[index] = index
	}
	sort.SliceStable(order, func(i, j int) bool { return startedBefore(&states[order[j]], &states[order[i]]) })
	return order
}

// startedBefore is the one definition of which of two runs is older: the one
// started first, and by identifier where both started at the same instant.
func startedBefore(older, newer *State) bool {
	if older.StartedAt.Equal(newer.StartedAt) {
		return newer.RunID < older.RunID
	}
	return older.StartedAt.Before(newer.StartedAt)
}

// Unlanded is the run holding one item's change that never reached the
// integration target, from that item's runs listed newest first, and whether
// there is one at all. It is the substrate a child carved out of the item is
// written against.
//
// It walks the runs rather than reading the newest, because the newest run is
// not always the run that says where the change is. A recorded integration is
// the promotion itself and ends the walk: the change is on the target branch,
// and nothing an earlier run did is missing any more. A run still going has not
// failed to land anything yet, so the walk carries on past it. A terminal run
// with no recorded change and no commit produced nothing, so it says nothing
// about where the work is, and the walk carries on past that too. What is left
// is a terminal run that made a change and did not promote it, which is the
// answer. An item whose every run falls through has nothing off the target
// branch.
func Unlanded(newestFirst []State) (State, bool) {
	for _, state := range newestFirst {
		if state.Integration != nil {
			return State{}, false
		}
		if !state.Status.Terminal() || (state.Changes == nil && state.HarnessCommit == "") {
			continue
		}
		return state, true
	}
	return State{}, false
}

// Latest reports the most recently started run recorded for one work item,
// whatever became of it. It is the first of the runs above, and is stated as its
// own question because most callers have exactly that question: what did the
// harness last do to this work.
func (s *Store) Latest(workItemID string) (State, error) {
	states, err := s.Runs(workItemID)
	if err != nil {
		return State{}, err
	}
	if len(states) == 0 {
		return State{}, fmt.Errorf("%w: %s", ErrNoRecordedRun, strings.TrimSpace(workItemID))
	}
	return states[0], nil
}

// ReviewRounds counts the review rounds one work item has accumulated across
// every run ever made for it. It is read from the records rather than carried
// on the item because that is what makes it a total: a run is one attempt at
// the item, and what triage measures against its configured cap is how many
// times the work has been round with a reviewer whichever run did the going.
//
// Reading records decides nothing about them, so a run a live process owns is
// counted here exactly as a finished one is — a cap read while the current run
// is still arguing with its reviewer should include that argument.
func (s *Store) ReviewRounds(workItemID string) (int, error) {
	id := strings.TrimSpace(workItemID)
	if id == "" {
		return 0, errors.New("a work item is required to count its review rounds")
	}
	states, err := s.itemRuns(id)
	if err != nil {
		return 0, err
	}
	rounds := 0
	for _, state := range states {
		rounds += state.ReviewRounds
	}
	return rounds, nil
}

// ErrNoRecordedRun reports a work item the harness has never run, which is a
// plain answer rather than a failure to look.
var ErrNoRecordedRun = errors.New("no run of this work item is recorded")

// Unreadable is one record a listing read past because it would not decode: the
// record it is, named as its file is, where that file is, and what refused it.
// Path is empty only where the record's name could not be made into one.
type Unreadable struct {
	Record string
	Path   string
	Err    error
}

// Says is the record, its file, and what refused it, in one sentence.
func (u Unreadable) Says() string {
	where := ""
	if u.Path != "" {
		where = " (" + u.Path + ")"
	}
	reason := "no reason was recorded"
	if u.Err != nil {
		reason = u.Err.Error()
	}
	return fmt.Sprintf("the run record %s%s could not be read, so it is left out of every listing until it reads: %s", u.Record, where, reason)
}

// unreadableAt names one record that would not read, with its file.
func (s *Store) unreadableAt(runID string, err error) Unreadable {
	path, _ := s.statePath(runID)
	return Unreadable{Record: runID, Path: path, Err: err}
}

// RecordedReadable lists every run Recorded does, except that a record which
// will not decode is read past and returned beside the listing rather than
// refusing all of it. It is for a reader that reports on every run independently
// — the reporting sink — where one run nobody can read is a reason to say
// nothing about that run, not about every other run as well: the sink once held
// every stream's cursor still for as long as five records a newer build wrote
// stood in the directory. A caller that decides anything across the whole set
// wants Recorded, whose refusal says the set is incomplete.
func (s *Store) RecordedReadable() ([]State, []Unreadable, error) {
	return s.scanning("recorded", func(State) bool { return true }, true)
}

// itemRuns is every run recorded for one work item, in run order, read from the
// records the index names for it.
func (s *Store) itemRuns(id string) ([]State, error) {
	keep := func(state State) bool { return state.WorkItemID == id }
	if runs, ok := s.readingOf().recorded.ofItem(id); ok {
		return runs, nil
	}
	if s.readingPast() {
		states, unreadable, err := s.indexedReadable("recorded", func(entry runIndexEntry) bool { return entry.WorkItemID == id }, keep)
		s.notePast(unreadable)
		return states, err
	}
	return s.indexed("recorded", func(entry runIndexEntry) bool { return entry.WorkItemID == id }, func(left unreadableRun) bool { return left.mayBelongTo(id) }, keep)
}

// mayBeGoing is an unreadable record a listing of runs in flight, or of runs
// owing a step, cannot step over: one whose status does not say it ended.
func mayBeGoing(left unreadableRun) bool { return !left.ended() }

func (s *Store) scan(label string, keep func(State) bool) ([]State, error) {
	states, _, err := s.scanning(label, keep, false)
	return states, err
}

// recordReadsAtOnce is how many run records a scan reads at once.
const recordReadsAtOnce = 8

func (s *Store) scanning(label string, keep func(State) bool, readPast bool) ([]State, []Unreadable, error) {
	entries, err := os.ReadDir(s.root)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("read run state directory: %w", err)
	}
	listed := make(map[string]bool, len(entries))
	var runIDs []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		runID := strings.TrimSuffix(entry.Name(), ".json")
		// Records that belong to a run rather than being one live beside it in
		// this directory — the operator's release of a usage-limit wait is one —
		// and only a file named for a run holds a run.
		if !runIDPattern.MatchString(runID) {
			continue
		}
		listed[runID] = true
		runIDs = append(runIDs, runID)
	}
	// Every record is read, a few at once, because a product keeps many
	// thousand of them and reading them one after another was the longest
	// single part of a status reading. What is kept, read past, or refused is
	// decided afterwards in the folder's order, as reading them in turn would.
	type read struct {
		state State
		err   error
	}
	reads := make([]read, len(runIDs))
	next := make(chan int)
	var reading sync.WaitGroup
	for range min(recordReadsAtOnce, len(runIDs)) {
		reading.Add(1)
		go func() {
			defer reading.Done()
			for index := range next {
				reads[index].state, reads[index].err = s.Read(runIDs[index])
			}
		}()
	}
	for index := range runIDs {
		next <- index
	}
	close(next)
	reading.Wait()
	states := make([]State, 0)
	var unreadable []Unreadable
	for index, runID := range runIDs {
		state, err := reads[index].state, reads[index].err
		if err != nil && readPast {
			unreadable = append(unreadable, s.unreadableAt(runID, err))
			continue
		}
		if err != nil {
			return nil, nil, fmt.Errorf("discover %s runs: %w", label, err)
		}
		if keep(state) {
			states = append(states, state)
		}
	}
	// A record whose file has gone is not kept for a reading that will never
	// ask for it again.
	s.memo.keepOnly(listed)
	sort.Slice(states, func(i, j int) bool {
		return states[i].RunID < states[j].RunID
	})
	return states, unreadable, nil
}

func (s *Store) AppendEvent(event execution.Event) error {
	if err := event.Validate(); err != nil {
		return err
	}
	if _, err := s.Load(event.RunID); err != nil {
		return fmt.Errorf("load run before appending event: %w", err)
	}
	encoded, err := encodeEvent(event)
	if err != nil {
		return err
	}
	if len(encoded) > maxEncodedEventBytes {
		return StopError{Class: StopEventBound, Cause: fmt.Errorf("encoded event is %d bytes, limit is %d", len(encoded), maxEncodedEventBytes)}
	}
	path, err := s.eventPath(event.RunID)
	if err != nil {
		return err
	}
	_, statErr := os.Stat(path)
	created := errors.Is(statErr, os.ErrNotExist)
	if statErr != nil && !created {
		return fmt.Errorf("inspect event log: %w", statErr)
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return fmt.Errorf("open event log: %w", err)
	}
	written, err := file.Write(encoded)
	if err != nil {
		file.Close()
		return fmt.Errorf("append event: %w", err)
	}
	if written != len(encoded) {
		file.Close()
		return fmt.Errorf("append event: %w", io.ErrShortWrite)
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return fmt.Errorf("sync event log: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close event log: %w", err)
	}
	if created {
		return syncDirectory(s.root)
	}
	return nil
}

func (s *Store) LoadEvents(runID string) ([]execution.Event, error) {
	path, err := s.eventPath(runID)
	if err != nil {
		return nil, err
	}
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open event log: %w", err)
	}
	defer file.Close()

	var events []execution.Event
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), maxEncodedEventBytes)
	for scanner.Scan() {
		event, err := execution.DecodeEvent(scanner.Bytes())
		if err != nil {
			return nil, fmt.Errorf("decode event log for %s: %w", runID, err)
		}
		if event.RunID != runID {
			return nil, fmt.Errorf("decode event log for %s: event belongs to run %s", runID, event.RunID)
		}
		events = append(events, event)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read event log: %w", err)
	}
	return events, nil
}

func encodeEvent(event execution.Event) ([]byte, error) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(event); err != nil {
		return nil, fmt.Errorf("encode event: %w", err)
	}
	return buffer.Bytes(), nil
}

// RefusedStateError is a run state this store will not take: one the durable
// schema rejects, or one belonging to another product.
//
// It is distinguished from every other reason a save can fail because it is the
// only one that will still be true next time. A store that was unavailable is
// retried by whoever resumes the run, and what is on disk meanwhile is an
// interrupted run, which is what it is. A state the schema refuses is refused for
// as long as the process holds it: no later write closes the gap, so the record
// stays behind what the process believes and every reader after that process
// exits believes the record. A caller that gets this back has to end its run over
// what is actually stored rather than leave it looking resumable.
//
// It carries the same words the refusal itself does, because the field it names
// is the whole of what a caller has to act on.
type RefusedStateError struct {
	Problem error
}

func (e RefusedStateError) Error() string { return e.Problem.Error() }

func (e RefusedStateError) Unwrap() error { return e.Problem }

func (s *Store) validateState(state State) error {
	// A record read for showing that held values this build does not know is
	// never written back, whatever has been done to the copy since.
	if len(state.UnknownValues) > 0 {
		return RefusedStateError{Problem: fmt.Errorf("run %s was read holding a value this build does not know and is never written back from that reading: %w", state.RunID, state.UnknownValues[0])}
	}
	if state.ProductID != s.productID {
		return RefusedStateError{Problem: fmt.Errorf("run product %q does not match store product %q", state.ProductID, s.productID)}
	}
	if err := state.Validate(); err != nil {
		return RefusedStateError{Problem: err}
	}
	return nil
}

func (s *Store) statePath(runID string) (string, error) {
	if !runIDPattern.MatchString(runID) {
		return "", errors.New("run id is invalid")
	}
	return filepath.Join(s.root, runID+".json"), nil
}

func (s *Store) eventPath(runID string) (string, error) {
	if !runIDPattern.MatchString(runID) {
		return "", errors.New("run id is invalid")
	}
	return filepath.Join(s.root, runID+".events.jsonl"), nil
}

func (s *Store) leasePath(runID string) (string, error) {
	if !runIDPattern.MatchString(runID) {
		return "", errors.New("run id is invalid")
	}
	return filepath.Join(s.root, runID+".lease"), nil
}

// releasePath names where an operator's release of one run's usage-limit wait
// is recorded. It sits beside the run's own state rather than inside it because
// the waiting process holds that state's lease and the operator does not.
func (s *Store) releasePath(runID string) (string, error) {
	if !runIDPattern.MatchString(runID) {
		return "", errors.New("run id is invalid")
	}
	return filepath.Join(s.root, runID+".release.json"), nil
}

// writeJSONFile durably writes one record. The label names what is being
// written, because runs and conversations share this path and an operator
// reading a failure has to know which record could not be stored.
func writeJSONFile(file *os.File, label string, value any) error {
	encoded, err := encodeRecord(label, value)
	if err != nil {
		return err
	}
	if len(encoded) > maxEncodedStateBytes {
		return StopError{Class: StopStateBound, Cause: fmt.Errorf("encoded %s is %d bytes, limit is %d", label, len(encoded), maxEncodedStateBytes)}
	}
	written, err := file.Write(encoded)
	if err != nil {
		return fmt.Errorf("write %s: %w", label, err)
	}
	if written != len(encoded) {
		return fmt.Errorf("write %s: %w", label, io.ErrShortWrite)
	}
	if err := file.Sync(); err != nil {
		return fmt.Errorf("sync %s: %w", label, err)
	}
	return nil
}

// encodeRecord is the bytes one record is stored as. It is apart from the write
// so that a caller can ask what a record would take before it produces one, and
// so that the answer is the same bytes the write would put on the disk rather
// than an estimate of them.
func encodeRecord(label string, value any) ([]byte, error) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(value); err != nil {
		return nil, fmt.Errorf("encode %s: %w", label, err)
	}
	return buffer.Bytes(), nil
}

// createJSONFile durably writes one record that must not exist yet, and
// replaceJSONFile durably replaces one that does. They are the two doors every
// record in this package that is not a log goes through, written here rather
// than once per record so that what "durable" means — written whole, put on the
// disk, and named by a rename that a reader either sees or does not — is one
// answer this package gives rather than each writer's own.
//
// Both take the directory as well as the path, because both create it and both
// sync it: a record whose name is in a directory the operating system has agreed
// to write later is a record a crash loses along with the name.
func createJSONFile(directory, path, label string, value any) error {
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return fmt.Errorf("create the directory for %s: %w", label, err)
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("create %s: %s already exists", label, filepath.Base(path))
		}
		return fmt.Errorf("create %s: %w", label, err)
	}
	if err := writeJSONFile(file, label, value); err != nil {
		return cleanupFailedCreate(file, path, err)
	}
	if err := file.Close(); err != nil {
		return cleanupFailedCreate(nil, path, fmt.Errorf("close %s: %w", label, err))
	}
	if err := syncDirectory(directory); err != nil {
		return cleanupFailedCreate(nil, path, err)
	}
	return nil
}

func replaceJSONFile(directory, path, label string, value any) error {
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return fmt.Errorf("create the directory for %s: %w", label, err)
	}
	temporary, err := os.CreateTemp(directory, ".record-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary %s: %w", label, err)
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(0o600); err != nil {
		return errors.Join(fmt.Errorf("secure temporary %s: %w", label, err), temporary.Close())
	}
	if err := writeJSONFile(temporary, label, value); err != nil {
		return errors.Join(err, temporary.Close())
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("close temporary %s: %w", label, err)
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		return fmt.Errorf("replace %s: %w", label, err)
	}
	return syncDirectory(directory)
}

func cleanupFailedCreate(file *os.File, path string, cause error) error {
	var cleanupErrors []error
	if file != nil {
		if err := file.Close(); err != nil {
			cleanupErrors = append(cleanupErrors, fmt.Errorf("close failed run state: %w", err))
		}
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		cleanupErrors = append(cleanupErrors, fmt.Errorf("remove failed run state: %w", err))
	}
	if len(cleanupErrors) == 0 {
		return cause
	}
	return errors.Join(cause, errors.Join(cleanupErrors...))
}

func ensureJSONEOF(decoder *json.Decoder) error {
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("multiple JSON values are not supported")
		}
		return err
	}
	return nil
}

func syncDirectory(path string) error {
	directory, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open state directory for sync: %w", err)
	}
	defer directory.Close()
	if err := directory.Sync(); err != nil {
		return fmt.Errorf("sync state directory: %w", err)
	}
	return nil
}
