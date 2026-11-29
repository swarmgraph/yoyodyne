package runstate

// The merge queue's review of a run's change is priced into the run and its
// work item: wholly for a candidate of one entry, a third each for a candidate
// of three, and as a floor where the review's cost cannot be read.

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// queuedRun records a finished run for item whose developer invocation cost
// developerUSD.
func queuedRun(t *testing.T, store *Store, runID, item string, developerUSD float64, admitted *MergeQueueAdmissionRecord) State {
	t.Helper()
	state := testState(t, StatusSucceeded)
	if runID != "" {
		state.RunID = runID
	}
	state.WorkItemID = item
	state.ProviderSessionID = "session-developer"
	state.MergeQueue = admitted
	if err := store.Create(state); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	appendRoleCostEvents(t, store, state.RunID, 1, execution.EventRunCompleted, domain.RoleDeveloper, developerUSD)
	return state
}

// appendQueueReview records the reviewer's terminal in a generation's own
// event log, as the queue's review records it. A nil cost is a terminal whose
// provider reported none.
func appendQueueReview(t *testing.T, queues *MergeQueueStore, generation MergeQueueGeneration, cost *float64) {
	t.Helper()
	payload := map[string]any{"role": string(domain.RoleReviewer), "session_id": "session-reviewer"}
	if cost != nil {
		payload["total_cost_usd"] = *cost
	}
	event, err := execution.NewEvent(generation.EventStream(), 1, time.Date(2026, 10, 8, 9, 3, 0, 0, time.UTC), execution.EventRunCompleted, "claude-code", payload)
	if err != nil {
		t.Fatalf("NewEvent() error = %v", err)
	}
	if err := queues.AppendEvent(event); err != nil {
		t.Fatalf("AppendEvent() error = %v", err)
	}
}

// oneEntryGeneration admits a change and records generation 1 of it the way a
// generation was recorded before it listed its entries: naming no run.
func oneEntryGeneration(t *testing.T, queues *MergeQueueStore, item string) (MergeQueueEntry, MergeQueueGeneration) {
	t.Helper()
	admission := testAdmission(t, mainQueue)
	admission.WorkItemID = item
	entry, _, err := queues.Admit(context.Background(), admission)
	if err != nil {
		t.Fatalf("Admit() error = %v", err)
	}
	generation := testGeneration(t, 1)
	generation.EntryID, generation.EntryOrder = entry.EntryID, entry.Order
	generation = withEvidence(generation)
	if err := queues.RecordGeneration(workerLease(t, queues, mainQueue), mainQueue, generation); err != nil {
		t.Fatalf("RecordGeneration() = %v", err)
	}
	return entry, generation
}

func usd(amount float64) *float64 { return &amount }

// admittedAs is the record a run keeps of its change's admission to the main
// queue as entry.
func admittedAs(entry MergeQueueCandidateEntry) *MergeQueueAdmissionRecord {
	return &MergeQueueAdmissionRecord{
		EntryID: entry.EntryID, Order: entry.EntryOrder, Repository: mainQueue.Repository, TargetBranch: mainQueue.TargetBranch,
		Mode: MergeQueueHarness, ApprovedHead: strings.Repeat("a", 40), AdmittedAt: time.Date(2026, 10, 8, 9, 0, 0, 0, time.UTC),
	}
}

