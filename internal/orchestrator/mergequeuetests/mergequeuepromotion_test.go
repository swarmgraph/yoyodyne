package mergequeuetests

// The merge queue's promotion: only the verified candidate lands, a target
// that moves is drift and nothing else, every mutation is on the record before
// it is asked for, and a process that stops anywhere leaves a record the next
// one finishes from without asking for anything twice.

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/testharness"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/queuemode"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func TestATargetThatMovesIsDriftThatNeedsFreshVerificationAndChargesNothing(t *testing.T) {
	t.Parallel()

	for _, moment := range []string{"during the checks", "during the review", "after verification", "immediately before the move"} {
		t.Run(moment, func(t *testing.T) {
			t.Parallel()
			f := testharness.NewPromotionFixture(t, testharness.LandLocally)
			moved := ""
			move := func() {
				testharness.MoveTarget(t, f.Repository, "elsewhere.txt")
				moved = f.Local("main")
			}
			switch moment {
			case "during the checks":
				f.Checks.Before = func(call int) {
					if call == 1 {
						move()
					}
				}
			case "during the review":
				f.Reviewer.Before = func(call int) {
					if call == 1 {
						move()
					}
				}
			}
			first := f.Verify()
			if moment == "after verification" {
				move()
			}
			if moment == "immediately before the move" {
				f.Lander.BeforeMove = move
			}
			promoted, err := f.Promote()
			if err != nil {
				t.Fatalf("Promote() error = %v", err)
			}
			if moment == "during the checks" || moment == "during the review" {
				// The worker already refused the stale candidate and verified a
				// fresh one on the moved target; that one is what lands.
				if first.Number != 2 || first.TargetBase != moved || !promoted.Landed {
					t.Fatalf("generation %d on %s, promotion %#v; want generation 2 on the moved target, landed", first.Number, first.TargetBase, promoted)
				}
				f.AssertLandedOnce(first)
				return
			}
			if !promoted.Drift || promoted.Landed {
				t.Fatalf("Promote() = %#v, want drift and nothing landed", promoted)
			}
			if f.Local("main") != moved {
				t.Fatalf("main = %s, want it left where it moved to (%s)", f.Local("main"), moved)
			}
			if generation := f.Generations()[0]; generation.Invalidated == nil || generation.Invalidated.Reason != runstate.MergeQueueTargetMoved || generation.Invalidated.ObservedTarget != moved {
				t.Fatalf("generation 1 = %#v, want it invalidated by the move", generation.Invalidated)
			}
			if f.Run.SaveCount() != 0 {
				t.Fatal("drift wrote to the run, which is where a repair would be charged")
			}
			// A stale verdict authorizes nothing: promoting again refuses until a
			// fresh generation is verified, and then lands that one.
			again, err := f.Promote()
			if err != nil || again.Refusal == "" || again.Landed {
				t.Fatalf("Promote() with only a stale generation = %#v, %v; want a refusal", again, err)
			}
			fresh := f.Verify()
			if fresh.Number != 2 || fresh.TargetBase != moved {
				t.Fatalf("fresh generation %d on %s, want 2 on %s", fresh.Number, fresh.TargetBase, moved)
			}
			if _, err := f.Promote(); err != nil {
				t.Fatalf("Promote() of the fresh generation error = %v", err)
			}
			if f.Local("main") != fresh.Candidate {
				t.Fatalf("main = %s, want the fresh candidate", f.Local("main"))
			}
			f.AssertLandedOnce(fresh)
		})
	}
}

func TestACandidateReachingAProtectedPathTheItemDoesNotGrantLandsNothing(t *testing.T) {
	t.Parallel()

	f := testharness.NewPromotionFixture(t, testharness.LandLocally)
	generation := f.Verify()
	base := f.Local("main")
	// The project keeps a protected home where the candidate's change lands.
	f.Worker.Pipeline.Config.Product.Designs = "feature.txt"
	refused, err := f.Promote()
	if err != nil || !strings.Contains(refused.Refusal, "feature.txt") || refused.Landed {
		t.Fatalf("Promote() = %#v, %v; want the protected path refused", refused, err)
	}
	attempt, _ := f.Landing().Current()
	if f.Local("main") != base || len(attempt.Mutations) != 0 {
		t.Fatalf("main %s, attempt %#v; want nothing moved or asked for", f.Local("main"), attempt)
	}
	// The item granting the path is what lets the same candidate land.
	f.Tracker.Item.Description += "\nprotected-path grant: feature.txt"
	landed, err := f.Promote()
	if err != nil || !landed.Landed {
		t.Fatalf("Promote() with the path granted = %#v, %v", landed, err)
	}
	f.AssertLandedOnce(generation)
}

