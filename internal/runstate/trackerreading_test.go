package runstate

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/goal"
)

func newTrackerReadingStore(t *testing.T) *TrackerReadingStore {
	t.Helper()
	store, err := NewTrackerReadingStore(t.TempDir(), domain.ProductID("yoyodyne"))
	if err != nil {
		t.Fatal(err)
	}
	return store
}

// A reading begun within the freshness asked for is handed over as it was
// kept, failures and all; an older one is made again.
func TestASharedTrackerReadingIsHandedOverWhileFresh(t *testing.T) {
	t.Parallel()
	store := newTrackerReadingStore(t)
	clock := time.Date(2026, 10, 19, 20, 0, 0, 0, time.UTC)
	store.now = func() time.Time { return clock }
	reads := 0
	read := func(*TrackerReading) (TrackerReading, bool) {
		reads++
		return TrackerReading{
			Every:        []beads.WorkItem{{ID: "yoyodyne-1", Status: "open"}},
			ReadyFailure: "bd ready did not answer within its 30s bound",
		}, true
	}

	first, err := store.Share(context.Background(), 10*time.Second, read)
	if err != nil || reads != 1 || !first.StartedAt.Equal(clock) {
		t.Fatalf("first reading = %+v, %v after %d read(s); want one made now", first, err, reads)
	}
	clock = clock.Add(9 * time.Second)
	again, err := store.Share(context.Background(), 10*time.Second, read)
	if err != nil || reads != 1 {
		t.Fatalf("reading 9s later = %v after %d read(s); want the kept one", err, reads)
	}
	if len(again.Every) != 1 || again.Every[0].ID != "yoyodyne-1" || again.ReadyFailure != first.ReadyFailure {
		t.Fatalf("kept reading = %+v; want what was read, the failure included", again)
	}
	clock = clock.Add(2 * time.Second)
	if _, err := store.Share(context.Background(), 10*time.Second, read); err != nil || reads != 2 {
		t.Fatalf("reading 11s after the first = %v after %d read(s); want a new one", err, reads)
	}
}

// A reading that has to be made again is handed the one kept before it, however
// old, with what it carries forward, so it can list only what may have changed;
// where nothing is kept it is handed nothing.
func TestAStaleTrackerReadingIsHandedToTheOneMadeAfterIt(t *testing.T) {
	t.Parallel()
	store := newTrackerReadingStore(t)
	clock := time.Date(2026, 10, 24, 19, 13, 0, 0, time.UTC)
	store.now = func() time.Time { return clock }
	var handed []*TrackerReading
	read := func(kept *TrackerReading) (TrackerReading, bool) {
		handed = append(handed, kept)
		return TrackerReading{
			Every:    []beads.WorkItem{{ID: "yoyodyne-1", Status: "closed"}},
			WholeAt:  clock,
			ClosedAt: clock,
		}, true
	}
	if _, err := store.Share(context.Background(), 10*time.Second, read); err != nil {
		t.Fatal(err)
	}
	first := clock
	clock = clock.Add(time.Hour)
	if _, err := store.Share(context.Background(), 10*time.Second, read); err != nil {
		t.Fatal(err)
	}
	if len(handed) != 2 || handed[0] != nil {
		t.Fatalf("handed = %+v; want nothing for the first reading", handed)
	}
	kept := handed[1]
	if kept == nil || !kept.StartedAt.Equal(first) || !kept.WholeAt.Equal(first) || !kept.ClosedAt.Equal(first) ||
		len(kept.Every) != 1 || kept.Every[0].Status != "closed" {
		t.Fatalf("second reading was handed %+v; want the hour-old reading whole", kept)
	}
}

// A reading its own caller abandoned is handed to that caller and kept for
// nobody else.
func TestAnAbandonedTrackerReadingIsNotKept(t *testing.T) {
	t.Parallel()
	store := newTrackerReadingStore(t)
	reads := 0
	read := func(keep bool) func(*TrackerReading) (TrackerReading, bool) {
		return func(*TrackerReading) (TrackerReading, bool) {
			reads++
			return TrackerReading{EveryFailure: "context canceled"}, keep
		}
	}
	if reading, err := store.Share(context.Background(), time.Minute, read(false)); err != nil || reading.EveryFailure != "context canceled" {
		t.Fatalf("abandoned reading = %+v, %v; want it handed to its caller", reading, err)
	}
	if _, err := store.Share(context.Background(), time.Minute, read(true)); err != nil || reads != 2 {
		t.Fatalf("reading after an abandoned one = %v after %d read(s); want a new one", err, reads)
	}
}

