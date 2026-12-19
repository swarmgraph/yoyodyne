package orchestrator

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
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// draftForge keeps the fixture's forge's one pull request a draft the way
// GitHub does: its merge state reads DRAFT, and it refuses to merge a draft.
type draftForge struct {
	t       *testing.T
	f       *promotionFixture
	forge   *orchestratortest.Forge
	draft   bool
	drafted int
	// readied and returned count the requests to mark it ready and to return
	// it to draft; readyResets is how many requests to mark it ready drop,
	// and readyAppliedThenDropped makes a dropped one take effect anyway.
	readied, returned       int
	readyResets             int
	readyAppliedThenDropped bool
	// pushedAtReturn is what the candidate branch held on the remote each
	// time the request was returned to draft.
	pushedAtReturn []string
	mergedBy       string
}

func (d *draftForge) EnsureDraft(ctx context.Context, request publish.Request) (publish.PullRequest, error) {
	d.drafted++
	if len(d.forge.Opened) == 0 {
		d.draft = true
		d.forge.MergeStatus = "DRAFT"
	}
	return d.forge.Ensure(ctx, request)
}

func (d *draftForge) DraftState(_ context.Context, number int) (publish.DraftState, error) {
	state := publish.DraftState{Number: number, State: "OPEN", Draft: d.draft}
	if d.forge.Merged {
		state.State, state.Merged, state.MergedBy = "MERGED", true, d.mergedBy
	}
	return state, nil
}

func (d *draftForge) MarkReady(context.Context, int) error {
	d.readied++
	if d.readyResets > 0 {
		d.readyResets--
		if d.readyAppliedThenDropped {
			d.setReady()
		}
		return orchestratortest.ConnectionReset("mark pull request 1 ready")
	}
	d.setReady()
	return nil
}

func (d *draftForge) setReady() {
	d.draft = false
	d.forge.MergeStatus = "CLEAN"
}

func (d *draftForge) ReturnToDraft(_ context.Context, head string) error {
	d.returned++
	held, _ := d.forge.Git("rev-parse", "refs/heads/"+head)
	d.pushedAtReturn = append(d.pushedAtReturn, held)
	d.draft = true
	d.forge.MergeStatus = "DRAFT"
	return nil
}

// draftWaits answers what GitHub says a draft's merge waits on: the required
// check "test", pending until passed is set.
type draftWaits struct {
	d      *draftForge
	passed bool
}

func (w *draftWaits) MergeWait(_ context.Context, number int) (publish.MergeWait, error) {
	check := publish.HeldMergeCheck{Name: "test", State: publish.RequiredCheckPending}
	if w.passed {
		check.State = publish.RequiredCheckPassed
	}
	head := ""
	if opened := w.d.forge.Opened; len(opened) > 0 {
		head, _ = w.d.forge.Git("rev-parse", "refs/heads/"+opened[len(opened)-1].Head)
	}
	return publish.MergeWait{Number: number, HeadCommit: head, MergeState: w.d.forge.MergeStatus, Draft: w.d.draft, Required: []publish.HeldMergeCheck{check}}, nil
}

func newDraftFixture(t *testing.T) (*promotionFixture, *draftForge, *draftWaits) {
	t.Helper()
	f := newPromotionFixture(t, landProtected)
	d := &draftForge{t: t, f: f, forge: f.forge.Forge}
	d.forge.OnMerge = func() {
		if d.draft {
			d.forge.MergeErr = publish.MergeRefused{Number: 1, Method: publish.MergeCommit, Status: "DRAFT", Reason: "Pull request is still a draft"}
		}
	}
	waits := &draftWaits{d: d}
	f.promoter.Mergeable = f.forge.Forge
	f.promoter.Drafts = d
	f.promoter.Waits = waits
	f.promoter.ReadySettle = time.Millisecond
	return f, d, waits
}

