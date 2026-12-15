//go:build darwin || dragonfly || freebsd || illumos || linux || netbsd || openbsd

package runstate_test

// The order-of-events reproduction for a run taken up again, which joins the
// suite docs/decisions/guarantees-checked-where-the-act-happens.md names
// (decision 2, developer slots): the slot a recovered run takes is written to
// its record before the reservation lock is let go, and a recovery abandoned
// before the run goes on gives the slot back in a write that says why.
//
// It plays the acts with one store, and again with a second store opened over
// the same folder as a second process would, counts the developers started,
// and repeats the acts after a restart.

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// adoptionStores is one state folder and the two processes acting on it; with
// shared set they are one store, as one process.
type adoptionStores struct {
	t             *testing.T
	root          string
	shared        bool
	first, second *runstate.Store
	leases        []*runstate.Lease
	started       map[string]int
}

func newAdoptionStores(t *testing.T, shared bool) *adoptionStores {
	t.Helper()
	w := &adoptionStores{t: t, root: t.TempDir(), shared: shared, started: map[string]int{}}
	w.open()
	t.Cleanup(w.letGo)
	return w
}

func (w *adoptionStores) open() {
	w.t.Helper()
	var err error
	if w.first, err = runstate.NewStore(w.root, "yoyodyne"); err != nil {
		w.t.Fatalf("NewStore() error = %v", err)
	}
	w.second = w.first
	if !w.shared {
		if w.second, err = runstate.NewStore(w.root, "yoyodyne"); err != nil {
			w.t.Fatalf("NewStore() second error = %v", err)
		}
	}
}

func (w *adoptionStores) hold(lease *runstate.Lease) { w.leases = append(w.leases, lease) }

func (w *adoptionStores) letGo() {
	for _, lease := range w.leases {
		_ = lease.Release()
	}
	w.leases = nil
}

// restart ends the processes, letting go of every lease they held, and opens
// new ones over the same folder.
func (w *adoptionStores) restart() {
	w.letGo()
	w.open()
}

func (w *adoptionStores) wantStarted(when string, want map[string]int) {
	w.t.Helper()
	for item, count := range want {
		if w.started[item] != count {
			w.t.Errorf("%s: developer started for %s %d time(s), want %d", when, item, w.started[item], count)
		}
	}
	for item, count := range w.started {
		if _, named := want[item]; !named {
			w.t.Errorf("%s: developer started for %s %d time(s), want none", when, item, count)
		}
	}
}

func (w *adoptionStores) read(runID string) runstate.State {
	w.t.Helper()
	state, err := w.first.Read(runID)
	if err != nil {
		w.t.Fatalf("Read(%s) error = %v", runID, err)
	}
	return state
}

func adoptionRun(t *testing.T, workItemID string, status runstate.Status) runstate.State {
	t.Helper()
	runID, err := runstate.NewRunID()
	if err != nil {
		t.Fatalf("NewRunID() error = %v", err)
	}
	now := time.Now().UTC()
	return runstate.State{
		SchemaVersion: runstate.StateSchemaVersion,
		RunID:         runID,
		ProductID:     domain.ProductID("yoyodyne"),
		RepositoryID:  "yoyodyne",
		WorkItemID:    workItemID,
		Backend:       domain.BackendClaudeCode,
		Status:        status,
		StartedAt:     now,
		UpdatedAt:     now,
	}
}

// interruptedInSlotOne is a run in flight in developer slot 1 whose worker's
// process has exited, and whose slot the harness has released for that worker:
// what an interrupted repair worker leaves behind.
func (w *adoptionStores) interruptedInSlotOne(workItemID string) runstate.State {
	w.t.Helper()
	ctx := context.Background()
	exited := exec.Command("true")
	if err := exited.Run(); err != nil {
		w.t.Fatalf("run a process to exit: %v", err)
	}
	state := adoptionRun(w.t, workItemID, runstate.StatusRunning)
	state.Phase = runstate.PhaseDeveloping
	state.Worker = &runstate.WorkerIdentity{PID: exited.Process.Pid, StartedAt: state.StartedAt, ProgramStartedAt: state.StartedAt, RunID: state.RunID, Attempt: 1}
	if err := w.first.Create(state); err != nil {
		w.t.Fatalf("Create() error = %v", err)
	}
	if _, err := w.first.ClaimSlot(ctx, state, 1, 1, state.StartedAt); err != nil {
		w.t.Fatalf("ClaimSlot() error = %v", err)
	}
	released, err := w.first.ReleaseSlotsWithNoLiveWorker(ctx, time.Now())
	if err != nil || len(released) != 1 {
		w.t.Fatalf("ReleaseSlotsWithNoLiveWorker() = %+v, %v, want the interrupted run's slot released", released, err)
	}
	return w.read(state.RunID)
}

