package mergequeuetests

// A candidate's pull request is a draft until the harness merges it
// (mergequeuedrafts.go): it opens as a draft, is marked ready only in the step
// that merges it once GitHub's required checks passed, waits out GitHub not
// answering, goes back to draft before a new commit is pushed and when its
// entry is withdrawn, and a merge a person makes is recorded as theirs, with a
// critical report where the harness had not marked it ready.

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/testharness"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func TestACandidatePullRequestOpensAsADraftAndIsMarkedReadyOnlyInTheStepThatMergesIt(t *testing.T) {
	t.Parallel()

	f, d, waits := testharness.NewDraftFixture(t)
	generation := f.Verify()

	waiting, err := f.Promote()
	if err != nil || waiting.Landed || !waiting.NotMergeable || !strings.Contains(waiting.Waiting, "stays a draft") {
		t.Fatalf("Promote() while GitHub's checks run = %#v, %v; want it waiting with the request a draft", waiting, err)
	}
	if d.Drafted != 1 || len(d.Forge.Opened) != 1 || !d.Draft {
		t.Fatalf("drafts opened = %d, requests = %d, draft = %v; want the one request opened as a draft", d.Drafted, len(d.Forge.Opened), d.Draft)
	}
	if d.Readied != 0 || len(f.Forge.MergeRequests()) != 0 || f.CurrentAttempt().MarkedReady != nil {
		t.Fatal("the request was marked ready or merged while GitHub's required check was still running")
	}

	waits.Passed = true
	d.Forge.OnMerge = func() {
		if d.Draft || d.Readied != 1 {
			t.Errorf("the merge was asked for with the request a draft (%v) after %d requests to mark it ready, want it marked ready once first", d.Draft, d.Readied)
		}
		if !f.PromotionLeaseHeld() {
			t.Error("the request was marked ready and merged outside the promotion lease")
		}
	}
	landed, err := f.Promote()
	if err != nil || !landed.Landed {
		t.Fatalf("Promote() once GitHub's checks passed = %#v, %v; want it landed", landed, err)
	}
	attempt := f.CurrentAttempt()
	if attempt.MarkedReady == nil || attempt.Landed == nil || attempt.Landed.ByPerson {
		t.Fatalf("attempt = %#v, want it marked ready and landed by the harness", attempt)
	}
	f.AssertLandedOnce(generation)
}

func TestMarkingACandidateReadyThroughAGitHubOutageIsWaitedOutAndChargesNothing(t *testing.T) {
	t.Parallel()

	f, d, waits := testharness.NewDraftFixture(t)
	waits.Passed = true
	generation := f.Verify()
	d.ReadyResets = 1

	waiting, err := f.Promote()
	if err != nil || waiting.Landed || waiting.HandedBack != nil || waiting.GitHubWait == nil {
		t.Fatalf("Promote() with GitHub away = %#v, %v; want a wait for GitHub", waiting, err)
	}
	if len(f.Forge.MergeRequests()) != 0 || f.Landing().Handback != nil || f.Run.SaveCount() != 0 {
		t.Fatal("an outage while marking the request ready asked for a merge, handed the entry back, or wrote to the run")
	}

	landed, err := f.Promote()
	if err != nil || !landed.Landed {
		t.Fatalf("Promote() once GitHub answers = %#v, %v; want it landed", landed, err)
	}
	if d.Readied != 2 {
		t.Fatalf("requests to mark it ready = %d, want the dropped one and the one that went through", d.Readied)
	}
	f.AssertLandedOnce(generation)
}

func TestACandidatePullRequestGoesBackToDraftBeforeANewCommitIsPushedToIt(t *testing.T) {
	t.Parallel()

	f, d, waits := testharness.NewDraftFixture(t)
	waits.Passed = true
	first := f.Verify()
	// The request is marked ready, and main moves as the merge is asked for,
	// so GitHub refuses it as behind and the candidate is built again.
	d.Forge.OnMerge = func() {
		d.Forge.OnMerge = nil
		testharness.PushUnrelatedCommit(t, f.Remote)
		d.Forge.MergeErr = publish.MergeRefused{Number: 1, Method: publish.MergeCommit, Status: "BEHIND", Behind: true,
			Reason: "Head branch is not up to date with the base branch"}
	}
	if drifted, err := f.Promote(); err != nil || !drifted.Drift {
		t.Fatalf("Promote() = %#v, %v; want a moved main", drifted, err)
	}
	// It was marked ready for its merge, and the moved main returned it to
	// draft at once (mergequeuemovedmain.go).
	if d.Readied != 1 || !d.Draft {
		t.Fatalf("marked ready %d times, draft = %v; want it marked ready once and returned to draft when main moved", d.Readied, d.Draft)
	}
	d.Forge.MergeErr = nil
	second := f.Verify()
	if second.Candidate == first.Candidate {
		t.Fatal("the rebuilt candidate is the first one")
	}
	if landed, err := f.Promote(); err != nil || !landed.Landed {
		t.Fatalf("Promote() of the rebuilt candidate = %#v, %v; want it landed", landed, err)
	}
	if len(d.PushedAtReturn) == 0 || d.PushedAtReturn[0] != first.Candidate {
		t.Fatalf("the candidate branch held %v when the request was returned to draft, want the first candidate %s, before the second was pushed", d.PushedAtReturn, first.Candidate)
	}
	f.AssertLandedOnce(second)
}

