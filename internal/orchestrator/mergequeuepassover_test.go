package orchestrator

// The development manager getting the queue past an entry it cannot record,
// when that entry is not the head the queue's order names and the fix for the
// stop is queued behind it: set aside, or recorded as landed at a commit the
// target contains, and the next pass going on with nobody else acting.

import (
	"errors"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// stuckInACandidate lands the first two entries of a three-entry queue in one
// candidate, with the second entry's record refusing, on every try, the write
// that says it landed with the first: each pass after the landing stops on it.
// The third entry, waiting behind, stands for the fix for that stop.
func stuckInACandidate(t *testing.T) (*promotionFixture, []runstate.MergeQueueEntry, runstate.MergeQueueGeneration) {
	t.Helper()
	f, entries, generation, _ := twoEntryCandidate(t)
	refusing := true
	f.landings.fail = func(landing runstate.MergeQueueLanding) (bool, error) {
		if refusing && landing.EntryID == entries[1].EntryID && landing.LandedWith != nil {
			return false, errStopped
		}
		return false, nil
	}
	if _, err := f.promote(); err == nil || !strings.Contains(err.Error(), errStopped.Error()) {
		t.Fatalf("Promote() = %v, want it stopped recording the second entry", err)
	}
	for range 2 {
		if pass := f.pass(queueKey); pass.Outcome != runstate.MergeQueuePassStopped {
			t.Fatalf("Pass() = %+v, want the queue stopped on the second entry", pass)
		}
	}
	if third := f.landingOf(entries[2]); !third.Waiting() {
		t.Fatalf("the fix's landing = %+v, want it still waiting behind the stop", third)
	}
	return f, entries, generation
}

func TestTheDevelopmentManagerGetsTheQueuePastAnEntryItCannotRecord(t *testing.T) {
	t.Parallel()

	f, entries, generation := stuckInACandidate(t)
	stuck, fix := entries[1], entries[2]
	var refusal MergeQueueEntryRefusal

	// What was refused before: a hand-back of the stuck entry, which is not the
	// head the queue's order names.
	if _, err := f.release(MergeQueueRelease{EntryID: stuck.EntryID, Reason: "hand it back"}); !errors.As(err, &refusal) {
		t.Fatalf("ReleaseHead() handing back the stuck entry error = %v, want it refused", err)
	}
	// A commit the target does not contain is the one refusal, and it says so.
	if _, err := f.release(MergeQueueRelease{EntryID: stuck.EntryID, LandedAt: fix.ApprovedHead, Reason: "it landed"}); !errors.As(err, &refusal) ||
		!strings.Contains(refusal.Reason, "main does not contain the commit "+fix.ApprovedHead) {
		t.Fatalf("ReleaseHead() at a commit main lacks error = %v, want it refused saying main does not contain it", err)
	}
	if _, err := f.release(MergeQueueRelease{EntryID: stuck.EntryID, LandedAt: "c4462354f0", Reason: "it landed"}); err == nil ||
		!strings.Contains(err.Error(), "not a full commit id") {
		t.Fatalf("ReleaseHead() at a shortened commit id error = %v, want it refused", err)
	}
	if landing := f.landingOf(stuck); landing.PassedOver != nil || landing.Handback != nil {
		t.Fatalf("the stuck entry's landing = %+v, want nothing recorded by a refusal", landing)
	}

	reason := "it landed in the candidate of the entry ahead of it, and its record will not take that"
	released, err := f.release(MergeQueueRelease{EntryID: stuck.EntryID, WorkItemID: stuck.WorkItemID, Landed: true, LandedAt: generation.Candidate, Reason: reason})
	if err != nil || released.PassedOver == nil {
		t.Fatalf("ReleaseHead() at the candidate = %+v, %v; want the entry passed over as landed there", released, err)
	}
	passed := f.landingOf(stuck).PassedOver
	if passed == nil || passed.Landed != generation.Candidate || passed.By != releasedBy || passed.Reason != reason || passed.At.IsZero() {
		t.Fatalf("the stuck entry's record = %+v, want who passed it over, why, and the commit named", passed)
	}
	if _, err := f.release(MergeQueueRelease{EntryID: stuck.EntryID, SetAside: true, Reason: "again"}); !errors.As(err, &refusal) ||
		!strings.Contains(refusal.Reason, "already passed it over") {
		t.Fatalf("ReleaseHead() a second time error = %v, want it refused as already passed over", err)
	}

	// The next pass goes on with nobody else acting, and lands the fix.
	if pass := f.pass(queueKey); pass.Outcome == runstate.MergeQueuePassStopped {
		t.Fatalf("Pass() after the record = %+v, want the queue to go on", pass)
	}
	if landing := f.landingOf(fix); landing.Completion == nil || !landing.Completion.Whole() {
		t.Fatalf("the fix's landing = %+v, want it landed by the pass after the record", landing)
	}
	if landing := f.landingOf(stuck); landing.Handback != nil || landing.Completion != nil || landing.LandedWith != nil {
		t.Fatalf("the stuck entry's landing = %+v, want the queue to have written nothing more for it", landing)
	}
}

func TestTheDevelopmentManagerSetsAsideAnEntryWhoseLandingCannotBeRecorded(t *testing.T) {
	t.Parallel()

	f, entries, _ := stuckInACandidate(t)
	stuck, fix := entries[1], entries[2]
	released, err := f.release(MergeQueueRelease{EntryID: stuck.EntryID, SetAside: true, Reason: "its record refuses the landing"})
	if err != nil || released.PassedOver == nil || released.PassedOver.Landed != "" {
		t.Fatalf("ReleaseHead() set aside = %+v, %v; want the entry passed over with no commit named", released, err)
	}
	if pass := f.pass(queueKey); pass.Outcome == runstate.MergeQueuePassStopped {
		t.Fatalf("Pass() after the set-aside = %+v, want the queue to go on", pass)
	}
	if landing := f.landingOf(fix); landing.Completion == nil || !landing.Completion.Whole() {
		t.Fatalf("the fix's landing = %+v, want it landed by the pass after the set-aside", landing)
	}
}

func TestAnEntryOnlyWaitingBehindTheHeadIsStillNotPassedOver(t *testing.T) {
	t.Parallel()

	f, entries := codeBatch(t, 1)
	var refusal MergeQueueEntryRefusal
	if _, err := f.release(MergeQueueRelease{EntryID: entries[2].EntryID, LandedAt: f.local("main"), Reason: "not stuck"}); !errors.As(err, &refusal) ||
		!strings.Contains(refusal.Reason, "only the head holds the queue back") {
		t.Fatalf("ReleaseHead() of a waiting entry behind the head error = %v, want it refused as not the head", err)
	}
	if landing := f.landingOf(entries[2]); !landing.Waiting() {
		t.Fatalf("the waiting entry's landing = %+v, want nothing recorded", landing)
	}
}