func (f *promotionFixture) currentAttempt() runstate.MergeQueuePromotionAttempt {
	f.t.Helper()
	landing := f.landing()
	if len(landing.Attempts) == 0 {
		f.t.Fatal("the landing records no attempt")
	}
	return landing.Attempts[len(landing.Attempts)-1]
}

func TestACandidatePullRequestOpensAsADraftAndIsMarkedReadyOnlyInTheStepThatMergesIt(t *testing.T) {
	t.Parallel()

	f, d, waits := newDraftFixture(t)
	generation := f.verify()

	waiting, err := f.promote()
	if err != nil || waiting.Landed || !waiting.NotMergeable || !strings.Contains(waiting.Waiting, "stays a draft") {
		t.Fatalf("Promote() while GitHub's checks run = %#v, %v; want it waiting with the request a draft", waiting, err)
	}
	if d.drafted != 1 || len(d.forge.Opened) != 1 || !d.draft {
		t.Fatalf("drafts opened = %d, requests = %d, draft = %v; want the one request opened as a draft", d.drafted, len(d.forge.Opened), d.draft)
	}
	if d.readied != 0 || len(f.forge.MergeRequests()) != 0 || f.currentAttempt().MarkedReady != nil {
		t.Fatal("the request was marked ready or merged while GitHub's required check was still running")
	}

	waits.passed = true
	d.forge.OnMerge = func() {
		if d.draft || d.readied != 1 {
			t.Errorf("the merge was asked for with the request a draft (%v) after %d requests to mark it ready, want it marked ready once first", d.draft, d.readied)
		}
		if !f.promotionLeaseHeld() {
			t.Error("the request was marked ready and merged outside the promotion lease")
		}
	}
	landed, err := f.promote()
	if err != nil || !landed.Landed {
		t.Fatalf("Promote() once GitHub's checks passed = %#v, %v; want it landed", landed, err)
	}
	attempt := f.currentAttempt()
	if attempt.MarkedReady == nil || attempt.Landed == nil || attempt.Landed.ByPerson {
		t.Fatalf("attempt = %#v, want it marked ready and landed by the harness", attempt)
	}
	f.assertLandedOnce(generation)
}

func TestMarkingACandidateReadyThroughAGitHubOutageIsWaitedOutAndChargesNothing(t *testing.T) {
	t.Parallel()

	f, d, waits := newDraftFixture(t)
	waits.passed = true
	generation := f.verify()
	d.readyResets = 1

	waiting, err := f.promote()
	if err != nil || waiting.Landed || waiting.HandedBack != nil || waiting.GitHubWait == nil {
		t.Fatalf("Promote() with GitHub away = %#v, %v; want a wait for GitHub", waiting, err)
	}
	if len(f.forge.MergeRequests()) != 0 || f.landing().Handback != nil || f.run.saveCount() != 0 {
		t.Fatal("an outage while marking the request ready asked for a merge, handed the entry back, or wrote to the run")
	}

	landed, err := f.promote()
	if err != nil || !landed.Landed {
		t.Fatalf("Promote() once GitHub answers = %#v, %v; want it landed", landed, err)
	}
	if d.readied != 2 {
		t.Fatalf("requests to mark it ready = %d, want the dropped one and the one that went through", d.readied)
	}
	f.assertLandedOnce(generation)
}