func TestADriftLeftUnrecordedIsRecordedUnderThePromotionLease(t *testing.T) {
	t.Parallel()

	f := testharness.NewPromotionFixture(t, testharness.LandUnprotected)
	generation := f.Verify()
	base := f.Local("main")
	// The target moves between the last read and the move, so the move is
	// refused; the record of the drift that follows is then lost.
	f.Lander.BeforeMove = func() { testharness.MoveTarget(t, f.Repository, "elsewhere.txt") }
	lost := false
	f.Records.Fail = func(g runstate.MergeQueueGeneration) (bool, error) {
		if g.Invalidated != nil && !lost {
			lost = true
			return false, errors.New("the disk refused the write")
		}
		return false, nil
	}
	if _, err := f.Promote(); err == nil {
		t.Fatal("Promote() = nil, want the lost drift record reported")
	}
	attempt, _ := f.Landing().Current()
	if record, found := attempt.Mutation(runstate.MergeQueueMoveTarget); !found || record.Settled == nil || record.Settled.Result != runstate.MergeQueueMutationNotMade || attempt.SetAside != nil {
		t.Fatalf("attempt = %#v, want the refused move recorded and the attempt still standing", attempt)
	}
	// The target comes back to the base, so taking up the drift catches the
	// local target up onto the remote, which it may do only under the lease.
	testharness.RunPipelineGit(t, f.Repository, "reset", "--hard", base)
	catchUps := f.CatchUps
	drifted, err := f.Promote()
	if err != nil || !drifted.Drift || drifted.Landed {
		t.Fatalf("Promote() = %#v, %v; want the drift recorded and nothing landed", drifted, err)
	}
	if f.CatchUps == catchUps {
		t.Fatal("taking up the drift did not catch the target up, so the lease was not exercised")
	}
	if f.Generations()[0].Invalidated == nil || f.Local("main") != base || f.Local("main") == generation.Candidate {
		t.Fatal("want generation 1 invalidated and main left at its base")
	}
}

func TestAProtectedTargetLandsThroughThePullRequestAndFollowsOnlyAfterConfirmation(t *testing.T) {
	t.Parallel()

	f := testharness.NewPromotionFixture(t, testharness.LandProtected)
	generation := f.Verify()
	base := f.Local("main")
	f.Forge.QueueMerge = true
	f.Forge.OnMerge = func() {
		if f.Local("main") != base {
			t.Errorf("main moved to %s before the forge was asked to merge", f.Local("main"))
		}
		if !f.PromotionLeaseHeld() {
			t.Error("the merge was asked for outside the promotion lease")
		}
	}

	waiting, err := f.Promote()
	if err != nil || waiting.Waiting == "" || waiting.Landed {
		t.Fatalf("Promote() = %#v, %v; want the queued merge waited for", waiting, err)
	}
	// The forge's wait is not held under the promotion lease, and nothing local
	// moved while the forge has not merged.
	if f.PromotionLeaseHeld() {
		t.Fatal("the promotion lease is held while the forge holds the merge queued")
	}
	if f.Local("main") != base {
		t.Fatal("the protected target moved before its landing was confirmed")
	}
	// An entry whose promotion is under way is not verified again beside it.
	if verification, err := f.Work(); err != nil || verification.Entry.EntryID != "" {
		t.Fatalf("Work() during the promotion = %#v, %v; want the entry left to its promotion", verification, err)
	}
	opened := f.Forge.OpenedRequests()
	if len(opened) != 1 || opened[0].Head != runstate.MergeQueueCandidateBranch(f.Entry.EntryID) || opened[0].Base != "main" {
		t.Fatalf("opened = %#v, want one pull request carrying the candidate branch", opened)
	}
	if merges := f.Forge.MergeRequests(); len(merges) != 1 || merges[0].HeadCommit != generation.Candidate || merges[0].Method != publish.MergeCommit {
		t.Fatalf("merges = %#v, want one pinned to the candidate", merges)
	}
	if published, _, _ := f.Lander.QueueCandidateBranchCommit(context.Background(), opened[0].Head); published != generation.Candidate {
		t.Fatalf("candidate branch carries %s, want the candidate", published)
	}

	f.Forge.PerformQueuedMerge(t)
	landed, err := f.Promote()
	if err != nil || !landed.Landed || !landed.Completed {
		t.Fatalf("Promote() after the merge = %#v, %v; want it landed and completed", landed, err)
	}
	remote := testharness.GitLine(t, f.Remote, "rev-parse", "main")
	if parents := testharness.GitLine(t, f.Remote, "rev-list", "--parents", "-n", "1", remote); parents != remote+" "+base+" "+generation.Candidate {
		t.Fatalf("the forge's merge has parents %q, want the base then the candidate itself", parents)
	}
	if f.Local("main") != remote {
		t.Fatalf("main = %s, want it fast-forwarded onto the forge's landing %s", f.Local("main"), remote)
	}
	if len(f.Forge.MergeRequests()) != 1 {
		t.Fatal("the merge was asked for again")
	}
	completion := f.AssertLandedOnce(generation).Completion
	if completion.Path != runstate.MergeQueueLandThroughPullRequest || completion.RemoteMerge != remote || completion.PullRequest == "" {
		t.Fatalf("completion = %#v, want the pull-request path and the forge's merge named", completion)
	}
}

// assertNothingLanded checks that no part of the entry's landing is recorded:
// not on its landing record, its run, or its work item.
func assertNothingLanded(t *testing.T, f *testharness.PromotionFixture) {
	t.Helper()
	landing := f.Landing()
	for _, attempt := range landing.Attempts {
		if attempt.Landed != nil {
			t.Fatalf("attempt %d records a landing %#v, want none", attempt.Number, attempt.Landed)
		}
	}
	if landing.Completion != nil || landing.Handback != nil {
		t.Fatalf("landing = %#v, want no completion and the entry still in the queue", landing)
	}
	if f.Run.LatestSaved().Integration != nil || f.Tracker.Closed {
		t.Fatal("the run or the work item records a landing GitHub has not reported")
	}
}

