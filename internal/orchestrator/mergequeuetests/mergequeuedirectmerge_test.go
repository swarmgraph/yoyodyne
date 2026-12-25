package mergequeuetests

// The merge step of "When main moves after a candidate was sent to GitHub"
// (docs/designs/merge-queue-landing-through-github.md): a candidate's merge is
// asked for directly, never with merging when ready, under the promotion lease
// and only after main was read at the candidate's base; GitHub refusing a head
// behind main is a moved main, charged to nothing.

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/testharness"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func TestTheQueueAsksGitHubToMergeACandidateDirectlyAfterReadingMainAtItsBase(t *testing.T) {
	t.Parallel()

	f := testharness.NewDirectMergeFixture(t)
	generation := f.Verify()
	base := f.Local("main")
	f.Forge.OnMerge = func() {
		if !f.PromotionLeaseHeld() {
			t.Error("the merge was asked for outside the promotion lease")
		}
		if remote := testharness.GitLine(t, f.Remote, "rev-parse", "main"); remote != base {
			t.Errorf("the merge was asked for with the remote main at %s, want the candidate's base %s", remote, base)
		}
		if f.Forge.MergeStates != 1 {
			t.Errorf("GitHub was asked whether it would merge %d times before the merge, want once", f.Forge.MergeStates)
		}
	}

	landed, err := f.Promote()
	if err != nil || !landed.Landed || !landed.Completed {
		t.Fatalf("Promote() = %#v, %v; want the candidate merged directly and landed", landed, err)
	}
	merges := f.Forge.MergeRequests()
	if len(merges) != 1 || !merges[0].Directly || merges[0].HeadCommit != generation.Candidate {
		t.Fatalf("merges = %#v, want one direct merge pinned to the candidate", merges)
	}
	if f.Forge.Queued {
		t.Fatal("the forge holds a merge for later, want none asked for")
	}
	f.AssertLandedOnce(generation)
}

func TestTheQueueAsksForNoMergeWhenMainHasMovedOffTheCandidatesBase(t *testing.T) {
	t.Parallel()

	f := testharness.NewDirectMergeFixture(t)
	f.Verify()
	testharness.PushUnrelatedCommit(t, f.Remote)

	drifted, err := f.Promote()
	if err != nil || !drifted.Drift || drifted.Landed {
		t.Fatalf("Promote() = %#v, %v; want the moved main read as drift", drifted, err)
	}
	if merges := f.Forge.MergeRequests(); len(merges) != 0 {
		t.Fatalf("merges = %#v, want none asked for on a moved main", merges)
	}
	for _, attempt := range f.Landing().Attempts {
		if _, asked := attempt.Mutation(runstate.MergeQueueRequestMerge); asked {
			t.Fatalf("attempt = %#v, want no merge written down", attempt)
		}
	}
	if f.Generations()[0].Invalidated == nil {
		t.Fatal("generation 1 stands on a main that moved")
	}
	if f.Run.SaveCount() != 0 {
		t.Fatal("the moved main wrote to the run, which is where a repair would be charged")
	}
}

func TestGitHubRefusingACandidateBehindMainIsAMovedMainChargedNothing(t *testing.T) {
	t.Parallel()

	f := testharness.NewDirectMergeFixture(t)
	f.Verify()
	// Another merge lands in the moment between the read of main and the
	// merge, and GitHub refuses the candidate as not up to date.
	f.Forge.OnMerge = func() {
		f.Forge.OnMerge = nil
		testharness.PushUnrelatedCommit(t, f.Remote)
		f.Forge.MergeErr = publish.MergeRefused{Number: 1, Method: publish.MergeCommit, Status: "BEHIND", Behind: true,
			Reason: "Head branch is not up to date with the base branch"}
	}

	drifted, err := f.Promote()
	if err != nil || !drifted.Drift || drifted.Landed || drifted.Unresolved != "" {
		t.Fatalf("Promote() = %#v, %v; want the refusal read as a moved main", drifted, err)
	}
	moved := testharness.GitLine(t, f.Remote, "rev-parse", "main")
	landing := f.Landing()
	attempt := landing.Attempts[len(landing.Attempts)-1]
	record, asked := attempt.Mutation(runstate.MergeQueueRequestMerge)
	if !asked || record.Settled == nil || record.Settled.Result != runstate.MergeQueueMutationNotMade {
		t.Fatalf("merge record = %#v, want the refused merge settled as not made", record)
	}
	if attempt.SetAside == nil || !attempt.SetAside.Drift {
		t.Fatalf("attempt set aside = %#v, want it set aside as drift", attempt.SetAside)
	}
	if generation := f.Generations()[0]; generation.Invalidated == nil || generation.Invalidated.ObservedTarget != moved {
		t.Fatalf("generation 1 invalidation = %#v, want it naming the main it moved to (%s)", generation.Invalidated, moved)
	}
	if f.Run.SaveCount() != 0 || landing.Handback != nil {
		t.Fatal("the refusal wrote to the run or handed the entry back, which is where a repair would be charged")
	}

	// The candidate is built again on main as it stands, and that one lands.
	f.Forge.MergeErr = nil
	fresh := f.Verify()
	if fresh.Number != 2 || fresh.TargetBase != moved {
		t.Fatalf("fresh generation %d on %s, want 2 on the moved main %s", fresh.Number, fresh.TargetBase, moved)
	}
	if landed, err := f.Promote(); err != nil || !landed.Landed {
		t.Fatalf("Promote() of the rebuilt candidate = %#v, %v; want it landed", landed, err)
	}
	for _, merge := range f.Forge.MergeRequests() {
		if !merge.Directly {
			t.Fatalf("merges = %#v, want every one asked for directly", f.Forge.MergeRequests())
		}
	}
}