// With capacity one, a recovery takes up an interrupted run whose slot was
// released and pauses before its first save. A fresh start asked during the
// pause is refused; the recovery is then abandoned, the slot is given back in
// the write that says why, and the fresh start gets it. After a restart the
// recovery is refused while the fresh run holds the slot, and once that run has
// ended it takes the slot, writes to the run, and keeps the slot when let go.
func TestOrderARecoveryPausedBeforeItsFirstSaveKeepsItsSlot(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name   string
		shared bool
	}{
		{name: "one store", shared: true},
		{name: "a second store over the same folder"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			w := newAdoptionStores(t, test.shared)
			recovered := w.interruptedInSlotOne("yoyodyne-recovered")
			if w.second.HoldsDeveloperSlotNow(recovered, time.Now()) {
				t.Fatal("the interrupted run still holds its slot after the release")
			}

			adopted, lease, err := w.first.AdoptWithin(ctx, "yoyodyne-recovered", 1)
			if err != nil {
				t.Fatalf("AdoptWithin() error = %v", err)
			}
			w.hold(lease)
			// Paused here, before the recovery's first save: the slot is already
			// on the run's record, where every reservation reads it.
			stored := w.read(recovered.RunID)
			if stored.Worker == nil || stored.Worker.Attempt != 2 || stored.RecordedSlot() != 1 || !w.second.HoldsDeveloperSlotNow(stored, time.Now()) {
				t.Fatalf("record during the pause: worker %+v, slot %d; want attempt 2 holding slot 1", stored.Worker, stored.RecordedSlot())
			}
			fresh := adoptionRun(t, "yoyodyne-fresh", runstate.StatusPending)
			var capacity runstate.CapacityError
			if _, err := w.second.Reserve(ctx, fresh, 1); !errors.As(err, &capacity) {
				t.Fatalf("a fresh start during the pause: error = %v, want CapacityError", err)
			}
			if _, err := w.second.Read(fresh.RunID); err == nil {
				t.Fatal("the refused fresh start left a run record")
			}

			if err := lease.Abandon("the test stops the recovery before the run is under way"); err != nil {
				t.Fatalf("Abandon() error = %v", err)
			}
			given := w.read(recovered.RunID)
			if given.SlotRelease == nil || given.SlotRelease.WorkerAttempt != 2 || given.SlotRelease.Slot != 1 ||
				!strings.Contains(given.SlotRelease.Says, "the test stops the recovery before the run is under way") {
				t.Fatalf("slot release after the abandoned recovery = %+v, want slot 1 given back for attempt 2, saying why", given.SlotRelease)
			}
			if w.second.HoldsDeveloperSlotNow(given, time.Now()) {
				t.Fatal("the abandoned recovery still holds its slot")
			}
			freshLease, err := w.second.Reserve(ctx, fresh, 1)
			if err != nil {
				t.Fatalf("the fresh start once the recovery was abandoned: error = %v", err)
			}
			w.hold(freshLease)
			w.started["yoyodyne-fresh"]++
			if adopted.RunID != recovered.RunID {
				t.Fatalf("adopted run %s, want %s", adopted.RunID, recovered.RunID)
			}
			w.wantStarted("before the restart", map[string]int{"yoyodyne-fresh": 1})

			w.restart()
			if _, lease, err := w.second.AdoptWithin(ctx, "yoyodyne-recovered", 1); !errors.As(err, &capacity) {
				if lease != nil {
					w.hold(lease)
				}
				t.Fatalf("the recovery after the restart, while the fresh run holds the slot: error = %v, want CapacityError", err)
			}
			ended := w.read(fresh.RunID)
			ended.Status = runstate.StatusFailed
			ended.Failure = "the fresh run ended"
			completed := time.Now().UTC()
			ended.CompletedAt = &completed
			if err := w.first.Save(ended); err != nil {
				t.Fatalf("Save() ending the fresh run error = %v", err)
			}
			again, lease, err := w.second.AdoptWithin(ctx, "yoyodyne-recovered", 1)
			if err != nil {
				t.Fatalf("the recovery once the slot was free: error = %v", err)
			}
			w.started["yoyodyne-recovered"]++
			other := adoptionRun(t, "yoyodyne-other", runstate.StatusPending)
			if _, err := w.first.Reserve(ctx, other, 1); !errors.As(err, &capacity) {
				t.Fatalf("another item's start while the recovered run holds the slot: error = %v, want CapacityError", err)
			}
			// The recovery goes on: it writes to the run, and letting go of the
			// lease afterwards gives nothing back.
			again.Phase = runstate.PhaseChecking
			if err := w.second.Save(again); err != nil {
				t.Fatalf("Save() by the recovery error = %v", err)
			}
			if err := lease.Release(); err != nil {
				t.Fatalf("Release() error = %v", err)
			}
			if kept := w.read(recovered.RunID); kept.SlotReleased() || kept.Worker == nil || kept.Worker.Attempt != 3 {
				t.Fatalf("after the recovery went on and let go: worker %+v, released %v; want attempt 3 still holding the slot", kept.Worker, kept.SlotReleased())
			}
			w.wantStarted("after the restart", map[string]int{"yoyodyne-fresh": 1, "yoyodyne-recovered": 1})
		})
	}
}

// A recovery let go of with nothing said, before it wrote anything to the run,
// gives the slot back too, saying it let go of the run without writing to it.
func TestARecoveryLetGoBeforeItsFirstSaveGivesItsSlotBack(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w := newAdoptionStores(t, false)
	recovered := w.interruptedInSlotOne("yoyodyne-recovered")
	_, lease, err := w.first.AdoptWithin(ctx, "yoyodyne-recovered", 1)
	if err != nil {
		t.Fatalf("AdoptWithin() error = %v", err)
	}
	if err := lease.Release(); err != nil {
		t.Fatalf("Release() error = %v", err)
	}
	given := w.read(recovered.RunID)
	if !given.SlotReleased() || given.SlotRelease.WorkerAttempt != 2 || !strings.Contains(given.SlotRelease.Says, "without writing anything to it") {
		t.Fatalf("slot release = %+v, want the slot given back for attempt 2, saying why", given.SlotRelease)
	}
	fresh := adoptionRun(t, "yoyodyne-fresh", runstate.StatusPending)
	freshLease, err := w.second.Reserve(ctx, fresh, 1)
	if err != nil {
		t.Fatalf("the fresh start once the recovery was let go of: error = %v", err)
	}
	w.hold(freshLease)
}
