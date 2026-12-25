package orchestrator

// The switch, end to end through a run: off, a run promotes its own change as
// it always has; on, the approved change is admitted to the queue with no
// replay of its own, the run ends holding no developer slot, and the queue
// lands a candidate it checked and had reviewed; and on while the target lands
// changes only through the forge's own queue, the change is held rather than
// merged the old way, with the repository setting that holds it named, until
// the requirement is removed or the switch is turned off.

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/queuemode"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// queueRun is a run fixture whose developer writes feature.txt and whose
// project checks it with a shell command, with a merge queue wired in.
type queueRun struct {
	repository string
	tracker    *orchestratortest.Tracker
	pipeline   Pipeline
	runs       *runstate.Store
	queue      *runstate.MergeQueueStore
}

func newQueueRun(t *testing.T, moveTargetWhileDeveloping bool) *queueRun {
	t.Helper()
	repository := pipelineRepository(t)
	tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Add the feature", Status: "open"}}
	provider := orchestratortest.RoleBackend(func(request backend.RunRequest) error {
		if moveTargetWhileDeveloping {
			// Somebody lands on the target while the change is being written,
			// which with the switch off is what a run replays its change over.
			moveTarget(t, repository, "landed-meanwhile.txt")
		}
		return os.WriteFile(filepath.Join(request.WorkingDirectory, "feature.txt"), []byte("implemented\n"), 0o600)
	}, approveVerdict, approveVerdict, approveVerdict)
	pipeline, runs := newAutomaticPipeline(t, repository, tracker, provider, []string{"test -f feature.txt"})
	queue, err := runstate.NewMergeQueueStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	pipeline.MergeQueue = queue
	return &queueRun{repository: repository, tracker: tracker, pipeline: pipeline, runs: runs, queue: queue}
}

func (r *queueRun) run(t *testing.T) Outcome {
	t.Helper()
	outcome, err := r.pipeline.Run(context.Background(), "yoyodyne-task")
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	return outcome
}

func (r *queueRun) driver() MergeQueueDriver {
	pipeline := r.pipeline
	worktrees := pipeline.Worktrees.(*gitworktree.Manager)
	return MergeQueueDriver{
		Worker: MergeQueueWorker{Pipeline: &pipeline, Queue: r.queue, Candidates: worktrees, Events: r.queue.AppendEvent, Waiting: MergeQueueWaiting(r.queue)},
		Promoter: MergeQueuePromoter{
			Pipeline: &pipeline, Queue: r.queue, Lander: worktrees,
			Completion: MergeQueueRunCompletion{Store: r.runs, Tracker: r.tracker},
			Repair:     MergeQueueRunHandback{Store: r.runs, Tracker: r.tracker},
		},
		Queues: r.queue,
	}
}

// switchableForgeQueue is a forge whose target lands changes only through the
// forge's own merge queue while required is set, as GitHub reports a branch
// whose rules require it, and whose protection cannot be read while unread is
// set. A person removing the requirement is required going false.
type switchableForgeQueue struct {
	*orchestratortest.Forge
	required *bool
	unread   *error
}

func (f switchableForgeQueue) QueueCapabilities(_ context.Context, branch string) (publish.QueueCapabilities, error) {
	if f.unread != nil && *f.unread != nil {
		return publish.QueueCapabilities{}, *f.unread
	}
	observed := publish.QueueCapabilities{Forge: "github", TargetBranch: branch, ObservedAt: time.Now(), Protected: true, ProtectedBy: "a ruleset"}
	if *f.required {
		observed.QueueAvailable, observed.QueueRequired = true, true
	}
	return observed, nil
}

// heldQueueRun is a published run whose target requires the forge's own merge
// queue, with the merge queue switched on.
type heldQueueRun struct {
	repository string
	tracker    *orchestratortest.Tracker
	forge      *orchestratortest.Forge
	pipeline   Pipeline
	runs       *runstate.Store
	queue      *runstate.MergeQueueStore
	reports    *fakeReports
	required   bool
	unread     error
	// developed counts the developer's invocations.
	developed int
}

func newHeldQueueRun(t *testing.T, queue *runstate.MergeQueueStore, reports *fakeReports) *heldQueueRun {
	t.Helper()
	repository, remote := publishedRepository(t)
	r := &heldQueueRun{
		repository: repository, queue: queue, reports: reports, required: true,
		tracker: &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Task", Status: "open"}},
		forge:   &orchestratortest.Forge{Remote: remote},
	}
	provider := orchestratortest.RoleBackend(func(request backend.RunRequest) error {
		r.developed++
		return os.WriteFile(filepath.Join(request.WorkingDirectory, "feature.txt"), []byte("implemented\n"), 0o600)
	}, approveVerdict, approveVerdict)
	r.pipeline, r.runs = newPublishingPipeline(t, repository, r.tracker, provider, switchableForgeQueue{Forge: r.forge, required: &r.required, unread: &r.unread}, []string{"test -f feature.txt"})
	r.pipeline.MergeQueue = queue
	r.pipeline.Reports = reports
	r.pipeline.Config.Execution.MergeQueue = true
	return r
}

