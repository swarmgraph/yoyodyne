package runstate

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The session holding the watch stamps when each pull begins beside its lock,
// keeping everything else its stamp says, and nothing but that session's own
// lease may write it.
func TestTheWatchHolderStampsEachPullAndNothingElseDoes(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	store := newTestWatchStore(t, root)
	lease, held, err := store.Lease(testWatchSessionID)
	if err != nil || !held {
		t.Fatalf("Lease() = %t, %v, want the session admitted", held, err)
	}
	taken, found, err := store.Holder()
	if err != nil || !found || taken.PulledAt != nil {
		t.Fatalf("Holder() = %#v, found %v, error %v, want a stamp with no pull before the first", taken, found, err)
	}

	first := time.Date(2026, 12, 13, 20, 34, 38, 0, time.FixedZone("PST", -8*60*60))
	second := first.Add(time.Minute)
	for _, pulled := range []time.Time{first, second} {
		if err := store.StampPull(lease, pulled); err != nil {
			t.Fatalf("StampPull(%s) error = %v", pulled, err)
		}
	}
	// Read as another process would read it.
	holder, found, err := newTestWatchStore(t, root).Holder()
	if err != nil || !found || holder.PulledAt == nil {
		t.Fatalf("Holder() = %#v, found %v, error %v, want the latest pull stamped", holder, found, err)
	}
	if !holder.PulledAt.Equal(second) || holder.PulledAt.Location() != time.UTC {
		t.Fatalf("pulled_at = %s, want the latest pull %s in UTC", holder.PulledAt, second.UTC())
	}
	if holder.SessionID != taken.SessionID || holder.PID != taken.PID || !holder.HeldAt.Equal(taken.HeldAt) || holder.Build != taken.Build {
		t.Fatalf("holder = %#v, want the session, process, held_at and build kept as %#v", holder, taken)
	}

	// No lease, and a lease on something other than this watch, write nothing.
	if err := store.StampPull(nil, second.Add(time.Minute)); err == nil {
		t.Fatal("StampPull(nil) error = nil, want a refusal")
	}
	other, held, err := TryLeasePath(filepath.Join(root, "other.lock"), "something else")
	if err != nil || !held {
		t.Fatalf("TryLeasePath() = %t, %v", held, err)
	}
	defer other.Release()
	if err := store.StampPull(other, second.Add(time.Minute)); err == nil {
		t.Fatal("StampPull(another lease) error = nil, want a refusal")
	}
	if again, _, _ := store.Holder(); !again.PulledAt.Equal(second) {
		t.Fatalf("pulled_at = %s after refused stamps, want %s unchanged", again.PulledAt, second)
	}

	// A lease let go of stamps nothing, and leaves no stamp behind.
	if err := lease.Release(); err != nil {
		t.Fatalf("Release() error = %v", err)
	}
	if err := store.StampPull(lease, second.Add(2*time.Minute)); err == nil {
		t.Fatal("StampPull() after release error = nil, want a refusal")
	}
	if _, err := os.Stat(filepath.Join(store.Root(), watchHolderFile)); !os.IsNotExist(err) {
		t.Fatalf("holder after a refused stamp on a released lease: %v, want none", err)
	}
}
