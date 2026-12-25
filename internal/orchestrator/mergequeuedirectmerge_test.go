package orchestrator

// The merge step of "When main moves after a candidate was sent to GitHub"
// (docs/designs/merge-queue-landing-through-github.md): a candidate's merge is
// asked for directly, never with merging when ready, under the promotion lease
// and only after main was read at the candidate's base; GitHub refusing a head
// behind main is a moved main, charged to nothing.

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// newDirectMergeFixture is a protected target whose forge reports the
// candidate's pull request ready to merge.
func newDirectMergeFixture(t *testing.T) *promotionFixture {
	t.Helper()
	f := newPromotionFixture(t, landProtected)
	f.forge.MergeStatus = "CLEAN"
	f.promoter.Mergeable = f.forge.Forge
	return f
}

// A required check GitHub never starts is asked for again on a candidate it
// would not merge directly, as on a merge it holds; the limit counts again
// from that request, and the hand-back says the change is not at fault.
func TestACandidateGitHubWouldNotMergeHasItsUnstartedCheckAskedForAgain(t *testing.T) {
	t.Parallel()

	f := newDirectMergeFixture(t)
	f.forge.MergeStatus = "BLOCKED"
	repair, asker := &recordingRepair{}, &askingForge{}
	f.promoter.Repair, f.promoter.Reruns, f.promoter.Asker = repair, f.queue, asker
	f.promoter.Withdrawer = &withdrawingForge{forge: f.forge.Forge}
	f.promoter.Waits, f.promoter.Readings = onCandidate{f: f, waits: publish.GitHub{Runner: &recordedGitHub{reply: heldReply("QUEUED")}}}, f.queue
	f.verify()

	if pass := f.passAhead(0); pass.Outcome != runstate.MergeQueuePassWaiting || asker.count() != 0 {
		t.Fatalf("Pass() = %#v after %d requests, want an ordinary wait", pass, asker.count())
	}
	if pass := f.passAhead(25 * time.Minute); pass.Outcome != runstate.MergeQueuePassWaiting || asker.count() != 1 ||
		!strings.Contains(pass.Says, "of the pull request being opened, so the harness asked for it again") {
		t.Fatalf("Pass() = %#v after %d requests, want the check asked for again", pass, asker.count())
	}
	if pass := f.passAhead(70 * time.Minute); pass.Outcome != runstate.MergeQueuePassWaiting || repair.count() != 0 {
		t.Fatalf("Pass() = %#v, want the candidate waiting the limit once more from the request", pass)
	}
	if pass := f.passAhead(90 * time.Minute); pass.Outcome != runstate.MergeQueuePassHandedBack || repair.count() != 1 || asker.count() != 1 {
		t.Fatalf("Pass() = %#v, handed back %d after %d requests; want one of each", pass, repair.count(), asker.count())
	}
	if reason := f.landing().Handback.Reason; !outsideFailure(reason) || len(f.forge.MergeRequests()) != 0 {
		t.Fatalf("handback reason %q, merges %#v; want a failure outside the change and no merge asked for", reason, f.forge.MergeRequests())
	}
}

// A merge GitHub never answered, and GitHub then not ready to make it, is taken
// up by the passes after: it lands once GitHub is ready, and is withdrawn past
// the limit where it never is.
func TestAMergeGitHubNeverAnsweredAndThenWouldNotMakeIsTakenUpAgain(t *testing.T) {
	t.Parallel()

	for _, state := range []string{"BLOCKED", "UNKNOWN", ""} {
		for _, lands := range []bool{true, false} {
			name := nonEmpty(state, "unread") + " then withdrawn"
			if lands {
				name = nonEmpty(state, "unread") + " then landed"
			}
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				f, outage, clock, generation := gitHubOutageFixture(t)
				f.forge.MergeStatus = "CLEAN"
				f.promoter.Mergeable = f.forge.Forge
				repair := &recordingRepair{}
				f.promoter.Repair = repair
				f.promoter.Withdrawer = &withdrawingForge{forge: f.forge.Forge}
				outage.set("merge", 1)
				f.assertWaitingForGitHub(1)

				f.forge.MergeStatus = state
				clock.advance(time.Hour)
				for range 2 {
					waiting, err := f.promote()
					if err != nil || !waiting.NotMergeable || waiting.Waiting == "" || waiting.ForgeHeldSince == nil || waiting.Unresolved != "" || waiting.Landed {
						t.Fatalf("Promote() = %#v, %v; want it waiting for GitHub to be ready, within the limits", waiting, err)
					}
				}
				if lands {
					f.forge.MergeStatus = "CLEAN"
					if landed, err := f.promote(); err != nil || !landed.Landed || !landed.Completed {
						t.Fatalf("Promote() once GitHub is ready = %#v, %v; want it landed", landed, err)
					}
					f.assertLandedOnce(generation)
					return
				}
				if pass := f.passAt(3 * time.Hour); pass.Outcome != runstate.MergeQueuePassHandedBack || repair.count() != 1 {
					t.Fatalf("Pass() = %#v, handed back %d; want it withdrawn past the limit", pass, repair.count())
				}
				if len(f.forge.MergeRequests()) != 0 {
					t.Fatal("a merge reached GitHub, want none")
				}
			})
		}
	}
}