func TestACandidatePullRequestGoesBackToDraftBeforeANewCommitIsPushedToIt(t *testing.T) {
	t.Parallel()

	f, d, waits := newDraftFixture(t)
	waits.passed = true
	first := f.verify()
	// The request is marked ready, and main moves as the merge is asked for,
	// so GitHub refuses it as behind and the candidate is built again.
	d.forge.OnMerge = func() {
		d.forge.OnMerge = nil
		pushUnrelatedCommit(t, f.remote)
		d.forge.MergeErr = publish.MergeRefused{Number: 1, Method: publish.MergeCommit, Status: "BEHIND", Behind: true,
			Reason: "Head branch is not up to date with the base branch"}
	}
	if drifted, err := f.promote(); err != nil || !drifted.Drift {
		t.Fatalf("Promote() = %#v, %v; want a moved main", drifted, err)
	}
	// It was marked ready for its merge, and the moved main returned it to
	// draft at once (mergequeuemovedmain.go).
	if d.readied != 1 || !d.draft {
		t.Fatalf("marked ready %d times, draft = %v; want it marked ready once and returned to draft when main moved", d.readied, d.draft)
	}
	d.forge.MergeErr = nil
	second := f.verify()
	if second.Candidate == first.Candidate {
		t.Fatal("the rebuilt candidate is the first one")
	}
	if landed, err := f.promote(); err != nil || !landed.Landed {
		t.Fatalf("Promote() of the rebuilt candidate = %#v, %v; want it landed", landed, err)
	}
	if len(d.pushedAtReturn) == 0 || d.pushedAtReturn[0] != first.Candidate {
		t.Fatalf("the candidate branch held %v when the request was returned to draft, want the first candidate %s, before the second was pushed", d.pushedAtReturn, first.Candidate)
	}
	f.assertLandedOnce(second)
}

func TestAWithdrawnCandidatePullRequestGoesBackToDraft(t *testing.T) {
	t.Parallel()

	f, d, _ := newDraftFixture(t)
	f.verify()
	if waiting, err := f.promote(); err != nil || !waiting.NotMergeable {
		t.Fatalf("Promote() = %#v, %v; want it waiting on GitHub's checks", waiting, err)
	}
	// Somebody marks the request ready by hand while it waits.
	d.setReady()
	withdrawn, err := f.promoter.Withdraw(context.Background(), queueKey, f.entry.EntryID, "its head is to be rewritten")
	if err != nil || !withdrawn.Withdrawn {
		t.Fatalf("Withdraw() = %#v, %v; want it withdrawn", withdrawn, err)
	}
	if d.returned != 1 || !d.draft {
		t.Fatalf("returned to draft %d times, draft = %v; want it returned to draft once and showing a draft", d.returned, d.draft)
	}
}

func TestAPersonsMergeOfACandidateTheHarnessMarkedReadyIsRecordedAsTheirs(t *testing.T) {
	t.Parallel()

	f, d, waits := newDraftFixture(t)
	waits.passed = true
	reports := &fakeReports{}
	f.promoter.Pipeline.Reports = reports
	generation := f.verify()
	// GitHub marks the request ready and the answer is lost on the way back.
	d.readyResets, d.readyAppliedThenDropped = 1, true
	if waiting, err := f.promote(); err != nil || waiting.GitHubWait == nil {
		t.Fatalf("Promote() = %#v, %v; want a wait for GitHub", waiting, err)
	}
	// A person merges the request, which GitHub now shows ready.
	if err := d.forge.MergeIntoRemote("main", generation.Candidate); err != nil {
		t.Fatal(err)
	}
	d.forge.Merged, d.mergedBy = true, "octo"

	landed, err := f.promote()
	if err != nil || !landed.Landed {
		t.Fatalf("Promote() after a person's merge = %#v, %v; want the landing confirmed", landed, err)
	}
	attempt := f.currentAttempt()
	if attempt.Landed == nil || !attempt.Landed.ByPerson || attempt.Landed.MergedBy != "octo" || attempt.Landed.NotMarkedReady {
		t.Fatalf("landing = %#v, want it recorded as merged by octo after the harness marked it ready", attempt.Landed)
	}
	if len(f.forge.MergeRequests()) != 0 {
		t.Fatal("the harness asked for a merge a person had already made")
	}
	if len(reports.appended) != 0 {
		t.Fatalf("reports = %#v, want none for a merge the harness allowed", reports.appended)
	}
}

