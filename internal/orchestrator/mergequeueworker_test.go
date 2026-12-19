package orchestrator

// The merge queue worker's verification of a candidate. The project here is
// not a Go project: its checks are shell commands over its own files, which is
// all the harness ever assumes a project declares.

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
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/review"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

var queueKey = runstate.MergeQueueKey{Repository: "yoyodyne", TargetBranch: "main"}

// queueChecks are the fixture project's checks: a file test and a script the
// project carries, neither of them anything to do with Go.
var queueChecks = []string{"test -f feature.txt", "sh ./scripts/check.sh"}

type queueFixture struct {
	t          *testing.T
	repository string
	head       string
	worker     MergeQueueWorker
	queue      *runstate.MergeQueueStore
	records    *flakyGenerations
	checks     *countingChecks
	reviewer   *countingReviewer
	runs       StateStore
	entry      runstate.MergeQueueEntry
	events     *eventRecorder
}

func newQueueFixture(t *testing.T, verdicts ...string) *queueFixture {
	t.Helper()
	return newQueueFixtureOn(t, true, verdicts...)
}

// newQueueFixtureOn is newQueueFixture with the target moved after the change
// was made, or left where the change was cut from, so the candidate's files
// are the approved head's (mergequeueidentical.go).
func newQueueFixtureOn(t *testing.T, targetMoves bool, verdicts ...string) *queueFixture {
	t.Helper()
	repository := pipelineRepository(t)
	writeQueueFile(t, repository, "scripts/check.sh", "#!/bin/sh\nset -e\ntest -f other.txt\ngrep -q implemented feature.txt\n")
	writeQueueFile(t, repository, "other.txt", "other work\n")
	runPipelineGit(t, repository, "add", ".")
	runPipelineGit(t, repository, "commit", "-m", "the project and its checks")
	runPipelineGit(t, repository, "switch", "-c", "change")
	writeQueueFile(t, repository, "feature.txt", "implemented\n")
	runPipelineGit(t, repository, "add", "feature.txt")
	runPipelineGit(t, repository, "commit", "-m", "the approved change")
	head := gitLine(t, repository, "rev-parse", "HEAD")
	runPipelineGit(t, repository, "switch", "main")
	if targetMoves {
		moveTarget(t, repository, "landed-before.txt")
	}

	if len(verdicts) == 0 {
		verdicts = []string{approveVerdict, approveVerdict, approveVerdict, approveVerdict, approveVerdict}
	}
	provider := orchestratortest.RoleBackend(func(backend.RunRequest) error { return nil }, verdicts...)
	tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Add the feature", Description: "Add feature.txt.", Status: "in_progress"}}
	pipeline, store := newAutomaticPipeline(t, repository, tracker, provider, queueChecks)

	queue, err := runstate.NewMergeQueueStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	runID, err := runstate.NewRunID()
	if err != nil {
		t.Fatal(err)
	}
	entry, _, err := queue.Admit(context.Background(), runstate.MergeQueueAdmission{
		Key: queueKey, WorkItemID: "yoyodyne-task", WorkItemTitle: "Add the feature", RunID: runID,
		ApprovedHead: head, IntegrationPolicy: "automatic", Mode: runstate.MergeQueueHarness,
		ModeEvidence: harnessModeEvidence(),
	})
	if err != nil {
		t.Fatal(err)
	}
	// The run that made the change was approved at its head, by a reviewer of
	// its own. That approval admitted it; it is not the candidate's.
	runs := &admittedRun{StateStore: store, state: runstate.State{
		RunID: runID, WorkItemID: "yoyodyne-task", ProviderSessionID: "developer-session",
		ReviewDecision: string(review.DecisionApprove), ReviewSessionID: "earlier-reviewer-session", ReviewHeadCommit: head,
	}}
	pipeline.Store = runs
	fixture := &queueFixture{
		t: t, repository: repository, head: head, queue: queue, entry: entry, runs: runs,
		records:  &flakyGenerations{MergeQueueStore: queue},
		checks:   &countingChecks{runner: pipeline.Checks},
		reviewer: &countingReviewer{reviewer: pipeline.Reviewer},
		events:   &eventRecorder{},
	}
	pipeline.Checks = fixture.checks
	pipeline.Reviewer = fixture.reviewer
	fixture.worker = MergeQueueWorker{
		Pipeline: &pipeline, Queue: fixture.records,
		Candidates: pipeline.Worktrees.(*gitworktree.Manager),
		Events:     fixture.events.record,
	}
	return fixture
}

func (f *queueFixture) work() (MergeQueueVerification, error) {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	return f.worker.Work(ctx, queueKey)
}

