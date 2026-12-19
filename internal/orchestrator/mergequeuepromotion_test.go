package orchestrator

// The merge queue's promotion: only the verified candidate lands, a target
// that moves is drift and nothing else, every mutation is on the record before
// it is asked for, and a process that stops anywhere leaves a record the next
// one finishes from without asking for anything twice.

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/queuemode"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// errStopped is a process stopping where a test says, with whatever it was
// doing either not begun or done and not yet written down.
var errStopped = errors.New("the process stopped here")

type promotionFixture struct {
	*queueFixture
	promoter MergeQueuePromoter
	landings *flakyLandings
	lander   *stoppingLander
	forge    *stoppingForge
	tracker  *orchestratortest.Tracker
	run      *recordingRun
	remote   string
	catchUps int
	// expectRefusal is the sentence a test of one refusal says it must be.
	expectRefusal string
}

// landingWay is how the fixture's target lands.
type landingWay int

const (
	landLocally landingWay = iota
	landUnprotected
	landProtected
)

func newPromotionFixture(t *testing.T, way landingWay, verdicts ...string) *promotionFixture {
	t.Helper()
	return newPromotionFixtureOn(t, way, newQueueFixture(t, verdicts...))
}

// newPromotionFixtureOn is newPromotionFixture over a queue fixture already
// made, such as one whose target did not move (newQueueFixtureOn).
func newPromotionFixtureOn(t *testing.T, way landingWay, queued *queueFixture) *promotionFixture {
	t.Helper()
	f := &promotionFixture{queueFixture: queued}
	pipeline := f.worker.Pipeline
	f.tracker = pipeline.Tracker.(*orchestratortest.Tracker)
	admitted := f.runs.(*admittedRun)
	f.run = &recordingRun{admittedRun: admitted}
	pipeline.Store = f.run
	f.landings = &flakyLandings{flakyGenerations: f.records}
	f.lander = &stoppingLander{Manager: pipeline.Worktrees.(*gitworktree.Manager), stop: map[runstate.MergeQueueMutation]string{}}
	if way != landLocally {
		f.remote = addBareRemote(t, f.repository)
		forge := &orchestratortest.Forge{Remote: f.remote}
		if way == landProtected {
			forge.TargetProtection = publish.BranchProtection{Protected: true, By: "a ruleset"}
		}
		f.forge = &stoppingForge{Forge: forge, stop: map[runstate.MergeQueueMutation]string{}}
		*pipeline = publishing(*pipeline, f.forge)
	}
	f.worker.Waiting = MergeQueueWaiting(f.landings)
	f.lander.onCatchUp = func() {
		f.catchUps++
		if !f.promotionLeaseHeld() {
			t.Error("the local target was caught up without the promotion lease")
		}
	}
	f.promoter = MergeQueuePromoter{
		Pipeline: pipeline, Queue: f.landings, Lander: f.lander,
		Completion: MergeQueueRunCompletion{Store: f.run, Tracker: f.tracker},
	}
	return f
}

func (f *promotionFixture) verify() runstate.MergeQueueGeneration {
	f.t.Helper()
	verification, err := f.work()
	if err != nil || !verification.Verified {
		f.t.Fatalf("Work() = %#v, %v; want the entry verified", verification, err)
	}
	return verification.Generation
}

func (f *promotionFixture) promote() (MergeQueuePromotion, error) {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	return f.promoter.Promote(ctx, queueKey)
}

func (f *promotionFixture) landing() runstate.MergeQueueLanding {
	f.t.Helper()
	landing, _, err := f.queue.Landing(queueKey, f.entry.EntryID)
	if err != nil {
		f.t.Fatalf("Landing() error = %v", err)
	}
	return landing
}

func (f *promotionFixture) local(branch string) string {
	return gitLine(f.t, f.repository, "rev-parse", branch)
}

// promotionLeaseHeld reports whether something holds the target's promotion
// lease now, by trying to take it for a moment.
func (f *promotionFixture) promotionLeaseHeld() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	lease, err := f.run.LeasePromotion(ctx, "main")
	if err != nil {
		return true
	}
	_ = lease.Release()
	return false
}