func TestAWithdrawnCandidatePullRequestGoesBackToDraft(t *testing.T) {
	t.Parallel()

	f, d, _ := testharness.NewDraftFixture(t)
	f.Verify()
	if waiting, err := f.Promote(); err != nil || !waiting.NotMergeable {
		t.Fatalf("Promote() = %#v, %v; want it waiting on GitHub's checks", waiting, err)
	}
	// Somebody marks the request ready by hand while it waits.
	d.SetReady()
	withdrawn, err := f.Promoter.Withdraw(context.Background(), testharness.QueueKey, f.Entry.EntryID, "its head is to be rewritten")
	if err != nil || !withdrawn.Withdrawn {
		t.Fatalf("Withdraw() = %#v, %v; want it withdrawn", withdrawn, err)
	}
	if d.Returned != 1 || !d.Draft {
		t.Fatalf("returned to draft %d times, draft = %v; want it returned to draft once and showing a draft", d.Returned, d.Draft)
	}
}

func TestAPersonsMergeOfACandidateTheHarnessMarkedReadyIsRecordedAsTheirs(t *testing.T) {
	t.Parallel()

	f, d, waits := testharness.NewDraftFixture(t)
	waits.Passed = true
	reports := &testharness.FakeReports{}
	f.Promoter.Pipeline.Reports = reports
	generation := f.Verify()
	// GitHub marks the request ready and the answer is lost on the way back.
	d.ReadyResets, d.ReadyAppliedThenDropped = 1, true
	if waiting, err := f.Promote(); err != nil || waiting.GitHubWait == nil {
		t.Fatalf("Promote() = %#v, %v; want a wait for GitHub", waiting, err)
	}
	// A person merges the request, which GitHub now shows ready.
	if err := d.Forge.MergeIntoRemote("main", generation.Candidate); err != nil {
		t.Fatal(err)
	}
	d.Forge.Merged, d.MergedBy = true, "octo"

	landed, err := f.Promote()
	if err != nil || !landed.Landed {
		t.Fatalf("Promote() after a person's merge = %#v, %v; want the landing confirmed", landed, err)
	}
	attempt := f.CurrentAttempt()
	if attempt.Landed == nil || !attempt.Landed.ByPerson || attempt.Landed.MergedBy != "octo" || attempt.Landed.NotMarkedReady {
		t.Fatalf("landing = %#v, want it recorded as merged by octo after the harness marked it ready", attempt.Landed)
	}
	if len(f.Forge.MergeRequests()) != 0 {
		t.Fatal("the harness asked for a merge a person had already made")
	}
	if len(reports.Appended) != 0 {
		t.Fatalf("reports = %#v, want none for a merge the harness allowed", reports.Appended)
	}
}

func TestAPersonsMergeOfACandidateTheHarnessHadNotMarkedReadyFilesACriticalReport(t *testing.T) {
	t.Parallel()

	f, d, _ := testharness.NewDraftFixture(t)
	reports := &testharness.FakeReports{}
	f.Promoter.Pipeline.Reports = reports
	generation := f.Verify()
	if waiting, err := f.Promote(); err != nil || !waiting.NotMergeable {
		t.Fatalf("Promote() = %#v, %v; want it waiting on GitHub's checks", waiting, err)
	}
	// A person marks the draft ready and merges it while its checks run.
	if err := d.Forge.MergeIntoRemote("main", generation.Candidate); err != nil {
		t.Fatal(err)
	}
	d.Forge.Merged, d.MergedBy = true, "octo"

	landed, err := f.Promote()
	if err != nil || !landed.Landed {
		t.Fatalf("Promote() after the merge = %#v, %v; want the landing confirmed", landed, err)
	}
	attempt := f.CurrentAttempt()
	if attempt.Landed == nil || !attempt.Landed.ByPerson || !attempt.Landed.NotMarkedReady || f.Landing().UnreadyMergeReported == nil {
		t.Fatalf("attempt = %#v, want a person's landing the harness had not marked ready, reported", attempt)
	}
	if len(reports.Appended) != 1 {
		t.Fatalf("%d reports filed, want one", len(reports.Appended))
	}
	filed := reports.Appended[0]
	if filed.Severity != report.SeverityCritical || filed.For != domain.RoleDevelopmentManager ||
		!strings.Contains(filed.Message, "octo") || !strings.Contains(filed.Message, "before the harness marked it ready") {
		t.Fatalf("report = %#v, want a critical report naming the merge and octo", filed)
	}
}