// A caller that arrives while a reading is being made waits for it and is
// handed it, rather than reading the tracker behind it: the reading began no
// earlier than the caller asked, so it holds every write finished before the
// ask even where no age at all is allowed.
func TestACallerQueuedBehindAReadingIsHandedIt(t *testing.T) {
	t.Parallel()
	store := newTrackerReadingStore(t)
	// Both callers ask at the moment the reading begins.
	clock := time.Date(2026, 10, 19, 20, 0, 0, 0, time.UTC)
	store.now = func() time.Time { return clock }
	var mu sync.Mutex
	reads := 0
	making, release := make(chan struct{}), make(chan struct{})
	read := func(*TrackerReading) (TrackerReading, bool) {
		mu.Lock()
		reads++
		first := reads == 1
		mu.Unlock()
		if first {
			close(making)
			<-release
		}
		return TrackerReading{Every: []beads.WorkItem{{ID: "yoyodyne-1"}}}, true
	}
	done := make(chan error, 2)
	go func() {
		_, err := store.Share(context.Background(), 0, read)
		done <- err
	}()
	<-making
	go func() {
		reading, err := store.Share(context.Background(), 0, read)
		if err == nil && (len(reading.Every) != 1 || reading.Every[0].ID != "yoyodyne-1") {
			err = errors.New("the queued caller was not handed the reading")
		}
		done <- err
	}()
	time.Sleep(20 * time.Millisecond)
	close(release)
	for range 2 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if reads != 1 {
		t.Fatalf("reads = %d; want the queued caller handed the reading it waited for", reads)
	}
}

// A caller whose wait for the lock ends is told so and reads nothing.
func TestAWaitForTheSharedReadingEndsWithItsContext(t *testing.T) {
	t.Parallel()
	store := newTrackerReadingStore(t)
	holding, release, held := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(held)
		_, _ = store.Share(context.Background(), 0, func(*TrackerReading) (TrackerReading, bool) {
			close(holding)
			<-release
			return TrackerReading{}, true
		})
	}()
	<-holding
	// The holder keeps its reading once it is let go, so the test waits for it
	// to finish writing before its directory is removed.
	defer func() {
		close(release)
		<-held
	}()
	waiting, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	read := false
	_, err := store.Share(waiting, time.Minute, func(*TrackerReading) (TrackerReading, bool) { read = true; return TrackerReading{}, true })
	if err == nil || read {
		t.Fatalf("a wait that ended = %v, read = %v; want it refused without reading", err, read)
	}
}

// What a kept reading carries is every field a listing decoded, so a status
// reading answered from it says what one answered from the tracker says.
func TestASharedTrackerReadingKeepsEveryFieldOfAnItem(t *testing.T) {
	t.Parallel()
	store := newTrackerReadingStore(t)
	at := time.Date(2026, 10, 19, 20, 0, 0, 0, time.UTC)
	item := beads.WorkItem{
		RelevantGoals:      []string{"v1-goals#1"},
		SchedulingWait:     &beads.SchedulingWait{Class: "capacity", Reason: "no slot", FirstPassedOver: at, ReasonSince: at},
		ID:                 "yoyodyne-1",
		Title:              "Title",
		Description:        "Description",
		Design:             "Design",
		AcceptanceCriteria: "Criteria",
		Notes:              "Goal served: something",
		Status:             "open",
		Priority:           1,
		IssueType:          "task",
		Assignee:           "someone",
		Parent:             "yoyodyne",
		Dependencies:       []beads.Dependency{{IssueID: "yoyodyne-1", ID: "yoyodyne-2", Type: "blocks", Status: "open", Title: "Other", CreatedAt: at}},
		CreatedAt:          at,
		ClosedAt:           at.Add(time.Hour),
		CloseReason:        "landed",
		Cost:               &beads.Cost{TotalUSD: 1.5, Runs: 2, UnknownRuns: 1},
		GoalWitness:        goal.Witness{Recorded: true, Statement: "something"},
		Labels:             []string{"reliability"},
		Landing:            "document@2026-10-19",
	}
	if _, err := store.Share(context.Background(), time.Minute, func(*TrackerReading) (TrackerReading, bool) {
		return TrackerReading{Every: []beads.WorkItem{item}, Ready: []beads.WorkItem{item}}, true
	}); err != nil {
		t.Fatal(err)
	}
	kept, err := store.read()
	if err != nil {
		t.Fatal(err)
	}
	want, _ := json.Marshal(item)
	for _, got := range [][]beads.WorkItem{kept.Every, kept.Ready} {
		if len(got) != 1 {
			t.Fatalf("kept = %+v", got)
		}
		encoded, _ := json.Marshal(got[0])
		if string(encoded) != string(want) {
			t.Fatalf("kept item = %s\nwant %s", encoded, want)
		}
	}
}

