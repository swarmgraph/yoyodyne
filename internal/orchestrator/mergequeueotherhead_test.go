package orchestrator

// The merge queue acts on GitHub's check results — runs a check again,
// withdraws a merge, hands a change back — only where GitHub reported them for
// the candidate's own commit. A failure or a cancellation reported for any
// other head, or for no head, is no evidence about the candidate: the queue
// takes no action against it and says it ignored the result. A re-run is
// recorded with the commit it was asked for on and counted only against that
// commit, and a re-run the forge refused is recorded as refused, never as one
// still to start.
//
// These reproduce the merge queue cases of the December 15 review; the
// order-of-events suite (yoyodyne-ifd.428.126.9) gathers them once it lands.

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// olderHead is a commit the candidate's pull request carried before the
// candidate, which GitHub can still report checks for.
var olderHead = strings.Repeat("1", 40)

// assertNothingAgainstTheCandidate checks a pass left the merge waiting: no
// withdrawal, no hand-back, no re-run, and the pass saying it ignored checks.
func assertNothingAgainstTheCandidate(t *testing.T, f *promotionFixture, pass runstate.MergeQueuePass, withdrawer *withdrawingForge, repair *recordingRepair, reruns int, says string) {
	t.Helper()
	if pass.Outcome != runstate.MergeQueuePassWaiting || withdrawer.count() != 0 || repair.count() != 0 || reruns != 0 {
		t.Fatalf("Pass() = %#v with %d withdrawals, %d hand-backs, %d re-runs; want the merge left waiting with nothing done against it",
			pass, withdrawer.count(), repair.count(), reruns)
	}
	if landing := f.landing(); landing.Handback != nil {
		t.Fatalf("handback = %#v, want the change left in the queue", landing.Handback)
	}
	if !strings.Contains(pass.Says, says) {
		t.Errorf("pass says %q, want it to say %q", pass.Says, says)
	}
}

func TestAPassingCandidateIsNotWithdrawnForAFailureGitHubReportsOnAnOlderHead(t *testing.T) {
	t.Parallel()

	t.Run("in the checks of the pull request", func(t *testing.T) {
		t.Parallel()
		// GitHub's account of the merge is of the candidate, its required
		// checks still running; the check listing is of an older head with a
		// failed build.
		f, withdrawer, repair := heldMergeFixture(t, &recordedGitHub{reply: recordedReply(t, "pending-required-check.json")})
		reading := failingBuild(9001)
		reading.HeadCommit = olderHead
		checks := &candidateChecks{reading: reading}
		f.promoter.Checks, f.promoter.Reruns = checks, f.queue
		pass := f.passAt(0)
		assertNothingAgainstTheCandidate(t, f, pass, withdrawer, repair, len(checks.reruns), "GitHub reported checks for commit "+olderHead+", not the candidate")
	})
	t.Run("in GitHub's account of the merge", func(t *testing.T) {
		t.Parallel()
		f, withdrawer, repair := heldMergeFixture(t, &recordedGitHub{})
		f.promoter.Waits = fixedWait{wait: publish.MergeWait{HeadCommit: olderHead, MergeState: "BLOCKED", Required: []publish.HeldMergeCheck{
			{Name: "build", State: publish.RequiredCheckFailed, Conclusion: "failure"},
			{Name: "race", State: publish.RequiredCheckPassed},
		}}}
		pass := f.passAt(0)
		assertNothingAgainstTheCandidate(t, f, pass, withdrawer, repair, 0, "GitHub reported its checks for commit "+olderHead+", not the candidate")
		if reading := f.forgeReading(); reading.IgnoredHead != olderHead || len(reading.FailedChecks) != 0 {
			t.Fatalf("reading = %#v, want the older head recorded as ignored and none of its checks kept", reading)
		}
	})
}

func TestACancellationGitHubReportsOnAnOlderHeadNeverRunsAgainOrWithdrawsTheCandidate(t *testing.T) {
	t.Parallel()

	f, withdrawer, _ := queuedMergeFixture(t)
	reading := cancelledBuild()
	reading.HeadCommit = olderHead
	checks := &candidateChecks{reading: reading}
	repair := &recordingRepair{}
	f.promoter.Checks, f.promoter.Reruns, f.promoter.Repair = checks, f.queue, repair

	// Once, and then a second time on a new check-run number, as a re-run of
	// the older head would read: neither is the candidate's.
	for _, checkRun := range []int64{77, 78} {
		checks.reading.Failing[0].ID = checkRun
		pass := f.passNow()
		assertNothingAgainstTheCandidate(t, f, pass, withdrawer, repair, len(checks.reruns), "not the candidate")
	}
	if recorded, err := f.queue.CheckReruns(queueKey, f.entry.EntryID); err != nil || len(recorded) != 0 {
		t.Fatalf("recorded re-runs = %#v, %v; want none for a cancellation on another head", recorded, err)
	}
}

