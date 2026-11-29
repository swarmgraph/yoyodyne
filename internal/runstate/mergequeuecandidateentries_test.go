package runstate

// A candidate of several entries: its generation lists them in order beside
// the kept single field, a generation written before the list was kept is read
// as a list of one, a list that does not hold together is never landed, and an
// entry that landed in another entry's candidate is finished in the queue.

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// threeEntryGeneration is generation 1 of entry a, carrying entries a, b and
// c in that order, with its evidence bound to its own binding.
func threeEntryGeneration(t *testing.T) MergeQueueGeneration {
	t.Helper()
	generation := testGeneration(t, 1)
	heads := []string{strings.Repeat("c", 40), strings.Repeat("d", 40), strings.Repeat("e", 40)}
	generation.Heads = heads
	for index, letter := range []string{"a", "b", "f"} {
		runID, err := NewRunID()
		if err != nil {
			t.Fatal(err)
		}
		generation.Entries = append(generation.Entries, MergeQueueCandidateEntry{
			EntryID: "mqe-" + strings.Repeat(letter, 32), EntryOrder: uint64(index + 1), RunID: runID,
			WorkItemID: "yoyodyne-item-" + letter, Head: heads[index],
		})
	}
	return withEvidence(generation)
}

func withEvidence(generation MergeQueueGeneration) MergeQueueGeneration {
	binding := generation.Binding()
	started := time.Date(2026, 10, 8, 9, 1, 0, 0, time.UTC)
	finished := started.Add(time.Minute)
	generation.Paths = &MergeQueuePathEvidence{Binding: binding, CheckedAt: started, Changed: 3}
	generation.CheckRun = &MergeQueueCheckEvidence{Binding: binding, StartedAt: started, FinishedAt: &finished, Results: []MergeQueueCheckResult{
		{Command: "npm test", Passed: true, Status: "succeeded"}, {Command: "./scripts/lint.sh", Passed: true, Status: "succeeded"},
	}}
	reviewed := finished.Add(time.Minute)
	generation.Review = &MergeQueueReviewEvidence{Binding: binding, StartedAt: finished, FinishedAt: &reviewed, Decision: "approve", SessionID: "session-reviewer", Model: "reviewer-model"}
	return generation
}

func TestAGenerationOfThreeEntriesRecordsThemInOrder(t *testing.T) {
	t.Parallel()

	store := newMergeQueueStore(t, t.TempDir())
	generation := threeEntryGeneration(t)
	if err := store.RecordGeneration(workerLease(t, store, mainQueue), mainQueue, generation); err != nil {
		t.Fatalf("RecordGeneration() = %v", err)
	}
	recorded, err := store.Generations(mainQueue, generation.EntryID)
	if err != nil || len(recorded) != 1 {
		t.Fatalf("Generations() = %d, %v", len(recorded), err)
	}
	entries, err := recorded[0].CandidateEntries()
	if err != nil || len(entries) != 3 {
		t.Fatalf("CandidateEntries() = %#v, %v; want three entries", entries, err)
	}
	for index, entry := range entries {
		want := generation.Entries[index]
		if entry != want || entry.RunID == "" || entry.WorkItemID == "" || entry.Head != generation.Heads[index] {
			t.Fatalf("entry %d = %#v, want %#v with its run, item and head", index+1, entry, want)
		}
	}
	if recorded[0].EntryID != entries[0].EntryID {
		t.Fatalf("the single field names %s, want the first entry %s", recorded[0].EntryID, entries[0].EntryID)
	}
	if err := recorded[0].Gate(testChecks); err != nil {
		t.Fatalf("Gate() = %v, want the three-entry candidate verified", err)
	}

	// The list of several entries is part of what the evidence is bound to;
	// a list of one adds nothing to the binding a generation had before.
	alone := generation
	alone.Entries = nil
	if alone.Binding() == generation.Binding() {
		t.Fatal("dropping the other entries left the binding unchanged")
	}
	one := alone
	one.Entries = generation.Entries[:1]
	if one.Binding() != alone.Binding() {
		t.Fatal("a list of one changed the binding a one-entry generation has")
	}
}