// GitHub taking a merge is not the merge: the landing is recorded only once
// GitHub reports the pull request merged, and until then each pass waits and
// asks for nothing again.
func TestALandingIsRecordedOnlyOnceGitHubReportsThePullRequestMerged(t *testing.T) {
	t.Parallel()

	f := testharness.NewPromotionFixture(t, testharness.LandProtected)
	generation := f.Verify()
	f.Forge.OpenReplies = 2
	for pass := 1; pass <= 2; pass++ {
		waiting, err := f.Promote()
		if err != nil || waiting.Landed || !strings.Contains(waiting.Waiting, "does not report it merged yet") {
			t.Fatalf("pass %d: Promote() = %#v, %v; want the merge waited for", pass, waiting, err)
		}
		if len(f.Forge.MergeRequests()) != 1 {
			t.Fatalf("pass %d: the merge was asked for %d times, want once", pass, len(f.Forge.MergeRequests()))
		}
		assertNothingLanded(t, f)
	}
	if landed, err := f.Promote(); err != nil || !landed.Landed || !landed.Completed {
		t.Fatalf("Promote() once GitHub reports the merge = %#v, %v; want it landed", landed, err)
	}
	f.AssertLandedOnce(generation)
}

// A merge GitHub refuses, and one it holds and then drops, record no landing.
func TestAMergeGitHubRefusesOrNeverMakesRecordsNoLanding(t *testing.T) {
	t.Parallel()

	t.Run("refused", func(t *testing.T) {
		t.Parallel()
		f := testharness.NewPromotionFixture(t, testharness.LandProtected)
		f.Verify()
		f.Forge.MergeErr = publish.MergeRefused{Number: 1, Method: publish.MergeCommit, Status: "BLOCKED", Reason: "a required review is missing"}
		for pass := 1; pass <= 2; pass++ {
			if refused, err := f.Promote(); err != nil || refused.Landed {
				t.Fatalf("pass %d: Promote() = %#v, %v; want nothing landed", pass, refused, err)
			}
			assertNothingLanded(t, f)
		}
	})
	t.Run("held and dropped", func(t *testing.T) {
		t.Parallel()
		f := testharness.NewPromotionFixture(t, testharness.LandProtected)
		f.Verify()
		f.Forge.QueueMerge = true
		if held, err := f.Promote(); err != nil || held.Waiting == "" || held.Landed {
			t.Fatalf("Promote() = %#v, %v; want the held merge waited for", held, err)
		}
		assertNothingLanded(t, f)
		f.Forge.DropQueuedMerge()
		if dropped, err := f.Promote(); err != nil || !dropped.Dropped || dropped.Landed {
			t.Fatalf("Promote() after the drop = %#v, %v; want the drop reported", dropped, err)
		}
		assertNothingLanded(t, f)
	})
}

// A candidate the forge merges onto a target that moved since it was checked
// is not the revision that was checked, and the landing files one critical
// report naming the merge. One merged on the base it was checked on files none.
func TestALandingThroughAPullRequestIsConfirmedAgainstTheCheckedBase(t *testing.T) {
	t.Parallel()
	for _, moved := range []bool{false, true} {
		name := "on the recorded base"
		if moved {
			name = "after the target moved"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := testharness.NewPromotionFixture(t, testharness.LandProtected)
			reports := &testharness.KeptMergeReports{}
			f.Promoter.Pipeline.Reports = reports
			f.Verify()
			f.Forge.QueueMerge = true
			if waiting, err := f.Promote(); err != nil || waiting.Waiting == "" {
				t.Fatalf("Promote() = %#v, %v; want the queued merge waited for", waiting, err)
			}
			if moved {
				testharness.PushUnrelatedCommit(t, f.Remote)
			}
			f.Forge.PerformQueuedMerge(t)
			if landed, err := f.Promote(); err != nil || !landed.Landed {
				t.Fatalf("Promote() after the merge = %#v, %v; want it landed", landed, err)
			}
			merge := testharness.GitLine(t, f.Remote, "rev-parse", "main")
			switch {
			case !moved && len(reports.Kept) != 0:
				t.Fatalf("reports = %#v, want none for a merge on the recorded base", reports.Kept)
			case moved && (len(reports.Kept) != 1 || reports.Kept[0].Severity != report.SeverityCritical || !strings.Contains(reports.Kept[0].Message, merge)):
				t.Fatalf("reports = %#v, want one critical report naming the merge %s", reports.Kept, merge)
			}
		})
	}
}

