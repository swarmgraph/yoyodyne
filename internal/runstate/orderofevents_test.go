package runstate_test

// The order-of-events suite: migration item 14 of
// docs/designs/one-owner-for-each-guarantee.md, as the decision
// docs/decisions/guarantees-checked-where-the-act-happens.md names it.
//
// Each test plays one run through a fixed order of acts by two processes,
// played here as two stores opened over one state folder, and then plays the
// same acts again from two fresh stores over that folder, as processes started
// after a restart would. It reaches the run store only through its exported
// ways in, which is why this file is in the external test package. Every act a
// real caller would take outside the harness once the owner said yes — starting
// a developer, admitting a change to the merge queue, removing a worktree — is
// counted rather than taken, and taken only on the owner's yes. Each test shows
// two things: the owning component refuses an act whose evidence changed
// between the caller's reading and the act, and no outside act is counted
// twice, before the restart or after it.
//
// The reproductions the December 15 fixes add belong in this suite, beside the
// five orders below, in a file of their own in this package or, where the
// component they test cannot be imported from here, in an external test file
// of that component's package that uses orderWorld's pattern: two stores over
// one folder, counted outside acts, and the same acts again after a restart.
// Kept beside their component so far: internal/chat/orderofevents_test.go, a
// fallback started after the operator's pause; and
// internal/orchestrator/orderofevents_zerobudget_unix_test.go, a developer
// slot that pins an account budgeted at zero after an eligible one was chosen,
// written inside that package because the routed run fixtures it drives are
// not exported; and
// internal/orchestrator/publicationtests/forgefeedbackorder_test.go, a change
// request on a pull request found after a newer comment, and one left while a
// repair round worked or while the pull request was brought up to date; and the
// operator's pause coming on as a paid call is about to start, in three files
// named orderofevents_pause_test.go: internal/orchestrator's for a run's
// developer and reviewer, internal/doccheck's for a round of document checks and
// the daily documents pass, and internal/cli's for the check of a whole epic and
// the other callers outside a run, each against a real process. In this package,
// orderofevents_accounts_test.go is one run's cost charged to each of the two
// accounts it ran on, and orderofevents_unreadableaccounts_test.go is account
// choice read past a run record nobody can read.

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

var orderAt = time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)

// orderWorld is one state folder, the two processes acting on it, and the
// outside acts they have taken.
type orderWorld struct {
	t      *testing.T
	root   string
	first  *runstate.Store
	second *runstate.Store
	leases []*runstate.Lease
	acts   map[string]int
}

func newOrderWorld(t *testing.T) *orderWorld {
	t.Helper()
	w := &orderWorld{t: t, root: t.TempDir(), acts: map[string]int{}}
	w.open()
	t.Cleanup(w.letGo)
	return w
}

func (w *orderWorld) open() {
	w.t.Helper()
	var err error
	if w.first, err = runstate.NewStore(w.root, "yoyodyne"); err != nil {
		w.t.Fatalf("NewStore() first error = %v", err)
	}
	if w.second, err = runstate.NewStore(w.root, "yoyodyne"); err != nil {
		w.t.Fatalf("NewStore() second error = %v", err)
	}
}

// hold keeps a lease until the process that took it ends.
func (w *orderWorld) hold(lease *runstate.Lease) {
	if lease != nil {
		w.leases = append(w.leases, lease)
	}
}

func (w *orderWorld) letGo() {
	for _, lease := range w.leases {
		_ = lease.Release()
	}
	w.leases = nil
}

// restart ends both processes, which lets go of every lease they held as the
// operating system does for a process that exits, and opens two new ones over
// the same folder.
func (w *orderWorld) restart() {
	w.t.Helper()
	w.letGo()
	w.open()
}

// act takes an outside act the owner said yes to.
func (w *orderWorld) act(name string) { w.acts[name]++ }

