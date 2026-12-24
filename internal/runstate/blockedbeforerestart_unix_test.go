//go:build darwin || dragonfly || freebsd || illumos || linux || netbsd || openbsd

package runstate

import (
	"context"
	"strings"
	"testing"
	"time"
)

// stoppedForRestartIn is vanishedRun stopped for a restart at its promotion,
// carrying blocker as the blocker it wrote on its item just before the stop.
func stoppedForRestartIn(t *testing.T, store *Store, workItem string, number int, blocker string) State {
	t.Helper()
	state := vanishedRun(t, store, workItem, number)
	state.Phase = PhaseIntegrating
	state.RedeployStop = &RedeployStop{At: time.Now().Add(-time.Hour), Phase: PhaseIntegrating, BoundSeconds: 900, SessionID: "watch-before"}
	state.Blocker = blocker
	if err := store.Save(state); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	return load(t, store, state.RunID)
}

// A run stopped for a restart keeps its developer slot for the session that
// comes back, but not one whose own blocker stands on its item: with no
// process behind it, it is counted against no slot, and the next run can have
// its number.
func TestARunStoppedForARestartOverItsOwnBlockerHoldsNoSlotWhileNoProcessIsBehindIt(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := newTestStore(t)
	kept := stoppedForRestartIn(t, store, "yoyodyne-kept", 2, "")
	held := stoppedForRestartIn(t, store, "yoyodyne-held", 3, "The merge queue is switched on (execution.merge_queue), and this approved change is held rather than admitted to the queue for main: The protection of main could not be read.")

	if kept.BlockedBeforeRestart() || !held.BlockedBeforeRestart() {
		t.Fatalf("BlockedBeforeRestart() = %t for the run with no blocker and %t for the held run, want false and true",
			kept.BlockedBeforeRestart(), held.BlockedBeforeRestart())
	}
	if !store.HoldsDeveloperSlotNow(held, time.Now()) {
		t.Fatal("the held run lost its slot before any release ran, want it counted until the release finds no process behind it")
	}
	released, err := store.ReleaseSlotsWithNoLiveWorker(ctx, time.Now())
	if err != nil {
		t.Fatalf("ReleaseSlotsWithNoLiveWorker() error = %v", err)
	}
	if len(released) != 1 || released[0].RunID != held.RunID || released[0].Release.Slot != 3 {
		t.Fatalf("released = %+v, want only run %s's slot 3", released, held.RunID)
	}
	if !store.HoldsDeveloperSlotNow(load(t, store, kept.RunID), time.Now()) {
		t.Fatal("the run stopped for a restart with no blocker of its own lost its slot, want it kept for the session that comes back")
	}
	stored := load(t, store, held.RunID)
	if store.HoldsDeveloperSlotNow(stored, time.Now()) {
		t.Fatal("HoldsDeveloperSlotNow() = true for the held run with no process behind it")
	}
	active, err := store.Incomplete()
	if counted := store.HoldingDeveloperSlotsNow(active, time.Now()); err != nil || counted != 1 {
		t.Fatalf("slots counted = %d (%v), want 1: only the run kept for the session that comes back", counted, err)
	}
	if claimRefused(t, store, 3) {
		t.Fatal("ClaimSlot(3) was refused for the number the held run recorded")
	}
	if stored.RedeployStop == nil || stored.Blocker == "" {
		t.Fatalf("the release changed the stop or the blocker: %#v, %q; want both kept for the take-up", stored.RedeployStop, stored.Blocker)
	}
}

// What status and the health observation say ends a run stopped for a restart
// agrees with what the take-up would accept. Over the run's own blocker, the
// item is claimed again, so a watching session and `yoyo run` are both named;
// over a status somebody else set, or a closed item, the take-up is refused,
// so neither is.
func TestTheRemedyForARunStoppedForARestartNamesOnlyAStepTheTakeUpAccepts(t *testing.T) {
	t.Parallel()
	grace := 30 * time.Minute
	stopped := testState(t, StatusRunning)
	stopped.WorkItemID = "yoyodyne-5wdx4"
	stopped.Phase = PhaseReviewing
	stopped.RedeployStop = &RedeployStop{At: time.Now().Add(-time.Hour), Phase: PhaseReviewing, BoundSeconds: 900, SessionID: "watch-before"}

	own := stopped
	own.Blocker = "The merge queue is switched on (execution.merge_queue), and this approved change is held rather than admitted to the queue for main."
	for _, status := range []string{"", "blocked", "in_progress"} {
		says := DeadRunRemedyFor(own, grace, status)
		for _, want := range []string{"the run's own", "claims the item again", "`yoyo run yoyodyne-5wdx4`", "holds no developer slot"} {
			if !strings.Contains(says, want) {
				t.Fatalf("remedy over the run's own blocker with the item reading %q = %q, want it to say %q", status, says, want)
			}
		}
		if strings.Contains(says, "still claimed") {
			t.Fatalf("remedy over the run's own blocker = %q, want no claim that the item is still claimed", says)
		}
	}

	for _, refused := range []struct {
		state  State
		status string
		want   string
	}{
		{stopped, "blocked", "reads blocked, and not by this run's own blocker"},
		{own, "closed", "is closed"},
		{stopped, "closed", "is closed"},
		{stopped, "deferred", "reads deferred"},
	} {
		says := DeadRunRemedyFor(refused.state, grace, refused.status)
		if strings.Contains(says, "`yoyo run") && !strings.Contains(says, "nor `yoyo run` continues") {
			t.Fatalf("remedy with the item reading %q = %q, want no `yoyo run` step offered, because the take-up would refuse it", refused.status, says)
		}
		if !strings.Contains(says, refused.want) || !strings.Contains(says, "development manager") {
			t.Fatalf("remedy with the item reading %q = %q, want it to say %q and who decides", refused.status, says, refused.want)
		}
	}

	// A status nobody could read leaves the remedy as it was.
	if DeadRunRemedyFor(stopped, grace, "") != DeadRunRemedy(stopped, grace) {
		t.Fatal("an unread status changed the remedy")
	}
	// A wait the watching session ends is not a take-up the status refuses.
	waiting := stopped
	waiting.DependencyPause = &DependencyPause{}
	if DeadRunRemedyFor(waiting, grace, "blocked") != DeadRunRemedy(waiting, grace) {
		t.Fatal("a run paused on its item's dependencies was told its take-up is refused")
	}
}
