//go:build darwin || dragonfly || freebsd || illumos || linux || netbsd || openbsd

package runstate

import (
	"sync/atomic"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// totalAsk is an ask for check with count places of it and total places across
// every heavy check.
func totalAsk(run, check string, count, total int, priority domain.HeavyCheckPriority) HeavyCheckAsk {
	ask := heavyAsk(run, check, count, priority)
	ask.Check = check
	ask.Total = total
	return ask
}

func finishAll(t *testing.T, grants ...*HeavyCheckGrant) {
	t.Helper()
	for _, grant := range grants {
		if _, err := grant.Finish("not started"); err != nil {
			t.Fatal(err)
		}
	}
}

// With two race places, two test places and three in all, a fourth heavy check
// waits although its own check has a free place, and starts once any heavy
// check gives its place back.
func TestAHeavyCheckWaitsWhenTheTotalIsFullThoughItsOwnCountHasRoom(t *testing.T) {
	t.Parallel()
	store := newHeavyCheckStoreForTest(t)

	race := acquireSoon(t, store, totalAsk("run-a", "make race", 2, 3, domain.HeavyCheckOrdinary))
	firstTest := acquireSoon(t, store, totalAsk("run-b", "make test", 2, 3, domain.HeavyCheckOrdinary))
	secondTest := acquireSoon(t, store, totalAsk("run-c", "make test", 2, 3, domain.HeavyCheckOrdinary))
	fourth, waiting, failed := acquireLater(store, totalAsk("run-d", "make race", 2, 3, domain.HeavyCheckOrdinary))
	expectWaiting(t, waiting, failed)
	expectStillWaiting(t, fourth, failed)
	if holding := recordOf(t, store).Holding("make race"); len(holding) != 1 {
		t.Fatalf("race places held = %d, want one, so its own count still has room", len(holding))
	}

	finishAll(t, firstTest)
	got := expectGranted(t, fourth, failed)
	if got.Permit.RunID != "run-d" {
		t.Fatalf("granted %s, want run-d", got.Permit.RunID)
	}
	finishAll(t, race, secondTest, got)
}

// With no total, the counts alone decide, as they did before the total existed.
func TestNoTotalLeavesOnlyEachChecksOwnCount(t *testing.T) {
	t.Parallel()
	store := newHeavyCheckStoreForTest(t)

	grants := []*HeavyCheckGrant{
		acquireSoon(t, store, totalAsk("run-a", "make race", 2, 0, domain.HeavyCheckOrdinary)),
		acquireSoon(t, store, totalAsk("run-b", "make race", 2, 0, domain.HeavyCheckOrdinary)),
		acquireSoon(t, store, totalAsk("run-c", "make test", 2, 0, domain.HeavyCheckOrdinary)),
		acquireSoon(t, store, totalAsk("run-d", "make test", 2, 0, domain.HeavyCheckOrdinary)),
	}
	finishAll(t, grants...)
}

// A place freed in the total goes to the first in the order that can use it: a
// test check that asked before a race check starts first, and a check waiting
// only on its own count holds up no check of another kind.
func TestAPlaceFreedInTheTotalGoesToTheFirstThatCanUseIt(t *testing.T) {
	t.Parallel()
	store := newHeavyCheckStoreForTest(t)

	firstRace := acquireSoon(t, store, totalAsk("run-a", "make race", 1, 2, domain.HeavyCheckOrdinary))
	other := acquireSoon(t, store, totalAsk("run-b", "make vet", 1, 2, domain.HeavyCheckOrdinary))
	// run-c waits on the race count, which is full, and on the total.
	blocked, blockedWaiting, blockedFailed := acquireLater(store, totalAsk("run-c", "make race", 1, 2, domain.HeavyCheckOrdinary))
	expectWaiting(t, blockedWaiting, blockedFailed)
	// run-d asks for make test before run-e does; both wait on the total alone.
	early, earlyWaiting, earlyFailed := acquireLater(store, totalAsk("run-d", "make test", 1, 2, domain.HeavyCheckOrdinary))
	expectWaiting(t, earlyWaiting, earlyFailed)
	late, lateWaiting, lateFailed := acquireLater(store, totalAsk("run-e", "make lint", 1, 2, domain.HeavyCheckOrdinary))
	expectWaiting(t, lateWaiting, lateFailed)

	// make vet gives its place back: the race count is still full, so run-c
	// cannot use it, and run-d, first of those that can, takes it ahead of run-e.
	finishAll(t, other)
	got := expectGranted(t, early, earlyFailed)
	if got.Permit.RunID != "run-d" {
		t.Fatalf("granted %s, want run-d, which asked first", got.Permit.RunID)
	}
	expectStillWaiting(t, late, lateFailed)
	expectStillWaiting(t, blocked, blockedFailed)

	finishAll(t, got)
	last := expectGranted(t, late, lateFailed)
	expectStillWaiting(t, blocked, blockedFailed)
	finishAll(t, firstRace)
	race := expectGranted(t, blocked, blockedFailed)
	finishAll(t, last, race)
}

// With the merge queue needing a heavy check, ordinary checks stop one place
// short of the total, so a landing check finds a place in it at once; where the
// total is one, nothing is kept in it.
func TestAPlaceIsKeptInTheTotalForALandingCheck(t *testing.T) {
	t.Parallel()
	store := newHeavyCheckStoreForTest(t)
	var needed atomic.Bool
	needed.Store(true)
	needs := func() map[string]bool {
		if needed.Load() {
			return map[string]bool{"make race": true}
		}
		return nil
	}
	ask := func(run, check string, total int, priority domain.HeavyCheckPriority) HeavyCheckAsk {
		ask := totalAsk(run, check, 2, total, priority)
		ask.LandingNeeds = needs
		return ask
	}

	first := acquireSoon(t, store, ask("run-a", "make test", 3, domain.HeavyCheckOrdinary))
	second := acquireSoon(t, store, ask("run-b", "make test", 3, domain.HeavyCheckOrdinary))
	third, waiting, failed := acquireLater(store, ask("run-c", "make race", 3, domain.HeavyCheckOrdinary))
	expectWaiting(t, waiting, failed)
	expectStillWaiting(t, third, failed)

	landing := acquireSoon(t, store, ask("run-d", "make race", 3, domain.HeavyCheckForLanding))
	expectStillWaiting(t, third, failed)
	finishAll(t, landing)
	needed.Store(false)
	got := expectGranted(t, third, failed)
	finishAll(t, first, second, got)

	// A total of one keeps nothing: an ordinary check takes it.
	needed.Store(true)
	only := acquireSoon(t, store, ask("run-e", "make test", 1, domain.HeavyCheckOrdinary))
	finishAll(t, only)
}