// A change already admitted when its target comes to require the forge's own
// merge queue is not landed while the requirement stands: its verified
// candidate waits with its gate kept, nothing is asked of the forge, and the
// first reading that finds the requirement removed lands exactly that
// candidate.
func TestAVerifiedCandidateWaitsWhileItsTargetRequiresTheForgesQueue(t *testing.T) {
	t.Parallel()

	f := testharness.NewPromotionFixture(t, testharness.LandProtected)
	generation := f.Verify()
	base := f.Local("main")
	required := testharness.HeldForge{"main": true}
	f.Promoter.Forge = required

	waiting, err := f.Promote()
	if err != nil || !strings.Contains(waiting.Waiting, "requires the forge's own merge queue") || waiting.Landed {
		t.Fatalf("Promote() = %#v, %v; want the candidate waiting on the requirement", waiting, err)
	}
	if len(f.Landing().Attempts) != 0 || len(f.Forge.OpenedRequests()) != 0 || len(f.Forge.MergeRequests()) != 0 || f.Local("main") != base {
		t.Fatal("something was intended, opened, merged, or moved while the requirement stood")
	}
	if err := generation.Gate(f.Configured()); err != nil {
		t.Fatalf("the waiting candidate lost its gate: %v", err)
	}

	required["main"] = false
	f.Forge.QueueMerge = true
	if waiting, err := f.Promote(); err != nil || waiting.Waiting == "" || strings.Contains(waiting.Waiting, "requires the forge's own merge queue") {
		t.Fatalf("Promote() once the requirement is gone = %#v, %v; want the merge asked for", waiting, err)
	}
	f.Forge.PerformQueuedMerge(t)
	if landed, err := f.Promote(); err != nil || !landed.Landed || !landed.Completed {
		t.Fatalf("Promote() after the merge = %#v, %v; want the same candidate landed", landed, err)
	}
	f.AssertLandedOnce(generation)
}

// Once the queue lands a change, the run's own pull request is closed naming
// what landed it, and both the run's branch and the queue's candidate branch
// are deleted from the remote, so nothing is left open for the development
// manager's forge check to flag.
func TestALandingClosesTheRunsPullRequestAndDeletesBothBranches(t *testing.T) {
	t.Parallel()

	f := testharness.NewPromotionFixture(t, testharness.LandProtected)
	generation := f.Verify()
	runBranch := "yoyodyne/yoyodyne-task/run"
	testharness.RunPipelineGit(t, f.Repository, "push", "origin", f.Entry.ApprovedHead+":refs/heads/"+runBranch)
	run := f.Run.AdmittedRun.State
	run.PullRequest = &runstate.PullRequest{Number: 41, URL: "https://forge.example/pull/41", Branch: runBranch, HeadCommit: f.Entry.ApprovedHead, State: "OPEN"}
	f.Run.AdmittedRun.State = run
	f.Forge.Hold(runBranch, publish.PullRequest{Number: 41, State: "OPEN", HeadCommit: f.Entry.ApprovedHead})
	f.Promoter.Retire = orchestrator.MergeQueuePublicationRetirer{Store: f.Run, Forge: f.Forge, Branches: f.Lander}
	f.Forge.QueueMerge = true

	if _, err := f.Promote(); err != nil {
		t.Fatalf("Promote() error = %v", err)
	}
	f.Forge.PerformQueuedMerge(t)
	landed, err := f.Promote()
	if err != nil || !landed.Landed || !landed.Completed || landed.Untidied != "" {
		t.Fatalf("Promote() after the merge = %#v, %v; want it landed and tidied", landed, err)
	}
	closed := f.Forge.ClosedRequests()
	if len(closed) != 1 || closed[0].Number != 41 || !strings.Contains(closed[0].Comment, f.Entry.EntryID) {
		t.Fatalf("closed = %#v, want the run's own request closed naming the queue entry", closed)
	}
	for _, branch := range []string{runBranch, runstate.MergeQueueCandidateBranch(f.Entry.EntryID)} {
		if refs := testharness.GitLine(t, f.Remote, "for-each-ref", "refs/heads/"+branch); refs != "" {
			t.Fatalf("%s is still on the remote: %s", branch, refs)
		}
	}
	if saved := f.Run.LatestSaved(); saved.PullRequest == nil || !strings.Contains(saved.PullRequest.Superseded, f.Entry.EntryID) || saved.Integration == nil || saved.Integration.TargetCommit != generation.Candidate {
		t.Fatalf("run = %#v, want its landing and the closed request recorded", saved.PullRequest)
	}
}

func TestAnUnprotectedPublishedTargetMovesLocallyAndThenMergesThePullRequest(t *testing.T) {
	t.Parallel()

	f := testharness.NewPromotionFixture(t, testharness.LandUnprotected)
	generation := f.Verify()
	f.Forge.OnMerge = func() {
		if f.Local("main") != generation.Candidate {
			t.Errorf("main is at %s when the forge is asked to merge, want the candidate already promoted", f.Local("main"))
		}
	}
	promoted, err := f.Promote()
	if err != nil || !promoted.Landed || !promoted.Completed {
		t.Fatalf("Promote() = %#v, %v; want it landed", promoted, err)
	}
	remote := testharness.GitLine(t, f.Remote, "rev-parse", "main")
	if f.Local("main") != remote || testharness.GitLine(t, f.Remote, "rev-parse", remote+"^2") != generation.Candidate {
		t.Fatalf("main = %s and the remote %s, want both on the forge's merge of the candidate", f.Local("main"), remote)
	}
	if path := f.AssertLandedOnce(generation).Completion.Path; path != runstate.MergeQueueLandLocallyThenPullRequest {
		t.Fatalf("path = %s", path)
	}
}

