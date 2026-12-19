package testharness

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
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/queuemode"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// ErrStopped is a process stopping where a test says, with whatever it was
// doing either not begun or done and not yet written down.
var ErrStopped = errors.New("the process stopped here")

type PromotionFixture struct {
	*QueueFixture
	Promoter orchestrator.MergeQueuePromoter
	Landings *FlakyLandings
	Lander   *StoppingLander
	Forge    *StoppingForge
	Tracker  *orchestratortest.Tracker
	Run      *RecordingRun
	Remote   string
	CatchUps int
	// ExpectRefusal is the sentence a test of one refusal says it must be.
	ExpectRefusal string
}

// LandingWay is how the fixture's target lands.
type LandingWay int

const (
	LandLocally LandingWay = iota
	LandUnprotected
	LandProtected
)

func NewPromotionFixture(t *testing.T, way LandingWay, verdicts ...string) *PromotionFixture {
	t.Helper()
	return NewPromotionFixtureOn(t, way, NewQueueFixture(t, verdicts...))
}

// NewPromotionFixtureOn is NewPromotionFixture over a queue fixture already
// made, such as one whose target did not move (NewQueueFixtureOn).
func NewPromotionFixtureOn(t *testing.T, way LandingWay, queued *QueueFixture) *PromotionFixture {
	t.Helper()
	f := &PromotionFixture{QueueFixture: queued}
	pipeline := f.Worker.Pipeline
	f.Tracker = pipeline.Tracker.(*orchestratortest.Tracker)
	admitted := f.Runs.(*AdmittedRun)
	f.Run = &RecordingRun{AdmittedRun: admitted}
	pipeline.Store = f.Run
	f.Landings = &FlakyLandings{FlakyGenerations: f.Records}
	f.Lander = &StoppingLander{Manager: pipeline.Worktrees.(*gitworktree.Manager), Stop: map[runstate.MergeQueueMutation]string{}}
	if way != LandLocally {
		f.Remote = AddBareRemote(t, f.Repository)
		forge := &orchestratortest.Forge{Remote: f.Remote}
		if way == LandProtected {
			forge.TargetProtection = publish.BranchProtection{Protected: true, By: "a ruleset"}
		}
		f.Forge = &StoppingForge{Forge: forge, Stop: map[runstate.MergeQueueMutation]string{}}
		*pipeline = Publishing(*pipeline, f.Forge)
	}
	f.Worker.Waiting = orchestrator.MergeQueueWaiting(f.Landings)
	f.Lander.OnCatchUp = func() {
		f.CatchUps++
		if !f.PromotionLeaseHeld() {
			t.Error("the local target was caught up without the promotion lease")
		}
	}
	f.Promoter = orchestrator.MergeQueuePromoter{
		Pipeline: pipeline, Queue: f.Landings, Lander: f.Lander,
		Completion: orchestrator.MergeQueueRunCompletion{Store: f.Run, Tracker: f.Tracker},
	}
	return f
}

func (f *PromotionFixture) Verify() runstate.MergeQueueGeneration {
	f.T.Helper()
	verification, err := f.Work()
	if err != nil || !verification.Verified {
		f.T.Fatalf("Work() = %#v, %v; want the entry verified", verification, err)
	}
	return verification.Generation
}

func (f *PromotionFixture) Promote() (orchestrator.MergeQueuePromotion, error) {
	f.T.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	return f.Promoter.Promote(ctx, QueueKey)
}

func (f *PromotionFixture) Landing() runstate.MergeQueueLanding {
	f.T.Helper()
	landing, _, err := f.Queue.Landing(QueueKey, f.Entry.EntryID)
	if err != nil {
		f.T.Fatalf("Landing() error = %v", err)
	}
	return landing
}

func (f *PromotionFixture) Local(branch string) string {
	return GitLine(f.T, f.Repository, "rev-parse", branch)
}

// PromotionLeaseHeld reports whether something holds the target's promotion
// lease now, by trying to take it for a moment.
func (f *PromotionFixture) PromotionLeaseHeld() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	lease, err := f.Run.LeasePromotion(ctx, "main")
	if err != nil {
		return true
	}
	_ = lease.Release()
	return false
}

