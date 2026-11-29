package runstate

// A candidate's review refusing named entries: it is a repair bound to the
// candidate and its list of entries, it names only entries of that list, and a
// candidate of one entry is never refused by name.

import (
	"strings"
	"testing"
)

func refusing(generation MergeQueueGeneration, entries ...string) MergeQueueGeneration {
	review := *generation.Review
	review.Decision, review.RefusedEntries = "repair", entries
	generation.Review = &review
	return generation
}

func TestAReviewRefusingTheSecondOfThreeEntriesIsRecordedAndReadBack(t *testing.T) {
	t.Parallel()

	store := newMergeQueueStore(t, t.TempDir())
	generation := threeEntryGeneration(t)
	second := generation.Entries[1]
	generation = refusing(generation, second.EntryID)
	if err := store.RecordGeneration(workerLease(t, store, mainQueue), mainQueue, generation); err != nil {
		t.Fatalf("RecordGeneration() = %v", err)
	}
	recorded, err := store.Generations(mainQueue, generation.EntryID)
	if err != nil || len(recorded) != 1 {
		t.Fatalf("Generations() = %d, %v", len(recorded), err)
	}
	refused, err := recorded[0].RefusedCandidateEntries()
	if err != nil || len(refused) != 1 || refused[0] != second {
		t.Fatalf("RefusedCandidateEntries() = %#v, %v; want the second entry alone", refused, err)
	}
	says := recorded[0].CandidateSays()
	for _, entry := range generation.Entries {
		if !strings.Contains(says, entry.WorkItemID) || !strings.Contains(says, entry.RunID) {
			t.Fatalf("CandidateSays() = %q, want it to name %s and its run", says, entry.WorkItemID)
		}
	}
}

// The verdict is bound to the candidate commit and its list of entries: the
// same commit with a different list is another candidate, and a review
// recorded against one is not the other's.
func TestACandidatesReviewIsBoundToItsListOfEntries(t *testing.T) {
	t.Parallel()

	generation := threeEntryGeneration(t)
	reordered := generation
	reordered.Entries = []MergeQueueCandidateEntry{generation.Entries[0], generation.Entries[2], generation.Entries[1]}
	reordered.Heads = []string{generation.Heads[0], generation.Heads[2], generation.Heads[1]}
	reordered.Entries[1].Head, reordered.Entries[2].Head = reordered.Heads[1], reordered.Heads[2]
	if reordered.Binding() == generation.Binding() {
		t.Fatal("a candidate of the same commit with its entries in another order has the same binding")
	}
	if err := reordered.Gate(NewMergeQueueCheckConfiguration([]string{"npm test", "./scripts/lint.sh"})); err == nil || !strings.Contains(err.Error(), "another generation") {
		t.Fatalf("Gate() = %v, want the review recorded against the other list refused", err)
	}
}

func TestARefusalOfNamedEntriesThatDoesNotHoldTogetherIsNotRecorded(t *testing.T) {
	t.Parallel()

	generation := threeEntryGeneration(t)
	approving := *generation.Review
	approving.RefusedEntries = []string{generation.Entries[1].EntryID}
	approved := generation
	approved.Review = &approving
	one := withEvidence(testGeneration(t, 1))
	for name, test := range map[string]struct {
		generation MergeQueueGeneration
		says       string
	}{
		"beside an approval":          {approved, `decision is "approve"`},
		"naming an entry not carried": {refusing(generation, "mqe-"+strings.Repeat("9", 32)), "is not an entry its candidate carries"},
		"naming an entry twice":       {refusing(generation, generation.Entries[2].EntryID, generation.Entries[2].EntryID), "twice"},
		"of a candidate of one entry": {refusing(one, one.EntryID), "carries one entry"},
	} {
		store := newMergeQueueStore(t, t.TempDir())
		if err := store.RecordGeneration(workerLease(t, store, mainQueue), mainQueue, test.generation); err == nil || !strings.Contains(err.Error(), test.says) {
			t.Errorf("%s: RecordGeneration() = %v, want it refused saying %q", name, err, test.says)
		}
	}
}