// A listing that succeeded is stamped with the reading's start as the time it
// was taken; one that failed keeps whatever time the reading gave the listing
// carried in its place, and with none carries no listing at all.
func TestATrackerReadingSaysWhenEachListingItCarriesWasTaken(t *testing.T) {
	t.Parallel()
	store := newTrackerReadingStore(t)
	good := time.Date(2026, 11, 4, 9, 0, 0, 0, time.UTC)
	clock := good
	store.now = func() time.Time { return clock }
	first, err := store.Share(context.Background(), time.Minute, func(*TrackerReading) (TrackerReading, bool) {
		return TrackerReading{Every: []beads.WorkItem{{ID: "yoyodyne-1", Status: "open"}}, ReadyFailure: "bd ready timed out"}, true
	})
	if err != nil {
		t.Fatal(err)
	}
	if at, ok := first.CarriesEvery(); !ok || !at.Equal(good) || !first.EveryAt.Equal(good) {
		t.Fatalf("a listing that succeeded is carried as taken at %s (%v, every_at %s); want %s", at, ok, first.EveryAt, good)
	}
	if _, ok := first.CarriesReady(); ok || !first.ReadyAt.IsZero() {
		t.Fatalf("a readiness query that failed with nothing kept is carried as a listing (ready_at %s)", first.ReadyAt)
	}

	clock = clock.Add(2 * time.Minute)
	second, err := store.Share(context.Background(), time.Minute, func(kept *TrackerReading) (TrackerReading, bool) {
		return TrackerReading{Every: kept.Every, EveryAt: kept.EveryAt, EveryFailure: "bd list timed out"}, true
	})
	if err != nil {
		t.Fatal(err)
	}
	if at, ok := second.CarriesEvery(); !ok || !at.Equal(good) || !second.StartedAt.Equal(clock) {
		t.Fatalf("a failed listing carrying the last good one is carried as taken at %s (%v), started %s; want %s, started %s", at, ok, second.StartedAt, good, clock)
	}

	// A reading kept before the times were recorded carries its own listing as
	// taken when it began.
	if at, ok := (TrackerReading{StartedAt: good}).CarriesEvery(); !ok || !at.Equal(good) {
		t.Fatalf("a reading with no every_at is carried as taken at %s (%v); want %s", at, ok, good)
	}
}

// The document keeps an item's notes once and a ready item once: the plain
// notes are derived from the framed ones and the ready listing from the
// listing of every item when it is read, and what is read back is what was
// kept. A ready item that differs from its copy among every item is kept whole,
// and a document written before this, which keeps both whole, still reads.
func TestASharedTrackerReadingKeepsNotesAndReadyItemsOnce(t *testing.T) {
	t.Parallel()
	store := newTrackerReadingStore(t)
	framed := beads.FrameNote("Goal served: something") + beads.FrameNote("a second note")
	first := beads.WorkItem{ID: "yoyodyne-1", Status: "open", Notes: beads.PlainNotes(framed), FramedNotes: framed, Labels: []string{"a"}}
	second := beads.WorkItem{ID: "yoyodyne-2", Status: "open", Notes: "plain notes only"}
	closed := beads.WorkItem{ID: "yoyodyne-3", Status: "closed", Notes: beads.PlainNotes(framed), FramedNotes: framed}
	readings := []TrackerReading{
		{Every: []beads.WorkItem{first, second, closed}, Ready: []beads.WorkItem{second, first}},
		{Every: []beads.WorkItem{first, second}, Ready: []beads.WorkItem{{ID: "yoyodyne-2", Status: "open", Notes: "as ready lists it"}}},
	}
	if err := os.MkdirAll(filepath.Dir(store.Path()), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, reading := range readings {
		reading.SchemaVersion, reading.ProductID = TrackerReadingSchemaVersion, "yoyodyne"
		if err := store.write(reading); err != nil {
			t.Fatal(err)
		}
		kept, err := store.read()
		if err != nil {
			t.Fatal(err)
		}
		kept = wholeReading(kept)
		for name, pair := range map[string][2][]beads.WorkItem{"every": {kept.Every, reading.Every}, "ready": {kept.Ready, reading.Ready}} {
			got, _ := json.Marshal(pair[0])
			want, _ := json.Marshal(pair[1])
			if string(got) != string(want) {
				t.Fatalf("%s read back as %s\nwant %s", name, got, want)
			}
		}
	}
	encoded, err := os.ReadFile(store.Path())
	if err != nil {
		t.Fatal(err)
	}
	var stored TrackerReading
	if err := json.Unmarshal(encoded, &stored); err != nil {
		t.Fatal(err)
	}
	if stored.Every[0].Notes != "" || stored.Every[0].FramedNotes != framed || len(stored.Ready) != 1 || len(stored.ReadyIDs) != 0 {
		t.Fatalf("stored = %+v", stored)
	}

	whole := TrackerReading{SchemaVersion: 1, ProductID: "yoyodyne", Every: []beads.WorkItem{first}, Ready: []beads.WorkItem{first}}
	old, err := json.Marshal(whole)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store.Path(), old, 0o600); err != nil {
		t.Fatal(err)
	}
	kept, err := store.read()
	if err != nil || len(kept.Ready) != 1 || kept.Ready[0].Notes != first.Notes || kept.SchemaVersion != TrackerReadingSchemaVersion {
		t.Fatalf("a document of version 1 read as %+v, %v", kept, err)
	}
}