// wantActs fails unless each named outside act was taken exactly as often as
// want says, and no other was taken.
func (w *orderWorld) wantActs(when string, want map[string]int) {
	w.t.Helper()
	for name, count := range want {
		if w.acts[name] != count {
			w.t.Errorf("%s: outside act %q taken %d time(s), want %d", when, name, w.acts[name], count)
		}
	}
	for name, count := range w.acts {
		if _, named := want[name]; !named {
			w.t.Errorf("%s: outside act %q taken %d time(s), want none", when, name, count)
		}
	}
}

// update makes one narrow update and takes the outside act only where the
// owner wrote it: a refusal and an update that changed nothing take none.
func (w *orderWorld) update(store *runstate.Store, runID string, update runstate.RunUpdate, act string) error {
	w.t.Helper()
	before := w.read(runID).Revision
	written, err := store.Update(context.Background(), runID, update)
	if err == nil && written.Revision != before {
		w.act(act)
	}
	return err
}

func (w *orderWorld) read(runID string) runstate.State {
	w.t.Helper()
	state, err := w.first.Read(runID)
	if err != nil {
		w.t.Fatalf("Read(%s) error = %v", runID, err)
	}
	return state
}

func orderRun(t *testing.T, workItemID string, status runstate.Status) runstate.State {
	t.Helper()
	runID, err := runstate.NewRunID()
	if err != nil {
		t.Fatalf("NewRunID() error = %v", err)
	}
	state := runstate.State{
		SchemaVersion: runstate.StateSchemaVersion,
		RunID:         runID,
		ProductID:     domain.ProductID("yoyodyne"),
		RepositoryID:  "yoyodyne",
		WorkItemID:    workItemID,
		Backend:       domain.BackendClaudeCode,
		Status:        status,
		StartedAt:     orderAt,
		UpdatedAt:     orderAt,
	}
	if status.Terminal() {
		completed := orderAt
		state.CompletedAt = &completed
	}
	return state
}

// reservedAndRunning is a run the first process reserved and holds, in
// flight at its integration with its change approved.
func (w *orderWorld) reservedAndRunning(workItemID string) runstate.State {
	w.t.Helper()
	state := orderRun(w.t, workItemID, runstate.StatusPending)
	lease, err := w.first.Reserve(context.Background(), state, 2)
	if err != nil {
		w.t.Fatalf("Reserve() error = %v", err)
	}
	w.hold(lease)
	state = w.read(state.RunID)
	state.Status = runstate.StatusRunning
	state.Phase = runstate.PhaseIntegrating
	state.Branch = "yoyodyne/" + workItemID + "/run"
	state.WorktreePath = "/state/worktrees/" + workItemID
	state.BaseCommit = strings.Repeat("a", 40)
	state.TargetBranch = "main"
	state.ReviewDecision = runstate.ReviewApprove
	state.ProviderSessionID = "developer-session"
	state.ReviewSessionID = "reviewer-session"
	state.ProviderModel = "developer-model"
	state.ReviewModel = "reviewer-model"
	if err := w.first.Save(state); err != nil {
		w.t.Fatalf("Save() running error = %v", err)
	}
	return w.read(state.RunID)
}

func admission(entry string) runstate.MergeQueueAdmissionRecord {
	return runstate.MergeQueueAdmissionRecord{
		EntryID:      "mqe-" + strings.Repeat(entry, 32),
		Order:        1,
		Repository:   "yoyodyne",
		TargetBranch: "main",
		Mode:         runstate.MergeQueueHarness,
		ApprovedHead: strings.Repeat("b", 40),
		AdmittedAt:   orderAt,
	}
}

func wantStale(t *testing.T, err error, field string) {
	t.Helper()
	var stale runstate.StaleRunError
	if !errors.As(err, &stale) {
		t.Fatalf("whole save of a copy read before another writer's change: error = %v, want StaleRunError", err)
	}
	if field != "" && !strings.Contains(strings.Join(stale.Fields, ","), field) {
		t.Fatalf("the refusal names %v, want it to name %s, the field the copy would have lost", stale.Fields, field)
	}
}