func TestAPromotionStoppedAroundAnyMutationIsFinishedWithoutAskingTwice(t *testing.T) {
	t.Parallel()

	cases := []struct {
		way      testharness.LandingWay
		mutation runstate.MergeQueueMutation
		when     string
		// stuck is a mutation whose outcome observation cannot establish, which
		// is kept as it is rather than asked for again.
		stuck bool
	}{
		{testharness.LandLocally, runstate.MergeQueueMoveTarget, "before", false},
		{testharness.LandLocally, runstate.MergeQueueMoveTarget, "after", false},
		{testharness.LandUnprotected, runstate.MergeQueuePushCandidate, "before", false},
		{testharness.LandProtected, runstate.MergeQueuePushCandidate, "before", false},
		{testharness.LandProtected, runstate.MergeQueuePushCandidate, "after", false},
		{testharness.LandProtected, runstate.MergeQueueOpenPullRequest, "before", false},
		{testharness.LandProtected, runstate.MergeQueueOpenPullRequest, "after", false},
		{testharness.LandProtected, runstate.MergeQueueRequestMerge, "before", true},
		{testharness.LandProtected, runstate.MergeQueueRequestMerge, "after", false},
		{testharness.LandProtected, runstate.MergeQueueFollowTarget, "before", false},
		{testharness.LandProtected, runstate.MergeQueueFollowTarget, "after", false},
	}
	for _, c := range cases {
		t.Run(string(c.mutation)+" "+c.when+map[testharness.LandingWay]string{testharness.LandLocally: " locally", testharness.LandUnprotected: " unprotected", testharness.LandProtected: " protected"}[c.way], func(t *testing.T) {
			t.Parallel()
			f := testharness.NewPromotionFixture(t, c.way)
			generation := f.Verify()
			if c.mutation == runstate.MergeQueueOpenPullRequest || c.mutation == runstate.MergeQueueRequestMerge {
				f.Forge.Stop[c.mutation] = c.when
			} else {
				f.Lander.Stop[c.mutation] = c.when
			}
			if _, err := f.Promote(); !errors.Is(err, testharness.ErrStopped) {
				t.Fatalf("Promote() error = %v, want the stop", err)
			}
			// The record says the mutation was asked for, and not how it went.
			attempt, _ := f.Landing().Current()
			record, unsettled := attempt.Unsettled()
			if !unsettled || record.Mutation != c.mutation {
				t.Fatalf("attempt = %#v, want the %s recorded and unsettled", attempt, c.mutation)
			}

			// The next process finishes it.
			again, err := f.Promote()
			if c.stuck {
				if err != nil || again.Unresolved == "" || again.Landed {
					t.Fatalf("Promote() after the stop = %#v, %v; want the merge kept unresolved", again, err)
				}
				if len(f.Forge.MergeRequests()) != 0 {
					t.Fatal("a merge whose request may have been lost was asked for again")
				}
				if third, err := f.Promote(); err != nil || third.Unresolved == "" || len(f.Forge.MergeRequests()) != 0 {
					t.Fatalf("Promote() again = %#v, %v; want it still kept as it is", third, err)
				}
				return
			}
			if err != nil || !again.Landed || !again.Completed {
				t.Fatalf("Promote() after the stop = %#v, %v; want it landed and completed", again, err)
			}
			landing := f.AssertLandedOnce(generation)
			if len(landing.Recoveries) == 0 || landing.Recoveries[0].Mutation != c.mutation {
				t.Fatalf("recoveries = %#v, want the %s's recovery recorded", landing.Recoveries, c.mutation)
			}
			if f.Forge != nil {
				if merges := f.Forge.MergeRequests(); len(merges) != 1 {
					t.Fatalf("the forge was asked to merge %d times, want once", len(merges))
				}
				if opened := f.Forge.OpenedRequests(); len(opened) > 2 {
					t.Fatalf("pull requests asked for %d times", len(opened))
				}
			}
		})
	}
}

func TestAMergeTheForgeMadeIsCompletedWhenItsRecordWasLost(t *testing.T) {
	t.Parallel()

	f := testharness.NewPromotionFixture(t, testharness.LandProtected)
	generation := f.Verify()
	// The forge merges, and the record of that answer never saves.
	lost := false
	f.Landings.Fail = func(landing runstate.MergeQueueLanding) (bool, error) {
		attempt, _ := landing.Current()
		record, found := attempt.Mutation(runstate.MergeQueueRequestMerge)
		if !lost && found && record.Settled != nil {
			lost = true
			return false, errors.New("the disk refused the write")
		}
		return false, nil
	}
	if _, err := f.Promote(); err == nil {
		t.Fatal("Promote() = nil, want the failed record reported")
	}
	if len(f.Forge.MergeRequests()) != 1 || !f.Forge.Merged {
		t.Fatal("the forge did not merge")
	}
	landed, err := f.Promote()
	if err != nil || !landed.Landed {
		t.Fatalf("Promote() = %#v, %v; want the merge found and the landing completed", landed, err)
	}
	f.AssertLandedOnce(generation)
	if len(f.Forge.MergeRequests()) != 1 {
		t.Fatal("the merge was asked for again")
	}
}

