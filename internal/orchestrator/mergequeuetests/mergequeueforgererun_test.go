package mergequeuetests

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/orchestrator/testharness"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// These drive the merge queue's half of yoyodyne-ifd.429.87.7: a candidate
// whose GitHub checks fail only in tests outside its change has the failing job
// run once more at once; a pass lets the landing go ahead; a second failure,
// or any other failure, withdraws the entry at once, naming the failing test,
// rather than waiting out triage.stuck_merge_age.

func TestAQueueCandidateFailingOnlyInUntouchedTestsHasGitHubsJobRunOnceMoreAndLandsWhenItPasses(t *testing.T) {
	t.Parallel()

	f, withdrawer, repair, checks := testharness.HeldChecksFixture(t)
	pass := f.Pass(testharness.QueueKey)
	if pass.Outcome != runstate.MergeQueuePassWaiting || !strings.Contains(pass.Says, "run the failing job once more") {
		t.Fatalf("Pass() = %#v, want the queue waiting on GitHub's second run", pass)
	}
	if len(checks.Reruns) != 1 || checks.Reruns[0] != 9001 || len(checks.Recorded) != 1 || !checks.Recorded[0] {
		t.Fatalf("re-runs = %v, recorded first = %v; want one, written down before it was asked", checks.Reruns, checks.Recorded)
	}
	attempts := f.Landing().Attempts
	rerun := attempts[len(attempts)-1].ForgeRerun
	if rerun == nil || !rerun.Asked() || rerun.HeadCommit != attempts[len(attempts)-1].Candidate || len(rerun.Tests.Tests) != 1 || rerun.Tests.Tests[0].Touched {
		t.Fatalf("further run = %#v, want it recorded on the attempt for the candidate", rerun)
	}

	// A reading still naming the failed run says nothing new.
	if again := f.Pass(testharness.QueueKey); again.Outcome != runstate.MergeQueuePassWaiting || len(checks.Reruns) != 1 {
		t.Fatalf("Pass() = %#v with re-runs %v, want it still waiting and nothing asked again", again, checks.Reruns)
	}

	// The second run passes and GitHub makes the merge.
	checks.Reading = publish.CheckReading{Files: []string{"feature.txt"}, Passing: 4}
	f.Forge.PerformQueuedMerge(t)
	if landed := f.Pass(testharness.QueueKey); landed.Outcome != runstate.MergeQueuePassLanded {
		t.Fatalf("Pass() = %#v, want the landing to go ahead", landed)
	}
	if withdrawer.Count() != 0 || repair.Count() != 0 {
		t.Fatalf("withdrawn %d, handed back %d; want neither", withdrawer.Count(), repair.Count())
	}
	final := f.Landing().Attempts
	if final[len(final)-1].ForgeRerun == nil {
		t.Fatal("the first failure's record was not kept beside the landing")
	}
}

// A second failure, a failing test the change touches, and a GitHub that will
// not run the job again each withdraw the entry at once, without waiting out
// the stuck-merge age, and the handback names the failing test and whose it is.
func TestAQueueCandidateWhoseChecksFailIsWithdrawnAtOnceNamingTheFailingTest(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		setUp  func(*testharness.HeldChecks)
		reruns int
		says   []string
	}{
		{"fails again", func(h *testharness.HeldChecks) {
			if pass := h.F.Pass(testharness.QueueKey); pass.Outcome != runstate.MergeQueuePassWaiting {
				h.F.T.Fatalf("first Pass() = %#v, want it waiting on the second run", pass)
			}
			h.Reading = testharness.FailingBuild(9002)
		}, 1, []string{"TestTheTestRunsDecidedRepairTakesTheHoldsStartAndItsLandingLiftsTheHold", "and it failed again", "not put down to this change"}},
		{"touched", func(h *testharness.HeldChecks) {
			h.Reading = testharness.FailingBuild(9001, "feature.txt")
		}, 0, []string{"feature.txt, which this change touches", "GitHub's own annotations put the failure on a file this change touches"}},
		{"refused", func(h *testharness.HeldChecks) {
			h.Refuse = errors.New("HTTP 403")
		}, 0, []string{"GitHub would not run it once more"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f, withdrawer, repair, checks := testharness.HeldChecksFixture(t)
			// The limit on a queued merge's wait is far off: nothing here may
			// wait for it.
			f.Worker.Pipeline.Config.Triage.StuckMergeAge = 0
			c.setUp(checks)
			pass := f.Pass(testharness.QueueKey)
			if pass.Outcome != runstate.MergeQueuePassHandedBack {
				t.Fatalf("Pass() = %#v, want the entry withdrawn and handed back at once", pass)
			}
			if withdrawer.Count() != 1 || repair.Count() != 1 || len(checks.Reruns) != c.reruns {
				t.Fatalf("withdrawn %d, handed back %d, re-runs %v; want one withdrawal, one handback, %d re-run(s)", withdrawer.Count(), repair.Count(), checks.Reruns, c.reruns)
			}
			handback := f.Landing().Handback
			if handback == nil || handback.Continuation != runstate.MergeQueueReleased {
				t.Fatalf("handback = %#v, want the entry released, charging nothing", handback)
			}
			for _, want := range c.says {
				if !strings.Contains(handback.Reason, want) {
					t.Errorf("handback does not say %q:\n%s", want, handback.Reason)
				}
			}
		})
	}
}