// An admission: the run's holder has its copy, the merge queue admits the
// change in the second process, and the holder's whole save of the copy it
// read first is refused rather than losing the admission. Admitting the same
// entry again, as after a lost reply or a restart, writes nothing and admits
// nothing twice.
func TestOrderAnAdmissionBesideTheHoldersCopyLosesNothing(t *testing.T) {
	t.Parallel()
	w := newOrderWorld(t)
	run := w.reservedAndRunning("yoyodyne-admitted")
	held := run // the holder's copy, read before the admission

	if err := w.update(w.second, run.RunID, runstate.MergeQueueAdmitted{Record: admission("a"), At: orderAt}, "queue entry admitted"); err != nil {
		t.Fatalf("Update(MergeQueueAdmitted) error = %v", err)
	}
	held.Phase = runstate.PhaseCleaningUp
	wantStale(t, w.first.Save(held), "merge_queue")
	if stored := w.read(run.RunID); stored.MergeQueue == nil || stored.Phase != runstate.PhaseIntegrating {
		t.Fatalf("after the refused save the record is %+v, want the admission kept and the phase unchanged", stored)
	}

	// Read again, the holder's change lands beside the admission.
	again := w.read(run.RunID)
	again.Phase = runstate.PhaseCleaningUp
	if err := w.first.Save(again); err != nil {
		t.Fatalf("Save() of the copy read again error = %v", err)
	}
	if err := w.update(w.second, run.RunID, runstate.MergeQueueAdmitted{Record: admission("a"), At: orderAt}, "queue entry admitted"); err != nil {
		t.Fatalf("Update(MergeQueueAdmitted) again error = %v", err)
	}
	w.wantActs("before the restart", map[string]int{"queue entry admitted": 1})

	w.restart()
	if err := w.update(w.first, run.RunID, runstate.MergeQueueAdmitted{Record: admission("a"), At: orderAt}, "queue entry admitted"); err != nil {
		t.Fatalf("Update(MergeQueueAdmitted) after the restart error = %v", err)
	}
	wantStale(t, w.second.Save(held), "merge_queue")
	stored := w.read(run.RunID)
	if stored.MergeQueue == nil || *stored.MergeQueue != admission("a") || stored.Phase != runstate.PhaseCleaningUp {
		t.Fatalf("after the restart the record is %+v, want the admission and the holder's phase both kept", stored)
	}
	w.wantActs("after the restart", map[string]int{"queue entry admitted": 1})
}

// A completion: the merge queue ends an admitted run as queued while the
// run's holder still has its copy of the run in flight. The holder's save of
// that copy, and its own ending of the run, are both refused, and ending it
// as queued again changes nothing, so the run is announced ended once.
func TestOrderACompletionIsTakenOnceAndRefusedToAnEarlierCopy(t *testing.T) {
	t.Parallel()
	w := newOrderWorld(t)
	run := w.reservedAndRunning("yoyodyne-completed")
	if _, err := w.second.Update(context.Background(), run.RunID, runstate.MergeQueueAdmitted{Record: admission("c"), At: orderAt}); err != nil {
		t.Fatalf("Update(MergeQueueAdmitted) error = %v", err)
	}
	held := w.read(run.RunID) // the holder's copy, in flight

	if err := w.update(w.second, run.RunID, runstate.QueuedRunCompleted{At: orderAt}, "run announced ended"); err != nil {
		t.Fatalf("Update(QueuedRunCompleted) error = %v", err)
	}
	held.Status = runstate.StatusFailed
	held.Failure = "the holder's own ending, decided on its earlier copy"
	held.CompletedAt = &orderAt
	wantStale(t, w.first.Save(held), "status")
	if err := w.update(w.first, run.RunID, runstate.RaisedForDesignCompleted{At: orderAt}, "run announced ended"); err == nil {
		t.Fatal("a second ending of a run already ended as queued was accepted")
	}
	if err := w.update(w.second, run.RunID, runstate.QueuedRunCompleted{At: orderAt}, "run announced ended"); err != nil {
		t.Fatalf("Update(QueuedRunCompleted) again error = %v", err)
	}
	w.wantActs("before the restart", map[string]int{"run announced ended": 1})

	w.restart()
	if err := w.update(w.first, run.RunID, runstate.QueuedRunCompleted{At: orderAt}, "run announced ended"); err != nil {
		t.Fatalf("Update(QueuedRunCompleted) after the restart error = %v", err)
	}
	if err := w.update(w.second, run.RunID, runstate.RaisedForDesignCompleted{At: orderAt}, "run announced ended"); err == nil {
		t.Fatal("after the restart, a second ending of the run was accepted")
	}
	wantStale(t, w.second.Save(held), "status")
	stored := w.read(run.RunID)
	if stored.Status != runstate.StatusSucceeded || stored.Phase != runstate.PhaseCleaningUp || stored.Failure != "" || stored.MergeQueue == nil {
		t.Fatalf("after the restart the record is %+v, want it ended as queued with its admission and no failure", stored)
	}
	w.wantActs("after the restart", map[string]int{"run announced ended": 1})
}

