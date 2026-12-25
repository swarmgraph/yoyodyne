package orchestrator

// A run whose approved change waits in the harness's merge queue is the
// queue's to finish. The sweep that settles interrupted runs used to read such
// a run, when it had listed it while its process was still recording the
// admission, as one interrupted in its cleaning-up phase with nothing
// integrated, and stopped it. These tests hold the sweep to leaving it waiting
// while its entry stands, stopping it with the reason once the entry is gone,
// and cleaning it up once the queue lands it.

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// listedEarlier is a run store whose listing is a snapshot taken before the
// sweep adopts each run, as a slow sweep's is: the runs it lists are the ones
// given, as they stood then, and adopting one reads the record as it stands now.
type listedEarlier struct {
	ReconcileStore
	listed []runstate.State
}

func (s listedEarlier) Outstanding() ([]runstate.State, error) {
	return s.listed, nil
}

// queuedRun runs the fixture with the merge queue switched on and returns the
// run as it ended: succeeded, cleaning up, its change admitted and not landed.
func queuedRun(t *testing.T) (*queueRun, runstate.State) {
	t.Helper()
	r := newQueueRun(t, false)
	r.pipeline.Config.Execution.MergeQueue = true
	outcome := r.run(t)
	if outcome.MergeQueue == nil || outcome.Integration != nil {
		t.Fatalf("Run() = %#v, want the approved change admitted to the queue", outcome)
	}
	state, err := r.runs.Load(outcome.RunID)
	if err != nil || !state.AwaitingMergeQueue() || state.Phase != runstate.PhaseCleaningUp {
		t.Fatalf("run = %#v, %v; want it ended waiting on the queue in its cleaning-up phase", state, err)
	}
	return r, state
}

// asListedInFlight is the run as a sweep listing it while its process was still
// recording the admission saw it.
func asListedInFlight(state runstate.State) runstate.State {
	listed := state
	listed.Status = runstate.StatusRunning
	listed.Phase = runstate.PhaseIntegrating
	listed.CompletedAt = nil
	return listed
}

func (r *queueRun) reconciler(store ReconcileStore, queues ReconcileMergeQueues) Reconciler {
	return Reconciler{Tracker: r.tracker, Worktrees: r.pipeline.Worktrees.(*gitworktree.Manager), Store: store, MergeQueues: queues}
}

func reconcileOne(t *testing.T, reconciler Reconciler) Reconciliation {
	t.Helper()
	results, err := reconciler.Reconcile(context.Background())
	if err != nil {
		t.Fatalf("Reconcile() error = %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("Reconcile() = %#v, want one run settled", results)
	}
	return results[0]
}

func TestReconcileLeavesARunWaitingInTheMergeQueueAndCleansItUpOnceItLands(t *testing.T) {
	t.Parallel()

	r, queued := queuedRun(t)
	for _, queues := range []ReconcileMergeQueues{r.queue, nil} {
		result := reconcileOne(t, r.reconciler(listedEarlier{ReconcileStore: r.runs, listed: []runstate.State{asListedInFlight(queued)}}, queues))
		if result.Action != ActionQueued || result.Failure != "" {
			t.Fatalf("reconciliation = %#v, want the run left waiting on the queue", result)
		}
		if queues != nil && !strings.Contains(result.Detail, "waiting on the merge queue") {
			t.Fatalf("detail = %q, want it to say the run waits on the queue", result.Detail)
		}
		saved, err := r.runs.Load(queued.RunID)
		if err != nil || !saved.AwaitingMergeQueue() || saved.Blocker != "" || saved.Failure != "" {
			t.Fatalf("run = %#v, %v; want it still waiting on the queue with nothing stopping it", saved, err)
		}
		if r.tracker.Blocked {
			t.Fatal("the sweep blocked the item of a change waiting in the queue")
		}
	}

	// The queue lands a merge commit whose second parent is the approved head,
	// and records that commit as the run's integration; the run's own branch and
	// worktree stand at the approved head, and are cleaned up all the same.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if pass := r.driver().Pass(ctx, queued.MergeQueue.Key()); pass.Outcome != runstate.MergeQueuePassLanded {
		t.Fatalf("Pass() = %#v, want the candidate landed", pass)
	}
	landed, err := r.runs.Load(queued.RunID)
	if err != nil || landed.Integration == nil || landed.Integration.SourceCommit == queued.MergeQueue.ApprovedHead {
		t.Fatalf("run = %#v, %v; want the queue's own commit recorded as the integration", landed.Integration, err)
	}
	result := reconcileOne(t, r.reconciler(r.runs, r.queue))
	if result.Action != ActionCompleted || result.Failure != "" || !result.WorktreeRemoved || !result.BranchRemoved {
		t.Fatalf("reconciliation = %#v, want the landed run cleaned up", result)
	}
}

