package orchestrator

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/shutdown"
)

// processStop is the cause a stop signal cancels a process's work with, as
// `yoyo stop` sending the scheduler SIGTERM makes it.
func processStop() shutdown.Stop {
	return shutdown.Stop{Signal: "terminated", At: time.Date(2026, 11, 20, 12, 59, 0, 0, time.FixedZone("PST", -8*3600))}
}

// stopDuringCommit asks the process to stop the moment the harness begins
// committing what a developer attempt left, so the commit is the step under way
// when the run is stopped. Where cut is set, the commit's Git command is killed
// part-way, as the three runs stopped at 12:59 PST on November 20 were.
type stopDuringCommit struct {
	WorktreeManager
	stop func(error)
	cut  bool
	once sync.Once
}

func (w *stopDuringCommit) CommitAttempt(ctx context.Context, worktree gitworktree.Worktree, message string) (string, error) {
	first := false
	w.once.Do(func() {
		first = true
		w.stop(processStop())
	})
	if first && w.cut {
		return "", errors.New("list worktrees failed with exit code -1: ")
	}
	// The commit runs under a context the stop does not cancel at once
	// (finishingStep), so it is still live here.
	if ctx.Err() != nil {
		return "", errors.New("the commit ran under a context the stop had already cancelled")
	}
	return w.WorktreeManager.CommitAttempt(ctx, worktree, message)
}