func TestTheQueuesReviewOfARunsChangeIsPartOfTheRunsPrice(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	store, err := NewStore(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	queues := newMergeQueueStore(t, root)
	entry, generation := oneEntryGeneration(t, queues, "yoyodyne-ifd.335")
	admitted := entry.AdmissionRecord()
	state := queuedRun(t, store, entry.RunID, "yoyodyne-ifd.335", 2.0, &admitted)
	appendQueueReview(t, queues, generation, usd(0.6))

	price, err := store.Price("yoyodyne-ifd.335")
	if err != nil {
		t.Fatalf("Price() error = %v", err)
	}
	if len(price.Runs) != 1 || !price.Priced() {
		t.Fatalf("Price() = %#v, want one run priced in full", price)
	}
	run := price.Runs[0]
	if !nearShare(run.CostUSD, 2.6) || run.Invocations != 2 {
		t.Fatalf("the run is priced at %v over %d invocations, want 2.60 over two: the developer's and the queue's review", run.CostUSD, run.Invocations)
	}
	if !nearShare(run.Phases.Review.CostUSD, 0.6) || run.Phases.Review.Invocations != 1 {
		t.Fatalf("the run's review phase = %#v, want the queue's review of 0.60", run.Phases.Review)
	}
	if !nearShare(price.TotalUSD, 2.6) {
		t.Fatalf("the item's total = %v, want 2.60", price.TotalUSD)
	}
	// One run asked for alone is priced the same way.
	alone, err := store.PriceRun(state.RunID)
	if err != nil || !nearShare(alone.CostUSD, 2.6) {
		t.Fatalf("PriceRun() = %v, %v; want 2.60", alone.CostUSD, err)
	}
	// Another item's price is untouched by it.
	queuedRun(t, store, "", "yoyodyne-ifd.41", 1.0, nil)
	other, err := store.Price("yoyodyne-ifd.41")
	if err != nil || !nearShare(other.TotalUSD, 1.0) {
		t.Fatalf("another item's price = %v, %v; want 1.00", other.TotalUSD, err)
	}
}

func TestACandidateOfThreeEntriesChargesItsReviewAThirdToEachRun(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	store, err := NewStore(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	queues := newMergeQueueStore(t, root)
	generation := threeEntryGeneration(t)
	if err := queues.RecordGeneration(workerLease(t, queues, mainQueue), mainQueue, generation); err != nil {
		t.Fatalf("RecordGeneration() = %v", err)
	}
	for _, entry := range generation.Entries {
		queuedRun(t, store, entry.RunID, entry.WorkItemID, 1.0, admittedAs(entry))
	}
	appendQueueReview(t, queues, generation, usd(0.9))

	prices, err := store.Prices()
	if err != nil {
		t.Fatalf("Prices() error = %v", err)
	}
	if len(prices) != 3 {
		t.Fatalf("Prices() priced %d items, want 3", len(prices))
	}
	total := 0.0
	for _, price := range prices {
		if len(price.Runs) != 1 || !price.Priced() {
			t.Fatalf("item %s = %#v, want one run priced in full", price.WorkItemID, price)
		}
		run := price.Runs[0]
		if !nearShare(run.CostUSD, 1.3) || !nearShare(run.Phases.Review.CostUSD, 0.3) || run.Phases.Review.Invocations != 1 {
			t.Fatalf("item %s's run = %v with review %#v, want 1.30 with a third of the 0.90 review", price.WorkItemID, run.CostUSD, run.Phases.Review)
		}
		total += price.TotalUSD
	}
	// The three shares add back up to the review once, in full.
	if !nearShare(total, 3.9) {
		t.Fatalf("the items add up to %v, want 3.90", total)
	}
	// The shares follow what the log holds: a later line is read, not a kept
	// figure from before it was written.
	extra := 0.3
	event, err := execution.NewEvent(generation.EventStream(), 2, time.Date(2026, 10, 8, 9, 4, 0, 0, time.UTC), execution.EventRunCompleted, "claude-code",
		map[string]any{"role": string(domain.RoleReviewer), "session_id": "session-reviewer-2", "total_cost_usd": extra})
	if err != nil {
		t.Fatal(err)
	}
	if err := queues.AppendEvent(event); err != nil {
		t.Fatal(err)
	}
	price, err := store.Price(generation.Entries[1].WorkItemID)
	if err != nil || !nearShare(price.TotalUSD, 1.4) {
		t.Fatalf("after a second review the second item = %v, %v; want 1.40", price.TotalUSD, err)
	}
}

func TestAQueueReviewWhoseCostIsUnknownIsNeverPricedAsNothing(t *testing.T) {
	t.Parallel()

	t.Run("the provider reported no cost", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		store, err := NewStore(root, "yoyodyne")
		if err != nil {
			t.Fatal(err)
		}
		queues := newMergeQueueStore(t, root)
		entry, generation := oneEntryGeneration(t, queues, "yoyodyne-ifd.335")
		admitted := entry.AdmissionRecord()
		queuedRun(t, store, entry.RunID, "yoyodyne-ifd.335", 2.0, &admitted)
		appendQueueReview(t, queues, generation, nil)

		price, err := store.Price("yoyodyne-ifd.335")
		if err != nil || len(price.Runs) != 1 {
			t.Fatalf("Price() = %#v, %v", price, err)
		}
		run := price.Runs[0]
		if run.Tokens.NoCost != 1 || run.Phases.Review.Invocations != 1 {
			t.Fatalf("the run counts %d invocations with no cost reported and review %#v, want the queue's review as one", run.Tokens.NoCost, run.Phases.Review)
		}
		if text := run.Tokens.CostText(run.CostUSD); !strings.Contains(text, "no cost reported for 1 turn") {
			t.Fatalf("the run's cost reads %q, want it to say one turn reported no cost", text)
		}
	})

	t.Run("the review's log is gone", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		store, err := NewStore(root, "yoyodyne")
		if err != nil {
			t.Fatal(err)
		}
		queues := newMergeQueueStore(t, root)
		entry, _ := oneEntryGeneration(t, queues, "yoyodyne-ifd.335")
		admitted := entry.AdmissionRecord()
		queuedRun(t, store, entry.RunID, "yoyodyne-ifd.335", 2.0, &admitted)

		price, err := store.Price("yoyodyne-ifd.335")
		if err != nil || len(price.Runs) != 1 {
			t.Fatalf("Price() = %#v, %v", price, err)
		}
		run := price.Runs[0]
		if run.Complete() || price.Priced() || !strings.Contains(run.Incomplete, "merge queue's review") {
			t.Fatalf("the run = %#v, want a floor that names the queue's review it cannot price", run)
		}
		if !nearShare(run.CostUSD, 2.0) {
			t.Fatalf("the run's floor = %v, want the 2.00 its own log holds", run.CostUSD)
		}
	})
}

