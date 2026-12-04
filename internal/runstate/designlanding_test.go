package runstate

import (
	"context"
	"os"
	"testing"
	"time"
)

// A landing is kept once whoever reports it, leaves Pending for Delivered when
// a pass settles it, is not kept again after that, and a delivery older than
// DesignLandingKept is forgotten.
func TestDesignLandingsAreKeptOnceAndSettled(t *testing.T) {
	t.Parallel()

	store, err := NewStore(t.TempDir(), "example")
	if err != nil {
		t.Fatal(err)
	}
	landings := store.DesignLandings()
	if _, found, err := landings.Load(); err != nil || found {
		t.Fatalf("Load() before any landing = %v, %v; want no record", found, err)
	}
	ctx := context.Background()
	at := time.Date(2026, 12, 4, 8, 17, 0, 0, time.UTC)
	landing := DesignLanding{WriteID: "document-1.1", Document: "page-pass", Pieces: []string{"One folding control"}, LandedAt: at}
	for range 2 {
		if _, err := landings.Add(ctx, landing); err != nil {
			t.Fatalf("Add() error = %v", err)
		}
	}
	if _, err := landings.Add(ctx, DesignLanding{WriteID: "document-2.1", Document: "other", Pieces: []string{"A piece"}, LandedAt: at}); err != nil {
		t.Fatal(err)
	}
	record, _, err := landings.Load()
	if err != nil || len(record.Pending) != 2 {
		t.Fatalf("Load() = %+v (%v), want the two landings once each", record, err)
	}

	record, err = landings.Settle(ctx, []string{"document-1.1"}, at.Add(time.Hour))
	if err != nil || len(record.Pending) != 1 || record.Pending[0].WriteID != "document-2.1" || record.Delivered["document-1.1"].IsZero() {
		t.Fatalf("Settle() = %+v (%v), want the first delivered and the second still waiting", record, err)
	}
	if record, err = landings.Add(ctx, landing); err != nil || len(record.Pending) != 1 {
		t.Fatalf("Add() after delivery = %+v (%v), want it not kept again", record, err)
	}

	record, err = landings.Settle(ctx, nil, at.Add(DesignLandingKept+2*time.Hour))
	if err != nil || len(record.Delivered) != 0 {
		t.Fatalf("Settle() a month on = %+v (%v), want the old delivery forgotten", record, err)
	}
}

// A record that cannot be read is an error, never read as empty, because that
// would lose the landings waiting in it.
func TestAnUnreadableDesignLandingRecordIsAnError(t *testing.T) {
	t.Parallel()

	store, err := NewStore(t.TempDir(), "example")
	if err != nil {
		t.Fatal(err)
	}
	landings := store.DesignLandings()
	if _, err := landings.Add(context.Background(), DesignLanding{WriteID: "document-1.1", Document: "page-pass", Pieces: []string{"A piece"}, LandedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(landings.Path(), []byte(`{"schema_version":1,"unknown":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := landings.Load(); err == nil {
		t.Fatal("Load() of a record with an unknown field succeeded, want an error")
	}
}