func TestAPersonsMergeOfACandidateTheHarnessHadNotMarkedReadyFilesACriticalReport(t *testing.T) {
	t.Parallel()

	f, d, _ := newDraftFixture(t)
	reports := &fakeReports{}
	f.promoter.Pipeline.Reports = reports
	generation := f.verify()
	if waiting, err := f.promote(); err != nil || !waiting.NotMergeable {
		t.Fatalf("Promote() = %#v, %v; want it waiting on GitHub's checks", waiting, err)
	}
	// A person marks the draft ready and merges it while its checks run.
	if err := d.forge.MergeIntoRemote("main", generation.Candidate); err != nil {
		t.Fatal(err)
	}
	d.forge.Merged, d.mergedBy = true, "octo"

	landed, err := f.promote()
	if err != nil || !landed.Landed {
		t.Fatalf("Promote() after the merge = %#v, %v; want the landing confirmed", landed, err)
	}
	attempt := f.currentAttempt()
	if attempt.Landed == nil || !attempt.Landed.ByPerson || !attempt.Landed.NotMarkedReady || f.landing().UnreadyMergeReported == nil {
		t.Fatalf("attempt = %#v, want a person's landing the harness had not marked ready, reported", attempt)
	}
	if len(reports.appended) != 1 {
		t.Fatalf("%d reports filed, want one", len(reports.appended))
	}
	filed := reports.appended[0]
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
	forge    *queueForge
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
	d.returned = append(d.returned, len(d.forge.pushed()))
	if d.resets > 0 {
		d.resets--
		return orchestratortest.ConnectionReset("return pull request 41 to draft")
	}
	return nil
}

// reusedBranchForge is the forge with the candidate branch already holding an
// earlier candidate, as after a candidate is built again.
type reusedBranchForge struct{ *queueForge }

func (f reusedBranchForge) QueueCandidateBranchCommit(context.Context, string) (string, bool, error) {
	return strings.Repeat("e", 40), true, nil
}

func workerDraftFixture(t *testing.T, reused bool) (*queueFixture, *queueForge, *workerDrafts) {
	t.Helper()
	f, forge := quickFixture(t, func(string, string, int) publish.CheckResult { return publish.CheckPassed })
	drafts := &workerDrafts{forge: forge}
	f.worker.Drafts = drafts
	if reused {
		f.worker.Publish = reusedBranchForge{forge}
	}
	return f, forge, drafts
}

func TestTheWorkersPushForGitHubsChecksOpensTheCandidatePullRequestAsADraft(t *testing.T) {
	t.Parallel()

	f, forge, drafts := workerDraftFixture(t, false)
	if verification, err := f.work(); err != nil || !verification.Verified {
		t.Fatalf("Work() = %#v, %v; want the candidate verified", verification, err)
	}
	forge.mu.Lock()
	ordinary := len(forge.ensured)
	forge.mu.Unlock()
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
	if verification, err := f.work(); err != nil || !verification.Verified {
		t.Fatalf("Work() = %#v, %v; want the candidate verified", verification, err)
	}
	if len(drafts.returned) != 1 || drafts.returned[0] != 0 {
		t.Fatalf("returns to draft = %v (pushes made before each), want one before any push", drafts.returned)
	}
	if pushed := forge.pushed(); len(pushed) != 1 {
		t.Fatalf("pushes = %v, want the new candidate pushed once", pushed)
	}
}

func TestTheWorkerWaitsOutGitHubWhenItCannotReturnThePullRequestToDraft(t *testing.T) {
	t.Parallel()

	f, forge, drafts := workerDraftFixture(t, true)
	drafts.resets = 1
	verification, err := f.work()
	if err != nil {
		t.Fatalf("Work() error = %v, want GitHub being away waited out rather than failed", err)
	}
	if !verification.Verified {
		t.Fatalf("Work() = %#v, want the candidate verified once GitHub answered", verification)
	}
	if len(drafts.returned) != 2 || drafts.returned[0] != 0 || drafts.returned[1] != 0 {
		t.Fatalf("returns to draft = %v (pushes made before each), want the dropped one and a second, both before any push", drafts.returned)
	}
	if pushed := forge.pushed(); len(pushed) != 1 {
		t.Fatalf("pushes = %v, want the candidate pushed once, after it was a draft again", pushed)
	}
}

