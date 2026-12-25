package runstate

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

func newTestMovingStore(t *testing.T) *MovingStore {
	t.Helper()
	store, err := NewMovingStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return store
}

var (
	movingCreator = MovingSupervisor{ProductID: "alpha", Process: 101}
	movingAt      = time.Date(2026, 12, 25, 18, 0, 0, 0, time.UTC)
)

// begin is the supervisor starting an attempt: draining, created by it now.
func begin(by MovingSupervisor) func(Moving, bool) Moving {
	return func(current Moving, _ bool) Moving {
		current.Phase = MovingDraining
		current.CreatedBy = by
		current.CreatedAt = movingAt
		current.DrainLimit = 2 * time.Hour
		current.ChildrenStopped = nil
		return current
	}
}

func TestMovingAbsentOrEndedWritesOnlyWhereNoAttemptStands(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := newTestMovingStore(t)

	written, wrote, err := store.Write(ctx, MovingAbsentOrEnded(), begin(movingCreator))
	if err != nil || !wrote {
		t.Fatalf("no file: wrote %v, %v; want the attempt begun", wrote, err)
	}
	if written.Phase != MovingDraining || written.CreatedBy != movingCreator {
		t.Fatalf("written = %+v", written)
	}
	// A second supervisor starting an attempt while one stands is refused,
	// and the record is the first one's.
	other := MovingSupervisor{ProductID: "beta", Process: 202}
	standing, wrote, err := store.Write(ctx, MovingAbsentOrEnded(), begin(other))
	if err != nil || wrote {
		t.Fatalf("a standing attempt: wrote %v, %v; want nothing written", wrote, err)
	}
	if standing.CreatedBy != movingCreator {
		t.Fatalf("the record names %+v, want the first creator", standing.CreatedBy)
	}

	// Once ended, the next attempt may begin, and what the ended one kept
	// about attempts that gave up is handed on.
	if _, err := os.Stat(store.Path()); err != nil {
		t.Fatal(err)
	}
	endWith(t, store, MovingEnded, 1)
	again, wrote, err := store.Write(ctx, MovingAbsentOrEnded(), func(current Moving, found bool) Moving {
		if !found || current.GaveUpInARow != 1 {
			t.Errorf("an ended record was handed as found %v with %d in a row, want found with 1", found, current.GaveUpInARow)
		}
		return begin(other)(current, found)
	})
	if err != nil || !wrote {
		t.Fatalf("an ended record: wrote %v, %v; want the next attempt begun", wrote, err)
	}
	if again.CreatedBy != other || again.GaveUpInARow != 1 || len(again.GaveUp) != 1 {
		t.Fatalf("the next attempt = %+v; want the other supervisor and the kept count", again)
	}
}

