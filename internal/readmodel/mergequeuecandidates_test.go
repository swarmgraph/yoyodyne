package readmodel

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// threeEntryQueue is a queue of three entries whose first entry's candidate
// carries all three, checked and passed, with review as given.
func threeEntryQueue(reviewed *runstate.MergeQueueReviewEvidence) ([]runstate.MergeQueueEntry, fixtureQueues) {
	entries := []runstate.MergeQueueEntry{
		fixtureEntry(1, "yoyodyne-ifd.1", "The first change", runstate.MergeQueueHarness),
		fixtureEntry(2, "yoyodyne-ifd.2", "The second change", runstate.MergeQueueHarness),
		fixtureEntry(3, "yoyodyne-ifd.3", "The third change", runstate.MergeQueueHarness),
	}
	generation := stepGeneration(entries[0], stepMoment)
	generation.Heads = nil
	for _, entry := range entries {
		generation.Heads = append(generation.Heads, entry.ApprovedHead)
		generation.Entries = append(generation.Entries, runstate.NewMergeQueueCandidateEntry(entry, entry.ApprovedHead))
	}
	finished := stepMoment.Add(time.Minute)
	generation.Paths.Binding = generation.Binding()
	generation.CheckRun = &runstate.MergeQueueCheckEvidence{Binding: generation.Binding(), StartedAt: stepMoment, FinishedAt: &finished,
		Results: []runstate.MergeQueueCheckResult{passed("make fmtcheck"), passed("make test"), passed("make race")}}
	if reviewed != nil {
		reviewed.Binding = generation.Binding()
		generation.Review = reviewed
	}
	return entries, fixtureQueues{
		keys:        []runstate.MergeQueueKey{{Repository: "yoyodyne", TargetBranch: "main"}},
		entries:     map[string][]runstate.MergeQueueEntry{"main": entries},
		generations: map[string][]runstate.MergeQueueGeneration{entries[0].EntryID: {generation}},
		landings:    map[string]runstate.MergeQueueLanding{},
	}
}

// Status names every entry a candidate carries: the first entry's line lists
// all three by work item, title and run, and each other entry says which
// candidate it is in rather than that it waits for one of its own.
func TestStatusNamesEveryEntryOfAThreeEntryCandidate(t *testing.T) {
	t.Parallel()

	entries, queues := threeEntryQueue(nil)
	read, problem := ReadMergeQueues(queues)
	if problem != "" || len(read) != 1 || len(read[0].Entries) != 3 {
		t.Fatalf("ReadMergeQueues() = %#v, %q", read, problem)
	}
	first := read[0].Entries[0]
	if first.EntryID != entries[0].EntryID || len(first.Carries) != 3 {
		t.Fatalf("first entry = %#v, want it to carry all three", first)
	}
	for index, carried := range first.Carries {
		if carried.EntryID != entries[index].EntryID || carried.WorkItemID != entries[index].WorkItemID || carried.Title != entries[index].WorkItemTitle || carried.RunID != entries[index].RunID {
			t.Fatalf("carried %d = %#v, want %s", index+1, carried, entries[index].WorkItemID)
		}
	}
	for _, other := range read[0].Entries[1:] {
		if other.CarriedIn != entries[0].EntryID || !strings.Contains(other.Why, "carried in candidate 1 of entry 1 (yoyodyne-ifd.1)") {
			t.Fatalf("entry %s = %#v, want it said to be carried in the first entry's candidate", other.WorkItemID, other)
		}
	}
	rendered := Standing{MergeQueues: read}.RenderMergeQueues()
	line := "its candidate carries 3 changes: yoyodyne-ifd.1 The first change (entry 1, run " + entries[0].RunID + "); yoyodyne-ifd.2 The second change (entry 2, run " + entries[1].RunID + "); yoyodyne-ifd.3 The third change (entry 3, run " + entries[2].RunID + ")"
	if !strings.Contains(rendered, line) {
		t.Fatalf("status = %q, want it to say %q", rendered, line)
	}
}

// A candidate whose reviewer refused one of its entries by name says which.
func TestStatusSaysWhichEntryACandidatesReviewerRefused(t *testing.T) {
	t.Parallel()

	finished := stepMoment.Add(2 * time.Minute)
	entries, queues := threeEntryQueue(&runstate.MergeQueueReviewEvidence{StartedAt: stepMoment, FinishedAt: &finished, Decision: "repair", SessionID: "reviewer", Model: "opus"})
	queues.generations[entries[0].EntryID][0].Review.RefusedEntries = []string{entries[1].EntryID}
	read, _ := ReadMergeQueues(queues)
	first := read[0].Entries[0]
	if first.State != QueueEntryFailed || !strings.Contains(first.Why, "refused 1 of the 3 changes it carries by name") {
		t.Fatalf("first entry = %#v, want the refusal said", first)
	}
	if !first.Carries[1].Refused || first.Carries[0].Refused || first.Carries[2].Refused {
		t.Fatalf("carried = %#v, want only the second refused", first.Carries)
	}
	if rendered := (Standing{MergeQueues: read}).RenderMergeQueues(); !strings.Contains(rendered, "The second change (entry 2, run "+entries[1].RunID+"), refused by its reviewer") {
		t.Fatalf("status = %q, want the second change shown refused", rendered)
	}
}
