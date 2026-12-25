package mergequeuetests

// A check on the queue's candidate pull request that a job's own time limit
// cancelled judged nothing about the change, and the forge holds the merge for
// good behind it. The queue takes that as an answer: it has the check run
// again once at once, and when it ends that way again, or cannot be run again,
// it withdraws the merge at once rather than waiting out the stuck-merge
// limit.

import (
	"errors"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/orchestrator/testharness"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func TestAQueuedCandidatesCancelledCheckIsRunAgainAndThenWithdrawnAtOnce(t *testing.T) {
	t.Parallel()

	f, withdrawer, _ := testharness.QueuedMergeFixture(t)
	checks := &testharness.CandidateChecks{F: f, Reading: testharness.CancelledBuild()}
	repair := &testharness.RecordingRepair{}
	f.Promoter.Checks, f.Promoter.Reruns, f.Promoter.Repair = checks, f.Queue, repair

	// The first cancelled build is run again at once, and the pass says so.
	pass := f.PassNow()
	if pass.Outcome != runstate.MergeQueuePassWaiting || !strings.Contains(pass.Says, "asked the forge to run it again") || !strings.Contains(pass.Says, "build") {
		t.Fatalf("Pass() = %#v, want it waiting on the build it had run again", pass)
	}
	if len(checks.Reruns) != 1 || checks.Reruns[0] != 77 || withdrawer.Count() != 0 {
		t.Fatalf("re-runs %v and %d withdrawals, want the build run again once and nothing withdrawn", checks.Reruns, withdrawer.Count())
	}
	if recorded, err := f.Queue.CheckReruns(testharness.QueueKey, f.Entry.EntryID); err != nil || len(recorded) != 1 || recorded[0].Check != "build" {
		t.Fatalf("recorded re-runs = %#v, %v; want the build's", recorded, err)
	}
	// Recorded by the queue for status and the dashboard to read.
	if last, found, err := f.Queue.LastPass(testharness.QueueKey); err != nil || !found || last.Says != pass.Says {
		t.Fatalf("last pass = %#v, %t, %v; want what this pass found recorded", last, found, err)
	}

	// Cancelled again after its re-run, on the new check-run number the forge
	// gave the job it ran again: the merge is withdrawn at once, well inside
	// the stuck-merge limit, and the change handed back saying why.
	checks.Reading.Failing[0].ID = 78
	pass = f.PassNow()
	if pass.Outcome != runstate.MergeQueuePassHandedBack {
		t.Fatalf("Pass() = %#v, want the merge withdrawn and the change handed back", pass)
	}
	if len(checks.Reruns) != 1 || withdrawer.Count() != 1 {
		t.Fatalf("re-runs %v and %d withdrawals, want no second re-run and one withdrawal", checks.Reruns, withdrawer.Count())
	}
	landing := f.Landing()
	if landing.Handback == nil || !strings.Contains(landing.Handback.Reason, "again after the queue had it run again") || repair.Count() != 1 {
		t.Fatalf("handback = %#v, handed back %d times; want the change handed back naming the cancelled build", landing.Handback, repair.Count())
	}
}

func TestAQueuedCandidateReadBeforeTheForgeListsTheRerunStaysQueued(t *testing.T) {
	t.Parallel()

	f, withdrawer, _ := testharness.QueuedMergeFixture(t)
	checks := &testharness.CandidateChecks{F: f, Reading: testharness.CancelledBuild()}
	f.Promoter.Checks, f.Promoter.Reruns, f.Promoter.Repair = checks, f.Queue, &testharness.RecordingRepair{}
	if pass := f.PassNow(); pass.Outcome != runstate.MergeQueuePassWaiting || len(checks.Reruns) != 1 {
		t.Fatalf("Pass() = %#v, re-runs %v; want the build run again once", pass, checks.Reruns)
	}

	// The next pass reads the checks before the forge lists the job it runs
	// again, so it still sees check run 77 cancelled. That is the ending the
	// queue already answered, not a second one: the merge stays queued.
	for range 2 {
		pass := f.PassNow()
		if pass.Outcome != runstate.MergeQueuePassWaiting || !strings.Contains(pass.Says, "has not yet started the run of build") {
			t.Fatalf("Pass() = %#v, want it waiting on the build's re-run", pass)
		}
		if len(checks.Reruns) != 1 || withdrawer.Count() != 0 {
			t.Fatalf("re-runs %v and %d withdrawals, want no second re-run and nothing withdrawn", checks.Reruns, withdrawer.Count())
		}
		if landing := f.Landing(); landing.Handback != nil {
			t.Fatalf("handback = %#v, want the change left in the queue", landing.Handback)
		}
	}
}

func TestAQueuedCandidatesCancelledCheckTheForgeWillNotRunAgainIsWithdrawnAtOnce(t *testing.T) {
	t.Parallel()

	f, withdrawer, _ := testharness.QueuedMergeFixture(t)
	checks := &testharness.CandidateChecks{F: f, Reading: testharness.CancelledBuild(), Refuse: errors.New("HTTP 500")}
	f.Promoter.Checks, f.Promoter.Reruns, f.Promoter.Repair = checks, f.Queue, &testharness.RecordingRepair{}
	if pass := f.PassNow(); pass.Outcome != runstate.MergeQueuePassHandedBack || withdrawer.Count() != 1 {
		t.Fatalf("Pass() = %#v with %d withdrawals, want the merge withdrawn at once", pass, withdrawer.Count())
	}
	if landing := f.Landing(); landing.Handback == nil || !strings.Contains(landing.Handback.Reason, "would not run it again") {
		t.Fatalf("handback = %#v, want it to say the forge would not run the build again", landing.Handback)
	}
}

func TestAQueuedCandidateIsNotWithdrawnWhileAnotherCheckIsStillRunning(t *testing.T) {
	t.Parallel()

	f, withdrawer, _ := testharness.QueuedMergeFixture(t)
	reading := testharness.CancelledBuild()
	reading.Failing[0].ID = 0 // nothing to run again
	reading.Pending = []string{"race"}
	checks := &testharness.CandidateChecks{F: f, Reading: reading}
	f.Promoter.Checks, f.Promoter.Reruns = checks, f.Queue
	if pass := f.PassNow(); pass.Outcome != runstate.MergeQueuePassWaiting || withdrawer.Count() != 0 {
		t.Fatalf("Pass() = %#v with %d withdrawals, want it waiting while a check still runs", pass, withdrawer.Count())
	}
}

func TestAQueuedCandidateWithChecksThatJudgedTheChangeIsLeftToWait(t *testing.T) {
	t.Parallel()

	f, withdrawer, _ := testharness.QueuedMergeFixture(t)
	// The reading names no head, as it always has here: what is under test is
	// that a check which judged the change is never run again as one that did
	// not.
	checks := &testharness.CandidateChecks{Reading: publish.CheckReading{Pending: []string{"build"}, Failing: []publish.FailedCheck{{Name: "lint", ID: 5, Conclusion: "failure"}}}}
	f.Promoter.Checks, f.Promoter.Reruns = checks, f.Queue
	if pass := f.PassNow(); pass.Outcome != runstate.MergeQueuePassWaiting || len(checks.Reruns) != 0 || withdrawer.Count() != 0 {
		t.Fatalf("Pass() = %#v, re-runs %v, %d withdrawals; want an ordinary wait", pass, checks.Reruns, withdrawer.Count())
	}
}