func TestAGenerationRecordedBeforeTheListIsReadAsOneEntry(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	store := newMergeQueueStore(t, root)
	old := verifiedGeneration(t)
	if err := store.RecordGeneration(workerLease(t, store, mainQueue), mainQueue, old); err != nil {
		t.Fatalf("RecordGeneration() = %v", err)
	}
	recorded, err := store.Generations(mainQueue, old.EntryID)
	if err != nil || len(recorded) != 1 {
		t.Fatalf("Generations() = %d, %v", len(recorded), err)
	}
	entries, err := recorded[0].CandidateEntries()
	want := MergeQueueCandidateEntry{EntryID: old.EntryID, EntryOrder: old.EntryOrder, Head: old.Heads[0]}
	if err != nil || len(entries) != 1 || entries[0] != want {
		t.Fatalf("CandidateEntries() = %#v, %v; want only %#v", entries, err, want)
	}
	if err := recorded[0].Gate(testChecks); err != nil {
		t.Fatalf("Gate() = %v, want the old record verified as it was", err)
	}
	// Reading it rewrote nothing: the file still carries no list.
	found := false
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		encoded, err := os.ReadFile(path)
		if err != nil || !strings.Contains(string(encoded), `"heads"`) {
			return err
		}
		found = true
		if strings.Contains(string(encoded), `"entries"`) {
			t.Errorf("%s gained a list of entries", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !found {
		t.Fatalf("no generations record was found under %s", root)
	}
}

func TestAListThatDoesNotHoldTogetherIsNeverLanded(t *testing.T) {
	t.Parallel()

	store := newMergeQueueStore(t, t.TempDir())
	worker := workerLease(t, store, mainQueue)
	empty := verifiedGeneration(t)
	if err := json.Unmarshal([]byte(`[]`), &empty.Entries); err != nil {
		t.Fatal(err)
	}
	reordered := threeEntryGeneration(t)
	reordered.Entries[0], reordered.Entries[1] = reordered.Entries[1], reordered.Entries[0]
	reordered = withEvidence(reordered)
	for name, generation := range map[string]MergeQueueGeneration{"an empty list": empty, "a first entry the single field does not name": reordered} {
		if _, err := generation.CandidateEntries(); err == nil || !strings.Contains(err.Error(), "generation 1 of entry") {
			t.Fatalf("%s: CandidateEntries() = %v, want an error naming the generation", name, err)
		}
		if err := generation.Gate(testChecks); err == nil || !strings.Contains(err.Error(), "merge queue generation 1") {
			t.Fatalf("%s: Gate() = %v, want the candidate refused, naming its generation", name, err)
		}
		if err := store.RecordGeneration(worker, mainQueue, generation); err == nil {
			t.Fatalf("%s: RecordGeneration() = nil, want it refused", name)
		}
	}
}

func TestACompletionIsWholeOnlyOnceEveryEntryIsRecorded(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)
	completion := MergeQueueCompletion{RunAt: &at, WorkItemAt: &at, With: []MergeQueueLandedEntry{
		{EntryID: "mqe-" + strings.Repeat("b", 32), EntryOrder: 2, RunAt: &at, WorkItemAt: &at},
		{EntryID: "mqe-" + strings.Repeat("f", 32), EntryOrder: 3, RunAt: &at},
	}}
	if completion.Whole() {
		t.Fatal("a completion with another entry's work item unrecorded is whole")
	}
	completion.With[1].WorkItemAt = &at
	if !completion.Whole() {
		t.Fatal("a completion with every entry's run and item recorded is not whole")
	}
}

func TestAnEntryLandedInAnotherCandidateIsFinishedInTheQueue(t *testing.T) {
	t.Parallel()

	store := newMergeQueueStore(t, t.TempDir())
	worker := workerLease(t, store, mainQueue)
	entry := admittedEntry(t, store)
	landing := NewMergeQueueLanding(entry)
	if !landing.Waiting() {
		t.Fatal("a fresh landing record is not waiting")
	}
	landing.LandedWith = &MergeQueueLandedWith{
		EntryID: "mqe-" + strings.Repeat("a", 32), EntryOrder: 7, Generation: 1, Landed: strings.Repeat("c", 40),
		At: time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC),
	}
	if err := store.RecordLanding(worker, mainQueue, landing); err != nil {
		t.Fatalf("RecordLanding() = %v", err)
	}
	read, found, err := store.Landing(mainQueue, entry.EntryID)
	if err != nil || !found {
		t.Fatalf("Landing() = %t, %v", found, err)
	}
	if read.Waiting() || !strings.Contains(read.HeadRewriteRefusal(), "candidate of entry 7") {
		t.Fatalf("landing waiting %t, refusal %q; want it finished and its head kept", read.Waiting(), read.HeadRewriteRefusal())
	}
	read.LandedWith = nil
	if err := store.RecordLanding(worker, mainQueue, read); err == nil {
		t.Fatal("RecordLanding() withdrew a landing with another entry's candidate")
	}
	self := NewMergeQueueLanding(entry)
	self.LandedWith = &MergeQueueLandedWith{EntryID: entry.EntryID, EntryOrder: entry.Order, Generation: 1, Landed: strings.Repeat("c", 40), At: time.Now()}
	if err := store.RecordLanding(worker, mainQueue, self); err == nil {
		t.Fatal("RecordLanding() accepted an entry landed with its own candidate")
	}
}
