package testharness

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/review"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

var QueueKey = runstate.MergeQueueKey{Repository: "yoyodyne", TargetBranch: "main"}

// QueueChecks are the fixture project's checks: a file test and a script the
// project carries, neither of them anything to do with Go.
var QueueChecks = []string{"test -f feature.txt", "sh ./scripts/check.sh"}

type QueueFixture struct {
	T          *testing.T
	Repository string
	Head       string
	Worker     orchestrator.MergeQueueWorker
	Queue      *runstate.MergeQueueStore
	Records    *FlakyGenerations
	Checks     *CountingChecks
	Reviewer   *CountingReviewer
	Runs       orchestrator.StateStore
	Entry      runstate.MergeQueueEntry
	Events     *EventRecorder
}

func NewQueueFixture(t *testing.T, verdicts ...string) *QueueFixture {
	t.Helper()
	return NewQueueFixtureOn(t, true, verdicts...)
}

// NewQueueFixtureOn is NewQueueFixture with the target moved after the change
// was made, or left where the change was cut from, so the candidate's files
// are the approved head's (mergequeueidentical.go).
func NewQueueFixtureOn(t *testing.T, targetMoves bool, verdicts ...string) *QueueFixture {
	t.Helper()
	repository := PipelineRepository(t)
	WriteQueueFile(t, repository, "scripts/check.sh", "#!/bin/sh\nset -e\ntest -f other.txt\ngrep -q implemented feature.txt\n")
	WriteQueueFile(t, repository, "other.txt", "other work\n")
	RunPipelineGit(t, repository, "add", ".")
	RunPipelineGit(t, repository, "commit", "-m", "the project and its checks")
	RunPipelineGit(t, repository, "switch", "-c", "change")
	WriteQueueFile(t, repository, "feature.txt", "implemented\n")
	RunPipelineGit(t, repository, "add", "feature.txt")
	RunPipelineGit(t, repository, "commit", "-m", "the approved change")
	head := GitLine(t, repository, "rev-parse", "HEAD")
	RunPipelineGit(t, repository, "switch", "main")
	if targetMoves {
		MoveTarget(t, repository, "landed-before.txt")
	}

	if len(verdicts) == 0 {
		verdicts = []string{ApproveVerdict, ApproveVerdict, ApproveVerdict, ApproveVerdict, ApproveVerdict}
	}
	provider := orchestratortest.RoleBackend(func(backend.RunRequest) error { return nil }, verdicts...)
	tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Add the feature", Description: "Add feature.txt.", Status: "in_progress"}}
	pipeline, store := NewAutomaticPipeline(t, repository, tracker, provider, QueueChecks)

	queue, err := runstate.NewMergeQueueStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	runID, err := runstate.NewRunID()
	if err != nil {
		t.Fatal(err)
	}
	entry, _, err := queue.Admit(context.Background(), runstate.MergeQueueAdmission{
		Key: QueueKey, WorkItemID: "yoyodyne-task", WorkItemTitle: "Add the feature", RunID: runID,
		ApprovedHead: head, IntegrationPolicy: "automatic", Mode: runstate.MergeQueueHarness,
		ModeEvidence: HarnessModeEvidence(),
	})
	if err != nil {
		t.Fatal(err)
	}
	// The run that made the change was approved at its head, by a reviewer of
	// its own. That approval admitted it; it is not the candidate's.
	runs := &AdmittedRun{StateStore: store, State: runstate.State{
		RunID: runID, WorkItemID: "yoyodyne-task", ProviderSessionID: "developer-session",
		ReviewDecision: string(review.DecisionApprove), ReviewSessionID: "earlier-reviewer-session", ReviewHeadCommit: head,
	}}
	pipeline.Store = runs
	fixture := &QueueFixture{
		T: t, Repository: repository, Head: head, Queue: queue, Entry: entry, Runs: runs,
		Records:  &FlakyGenerations{MergeQueueStore: queue},
		Checks:   &CountingChecks{Runner: pipeline.Checks},
		Reviewer: &CountingReviewer{Reviewer: pipeline.Reviewer},
		Events:   &EventRecorder{},
	}
	pipeline.Checks = fixture.Checks
	pipeline.Reviewer = fixture.Reviewer
	fixture.Worker = orchestrator.MergeQueueWorker{
		Pipeline: &pipeline, Queue: fixture.Records,
		Candidates: pipeline.Worktrees.(*gitworktree.Manager),
		Events:     fixture.Events.Record,
	}
	return fixture
}

