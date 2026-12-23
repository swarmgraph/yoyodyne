package orchestrator

// The limit on waits a run takes while holding its target's promotion lease.
//
// A promotion holds the lease from the fresh read of the target to the record
// of its change (one-promotion-per-target-branch), and a boundary inside it
// that fails on something a later attempt could survive waits on the recovery
// series before asking again. Those waits are bounded by the boundary's own
// window of two hours, which is far longer than any other run on the branch can
// be asked to stand behind: a promotion waits only fifteen minutes for its turn
// (runstate's promotionQueueWait), so one holder waiting out a slow forge could
// time out every promotion queued behind it.
//
// So the waits taken holding the lease are counted across every boundary of one
// promotion, and none of them takes the count past fifteen minutes ("What a
// retry may never do" in section 2 of docs/designs/stopped-runs-design.md).
// A wait that would is taken with the lease given back, recorded as such on the
// retry before it is slept, and the lease is taken again, in the turn every
// other promotion waits for, before the boundary is asked again. Every step
// asked again after such a wait re-reads what it acts on inside its own attempt
// — the check of the remote target is made inside each merge attempt, and the
// merge names the head commit — which is the same reason the wait for an
// unreachable GitHub may give the lease back (forgewait.go). Once the count is
// spent, every later wait of the same promotion gives the lease back too.
//
// A wait for GitHub that cannot be reached at all already gives the lease back
// (waitWithoutLease), so it is not counted here.
//
// The reconcile sweep finishing a merge the forge made after its run ended —
// confirming it on the target branch, bringing the local target up to date,
// settling the item and deleting the consumed branch — does all of it under the
// same lease (finishingUnderLease), and its waits holding the lease are held to
// the same limit in the same way.

import (
	"context"
	"fmt"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// leaseHeldWaitBound is the most a run may wait, in total across one
// promotion, while holding its target's promotion lease. It matches the wait a
// promotion makes for its turn at the lease, so a holder waiting out a failure
// never outlasts the patience of the promotion queued behind it.
const leaseHeldWaitBound = 15 * time.Minute

// keepsLeaseThrough reports whether a wait of delay may be taken holding the
// promotion lease, and counts it where it may. A run holding no lease keeps
// nothing and counts nothing.
func (a *activeRun) keepsLeaseThrough(delay time.Duration) bool {
	if a.promotionLease == nil {
		return false
	}
	if a.leaseWaited+delay > leaseHeldWaitBound {
		return false
	}
	a.leaseWaited += delay
	return true
}

// holdsLeaseOverBound reports whether a wait of delay would be taken holding
// the promotion lease past its bound, so it has to give the lease back.
func (a *activeRun) holdsLeaseOverBound(delay time.Duration) bool {
	return a.promotionLease != nil && a.leaseWaited+delay > leaseHeldWaitBound
}

// sleepWithinLeaseBound sleeps delay, holding the promotion lease through it
// only where that keeps the promotion's waits under the lease within
// leaseHeldWaitBound. Otherwise the lease is given back for the wait and taken
// again afterwards. The sleep's own failure is returned as sleptErr, so a
// caller treats a run that ended mid-wait as it always did; a lease that could
// not be taken again is returned as leaseErr, and the run then holds none.
func (a *activeRun) sleepWithinLeaseBound(ctx context.Context, delay time.Duration) (sleptErr, leaseErr error) {
	if a.promotionLease == nil || a.keepsLeaseThrough(delay) {
		return a.pipeline.sleep(ctx, delay), nil
	}
	_ = a.promotionLease.Release()
	a.promotionLease = nil
	if err := a.pipeline.sleep(ctx, delay); err != nil {
		return err, nil
	}
	target := a.worktree.TargetBranch
	a.landingAt("waiting for this run's turn to land on "+target+" again, after a wait taken with the turn given back", landingAsksNothing)
	lease, err := a.pipeline.Store.LeasePromotion(ctx, target)
	if err != nil {
		return nil, fmt.Errorf("take this run's turn to land on %s again, after giving it back because its waits holding it had reached %s: %w", target, leaseHeldWaitBound, err)
	}
	a.promotionLease = lease
	return nil, nil
}

// sweepPromotion is the promotion lease a sweep holds while it finishes one
// merge, and how long it has waited holding it. It is the sweep's copy of what
// activeRun keeps in promotionLease and leaseWaited.
type sweepPromotion struct {
	target string
	lease  *runstate.Lease
	waited time.Duration
}

// finishingUnderLease takes targetBranch's promotion lease for finishing one
// merge, and reports a copy of the Reconciler that holds it, with the function
// that lets it go. Finishing a merge — confirming it on the target branch,
// bringing the local target up to date, settling the item and deleting the
// consumed branch — reads the target and moves it, so it is serialized against
// every promotion into that branch, as the merge itself was. It is taken after
// the run's own lease, the order every holder of both takes them in (rearm.go).
func (r Reconciler) finishingUnderLease(ctx context.Context, targetBranch string) (Reconciler, func(), error) {
	lease, err := r.Store.LeasePromotion(ctx, targetBranch)
	if err != nil {
		return r, func() {}, fmt.Errorf("wait for a turn to move %s to finish the merge: %w; nothing was changed, and the next sweep asks again", targetBranch, err)
	}
	held := &sweepPromotion{target: targetBranch, lease: lease}
	r.promotion = held
	return r, func() {
		_ = held.lease.Release()
		held.lease = nil
	}, nil
}

// holdsPromotion reports whether this sweep holds targetBranch's promotion
// lease now.
func (r Reconciler) holdsPromotion(targetBranch string) bool {
	return r.promotion != nil && r.promotion.lease != nil && r.promotion.target == targetBranch
}

// leaseOverBound reports whether a wait of delay would take this sweep's waits
// holding its promotion lease past leaseHeldWaitBound.
func (r Reconciler) leaseOverBound(delay time.Duration) bool {
	return r.promotion != nil && r.promotion.lease != nil && r.promotion.waited+delay > leaseHeldWaitBound
}

// sleepWithinLeaseBound is activeRun.sleepWithinLeaseBound for a sweep
// finishing a merge under the promotion lease.
func (r Reconciler) sleepWithinLeaseBound(ctx context.Context, delay time.Duration) (sleptErr, leaseErr error) {
	held := r.promotion
	if held == nil || held.lease == nil {
		return r.sleep(ctx, delay), nil
	}
	if held.waited+delay <= leaseHeldWaitBound {
		held.waited += delay
		return r.sleep(ctx, delay), nil
	}
	_ = held.lease.Release()
	held.lease = nil
	if err := r.sleep(ctx, delay); err != nil {
		return err, nil
	}
	lease, err := r.Store.LeasePromotion(ctx, held.target)
	if err != nil {
		return nil, fmt.Errorf("take the turn to move %s again, after giving it back because the waits holding it had reached %s: %w", held.target, leaseHeldWaitBound, err)
	}
	held.lease = lease
	return nil, nil
}