func TestReconcileEndsARunWhoseProcessDiedAfterAdmittingItsChangeAsWaiting(t *testing.T) {
	t.Parallel()

	r := newQueueRun(t, false)
	r.pipeline.Config.Execution.MergeQueue = true
	// The process dies once the admission is on the run's record: nothing it
	// writes after that survives, so the run is still recorded in flight.
	dying := &diesAfterAdmission{StateStore: r.pipeline.Store}
	r.pipeline.Store = dying
	if _, err := r.pipeline.Run(context.Background(), "yoyodyne-task"); err == nil {
		t.Fatal("Run() error = nil, want the process to have died after the admission")
	}
	listed, err := r.runs.Outstanding()
	if err != nil || len(listed) != 1 || listed[0].MergeQueue == nil || listed[0].Status.Terminal() {
		t.Fatalf("outstanding = %#v, %v; want the run in flight with its admission recorded", listed, err)
	}
	result := reconcileOne(t, r.reconciler(r.runs, r.queue))
	if result.Action != ActionQueued || result.Failure != "" {
		t.Fatalf("reconciliation = %#v, want the run ended waiting on the queue", result)
	}
	saved, err := r.runs.Load(listed[0].RunID)
	if err != nil || !saved.AwaitingMergeQueue() || saved.Blocker != "" {
		t.Fatalf("run = %#v, %v; want it ended succeeded and waiting", saved, err)
	}
}

// diesAfterAdmission is a run store that stops accepting writes for good once
// a run's merge queue admission is saved, which is what a process killed right
// after recording the admission leaves on disk.
type diesAfterAdmission struct {
	StateStore
	dead bool
}

func (s *diesAfterAdmission) Save(state runstate.State) error {
	if s.dead {
		return errors.New("state store is unavailable")
	}
	if err := s.StateStore.Save(state); err != nil {
		return err
	}
	s.dead = state.MergeQueue != nil
	return nil
}

func (s *diesAfterAdmission) Update(ctx context.Context, runID string, update runstate.RunUpdate) (runstate.State, error) {
	if s.dead {
		return runstate.State{}, errors.New("state store is unavailable")
	}
	return s.StateStore.Update(ctx, runID, update)
}

// leftQueue is a merge queue that still lists the run's entry and no longer
// holds it: the entry was let go without landing.
type leftQueue struct {
	entry    runstate.MergeQueueEntry
	handback *runstate.MergeQueueHandback
}

func (q leftQueue) Landing(runstate.MergeQueueKey, string) (runstate.MergeQueueLanding, bool, error) {
	if q.handback == nil {
		return runstate.MergeQueueLanding{}, false, nil
	}
	landing := runstate.NewMergeQueueLanding(q.entry)
	landing.Handback = q.handback
	return landing, true, nil
}

func (q leftQueue) Entries(runstate.MergeQueueKey) ([]runstate.MergeQueueEntry, error) {
	return []runstate.MergeQueueEntry{q.entry}, nil
}

func (q leftQueue) Standing(runstate.MergeQueueKey, string) (runstate.MergeQueueEntry, bool, error) {
	return runstate.MergeQueueEntry{}, false, nil
}

func TestReconcileStopsARunWhoseMergeQueueEntryIsGoneSayingSo(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		queues func(t *testing.T, r *queueRun) ReconcileMergeQueues
		says   string
	}{
		"dropped from the queue": {
			queues: func(t *testing.T, _ *queueRun) ReconcileMergeQueues {
				empty, err := runstate.NewMergeQueueStore(t.TempDir(), "yoyodyne")
				if err != nil {
					t.Fatal(err)
				}
				return empty
			},
			says: "the queue no longer has that entry and landed nothing",
		},
		"let go without landing": {
			queues: func(t *testing.T, r *queueRun) ReconcileMergeQueues {
				entries, err := r.queue.Entries(runstate.MergeQueueKey{Repository: r.queueRepository(t), TargetBranch: "main"})
				if err != nil || len(entries) != 1 {
					t.Fatalf("entries = %#v, %v", entries, err)
				}
				return leftQueue{entry: entries[0]}
			},
			says: "the queue let the entry go without landing it",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			r, queued := queuedRun(t)
			result := reconcileOne(t, r.reconciler(listedEarlier{ReconcileStore: r.runs, listed: []runstate.State{queued}}, test.queues(t, r)))
			if result.Action != ActionBlocked || !strings.Contains(result.Detail, test.says) {
				t.Fatalf("reconciliation = %#v, want the run stopped saying %q", result, test.says)
			}
			if strings.Contains(result.Detail, "interrupted") {
				t.Fatalf("detail = %q, want the queue named as the reason rather than an interruption", result.Detail)
			}
			saved, err := r.runs.Load(queued.RunID)
			if err != nil || saved.Status != runstate.StatusFailed || !strings.Contains(saved.Blocker, test.says) || !strings.Contains(saved.Failure, test.says) {
				t.Fatalf("run = %#v, %v; want it stopped with the queue's reason", saved, err)
			}
			if !r.tracker.Blocked || !strings.Contains(r.tracker.BlockReason, test.says) {
				t.Fatalf("item blocked %t for %q, want it blocked naming the queue", r.tracker.Blocked, r.tracker.BlockReason)
			}
		})
	}
}

