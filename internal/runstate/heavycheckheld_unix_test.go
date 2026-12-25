//go:build unix

package runstate

import (
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// While the hold on new work for low disk space stands, no place is given,
// a landing's included, though places are free: the permit keeps waiting with
// the hold written on it. A permit held back so keeps no other product's check
// waiting behind it, and once the hold lifts the held permit is granted.
func TestNoPlaceIsGivenWhileANewWorkHoldStands(t *testing.T) {
	t.Parallel()
	store := newHeavyCheckStoreForTest(t)

	var lifted atomic.Bool
	held := func() string {
		if lifted.Load() {
			return ""
		}
		return "new work is held for low disk space"
	}
	landing := heavyAsk("run-a", "make race", 2, domain.HeavyCheckForLanding)
	landing.Held = held
	granted, waiting, failed := acquireLater(store, landing)
	waited := expectWaiting(t, waiting, failed)
	expectStillWaiting(t, granted, failed)
	if stored, ok := recordOf(t, store).Permit(waited.ID); !ok || stored.State != HeavyCheckWaiting || !strings.Contains(stored.HeldBy, "low disk space") {
		t.Fatalf("waiting permit = %#v, want it waiting with the hold written on it", stored)
	}

	// Another product's check of the same name, asked after it, is not held
	// behind the held permit.
	other := heavyAsk("run-b", "make race", 2, domain.HeavyCheckOrdinary)
	other.Product = "other"
	second := acquireSoon(t, store, other)
	command := launchHeld(t, second, "exit 0")
	_ = command.Wait()
	if _, err := second.Finish("succeeded, exit code 0"); err != nil {
		t.Fatal(err)
	}

	lifted.Store(true)
	first := expectGranted(t, granted, failed)
	if first.Permit.ID != waited.ID || first.Permit.HeldBy != "" {
		t.Fatalf("granted permit = %#v, want the held permit granted with the hold cleared once it lifted", first.Permit)
	}
	command = launchHeld(t, first, "exit 0")
	_ = command.Wait()
	if _, err := first.Finish("succeeded, exit code 0"); err != nil {
		t.Fatal(err)
	}
}
