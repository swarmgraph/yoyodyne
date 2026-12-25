package mergequeuetests

// A candidate of several code entries, built, checked, reviewed and landed by
// the queue's own worker and promotion: section 6.1, "A
// candidate of several entries", in docs/designs/merge-queue-design.md. Three waiting code
// entries changing different files share one candidate; its generation lists
// the base and every head in order; one review is asked of it with each entry
// named; and one landing confirms every entry's run and work item by the same
// merge. A head that will not merge is handed back alone and the rest are built
// without it, and a queue taking one code change at a time builds as before.

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/orchestrator/testharness"
)

func TestAnEntryWhoseHeadWillNotMergeIsHandedBackAloneAndTheRestBuildWithoutIt(t *testing.T) {
	t.Parallel()

	f, entries := testharness.CodeBatch(t, 4)
	// The target gains its own second.txt, so the second entry's change no
	// longer merges, and the others still do.
	testharness.WriteQueueFile(t, f.Repository, "second.txt", "the target's own\n")
	testharness.RunPipelineGit(t, f.Repository, "add", "second.txt")
	testharness.RunPipelineGit(t, f.Repository, "commit", "-m", "the target gains second.txt")

	verification, err := f.Work()
	if err != nil || verification.Conflict == nil {
		t.Fatalf("Work() = %#v, %v; want the conflict of the second entry", verification, err)
	}
	if verification.ConflictEntry.EntryID != entries[1].EntryID || verification.Conflict.Head != entries[1].Head() {
		t.Fatalf("the conflict is named for %s at %s, want the second entry %s", verification.ConflictEntry.EntryID, verification.Conflict.Head, entries[1].EntryID)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if _, err := f.Promoter.HandBackConflict(ctx, testharness.QueueKey, verification.ConflictEntry.EntryID, *verification.Conflict); err != nil {
		t.Fatalf("HandBackConflict() = %v", err)
	}
	if landing := f.Landing(); landing.Handback != nil {
		t.Fatalf("the first entry was handed back (%+v), want only the second", landing.Handback)
	}

	generation := f.Verify()
	listed, err := generation.CandidateEntries()
	if err != nil || !slices.Equal(testharness.EntryIDs(listed), []string{entries[0].EntryID, entries[2].EntryID}) {
		t.Fatalf("the candidate built next carries %v (%v), want the first and third entries", testharness.EntryIDs(listed), err)
	}
}
