package testharness

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/queuemode"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// QueueRun is a run fixture whose developer writes feature.txt and whose
// project checks it with a shell command, with a merge queue wired in.
type QueueRun struct {
	Repository string
	Tracker    *orchestratortest.Tracker
	Pipeline   orchestrator.Pipeline
	Runs       *runstate.Store
	Queue      *runstate.MergeQueueStore
}

func NewQueueRun(t *testing.T, moveTargetWhileDeveloping bool) *QueueRun {
	t.Helper()
	repository := PipelineRepository(t)
	tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Add the feature", Status: "open"}}
	provider := orchestratortest.RoleBackend(func(request backend.RunRequest) error {
		if moveTargetWhileDeveloping {
			// Somebody lands on the target while the change is being written,
			// which with the switch off is what a run replays its change over.
			MoveTarget(t, repository, "landed-meanwhile.txt")
		}
		return os.WriteFile(filepath.Join(request.WorkingDirectory, "feature.txt"), []byte("implemented\n"), 0o600)
	}, ApproveVerdict, ApproveVerdict, ApproveVerdict)
	pipeline, runs := NewAutomaticPipeline(t, repository, tracker, provider, []string{"test -f feature.txt"})
	queue, err := runstate.NewMergeQueueStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	pipeline.MergeQueue = queue
	return &QueueRun{Repository: repository, Tracker: tracker, Pipeline: pipeline, Runs: runs, Queue: queue}
}

func (r *QueueRun) Run(t *testing.T) orchestrator.Outcome {
	t.Helper()
	outcome, err := r.Pipeline.Run(context.Background(), "yoyodyne-task")
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	return outcome
}

func (r *QueueRun) Driver() orchestrator.MergeQueueDriver {
	pipeline := r.Pipeline
	worktrees := pipeline.Worktrees.(*gitworktree.Manager)
	return orchestrator.MergeQueueDriver{
		Worker: orchestrator.MergeQueueWorker{Pipeline: &pipeline, Queue: r.Queue, Candidates: worktrees, Events: r.Queue.AppendEvent, Waiting: orchestrator.MergeQueueWaiting(r.Queue)},
		Promoter: orchestrator.MergeQueuePromoter{
			Pipeline: &pipeline, Queue: r.Queue, Lander: worktrees,
			Completion: orchestrator.MergeQueueRunCompletion{Store: r.Runs, Tracker: r.Tracker},
			Repair:     orchestrator.MergeQueueRunHandback{Store: r.Runs, Tracker: r.Tracker},
		},
		Queues: r.Queue,
	}
}

// SwitchableForgeQueue is a forge whose target lands changes only through the
// forge's own merge queue while required is set, as GitHub reports a branch
// whose rules require it, and whose protection cannot be read while unread is
// set. A person removing the requirement is required going false.
type SwitchableForgeQueue struct {
	*orchestratortest.Forge
	Required *bool
	Unread   *error
}

func (f SwitchableForgeQueue) QueueCapabilities(_ context.Context, branch string) (publish.QueueCapabilities, error) {
	if f.Unread != nil && *f.Unread != nil {
		return publish.QueueCapabilities{}, *f.Unread
	}
	observed := publish.QueueCapabilities{Forge: "github", TargetBranch: branch, ObservedAt: time.Now(), Protected: true, ProtectedBy: "a ruleset"}
	if *f.Required {
		observed.QueueAvailable, observed.QueueRequired = true, true
	}
	return observed, nil
}

// HeldQueueRun is a published run whose target requires the forge's own merge
// queue, with the merge queue switched on.
type HeldQueueRun struct {
	Repository string
	Tracker    *orchestratortest.Tracker
	Forge      *orchestratortest.Forge
	Pipeline   orchestrator.Pipeline
	Runs       *runstate.Store
	Queue      *runstate.MergeQueueStore
	Reports    *FakeReports
	Required   bool
	Unread     error
	// Developed counts the developer's invocations.
	Developed int
}

func NewHeldQueueRun(t *testing.T, queue *runstate.MergeQueueStore, reports *FakeReports) *HeldQueueRun {
	t.Helper()
	repository, remote := PublishedRepository(t)
	r := &HeldQueueRun{
		Repository: repository, Queue: queue, Reports: reports, Required: true,
		Tracker: &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Task", Status: "open"}},
		Forge:   &orchestratortest.Forge{Remote: remote},
	}
	provider := orchestratortest.RoleBackend(func(request backend.RunRequest) error {
		r.Developed++
		return os.WriteFile(filepath.Join(request.WorkingDirectory, "feature.txt"), []byte("implemented\n"), 0o600)
	}, ApproveVerdict, ApproveVerdict)
	r.Pipeline, r.Runs = NewPublishingPipeline(t, repository, r.Tracker, provider, SwitchableForgeQueue{Forge: r.Forge, Required: &r.Required, Unread: &r.Unread}, []string{"test -f feature.txt"})
	r.Pipeline.MergeQueue = queue
	r.Pipeline.Reports = reports
	r.Pipeline.Config.Execution.MergeQueue = true
	return r
}

// Held looks at the changes the queue holds the way a watching session does,
// resuming a held run at its promotion through the same action `yoyo triage
// resume` is.
func (r *HeldQueueRun) Held(t *testing.T, outcome orchestrator.Outcome) orchestrator.MergeQueueHeldPass {
	t.Helper()
	docket := NewStoreDocket(t)
	stopped, err := r.Runs.Load(outcome.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DocketerOverStore(docket, r.Runs, r.Pipeline.Config).RecordStoppedRun(stopped); err != nil {
		t.Fatal(err)
	}
	resumer := orchestrator.IntegrationResumer{
		Docket: docket, Runs: r.Runs, Intake: NewIntakeHoldStore(t), Items: r.Tracker,
		Worktrees: r.Pipeline.Worktrees.(*gitworktree.Manager), Capacity: 1,
		Start: func(ctx context.Context, workItemID, runID string) (orchestrator.Outcome, error) {
			return r.Pipeline.Continue(ctx, workItemID, runID)
		},
	}
	forge := SwitchableForgeQueue{Forge: r.Forge, Required: &r.Required, Unread: &r.Unread}
	return orchestrator.MergeQueueHeldChanges{
		Docket: docket, Runs: r.Runs, Refusals: r.Queue, Room: r.Queue, Forge: forge,
		Harness: queuemode.Harness{PullRequests: true}, Enabled: r.Pipeline.Config.Execution.MergeQueue, ProductID: "yoyodyne",
		Resume: func(ctx context.Context, runID, _ string) (orchestrator.IntegrationResumeResult, error) {
			return resumer.Resume(ctx, orchestrator.IntegrationResumeRequest{Run: runID})
		},
	}.Take(context.Background())
}

var MainQueueKey = runstate.MergeQueueKey{Repository: "yoyodyne", TargetBranch: "main"}
