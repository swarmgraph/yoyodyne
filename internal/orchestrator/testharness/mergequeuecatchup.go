package testharness

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

const ConflictFree = "test -f feature.txt && ! grep -q '<<<<<<<' feature.txt"

// NewCatchUpRun is a queue run whose developer writes feature.txt on its
// first attempt and, on every later one, does what resolve says to the
// worktree it is handed. Its checks refuse a feature.txt still holding
// conflict markers.
func NewCatchUpRun(t *testing.T, resolve func(dir string) error) (*QueueRun, *orchestratortest.Backend) {
	t.Helper()
	return NewCatchUpRunWithVerdicts(t, resolve, ApproveVerdict)
}

// NewCatchUpRunWithVerdicts is NewCatchUpRun with the reviews' verdicts given,
// in the order the reviews are asked, the last repeating.
func NewCatchUpRunWithVerdicts(t *testing.T, resolve func(dir string) error, verdicts ...string) (*QueueRun, *orchestratortest.Backend) {
	t.Helper()
	return NewCatchUpRunWriting(t, func(dir string) error {
		return os.WriteFile(filepath.Join(dir, "feature.txt"), []byte("implemented\n"), 0o600)
	}, resolve, verdicts...)
}

// NewCatchUpRunWriting is NewCatchUpRunWithVerdicts with the first attempt's
// work given too.
func NewCatchUpRunWriting(t *testing.T, first, resolve func(dir string) error, verdicts ...string) (*QueueRun, *orchestratortest.Backend) {
	t.Helper()
	repository := PipelineRepository(t)
	tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Add the feature", Status: "open"}}
	attempts := 0
	provider := orchestratortest.RoleBackend(func(request backend.RunRequest) error {
		attempts++
		if attempts == 1 {
			return first(request.WorkingDirectory)
		}
		return resolve(request.WorkingDirectory)
	}, verdicts...)
	pipeline, runs := NewAutomaticPipeline(t, repository, tracker, provider, []string{ConflictFree})
	queue, err := runstate.NewMergeQueueStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	pipeline.MergeQueue = queue
	pipeline.Config.Execution.MergeQueue = true
	return &QueueRun{Repository: repository, Tracker: tracker, Pipeline: pipeline, Runs: runs, Queue: queue}, provider
}

// CatchUpDriver is the queue's driver with the hand-back wired as the product
// wires it: able to give a run its catch-up.
func (r *QueueRun) CatchUpDriver() orchestrator.MergeQueueDriver {
	driver := r.Driver()
	checkouts, _ := r.Pipeline.Worktrees.(orchestrator.MergeQueueCatchUpCheckouts)
	driver.Promoter.Repair = orchestrator.MergeQueueRunHandback{
		Store: r.Runs, Tracker: r.Tracker,
		CatchUp: r.Runs, Capacity: r.Pipeline.Config.Execution.MaxConcurrentDevelopers,
		Checkouts: checkouts,
	}
	return driver
}

func (r *QueueRun) CatchUpPass(t *testing.T, key runstate.MergeQueueKey) runstate.MergeQueuePass {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	return r.CatchUpDriver().Pass(ctx, key)
}

// ConflictOnTarget lands on the target its own feature.txt, which the queued
// change also adds, so the queued head no longer merges onto it.
func ConflictOnTarget(t *testing.T, repository, content string) {
	t.Helper()
	WriteQueueFile(t, repository, "feature.txt", content)
	RunPipelineGit(t, repository, "add", "feature.txt")
	RunPipelineGit(t, repository, "commit", "-m", "the target's own feature.txt")
}

// ResolveBothSides is a developer that keeps both answers.
func ResolveBothSides(dir string) error {
	return os.WriteFile(filepath.Join(dir, "feature.txt"), []byte("implemented\nsomething else\n"), 0o600)
}

// ClearCheckout does to a queued run what the maintenance sweep does to one
// whose change waits long in the queue: its checkout is removed and its record
// says so. With deleteBranch the branch goes too, and the record says that.
func (r *QueueRun) ClearCheckout(t *testing.T, runID string, deleteBranch bool) runstate.State {
	t.Helper()
	state, err := r.Runs.Load(runID)
	if err != nil {
		t.Fatal(err)
	}
	RunPipelineGit(t, r.Repository, "worktree", "remove", "--force", state.WorktreePath)
	swept := time.Now().UTC()
	state.WorktreeRemoved = true
	state.WorktreeSweptAt = &swept
	if deleteBranch {
		RunPipelineGit(t, r.Repository, "branch", "-D", state.Branch)
		state.BranchRemoved = true
		state.BranchSweptAt = &swept
	}
	if err := r.Runs.Save(state); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(state.WorktreePath); !os.IsNotExist(err) {
		t.Fatalf("checkout %s still there after clearing: %v", state.WorktreePath, err)
	}
	return state
}