func TestReconcileReadsAMergeQueueHandbackBeforeStoppingARun(t *testing.T) {
	t.Parallel()

	const reason = "the forge held its merge queued for longer than triage.stuck_merge_age (2h0m0s)"
	at := time.Date(2026, 11, 11, 9, 0, 0, 0, time.UTC)
	for name, test := range map[string]struct {
		handback runstate.MergeQueueHandback
		action   ReconcileAction
		says     string
	}{
		"handed back and not yet given to the run": {
			handback: runstate.MergeQueueHandback{At: at, Continuation: runstate.MergeQueueReleased, Reason: reason},
			action:   ActionQueued,
			says:     "not yet given that to this run",
		},
		"handed back to the development manager's docket": {
			handback: runstate.MergeQueueHandback{At: at, Continuation: runstate.MergeQueueUnattributed, Reason: reason, ReportedAt: &at},
			action:   ActionBlocked,
			says:     "the queue handed the change back: " + reason,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			r, queued := queuedRun(t)
			entries, err := r.queue.Entries(runstate.MergeQueueKey{Repository: r.queueRepository(t), TargetBranch: "main"})
			if err != nil || len(entries) != 1 {
				t.Fatalf("entries = %#v, %v", entries, err)
			}
			handback := test.handback
			queues := leftQueue{entry: entries[0], handback: &handback}
			result := reconcileOne(t, r.reconciler(listedEarlier{ReconcileStore: r.runs, listed: []runstate.State{queued}}, queues))
			if result.Action != test.action || !strings.Contains(result.Detail, test.says) {
				t.Fatalf("reconciliation = %#v, want %s saying %q", result, test.action, test.says)
			}
			if strings.Contains(result.Detail, "without handing the change back") {
				t.Fatalf("detail = %q, want the queue's hand-back named rather than denied", result.Detail)
			}
			saved, err := r.runs.Load(queued.RunID)
			if err != nil {
				t.Fatal(err)
			}
			if test.action == ActionQueued {
				if !saved.AwaitingMergeQueue() || r.tracker.Blocked {
					t.Fatalf("run = %#v, item blocked %t; want the run left for the queue to give its hand-back", saved, r.tracker.Blocked)
				}
				return
			}
			if saved.Status != runstate.StatusFailed || !strings.Contains(saved.Failure, reason) || !r.tracker.Blocked || !strings.Contains(r.tracker.BlockReason, reason) {
				t.Fatalf("run = %#v, item blocked %t for %q; want both stopped with the queue's reason", saved, r.tracker.Blocked, r.tracker.BlockReason)
			}
		})
	}
}

// A run whose queue entry was set aside, by the development manager's decision
// or by the queue itself because the run's record refused the hand-back, is
// left exactly as it recorded itself and said to be blocked with the reason:
// stopping it would write the record the set-aside left alone.
func TestReconcileLeavesARunWhoseMergeQueueEntryWasSetAsideUnwritten(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 11, 11, 9, 36, 0, 0, time.UTC)
	for name, aside := range map[string]runstate.MergeQueueHandback{
		"by her decision": {At: at, Continuation: runstate.MergeQueueReleased, Reason: "set aside from the head of the queue",
			SetAside: "its run's record refuses every hand-back", SetAsideAt: &at,
			SetAsideBy: "the development manager in conversation chat-1, turn 4", DocketedAt: &at},
		"by the queue itself": {At: at, Continuation: runstate.MergeQueueReleased, Reason: "the forge merge was withdrawn",
			SetAside: "the merge queue could not hand this change back to its run, because its record would not take what the hand-back writes", SetAsideAt: &at},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			r, queued := queuedRun(t)
			entries, err := r.queue.Entries(runstate.MergeQueueKey{Repository: r.queueRepository(t), TargetBranch: "main"})
			if err != nil || len(entries) != 1 {
				t.Fatalf("entries = %#v, %v", entries, err)
			}
			handback := aside
			queues := leftQueue{entry: entries[0], handback: &handback}
			result := reconcileOne(t, r.reconciler(listedEarlier{ReconcileStore: r.runs, listed: []runstate.State{queued}}, queues))
			if result.Action != ActionBlocked || !strings.Contains(result.Detail, "set the entry aside ("+aside.SetAside+")") {
				t.Fatalf("reconciliation = %#v, want the run said to be blocked with the set-aside reason", result)
			}
			saved, err := r.runs.Load(queued.RunID)
			if err != nil {
				t.Fatal(err)
			}
			if saved.Status != queued.Status || saved.Blocker != "" || saved.Failure != "" || !saved.UpdatedAt.Equal(queued.UpdatedAt) || r.tracker.Blocked {
				t.Fatalf("run = %#v, item blocked %t; want the run and its item left as they were", saved, r.tracker.Blocked)
			}
		})
	}
}