func TestAnUncertainSaveIsReadBackBeforeAnythingIsAskedFor(t *testing.T) {
	t.Parallel()

	f := testharness.NewPromotionFixture(t, testharness.LandLocally)
	generation := f.Verify()
	base := f.Local("main")
	// The move is written down, the write says it may not have landed, and
	// nothing is moved on the strength of it.
	uncertain := false
	f.Landings.Fail = func(landing runstate.MergeQueueLanding) (bool, error) {
		attempt, _ := landing.Current()
		if _, found := attempt.Mutation(runstate.MergeQueueMoveTarget); found && !uncertain {
			uncertain = true
			return true, runstate.ErrMergeQueueLandingSaveUncertain
		}
		return false, nil
	}
	if _, err := f.Promote(); !errors.Is(err, runstate.ErrMergeQueueLandingSaveUncertain) {
		t.Fatalf("Promote() error = %v, want the uncertain save", err)
	}
	if f.Local("main") != base {
		t.Fatal("the target moved on a record that may not have saved")
	}
	landed, err := f.Promote()
	if err != nil || !landed.Landed {
		t.Fatalf("Promote() = %#v, %v", landed, err)
	}
	landing := f.AssertLandedOnce(generation)
	if len(landing.Attempts) != 2 || landing.Attempts[0].SetAside == nil || landing.Attempts[0].SetAside.Drift {
		t.Fatalf("attempts = %#v, want the interrupted one set aside, not as drift, and a second that landed", landing.Attempts)
	}
}

func TestAPartialCompletionMakesOnlyWhatIsMissing(t *testing.T) {
	t.Parallel()

	f := testharness.NewPromotionFixture(t, testharness.LandLocally)
	generation := f.Verify()
	f.Run.FailSaves = 1
	if _, err := f.Promote(); err == nil {
		t.Fatal("Promote() = nil, want the run's refusal reported")
	}
	queued := f.Landing().Completion
	if queued == nil || queued.RunAt != nil || queued.WorkItemAt != nil {
		t.Fatalf("completion = %#v, want only the queue's part made", queued)
	}
	// The run is recorded, and the record that says so is lost.
	lost := false
	f.Landings.Fail = func(landing runstate.MergeQueueLanding) (bool, error) {
		if c := landing.Completion; c != nil && c.RunAt != nil && !lost {
			lost = true
			return false, errors.New("the disk refused the write")
		}
		return false, nil
	}
	if _, err := f.Promote(); err == nil {
		t.Fatal("Promote() = nil, want the lost record reported")
	}
	f.Tracker.CompleteFailures, f.Tracker.TransientCompleteErr = 1, errors.New("the tracker is busy")
	// A tracker that refuses holds up nothing: the landing is reported as not
	// yet recorded on its work item, and the next call tries it again.
	if refused, err := f.Promote(); err != nil || refused.Completed || !strings.Contains(refused.Unrecorded, "the tracker is busy") {
		t.Fatalf("Promote() = %#v, %v; want the work item's refusal reported as not yet recorded", refused, err)
	}
	// The refused closure changed nothing on the item; only the one that goes
	// through is counted.
	f.Tracker.Calls = nil
	done, err := f.Promote()
	if err != nil || !done.Completed {
		t.Fatalf("Promote() = %#v, %v", done, err)
	}
	landing := f.AssertLandedOnce(generation)
	if !landing.Completion.QueueAt.Equal(queued.QueueAt) || len(landing.Attempts) != 1 {
		t.Fatalf("landing = %#v, want the one attempt and the first completion record kept", landing)
	}
}

func TestOnlyOneProcessPromotesAQueue(t *testing.T) {
	t.Parallel()

	f := testharness.NewPromotionFixture(t, testharness.LandLocally)
	generation := f.Verify()
	held, ok, err := f.Queue.LeaseWorker(context.Background(), testharness.QueueKey)
	if err != nil || !ok {
		t.Fatalf("LeaseWorker() = %v, %v", ok, err)
	}
	base := f.Local("main")
	if _, err := f.Promote(); !errors.Is(err, orchestrator.ErrMergeQueueWorkerBusy) {
		t.Fatalf("Promote() error = %v, want the queue reported busy", err)
	}
	if f.Local("main") != base || len(f.Landing().Attempts) != 0 {
		t.Fatal("a promotion that does not hold the queue moved or recorded something")
	}
	_ = held.Release()

	var wg sync.WaitGroup
	results := make([]error, 2)
	for index := range results {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			_, results[index] = f.Promoter.Promote(context.Background(), testharness.QueueKey)
		}(index)
	}
	wg.Wait()
	for _, err := range results {
		if err != nil && !errors.Is(err, orchestrator.ErrMergeQueueWorkerBusy) {
			t.Fatalf("Promote() error = %v", err)
		}
	}
	f.AssertLandedOnce(generation)
}

