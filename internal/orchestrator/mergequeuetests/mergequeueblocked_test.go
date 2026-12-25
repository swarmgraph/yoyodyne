package mergequeuetests

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/orchestrator/testharness"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// A candidate GitHub reports as blocked while its required checks run waits
// at the head of the queue with no merge asked for, and lands on the first
// pass, within triage.stuck_merge_age, that finds GitHub ready to merge it.
func TestABlockedCandidateGitHubUnblocksWithinTheLimitLands(t *testing.T) {
	t.Parallel()

	f, repair := testharness.BlockedFixture(t, &testharness.RecordedGitHub{Reply: testharness.BlockedReply("")})

	pass := f.PassAt(30 * time.Minute)
	if pass.Outcome != runstate.MergeQueuePassWaiting || !strings.Contains(pass.Says, "BLOCKED") || f.Landing().Handback != nil {
		t.Fatalf("Pass() = %#v, want it waiting on GitHub within the limit", pass)
	}
	if reading := f.ForgeReading(); reading.MergeState != "BLOCKED" || len(reading.PendingChecks) != 2 || len(reading.FailedChecks) != 0 {
		t.Fatalf("reading = %#v, want GitHub's BLOCKED with both required checks still running", reading)
	}
	if len(f.Forge.MergeRequests()) != 0 {
		t.Fatalf("merges = %#v, want none asked for while GitHub reports the candidate blocked", f.Forge.MergeRequests())
	}

	f.Forge.MergeStatus = "CLEAN"
	if pass := f.PassAt(50 * time.Minute); pass.Outcome != runstate.MergeQueuePassLanded {
		t.Fatalf("Pass() once GitHub would merge = %#v, want the candidate landed", pass)
	}
	if repair.Count() != 0 {
		t.Fatalf("handed back %d times, want none", repair.Count())
	}
	merges := f.Forge.MergeRequests()
	if len(merges) != 1 || !merges[0].Directly {
		t.Fatalf("merges = %#v, want one asked for directly", merges)
	}
}