func TestWithdrawingAnEntryWithNoLandingAttemptReturnsItsPullRequestToDraft(t *testing.T) {
	t.Parallel()

	f, d, _ := newDraftFixture(t)
	f.verify()
	// The worker's push for GitHub's checks opened the request; no landing
	// attempt has begun. Record that push on the entry's generation.
	generations := f.generations()
	generation := generations[len(generations)-1]
	generation.ForgePush = &runstate.MergeQueueForgePush{Binding: generation.Binding(), Branch: runstate.MergeQueueCandidateBranch(f.entry.EntryID),
		Commit: generation.Candidate, PushedAt: time.Now().UTC(), PullRequest: 1}
	worker, held, err := f.queue.LeaseWorker(context.Background(), queueKey)
	if err != nil || !held {
		t.Fatalf("LeaseWorker() = %t, %v", held, err)
	}
	if err := f.queue.RecordGeneration(worker, queueKey, generation); err != nil {
		t.Fatalf("record the worker's push: %v", err)
	}
	_ = worker.Release()
	d.setReady()

	withdrawn, err := f.promoter.Withdraw(context.Background(), queueKey, f.entry.EntryID, "its head is to be rewritten")
	if err != nil || !withdrawn.Withdrawn {
		t.Fatalf("Withdraw() = %#v, %v; want it withdrawn", withdrawn, err)
	}
	if d.returned != 1 || !d.draft {
		t.Fatalf("returned to draft %d times, draft = %v; want the worker's pull request returned to draft once", d.returned, d.draft)
	}
}

func TestACandidatePullRequestMergedBeforeAnyLandingAttemptIsReportedOnceAndLandsOutsideTheQueue(t *testing.T) {
	t.Parallel()

	f, d, _ := newDraftFixture(t)
	reports := &fakeReports{}
	f.promoter.Pipeline.Reports = reports
	f.verify()
	generations := f.generations()
	generation := generations[len(generations)-1]
	generation.ForgePush = &runstate.MergeQueueForgePush{Binding: generation.Binding(), Branch: runstate.MergeQueueCandidateBranch(f.entry.EntryID),
		Commit: generation.Candidate, PushedAt: time.Now().UTC(), PullRequest: 1}
	worker, held, err := f.queue.LeaseWorker(context.Background(), queueKey)
	if err != nil || !held {
		t.Fatalf("LeaseWorker() = %t, %v", held, err)
	}
	if err := f.queue.RecordGeneration(worker, queueKey, generation); err != nil {
		t.Fatalf("record the worker's push: %v", err)
	}
	_ = worker.Release()
	// The worker pushed the candidate, and a person marks its draft ready and
	// merges it while its review runs.
	gitLine(t, f.repository, "push", f.remote, generation.Candidate+":refs/heads/"+generation.ForgePush.Branch)
	if err := d.forge.MergeIntoRemote("main", generation.Candidate); err != nil {
		t.Fatal(err)
	}
	d.forge.Merged, d.mergedBy = true, "octo"

	for pass := 0; pass < 2; pass++ {
		if _, err := f.promoter.SettleOutside(context.Background(), queueKey); err != nil {
			t.Fatalf("SettleOutside() pass %d error = %v", pass+1, err)
		}
	}
	landing := f.landing()
	if landing.Handback == nil || landing.Handback.Continuation != runstate.MergeQueueLandedOutside || landing.UnreadyMergeReported == nil {
		t.Fatalf("landing = %#v, want it landed outside the queue with the report written down", landing)
	}
	if len(reports.appended) != 1 || reports.appended[0].Severity != report.SeverityCritical || !strings.Contains(reports.appended[0].Message, "octo") {
		t.Fatalf("reports = %#v, want one critical report naming octo", reports.appended)
	}
}
