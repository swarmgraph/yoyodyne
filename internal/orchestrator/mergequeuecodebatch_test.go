package orchestrator

// A candidate of several code entries, built, checked, reviewed and landed by
// the queue's own worker and promotion: "One candidate, checked and reviewed
// once" in docs/designs/landing-code-changes-together.md. Three waiting code
// entries changing different files share one candidate; its generation lists
// the base and every head in order; one review is asked of it with each entry
// named; and one landing confirms every entry's run and work item by the same
// merge. A head that will not merge is handed back alone and the rest are built
// without it, and a queue taking one code change at a time builds as before.

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/review"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// codeBatch is a fixture whose first entry is joined by two more code
// entries, each for an item of its own and changing a file of its own, with
// the queue sharing candidates up to batch.
func codeBatch(t *testing.T, batch int) (*promotionFixture, []runstate.MergeQueueEntry) {
	t.Helper()
	f := newPromotionFixtureOn(t, landLocally, newQueueFixtureOn(t, false))
	f.worker.Pipeline.Config.Execution.MergeQueueCodeBatch = batch
	second := f.admitAnotherFor(queueKey, "yoyodyne-second", "second", "second.txt", "second\n")
	third := f.admitAnotherFor(queueKey, "yoyodyne-third", "third", "third.txt", "third\n")
	f.tracker.HoldsItem(beads.WorkItem{ID: "yoyodyne-second", Title: "The second change", Description: "Add second.txt.", Status: "in_progress"})
	f.tracker.HoldsItem(beads.WorkItem{ID: "yoyodyne-third", Title: "The third change", Description: "Add third.txt.", Status: "in_progress"})
	// The queue reads which files a change makes against the base its run
	// recorded, and keeps apart only changes whose files it could read.
	runs := f.run.admittedRun
	runs.state.BaseCommit = gitLine(t, f.repository, "merge-base", "main", f.entry.Head())
	for _, entry := range []runstate.MergeQueueEntry{second, third} {
		state := runs.others[entry.RunID]
		state.BaseCommit = gitLine(t, f.repository, "merge-base", "main", entry.Head())
		runs.others[entry.RunID] = state
	}
	return f, []runstate.MergeQueueEntry{f.entry, second, third}
}

func entryIDs(entries []runstate.MergeQueueCandidateEntry) []string {
	var ids []string
	for _, entry := range entries {
		ids = append(ids, entry.EntryID)
	}
	return ids
}

func TestABatchOfThreeCodeEntriesLandsInOneMergeConfirmedOnEveryRunAndItem(t *testing.T) {
	t.Parallel()

	f, entries := codeBatch(t, 4)
	base := f.local("main")
	generation := f.verify()

	listed, err := generation.CandidateEntries()
	if err != nil {
		t.Fatalf("CandidateEntries() = %v", err)
	}
	want := []string{entries[0].EntryID, entries[1].EntryID, entries[2].EntryID}
	if !slices.Equal(entryIDs(listed), want) {
		t.Fatalf("the candidate carries %v, want all three entries in the order chosen %v", entryIDs(listed), want)
	}
	if generation.TargetBase != base {
		t.Fatalf("the candidate stands on %s, want the target %s", generation.TargetBase, base)
	}
	for index, entry := range entries {
		if generation.Heads[index] != entry.Head() || listed[index].Head != entry.Head() || listed[index].RunID != entry.RunID || listed[index].WorkItemID != entry.WorkItemID {
			t.Fatalf("entry %d of the candidate = %+v with head %s, want %s applied at %s", index+1, listed[index], generation.Heads[index], entry.EntryID, entry.Head())
		}
	}
	for _, other := range []string{"developer-session-second", "developer-session-third"} {
		if !slices.Contains(generation.OtherAuthors, other) {
			t.Fatalf("the candidate's other authors = %v, want %s among those its reviewer must not be", generation.OtherAuthors, other)
		}
	}
	if !slices.Equal(generation.Selection.SharedWith, want[1:]) {
		t.Fatalf("the choice recorded %v as sharing the candidate, want %v", generation.Selection.SharedWith, want[1:])
	}
	if generation.Review == nil || generation.Review.Decision != "approve" || generation.Review.Binding != generation.Binding() {
		t.Fatalf("the candidate's review = %+v, want one review recorded on it", generation.Review)
	}
	if got := f.reviewer.requests; len(got) != 1 || len(got[0].CandidateEntries) != 3 {
		t.Fatalf("reviews asked = %d, entries named to the reviewer = %v; want one review naming all three", len(got), candidateEntriesOf(got))
	}

	told := &tellingCompletion{runs: map[string][]runstate.MergeQueueCompletion{}, items: map[string]int{}, notes: map[string]string{}}
	f.promoter.Completion = told
	promotion, err := f.promote()
	if err != nil || !promotion.Landed {
		t.Fatalf("Promote() = %#v, %v; want the candidate landed", promotion, err)
	}
	if tip := f.local("main"); tip != generation.Candidate {
		t.Fatalf("main = %s, want the candidate %s", tip, generation.Candidate)
	}
	completion := f.landing().Completion
	if completion == nil || completion.Landed != generation.Candidate || !completion.Whole() {
		t.Fatalf("the first entry's completion = %+v, want the landing of the candidate", completion)
	}
	if len(completion.With) != 2 || completion.With[0].EntryID != want[1] || completion.With[1].EntryID != want[2] {
		t.Fatalf("the landing names %+v as landed with it, want the second and third entries", completion.With)
	}
	for _, with := range completion.With {
		if with.RunAt == nil || with.WorkItemAt == nil {
			t.Fatalf("entry %s landed with the candidate, and its run told at %v and item at %v; want both told", with.EntryID, with.RunAt, with.WorkItemAt)
		}
	}
	for _, entry := range entries[1:] {
		landing, _, err := f.queue.Landing(queueKey, entry.EntryID)
		if err != nil {
			t.Fatal(err)
		}
		if landing.LandedWith == nil || landing.LandedWith.EntryID != entries[0].EntryID {
			t.Fatalf("entry %s's landing record = %+v, want it to say it landed with the first entry's candidate", entry.EntryID, landing)
		}
	}
	for _, entry := range entries {
		got := told.runs[entry.RunID]
		if len(got) != 1 || got[0].Landed != generation.Candidate || len(got[0].With) != 2 {
			t.Fatalf("run %s was told %+v, want the one merge %s with the two other entries", entry.RunID, got, generation.Candidate)
		}
		if told.items[entry.WorkItemID] != 1 {
			t.Fatalf("work item %s was confirmed %d times, want once", entry.WorkItemID, told.items[entry.WorkItemID])
		}
	}
}