// A process that asked GitHub for the further run and stopped before its
// answer was written down leaves the request recorded; the next pass never
// asks again for the same candidate.
func TestAQueueRestartAfterAskingNeverAsksGitHubASecondTime(t *testing.T) {
	t.Parallel()

	f, withdrawer, _, checks := testharness.HeldChecksFixture(t)
	f.Landings.Fail = func(landing runstate.MergeQueueLanding) (bool, error) {
		attempts := landing.Attempts
		if rerun := attempts[len(attempts)-1].ForgeRerun; rerun != nil && rerun.AskedAt != nil {
			return false, errors.New("the process stopped")
		}
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if _, err := f.Promoter.Promote(ctx, testharness.QueueKey); err == nil {
		t.Fatal("Promote() succeeded, want the stopped save reported")
	}
	f.Landings.Fail = nil
	if len(checks.Reruns) != 1 {
		t.Fatalf("re-runs = %v, want the one asked before the stop", checks.Reruns)
	}
	pass := f.Pass(testharness.QueueKey)
	if len(checks.Reruns) != 1 {
		t.Fatalf("re-runs = %v, want no second request for the same candidate", checks.Reruns)
	}
	if pass.Outcome != runstate.MergeQueuePassHandedBack || withdrawer.Count() != 1 {
		t.Fatalf("Pass() = %#v, withdrawn %d; want the entry withdrawn since its one further run cannot be confirmed", pass, withdrawer.Count())
	}
	if reason := f.Landing().Handback.Reason; !strings.Contains(reason, "cut off before GitHub answered") {
		t.Errorf("handback does not say the request was cut off:\n%s", reason)
	}
}

// A candidate GitHub's own merge queue dropped only for an untouched test has
// its merge asked for once more, recorded on the attempt first: a pass lands
// it, and a second drop withdraws it naming the test and not blaming the change.
func TestAQueueCandidateGitHubsQueueDroppedForAnUntouchedTestIsQueuedOnceMore(t *testing.T) {
	t.Parallel()

	for _, again := range []bool{false, true} {
		f, withdrawer, repair, checks := testharness.HeldChecksFixture(t)
		checks.Reading = publish.CheckReading{Files: []string{"feature.txt"}, Passing: 4}
		f.Promoter.Drops = f.Forge.Forge
		testharness.GithubQueueDrop(f, 8001)

		pass := f.Pass(testharness.QueueKey)
		if pass.Outcome != runstate.MergeQueuePassWaiting || !strings.Contains(pass.Says, "queued the merge once more") {
			t.Fatalf("again=%t: Pass() = %#v, want the merge queued once more", again, pass)
		}
		if len(f.Forge.MergeRequests()) != 2 || !f.Forge.HoldsQueuedMerge() {
			t.Fatalf("again=%t: merge requests = %d, queued = %t; want one more, held by GitHub", again, len(f.Forge.MergeRequests()), f.Forge.HoldsQueuedMerge())
		}
		attempts := f.Landing().Attempts
		if rerun := attempts[len(attempts)-1].ForgeRerun; rerun == nil || !rerun.Asked() || rerun.CheckRuns[0] != 8001 {
			t.Fatalf("again=%t: further run = %#v, want it recorded and accepted", again, rerun)
		}
		if !again {
			f.Forge.PerformQueuedMerge(t)
			if landed := f.Pass(testharness.QueueKey); landed.Outcome != runstate.MergeQueuePassLanded {
				t.Fatalf("Pass() = %#v, want the landing to go ahead", landed)
			}
			continue
		}
		testharness.GithubQueueDrop(f, 8002)
		stopped := f.Pass(testharness.QueueKey)
		if stopped.Outcome != runstate.MergeQueuePassHandedBack || len(f.Forge.MergeRequests()) != 2 || repair.Count() != 1 {
			t.Fatalf("second drop: Pass() = %#v, merge requests %d, handed back %d; want it handed back with nothing asked again", stopped, len(f.Forge.MergeRequests()), repair.Count())
		}
		_ = withdrawer
		reason := f.Landing().Handback.Reason
		for _, want := range []string{"TestTheTestRunsDecidedRepairTakesTheHoldsStartAndItsLandingLiftsTheHold", "it failed again", "not put down to this change"} {
			if !strings.Contains(reason, want) {
				t.Errorf("handback does not say %q:\n%s", want, reason)
			}
		}
	}
}

// GitHub also reports the required check as failed, which the queue alone
// would take as a merge GitHub can never make and withdraw at once, blaming the
// change. While the second run of the failing job is asked for or going, that
// failure is the one being run again and the merge stays queued; once the
// second run fails, the entry is withdrawn at once, naming the test.
func TestARequiredCheckGitHubReportsFailedWaitsForTheSecondRunOfTheFailingJob(t *testing.T) {
	t.Parallel()

	f, withdrawer, repair, checks := testharness.HeldChecksFixture(t)
	f.Promoter.Waits, f.Promoter.Readings = publish.GitHub{Runner: &testharness.RecordedGitHub{Reply: testharness.RecordedReply(t, "failed-required-check.json")}}, f.Queue

	// First pass: the second run is asked for, and the failed required check
	// does not withdraw the entry.
	pass := f.PassAt(0)
	if pass.Outcome != runstate.MergeQueuePassWaiting || !strings.Contains(pass.Says, "run the failing job once more") {
		t.Fatalf("first Pass() = %#v, want the queue waiting on the second run", pass)
	}
	if len(checks.Reruns) != 1 || withdrawer.Count() != 0 || repair.Count() != 0 {
		t.Fatalf("re-runs %v, withdrawn %d, handed back %d; want one re-run and nothing withdrawn", checks.Reruns, withdrawer.Count(), repair.Count())
	}

	// The reading still names only the failed run: keep waiting, ask nothing.
	pass = f.PassAt(0)
	if pass.Outcome != runstate.MergeQueuePassWaiting || len(checks.Reruns) != 1 || withdrawer.Count() != 0 {
		t.Fatalf("second Pass() = %#v, re-runs %v, withdrawn %d; want it still waiting with nothing asked again", pass, checks.Reruns, withdrawer.Count())
	}

	// The second run fails: the entry is withdrawn at once, naming the test.
	checks.Reading = testharness.FailingBuild(9002)
	pass = f.PassAt(0)
	if pass.Outcome != runstate.MergeQueuePassHandedBack || withdrawer.Count() != 1 || repair.Count() != 1 || len(checks.Reruns) != 1 {
		t.Fatalf("third Pass() = %#v, withdrawn %d, handed back %d, re-runs %v; want it withdrawn at once", pass, withdrawer.Count(), repair.Count(), checks.Reruns)
	}
	reason := f.Landing().Handback.Reason
	for _, want := range []string{"TestTheTestRunsDecidedRepairTakesTheHoldsStartAndItsLandingLiftsTheHold", "it failed again"} {
		if !strings.Contains(reason, want) {
			t.Errorf("handback does not say %q:\n%s", want, reason)
		}
	}
}