// AssertLandedOnce checks the entry finished with exactly one landing, of the
// candidate whose checks and review authorized it, recorded once on the run
// and once on the work item.
func (f *PromotionFixture) AssertLandedOnce(generation runstate.MergeQueueGeneration) runstate.MergeQueueLanding {
	f.T.Helper()
	landing := f.Landing()
	completion := landing.Completion
	if completion == nil || !completion.Whole() {
		f.T.Fatalf("completion = %#v, want every part recorded", completion)
	}
	if completion.Landed != generation.Candidate || completion.Binding != generation.Binding() || completion.Generation != generation.Number {
		f.T.Fatalf("completion = %#v, want the candidate of generation %d and its binding", completion, generation.Number)
	}
	if err := generation.Gate(f.Configured()); err != nil {
		f.T.Fatalf("the landed generation's evidence check: %v", err)
	}
	landed := 0
	for _, attempt := range landing.Attempts {
		if attempt.Landed != nil {
			landed++
		}
	}
	if landed != 1 {
		f.T.Fatalf("%d attempts landed, want exactly one", landed)
	}
	if landing.RunID != f.Entry.RunID || landing.Publication != f.Entry.Publication {
		f.T.Fatalf("landing names run %s and publication %q, want the entry's own", landing.RunID, landing.Publication)
	}
	if f.Run.SaveCount() != 1 {
		f.T.Fatalf("the run was saved %d times, want its integration recorded once", f.Run.SaveCount())
	}
	if saved := f.Run.LatestSaved(); saved.Integration == nil || saved.Integration.TargetCommit != generation.Candidate || saved.Integration.SourceCommit != generation.Candidate {
		f.T.Fatalf("run integration = %#v, want the candidate landed, recorded as a run's fast-forward is", saved.Integration)
	}
	if completes := strings.Count(strings.Join(f.Tracker.Calls, " "), "complete"); completes != 1 || !f.Tracker.Closed {
		f.T.Fatalf("work item completed %d times (closed %v), want once", completes, f.Tracker.Closed)
	}
	// Asked again, the queue has nothing left to land and asks nothing of
	// anybody.
	again, err := f.Promote()
	if err != nil || again.Entry.EntryID != "" {
		f.T.Fatalf("Promote() after completion = %#v, %v; want nothing left to do", again, err)
	}
	return landing
}