// restart is work asked for again after an earlier call took a stage's hold
// and let it go — a worker that died with the stage unfinished, or one that
// set a stage aside — once nothing that stage started is still running. It is
// asked again for a bounded while if it waits on that stage, as the queue asks
// again on its next pass. A call that takes the same stage's hold for the same
// generation a second time goes through it, or first waits for everything the
// earlier start began to end (awaitEnded).
//
// A stage's hold is a lock that stays taken while any copy of its file is
// open. Every process this test binary starts, for whichever test is running
// beside this one, begins with a copy of every descriptor the binary has open,
// close-on-exec ones included, and keeps them until it has replaced itself
// with its program; on a loaded machine that can take tens of milliseconds. So
// a hold the earlier worker has just closed can still read as taken, and the
// worker is right to wait. A hold something keeps for the whole bound still
// fails the test, with the wait it reported.
func (f *queueFixture) restart() (MergeQueueVerification, error) {
	f.t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		verification, err := f.work()
		if err != nil || !strings.Contains(verification.Waiting, "may still be running from an earlier start") || time.Now().After(deadline) {
			return verification, err
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// awaitEnded waits, for a bounded while, until no stage of the entry's latest
// generation reads as running: until every process the earlier start recorded
// has ended and every copy of a stage's hold has been let go. A restart after it
// finds nothing the earlier start left behind, so what it does next does not
// depend on how quickly those processes ended. A stage still read as running
// at the bound fails the test with the reason the queue gave.
func (f *queueFixture) awaitEnded() {
	f.t.Helper()
	generations := f.generations()
	if len(generations) == 0 {
		return
	}
	generation := generations[len(generations)-1]
	deadline := time.Now().Add(30 * time.Second)
	for _, stage := range []runstate.MergeQueueStage{runstate.MergeQueueStageChecks, runstate.MergeQueueStageReview, runstate.MergeQueueStageBase} {
		for {
			running, reason, err := f.queue.StageRunning(queueKey, generation, stage)
			if err != nil {
				f.t.Fatalf("StageRunning(%s) error = %v", stage, err)
			}
			if !running {
				break
			}
			if time.Now().After(deadline) {
				f.t.Fatalf("the %s the earlier start began still reads as running: %s", stage, reason)
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
}

func (f *queueFixture) generations() []runstate.MergeQueueGeneration {
	f.t.Helper()
	generations, err := f.queue.Generations(queueKey, f.entry.EntryID)
	if err != nil {
		f.t.Fatalf("Generations() error = %v", err)
	}
	return generations
}

func (f *queueFixture) configured() runstate.MergeQueueCheckConfiguration {
	return runstate.NewMergeQueueCheckConfiguration(f.worker.Pipeline.Config.Checks)
}

// TestARestartPartWayThroughTheChecksRunsOnlyTheChecksThatHadNotPassed is the
// watch session restarting onto a new build while a candidate's second check
// is waiting to start: the first check passed before the cut, so the session
// that comes back keeps its result and runs only the second.
func TestARestartPartWayThroughTheChecksRunsOnlyTheChecksThatHadNotPassed(t *testing.T) {
	t.Parallel()

	f := newQueueFixture(t)
	stages := &queueCheckStages{}
	ctx, cancel := context.WithTimeout(withQueueCheckStages(context.Background(), stages), 5*time.Minute)
	defer cancel()
	// The restart lands as the first check passes: the session closes its
	// queues to new check stages and stops the pass before the next check.
	f.checks.finished = func(call int, result checks.Result) {
		if call == 1 && result.Command == queueChecks[0] {
			stages.close()
			cancel()
		}
	}
	verification, _ := f.worker.Work(ctx, queueKey)
	if verification.Verified {
		t.Fatalf("Work() = %#v; want the cut stage to earn nothing", verification)
	}
	cut := f.generations()[0]
	if cut.CheckRun == nil || cut.CheckRun.FinishedAt == nil || !strings.Contains(cut.CheckRun.Problem, "cut off by the restart") ||
		!strings.Contains(cut.CheckRun.Problem, queueChecks[1]) {
		t.Fatalf("checks after the cut = %#v, want the second check recorded as cut off by the restart", cut.CheckRun)
	}

	f.checks.finished = nil
	verification, err := f.restart()
	if err != nil || !verification.Verified {
		t.Fatalf("Work() after the restart = %#v, %v", verification, err)
	}
	after := verification.Generation
	if after.Number != 1 || after.Candidate != cut.Candidate || len(after.Interruptions) != 1 {
		t.Fatalf("generation = %#v, want the same candidate with one interrupted attempt", after)
	}
	interrupted := after.Interruptions[0]
	if interrupted.Stage != runstate.MergeQueueStageChecks || !strings.Contains(interrupted.Problem, "cut off by the restart") ||
		len(interrupted.Passed) != 1 || interrupted.Passed[0].Command != queueChecks[0] {
		t.Fatalf("interruption = %#v, want the restart's cut recorded with the first check's pass", interrupted)
	}
	if ran := f.checks.ran(); len(ran) != 2 || !slices.Equal(ran[0], queueChecks) || !slices.Equal(ran[1], queueChecks[1:]) {
		t.Fatalf("checks ran %v, want every check once and then only the one cut off", ran)
	}
	if !slices.Equal(after.CheckRun.Kept, queueChecks[:1]) || after.CheckRun.RunWhole != "" {
		t.Fatalf("checks = %#v, want the first check's result kept", after.CheckRun)
	}
	if len(after.CheckRun.Results) != len(queueChecks) || after.CheckRun.Results[0].Command != queueChecks[0] || after.CheckRun.Results[1].Command != queueChecks[1] {
		t.Fatalf("results = %#v, want one per check in the configured order", after.CheckRun.Results)
	}
	if err := after.Gate(f.configured()); err != nil {
		t.Fatalf("Gate() = %v, want the kept and the new results to earn the gate together", err)
	}
	// The cut was the restart's, not the change's: recovery reads it as
	// judging nothing and charges nothing for it.
	failure, found, err := ClassifyMergeQueueFailure(MergeQueueFailureEvidence{Generations: []runstate.MergeQueueGeneration{cut}, Configured: f.configured()})
	if err != nil || !found || failure.Class != runstate.MergeQueueInfrastructureFailure || !strings.Contains(failure.Reason, "nothing is charged") {
		t.Fatalf("ClassifyMergeQueueFailure() = %#v, %v, %v; want an interruption nothing is charged for", failure, found, err)
	}
}

func TestAnAttemptWhoseRecordCannotSayWhatPassedRunsEveryCheckAndSaysWhy(t *testing.T) {
	t.Parallel()

	generation := runstate.MergeQueueGeneration{
		EntryID: "mqe-1", EntryOrder: 1, TargetBranch: "main", TargetBase: "base", Heads: []string{"head"},
		Candidate: "candidate", Content: "tree", AuthorSession: "developer-session",
		Checks: runstate.NewMergeQueueCheckConfiguration(queueChecks),
	}
	started := time.Date(2026, 11, 9, 21, 0, 0, 0, time.UTC)
	passed := runstate.MergeQueueCheckResult{Command: queueChecks[0], Passed: true, Status: "succeeded"}

	kept, why := keptQueueChecks(generation)
	if kept != nil || why != "" {
		t.Fatalf("keptQueueChecks() with no interruption = %v, %q; want nothing kept and nothing to say", kept, why)
	}
	for _, test := range []struct {
		name         string
		interruption runstate.MergeQueueInterruption
		says         string
	}{
		{"written before passes were kept", runstate.MergeQueueInterruption{Stage: runstate.MergeQueueStageChecks, StartedAt: started}, "does not say which checks had passed"},
		{"bound to another generation", runstate.MergeQueueInterruption{Stage: runstate.MergeQueueStageChecks, StartedAt: started, Binding: "another", Passed: []runstate.MergeQueueCheckResult{passed}}, "names another candidate or check list"},
		{"naming a check not configured", runstate.MergeQueueInterruption{Stage: runstate.MergeQueueStageChecks, StartedAt: started, Binding: generation.Binding(),
			Passed: []runstate.MergeQueueCheckResult{{Command: "make gone", Passed: true}}}, `"make gone"`},
	} {
		recorded := generation
		recorded.Interruptions = []runstate.MergeQueueInterruption{test.interruption}
		kept, why := keptQueueChecks(recorded)
		if kept != nil || !strings.Contains(why, test.says) || !strings.Contains(why, "every check runs again") {
			t.Errorf("%s: keptQueueChecks() = %v, %q; want every check run with why saying %q", test.name, kept, why, test.says)
		}
	}
	recorded := generation
	recorded.Interruptions = []runstate.MergeQueueInterruption{{Stage: runstate.MergeQueueStageChecks, StartedAt: started, Binding: generation.Binding(), Passed: []runstate.MergeQueueCheckResult{passed}}}
	if kept, why := keptQueueChecks(recorded); len(kept) != 1 || kept[0] != passed || why != "" {
		t.Fatalf("keptQueueChecks() = %v, %q; want the first check kept", kept, why)
	}
}

// moveTarget lands one commit on main in the primary checkout.
// harnessModeEvidence is the reason an admission records for being in the
// harness's queue, which every entry these tests work is in.
func harnessModeEvidence() runstate.MergeQueueModeEvidence {
	return runstate.MergeQueueModeEvidence{
		ObservedAt:  time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC),
		Explanation: "The project has no forge that can say whether it has a merge queue. The harness runs the queue itself.",
	}
}

func moveTarget(t *testing.T, repository, file string) {
	t.Helper()
	writeQueueFile(t, repository, file, file+"\n")
	runPipelineGit(t, repository, "add", file)
	runPipelineGit(t, repository, "commit", "-m", "landed "+file)
}

func writeQueueFile(t *testing.T, root, relative, content string) {
	t.Helper()
	path := filepath.Join(root, relative)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func readQueueFile(t *testing.T, root, relative string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(root, relative))
	if err != nil {
		return ""
	}
	return string(content)
}

// admittedRun answers for the run an entry was admitted for, and for any
// other run a test admits beside it.
type admittedRun struct {
	StateStore
	state  runstate.State
	others map[string]runstate.State
}

func (r *admittedRun) Load(runID string) (runstate.State, error) {
	if other, found := r.others[runID]; found {
		return other, nil
	}
	if runID != r.state.RunID {
		return runstate.State{}, runstate.ErrNoRunInFlight
	}
	return r.state, nil
}

// Update makes a narrow update as the store does, on the record held here.
func (r *admittedRun) Update(_ context.Context, runID string, update runstate.RunUpdate) (runstate.State, error) {
	held, err := r.Load(runID)
	if err != nil {
		return runstate.State{}, err
	}
	next, changed, err := runstate.ApplyUpdate(held, update)
	if err != nil || !changed {
		return held, err
	}
	if _, found := r.others[runID]; found {
		r.others[runID] = next
	} else {
		r.state = next
	}
	return next, nil
}

// flakyGenerations loses or half-loses the generation writes fail picks: write
// is whether the record lands anyway, and the error is what the writer is told.
type flakyGenerations struct {
	*runstate.MergeQueueStore
	fail func(runstate.MergeQueueGeneration) (write bool, err error)
}

func (f *flakyGenerations) RecordGeneration(lease *runstate.Lease, key runstate.MergeQueueKey, generation runstate.MergeQueueGeneration) error {
	if f.fail != nil {
		if write, err := f.fail(generation); err != nil {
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

type countingChecks struct {
	mu     sync.Mutex
	runner CheckRunner
	before func(call int)
	// finished is told each check's result as the runner reports it, after
	// the caller's own Finished.
	finished func(call int, result checks.Result)
	count    int
	dir      string
	commands [][]string
}

func (c *countingChecks) Run(ctx context.Context, request checks.Request, sink func(execution.Event) error) ([]checks.Result, uint64, error) {
	c.mu.Lock()
	c.count++
	call := c.count
	c.dir = request.Directory
	c.commands = append(c.commands, slices.Clone(request.Commands))
	finished := c.finished
	c.mu.Unlock()
	if c.before != nil {
		c.before(call)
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
	return c.runner.Run(ctx, request, sink)
}

// ran is the checks each call was asked to run, in order.
func (c *countingChecks) ran() [][]string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.commands)
}

func (c *countingChecks) calls() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.count
}

func (c *countingChecks) directory() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.dir
}

type countingReviewer struct {
	mu       sync.Mutex
	reviewer ChangeReviewer
	before   func(call int)
	// instead answers a call in the reviewer's place where it says so.
	instead  func(call int) (review.Result, error, bool)
	requests []review.Request
}

func (r *countingReviewer) Review(ctx context.Context, request review.Request) (review.Result, error) {
	r.mu.Lock()
	r.requests = append(r.requests, request)
	call := len(r.requests)
	r.mu.Unlock()
	if r.before != nil {
		r.before(call)
	}
	if r.instead != nil {
		if result, err, answered := r.instead(call); answered {
			return result, err
		}
	}
	return r.reviewer.Review(ctx, request)
}

func (r *countingReviewer) calls() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.requests)
}

func (r *countingReviewer) last() review.Request {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.requests[len(r.requests)-1]
}

type eventRecorder struct {
	mu     sync.Mutex
	events []execution.Event
}

func (e *eventRecorder) record(event execution.Event) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.events = append(e.events, event)
	return nil
}

func (e *eventRecorder) count() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.events)
}
