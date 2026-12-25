package orchestrator

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// failingMove is the fixture's worktree manager with its move onto the target
// failing with err; every other method is the real manager's, so the run reads
// the worktree exactly as it would.
// Where stop is set, it is called first, as a session restarting cancels the
// run's context while the move's Git step is running.
type failingMove struct {
	*gitworktree.Manager
	stop  func()
	err   error
	moves int
}

func (m *failingMove) ReplayForRepair(context.Context, gitworktree.Worktree, string) (gitworktree.Rebase, error) {
	m.moves++
	if m.stop != nil {
		m.stop()
	}
	return gitworktree.Rebase{}, m.err
}

// waitingToMove is the fixture's run taken up at its reconciliation attempt,
// recorded before the change was moved onto a target that moved under it.
func waitingToMove(t *testing.T, f *ciFixture) runstate.State {
	t.Helper()
	_, parked := f.park(t)
	f.targetGains(t, "feature.txt", "somebody else's answer\n")
	state := parked
	state.CIWait = nil
	state.Phase = runstate.PhaseDeveloping
	// An earlier repair is what lets an interrupted run be taken up at all, as
	// in TestAnInterruptedConflictAttemptIsMadeAgainAndNotCountedTwice.
	state.RepairAttempts = 1
	now := time.Now().UTC()
	state.ReplayConflict = &runstate.ReplayConflict{TargetBranch: "main", Phase: runstate.PhaseChecking, RecordedAt: now, Reconciliation: true}
	state.Reconciliation = &runstate.Reconciliation{TargetBranch: "main", UsedAt: now}
	if err := f.store.Save(state); err != nil {
		t.Fatal(err)
	}
	return parked
}

// A restart that cuts off the step moving a change onto the target is the
// restart, not that step failing: the run is left in flight at that step with
// its reconciliation attempt as it was, and the session that comes back makes
// the move and the attempt, charging nothing more.
func TestAMoveOntoTheTargetCutOffByARestartIsTakenAgainAndCostsNoAttempt(t *testing.T) {
	t.Parallel()
	f := newCIFixture(t)
	parked := waitingToMove(t, f)

	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	pipeline := f.pipeline(t, true)
	cut := &failingMove{
		Manager: pipeline.Worktrees.(*gitworktree.Manager),
		stop:    func() { cancel(moveStop()) },
		err:     errors.New("move the worktree to abc failed with exit code -1, writing nothing to its error output; it was cut off before it finished"),
	}
	pipeline.Worktrees = cut
	outcome, err := pipeline.Run(ctx, f.tracker.Item.ID)
	if err != nil {
		t.Fatalf("Run() cut off error = %v", err)
	}
	if cut.moves != 1 || !outcome.Paused || outcome.RedeployStop == nil || !strings.Contains(outcome.RedeployStop.CutOff, "move the change onto the target") {
		t.Fatalf("moves %d, outcome %#v; want the run stopped for the restart, naming the move it cut off", cut.moves, outcome)
	}
	stopped, err := f.store.Load(parked.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if stopped.Status != runstate.StatusRunning || stopped.Phase != runstate.PhaseDeveloping || stopped.RedeployStop == nil || stopped.ReplayConflict == nil || stopped.ReplayConflict.Moved {
		t.Fatalf("status %q, phase %q, stop %#v, conflict %#v; want the run in flight at the move", stopped.Status, stopped.Phase, stopped.RedeployStop, stopped.ReplayConflict)
	}
	if stopped.ReconciliationsUsed() != 1 || stopped.RepairAttempts != 1 || stopped.Failure != "" || f.developed != 1 {
		t.Fatalf("reconciliations %d, attempts %d, failure %q, developed %d; want nothing spent", stopped.ReconciliationsUsed(), stopped.RepairAttempts, stopped.Failure, f.developed)
	}

	again, err := f.pipeline(t, true).Run(context.Background(), f.tracker.Item.ID)
	if err != nil || again.PausedByCIWait == nil {
		t.Fatalf("Run() after the restart = %#v, %v, want the settled change waiting", again, err)
	}
	after, err := f.store.Load(parked.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if after.ReconciliationsUsed() != 1 || after.RepairAttempts != 1 || after.BaseCommit == parked.BaseCommit || f.developed != 2 {
		t.Fatalf("reconciliations %d, attempts %d, base %s, developed %d; want the move taken again on the same attempt", after.ReconciliationsUsed(), after.RepairAttempts, after.BaseCommit, f.developed)
	}
}

// A move that Git itself refuses is a failure, and says how Git ended it, in
// the run's record and on the item, rather than only an exit code.
func TestAMoveOntoTheTargetGitRefusesIsRecordedWithGitsWords(t *testing.T) {
	t.Parallel()
	f := newCIFixture(t)
	parked := waitingToMove(t, f)

	pipeline := f.pipeline(t, true)
	said := "move the worktree to abc failed with exit code 128: fatal: unable to write new index file"
	pipeline.Worktrees = &failingMove{Manager: pipeline.Worktrees.(*gitworktree.Manager), err: errors.New(said)}
	if _, err := pipeline.Run(context.Background(), f.tracker.Item.ID); err == nil {
		t.Fatal("Run() over a refused move succeeded")
	}
	failed, err := f.store.Load(parked.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if failed.Status != runstate.StatusFailed || failed.RedeployStop != nil || !strings.Contains(failed.Failure, said) {
		t.Fatalf("status %q, stop %#v, failure %q; want the run failed with Git's words", failed.Status, failed.RedeployStop, failed.Failure)
	}
	if !strings.Contains(f.tracker.Notes, "fatal: unable to write new index file") {
		t.Fatalf("item notes = %q, want Git's words", f.tracker.Notes)
	}
}