// A reconciliation: two reconcilers find the same integrated run owing its
// cleanup. Only the one holding the run's lease removes anything; the other is
// told the run is held. Each removal is taken only where the record says it is
// still owed, and a late record of the first reconciler's partial cleanup is
// refused once the run has completed, so nothing is removed twice.
func TestOrderAReconciliationRemovesEachLeftoverOnce(t *testing.T) {
	t.Parallel()
	w := newOrderWorld(t)
	ctx := context.Background()
	run := w.reservedAndRunning("yoyodyne-reconciled")
	if _, err := w.second.Update(ctx, run.RunID, runstate.MergeQueueAdmitted{Record: admission("d"), At: orderAt}); err != nil {
		t.Fatalf("Update(MergeQueueAdmitted) error = %v", err)
	}
	if _, err := w.second.Update(ctx, run.RunID, runstate.QueuedRunCompleted{At: orderAt}); err != nil {
		t.Fatalf("Update(QueuedRunCompleted) error = %v", err)
	}
	landed := runstate.Integration{TargetBranch: "main", SourceCommit: strings.Repeat("b", 40), TargetCommit: strings.Repeat("b", 40), PreviousTargetCommit: strings.Repeat("a", 40)}
	if _, err := w.second.Update(ctx, run.RunID, runstate.IntegrationRecorded{Integration: landed, At: orderAt}); err != nil {
		t.Fatalf("Update(IntegrationRecorded) error = %v", err)
	}
	w.restart() // the run's own process has gone; reconciliation finds what it owes

	// reconcile is one reconciler's pass over the run, as far as removing
	// what is left; leaveBranch stands for a branch removal that failed.
	reconcile := func(store *runstate.Store, leaveBranch bool) (runstate.CleanupRecorded, error) {
		state, lease, err := store.AdoptRun(ctx, run.RunID)
		if err != nil {
			return runstate.CleanupRecorded{}, err
		}
		defer func() { _ = lease.Release() }()
		if state.Phase != runstate.PhaseCleaningUp {
			return runstate.CleanupRecorded{}, nil
		}
		record := runstate.CleanupRecorded{WorktreeRemoved: state.WorktreeRemoved, BranchRemoved: state.BranchRemoved, At: orderAt}
		if !record.WorktreeRemoved {
			w.act("worktree removed")
			record.WorktreeRemoved = true
		}
		if !record.BranchRemoved {
			if leaveBranch {
				record.Failure = "the branch could not be removed"
			} else {
				w.act("branch removed")
				record.BranchRemoved = true
			}
		}
		_, err = store.Update(ctx, run.RunID, record)
		return record, err
	}

	held, lease, err := w.first.AdoptRun(ctx, run.RunID)
	if err != nil {
		t.Fatalf("AdoptRun() first reconciler error = %v", err)
	}
	if _, err := reconcile(w.second, false); !errors.Is(err, runstate.ErrRunHeld) {
		t.Fatalf("the second reconciler while the first holds the run: error = %v, want ErrRunHeld", err)
	}
	if held.Phase != runstate.PhaseCleaningUp {
		t.Fatalf("the first reconciler read the run at %s, want it owing its cleanup", held.Phase)
	}
	w.act("worktree removed")
	partial := runstate.CleanupRecorded{WorktreeRemoved: true, Failure: "the branch could not be removed", At: orderAt}
	if _, err := w.first.Update(ctx, run.RunID, partial); err != nil {
		t.Fatalf("Update(CleanupRecorded) partial error = %v", err)
	}
	_ = lease.Release()

	if _, err := reconcile(w.second, false); err != nil {
		t.Fatalf("the second reconciler once the run was let go: error = %v", err)
	}
	// The first reconciler's partial record, sent again after a lost reply,
	// is refused: the run it described is no longer cleaning up.
	if _, err := w.first.Update(ctx, run.RunID, partial); err == nil || !strings.Contains(err.Error(), "rather than cleaning up") {
		t.Fatalf("a late partial cleanup on a completed run: error = %v, want it refused", err)
	}
	w.wantActs("before the restart", map[string]int{"worktree removed": 1, "branch removed": 1})

	w.restart()
	for _, store := range []*runstate.Store{w.first, w.second} {
		if _, err := reconcile(store, true); err != nil {
			t.Fatalf("a reconciler after the restart: error = %v", err)
		}
	}
	if _, err := w.first.Update(ctx, run.RunID, partial); err == nil {
		t.Fatal("after the restart, a partial cleanup on a completed run was accepted")
	}
	stored := w.read(run.RunID)
	if stored.Phase != runstate.PhaseComplete || !stored.WorktreeRemoved || !stored.BranchRemoved || stored.CleanupFailure != "" {
		t.Fatalf("after the restart the record is %+v, want it complete with both leftovers removed", stored)
	}
	w.wantActs("after the restart", map[string]int{"worktree removed": 1, "branch removed": 1})
}

