package orchestrator

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// leaseHoldingRun is a run part-way through a promotion into main: its record
// is in the store, it holds main's promotion lease, and its clock and sleep are
// the test's. Every wait it begins is observed with whether the lease was held
// through it.
func leaseHoldingRun(t *testing.T) (*activeRun, *runstate.Store, *pausingClock, *[]bool) {
	t.Helper()
	store, err := runstate.NewStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatalf("runstate.NewStore() error = %v", err)
	}
	state := completingRun("yoyodyne-ifd.428.99.8", runstate.PhaseIntegrating)
	if err := store.Create(state); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	clock := &pausingClock{now: baseTime}
	run := &activeRun{
		pipeline: Pipeline{Store: store, Clock: clock, Sleep: clock.sleep},
		state:    state,
		worktree: gitworktree.Worktree{TargetBranch: "main"},
	}
	lease, err := store.LeasePromotion(context.Background(), "main")
	if err != nil {
		t.Fatalf("LeasePromotion() error = %v", err)
	}
	run.promotionLease = lease
	t.Cleanup(func() { _ = run.promotionLease.Release() })
	held := &[]bool{}
	clock.onSleep = func() { *held = append(*held, run.promotionLease != nil) }
	return run, store, clock, held
}

// A boundary that keeps failing on a dropped connection while the run holds
// its promotion lease waits holding it only until those waits reach fifteen
// minutes in all. Every wait past that is taken with the lease given back and
// recorded as such before it is slept, and the lease is held again when the
// boundary is next asked, and when it finally answers.
func TestWaitsHoldingThePromotionLeaseStopAtFifteenMinutes(t *testing.T) {
	t.Parallel()
	run, store, clock, held := leaseHoldingRun(t)

	const failures = 16
	asked, heldWhenAsked := 0, 0
	err := run.recovering(context.Background(), runstate.RetryMerge, func(context.Context) error {
		asked++
		if run.promotionLease != nil {
			heldWhenAsked++
		}
		if asked <= failures {
			return errors.New("read tcp: connection reset by peer")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("recovering() error = %v, want the boundary to answer once the connection came back", err)
	}
	if heldWhenAsked != asked {
		t.Fatalf("the boundary was asked %d times and %d of them holding the lease, want every ask made under it", asked, heldWhenAsked)
	}
	if run.promotionLease == nil {
		t.Fatal("the run holds no promotion lease once the boundary answered, want it taken again")
	}

	if len(clock.slept) != failures || len(*held) != failures {
		t.Fatalf("slept %d times, observed %d, want one wait per failure (%d)", len(clock.slept), len(*held), failures)
	}
	var underLease time.Duration
	givenBack := 0
	for i, wait := range clock.slept {
		if (*held)[i] {
			underLease += wait
			continue
		}
		givenBack++
	}
	if underLease > leaseHeldWaitBound {
		t.Fatalf("waited %s holding the promotion lease, want at most %s", underLease, leaseHeldWaitBound)
	}
	if givenBack == 0 {
		t.Fatalf("no wait gave the lease back over %s of waiting, want those past %s to", clock.waited(), leaseHeldWaitBound)
	}

	state, err := store.Load(run.state.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(state.Retries) != failures {
		t.Fatalf("recorded %d retries, want %d", len(state.Retries), failures)
	}
	for i, retry := range state.Retries {
		if retry.LeaseGivenBack == (*held)[i] {
			t.Errorf("retry %d records lease given back %t, and the lease was held through its wait: %t", i+1, retry.LeaseGivenBack, (*held)[i])
		}
	}
}

// While a wait gives the lease back, another promotion into the same target
// can take its turn; once that promotion lets go, the waiting run takes the
// lease again before it asks the boundary again.
func TestAWaitPastTheBoundLetsAnotherPromotionTakeItsTurn(t *testing.T) {
	t.Parallel()
	run, store, clock, _ := leaseHoldingRun(t)
	run.leaseWaited = leaseHeldWaitBound

	otherTookItsTurn := false
	clock.onSleep = func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		other, err := store.LeasePromotion(ctx, "main")
		if err != nil {
			return
		}
		otherTookItsTurn = true
		_ = other.Release()
	}
	asked := 0
	err := run.recovering(context.Background(), runstate.RetryMergeConfirmation, func(context.Context) error {
		asked++
		if asked == 1 {
			return errors.New("read tcp: connection reset by peer")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("recovering() error = %v", err)
	}
	if !otherTookItsTurn {
		t.Fatal("another promotion could not take the lease during a wait past the bound, want it given back")
	}
	if run.promotionLease == nil {
		t.Fatal("the run holds no lease after the wait, want it taken again")
	}
}

// A run holding no promotion lease waits as it always did and records nothing
// about a lease.
func TestAWaitWithNoPromotionLeaseRecordsNoneGivenBack(t *testing.T) {
	t.Parallel()
	run, store, _, _ := leaseHoldingRun(t)
	_ = run.promotionLease.Release()
	run.promotionLease = nil

	asked := 0
	if err := run.recovering(context.Background(), runstate.RetryPublishBranch, func(context.Context) error {
		asked++
		if asked == 1 {
			return errors.New("read tcp: connection reset by peer")
		}
		return nil
	}); err != nil {
		t.Fatalf("recovering() error = %v", err)
	}
	if run.promotionLease != nil {
		t.Fatal("a run that held no lease holds one after waiting")
	}
	state, err := store.Load(run.state.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(state.Retries) != 1 || state.Retries[0].LeaseGivenBack {
		t.Fatalf("retries = %#v, want one recorded with no lease given back", state.Retries)
	}
}

// leaseWatchingWorktrees records, at each step of finishing a merge, whether
// some process holds the target's promotion lease: it asks for the lease
// itself and finds it taken.
type leaseWatchingWorktrees struct {
	ReconcileWorktrees
	store  *runstate.Store
	target string
	held   map[string]bool
}

func (w *leaseWatchingWorktrees) look(step string) {
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	lease, err := w.store.LeasePromotion(ctx, w.target)
	if err != nil {
		w.held[step] = true
		return
	}
	_ = lease.Release()
	w.held[step] = false
}

func (w *leaseWatchingWorktrees) ConfirmRemoteTarget(ctx context.Context, integration gitworktree.Integration, mergeCommit string) (string, error) {
	w.look("confirm")
	return w.ReconcileWorktrees.ConfirmRemoteTarget(ctx, integration, mergeCommit)
}

func (w *leaseWatchingWorktrees) CatchUpTarget(ctx context.Context, targetBranch string) (gitworktree.Catchup, error) {
	w.look("catch up")
	return w.ReconcileWorktrees.CatchUpTarget(ctx, targetBranch)
}

func (w *leaseWatchingWorktrees) DeleteRemoteBranch(ctx context.Context, worktree gitworktree.Worktree, commit string) error {
	w.look("delete branch")
	return w.ReconcileWorktrees.DeleteRemoteBranch(ctx, worktree, commit)
}

// A merge the forge made after the run ended is finished by the sweep under the
// target's promotion lease: the merge is confirmed on the target, the local
// target brought up to date and the consumed branch deleted while the lease is
// held, the item is closed, the lease is let go afterwards, and the forge is
// never asked for the merge again.
func TestFinishingAMergeTheForgeMadeHoldsThePromotionLeaseAndAsksNoMergeAgain(t *testing.T) {
	t.Parallel()
	fixture := newQueuedFixture(t)
	watch := &leaseWatchingWorktrees{store: fixture.store, target: "main", held: map[string]bool{}}
	fixture.worktrees = func(inner ReconcileWorktrees) ReconcileWorktrees {
		watch.ReconcileWorktrees = inner
		return watch
	}
	outcome := fixture.run(t)
	fixture.forge.PerformQueuedMerge(t)
	asked := len(fixture.forge.Merges)

	fixture.reconcile(t)

	if got := len(fixture.forge.Merges); got != asked {
		t.Fatalf("the forge was asked for %d merge(s) after the run, want none: the merge it made is found, not asked for again", got-asked)
	}
	for _, step := range []string{"confirm", "catch up", "delete branch"} {
		held, looked := watch.held[step]
		if !looked {
			t.Fatalf("the sweep never reached the %s step: %v", step, watch.held)
		}
		if !held {
			t.Errorf("the %s step ran without the promotion lease held, want every step of finishing the merge under it", step)
		}
	}
	if !fixture.tracker.Record().Closed {
		t.Fatal("the item was not closed once the merge was finished")
	}
	state := loadRun(t, fixture.store, outcome.RunID)
	if state.PullRequest == nil || !state.PullRequest.Merged || state.PullRequest.MergeQueued {
		t.Fatalf("pull request = %+v, want it recorded merged and no longer queued", state.PullRequest)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	lease, err := fixture.store.LeasePromotion(ctx, "main")
	if err != nil {
		t.Fatalf("the promotion lease is still held after the sweep: %v", err)
	}
	_ = lease.Release()
}

// A sweep finishing a merge under the promotion lease waits holding it no
// longer than a run does: a deletion that keeps failing on a dropped
// connection is waited out with the lease given back once the waits holding it
// would pass fifteen minutes, and each such wait is recorded as given back.
func TestASweepFinishingAMergeGivesTheLeaseBackPastFifteenMinutesOfWaiting(t *testing.T) {
	t.Parallel()
	store, err := runstate.NewStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatalf("runstate.NewStore() error = %v", err)
	}
	state := completingRun("yoyodyne-ifd.428.99.8", runstate.PhaseCompleting)
	if err := store.Create(state); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	clock := &pausingClock{now: baseTime}
	var held []bool
	reconciler := Reconciler{Store: store, Clock: clock, Sleep: clock.sleep}
	reconciler, release, err := reconciler.finishingUnderLease(context.Background(), "main")
	if err != nil {
		t.Fatalf("finishingUnderLease() error = %v", err)
	}
	defer release()
	clock.onSleep = func() { held = append(held, reconciler.holdsPromotion("main")) }

	const failures = 16
	asked := 0
	err = reconciler.recovering(context.Background(), &state, runstate.RetryDeleteRemoteBranch, func(context.Context) error {
		asked++
		if !reconciler.holdsPromotion("main") {
			t.Errorf("ask %d was made without the promotion lease, want it taken again before each ask", asked)
		}
		if asked <= failures {
			return errors.New("read tcp: connection reset by peer")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("recovering() error = %v", err)
	}
	var underLease time.Duration
	givenBack := 0
	for i, wait := range clock.slept {
		if held[i] {
			underLease += wait
		} else {
			givenBack++
		}
		if state.Retries[i].LeaseGivenBack == held[i] {
			t.Errorf("retry %d records lease given back %t, and the lease was held through its wait: %t", i+1, state.Retries[i].LeaseGivenBack, held[i])
		}
	}
	if underLease > leaseHeldWaitBound || givenBack == 0 {
		t.Fatalf("waited %s holding the lease with %d wait(s) given back, want at most %s held and the rest given back", underLease, givenBack, leaseHeldWaitBound)
	}
}
