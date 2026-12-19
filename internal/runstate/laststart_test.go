package runstate

import (
	"testing"
	"time"
)

// The latest run start at or after a moment is read from the index: none
// before any run starts there, and the latest of those that did.
func TestLastRunStartedSinceReadsTheIndex(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	base := time.Date(2026, 8, 14, 12, 0, 0, 0, time.UTC)
	earlier := testState(t, StatusSucceeded)
	earlier.WorkItemID = "yoyodyne-earlier"
	if err := store.Create(earlier); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if got, err := store.LastRunStartedSince(base.Add(time.Minute)); err != nil || !got.IsZero() {
		t.Fatalf("LastRunStartedSince() = %v, %v, want none after the only run's start", got, err)
	}
	later := testState(t, StatusRunning)
	later.WorkItemID = "yoyodyne-later"
	later.StartedAt = base.Add(time.Hour)
	later.UpdatedAt = later.StartedAt
	if err := store.Create(later); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if got, err := store.LastRunStartedSince(base.Add(time.Minute)); err != nil || !got.Equal(later.StartedAt) {
		t.Fatalf("LastRunStartedSince() = %v, %v, want the later run's start", got, err)
	}
	if got, err := store.LastRunStartedSince(base); err != nil || !got.Equal(later.StartedAt) {
		t.Fatalf("LastRunStartedSince() = %v, %v, want the latest start of the two", got, err)
	}
}