// queueRepository is the repository the fixture's queue is keyed by, read off
// the one queue it holds.
func (r *queueRun) queueRepository(t *testing.T) string {
	t.Helper()
	keys, err := r.queue.Keys()
	if err != nil || len(keys) != 1 {
		t.Fatalf("queues = %#v, %v", keys, err)
	}
	return keys[0].Repository
}

// refusesOnce is a run store that refuses one write after the merge queue has
// taken the run's change and then takes every write again, as a store that
// failed for a moment does: the save that first carries the admission, or the
// update that ends the run as queued.
type refusesOnce struct {
	StateStore
	admission, ending bool
	refused           bool
}

func (s *refusesOnce) Save(state runstate.State) error {
	if s.admission && !s.refused && state.MergeQueue != nil {
		s.refused = true
		return errors.New("state store is unavailable for a moment")
	}
	return s.StateStore.Save(state)
}

func (s *refusesOnce) Update(ctx context.Context, runID string, update runstate.RunUpdate) (runstate.State, error) {
	if _, ending := update.(runstate.QueuedRunCompleted); ending && s.ending && !s.refused {
		s.refused = true
		return runstate.State{}, errors.New("state store is unavailable for a moment")
	}
	return s.StateStore.Update(ctx, runID, update)
}

// A write of the run's own record that fails once the queue holds its change
// never ends the run as failed: the entry stands, so the run is left in flight
// and the next sweep ends it waiting on the queue, whether or not the record
// took the admission.
func TestARunWhoseChangeTheQueueHoldsIsNeverEndedAsFailedByAWriteThatFails(t *testing.T) {
	t.Parallel()

	for name, store := range map[string]func(StateStore) *refusesOnce{
		"the admission is not saved": func(inner StateStore) *refusesOnce { return &refusesOnce{StateStore: inner, admission: true} },
		"the ending is not saved":    func(inner StateStore) *refusesOnce { return &refusesOnce{StateStore: inner, ending: true} },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			r := newQueueRun(t, false)
			r.pipeline.Config.Execution.MergeQueue = true
			refusing := store(r.pipeline.Store)
			r.pipeline.Store = refusing
			_, err := r.pipeline.Run(context.Background(), "yoyodyne-task")
			if !refusing.refused {
				t.Fatal("the store never refused a write, so the test proves nothing")
			}
			runErr := err
			entries, err := r.queue.Entries(runstate.MergeQueueKey{Repository: r.queueRepository(t), TargetBranch: "main"})
			if err != nil || len(entries) != 1 {
				t.Fatalf("entries = %#v, %v; want the run's change standing in the queue", entries, err)
			}
			left, err := r.runs.Load(entries[0].RunID)
			if err != nil {
				t.Fatal(err)
			}
			if left.Status.Terminal() || left.Failure != "" || left.Blocker != "" || r.tracker.Blocked {
				t.Fatalf("run = %s %q, blocker %q, item blocked %t; want it left in flight with nothing failing it while its entry stands", left.Status, left.Failure, left.Blocker, r.tracker.Blocked)
			}
			if runErr == nil || !strings.Contains(runErr.Error(), "not ended as failed") {
				t.Fatalf("Run() error = %v, want it to say the run is left for the sweep rather than failed", runErr)
			}

			result := reconcileOne(t, r.reconciler(r.runs, r.queue))
			if result.Action != ActionQueued || result.Failure != "" || !strings.Contains(result.Detail, "waiting on the merge queue") {
				t.Fatalf("reconciliation = %#v, want the run ended waiting on the queue", result)
			}
			saved, err := r.runs.Load(left.RunID)
			if err != nil || !saved.AwaitingMergeQueue() || saved.Status != runstate.StatusSucceeded || saved.Failure != "" || saved.Blocker != "" {
				t.Fatalf("run = %#v, %v; want it ended succeeded and waiting on its entry", saved, err)
			}
			if saved.MergeQueue == nil || saved.MergeQueue.EntryID != entries[0].EntryID {
				t.Fatalf("admission = %#v, want the standing entry %s named on the run", saved.MergeQueue, entries[0].EntryID)
			}
			if r.tracker.Blocked {
				t.Fatal("the sweep blocked the item of a change waiting in the queue")
			}
		})
	}
}
