package orchestrator

// When the target moves, every waiting entry that no longer merges onto it is
// handed back at once, wherever it stands in the order and with no check run,
// and every entry that still merges keeps its place.

import (
	"context"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// holdWork pauses the operator's harness activity, so a pass builds its head
// candidate and then waits with nothing checked, reviewed or landed.
func (f *promotionFixture) holdWork() {
	f.t.Helper()
	if _, err := f.worker.Pipeline.Holds.(*runstate.OperatorHoldStore).Hold(time.Now()); err != nil {
		f.t.Fatal(err)
	}
}

// landOnTarget commits content to file on main.
func (f *promotionFixture) landOnTarget(file, content string) {
	f.t.Helper()
	writeQueueFile(f.t, f.repository, file, content)
	runPipelineGit(f.t, f.repository, "add", file)
	runPipelineGit(f.t, f.repository, "commit", "-m", "somebody else's "+file)
}

func (f *promotionFixture) handbackOf(entry runstate.MergeQueueEntry) *runstate.MergeQueueHandback {
	f.t.Helper()
	landing, _, err := f.queue.Landing(queueKey, entry.EntryID)
	if err != nil {
		f.t.Fatal(err)
	}
	return landing.Handback
}

func TestAConflictingEntryWhoseChangeLandedOutsideTheQueueIsNotHandedBack(t *testing.T) {
	t.Parallel()

	f := newPromotionFixture(t, landLocally)
	repair := &recordingRepair{}
	f.promoter.Repair = repair
	// Merged by hand on the forge, then changed again on the target.
	f.landOnTarget("feature.txt", "implemented\n")
	merged := f.local("main")
	f.landOnTarget("feature.txt", "changed since\n")
	f.publishedBy(publish.PullRequest{Number: 1759, State: "MERGED", Merged: true, MergeCommit: merged, HeadCommit: f.head})
	found, err := f.promoter.handBackConflicts(context.Background(), queueKey, &MergeQueueMergeTests{})
	if err != nil || found.landed != 1 || found.handedBack != 0 || repair.count() != 0 {
		t.Fatalf("handBackConflicts() = %#v, %v with %d handed back; want it left as landed", found, err, repair.count())
	}
	f.assertLandedOutside(merged)
}

func TestLookingForConflictsLeavesAPromotionUnderWayAlone(t *testing.T) {
	t.Parallel()

	f, _, _ := queuedMergeFixture(t)
	f.promoter.Repair = &recordingRepair{}
	f.landOnTarget("feature.txt", "the target's\n")
	found, err := f.promoter.handBackConflicts(context.Background(), queueKey, &MergeQueueMergeTests{})
	if err != nil || found.handedBack != 0 || len(found.problems) != 0 || f.landing().Handback != nil {
		t.Fatalf("handBackConflicts() = %#v, %v; want the entry whose merge the forge holds left alone", found, err)
	}
}
