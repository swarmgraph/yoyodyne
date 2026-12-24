package orchestrator

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// A fresh start of an item whose last run ended with its change kept goes on
// from that change, which keptChangeToStartFrom names, and only then.
func TestAFreshStartGoesOnFromTheChangeTheLastRunKept(t *testing.T) {
	t.Parallel()
	kept := runstate.State{RunID: "run-1", WorkItemID: "item-1", Status: runstate.StatusCancelled, Phase: runstate.PhaseChecking,
		Branch: "yoyodyne/item-1/run-1", HarnessCommit: "abc123"}
	if lift := keptChangeToStartFrom(kept); lift == nil || lift.RunID != kept.RunID || lift.Branch != kept.Branch || !lift.FallBackToTarget {
		t.Fatalf("keptChangeToStartFrom() = %#v, want the kept branch, falling back to the target where it has gone", lift)
	}
	for name, change := range map[string]func(*runstate.State){
		"a run still in flight":           func(s *runstate.State) { s.Status = runstate.StatusRunning },
		"a run that succeeded":            func(s *runstate.State) { s.Status = runstate.StatusSucceeded },
		"a run whose change landed":       func(s *runstate.State) { s.Integration = &runstate.Integration{} },
		"a run whose pull request merged": func(s *runstate.State) { s.PullRequest = &runstate.PullRequest{Merged: true} },
		"a run whose branch was removed":  func(s *runstate.State) { s.BranchRemoved = true },
		"a run whose change was retired":  func(s *runstate.State) { s.ArtifactsRetiredBy = "run-2" },
		"a run that committed nothing":    func(s *runstate.State) { s.HarnessCommit = "" },
		"a run with no branch":            func(s *runstate.State) { s.Branch = "" },
	} {
		run := kept
		change(&run)
		if lift := keptChangeToStartFrom(run); lift != nil {
			t.Errorf("keptChangeToStartFrom(%s) = %#v, want nothing to start from", name, lift)
		}
	}
}

// A run given back with its change kept is not rebuilt from the target: the
// scheduler's next start of the item begins with that change in its worktree,
// and records the commit it started from.
func TestTheNextStartOfAnItemWhoseRunWasGivenBackContinuesItsKeptBranch(t *testing.T) {
	t.Parallel()

	repository, worktreeRoot, store := restartableFixture(t)
	tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Task", Status: "open"}}
	commands := []string{"true"}
	develop := func(request backend.RunRequest) error {
		return os.WriteFile(filepath.Join(request.WorkingDirectory, "feature.txt"), []byte("implemented\n"), 0o600)
	}
	ctx, stop := context.WithCancelCause(context.Background())
	defer stop(nil)
	first := orchestratortest.RoleBackend(develop, approveVerdict)
	respond := first.Respond
	first.Respond = func(request backend.RunRequest) (backend.RunResult, error) {
		if request.Role == domain.RoleReviewer {
			stop(RedeployDrain{At: time.Date(2026, 10, 18, 17, 51, 0, 0, time.UTC), Bound: 15 * time.Minute, SessionID: "watch-before"})
			return backend.RunResult{}, context.Canceled
		}
		return respond(request)
	}
	paused, err := automatic(newSharedPipeline(t, repository, worktreeRoot, store, tracker, first, commands), first).Run(ctx, tracker.Item.ID)
	if err != nil || !paused.Paused {
		t.Fatalf("Run() = %#v, %v, want the first run stopped for a restart", paused, err)
	}
	// The item is given back with the change kept: the run ends, its branch
	// stays, and the item reads open again.
	given, err := store.Load(paused.RunID)
	if err != nil {
		t.Fatal(err)
	}
	// What the reviewer was shown is the commit the checks passed on, which is
	// what runstate.State.CheckedWholeSinceApproval compares.
	if given.ReviewHeadCommit == "" || given.ReviewHeadCommit != given.HarnessCommit || given.ChecksPassed == nil || given.ChecksPassed.Commit != given.HarnessCommit {
		t.Fatalf("review head %q, checks passed %#v, harness commit %q: want the review and the checks bound to the commit the run holds", given.ReviewHeadCommit, given.ChecksPassed, given.HarnessCommit)
	}
	at := time.Now().UTC()
	given.Status, given.RedeployStop, given.UpdatedAt = runstate.StatusCancelled, nil, at
	given.CompletedAt = &at
	given.Failure = "the item was given back with its change kept"
	if err := store.Save(given); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	tracker.Item.Status = "open"

	sawKeptChange := false
	second := orchestratortest.RoleBackend(func(request backend.RunRequest) error {
		data, err := os.ReadFile(filepath.Join(request.WorkingDirectory, "feature.txt"))
		sawKeptChange = sawKeptChange || (err == nil && string(data) == "implemented\n")
		return nil
	}, approveVerdict)
	next := automatic(newSharedPipeline(t, repository, worktreeRoot, store, tracker, second, commands), second)
	next.Selection = runstate.Selection{By: runstate.SelectedByScheduler, Reason: "the next ready item"}
	next.NewRunID = func() (string, error) { return "run-fedcba9876543210fedcba9876543210", nil }
	outcome, err := next.Run(context.Background(), tracker.Item.ID)
	if err != nil {
		t.Fatalf("second Run() error = %v", err)
	}
	if outcome.RunID == paused.RunID {
		t.Fatalf("second Run() took up %s again, want a fresh run", outcome.RunID)
	}
	if !sawKeptChange {
		t.Fatal("the fresh run's developer found no kept change in its worktree, want it started from the kept branch")
	}
	started, err := store.Load(outcome.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if started.Selection == nil || started.Selection.Lift == nil || started.Selection.Lift.RunID != paused.RunID || started.LiftedCommit != given.HarnessCommit {
		t.Fatalf("fresh run's selection = %#v, lifted commit %q, want it started from run %s at %s", started.Selection, started.LiftedCommit, paused.RunID, given.HarnessCommit)
	}
}