// A recovery start: a recovery takes a stopped run and reads the one slot
// free, and a fresh start takes the slot before the recovery makes its run
// live. Making it live is where the slot is taken, so the recovery is refused
// and starts no developer; once the fresh run ends it is made live and starts
// one. A second recovery of the same run is told it is held, and after a
// restart neither a second run of the item nor another item's run gets a slot
// the recovered run holds.
func TestOrderARecoveryStartIsRefusedTheSlotAFreshStartTook(t *testing.T) {
	t.Parallel()
	w := newOrderWorld(t)
	ctx := context.Background()
	stopped := orderRun(t, "yoyodyne-recovered", runstate.StatusFailed)
	stopped.Phase = runstate.PhaseDeveloping
	if err := w.first.Create(stopped); err != nil {
		t.Fatalf("Create() stopped run error = %v", err)
	}

	recovering, lease, err := w.first.AdoptRun(ctx, stopped.RunID)
	if err != nil {
		t.Fatalf("AdoptRun() recovery error = %v", err)
	}
	w.hold(lease)
	if _, _, err := w.second.AdoptRun(ctx, stopped.RunID); !errors.Is(err, runstate.ErrRunHeld) {
		t.Fatalf("a second recovery of the same run: error = %v, want ErrRunHeld", err)
	}
	live := recovering
	live.Status = runstate.StatusRunning
	live.CompletedAt = nil

	fresh := orderRun(t, "yoyodyne-fresh", runstate.StatusPending)
	freshLease, err := w.second.Reserve(ctx, fresh, 1)
	if err != nil {
		t.Fatalf("Reserve() fresh start error = %v", err)
	}
	w.act("developer started for yoyodyne-fresh")

	var capacity runstate.CapacityError
	if err := w.first.ReserveLive(ctx, live, 1); !errors.As(err, &capacity) {
		t.Fatalf("ReserveLive() after the fresh start took the slot: error = %v, want CapacityError", err)
	}
	if stored := w.read(stopped.RunID); stored.Status != runstate.StatusFailed {
		t.Fatalf("the refused recovery left the run %s, want it stopped as recorded", stored.Status)
	}

	ended, err := w.second.Read(fresh.RunID)
	if err != nil {
		t.Fatalf("Read() fresh run error = %v", err)
	}
	ended.Status = runstate.StatusFailed
	ended.Failure = "the fresh run ended"
	ended.CompletedAt = &orderAt
	if err := w.second.Save(ended); err != nil {
		t.Fatalf("Save() ending the fresh run error = %v", err)
	}
	_ = freshLease.Release()

	if err := w.first.ReserveLive(ctx, live, 1); err != nil {
		t.Fatalf("ReserveLive() once the slot was free: error = %v", err)
	}
	w.act("developer started for yoyodyne-recovered")
	w.wantActs("before the restart", map[string]int{"developer started for yoyodyne-fresh": 1, "developer started for yoyodyne-recovered": 1})

	w.restart()
	again := orderRun(t, "yoyodyne-recovered", runstate.StatusPending)
	var existing runstate.ExistingWorkItemError
	if _, err := w.second.Reserve(ctx, again, 2); !errors.As(err, &existing) || existing.State.RunID != stopped.RunID {
		t.Fatalf("a second run of the recovered item after the restart: error = %v, want ExistingWorkItemError naming the recovered run", err)
	}
	other := orderRun(t, "yoyodyne-other", runstate.StatusPending)
	if _, err := w.first.Reserve(ctx, other, 1); !errors.As(err, &capacity) {
		t.Fatalf("another item's start after the restart: error = %v, want CapacityError for the slot the recovered run holds", err)
	}
	w.wantActs("after the restart", map[string]int{"developer started for yoyodyne-fresh": 1, "developer started for yoyodyne-recovered": 1})
}

