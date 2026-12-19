package orchestrator

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// moveDuringPromotion starts a move onto a new build the moment the harness
// begins promoting an approved change. Where cut is set the promotion's Git
// command is killed part-way, as the supervisor's restart of a scheduler stuck
// in its move kills it, and nothing lands; otherwise the promotion lands and
// the stop arrives as it does.
type moveDuringPromotion struct {
	WorktreeManager
	stop func(error)
	cut  bool
	once sync.Once
}

func (w *moveDuringPromotion) Integrate(ctx context.Context, worktree gitworktree.Worktree, message string) (gitworktree.Integration, error) {
	first := false
	w.once.Do(func() { first = true })
	if first && w.cut {
		w.stop(moveStop())
		return gitworktree.Integration{}, errors.New("fast-forward main onto the approved commit failed with exit code -1: ")
	}
	integration, err := w.WorktreeManager.Integrate(ctx, worktree, message)
	if first {
		w.stop(moveStop())
	}
	return integration, err
}

// restartedPromotion is an approved change whose promotion a move onto a new
// build cut off before it landed: the run as the first scheduler left it.
type restartedPromotion struct {
	repository, worktreeRoot string
	store                    *runstate.Store
	tracker                  *orchestratortest.Tracker
	first                    *orchestratortest.Backend
	paused                   Outcome
}

func stopAtPromotion(t *testing.T) restartedPromotion {
	t.Helper()
	repository, worktreeRoot, store := restartableFixture(t)
	tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Task", Status: "open"}}
	first := orchestratortest.RoleBackend(writeRestartedFeature, approveVerdict)
	pipeline := automatic(newSharedPipeline(t, repository, worktreeRoot, store, tracker, first, []string{"true"}), first)
	ctx, stop := context.WithCancelCause(context.Background())
	t.Cleanup(func() { stop(nil) })
	pipeline.Worktrees = &moveDuringPromotion{WorktreeManager: pipeline.Worktrees, stop: stop, cut: true}
	paused, err := pipeline.Run(ctx, tracker.Item.ID)
	if err != nil {
		t.Fatalf("Run() error = %v, want the run stopped at its promotion reported as a pause", err)
	}
	return restartedPromotion{repository: repository, worktreeRoot: worktreeRoot, store: store, tracker: tracker, first: first, paused: paused}
}

func writeRestartedFeature(request backend.RunRequest) error {
	return os.WriteFile(filepath.Join(request.WorkingDirectory, "feature.txt"), []byte("implemented\n"), 0o600)
}