// A pull request GitHub would not merge yet is waited for with nothing asked
// for or written down, and one it reads as behind main is a moved main.
func TestTheQueueAsksForNoMergeGitHubWouldNotMakeNow(t *testing.T) {
	t.Parallel()

	t.Run("checks still running", func(t *testing.T) {
		t.Parallel()
		f := testharness.NewDirectMergeFixture(t)
		generation := f.Verify()
		f.Forge.MergeStatus = "BLOCKED"
		waiting, err := f.Promote()
		if err != nil || !strings.Contains(waiting.Waiting, "BLOCKED") || waiting.Landed || waiting.Drift {
			t.Fatalf("Promote() = %#v, %v; want it waiting on GitHub", waiting, err)
		}
		attempt, _ := f.Landing().Current()
		if _, asked := attempt.Mutation(runstate.MergeQueueRequestMerge); asked || len(f.Forge.MergeRequests()) != 0 {
			t.Fatalf("attempt = %#v, merges %#v; want no merge asked for or written down", attempt, f.Forge.MergeRequests())
		}
		f.Forge.MergeStatus = "CLEAN"
		if landed, err := f.Promote(); err != nil || !landed.Landed {
			t.Fatalf("Promote() once GitHub would merge = %#v, %v; want it landed", landed, err)
		}
		f.AssertLandedOnce(generation)
	})

	t.Run("behind main", func(t *testing.T) {
		t.Parallel()
		f := testharness.NewDirectMergeFixture(t)
		f.Verify()
		f.Forge.MergeStatus = "BEHIND"
		drifted, err := f.Promote()
		if err != nil || !drifted.Drift || drifted.Landed {
			t.Fatalf("Promote() = %#v, %v; want GitHub's reading taken as a moved main", drifted, err)
		}
		if len(f.Forge.MergeRequests()) != 0 || f.Run.SaveCount() != 0 {
			t.Fatal("a merge was asked for, or the run charged, on a pull request behind main")
		}
	})
}

// A candidate GitHub would not merge directly has the limits a merge GitHub
// holds has, so it never holds up the queue behind it without end: a check
// that failed on the change withdraws it at once, and so does waiting past
// triage.stuck_merge_age, counted from when its pull request was opened at the
// head of the queue. No merge is asked for either way.
func TestACandidateGitHubWouldNotMergeIsWithdrawnForAFailedCheck(t *testing.T) {
	t.Parallel()

	f := testharness.NewDirectMergeFixture(t)
	f.Forge.MergeStatus = "BLOCKED"
	withdrawer := &testharness.WithdrawingForge{Forge: f.Forge.Forge}
	f.Promoter.Withdrawer = withdrawer
	repair := &testharness.RecordingRepair{}
	f.Promoter.Repair = repair
	f.Promoter.Checks = &testharness.HeldChecks{F: f, Reading: testharness.FailingBuild(9001, "feature.txt"), Log: testharness.QueueTestLog}
	f.Verify()

	pass := f.PassAt(0)
	if pass.Outcome != runstate.MergeQueuePassHandedBack || repair.Count() != 1 {
		t.Fatalf("Pass() = %#v, handed back %d; want the candidate withdrawn at once for its failed check", pass, repair.Count())
	}
	if len(f.Forge.MergeRequests()) != 0 || withdrawer.Count() != 0 {
		t.Fatalf("merges %#v, merges withdrawn %d; want nothing asked of GitHub, because no merge was asked for", f.Forge.MergeRequests(), withdrawer.Count())
	}
	reason := f.Landing().Handback.Reason
	for _, want := range []string{"withdrawn before any merge was asked for", "GitHub's checks on pull request"} {
		if !strings.Contains(reason, want) {
			t.Errorf("handback does not say %q:\n%s", want, reason)
		}
	}
}