func TestACandidateOfOneCodeEntryStillLandsAsBefore(t *testing.T) {
	t.Parallel()

	f, entries := codeBatch(t, 1)
	generation := f.verify()
	listed, err := generation.CandidateEntries()
	if err != nil || len(listed) != 1 || listed[0].EntryID != entries[0].EntryID || len(generation.Heads) != 1 {
		t.Fatalf("the candidate carries %v with heads %v (%v), want the first entry alone", entryIDs(listed), generation.Heads, err)
	}
	if !strings.HasPrefix(gitLine(t, f.repository, "log", "-1", "--format=%B", generation.Candidate), "yoyodyne: merge queue candidate for "+entries[0].WorkItemID) {
		t.Fatalf("the candidate's message does not name the first entry's item")
	}
	if got := f.reviewer.requests; len(got) != 1 || len(got[0].CandidateEntries) != 0 {
		t.Fatalf("the review was asked with %v, want a review of one change as before", candidateEntriesOf(got))
	}
	told := &tellingCompletion{runs: map[string][]runstate.MergeQueueCompletion{}, items: map[string]int{}, notes: map[string]string{}}
	f.promoter.Completion = told
	promotion, err := f.promote()
	if err != nil || !promotion.Landed {
		t.Fatalf("Promote() = %#v, %v; want the candidate landed", promotion, err)
	}
	if got := told.runs[entries[0].RunID]; len(got) != 1 || got[0].Landed != generation.Candidate || told.items[entries[0].WorkItemID] != 1 {
		t.Fatalf("the first run was told %+v and its item confirmed %d times, want the landing told once", got, told.items[entries[0].WorkItemID])
	}
	if completion := f.landing().Completion; completion == nil || len(completion.With) != 0 {
		t.Fatalf("the completion = %+v, want a landing of one entry", completion)
	}
	for _, entry := range entries[1:] {
		landing, _, err := f.queue.Landing(queueKey, entry.EntryID)
		if err != nil {
			t.Fatal(err)
		}
		if landing.LandedWith != nil || landing.Completion != nil {
			t.Fatalf("entry %s = %+v, want it still waiting for a candidate of its own", entry.EntryID, landing)
		}
	}
}

func TestAnEntryWhoseHeadWillNotMergeIsHandedBackAloneAndTheRestBuildWithoutIt(t *testing.T) {
	t.Parallel()

	f, entries := codeBatch(t, 4)
	// The target gains its own second.txt, so the second entry's change no
	// longer merges, and the others still do.
	writeQueueFile(t, f.repository, "second.txt", "the target's own\n")
	runPipelineGit(t, f.repository, "add", "second.txt")
	runPipelineGit(t, f.repository, "commit", "-m", "the target gains second.txt")

	verification, err := f.work()
	if err != nil || verification.Conflict == nil {
		t.Fatalf("Work() = %#v, %v; want the conflict of the second entry", verification, err)
	}
	if verification.ConflictEntry.EntryID != entries[1].EntryID || verification.Conflict.Head != entries[1].Head() {
		t.Fatalf("the conflict is named for %s at %s, want the second entry %s", verification.ConflictEntry.EntryID, verification.Conflict.Head, entries[1].EntryID)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if _, err := f.promoter.HandBackConflict(ctx, queueKey, verification.ConflictEntry.EntryID, *verification.Conflict); err != nil {
		t.Fatalf("HandBackConflict() = %v", err)
	}
	if landing := f.landing(); landing.Handback != nil {
		t.Fatalf("the first entry was handed back (%+v), want only the second", landing.Handback)
	}

	generation := f.verify()
	listed, err := generation.CandidateEntries()
	if err != nil || !slices.Equal(entryIDs(listed), []string{entries[0].EntryID, entries[2].EntryID}) {
		t.Fatalf("the candidate built next carries %v (%v), want the first and third entries", entryIDs(listed), err)
	}
}

// candidateEntriesOf is the entries each review request named, for a failure
// message.
func candidateEntriesOf(requests []review.Request) [][]string {
	var named [][]string
	for _, request := range requests {
		var ids []string
		for _, entry := range request.CandidateEntries {
			ids = append(ids, entry.EntryID)
		}
		named = append(named, ids)
	}
	return named
}