// A reservation race: two processes each try to start the one run of an item.
// Whichever reserves first takes it and the other is refused for the run
// already in flight, in either fixed order and when both go at once, so one
// developer is started. After a restart the item's run still refuses a second.
func TestOrderAReservationRaceStartsTheRunOnce(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	// start is one process's attempt: reserve the item's run, and start its
	// developer only where the reservation was granted.
	start := func(w *orderWorld, store *runstate.Store, mu *sync.Mutex) error {
		lease, err := store.Reserve(ctx, orderRun(w.t, "yoyodyne-raced", runstate.StatusPending), 2)
		if err != nil {
			return err
		}
		mu.Lock()
		defer mu.Unlock()
		w.hold(lease)
		w.act("developer started")
		return nil
	}

	for _, order := range []string{"first then second", "second then first", "at once"} {
		w := newOrderWorld(t)
		var mu sync.Mutex
		var results []error
		switch order {
		case "first then second":
			results = []error{start(w, w.first, &mu), start(w, w.second, &mu)}
		case "second then first":
			results = []error{start(w, w.second, &mu), start(w, w.first, &mu)}
		default:
			begin := make(chan struct{})
			answers := make(chan error, 2)
			for _, store := range []*runstate.Store{w.first, w.second} {
				go func() {
					<-begin
					answers <- start(w, store, &mu)
				}()
			}
			close(begin)
			results = []error{<-answers, <-answers}
		}
		granted, refused := 0, 0
		for _, err := range results {
			var existing runstate.ExistingWorkItemError
			switch {
			case err == nil:
				granted++
			case errors.As(err, &existing):
				refused++
			default:
				t.Fatalf("%s: unexpected error = %v", order, err)
			}
		}
		if granted != 1 || refused != 1 {
			t.Fatalf("%s: granted = %d, refused = %d, want exactly one reservation", order, granted, refused)
		}
		w.wantActs(order+", before the restart", map[string]int{"developer started": 1})

		w.restart()
		var mu2 sync.Mutex
		for _, store := range []*runstate.Store{w.first, w.second} {
			var existing runstate.ExistingWorkItemError
			if err := start(w, store, &mu2); !errors.As(err, &existing) {
				t.Fatalf("%s: a start after the restart: error = %v, want ExistingWorkItemError", order, err)
			}
		}
		w.wantActs(order+", after the restart", map[string]int{"developer started": 1})
	}
}
