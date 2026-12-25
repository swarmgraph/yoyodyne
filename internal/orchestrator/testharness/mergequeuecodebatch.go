package testharness

import (
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func EntryIDs(entries []runstate.MergeQueueCandidateEntry) []string {
	var ids []string
	for _, entry := range entries {
		ids = append(ids, entry.EntryID)
	}
	return ids
}

// CodeBatch is a fixture whose first entry is joined by two more code
// entries, each for an item of its own and changing a file of its own, with
// the queue sharing candidates up to batch.
func CodeBatch(t *testing.T, batch int) (*PromotionFixture, []runstate.MergeQueueEntry) {
	t.Helper()
	f := NewPromotionFixtureOn(t, LandLocally, NewQueueFixtureOn(t, false))
	f.Worker.Pipeline.Config.Execution.MergeQueueCodeBatch = batch
	second := f.AdmitAnotherFor(QueueKey, "yoyodyne-second", "second", "second.txt", "second\n")
	third := f.AdmitAnotherFor(QueueKey, "yoyodyne-third", "third", "third.txt", "third\n")
	f.Tracker.HoldsItem(beads.WorkItem{ID: "yoyodyne-second", Title: "The second change", Description: "Add second.txt.", Status: "in_progress"})
	f.Tracker.HoldsItem(beads.WorkItem{ID: "yoyodyne-third", Title: "The third change", Description: "Add third.txt.", Status: "in_progress"})
	// The queue reads which files a change makes against the base its run
	// recorded, and keeps apart only changes whose files it could read.
	runs := f.Run.AdmittedRun
	runs.State.BaseCommit = GitLine(t, f.Repository, "merge-base", "main", f.Entry.Head())
	for _, entry := range []runstate.MergeQueueEntry{second, third} {
		state := runs.Others[entry.RunID]
		state.BaseCommit = GitLine(t, f.Repository, "merge-base", "main", entry.Head())
		runs.Others[entry.RunID] = state
	}
	return f, []runstate.MergeQueueEntry{f.Entry, second, third}
}
