//go:build darwin || dragonfly || freebsd || illumos || linux || netbsd || openbsd

package runstate

import (
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// An ask given a time in line waits its ordinary turn, behind work that goes
// ahead of it, and once that time is up it is the next given a place, ahead of
// the same work. It is never given a place while none is free.
func TestAnAskGoesNextOnceItHasWaitedItsTimeInLine(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name      string
		nextAfter time.Duration
		first     string
	}{
		{"its time is not up", time.Hour, "run-c"},
		{"its time is up", time.Nanosecond, "run-b"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			store := newHeavyCheckStoreForTest(t)
			holder := acquireSoon(t, store, totalAsk("run-a", "make race", 1, 1, domain.HeavyCheckOrdinary))
			ask := totalAsk("run-b", "release", 1, 1, domain.HeavyCheckOrdinary)
			ask.NextAfter = test.nextAfter
			release, releaseWaiting, releaseFailed := acquireLater(store, ask)
			expectWaiting(t, releaseWaiting, releaseFailed)
			repair, repairWaiting, repairFailed := acquireLater(store, totalAsk("run-c", "make race", 1, 1, domain.HeavyCheckForPreservedWork))
			expectWaiting(t, repairWaiting, repairFailed)
			expectStillWaiting(t, release, releaseFailed)
			finishAll(t, holder)

			next, nextFailed, last, lastFailed := release, releaseFailed, repair, repairFailed
			if test.first == "run-c" {
				next, nextFailed, last, lastFailed = repair, repairFailed, release, releaseFailed
			}
			granted := expectGranted(t, next, nextFailed)
			if granted.Permit.RunID != test.first {
				t.Fatalf("granted %s first, want %s", granted.Permit.RunID, test.first)
			}
			expectStillWaiting(t, last, lastFailed)
			finishAll(t, granted)
			finishAll(t, expectGranted(t, last, lastFailed))
		})
	}
}