// workerDrafts is the drafts side of GitHub for the worker's push for GitHub's
// checks: it counts the drafts it opens and the returns to draft, notes what
// the forge had been pushed when each return came, and drops the first resets
// returns as a lost connection would.
type workerDrafts struct {
	mu       sync.Mutex
	forge    *testharness.QueueForge
	opened   []publish.Request
	returned []int
	resets   int
}

func (d *workerDrafts) EnsureDraft(_ context.Context, request publish.Request) (publish.PullRequest, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.opened = append(d.opened, request)
	return publish.PullRequest{Number: 41, URL: "https://forge.example/pull/41", State: "OPEN"}, nil
}

func (d *workerDrafts) DraftState(_ context.Context, number int) (publish.DraftState, error) {
	return publish.DraftState{Number: number, State: "OPEN", Draft: true}, nil
}

func (d *workerDrafts) MarkReady(context.Context, int) error {
	return errors.New("the worker never marks a pull request ready")
}

func (d *workerDrafts) ReturnToDraft(context.Context, string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.returned = append(d.returned, len(d.forge.Pushed()))
	if d.resets > 0 {
		d.resets--
		return orchestratortest.ConnectionReset("return pull request 41 to draft")
	}
	return nil
}

// reusedBranchForge is the forge with the candidate branch already holding an
// earlier candidate, as after a candidate is built again.
type reusedBranchForge struct{ *testharness.QueueForge }

func (f reusedBranchForge) QueueCandidateBranchCommit(context.Context, string) (string, bool, error) {
	return strings.Repeat("e", 40), true, nil
}

func workerDraftFixture(t *testing.T, reused bool) (*testharness.QueueFixture, *testharness.QueueForge, *workerDrafts) {
	t.Helper()
	f, forge := testharness.QuickFixture(t, func(string, string, int) publish.CheckResult { return publish.CheckPassed })
	drafts := &workerDrafts{forge: forge}
	f.Worker.Drafts = drafts
	if reused {
		f.Worker.Publish = reusedBranchForge{forge}
	}
	return f, forge, drafts
}

func TestTheWorkersPushForGitHubsChecksOpensTheCandidatePullRequestAsADraft(t *testing.T) {
	t.Parallel()

	f, forge, drafts := workerDraftFixture(t, false)
	if verification, err := f.Work(); err != nil || !verification.Verified {
		t.Fatalf("Work() = %#v, %v; want the candidate verified", verification, err)
	}
	forge.Mu.Lock()
	ordinary := len(forge.Ensured)
	forge.Mu.Unlock()
	if len(drafts.opened) != 1 || ordinary != 0 {
		t.Fatalf("drafts opened = %d, ordinary pull requests opened = %d; want the one opened as a draft", len(drafts.opened), ordinary)
	}
	if len(drafts.returned) != 0 {
		t.Fatalf("returns to draft = %v, want none for a branch pushed the first time", drafts.returned)
	}
}

func TestTheWorkerReturnsThePullRequestToDraftBeforePushingANewCandidateToIt(t *testing.T) {
	t.Parallel()

	f, forge, drafts := workerDraftFixture(t, true)
	if verification, err := f.Work(); err != nil || !verification.Verified {
		t.Fatalf("Work() = %#v, %v; want the candidate verified", verification, err)
	}
	if len(drafts.returned) != 1 || drafts.returned[0] != 0 {
		t.Fatalf("returns to draft = %v (pushes made before each), want one before any push", drafts.returned)
	}
	if pushed := forge.Pushed(); len(pushed) != 1 {
		t.Fatalf("pushes = %v, want the new candidate pushed once", pushed)
	}
}