func TestACandidateGitHubWouldNotMergeIsWithdrawnPastTheStuckMergeLimit(t *testing.T) {
	t.Parallel()

	f := testharness.NewDirectMergeFixture(t)
	f.Forge.MergeStatus = "BLOCKED"
	repair := &testharness.RecordingRepair{}
	f.Promoter.Repair = repair
	f.Promoter.Withdrawer = &testharness.WithdrawingForge{Forge: f.Forge.Forge}
	f.Verify()

	// Half an hour in, within the one hour limit PassAt sets, it waits.
	pass := f.PassAt(30 * time.Minute)
	if pass.Outcome != runstate.MergeQueuePassWaiting || !strings.Contains(pass.Says, "BLOCKED") || f.Landing().Handback != nil {
		t.Fatalf("Pass() = %#v, want it waiting on GitHub within the limit", pass)
	}
	// An hour and a half in, it is withdrawn, saying how long GitHub would
	// not merge it.
	pass = f.PassAt(90 * time.Minute)
	if pass.Outcome != runstate.MergeQueuePassHandedBack || repair.Count() != 1 {
		t.Fatalf("Pass() = %#v, handed back %d; want the candidate withdrawn past the limit", pass, repair.Count())
	}
	if len(f.Forge.MergeRequests()) != 0 {
		t.Fatalf("merges = %#v, want none asked for", f.Forge.MergeRequests())
	}
	attempt, _ := f.Landing().Current()
	if attempt.SetAside == nil || !strings.Contains(attempt.SetAside.Reason, "GitHub would not merge its pull request for 1 hour 30 minutes after the harness opened it, or last asked") ||
		!strings.Contains(attempt.SetAside.Reason, "longer than the 1 hour a merge may wait") {
		t.Fatalf("set aside = %#v, want how long GitHub would not merge it said in words", attempt.SetAside)
	}
}

// The same change withdrawn a second time with no merge asked for is set aside
// for the development manager, as one withdrawn from GitHub twice is.
func TestACandidateGitHubWouldNotMergeTwiceIsSetAsideForTheDevelopmentManager(t *testing.T) {
	t.Parallel()

	f := testharness.NewDirectMergeFixture(t)
	f.Forge.MergeStatus = "BLOCKED"
	repair := &testharness.RecordingRepair{}
	f.Promoter.Repair = repair
	f.Promoter.Withdrawer = &testharness.WithdrawingForge{Forge: f.Forge.Forge}
	f.Verify()
	if waiting, err := f.Promote(); err != nil || !waiting.NotMergeable {
		t.Fatalf("Promote() = %#v, %v; want it waiting on GitHub", waiting, err)
	}
	f.WithdrawAndPass(f.Entry.EntryID, "GitHub would not merge it for too long")
	again := f.AdmitAgain(f.Entry.ApprovedHead)
	f.WithdrawAndPass(again.EntryID, "GitHub would not merge it for too long")
	if handback := f.Landing().Handback; repair.Count() != 1 || len(repair.Reported) != 1 || handback == nil || !handback.IsSetAside() {
		t.Fatalf("handed back %d, reported %d, hand-back %#v; want the second withdrawal set aside", repair.Count(), len(repair.Reported), handback)
	}
}

// stoppingMergeState is a session stopped while GitHub is asked whether it
// would merge: the read ends with the step's context.
type stoppingMergeState struct{ stop context.CancelFunc }

func (s stoppingMergeState) MergeState(ctx context.Context, _ int) (string, error) {
	s.stop()
	return "", ctx.Err()
}

// An answer that could not be read is never taken as GitHub being ready:
// nothing is asked for or written down, and the next pass that reads it lands
// the candidate.
func TestAnUnreadableMergeStateAsksForNoMergeAndTheNextPassLandsTheCandidate(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name  string
		state string
		err   error
		away  bool
		stops bool
	}{
		{name: "GitHub out of reach", state: "CLEAN", err: orchestratortest.ConnectionReset("gh pr view"), away: true},
		{name: "another failure", state: "CLEAN", err: errors.New("decode the merge state of pull request 1: unexpected end of JSON input")},
		{name: "an empty answer"},
		{name: "the session stopped", stops: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := testharness.NewDirectMergeFixture(t)
			generation := f.Verify()
			f.Forge.MergeStatus, f.Forge.MergeStateErr = tc.state, tc.err
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			defer cancel()
			if tc.stops {
				f.Promoter.Mergeable = stoppingMergeState{stop: cancel}
			}
			waiting, err := f.Promoter.Promote(ctx, testharness.QueueKey)
			switch {
			case tc.stops:
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("Promote() = %#v, %v; want the stopped step's own error", waiting, err)
				}
			case err != nil || waiting.Waiting == "" || waiting.Landed || waiting.Drift || waiting.Unresolved != "" ||
				(waiting.GitHubWait != nil) != tc.away || waiting.NotMergeable == tc.away:
				t.Fatalf("Promote() = %#v, %v; want it waiting on GitHub's answer", waiting, err)
			}
			attempt, _ := f.Landing().Current()
			if _, asked := attempt.Mutation(runstate.MergeQueueRequestMerge); asked || len(f.Forge.MergeRequests()) != 0 {
				t.Fatalf("attempt = %#v, merges %#v; want no merge asked for or written down", attempt, f.Forge.MergeRequests())
			}
			f.Forge.MergeStatus, f.Forge.MergeStateErr = "CLEAN", nil
			f.Promoter.Mergeable = f.Forge.Forge
			if landed, err := f.Promote(); err != nil || !landed.Landed {
				t.Fatalf("Promote() once GitHub answered = %#v, %v; want it landed", landed, err)
			}
			f.AssertLandedOnce(generation)
		})
	}
}