// Saving a reviewed generation records which runs its review charges, beside
// the queue, so a price reads one small record per run and never the queue's
// history. A queue whose records were written before that is indexed once, by
// the first price that needs it, and priced the same way.
func TestAQueuesReviewsAreFoundThroughEachRunsOwnRecord(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	store, err := NewStore(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	queues := newMergeQueueStore(t, root)
	generation := threeEntryGeneration(t)
	if err := queues.RecordGeneration(workerLease(t, queues, mainQueue), mainQueue, generation); err != nil {
		t.Fatalf("RecordGeneration() = %v", err)
	}
	for _, entry := range generation.Entries {
		queuedRun(t, store, entry.RunID, entry.WorkItemID, 1.0, admittedAs(entry))
	}
	appendQueueReview(t, queues, generation, usd(0.9))
	directory := filepath.Join(queues.Root(), mainQueue.directory())
	for _, entry := range generation.Entries {
		if _, err := os.Stat(filepath.Join(directory, queueReviewIndexName(entry.RunID))); err != nil {
			t.Fatalf("saving the generation left no record of its review for run %s: %v", entry.RunID, err)
		}
	}

	// A queue recorded before the index existed has neither the records nor
	// the marker; the first price builds them and charges the same.
	listed, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range listed {
		if strings.HasPrefix(file.Name(), "reviews-") {
			if err := os.Remove(filepath.Join(directory, file.Name())); err != nil {
				t.Fatal(err)
			}
		}
	}
	price, err := store.Price(generation.Entries[2].WorkItemID)
	if err != nil || len(price.Runs) != 1 || !price.Priced() || !nearShare(price.TotalUSD, 1.3) {
		t.Fatalf("Price() = %#v, %v; want 1.30 with a third of the review, from an index built for it", price, err)
	}
	if _, err := os.Stat(filepath.Join(directory, queueReviewIndexMarker)); err != nil {
		t.Fatalf("the index built for the price left no marker, so it would be built again: %v", err)
	}

	// A run never admitted to a queue reads nothing of it.
	other := queuedRun(t, store, "", "yoyodyne-ifd.41", 1.0, nil)
	alone, err := store.PriceRun(other.RunID)
	if err != nil || !nearShare(alone.CostUSD, 1.0) || !alone.Complete() {
		t.Fatalf("PriceRun() = %#v, %v; want 1.00 from its own log alone", alone, err)
	}
}