// A restart that cuts a promotion off before the change lands leaves the run
// in flight at its promotion, recorded as stopped there by the restart rather
// than cancelled, and the next process takes it up at that step and lands it
// on the approval that stands: no developer attempt, no review, no repair, and
// nobody deciding anything.
func TestAPromotionTheRestartCutsOffIsTakenUpAgainAtThePromotion(t *testing.T) {
	t.Parallel()
	f := stopAtPromotion(t)

	if !f.paused.Paused || f.paused.Status != runstate.StatusRunning || f.paused.StopClass != "" {
		t.Fatalf("outcome = %#v, want the run kept in flight for the restart, not ended", f.paused)
	}
	stopped, err := f.store.Load(f.paused.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if stopped.RedeployStop == nil || stopped.RedeployStop.Phase != runstate.PhaseIntegrating {
		t.Fatalf("the stop = %#v, want one recorded at the promotion", stopped.RedeployStop)
	}
	if !strings.Contains(stopped.RedeployStop.CutOff, "fast-forward main onto the approved commit failed with exit code -1") {
		t.Fatalf("the stop's cut-off step = %q, want the killed promotion named", stopped.RedeployStop.CutOff)
	}
	if stopped.Integration != nil || stopped.RepairAttempts != 0 || stopped.Status != runstate.StatusRunning {
		t.Fatalf("stopped run = status %s, repairs %d, integration %#v; want it in flight, uncharged, with nothing landed", stopped.Status, stopped.RepairAttempts, stopped.Integration)
	}
	if !redeployStoppedAtPromotion(stopped) || !stoppedForRedeployIsResumable(stopped) || !resumable(stopped) {
		t.Fatalf("the run stopped at its promotion is not one the next session takes up: %#v", stopped)
	}
	if !strings.Contains(f.tracker.Notes, "the promotion is made again on the new build") {
		t.Fatalf("the item's notes do not say the promotion is made again:\n%s", f.tracker.Notes)
	}
	if f.tracker.Blocked || f.tracker.Released || f.tracker.Closed {
		t.Fatalf("the item was blocked, released or closed for the restart: %v", f.tracker.Calls)
	}

	second := orchestratortest.RoleBackend(writeRestartedFeature, approveVerdict)
	outcome, err := automatic(newSharedPipeline(t, f.repository, f.worktreeRoot, f.store, f.tracker, second, []string{"true"}), second).Run(context.Background(), f.tracker.Item.ID)
	if err != nil {
		t.Fatalf("resumed Run() error = %v", err)
	}
	if outcome.RunID != f.paused.RunID || outcome.Integration == nil || !f.tracker.Closed || outcome.Status != runstate.StatusSucceeded {
		t.Fatalf("the run was not taken up at its promotion and landed: %#v", outcome)
	}
	if developers, reviewers := second.RequestsForRole(domain.RoleDeveloper), second.RequestsForRole(domain.RoleReviewer); len(developers) != 0 || len(reviewers) != 0 {
		t.Fatalf("taking the promotion up asked for %d developer and %d reviewer invocations, want none", len(developers), len(reviewers))
	}
	if outcome.RepairAttempts != 0 || outcome.ReviewSessionID != f.first.ReviewerSession {
		t.Fatalf("repairs %d, review session %q; want nothing charged and the first review's approval carried", outcome.RepairAttempts, outcome.ReviewSessionID)
	}
	landed, err := f.store.Load(f.paused.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if landed.Readopted == nil || landed.Readopted.Phase != runstate.PhaseIntegrating {
		t.Fatalf("the landed run's record = %#v, want it to say it was taken up at its promotion after the restart", landed.Readopted)
	}
}

// A restart that arrives as the promotion lands does not undo or cancel it:
// the run finishes, the item is closed, and nothing waits on anybody.
func TestARestartAsThePromotionLandsLetsTheRunFinish(t *testing.T) {
	t.Parallel()
	repository, worktreeRoot, store := restartableFixture(t)
	tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Task", Status: "open"}}
	provider := orchestratortest.RoleBackend(writeRestartedFeature, approveVerdict)
	pipeline := automatic(newSharedPipeline(t, repository, worktreeRoot, store, tracker, provider, []string{"true"}), provider)
	ctx, stop := context.WithCancelCause(context.Background())
	defer stop(nil)
	pipeline.Worktrees = &moveDuringPromotion{WorktreeManager: pipeline.Worktrees, stop: stop}

	outcome, err := pipeline.Run(ctx, tracker.Item.ID)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if outcome.Status != runstate.StatusSucceeded || outcome.Integration == nil || !tracker.Closed || tracker.Blocked {
		t.Fatalf("outcome = %#v (closed=%t blocked=%t), want the landed run finished", outcome, tracker.Closed, tracker.Blocked)
	}
}

// landBranch puts the stopped run's change on its target as its promotion
// would have, and records the landing on the run, as a run stopped after its
// promotion moved the target stands.
func landBranch(t *testing.T, f restartedPromotion) runstate.State {
	t.Helper()
	state, err := f.store.Load(f.paused.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	head := gitLine(t, f.repository, "rev-parse", state.Branch)
	runPipelineGit(t, f.repository, "merge", "--ff-only", "--quiet", head)
	state.Integration = &runstate.Integration{TargetBranch: state.TargetBranch, SourceCommit: head, TargetCommit: head, PreviousTargetCommit: state.BaseCommit}
	state.Phase = runstate.PhaseCompleting
	state.RedeployStop = nil
	if err := f.store.Save(state); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	return state
}

// finishBySweep runs the maintenance sweep over the store and reports the run
// as it left it.
func finishBySweep(t *testing.T, f restartedPromotion) runstate.State {
	t.Helper()
	docket, err := runstate.NewDocketStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	reconciler := Reconciler{
		Tracker: f.tracker, Worktrees: newObserver(t, f.repository, f.worktreeRoot), Store: f.store,
		Docket: docketerOverStore(docket, f.store, automatic(newSharedPipeline(t, f.repository, f.worktreeRoot, f.store, f.tracker, f.first, []string{"true"}), f.first).Config),
	}
	if _, err := reconciler.Reconcile(context.Background()); err != nil {
		t.Fatalf("Reconcile() error = %v", err)
	}
	settled, err := f.store.Load(f.paused.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	return settled
}

// A restart that stops a run after its change landed leaves nothing to make
// again: the run is recorded as stopped after its landing, is neither cancelled
// nor taken up by the next session, and the maintenance sweep finishes it from
// the repository, closing the item.
func TestARunTheRestartStopsAfterItsLandingIsFinishedByTheSweep(t *testing.T) {
	t.Parallel()
	f := stopAtPromotion(t)
	state := landBranch(t, f)
	pipeline := automatic(newSharedPipeline(t, f.repository, f.worktreeRoot, f.store, f.tracker, f.first, []string{"true"}), f.first)
	run := &activeRun{pipeline: pipeline, state: state, claimed: true, outcome: Outcome{RunID: state.RunID, WorkItemID: state.WorkItemID}}

	outcome, err := run.pauseForRedeploy(context.Background(), moveStop(), moveStop())
	if err != nil {
		t.Fatalf("pauseForRedeploy() error = %v", err)
	}
	if !outcome.Paused || outcome.Status != runstate.StatusRunning {
		t.Fatalf("outcome = %#v, want the landed run left in flight, not cancelled", outcome)
	}
	left, err := f.store.Load(state.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if left.LandedBeforeRestart == nil || left.LandedBeforeRestart.Phase != runstate.PhaseCompleting || left.RedeployStop != nil || left.Status != runstate.StatusRunning {
		t.Fatalf("left run = status %s, landed-before-restart %#v, stop %#v; want it recorded as stopped after its landing and still in flight",
			left.Status, left.LandedBeforeRestart, left.RedeployStop)
	}
	if resumable(left) {
		t.Fatalf("a landed run is one the next session would take up to land again: %#v", left)
	}
	if !strings.Contains(f.tracker.Notes, "the maintenance sweep finishes it") {
		t.Fatalf("the item's notes do not say the sweep finishes the run:\n%s", f.tracker.Notes)
	}

	settled := finishBySweep(t, f)
	if settled.Status != runstate.StatusSucceeded || !f.tracker.Closed || f.tracker.Blocked {
		t.Fatalf("after the sweep: status %s, closed %t, blocked %t; want the run finished and the item closed", settled.Status, f.tracker.Closed, f.tracker.Blocked)
	}
	if settled.LandedBeforeRestart == nil {
		t.Fatalf("the finished run's record no longer says the restart stopped it after its landing")
	}
}

// The supervisor's forced stop of a scheduler, which records nothing for
// itself, is given the same two answers: a run stopped at its promotion before
// it landed is given the stop the next session takes it up from, and one whose
// landing is recorded is marked stopped after it and left to the sweep.
func TestAForcedStopAtAPromotionKeepsTheRunOrLeavesItsLandingToTheSweep(t *testing.T) {
	t.Parallel()
	f := stopAtPromotion(t)
	state, err := f.store.Load(f.paused.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if state.Worker == nil {
		t.Fatalf("stopped run carries no worker: %#v", state)
	}
	host := ForcedHost{PID: state.Worker.PID, StartedAt: state.Worker.StartedAt, SessionID: "watch-forced", At: state.UpdatedAt, Bound: moveStop().Bound,
		Why: "the scheduler carrying this run did not stop when asked, so the supervisor forced it to stop"}

	// Not landed: the stop the killed scheduler never wrote is written for it.
	state.RedeployStop = nil
	if err := f.store.Save(state); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	done, err := PreserveRunsOfForcedHost(context.Background(), f.store, host)
	if err != nil || len(done.Preserved) != 1 || len(done.Left) != 0 {
		t.Fatalf("PreserveRunsOfForcedHost() = %+v, %v; want the run at its promotion kept", done, err)
	}
	kept, err := f.store.Load(state.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if !redeployStoppedAtPromotion(kept) || !resumable(kept) {
		t.Fatalf("kept run = %#v, want it taken up at its promotion by the next session", kept.RedeployStop)
	}

	// Landed: recorded as stopped after the landing and left to the sweep.
	landed := landBranch(t, f)
	done, err = PreserveRunsOfForcedHost(context.Background(), f.store, host)
	if err != nil || len(done.Preserved) != 0 || len(done.Left) != 1 {
		t.Fatalf("PreserveRunsOfForcedHost() = %+v, %v; want the landed run left to the sweep", done, err)
	}
	left, err := f.store.Load(landed.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if left.LandedBeforeRestart == nil || left.RedeployStop != nil || resumable(left) {
		t.Fatalf("left run = landed-before-restart %#v, stop %#v; want it marked stopped after its landing and not taken up", left.LandedBeforeRestart, left.RedeployStop)
	}
	if settled := finishBySweep(t, f); settled.Status != runstate.StatusSucceeded || !f.tracker.Closed {
		t.Fatalf("after the sweep: status %s, closed %t; want the run finished", settled.Status, f.tracker.Closed)
	}
}

// The restart that stopped a promotion after it moved the target, before the
// landing was saved, leaves a change the repository already shows on the
// target. Taken up again, the run does not promote it a second time: it is left
// to the sweep, which records the landing from the repository and finishes it.
func TestAPromotionStoppedAfterItMovedTheTargetIsNotMadeAgain(t *testing.T) {
	t.Parallel()
	f := stopAtPromotion(t)
	state, err := f.store.Load(f.paused.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	head := gitLine(t, f.repository, "rev-parse", state.Branch)
	runPipelineGit(t, f.repository, "merge", "--ff-only", "--quiet", head)

	second := orchestratortest.RoleBackend(writeRestartedFeature, approveVerdict)
	outcome, err := automatic(newSharedPipeline(t, f.repository, f.worktreeRoot, f.store, f.tracker, second, []string{"true"}), second).Run(context.Background(), f.tracker.Item.ID)
	if err != nil {
		t.Fatalf("resumed Run() error = %v", err)
	}
	if !outcome.Paused || outcome.Status != runstate.StatusRunning || outcome.Integration != nil {
		t.Fatalf("outcome = %#v, want the run left in flight for the sweep without promoting again", outcome)
	}
	if settled := finishBySweep(t, f); settled.Status != runstate.StatusSucceeded || settled.Integration == nil || settled.Integration.SourceCommit != head || !f.tracker.Closed {
		t.Fatalf("after the sweep: %#v (closed %t); want the landing recorded from the repository and the run finished", settled.Integration, f.tracker.Closed)
	}
}