// endWith rewrites the record on disk in the given phase, as the supervisor's
// giving up will through Write in a later piece; here it stands in so the
// readers and the conditions can be tested against every phase.
func endWith(t *testing.T, store *MovingStore, phase MovingPhase, inARow int) {
	t.Helper()
	record := Moving{
		Phase: phase, CreatedBy: movingCreator, CreatedAt: movingAt, DrainLimit: 2 * time.Hour,
		GaveUp:       []MovingGaveUp{{At: movingAt.Add(2 * time.Hour), StillRunning: []string{"run-1"}}},
		GaveUpInARow: inARow, NextAttemptAt: movingAt.Add(8 * time.Hour),
	}
	encoded, err := encodeRecord("moving", record)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store.Path(), encoded, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestMovingStillNamingWritesOnlyWhileTheGoneSupervisorIsNamed(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := newTestMovingStore(t)
	taker := MovingSupervisor{ProductID: "beta", Process: 303}
	takeOver := func(current Moving, _ bool) Moving {
		current.CreatedBy = taker
		return current
	}

	// No file: there is nothing to take over.
	if _, wrote, err := store.Write(ctx, MovingStillNaming(movingCreator), takeOver); err != nil || wrote {
		t.Fatalf("no file: wrote %v, %v; want nothing written", wrote, err)
	}
	if _, _, err := store.Write(ctx, MovingAbsentOrEnded(), begin(movingCreator)); err != nil {
		t.Fatal(err)
	}
	// A condition naming a supervisor the file does not name does not hold.
	if _, wrote, err := store.Write(ctx, MovingStillNaming(MovingSupervisor{ProductID: "alpha", Process: 999}), takeOver); err != nil || wrote {
		t.Fatalf("another supervisor named: wrote %v, %v; want nothing written", wrote, err)
	}
	taken, wrote, err := store.Write(ctx, MovingStillNaming(movingCreator), takeOver)
	if err != nil || !wrote {
		t.Fatalf("the gone supervisor named: wrote %v, %v; want it taken over", wrote, err)
	}
	if taken.CreatedBy != taker || !taken.CreatedAt.Equal(movingAt) || taken.DrainLimit != 2*time.Hour {
		t.Fatalf("taken = %+v; want the taker named and the creation time and drain limit kept", taken)
	}
	// Two supervisors starting at once cannot both take it: the second finds
	// the file no longer names the one that is gone.
	if _, wrote, err := store.Write(ctx, MovingStillNaming(movingCreator), takeOver); err != nil || wrote {
		t.Fatalf("taken already: wrote %v, %v; want nothing written", wrote, err)
	}
	// Taking over may change nothing but the supervisor named.
	_, wrote, err = store.Write(ctx, MovingStillNaming(taker), func(current Moving, _ bool) Moving {
		current.CreatedBy = movingCreator
		current.CreatedAt = movingAt.Add(time.Hour)
		return current
	})
	if err == nil || wrote || !strings.Contains(err.Error(), "only the supervisor") {
		t.Fatalf("a take-over restarting the clock: wrote %v, %v; want it refused", wrote, err)
	}
	// An ended file is no attempt to take over.
	endWith(t, store, MovingEnded, 1)
	if _, wrote, err := store.Write(ctx, MovingStillNaming(movingCreator), takeOver); err != nil || wrote {
		t.Fatalf("ended: wrote %v, %v; want nothing written", wrote, err)
	}
}

func TestMovingInStoppingWritesOnlyInThePhaseStopping(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := newTestMovingStore(t)
	stopped := func(product domain.ProductID) func(Moving, bool) Moving {
		return func(current Moving, _ bool) Moving {
			current.ChildrenStopped = append(current.ChildrenStopped, product)
			return current
		}
	}
	if _, wrote, err := store.Write(ctx, MovingInStopping(), stopped("alpha")); err != nil || wrote {
		t.Fatalf("no file: wrote %v, %v; want nothing written", wrote, err)
	}
	if _, _, err := store.Write(ctx, MovingAbsentOrEnded(), begin(movingCreator)); err != nil {
		t.Fatal(err)
	}
	if _, wrote, err := store.Write(ctx, MovingInStopping(), stopped("alpha")); err != nil || wrote {
		t.Fatalf("draining: wrote %v, %v; want nothing written", wrote, err)
	}
	endWith(t, store, MovingStopping, 0)
	if _, wrote, err := store.Write(ctx, MovingInStopping(), stopped("alpha")); err != nil || !wrote {
		t.Fatalf("stopping: wrote %v, %v; want the product recorded", wrote, err)
	}
	after, wrote, err := store.Write(ctx, MovingInStopping(), stopped("beta"))
	if err != nil || !wrote {
		t.Fatalf("stopping, second product: wrote %v, %v", wrote, err)
	}
	if len(after.ChildrenStopped) != 2 {
		t.Fatalf("children stopped = %v, want both products", after.ChildrenStopped)
	}
}

func TestMovingWriteRefusesARecordNoReaderCouldActOn(t *testing.T) {
	t.Parallel()
	store := newTestMovingStore(t)
	_, wrote, err := store.Write(context.Background(), MovingAbsentOrEnded(), func(current Moving, _ bool) Moving {
		current.Phase = "packing"
		return current
	})
	if err == nil || wrote {
		t.Fatalf("an invalid record: wrote %v, %v; want it refused", wrote, err)
	}
	if _, statErr := os.Stat(store.Path()); !os.IsNotExist(statErr) {
		t.Fatalf("an invalid record left a file: %v", statErr)
	}
}

func TestMovingUnderwayReadsEndedExactlyAsNoFile(t *testing.T) {
	t.Parallel()
	store := newTestMovingStore(t)
	if _, underway, err := store.Underway(); err != nil || underway {
		t.Fatalf("no file: underway %v, %v", underway, err)
	}
	for _, phase := range []MovingPhase{MovingDraining, MovingStopping, MovingMoving} {
		endWith(t, store, phase, 0)
		moving, underway, err := store.Underway()
		if err != nil || !underway || moving.Phase != phase {
			t.Fatalf("%s: underway %v, %+v, %v; want it under way", phase, underway, moving, err)
		}
		if !strings.Contains(moving.Says(), MovingReason) {
			t.Fatalf("%s says %q, want the reason", phase, moving.Says())
		}
	}
	endWith(t, store, MovingEnded, 2)
	if moving, underway, err := store.Underway(); err != nil || underway || moving.Phase != "" {
		t.Fatalf("ended: underway %v, %+v, %v; want it read as no file", underway, moving, err)
	}
	// A record nobody can read is never read as nothing under way.
	if err := os.WriteFile(store.Path(), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, underway, err := store.Underway(); err == nil || underway {
		t.Fatalf("unreadable: underway %v, %v; want an error", underway, err)
	}
	var nothing *MovingStore
	if _, underway, err := nothing.Underway(); err != nil || underway {
		t.Fatalf("no store: underway %v, %v", underway, err)
	}
	if filepath.Base(store.Path()) != MovingFileName {
		t.Fatalf("path = %s", store.Path())
	}
}

func TestMovingStillCarriedByWritesOnlyForTheSupervisorCarryingTheAttempt(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := newTestMovingStore(t)
	phase := func(to MovingPhase) func(Moving, bool) Moving {
		return func(current Moving, _ bool) Moving {
			current.Phase = to
			return current
		}
	}

	// No file: there is no attempt to carry.
	if _, wrote, err := store.Write(ctx, MovingStillCarriedBy(movingCreator), phase(MovingStopping)); err != nil || wrote {
		t.Fatalf("no file: wrote %v, %v; want nothing written", wrote, err)
	}
	if _, _, err := store.Write(ctx, MovingAbsentOrEnded(), begin(movingCreator)); err != nil {
		t.Fatal(err)
	}
	// Another supervisor does not carry it.
	other := MovingSupervisor{ProductID: "beta", Process: 202}
	if _, wrote, err := store.Write(ctx, MovingStillCarriedBy(other), phase(MovingStopping)); err != nil || wrote {
		t.Fatalf("another supervisor: wrote %v, %v; want nothing written", wrote, err)
	}
	// The carrier sets stopping, then moving, then marks the attempt ended.
	for _, to := range []MovingPhase{MovingStopping, MovingMoving, MovingEnded} {
		written, wrote, err := store.Write(ctx, MovingStillCarriedBy(movingCreator), phase(to))
		if err != nil || !wrote || written.Phase != to {
			t.Fatalf("set %s: wrote %v, %+v, %v; want it written", to, wrote, written, err)
		}
	}
	// An ended attempt is carried by nobody.
	if _, wrote, err := store.Write(ctx, MovingStillCarriedBy(movingCreator), phase(MovingDraining)); err != nil || wrote {
		t.Fatalf("ended: wrote %v, %v; want nothing written", wrote, err)
	}

	// After a take-over, the supervisor that began the attempt carries it no
	// longer, and cannot give it up; the one that took it over can.
	if _, _, err := store.Write(ctx, MovingAbsentOrEnded(), begin(movingCreator)); err != nil {
		t.Fatal(err)
	}
	if _, wrote, err := store.Write(ctx, MovingStillNaming(movingCreator), func(current Moving, _ bool) Moving {
		current.CreatedBy = other
		return current
	}); err != nil || !wrote {
		t.Fatalf("take over: wrote %v, %v", wrote, err)
	}
	if _, wrote, err := store.Write(ctx, MovingStillCarriedBy(movingCreator), phase(MovingEnded)); err != nil || wrote {
		t.Fatalf("after a take-over, the first supervisor: wrote %v, %v; want it refused", wrote, err)
	}
	if _, wrote, err := store.Write(ctx, MovingStillCarriedBy(other), phase(MovingStopping)); err != nil || !wrote {
		t.Fatalf("after a take-over, the taker: wrote %v, %v; want it written", wrote, err)
	}
	// Carrying an attempt is not a way to rename the supervisor it names.
	_, wrote, err := store.Write(ctx, MovingStillCarriedBy(other), func(current Moving, _ bool) Moving {
		current.CreatedBy = movingCreator
		return current
	})
	if err == nil || wrote {
		t.Fatalf("renaming under the carrier's condition: wrote %v, %v; want it refused", wrote, err)
	}
}