func (f *QueueFixture) Work() (orchestrator.MergeQueueVerification, error) {
	f.T.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	return f.Worker.Work(ctx, QueueKey)
}

// Restart is work asked for again after an earlier call took a stage's hold
// and let it go — a worker that died with the stage unfinished, or one that
// set a stage aside — once nothing that stage started is still running. It is
// asked again for a bounded while if it waits on that stage, as the queue asks
// again on its next pass. A call that takes the same stage's hold for the same
// generation a second time goes through it, or first waits for everything the
// earlier start began to end (AwaitEnded).
//
// A stage's hold is a lock that stays taken while any copy of its file is
// open. Every process this test binary starts, for whichever test is running
// beside this one, begins with a copy of every descriptor the binary has open,
// close-on-exec ones included, and keeps them until it has replaced itself
// with its program; on a loaded machine that can take tens of milliseconds. So
// a hold the earlier worker has just closed can still read as taken, and the
// worker is right to wait. A hold something keeps for the whole bound still
// fails the test, with the wait it reported.
func (f *QueueFixture) Restart() (orchestrator.MergeQueueVerification, error) {
	f.T.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		verification, err := f.Work()
		if err != nil || !strings.Contains(verification.Waiting, "may still be running from an earlier start") || time.Now().After(deadline) {
			return verification, err
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// AwaitEnded waits, for a bounded while, until no stage of the entry's latest
// generation reads as running: until every process the earlier start recorded
// has ended and every copy of a stage's hold has been let go. A restart after it
// finds nothing the earlier start left behind, so what it does next does not
// depend on how quickly those processes ended. A stage still read as running
// at the bound fails the test with the reason the queue gave.
func (f *QueueFixture) AwaitEnded() {
	f.T.Helper()
	generations := f.Generations()
	if len(generations) == 0 {
		return
	}
	generation := generations[len(generations)-1]
	deadline := time.Now().Add(30 * time.Second)
	for _, stage := range []runstate.MergeQueueStage{runstate.MergeQueueStageChecks, runstate.MergeQueueStageReview, runstate.MergeQueueStageBase} {
		for {
			running, reason, err := f.Queue.StageRunning(QueueKey, generation, stage)
			if err != nil {
				f.T.Fatalf("StageRunning(%s) error = %v", stage, err)
			}
			if !running {
				break
			}
			if time.Now().After(deadline) {
				f.T.Fatalf("the %s the earlier start began still reads as running: %s", stage, reason)
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
}

func (f *QueueFixture) Generations() []runstate.MergeQueueGeneration {
	f.T.Helper()
	generations, err := f.Queue.Generations(QueueKey, f.Entry.EntryID)
	if err != nil {
		f.T.Fatalf("Generations() error = %v", err)
	}
	return generations
}

func (f *QueueFixture) Configured() runstate.MergeQueueCheckConfiguration {
	return runstate.NewMergeQueueCheckConfiguration(f.Worker.Pipeline.Config.Checks)
}

// MoveTarget lands one commit on main in the primary checkout.
// HarnessModeEvidence is the reason an admission records for being in the
// harness's queue, which every entry these tests work is in.
func HarnessModeEvidence() runstate.MergeQueueModeEvidence {
	return runstate.MergeQueueModeEvidence{
		ObservedAt:  time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC),
		Explanation: "The project has no forge that can say whether it has a merge queue. The harness runs the queue itself.",
	}
}

func MoveTarget(t *testing.T, repository, file string) {
	t.Helper()
	WriteQueueFile(t, repository, file, file+"\n")
	RunPipelineGit(t, repository, "add", file)
	RunPipelineGit(t, repository, "commit", "-m", "landed "+file)
}

func WriteQueueFile(t *testing.T, root, relative, content string) {
	t.Helper()
	path := filepath.Join(root, relative)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func ReadQueueFile(t *testing.T, root, relative string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(root, relative))
	if err != nil {
		return ""
	}
	return string(content)
}

// AdmittedRun answers for the run an entry was admitted for, and for any
// other run a test admits beside it.
type AdmittedRun struct {
	orchestrator.StateStore
	State  runstate.State
	Others map[string]runstate.State
}

func (r *AdmittedRun) Load(runID string) (runstate.State, error) {
	if other, found := r.Others[runID]; found {
		return other, nil
	}
	if runID != r.State.RunID {
		return runstate.State{}, runstate.ErrNoRunInFlight
	}
	return r.State, nil
}

// Update makes a narrow update as the store does, on the record held here.
func (r *AdmittedRun) Update(_ context.Context, runID string, update runstate.RunUpdate) (runstate.State, error) {
	held, err := r.Load(runID)
	if err != nil {
		return runstate.State{}, err
	}
	next, changed, err := runstate.ApplyUpdate(held, update)
	if err != nil || !changed {
		return held, err
	}
	if _, found := r.Others[runID]; found {
		r.Others[runID] = next
	} else {
		r.State = next
	}
	return next, nil
}

// FlakyGenerations loses or half-loses the generation writes fail picks: write
// is whether the record lands anyway, and the error is what the writer is told.
type FlakyGenerations struct {
	*runstate.MergeQueueStore
	Fail func(runstate.MergeQueueGeneration) (write bool, err error)
}

func (f *FlakyGenerations) RecordGeneration(lease *runstate.Lease, key runstate.MergeQueueKey, generation runstate.MergeQueueGeneration) error {
	if f.Fail != nil {
		if write, err := f.Fail(generation); err != nil {
			if write {
				if saved := f.MergeQueueStore.RecordGeneration(lease, key, generation); saved != nil {
					return saved
				}
			}
			return err
		}
	}
	return f.MergeQueueStore.RecordGeneration(lease, key, generation)
}

type CountingChecks struct {
	Mu     sync.Mutex
	Runner orchestrator.CheckRunner
	Before func(call int)
	// Finished is told each check's result as the runner reports it, after
	// the caller's own Finished.
	Finished func(call int, result checks.Result)
	Count    int
	Dir      string
	Commands [][]string
}

func (c *CountingChecks) Run(ctx context.Context, request checks.Request, sink func(execution.Event) error) ([]checks.Result, uint64, error) {
	c.Mu.Lock()
	c.Count++
	call := c.Count
	c.Dir = request.Directory
	c.Commands = append(c.Commands, slices.Clone(request.Commands))
	finished := c.Finished
	c.Mu.Unlock()
	if c.Before != nil {
		c.Before(call)
	}
	if finished != nil {
		told := request.Finished
		request.Finished = func(result checks.Result) {
			if told != nil {
				told(result)
			}
			finished(call, result)
		}
	}
	return c.Runner.Run(ctx, request, sink)
}

// Ran is the checks each call was asked to run, in order.
func (c *CountingChecks) Ran() [][]string {
	c.Mu.Lock()
	defer c.Mu.Unlock()
	return slices.Clone(c.Commands)
}

func (c *CountingChecks) Calls() int {
	c.Mu.Lock()
	defer c.Mu.Unlock()
	return c.Count
}

func (c *CountingChecks) Directory() string {
	c.Mu.Lock()
	defer c.Mu.Unlock()
	return c.Dir
}

type CountingReviewer struct {
	Mu       sync.Mutex
	Reviewer orchestrator.ChangeReviewer
	Before   func(call int)
	// Instead answers a call in the reviewer's place where it says so.
	Instead  func(call int) (review.Result, error, bool)
	Requests []review.Request
}

func (r *CountingReviewer) Review(ctx context.Context, request review.Request) (review.Result, error) {
	r.Mu.Lock()
	r.Requests = append(r.Requests, request)
	call := len(r.Requests)
	r.Mu.Unlock()
	if r.Before != nil {
		r.Before(call)
	}
	if r.Instead != nil {
		if result, err, answered := r.Instead(call); answered {
			return result, err
		}
	}
	return r.Reviewer.Review(ctx, request)
}

func (r *CountingReviewer) Calls() int {
	r.Mu.Lock()
	defer r.Mu.Unlock()
	return len(r.Requests)
}

func (r *CountingReviewer) Last() review.Request {
	r.Mu.Lock()
	defer r.Mu.Unlock()
	return r.Requests[len(r.Requests)-1]
}

type EventRecorder struct {
	Mu     sync.Mutex
	Events []execution.Event
}

func (e *EventRecorder) Record(event execution.Event) error {
	e.Mu.Lock()
	defer e.Mu.Unlock()
	e.Events = append(e.Events, event)
	return nil
}

func (e *EventRecorder) Count() int {
	e.Mu.Lock()
	defer e.Mu.Unlock()
	return len(e.Events)
}