// held looks at the changes the queue holds the way a watching session does,
// resuming a held run at its promotion through the same action `yoyo triage
// resume` is.
func (r *heldQueueRun) held(t *testing.T, outcome Outcome) MergeQueueHeldPass {
	t.Helper()
	docket := newStoreDocket(t)
	stopped, err := r.runs.Load(outcome.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := docketerOverStore(docket, r.runs, r.pipeline.Config).RecordStoppedRun(stopped); err != nil {
		t.Fatal(err)
	}
	resumer := IntegrationResumer{
		Docket: docket, Runs: r.runs, Intake: newIntakeHoldStore(t), Items: r.tracker,
		Worktrees: r.pipeline.Worktrees.(*gitworktree.Manager), Capacity: 1,
		Start: func(ctx context.Context, workItemID, runID string) (Outcome, error) {
			return r.pipeline.Continue(ctx, workItemID, runID)
		},
	}
	forge := switchableForgeQueue{Forge: r.forge, required: &r.required, unread: &r.unread}
	return MergeQueueHeldChanges{
		Docket: docket, Runs: r.runs, Refusals: r.queue, Room: r.queue, Forge: forge,
		Harness: queuemode.Harness{PullRequests: true}, Enabled: r.pipeline.Config.Execution.MergeQueue, ProductID: "yoyodyne",
		Resume: func(ctx context.Context, runID, _ string) (IntegrationResumeResult, error) {
			return resumer.Resume(ctx, IntegrationResumeRequest{Run: runID})
		},
	}.Take(context.Background())
}

var mainQueueKey = runstate.MergeQueueKey{Repository: "yoyodyne", TargetBranch: "main"}

// With the switch on and the target requiring the forge's own merge queue,
// nothing is admitted and nothing is merged the old way: the change is held at
// its promotion with the setting named, one report is filed however many
// changes are held, and no repository setting is touched.
func TestASwitchTurnedOnWhileTheTargetRequiresTheForgesQueueHoldsTheChangeAndReportsOnce(t *testing.T) {
	t.Parallel()

	queue, err := runstate.NewMergeQueueStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	reports := &fakeReports{}
	for round := 1; round <= 2; round++ {
		r := newHeldQueueRun(t, queue, reports)
		outcome, err := r.pipeline.Run(context.Background(), "yoyodyne-task")
		if err == nil || !errors.Is(err, ErrMergeQueueHeld) {
			t.Fatalf("round %d: Run() error = %v, want the change held from the merge queue", round, err)
		}
		if outcome.Integration != nil || outcome.MergeQueue != nil || len(r.forge.Merges) != 0 || outcome.IntegrationRetries != 0 {
			t.Fatalf("round %d: Run() = %#v with %d merges; want nothing admitted, replayed, or merged", round, outcome, len(r.forge.Merges))
		}
		if outcome.IntegrationStop == nil || outcome.IntegrationStop.Cause != runstate.CauseMergeQueueHeld {
			t.Fatalf("round %d: integration stop = %#v, want the change held at its promotion with its approval standing", round, outcome.IntegrationStop)
		}
		if !r.tracker.Blocked || !strings.Contains(r.tracker.BlockReason, "merge queue requirement") || !strings.Contains(r.tracker.BlockReason, "only a person can change") {
			t.Fatalf("round %d: block reason = %q, want the setting that holds it named as a person's", round, r.tracker.BlockReason)
		}
		if !environmentalStop(outcome) {
			t.Fatalf("round %d: the hold counts toward the failure-storm brake", round)
		}
		if remote, err := r.forge.Git("rev-parse", "refs/heads/main"); err != nil || remote != gitLine(t, r.repository, "rev-parse", "main") {
			t.Fatalf("round %d: the remote target moved (%s, %v)", round, remote, err)
		}
	}
	if len(reports.appended) != 1 || reports.appended[0].Role != report.HarnessReporter {
		t.Fatalf("reports = %#v, want exactly one report of the condition from the harness", reports.appended)
	}
	if entries, err := queue.Entries(mainQueueKey); err != nil || len(entries) != 0 {
		t.Fatalf("entries = %#v, %v; want nothing admitted", entries, err)
	}
	if refusal, found, err := queue.Refusal(mainQueueKey); err != nil || !found || !refusal.PersonOnly {
		t.Fatalf("Refusal() = %#v, %t, %v; want the condition recorded beside the queue", refusal, found, err)
	}
}
