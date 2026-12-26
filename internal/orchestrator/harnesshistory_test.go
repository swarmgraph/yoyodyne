package orchestrator

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// A repair on a run whose checkout was swept and rebuilt from the commit the
// harness kept for it.
//
// On October 22 at 09:04 PDT such a repair was ended by the harness's own check
// on the commit it recorded: the run's target had moved on in the ten days it
// stood, the developer merged the target in and left the merge for the harness
// to commit, and the harness's commit finished that merge, bringing other
// people's commits into the history the check reads. These tests drive the same
// path through the pipeline over a real repository: the commit step now commits
// only the checkout, so the repair goes on; and where the check does refuse, the
// run is held for the development manager, charging the item nothing.

// rebuiltCheckoutOnGrant stops a run with its change kept, sweeps its checkout,
// moves the target on under somebody else's name, rebuilds the checkout from the
// commit the harness kept, and records the repair the development manager
// granted on the run, which is the state a decided repair on a rebuilt checkout
// starts from.
func rebuiltCheckoutOnGrant(t *testing.T, tamper func(t *testing.T, manager *gitworktree.Manager, stopped *runstate.State)) (repository, worktreeRoot string, store *runstate.Store, tracker *orchestratortest.Tracker, runID string) {
	t.Helper()
	repository, worktreeRoot, store = restartableFixture(t)
	tracker = &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Task", Status: "open"}}
	outcome := stopWithPreservedChange(t, repository, worktreeRoot, store, tracker, newStoreDocket(t).Apart())
	stopped, err := store.Load(outcome.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if stopped.HarnessCommit == "" {
		t.Fatal("the stopped run recorded no harness commit to rebuild its checkout from")
	}
	manager := pipelineManager(t, repository, worktreeRoot)
	if removal, err := manager.RemovePreservedWorktree(context.Background(), worktreeOf(stopped), gitworktree.KeepUncommittedWork); err != nil || !removal.Removed {
		t.Fatalf("RemovePreservedWorktree() = %#v, error = %v", removal, err)
	}
	if err := os.WriteFile(filepath.Join(repository, "elsewhere.txt"), []byte("somebody else's change\n"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	runPipelineGit(t, repository, "add", "elsewhere.txt")
	runPipelineGit(t, repository, "commit", "-m", "somebody else's change on the target")
	if _, err := manager.RestoreWorktree(context.Background(), worktreeOf(stopped)); err != nil {
		t.Fatalf("RestoreWorktree() error = %v", err)
	}
	if tamper != nil {
		tamper(t, manager, &stopped)
		saveRecord(t, store, stopped)
	}
	if _, err := store.Triage().GrantRepair(context.Background(), tracker.Item.ID, triageDecided(runstate.TriageDecisionRepair, stopped.RunID), 2, docketedNow, environmentalCaps); err != nil {
		t.Fatalf("GrantRepair() error = %v", err)
	}
	continueOnGrant(t, store, tracker, stopped.RunID)
	return repository, worktreeRoot, store, tracker, stopped.RunID
}

// pipelineManager is a worktree manager over repository and worktreeRoot
// configured as newSharedPipeline configures the pipeline's, for the sweep and
// the rebuild the harness's own maintenance and recovery make outside a run.
func pipelineManager(t *testing.T, repository, worktreeRoot string) *gitworktree.Manager {
	t.Helper()
	manager, err := gitworktree.New(gitworktree.Options{
		Runner:                  execution.OSProcessRunner{},
		RepositoryRoot:          repository,
		WorktreeRoot:            worktreeRoot,
		AllowedPrimaryChanges:   []string{".beads/interactions.jsonl", ".beads/issues.jsonl"},
		HarnessWriteDirectories: []string{beads.HarnessWritePath},
		CurrentExports:          []string{".beads/issues.jsonl"},
		Timeout:                 testGitBudget,
	})
	if err != nil {
		t.Fatalf("gitworktree.New() error = %v", err)
	}
	return manager
}

func pipelineGitOutput(t *testing.T, directory string, args ...string) string {
	t.Helper()
	output, err := exec.Command("git", append([]string{"-C", directory}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, output)
	}
	return strings.TrimSpace(string(output))
}

func TestARepairOnARebuiltCheckoutWhoseDeveloperMergedTheTargetGoesOnPastTheHarnessCommitCheck(t *testing.T) {
	t.Parallel()
	repository, worktreeRoot, store, tracker, runID := rebuiltCheckoutOnGrant(t, nil)
	provider := orchestratortest.RoleBackend(func(request backend.RunRequest) error {
		// The developer brings the moved target in and leaves the merge for the
		// harness to commit, as the October repair's developer did.
		merge := exec.Command("git", "-C", request.WorkingDirectory, "merge", "--no-commit", "--no-ff", "main")
		if output, err := merge.CombinedOutput(); err != nil {
			t.Errorf("git merge main: %v: %s", err, output)
		}
		return os.WriteFile(filepath.Join(request.WorkingDirectory, "repaired.txt"), []byte("the repair\n"), 0o600)
	}, approveVerdict)
	continuing := automatic(newSharedPipeline(t, repository, worktreeRoot, store, tracker, provider, []string{"exit 0"}), provider)

	outcome, err := continuing.Run(context.Background(), tracker.Item.ID)
	if errors.Is(err, gitworktree.ErrNotHarnessHistory) {
		t.Fatalf("Run() error = %v, want the repair past the harness's check on its own commit", err)
	}
	state, loadErr := store.Load(runID)
	if loadErr != nil {
		t.Fatalf("Load() error = %v", loadErr)
	}
	if strings.Contains(state.Failure, "harness identity") || strings.Contains(state.Blocker, "harness identity") {
		t.Fatalf("run ended on the harness's check of its own commit: failure %q, blocker %q", state.Failure, state.Blocker)
	}
	if err != nil {
		t.Fatalf("Run() error = %v, outcome = %#v; want the repaired change checked, reviewed and landed", err, outcome)
	}
	if outcome.Integration == nil {
		t.Fatalf("outcome = %#v, want the repaired change landed", outcome)
	}
	if got := pipelineGitOutput(t, repository, "show", "main:repaired.txt"); got != "the repair" {
		t.Fatalf("main:repaired.txt = %q, want the repair landed", got)
	}
}

func TestAHarnessCommitWhoseHistoryIsNotItsOwnHoldsTheRunWithoutSpendingTheRepair(t *testing.T) {
	t.Parallel()
	harnessName, harnessEmail := gitworktree.HarnessIdentity()
	repository, worktreeRoot, store, tracker, runID := rebuiltCheckoutOnGrant(t, func(t *testing.T, _ *gitworktree.Manager, stopped *runstate.State) {
		// The commit the run records is a merge in the harness's name that
		// carries the target's commits, which other people made: the shape the
		// harness's commit took on October 22.
		runPipelineGit(t, stopped.WorktreePath, "-c", "user.name="+harnessName, "-c", "user.email="+harnessEmail,
			"merge", "--quiet", "--no-ff", "-m", "a merge in the harness's name", "main")
		stopped.HarnessCommit = pipelineGitOutput(t, stopped.WorktreePath, "rev-parse", "HEAD")
	})
	provider := orchestratortest.RoleBackend(func(request backend.RunRequest) error {
		return os.WriteFile(filepath.Join(request.WorkingDirectory, "repaired.txt"), []byte("the repair\n"), 0o600)
	}, approveVerdict)
	continuing := automatic(newSharedPipeline(t, repository, worktreeRoot, store, tracker, provider, []string{"exit 0"}), provider)

	outcome, err := continuing.Run(context.Background(), tracker.Item.ID)
	if !errors.Is(err, gitworktree.ErrNotHarnessHistory) {
		t.Fatalf("Run() error = %v, want the run stopped on the history of the harness's recorded commit", err)
	}
	if !outcome.Blocked || !tracker.Blocked {
		t.Fatalf("outcome blocked = %t, item blocked = %t; want the run held for the development manager", outcome.Blocked, tracker.Blocked)
	}
	for _, said := range []string{
		"held this item for the development manager",
		"not the harness's own",
		"not in the developer's work",
		"No repair attempt or review round is counted against the item",
		"the repair the development manager granted is given back",
		"git log",
	} {
		if !strings.Contains(tracker.BlockReason, said) {
			t.Fatalf("blocker = %q, want it to say %q", tracker.BlockReason, said)
		}
	}
	held, err := store.Load(runID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if carried := held.CarriedOutRepairAttempts(); carried != 0 {
		t.Fatalf("carried-out repair attempts = %d, want the grant given back", carried)
	}
	assertSavedStopClass(t, store, runID, runstate.StopHarness)
	stop, ok := held.CurrentStop()
	if !ok || stop.Charged || stop.Cause != runstate.StopCauseOutside || !stop.Listed {
		t.Fatalf("stop = %#v (found %t), want one outside the work, charged nothing, and on the development manager's list", stop, ok)
	}
}