func TestTheWorkerWaitsOutGitHubWhenItCannotReturnThePullRequestToDraft(t *testing.T) {
	t.Parallel()

	f, forge, drafts := workerDraftFixture(t, true)
	drafts.resets = 1
	verification, err := f.Work()
	if err != nil {
		t.Fatalf("Work() error = %v, want GitHub being away waited out rather than failed", err)
	}
	if !verification.Verified {
		t.Fatalf("Work() = %#v, want the candidate verified once GitHub answered", verification)
	}
	if len(drafts.returned) != 2 || drafts.returned[0] != 0 || drafts.returned[1] != 0 {
		t.Fatalf("returns to draft = %v (pushes made before each), want the dropped one and a second, both before any push", drafts.returned)
	}
	if pushed := forge.Pushed(); len(pushed) != 1 {
		t.Fatalf("pushes = %v, want the candidate pushed once, after it was a draft again", pushed)
	}
}

func TestWithdrawingAnEntryWithNoLandingAttemptReturnsItsPullRequestToDraft(t *testing.T) {
	t.Parallel()

	f, d, _ := testharness.NewDraftFixture(t)
	f.Verify()
	// The worker's push for GitHub's checks opened the request; no landing
	// attempt has begun. Record that push on the entry's generation.
	generations := f.Generations()
	generation := generations[len(generations)-1]
	generation.ForgePush = &runstate.MergeQueueForgePush{Binding: generation.Binding(), Branch: runstate.MergeQueueCandidateBranch(f.Entry.EntryID),
		Commit: generation.Candidate, PushedAt: time.Now().UTC(), PullRequest: 1}
	worker, held, err := f.Queue.LeaseWorker(context.Background(), testharness.QueueKey)
	if err != nil || !held {
		t.Fatalf("LeaseWorker() = %t, %v", held, err)
	}
	if err := f.Queue.RecordGeneration(worker, testharness.QueueKey, generation); err != nil {
		t.Fatalf("record the worker's push: %v", err)
	}
	_ = worker.Release()
	d.SetReady()

	withdrawn, err := f.Promoter.Withdraw(context.Background(), testharness.QueueKey, f.Entry.EntryID, "its head is to be rewritten")
	if err != nil || !withdrawn.Withdrawn {
		t.Fatalf("Withdraw() = %#v, %v; want it withdrawn", withdrawn, err)
	}
	if d.Returned != 1 || !d.Draft {
		t.Fatalf("returned to draft %d times, draft = %v; want the worker's pull request returned to draft once", d.Returned, d.Draft)
	}
}

func TestACandidatePullRequestMergedBeforeAnyLandingAttemptIsReportedOnceAndLandsOutsideTheQueue(t *testing.T) {
	t.Parallel()

	f, d, _ := testharness.NewDraftFixture(t)
	reports := &testharness.FakeReports{}
	f.Promoter.Pipeline.Reports = reports
	f.Verify()
	generations := f.Generations()
	generation := generations[len(generations)-1]
	generation.ForgePush = &runstate.MergeQueueForgePush{Binding: generation.Binding(), Branch: runstate.MergeQueueCandidateBranch(f.Entry.EntryID),
		Commit: generation.Candidate, PushedAt: time.Now().UTC(), PullRequest: 1}
	worker, held, err := f.Queue.LeaseWorker(context.Background(), testharness.QueueKey)
	if err != nil || !held {
		t.Fatalf("LeaseWorker() = %t, %v", held, err)
	}
	if err := f.Queue.RecordGeneration(worker, testharness.QueueKey, generation); err != nil {
		t.Fatalf("record the worker's push: %v", err)
	}
	_ = worker.Release()
	// The worker pushed the candidate, and a person marks its draft ready and
	// merges it while its review runs.
	testharness.GitLine(t, f.Repository, "push", f.Remote, generation.Candidate+":refs/heads/"+generation.ForgePush.Branch)
	if err := d.Forge.MergeIntoRemote("main", generation.Candidate); err != nil {
		t.Fatal(err)
	}
	d.Forge.Merged, d.MergedBy = true, "octo"

	for pass := 0; pass < 2; pass++ {
		if _, err := f.Promoter.SettleOutside(context.Background(), testharness.QueueKey); err != nil {
			t.Fatalf("SettleOutside() pass %d error = %v", pass+1, err)
		}
	}
	landing := f.Landing()
	if landing.Handback == nil || landing.Handback.Continuation != runstate.MergeQueueLandedOutside || landing.UnreadyMergeReported == nil {
		t.Fatalf("landing = %#v, want it landed outside the queue with the report written down", landing)
	}
	if len(reports.Appended) != 1 || reports.Appended[0].Severity != report.SeverityCritical || !strings.Contains(reports.Appended[0].Message, "octo") {
		t.Fatalf("reports = %#v, want one critical report naming octo", reports.Appended)
	}
}