func TestWhatStopsARunsPromotionStopsTheQueues(t *testing.T) {
	t.Parallel()

	stops := map[string]func(f *testharness.PromotionFixture){
		"the operator's pause": func(f *testharness.PromotionFixture) {
			if _, err := f.Worker.Pipeline.Holds.(*runstate.OperatorHoldStore).Hold(testharness.BaseTime); err != nil {
				t.Fatal(err)
			}
		},
		"a hold on landing on the target": func(f *testharness.PromotionFixture) {
			holds, err := runstate.NewLandingHoldStore(t.TempDir(), "yoyodyne")
			if err != nil {
				t.Fatal(err)
			}
			hold, err := holds.Place("main", "cutting a release", time.Hour, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			f.Worker.Pipeline.LandingHolds = holds
			f.ExpectRefusal = hold.Says()
		},
		"a dependency added since": func(f *testharness.PromotionFixture) {
			f.Tracker.Item.Dependencies = []beads.Dependency{{ID: "yoyodyne-other", Type: "blocks", Status: "open"}}
		},
		"integration approved by a person now": func(f *testharness.PromotionFixture) {
			f.Worker.Pipeline.Config.Approvals.Integration = domain.ApprovalHuman
		},
		"somebody's unsaved work in the primary checkout": func(f *testharness.PromotionFixture) {
			testharness.WriteQueueFile(t, f.Repository, "other.txt", "somebody's unsaved edit\n")
		},
	}
	for name, stop := range stops {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := testharness.NewPromotionFixture(t, testharness.LandLocally)
			f.Verify()
			base := f.Local("main")
			stop(f)
			refused, err := f.Promote()
			if err != nil || refused.Refusal == "" || refused.Landed {
				t.Fatalf("Promote() = %#v, %v; want a refusal", refused, err)
			}
			if f.ExpectRefusal != "" && refused.Refusal != f.ExpectRefusal {
				t.Fatalf("refusal = %q, want %q", refused.Refusal, f.ExpectRefusal)
			}
			attempt, _ := f.Landing().Current()
			if f.Local("main") != base || len(attempt.Mutations) != 0 {
				t.Fatalf("main %s, attempt %#v; want nothing moved or asked for", f.Local("main"), attempt)
			}
			// Asking again refuses again, without intending another attempt.
			if again, err := f.Promote(); err != nil || again.Refusal == "" || len(f.Landing().Attempts) != 1 {
				t.Fatalf("Promote() again = %#v, %v with %d attempts; want the same refusal and one attempt", again, err, len(f.Landing().Attempts))
			}
		})
	}
}

func TestTheForgesQueueIsHandedOnlyAnEntryItStillGatesOnTheCombinedCommit(t *testing.T) {
	t.Parallel()

	f := testharness.NewPromotionFixture(t, testharness.LandProtected)
	// The fixture's own entry, in the harness's queue, lands first.
	first := f.Verify()
	if done, err := f.Promote(); err != nil || !done.Completed {
		t.Fatalf("Promote() of the harness entry = %#v, %v", done, err)
	}
	f.AssertLandedOnce(first)
	f.Forge.Merged, f.Forge.Queued = false, false

	// A second change is admitted to the forge's own queue, through the
	// selector, which chooses it only because the forge gates the combined
	// commit it lands.
	testharness.RunPipelineGit(t, f.Repository, "switch", "-c", "second", "main")
	testharness.WriteQueueFile(t, f.Repository, "second.txt", "second change\n")
	testharness.RunPipelineGit(t, f.Repository, "add", "second.txt")
	testharness.RunPipelineGit(t, f.Repository, "commit", "-m", "the second approved change")
	head := testharness.GitLine(t, f.Repository, "rev-parse", "HEAD")
	testharness.RunPipelineGit(t, f.Repository, "switch", "main")
	testharness.RunPipelineGit(t, f.Repository, "push", "origin", "refs/heads/second:refs/heads/second")
	harness := queuemode.Harness{PullRequests: true, CheckConfiguration: "the project's checks"}
	forgeQueue := &testharness.NativeQueue{Capabilities: testharness.QualifyingQueue(harness)}
	f.Promoter.Forge, f.Promoter.Harness = forgeQueue, harness
	runID, _ := runstate.NewRunID()
	admitted, err := (queuemode.Admitter{Queue: f.Queue, Forge: forgeQueue, Harness: harness}).Admit(context.Background(), runstate.MergeQueueAdmission{
		Key: testharness.QueueKey, WorkItemID: "yoyodyne-task", WorkItemTitle: "Add the feature", RunID: runID,
		ApprovedHead: head, IntegrationPolicy: "automatic",
	})
	if err != nil || admitted.Entry.Mode != runstate.MergeQueueForge {
		t.Fatalf("Admit() = %#v, %v; want the forge's queue chosen", admitted, err)
	}
	f.Run.AdmittedRun.State = runstate.State{RunID: runID, WorkItemID: "yoyodyne-task", Branch: "second"}
	f.Run.Saves = nil
	f.Tracker.Item.Status, f.Tracker.Closed, f.Tracker.Calls = "in_progress", false, nil

	// The forge now approves only the pull request's head: nothing is handed to
	// it, and nothing is asked of it.
	forgeQueue.Capabilities = testharness.HeadBoundQueue(harness)
	merges := len(f.Forge.MergeRequests())
	refused, err := f.Promote()
	if err != nil || refused.Refusal == "" || refused.Entry.EntryID != admitted.Entry.EntryID {
		t.Fatalf("Promote() = %#v, %v; want the forge's queue refused", refused, err)
	}
	if len(f.Forge.MergeRequests()) != merges {
		t.Fatal("a merge was asked of a queue that approves only the pull request's head")
	}

	forgeQueue.Capabilities = testharness.QualifyingQueue(harness)
	f.Forge.QueueMerge = true
	waiting, err := f.Promote()
	if err != nil || waiting.Waiting == "" {
		t.Fatalf("Promote() = %#v, %v; want the forge's queue waited on", waiting, err)
	}
	last := f.Forge.MergeRequests()[len(f.Forge.MergeRequests())-1]
	if last.HeadCommit != head || f.Forge.OpenedRequests()[len(f.Forge.OpenedRequests())-1].Head != "second" {
		t.Fatalf("merge %#v, want the run's own branch handed over pinned to the approved head", last)
	}
	f.Forge.PerformQueuedMerge(t)
	landed, err := f.Promote()
	if err != nil || !landed.Landed || !landed.Completed || landed.Attempt.Path != runstate.MergeQueueLandThroughForgeQueue {
		t.Fatalf("Promote() = %#v, %v; want the forge's landing confirmed and completed", landed, err)
	}
	if held, err := f.Lander.TargetHolds(context.Background(), "main", head); err != nil || !held {
		t.Fatalf("main holds the forge's landing: %v, %v", held, err)
	}
	// What landed is the combined commit the forge's queue built and gated,
	// never the head it was handed, and the record and the item say so.
	forgeLanded := testharness.GitLine(t, f.Remote, "rev-parse", "main")
	forgeLanding, _, err := f.Queue.Landing(testharness.QueueKey, admitted.Entry.EntryID)
	if err != nil {
		t.Fatal(err)
	}
	completion := forgeLanding.Completion
	if forgeLanded == head || completion == nil || completion.Landed != forgeLanded || completion.RemoteMerge != forgeLanded {
		t.Fatalf("completion = %#v, want the forge's landed commit %s rather than the head %s", completion, forgeLanded, head)
	}
	if integration := f.Run.LatestSaved().Integration; integration == nil || integration.TargetCommit != forgeLanded || integration.SourceCommit != forgeLanded {
		t.Fatalf("run integration = %#v, want the forge's commit landed", integration)
	}
	if !strings.Contains(f.Tracker.CloseReason, forgeLanded) || !strings.Contains(f.Tracker.CloseReason, "forge's merge queue") {
		t.Fatalf("close reason = %q, want it to name the forge's landed commit", f.Tracker.CloseReason)
	}
	if f.Run.SaveCount() != 1 || !f.Tracker.Closed {
		t.Fatal("the forge's landing was not recorded on the run and the item")
	}
}