// assertLandedOnce checks the entry finished with exactly one landing, of the
// candidate whose checks and review authorized it, recorded once on the run
// and once on the work item.
func (f *promotionFixture) assertLandedOnce(generation runstate.MergeQueueGeneration) runstate.MergeQueueLanding {
	f.t.Helper()
	landing := f.landing()
	completion := landing.Completion
	if completion == nil || !completion.Whole() {
		f.t.Fatalf("completion = %#v, want every part recorded", completion)
	}
	if completion.Landed != generation.Candidate || completion.Binding != generation.Binding() || completion.Generation != generation.Number {
		f.t.Fatalf("completion = %#v, want the candidate of generation %d and its binding", completion, generation.Number)
	}
	if err := generation.Gate(f.configured()); err != nil {
		f.t.Fatalf("the landed generation's gate: %v", err)
	}
	landed := 0
	for _, attempt := range landing.Attempts {
		if attempt.Landed != nil {
			landed++
		}
	}
	if landed != 1 {
		f.t.Fatalf("%d attempts landed, want exactly one", landed)
	}
	if landing.RunID != f.entry.RunID || landing.Publication != f.entry.Publication {
		f.t.Fatalf("landing names run %s and publication %q, want the entry's own", landing.RunID, landing.Publication)
	}
	if f.run.saveCount() != 1 {
		f.t.Fatalf("the run was saved %d times, want its integration recorded once", f.run.saveCount())
	}
	if saved := f.run.latest(); saved.Integration == nil || saved.Integration.TargetCommit != generation.Candidate || saved.Integration.SourceCommit != generation.Candidate {
		f.t.Fatalf("run integration = %#v, want the candidate landed, recorded as a run's fast-forward is", saved.Integration)
	}
	if completes := strings.Count(strings.Join(f.tracker.Calls, " "), "complete"); completes != 1 || !f.tracker.Closed {
		f.t.Fatalf("work item completed %d times (closed %v), want once", completes, f.tracker.Closed)
	}
	// Asked again, the queue has nothing left to land and asks nothing of
	// anybody.
	again, err := f.promote()
	if err != nil || again.Entry.EntryID != "" {
		f.t.Fatalf("Promote() after completion = %#v, %v; want nothing left to do", again, err)
	}
	return landing
}

func TestTheQueueLandsOnlyTheVerifiedCandidateOnAnUnpublishedTarget(t *testing.T) {
	t.Parallel()

	f := newPromotionFixture(t, landLocally)
	base := f.local("main")
	refused, err := f.promote()
	if err != nil || refused.Refusal == "" || refused.Landed {
		t.Fatalf("Promote() before verification = %#v, %v; want a refusal", refused, err)
	}
	if f.local("main") != base || len(f.landing().Attempts) != 0 {
		t.Fatal("a promotion with no verified candidate moved the target or intended an attempt")
	}

	generation := f.verify()
	checks, reviews := f.checks.calls(), f.reviewer.calls()
	promoted, err := f.promote()
	if err != nil || !promoted.Landed || !promoted.Completed || promoted.stopped() {
		t.Fatalf("Promote() = %#v, %v; want the candidate landed and completed", promoted, err)
	}
	if f.checks.calls() != checks || f.reviewer.calls() != reviews {
		t.Fatal("the promotion ran a check or asked for a review")
	}
	if f.local("main") != generation.Candidate {
		t.Fatalf("main = %s, want the verified candidate %s", f.local("main"), generation.Candidate)
	}
	if readQueueFile(t, f.repository, "feature.txt") != "implemented\n" {
		t.Fatal("the primary checkout was not moved with its branch")
	}
	if f.local("change") != f.head {
		t.Fatal("the change's own branch was moved")
	}
	landing := f.assertLandedOnce(generation)
	attempt := landing.Attempts[0]
	if attempt.Path != runstate.MergeQueueLandLocally || len(attempt.Mutations) != 1 || attempt.Mutations[0].Expected != base || attempt.Mutations[0].Commit != generation.Candidate {
		t.Fatalf("attempt = %#v, want one compare-and-swap from the base to the candidate", attempt)
	}
}