// PushUnrelatedCommit moves the remote's main with a commit nobody checked.
func PushUnrelatedCommit(t *testing.T, remote string) {
	t.Helper()
	clone := filepath.Join(t.TempDir(), "elsewhere")
	RunPipelineGit(t, remote, "clone", "-q", remote, clone)
	if err := os.WriteFile(filepath.Join(clone, "elsewhere.txt"), []byte("somebody else's change\n"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	RunPipelineGit(t, clone, "add", ".")
	RunPipelineGit(t, clone, "-c", "user.name=Else", "-c", "user.email=else@example.invalid", "commit", "-q", "-m", "elsewhere")
	RunPipelineGit(t, clone, "push", "-q", "origin", "HEAD:refs/heads/main")
}

// NativeQueue is a forge adapter whose own queue answers as the test says.
type NativeQueue struct {
	Capabilities func(branch string) publish.QueueCapabilities
}

func (n *NativeQueue) QueueCapabilities(_ context.Context, branch string) (publish.QueueCapabilities, error) {
	return n.Capabilities(branch), nil
}

func QualifyingQueue(harness queuemode.Harness) func(string) publish.QueueCapabilities {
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

func HeadBoundQueue(harness queuemode.Harness) func(string) publish.QueueCapabilities {
	return func(branch string) publish.QueueCapabilities {
		observed := QualifyingQueue(harness)(branch)
		for index := range observed.Requirements {
			if observed.Requirements[index].Requirement == publish.QueueIndependentApproval {
				observed.Requirements[index].BoundTo = publish.BoundToPullRequestHead
			}
		}
		return observed
	}
}

// RecordingRun is the entry's run, recording each save of it and refusing the
// first FailSaves.
type RecordingRun struct {
	*AdmittedRun
	Mu        sync.Mutex
	Saves     []runstate.State
	FailSaves int
}

func (r *RecordingRun) Save(state runstate.State) error {
	r.Mu.Lock()
	defer r.Mu.Unlock()
	if r.FailSaves > 0 {
		r.FailSaves--
		return errors.New("the run store refused the write")
	}
	if _, other := r.AdmittedRun.Others[state.RunID]; other {
		r.AdmittedRun.Others[state.RunID] = state
		return nil
	}
	r.Saves = append(r.Saves, state)
	r.AdmittedRun.State = state
	return nil
}

// Update makes a narrow update as the store does, on the record held here, and
// counts it as one of the run's writes.
func (r *RecordingRun) Update(_ context.Context, runID string, update runstate.RunUpdate) (runstate.State, error) {
	r.Mu.Lock()
	defer r.Mu.Unlock()
	if r.FailSaves > 0 {
		r.FailSaves--
		return runstate.State{}, errors.New("the run store refused the write")
	}
	held := r.AdmittedRun.State
	other, isOther := r.AdmittedRun.Others[runID]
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
		r.AdmittedRun.Others[runID] = next
		return next, nil
	}
	r.Saves = append(r.Saves, next)
	r.AdmittedRun.State = next
	return next, nil
}

func (r *RecordingRun) SaveCount() int {
	r.Mu.Lock()
	defer r.Mu.Unlock()
	return len(r.Saves)
}

func (r *RecordingRun) LatestSaved() runstate.State {
	r.Mu.Lock()
	defer r.Mu.Unlock()
	return r.AdmittedRun.State
}

// FlakyLandings fails the landing writes fail picks: write is whether the
// record lands anyway, and the error is what the writer is told.
type FlakyLandings struct {
	*FlakyGenerations
	Fail func(runstate.MergeQueueLanding) (write bool, err error)
}

func (f *FlakyLandings) RecordLanding(lease *runstate.Lease, key runstate.MergeQueueKey, landing runstate.MergeQueueLanding) error {
	if f.Fail != nil {
		if write, err := f.Fail(landing); err != nil {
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

// StoppingLander is the worktree manager with a process that stops before or
// after the mutation a test names, once.
type StoppingLander struct {
	*gitworktree.Manager
	Stop       map[runstate.MergeQueueMutation]string
	BeforeMove func()
	// OnCatchUp runs whenever the local target is about to be caught up,
	// which is how every test checks that it is moved under the lease.
	OnCatchUp func()
}

func (l *StoppingLander) At(mutation runstate.MergeQueueMutation) string {
	when := l.Stop[mutation]
	delete(l.Stop, mutation)
	return when
}

func (l *StoppingLander) PromoteQueueCandidate(ctx context.Context, branch, base, candidate string) error {
	if l.BeforeMove != nil {
		l.BeforeMove()
		l.BeforeMove = nil
	}
	return StopAround(l.At(runstate.MergeQueueMoveTarget), func() error { return l.Manager.PromoteQueueCandidate(ctx, branch, base, candidate) })
}

func (l *StoppingLander) PublishQueueCandidate(ctx context.Context, branch, candidate, expected string) error {
	return StopAround(l.At(runstate.MergeQueuePushCandidate), func() error { return l.Manager.PublishQueueCandidate(ctx, branch, candidate, expected) })
}

func (l *StoppingLander) CatchUpTarget(ctx context.Context, branch string) (gitworktree.Catchup, error) {
	if l.OnCatchUp != nil {
		l.OnCatchUp()
	}
	var catchup gitworktree.Catchup
	err := StopAround(l.At(runstate.MergeQueueFollowTarget), func() error {
		var err error
		catchup, err = l.Manager.CatchUpTarget(ctx, branch)
		return err
	})
	return catchup, err
}

// StoppingForge is the forge with a process that stops before or after the
// request a test names, once.
type StoppingForge struct {
	*orchestratortest.Forge
	Stop map[runstate.MergeQueueMutation]string
}

func (f *StoppingForge) At(mutation runstate.MergeQueueMutation) string {
	when := f.Stop[mutation]
	delete(f.Stop, mutation)
	return when
}

func (f *StoppingForge) Ensure(ctx context.Context, request publish.Request) (publish.PullRequest, error) {
	var opened publish.PullRequest
	err := StopAround(f.At(runstate.MergeQueueOpenPullRequest), func() error {
		var err error
		opened, err = f.Forge.Ensure(ctx, request)
		return err
	})
	return opened, err
}

func (f *StoppingForge) Merge(ctx context.Context, request publish.MergeRequest) (publish.MergeResult, error) {
	var result publish.MergeResult
	err := StopAround(f.At(runstate.MergeQueueRequestMerge), func() error {
		var err error
		result, err = f.Forge.Merge(ctx, request)
		return err
	})
	return result, err
}

func StopAround(when string, do func() error) error {
	switch when {
	case "before":
		return ErrStopped
	case "after":
		if err := do(); err != nil {
			return err
		}
		return ErrStopped
	}
	return do()
}