func TestTheRunCompletionMakesItsRecordsOnce(t *testing.T) {
	t.Parallel()

	runID, _ := runstate.NewRunID()
	run := &testharness.RecordingRun{AdmittedRun: &testharness.AdmittedRun{State: runstate.State{RunID: runID, WorkItemID: "yoyodyne-task"}}}
	tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Status: "in_progress"}}
	completion := orchestrator.MergeQueueRunCompletion{Store: run, Tracker: tracker}
	entry := runstate.MergeQueueEntry{RunID: runID, WorkItemID: "yoyodyne-task", TargetBranch: "main", ApprovedHead: strings.Repeat("a", 40)}
	landed := runstate.MergeQueueCompletion{Path: runstate.MergeQueueLandThroughPullRequest, TargetBase: strings.Repeat("b", 40), Landed: strings.Repeat("c", 40)}
	for range 3 {
		if err := completion.RecordRun(context.Background(), entry, landed, nil); err != nil {
			t.Fatal(err)
		}
		if err := completion.RecordWorkItem(context.Background(), entry, landed); err != nil {
			t.Fatal(err)
		}
	}
	// The landing is confirmed on the target before it is recorded, so the
	// run's integration is recorded settled rather than waiting on a forge.
	if run.SaveCount() != 1 || run.LatestSaved().Integration.ThroughPullRequest || run.LatestSaved().Integration.TargetCommit != landed.Landed {
		t.Fatalf("run saved %d times as %#v, want once, recorded settled", run.SaveCount(), run.LatestSaved().Integration)
	}
	if strings.Count(strings.Join(tracker.Calls, " "), "complete") != 1 {
		t.Fatalf("tracker calls = %v, want one completion", tracker.Calls)
	}
}

func TestALandingThatDoesNotDischargeItsItemLeavesItOpen(t *testing.T) {
	t.Parallel()

	runID, _ := runstate.NewRunID()
	run := &testharness.RecordingRun{AdmittedRun: &testharness.AdmittedRun{State: runstate.State{
		RunID: runID, WorkItemID: "yoyodyne-task",
		LandingOutcome: runstate.LandingEvidence, LandingReason: "the diagnosis is landed; the fix waits on the store's new schema",
	}}}
	tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Status: "in_progress"}}
	completion := orchestrator.MergeQueueRunCompletion{Store: run, Tracker: tracker}
	entry := runstate.MergeQueueEntry{RunID: runID, WorkItemID: "yoyodyne-task", TargetBranch: "main", ApprovedHead: strings.Repeat("a", 40)}
	if err := completion.RecordWorkItem(context.Background(), entry, runstate.MergeQueueCompletion{Landed: strings.Repeat("c", 40)}); err != nil {
		t.Fatalf("RecordWorkItem() error = %v", err)
	}
	if tracker.Closed || !tracker.Reopened {
		t.Fatalf("closed %v, reopened %v; want an item whose change is evidence put back rather than closed", tracker.Closed, tracker.Reopened)
	}
}