func TestChecksGitHubReportsForNoHeadAreNotEvidenceAboutTheCandidate(t *testing.T) {
	t.Parallel()

	f, withdrawer, repair := heldMergeFixture(t, &recordedGitHub{})
	f.promoter.Waits = fixedWait{wait: publish.MergeWait{MergeState: "BLOCKED", Required: []publish.HeldMergeCheck{
		{Name: "build", State: publish.RequiredCheckFailed, Conclusion: "failure"},
	}}}
	checks := &candidateChecks{reading: cancelledBuild()}
	f.promoter.Checks, f.promoter.Reruns = checks, f.queue
	pass := f.passAt(0)
	assertNothingAgainstTheCandidate(t, f, pass, withdrawer, repair, len(checks.reruns), "GitHub named no commit for the checks it reported")
	if reading := f.forgeReading(); reading.IgnoredHead != runstate.ForgeReadingNoHead || len(reading.FailedChecks) != 0 {
		t.Fatalf("reading = %#v, want a reading naming no head recorded as ignored", reading)
	}
}

func TestACancellationOnTheCandidatesOwnHeadIsStillRunAgain(t *testing.T) {
	t.Parallel()

	f, withdrawer, _ := queuedMergeFixture(t)
	reading := cancelledBuild()
	reading.HeadCommit = currentCandidate(f)
	checks := &candidateChecks{reading: reading}
	f.promoter.Checks, f.promoter.Reruns, f.promoter.Repair = checks, f.queue, &recordingRepair{}
	if pass := f.passNow(); pass.Outcome != runstate.MergeQueuePassWaiting || len(checks.reruns) != 1 || withdrawer.count() != 0 {
		t.Fatalf("Pass() = %#v, re-runs %v; want the candidate's cancelled build run again", pass, checks.reruns)
	}
	recorded, err := f.queue.CheckReruns(queueKey, f.entry.EntryID)
	if err != nil || len(recorded) != 1 || recorded[0].Commit != currentCandidate(f) {
		t.Fatalf("recorded re-runs = %#v, %v; want the re-run bound to the candidate's commit", recorded, err)
	}
}

func TestAReRunRecordedForAnotherCommitIsNotCountedAgainstTheCandidate(t *testing.T) {
	t.Parallel()

	f, withdrawer, _ := queuedMergeFixture(t)
	checks := &candidateChecks{f: f, reading: cancelledBuild()}
	f.promoter.Checks, f.promoter.Reruns, f.promoter.Repair = checks, f.queue, &recordingRepair{}
	attempt, _ := f.landing().Current()
	// One re-run of the build asked for on an older head of the same pull
	// request, and one recorded by an older build that named no commit.
	for _, commit := range []string{olderHead, ""} {
		rerun := runstate.MergeQueueCheckRerun{PullRequest: attempt.PullRequest, Check: "build", CheckRun: 70, Conclusion: "cancelled", At: time.Now(), Commit: commit}
		if err := f.queue.RecordCheckRerun(context.Background(), queueKey, f.entry.EntryID, rerun); err != nil {
			t.Fatal(err)
		}
	}
	// Cancelled on the candidate: its first cancellation, so it is run again
	// rather than withdrawn as a second.
	pass := f.passNow()
	if pass.Outcome != runstate.MergeQueuePassWaiting || len(checks.reruns) != 1 || withdrawer.count() != 0 || !strings.Contains(pass.Says, "asked the forge to run it again") {
		t.Fatalf("Pass() = %#v, re-runs %v, %d withdrawals; want the candidate's build run again once", pass, checks.reruns, withdrawer.count())
	}
}

func TestARefusedReRunBesideAPendingCheckIsNeverReadAsARerunStillToStart(t *testing.T) {
	t.Parallel()

	f, withdrawer, _ := queuedMergeFixture(t)
	reading := cancelledBuild()
	reading.Pending = []string{"race"}
	checks := &candidateChecks{f: f, reading: reading, refuse: errors.New("HTTP 500")}
	repair := &recordingRepair{}
	f.promoter.Checks, f.promoter.Reruns, f.promoter.Repair = checks, f.queue, repair

	// The race still runs, so the merge waits; the refusal is on the record.
	if pass := f.passNow(); pass.Outcome != runstate.MergeQueuePassWaiting || withdrawer.count() != 0 {
		t.Fatalf("Pass() = %#v with %d withdrawals, want it waiting while the race runs", pass, withdrawer.count())
	}
	recorded, err := f.queue.CheckReruns(queueKey, f.entry.EntryID)
	if err != nil || len(recorded) != 1 || !strings.Contains(recorded[0].Refused, "HTTP 500") {
		t.Fatalf("recorded re-runs = %#v, %v; want the build's re-run recorded as refused", recorded, err)
	}

	// The next reading still shows the same cancelled job: it is a refusal,
	// not a re-run the forge has yet to start.
	pass := f.passNow()
	if pass.Outcome != runstate.MergeQueuePassWaiting || strings.Contains(pass.Says, "has not yet started the run") || !strings.Contains(pass.Says, "would not run it again") {
		t.Fatalf("Pass() = %#v, want it saying the forge would not run the build again", pass)
	}

	// Once the race ends, nothing will make the merge: withdrawn at once.
	checks.reading.Pending = nil
	if pass := f.passNow(); pass.Outcome != runstate.MergeQueuePassHandedBack || withdrawer.count() != 1 {
		t.Fatalf("Pass() = %#v with %d withdrawals, want the merge withdrawn once nothing else runs", pass, withdrawer.count())
	}
}