// pushUnrelatedCommit moves the remote's main with a commit nobody checked.
func pushUnrelatedCommit(t *testing.T, remote string) {
	t.Helper()
	clone := filepath.Join(t.TempDir(), "elsewhere")
	runPipelineGit(t, remote, "clone", "-q", remote, clone)
	if err := os.WriteFile(filepath.Join(clone, "elsewhere.txt"), []byte("somebody else's change\n"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	runPipelineGit(t, clone, "add", ".")
	runPipelineGit(t, clone, "-c", "user.name=Else", "-c", "user.email=else@example.invalid", "commit", "-q", "-m", "elsewhere")
	runPipelineGit(t, clone, "push", "-q", "origin", "HEAD:refs/heads/main")
}

// nativeQueue is a forge adapter whose own queue answers as the test says.
type nativeQueue struct {
	capabilities func(branch string) publish.QueueCapabilities
}

func (n *nativeQueue) QueueCapabilities(_ context.Context, branch string) (publish.QueueCapabilities, error) {
	return n.capabilities(branch), nil
}

func qualifyingQueue(harness queuemode.Harness) func(string) publish.QueueCapabilities {
	return func(branch string) publish.QueueCapabilities {
		observed := publish.QueueCapabilities{Forge: "forge", TargetBranch: branch, ObservedAt: time.Now(), Protected: true, QueueAvailable: true, TimeoutMinutes: 60}
		for _, requirement := range publish.QueueRequirements() {
			evidence := publish.QueueRequirementEvidence{Requirement: requirement, Established: true, Enforced: true}
			if requirement == publish.QueueRequiredChecks || requirement == publish.QueueIndependentApproval {
				evidence.BoundTo = publish.BoundToCandidate
			}
			if requirement == publish.QueueRequiredChecks {
				evidence.Configuration = harness.CheckConfiguration
			}
			observed.Requirements = append(observed.Requirements, evidence)
		}
		return observed
	}
}

func headBoundQueue(harness queuemode.Harness) func(string) publish.QueueCapabilities {
	return func(branch string) publish.QueueCapabilities {
		observed := qualifyingQueue(harness)(branch)
		for index := range observed.Requirements {
			if observed.Requirements[index].Requirement == publish.QueueIndependentApproval {
				observed.Requirements[index].BoundTo = publish.BoundToPullRequestHead
			}
		}
		return observed
	}
}

// recordingRun is the entry's run, recording each save of it and refusing the
// first failSaves.
type recordingRun struct {
	*admittedRun
	mu        sync.Mutex
	saves     []runstate.State
	failSaves int
}

func (r *recordingRun) Save(state runstate.State) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.failSaves > 0 {
		r.failSaves--
		return errors.New("the run store refused the write")
	}
	if _, other := r.admittedRun.others[state.RunID]; other {
		r.admittedRun.others[state.RunID] = state
		return nil
	}
	r.saves = append(r.saves, state)
	r.admittedRun.state = state
	return nil
}

// Update makes a narrow update as the store does, on the record held here, and
// counts it as one of the run's writes.
func (r *recordingRun) Update(_ context.Context, runID string, update runstate.RunUpdate) (runstate.State, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.failSaves > 0 {
		r.failSaves--
		return runstate.State{}, errors.New("the run store refused the write")
	}
	held := r.admittedRun.state
	other, isOther := r.admittedRun.others[runID]
	if isOther {
		held = other
	} else if runID != held.RunID {
		return runstate.State{}, runstate.ErrNoRunInFlight
	}
	next, changed, err := runstate.ApplyUpdate(held, update)
	if err != nil || !changed {
		return held, err
	}
	if isOther {
		r.admittedRun.others[runID] = next
		return next, nil
	}
	r.saves = append(r.saves, next)
	r.admittedRun.state = next
	return next, nil
}

func (r *recordingRun) saveCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.saves)
}

func (r *recordingRun) latest() runstate.State {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.admittedRun.state
}

// flakyLandings fails the landing writes fail picks: write is whether the
// record lands anyway, and the error is what the writer is told.
type flakyLandings struct {
	*flakyGenerations
	fail func(runstate.MergeQueueLanding) (write bool, err error)
}

func (f *flakyLandings) RecordLanding(lease *runstate.Lease, key runstate.MergeQueueKey, landing runstate.MergeQueueLanding) error {
	if f.fail != nil {
		if write, err := f.fail(landing); err != nil {
			if write {
				if saved := f.MergeQueueStore.RecordLanding(lease, key, landing); saved != nil {
					return saved
				}
			}
			return err
		}
	}
	return f.MergeQueueStore.RecordLanding(lease, key, landing)
}

// stoppingLander is the worktree manager with a process that stops before or
// after the mutation a test names, once.
type stoppingLander struct {
	*gitworktree.Manager
	stop       map[runstate.MergeQueueMutation]string
	beforeMove func()
	// onCatchUp runs whenever the local target is about to be caught up,
	// which is how every test checks that it is moved under the lease.
	onCatchUp func()
}