// An operator's stop that lands while the harness is committing what the
// developer left lets the commit finish, records the run as stopped for a
// restart rather than cancelled, keeps the item claimed, and the next start
// continues the same run from its kept branch.
func TestAnOperatorsStopDuringTheCommitKeepsTheWorkAndTheNextStartContinuesIt(t *testing.T) {
	t.Parallel()

	repository, worktreeRoot, store := restartableFixture(t)
	tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Task", Status: "open"}}
	develop := func(request backend.RunRequest) error {
		return os.WriteFile(filepath.Join(request.WorkingDirectory, "feature.txt"), []byte("implemented\n"), 0o600)
	}
	first := orchestratortest.RoleBackend(develop, approveVerdict)
	pipeline := automatic(newSharedPipeline(t, repository, worktreeRoot, store, tracker, first, []string{"true"}), first)
	ctx, stop := context.WithCancelCause(context.Background())
	defer stop(nil)
	pipeline.Worktrees = &stopDuringCommit{WorktreeManager: pipeline.Worktrees, stop: stop}

	paused, err := pipeline.Run(ctx, tracker.Item.ID)
	if err != nil {
		t.Fatalf("Run() error = %v, want the stopped run reported as a pause", err)
	}
	if !paused.Paused || paused.RedeployStop == nil || paused.Status != runstate.StatusRunning {
		t.Fatalf("outcome = %#v, want a run stopped for a restart and kept in flight, not cancelled", paused)
	}
	stopped, err := store.Load(paused.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if stopped.HarnessCommit == "" {
		t.Fatal("no harness commit recorded: the commit under way when the stop came did not finish")
	}
	if stopped.RedeployStop == nil || stopped.RedeployStop.ProcessStop != "terminated" || stopped.RedeployStop.CutOff != "" {
		t.Fatalf("the stop = %#v, want a process stop naming its signal that cut off no step", stopped.RedeployStop)
	}
	if stopped.Status != runstate.StatusRunning || stopped.RepairAttempts != 0 {
		t.Fatalf("the stopped run = status %s, repairs %d; want it in flight and uncharged", stopped.Status, stopped.RepairAttempts)
	}
	if !stoppedForRedeployIsResumable(stopped) {
		t.Fatalf("the stopped run is not one the next start takes up: %#v", stopped)
	}
	if tracker.Blocked || tracker.Released {
		t.Fatalf("the item was blocked or released for the stop: %v", tracker.Calls)
	}
	if !strings.Contains(tracker.Notes, "stopped this run for a restart") || !strings.Contains(tracker.Notes, "not given back to a fresh start from main") {
		t.Fatalf("the item's notes do not say the run was stopped for a restart and kept:\n%s", tracker.Notes)
	}
	if said := describeRedeployStop(*stopped.RedeployStop); !strings.Contains(said, "asked to stop (terminated)") {
		t.Fatalf("the stop is described as %q, want it to name the process stop", said)
	}
	if reason := readoptionReason(stopped); !strings.Contains(reason, "re-adopted after a restart") || !strings.Contains(reason, "kept branch") {
		t.Fatalf("the re-adoption reason is %q, want it to name the restart and the kept branch", reason)
	}

	// The next start continues the same run, from the branch the stop kept,
	// rather than starting the item over from main.
	second := orchestratortest.RoleBackend(develop, approveVerdict)
	outcome, err := automatic(newSharedPipeline(t, repository, worktreeRoot, store, tracker, second, []string{"true"}), second).Run(context.Background(), tracker.Item.ID)
	if err != nil {
		t.Fatalf("resumed Run() error = %v", err)
	}
	if outcome.RunID != paused.RunID || outcome.Branch != paused.Branch || outcome.Integration == nil || !tracker.Closed {
		t.Fatalf("the run was not continued from its kept branch and finished: %#v", outcome)
	}
}

// A stop that kills the commit's Git command part-way is still the stop, not
// that step failing: the run is kept in flight with the cut-off step named,
// nothing is charged, and the next start continues it.
func TestAnOperatorsStopThatCutsTheCommitOffIsStillAStopForARestart(t *testing.T) {
	t.Parallel()

	repository, worktreeRoot, store := restartableFixture(t)
	tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Task", Status: "open"}}
	develop := func(request backend.RunRequest) error {
		return os.WriteFile(filepath.Join(request.WorkingDirectory, "feature.txt"), []byte("implemented\n"), 0o600)
	}
	first := orchestratortest.RoleBackend(develop, approveVerdict)
	pipeline := automatic(newSharedPipeline(t, repository, worktreeRoot, store, tracker, first, []string{"true"}), first)
	ctx, stop := context.WithCancelCause(context.Background())
	defer stop(nil)
	pipeline.Worktrees = &stopDuringCommit{WorktreeManager: pipeline.Worktrees, stop: stop, cut: true}

	paused, err := pipeline.Run(ctx, tracker.Item.ID)
	if err != nil {
		t.Fatalf("Run() error = %v, want the stopped run reported as a pause", err)
	}
	stopped, err := store.Load(paused.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if stopped.Status != runstate.StatusRunning || stopped.RedeployStop == nil || !stopped.RedeployStop.ForProcessStop() ||
		!strings.Contains(stopped.RedeployStop.CutOff, "list worktrees failed with exit code -1") {
		t.Fatalf("the stopped run = status %s, stop %#v; want it in flight with the cut-off command named", stopped.Status, stopped.RedeployStop)
	}
	if tracker.Blocked || tracker.Released {
		t.Fatalf("the item was blocked or released for the stop: %v", tracker.Calls)
	}

	second := orchestratortest.RoleBackend(develop, approveVerdict)
	outcome, err := automatic(newSharedPipeline(t, repository, worktreeRoot, store, tracker, second, []string{"true"}), second).Run(context.Background(), tracker.Item.ID)
	if err != nil {
		t.Fatalf("resumed Run() error = %v", err)
	}
	if outcome.RunID != paused.RunID || outcome.Integration == nil || !tracker.Closed {
		t.Fatalf("the run was not taken up again and finished: %#v", outcome)
	}
}

// A watch session whose process is asked to stop stops the runs it hosts for a
// restart, naming the signal, rather than cancelling them.
func TestASessionWhoseProcessIsAskedToStopStopsItsRunsForARestart(t *testing.T) {
	t.Parallel()

	session, stopSession := context.WithCancelCause(context.Background())
	runCtx, cancel := hostedContext(session, 0, &hostedLandings{})
	defer cancel(nil)
	stopSession(processStop())
	<-runCtx.Done()
	drained, forRestart := drainedForRedeploy(runCtx)
	if !forRestart || drained.Signal != "terminated" || drained.Bound != 0 {
		t.Fatalf("the run's stop = %+v (for a restart: %v), want a process stop naming its signal", drained, forRestart)
	}
	if !errors.Is(runCtx.Err(), context.Canceled) {
		t.Fatalf("the run's context = %v, want it cancelled", runCtx.Err())
	}
}

// The claim audit never gives back the item of a run an operator's stop put
// down, however long the product stays stopped: the next start continues it
// from its kept branch, and a release would start the item over from main.
func TestTheClaimAuditKeepsTheItemOfARunStoppedByAnOperatorsStop(t *testing.T) {
	t.Parallel()

	store, err := runstate.NewStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	stopped := recordedRun(t, "yoyodyne-ifd.428.184", runstate.StatusRunning, auditMoment.Add(-9*time.Hour))
	stopped.Phase = runstate.PhaseDeveloping
	stopped.RedeployStop = &runstate.RedeployStop{At: stopped.UpdatedAt, Phase: runstate.PhaseDeveloping, ProcessStop: "terminated"}
	if err := store.Create(stopped); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	auditor := ClaimAuditor{
		Tracker:   newClaimHarness(),
		Runs:      store,
		Releases:  &claimLog{},
		ProductID: "yoyodyne",
		Clock:     fixedClock{at: auditMoment},
	}
	sweep, err := auditor.Audit(context.Background(), []beads.WorkItem{
		claimedItem("yoyodyne-ifd.428.184", "Stopped by the operator overnight"),
	})
	if err != nil {
		t.Fatalf("Audit() error = %v", err)
	}
	if len(sweep.Released) != 0 {
		t.Fatalf("released = %+v, want the claim kept for the next start", sweep.Released)
	}
	kept, err := store.Load(stopped.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if kept.Status != runstate.StatusRunning || kept.RedeployStop == nil {
		t.Fatalf("the run reads as %s with stop %+v, want it still in flight and owed its continuation", kept.Status, kept.RedeployStop)
	}
}