func (l *stoppingLander) at(mutation runstate.MergeQueueMutation) string {
	when := l.stop[mutation]
	delete(l.stop, mutation)
	return when
}

func (l *stoppingLander) PromoteQueueCandidate(ctx context.Context, branch, base, candidate string) error {
	if l.beforeMove != nil {
		l.beforeMove()
		l.beforeMove = nil
	}
	return stopAround(l.at(runstate.MergeQueueMoveTarget), func() error { return l.Manager.PromoteQueueCandidate(ctx, branch, base, candidate) })
}

func (l *stoppingLander) PublishQueueCandidate(ctx context.Context, branch, candidate, expected string) error {
	return stopAround(l.at(runstate.MergeQueuePushCandidate), func() error { return l.Manager.PublishQueueCandidate(ctx, branch, candidate, expected) })
}

func (l *stoppingLander) CatchUpTarget(ctx context.Context, branch string) (gitworktree.Catchup, error) {
	if l.onCatchUp != nil {
		l.onCatchUp()
	}
	var catchup gitworktree.Catchup
	err := stopAround(l.at(runstate.MergeQueueFollowTarget), func() error {
		var err error
		catchup, err = l.Manager.CatchUpTarget(ctx, branch)
		return err
	})
	return catchup, err
}

// stoppingForge is the forge with a process that stops before or after the
// request a test names, once.
type stoppingForge struct {
	*orchestratortest.Forge
	stop map[runstate.MergeQueueMutation]string
}

func (f *stoppingForge) at(mutation runstate.MergeQueueMutation) string {
	when := f.stop[mutation]
	delete(f.stop, mutation)
	return when
}

func (f *stoppingForge) Ensure(ctx context.Context, request publish.Request) (publish.PullRequest, error) {
	var opened publish.PullRequest
	err := stopAround(f.at(runstate.MergeQueueOpenPullRequest), func() error {
		var err error
		opened, err = f.Forge.Ensure(ctx, request)
		return err
	})
	return opened, err
}

func (f *stoppingForge) Merge(ctx context.Context, request publish.MergeRequest) (publish.MergeResult, error) {
	var result publish.MergeResult
	err := stopAround(f.at(runstate.MergeQueueRequestMerge), func() error {
		var err error
		result, err = f.Forge.Merge(ctx, request)
		return err
	})
	return result, err
}

func stopAround(when string, do func() error) error {
	switch when {
	case "before":
		return errStopped
	case "after":
		if err := do(); err != nil {
			return err
		}
		return errStopped
	}
	return do()
}

// A run's own pull request that the forge merges after the target moved is not
// the revision the run's review judged, and the settlement that confirms the
// merge files one critical report naming it. One merged on the base the run
// was reviewed on files none.
func TestTheSettlementOfARunsPullRequestChecksTheMergeAgainstItsReview(t *testing.T) {
	t.Parallel()
	for _, moved := range []bool{false, true} {
		name := "merged on the reviewed base"
		if moved {
			name = "merged after the target moved"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			fixture := newQueuedFixture(t)
			protectBranch(t, fixture.remote, "main")
			fixture.forge.SetTargetProtection(publish.BranchProtection{Protected: true, By: "branch protection"})
			reports := &keptMergeReports{}
			fixture.landings = LandingReporter{Reports: reports, ProductID: "example", RepositoryID: "example"}
			fixture.run(t)
			if moved {
				// Written into the remote directly, as a person's merge on the
				// forge is, because the remote's rule refuses a push.
				tip := gitLine(t, fixture.remote, "rev-parse", "refs/heads/main")
				next := gitLine(t, fixture.remote, "-c", "user.name=Else", "-c", "user.email=else@example.invalid",
					"commit-tree", tip+"^{tree}", "-p", tip, "-m", "somebody else's merge")
				runPipelineGit(t, fixture.remote, "update-ref", "refs/heads/main", next, tip)
			}
			fixture.forge.PerformQueuedMerge(t)
			fixture.reconcile(t)
			merge := gitLine(t, fixture.remote, "rev-parse", "main")
			switch {
			case !moved && len(reports.kept) != 0:
				t.Fatalf("reports = %#v, want none for a merge on the reviewed base", reports.kept)
			case moved && (len(reports.kept) != 1 || reports.kept[0].Severity != report.SeverityCritical || !strings.Contains(reports.kept[0].Message, merge)):
				t.Fatalf("reports = %#v, want one critical report naming the merge %s", reports.kept, merge)
			}
		})
	}
}
