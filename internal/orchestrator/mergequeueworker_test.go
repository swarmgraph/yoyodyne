package orchestrator

// The merge queue worker's verification of a candidate. The project here is
// not a Go project: its checks are shell commands over its own files, which is
// all the harness ever assumes a project declares.

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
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

func TestTheQueueWorkerVerifiesTheExactCandidateWithoutThePromotionLease(t *testing.T) {
	t.Parallel()

	f := newQueueFixture(t)
	target := gitLine(t, f.repository, "rev-parse", "main")
	// Whoever is promoting into the branch holds its promotion lease the whole
	// time; the queue's checks and review must not need it.
	promotion, err := f.runs.LeasePromotion(context.Background(), "main")
	if err != nil {
		t.Fatal(err)
	}
	defer promotion.Release()

	verification, err := f.work()
	if err != nil {
		t.Fatalf("Work() error = %v", err)
	}
	if !verification.Verified || verification.Drift != 0 || verification.Entry.EntryID != f.entry.EntryID {
		t.Fatalf("Work() = %#v, want the entry verified", verification)
	}
	generation := verification.Generation
	if generation.Number != 1 || generation.TargetBase != target || len(generation.Heads) != 1 || generation.Heads[0] != f.head ||
		generation.AuthorSession != "developer-session" || !generation.Checks.Same(f.configured()) {
		t.Fatalf("generation = %#v, want the target, the approved head, the author and the configured checks", generation)
	}
	if parents := gitLine(t, f.repository, "rev-list", "--parents", "-n", "1", generation.Candidate); parents != generation.Candidate+" "+target+" "+f.head {
		t.Fatalf("candidate parents = %q, want the target then the approved head", parents)
	}
	if content := gitLine(t, f.repository, "rev-parse", generation.Candidate+"^{tree}"); content != generation.Content {
		t.Fatalf("content = %s, recorded %s", content, generation.Content)
	}
	if len(generation.CheckRun.Results) != len(queueChecks) {
		t.Fatalf("check results = %#v", generation.CheckRun.Results)
	}
	if generation.Review.SessionID != "reviewer-session" || generation.Review.Decision != string(review.DecisionApprove) {
		t.Fatalf("review = %#v, want the candidate's own approval", generation.Review)
	}
	// The run's own approval admitted the change and did not stand in for the
	// candidate's review, which was asked for the item the change was made for.
	if f.reviewer.calls() != 1 {
		t.Fatalf("reviewer asked %d times, want once for the candidate", f.reviewer.calls())
	}
	request := f.reviewer.last()
	if request.WorkItemID != "yoyodyne-task" || !strings.Contains(request.Changes.Patch, "+implemented") ||
		strings.Contains(request.Changes.Patch, "landed-before") || request.Spend.RunID != f.entry.RunID || request.Spend.WorkItemID != "yoyodyne-task" ||
		!strings.Contains(request.Context, generation.Candidate) {
		t.Fatalf("review request = %#v, want the candidate over its base, charged to the entry's run and item", request)
	}
	if f.checks.directory() != generation.Checkout || readQueueFile(t, generation.Checkout, "feature.txt") != "implemented\n" {
		t.Fatalf("checks ran in %s, want the candidate's checkout %s", f.checks.directory(), generation.Checkout)
	}
	if f.events.count() == 0 {
		t.Fatal("the checks and the review recorded no events")
	}
	// Nothing moved: not the target, and not the change's own branch.
	if gitLine(t, f.repository, "rev-parse", "main") != target || gitLine(t, f.repository, "rev-parse", "change") != f.head {
		t.Fatal("verifying the candidate moved a branch")
	}
	verified, err := f.queue.VerifiedGeneration(queueKey, f.entry.EntryID, f.configured())
	if err != nil || verified.Binding() != generation.Binding() {
		t.Fatalf("VerifiedGeneration() = %v, want the generation a promotion can read", err)
	}

	// Asking again finds the evidence and runs nothing again.
	again, err := f.work()
	if err != nil || !again.Verified || again.Generation.Binding() != generation.Binding() {
		t.Fatalf("second Work() = %#v, %v", again, err)
	}
	if f.checks.calls() != 1 || f.reviewer.calls() != 1 {
		t.Fatalf("checks ran %d times and the review %d, want each once", f.checks.calls(), f.reviewer.calls())
	}
}

// The candidate's own review is rendered under the project's review_limits, so a
// change its run was reviewed whole under is not measured against other limits
// in the queue.
func TestTheQueuesReviewIsRenderedUnderTheProjectsReviewLimits(t *testing.T) {
	t.Parallel()

	f := newQueueFixture(t)
	f.worker.Pipeline.Config.ReviewLimits = gitworktree.ReviewLimits{DiffKiB: 128, FileKiB: 96, Files: 300}
	recorded := &limitsRecorder{MergeQueueCandidates: f.worker.Candidates}
	f.worker.Candidates = recorded
	if _, err := f.work(); err != nil {
		t.Fatalf("Work() error = %v", err)
	}
	want := gitworktree.DiffLimits{MaxTotalBytes: 128 << 10, MaxFileBytes: 96 << 10, MaxFiles: 300}
	if recorded.limits != want {
		t.Fatalf("the candidate was rendered under %+v, want the project's %+v", recorded.limits, want)
	}
}

// limitsRecorder keeps the limits a candidate's change was rendered under.
type limitsRecorder struct {
	MergeQueueCandidates
	limits gitworktree.DiffLimits
}

func (r *limitsRecorder) CandidateChanges(ctx context.Context, base, candidate string, limits gitworktree.DiffLimits) (gitworktree.BranchChange, error) {
	r.limits = limits
	return r.MergeQueueCandidates.CandidateChanges(ctx, base, candidate, limits)
}

func TestTheTargetMovingDuringTheChecksRebuildsAndVerifiesAfresh(t *testing.T) {
	t.Parallel()

	f := newQueueFixture(t)
	f.checks.before = func(call int) {
		if call == 1 {
			moveTarget(t, f.repository, "landed-during-checks.txt")
		}
	}
	verification, err := f.work()
	if err != nil || !verification.Verified || verification.Drift != 1 {
		t.Fatalf("Work() = %#v, %v; want one rebuild and a verified candidate", verification, err)
	}
	generations := f.generations()
	if len(generations) != 2 {
		t.Fatalf("generations = %d, want the drifted one and its replacement", len(generations))
	}
	first, second := generations[0], generations[1]
	moved := gitLine(t, f.repository, "rev-parse", "main")
	if first.Invalidated == nil || first.Invalidated.Reason != runstate.MergeQueueTargetMoved || first.Invalidated.ObservedTarget != moved {
		t.Fatalf("first generation invalidation = %#v, want the move recorded", first.Invalidated)
	}
	if second.TargetBase != moved || readQueueFile(t, second.Checkout, "landed-during-checks.txt") == "" {
		t.Fatalf("second generation base = %s, want it built on the moved target %s", second.TargetBase, moved)
	}
	// The first generation's checks stay where they were earned and authorize
	// nothing; the review was only ever asked about the second.
	if first.CheckRun == nil || first.CheckRun.Binding != first.Binding() || first.Review != nil {
		t.Fatalf("first generation evidence = %#v, %#v", first.CheckRun, first.Review)
	}
	if f.checks.calls() != 2 || f.reviewer.calls() != 1 {
		t.Fatalf("checks ran %d times and the review %d, want 2 and 1", f.checks.calls(), f.reviewer.calls())
	}
	// Drift is charged to nobody: the change's run is untouched.
	if state, err := f.runs.Load(f.entry.RunID); err != nil || state.RepairAttempts != 0 {
		t.Fatalf("run record = %#v, %v; drift must charge no repair", state, err)
	}
}

func TestTheTargetMovingDuringTheReviewRebuildsAndVerifiesAfresh(t *testing.T) {
	t.Parallel()

	f := newQueueFixture(t)
	f.reviewer.before = func(call int) {
		if call == 1 {
			moveTarget(t, f.repository, "landed-during-review.txt")
		}
	}
	verification, err := f.work()
	if err != nil || !verification.Verified || verification.Drift != 1 {
		t.Fatalf("Work() = %#v, %v; want one rebuild and a verified candidate", verification, err)
	}
	generations := f.generations()
	if len(generations) != 2 || generations[0].Review == nil || generations[0].Invalidated == nil {
		t.Fatalf("generations = %#v, want the reviewed-then-drifted one and its replacement", generations)
	}
	if err := generations[0].Gate(f.configured()); err == nil {
		t.Fatal("the drifted generation still passes its gate")
	}
	if generations[1].Review.Binding != generations[1].Binding() || generations[1].Review.Binding == generations[0].Review.Binding {
		t.Fatal("the second generation's review is not its own")
	}
	if f.checks.calls() != 2 || f.reviewer.calls() != 2 {
		t.Fatalf("checks ran %d times and the review %d, want each twice", f.checks.calls(), f.reviewer.calls())
	}
}

func TestChangedChecksInvalidateAVerifiedGeneration(t *testing.T) {
	t.Parallel()

	f := newQueueFixture(t)
	if verification, err := f.work(); err != nil || !verification.Verified {
		t.Fatalf("Work() = %#v, %v", verification, err)
	}
	f.worker.Pipeline.Config.Checks = append(append([]string(nil), queueChecks...), "test -f other.txt")
	verification, err := f.work()
	if err != nil || !verification.Verified || verification.Generation.Number != 2 {
		t.Fatalf("Work() = %#v, %v; want a second generation verified under the new checks", verification, err)
	}
	if first := f.generations()[0]; first.Invalidated == nil || first.Invalidated.Reason != runstate.MergeQueueChecksChanged {
		t.Fatalf("first generation invalidation = %#v", first.Invalidated)
	}
	if len(verification.Generation.CheckRun.Results) != 3 || f.reviewer.calls() != 2 {
		t.Fatalf("second generation checks = %#v, reviews = %d", verification.Generation.CheckRun.Results, f.reviewer.calls())
	}
}

func TestAFailingCheckOrARepairVerdictIsAVerificationThatDidNotPass(t *testing.T) {
	t.Parallel()

	failing := newQueueFixture(t)
	failing.worker.Pipeline.Config.Checks = []string{"test -f feature.txt", "test -f missing.txt"}
	verification, err := failing.work()
	if err != nil || verification.Verified || !strings.Contains(verification.Refusal, "did not pass") {
		t.Fatalf("Work() = %#v, %v; want a refusal for the failing check", verification, err)
	}
	if failing.reviewer.calls() != 0 {
		t.Fatal("a candidate that failed its checks was sent for review")
	}

	repaired := newQueueFixture(t, repairVerdict)
	verification, err = repaired.work()
	if err != nil || verification.Verified || !strings.Contains(verification.Refusal, `"repair"`) {
		t.Fatalf("Work() = %#v, %v; want a refusal for the repair verdict", verification, err)
	}
}

func TestARestartDuringTheChecksKeepsWhatPassedOnTheSameCandidate(t *testing.T) {
	t.Parallel()

	f := newQueueFixture(t)
	// The worker dies with the checks finished and the stage's result not
	// written: what is on the record is checks that began, and each check that
	// passed, written as it passed.
	f.records.fail = func(g runstate.MergeQueueGeneration) (bool, error) {
		if g.CheckRun != nil && g.CheckRun.FinishedAt != nil {
			return false, errors.New("the worker died")
		}
		return false, nil
	}
	if _, err := f.work(); err == nil {
		t.Fatal("Work() succeeded past a lost record")
	}
	before := f.generations()[0]
	f.records.fail = nil
	verification, err := f.restart()
	if err != nil || !verification.Verified {
		t.Fatalf("Work() after the restart = %#v, %v", verification, err)
	}
	after := verification.Generation
	if after.Number != 1 || after.Candidate != before.Candidate || len(after.Interruptions) != 1 || after.Interruptions[0].Stage != runstate.MergeQueueStageChecks {
		t.Fatalf("generation = %#v, want the same candidate with the interrupted checks recorded", after)
	}
	if passed := after.Interruptions[0].Passed; len(passed) != len(queueChecks) {
		t.Fatalf("interruption kept %#v, want every check that passed before the restart", passed)
	}
	if !slices.Equal(after.CheckRun.Kept, queueChecks) || len(after.CheckRun.Results) != len(queueChecks) || after.CheckRun.RunWhole != "" {
		t.Fatalf("checks = %#v, want every result kept from before the restart", after.CheckRun)
	}
	// Every check had passed, so none runs again.
	if f.checks.calls() != 1 || f.reviewer.calls() != 1 {
		t.Fatalf("checks ran %d times and the review %d, want 1 and 1", f.checks.calls(), f.reviewer.calls())
	}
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

func TestARestartDuringTheReviewAsksAgainAndKeepsTheChecks(t *testing.T) {
	t.Parallel()

	f := newQueueFixture(t)
	f.records.fail = func(g runstate.MergeQueueGeneration) (bool, error) {
		if g.Review != nil && g.Review.FinishedAt != nil {
			return false, errors.New("the worker died")
		}
		return false, nil
	}
	if _, err := f.work(); err == nil {
		t.Fatal("Work() succeeded past a lost record")
	}
	f.records.fail = nil
	// The restart comes once everything the earlier start began has ended, so
	// it is asked once and finds nothing to wait on. Whether a process an
	// earlier start left running is waited out is the business of the tests
	// of the stage's hold, not of this one.
	f.awaitEnded()
	verification, err := f.work()
	if err != nil || !verification.Verified || verification.Waiting != "" {
		t.Fatalf("Work() after the restart = %#v, %v", verification, err)
	}
	if interrupted := verification.Generation.Interruptions; len(interrupted) != 1 || interrupted[0].Stage != runstate.MergeQueueStageReview {
		t.Fatalf("interruptions = %#v, want the review", interrupted)
	}
	if f.checks.calls() != 1 || f.reviewer.calls() != 2 {
		t.Fatalf("checks ran %d times and the review %d, want 1 and 2", f.checks.calls(), f.reviewer.calls())
	}
}

func TestAnUncertainSaveIsSettledFromTheRecordBeforeAnythingRunsAgain(t *testing.T) {
	t.Parallel()

	// The checks' result landed and the save said it might not have: the next
	// worker reads the record, finds the checks finished, and does not run them.
	landed := newQueueFixture(t)
	landed.records.fail = func(g runstate.MergeQueueGeneration) (bool, error) {
		if g.CheckRun != nil && g.CheckRun.FinishedAt != nil {
			return true, runstate.ErrMergeQueueGenerationSaveUncertain
		}
		return false, nil
	}
	if _, err := landed.work(); !errors.Is(err, runstate.ErrMergeQueueGenerationSaveUncertain) {
		t.Fatalf("Work() error = %v, want the uncertain save reported", err)
	}
	landed.records.fail = nil
	verification, err := landed.work()
	if err != nil || !verification.Verified || landed.checks.calls() != 1 || len(verification.Generation.Interruptions) != 0 {
		t.Fatalf("Work() = %#v, %v with %d check runs; want the landed checks kept", verification, err, landed.checks.calls())
	}

	// The candidate's generation is the uncertain save: where it landed the
	// candidate is taken up as it is, and where it did not one is built anew.
	for _, wrote := range []bool{true, false} {
		f := newQueueFixture(t)
		f.records.fail = func(g runstate.MergeQueueGeneration) (bool, error) {
			if g.CheckRun == nil {
				return wrote, runstate.ErrMergeQueueGenerationSaveUncertain
			}
			return false, nil
		}
		if _, err := f.work(); !errors.Is(err, runstate.ErrMergeQueueGenerationSaveUncertain) {
			t.Fatalf("Work() error = %v, want the uncertain save reported", err)
		}
		recorded := f.generations()
		f.records.fail = nil
		verification, err := f.work()
		if err != nil || !verification.Verified || verification.Generation.Number != 1 {
			t.Fatalf("Work() after an uncertain generation save (landed %t) = %#v, %v", wrote, verification, err)
		}
		if wrote && verification.Generation.Candidate != recorded[0].Candidate {
			t.Fatal("a generation that landed was built again")
		}
		if f.checks.calls() != 1 {
			t.Fatalf("checks ran %d times, want once", f.checks.calls())
		}
	}
}

func TestALostCandidateCheckoutIsRestoredNotRebuilt(t *testing.T) {
	t.Parallel()

	f := newQueueFixture(t)
	f.records.fail = func(g runstate.MergeQueueGeneration) (bool, error) {
		if g.Review != nil {
			return false, errors.New("the worker died")
		}
		return false, nil
	}
	if _, err := f.work(); err == nil {
		t.Fatal("Work() succeeded past a lost record")
	}
	generation := f.generations()[0]
	if err := os.RemoveAll(generation.Checkout); err != nil {
		t.Fatal(err)
	}
	runPipelineGit(t, f.repository, "worktree", "prune")
	f.records.fail = nil
	verification, err := f.restart()
	if err != nil || !verification.Verified || verification.Generation.Candidate != generation.Candidate || verification.Generation.Number != 1 {
		t.Fatalf("Work() = %#v, %v; want the recorded candidate verified", verification, err)
	}
	if f.checks.calls() != 1 {
		t.Fatalf("checks ran %d times; the finished checks belong to the restored candidate", f.checks.calls())
	}
}

func TestOneWorkerVerifiesAQueueAtATimeInAdmissionOrder(t *testing.T) {
	t.Parallel()

	f := newQueueFixture(t)
	held, ok, err := f.queue.LeaseWorker(context.Background(), queueKey)
	if err != nil || !ok {
		t.Fatalf("LeaseWorker() = %t, %v", ok, err)
	}
	if _, err := f.work(); !errors.Is(err, ErrMergeQueueWorkerBusy) {
		t.Fatalf("Work() error = %v, want the queue reported as worked by another", err)
	}
	if f.checks.calls() != 0 || len(f.generations()) != 0 {
		t.Fatal("a worker without the lease built or checked something")
	}
	_ = held.Release()

	runID, err := runstate.NewRunID()
	if err != nil {
		t.Fatal(err)
	}
	later, _, err := f.queue.Admit(context.Background(), runstate.MergeQueueAdmission{
		Key: queueKey, WorkItemID: "yoyodyne-task", WorkItemTitle: "Later work on the same item", RunID: runID,
		ApprovedHead: f.head, IntegrationPolicy: "automatic", Mode: runstate.MergeQueueHarness,
		ModeEvidence: harnessModeEvidence(),
	})
	if err != nil {
		t.Fatal(err)
	}
	verification, err := f.work()
	if err != nil || verification.Entry.EntryID != f.entry.EntryID {
		t.Fatalf("Work() = %#v, %v; want the first admitted entry", verification, err)
	}
	f.worker.Waiting = func(entry runstate.MergeQueueEntry) bool { return entry.EntryID != f.entry.EntryID }
	f.runs.(*admittedRun).state.RunID = runID
	verification, err = f.work()
	if err != nil || verification.Entry.EntryID != later.EntryID {
		t.Fatalf("Work() = %#v, %v; want the next entry once the first no longer waits", verification, err)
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

func TestEveryCheckIsWrittenDownBeforeItRunsAndHoldsItsStage(t *testing.T) {
	t.Parallel()

	f := newQueueFixture(t)
	// Descriptor 4 is the stage's hold, which every check inherits.
	f.worker.Pipeline.Config.Checks = append(append([]string(nil), queueChecks...), "test -e /dev/fd/4")
	verification, err := f.work()
	if err != nil || !verification.Verified {
		t.Fatalf("Work() = %#v, %v", verification, err)
	}
	launches := verification.Generation.Launches
	if len(launches) != 3 {
		t.Fatalf("launches = %#v, want one for each check", launches)
	}
	for index, launch := range launches {
		if launch.Stage != runstate.MergeQueueStageChecks || launch.Command != f.worker.Pipeline.Config.Checks[index] || launch.PID <= 0 || launch.Host == "" {
			t.Fatalf("launch %d = %#v, want the check's process written down", index, launch)
		}
	}
}

func TestARestartWaitsOutAStageAnEarlierWorkerLeftRunning(t *testing.T) {
	t.Parallel()

	f := newQueueFixture(t)
	f.records.fail = func(g runstate.MergeQueueGeneration) (bool, error) {
		if g.CheckRun != nil && g.CheckRun.FinishedAt != nil {
			return false, errors.New("the worker died")
		}
		return false, nil
	}
	if _, err := f.work(); err == nil {
		t.Fatal("Work() succeeded past a lost record")
	}
	f.records.fail = nil
	generation := f.generations()[0]
	writeQueueFile(t, generation.Checkout, "still-building.out", "half\n")

	// A process the dead worker started still holds the checks' hold.
	orphan, err := os.OpenFile(f.queue.StageHoldPath(queueKey, generation, runstate.MergeQueueStageChecks), os.O_RDONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	lockOrphan(t, orphan)
	verification, err := f.work()
	if err != nil || verification.Waiting == "" || verification.Verified || !strings.Contains(verification.Waiting, "still running") {
		t.Fatalf("Work() = %#v, %v; want it to wait for the running checks", verification, err)
	}
	if f.checks.calls() != 1 || readQueueFile(t, generation.Checkout, "still-building.out") != "half\n" {
		t.Fatal("a second run of the checks started, or their checkout was touched, while the first was still running")
	}
	if recorded := f.generations()[0]; len(recorded.Interruptions) != 0 || recorded.CheckRun == nil || recorded.CheckRun.FinishedAt != nil {
		t.Fatalf("generation = %#v, want the running checks left exactly as recorded", recorded)
	}

	// Once it has ended, the checks are set aside, and since each had passed
	// and was written down as it passed, none runs again.
	orphan.Close()
	verification, err = f.restart()
	if err != nil || !verification.Verified || len(verification.Generation.Interruptions) != 1 || f.checks.calls() != 1 {
		t.Fatalf("Work() = %#v, %v with %d check runs; want the passed checks kept once the first ended", verification, err, f.checks.calls())
	}
}

// lockOrphan takes the stage's hold for the test's stand-in orphan. The checks
// that held it have exited by the time Work returns, and the worker has closed
// its own copies, but a process another test forked at that moment carries a
// copy of the hold until it starts its own program: the same moment the worker
// itself waits out before it believes a hold (runstate.MergeQueueHoldForkGrace).
// So the lock is asked for again for that long and no longer; a hold something
// keeps past it fails the test.
func lockOrphan(t *testing.T, orphan *os.File) {
	t.Helper()
	deadline := time.Now().Add(runstate.MergeQueueHoldForkGrace)
	for {
		err := syscall.Flock(int(orphan.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) || time.Now().After(deadline) {
			t.Fatalf("take the checks' hold for the stand-in orphan: %v", err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestTheOperatorsPauseHoldsTheQueuesChecksAndReview(t *testing.T) {
	t.Parallel()

	f := newQueueFixture(t)
	holds := f.worker.Pipeline.Holds.(*runstate.OperatorHoldStore)
	if _, err := holds.Hold(time.Now()); err != nil {
		t.Fatal(err)
	}
	verification, err := f.work()
	if err != nil || !strings.Contains(verification.Waiting, "paused harness activity") || f.checks.calls() != 0 {
		t.Fatalf("Work() = %#v, %v with %d check runs; want nothing started while paused", verification, err, f.checks.calls())
	}
	if _, _, err := holds.Release(); err != nil {
		t.Fatal(err)
	}

	// Paused while the checks run: the checks finish, and the review waits.
	f.checks.before = func(call int) {
		if call == 1 {
			if _, err := holds.Hold(time.Now()); err != nil {
				t.Error(err)
			}
		}
	}
	verification, err = f.work()
	if err != nil || !strings.Contains(verification.Waiting, "review") || f.reviewer.calls() != 0 {
		t.Fatalf("Work() = %#v, %v with %d reviews; want the review held", verification, err, f.reviewer.calls())
	}
	if _, _, err := holds.Release(); err != nil {
		t.Fatal(err)
	}
	verification, err = f.work()
	if err != nil || !verification.Verified || f.checks.calls() != 1 || f.reviewer.calls() != 1 {
		t.Fatalf("Work() = %#v, %v; want the review asked once the pause lifted, and the checks kept", verification, err)
	}
}

func TestAReviewTheProviderRefusedIsAWaitThatEarnsNothing(t *testing.T) {
	t.Parallel()

	f := newQueueFixture(t)
	limits := &countingUsageLimits{}
	f.worker.UsageLimits = limits
	f.reviewer.instead = func(call int) (review.Result, error, bool) {
		if call != 1 {
			return review.Result{}, nil, false
		}
		return review.Result{UsageLimit: &backend.UsageLimit{Kind: "five_hour"}}, errors.New("usage limit reached"), true
	}
	verification, err := f.work()
	if err != nil || verification.Verified || !strings.Contains(verification.Waiting, "usage limit") || limits.count != 1 {
		t.Fatalf("Work() = %#v, %v; want a wait with the refusal recorded", verification, err)
	}
	if err := verification.Generation.Gate(f.configured()); err == nil {
		t.Fatal("a refused review passed the gate")
	}
	verification, err = f.restart()
	if err != nil || !verification.Verified || f.reviewer.calls() != 2 || f.checks.calls() != 1 {
		t.Fatalf("Work() = %#v, %v; want the review asked again and approved", verification, err)
	}
	if set := verification.Generation.Interruptions; len(set) != 1 || set[0].Stage != runstate.MergeQueueStageReview || !strings.Contains(set[0].Problem, "usage limit") {
		t.Fatalf("interruptions = %#v, want the refused review set aside", set)
	}
}

func TestAKnownUsageLimitHoldsTheReviewBeforeTheProviderIsAsked(t *testing.T) {
	t.Parallel()

	f := newQueueFixture(t)
	f.worker.Pipeline.EndpointLimits = knownLimit{says: "the five-hour limit"}
	verification, err := f.work()
	if err != nil || !strings.Contains(verification.Waiting, "out of capacity") || f.reviewer.calls() != 0 || f.checks.calls() != 1 {
		t.Fatalf("Work() = %#v, %v; want the checks run and the review held", verification, err)
	}
}

type countingUsageLimits struct{ count int }

func (c *countingUsageLimits) Record(runstate.UsageLimitExhaustion) error {
	c.count++
	return nil
}

type knownLimit struct{ says string }

func (k knownLimit) KnownLimited(string, string, time.Time) (KnownLimit, bool, error) {
	return KnownLimit{Says: k.says}, true, nil
}

// TestARelaunchedQueueCheckIsHeldToItsConfiguredLimit is a candidate's check
// that runs out of time, set aside, and launched again on the queue's next
// pass: the second launch is given the same execution.check_timeout as the
// first, stopped when it reaches it, and recorded as stopped at its limit in
// the same words. The check here would run for a minute and its limit is one
// second, so a launch that escaped its limit would hold the test for the whole
// minute instead.
func TestARelaunchedQueueCheckIsHeldToItsConfiguredLimit(t *testing.T) {
	t.Parallel()

	const limit = time.Second
	const slow = "sleep 60"
	f := newQueueFixture(t)
	f.worker.Pipeline.Config.Checks = []string{queueChecks[0], slow}
	runner, ok := f.checks.runner.(checks.Runner)
	if !ok {
		t.Fatalf("the fixture's check runner is %T, want checks.Runner", f.checks.runner)
	}
	runner.Timeout = limit
	f.checks.runner = runner
	var mu sync.Mutex
	var launches []checks.Result
	f.checks.finished = func(_ int, result checks.Result) {
		if result.Command == slow {
			mu.Lock()
			launches = append(launches, result)
			mu.Unlock()
		}
	}
	says := "and was stopped at its own 1s execution.check_timeout limit, and judged nothing"

	for attempt := 1; attempt <= 2; attempt++ {
		verification, err := f.restart()
		if err != nil || verification.Verified {
			t.Fatalf("attempt %d: Work() = %#v, %v; want a check stopped at its limit, which earns nothing", attempt, verification, err)
		}
		// The slow check's own process is what is timed, from its launch to its
		// end, rather than the whole attempt: the worktree and worker around it
		// can take tens of seconds on a loaded machine without saying anything
		// about the check's limit.
		mu.Lock()
		launched := slices.Clone(launches)
		mu.Unlock()
		if len(launched) != attempt {
			t.Fatalf("attempt %d: %q launched %d time(s), want %d", attempt, slow, len(launched), attempt)
		}
		process := launched[attempt-1].Process
		if took := process.FinishedAt.Sub(process.StartedAt); process.StartedAt.IsZero() || took > 30*time.Second {
			t.Fatalf("attempt %d: %q ran %s; a check held to its %s limit ends long before that", attempt, slow, took, limit)
		}
		recorded := f.generations()[0]
		if recorded.CheckRun == nil || !strings.Contains(recorded.CheckRun.Problem, slow) || !strings.Contains(recorded.CheckRun.Problem, says) {
			t.Fatalf("attempt %d: checks = %#v, want %q recorded as stopped at its limit: %q", attempt, recorded.CheckRun, slow, says)
		}
	}

	// The second pass set the first attempt aside and launched only the check
	// that had not passed, under the same limit.
	if ran := f.checks.ran(); len(ran) != 2 || !slices.Equal(ran[1], []string{slow}) {
		t.Fatalf("checks asked for %v, want the whole list and then only %q", ran, slow)
	}
	if interrupted := f.generations()[0].Interruptions; len(interrupted) != 1 || !strings.Contains(interrupted[0].Problem, says) {
		t.Fatalf("interruptions = %#v, want the first launch set aside as stopped at its limit", interrupted)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(launches) != 2 {
		t.Fatalf("%q launched %d times, want 2", slow, len(launches))
	}
	for i, result := range launches {
		if result.Process.Status != execution.ProcessTimedOut || result.Timeout != limit || result.Limit != limit || result.LimitOf != checks.LimitOfCheck {
			t.Errorf("launch %d = status %s, timeout %s, limit %s of %q; want stopped at its own %s limit", i+1, result.Process.Status, result.Timeout, result.Limit, result.LimitOf, limit)
		}
		if elapsed := result.Elapsed(); elapsed < limit || elapsed > 20*time.Second {
			t.Errorf("launch %d ran for %s, want it stopped at its %s limit", i+1, elapsed, limit)
		}
	}
}

// The first candidate's review after a conflict is the conflict's. The review
// of a candidate rebuilt because the target moved is owed to that too, so it is
// not told apart; a rebuild before any review began leaves the first review the
// conflict's.
func TestOnlyTheFirstCandidateReviewAfterAConflictIsChargedToIt(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name   string
		during func(f *queueFixture, move func())
		want   []runstate.SpendConflict
	}{
		{"the target moves during the review", func(f *queueFixture, move func()) {
			f.reviewer.before = func(call int) {
				if call == 1 {
					move()
				}
			}
		}, []runstate.SpendConflict{runstate.SpendConflictHandback, runstate.SpendConflictUnclear}},
		{"the target moves during the checks", func(f *queueFixture, move func()) {
			f.checks.before = func(call int) {
				if call == 1 {
					move()
				}
			}
		}, []runstate.SpendConflict{runstate.SpendConflictHandback}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			f := newQueueFixture(t)
			run := f.runs.(*admittedRun)
			run.state.AccountAlias = "default"
			run.state.ConflictSpending = &runstate.ConflictSpending{Handback: "mqe-earlier"}
			log := &recordingSpendLog{}
			reviewer := f.reviewer.reviewer.(review.Reviewer)
			reviewer.Spend = log
			f.reviewer.reviewer = reviewer
			test.during(f, func() { moveTarget(t, f.repository, "landed-meanwhile.txt") })
			if verification, err := f.work(); err != nil || !verification.Verified || verification.Drift != 1 {
				t.Fatalf("Work() = %#v, %v; want one rebuild and a verified candidate", verification, err)
			}
			var said []runstate.SpendConflict
			for _, line := range log.lines {
				said = append(said, line.Conflict)
				if line.ConflictHandback != "mqe-earlier" {
					t.Errorf("a review names %q, want the hand-back", line.ConflictHandback)
				}
			}
			if !slices.Equal(said, test.want) {
				t.Fatalf("reviews say %v, want %v", said, test.want)
			}
		})
	}
}

func TestACandidatesReviewerIsGivenTheRunsSummariesOrToldThereAreNone(t *testing.T) {
	t.Parallel()

	const none = "has no developer summary on its record"
	for _, test := range []struct {
		name   string
		record func(*runstate.State)
		want   []string
		absent []string
	}{
		{"both recorded", func(state *runstate.State) {
			state.SaveDeveloperSummary(runstate.RecordDeveloperSummary("First attempt: looked in the scheduler.", "c0", 0))
			state.SaveDeveloperSummary(runstate.RecordDeveloperSummary("The cause lies in the slot count, not here.", "c1", 1))
			state.ReviewApproves, state.ReviewSummary = runstate.ApprovesEvidence, "The diagnosis is sound."
		}, []string{"First attempt: looked in the scheduler.", "The cause lies in the slot count, not here.", "at attempt 1",
			"approved the change as evidence", "The diagnosis is sound."}, []string{none}},
		{"a summary the harness cut", func(state *runstate.State) {
			state.SaveDeveloperSummary(runstate.RecordDeveloperSummary(strings.Repeat("x", runstate.MaxDeveloperSummaryBytes+1), "c0", 0))
		}, []string{"The harness cut this summary when it recorded it"}, nil},
		{"neither recorded", func(*runstate.State) {},
			[]string{none, "No developer final summary is available", "no summary of that review is on the run's record"}, nil},
		{"only a review that did not approve", func(state *runstate.State) {
			state.ReviewDecision, state.ReviewSummary = runstate.ReviewRepair, "Send it back."
		}, []string{"has no approving review on its record"}, []string{"Send it back."}},
		{"a document, which has no developer", func(state *runstate.State) {
			state.Document = &runstate.DocumentPublication{}
		}, []string{"The owning role wrote this document"}, []string{none}},
		{"a file the harness brought in", func(state *runstate.State) {
			state.OutsideFile = &runstate.OutsideFileLanding{}
		}, []string{"The harness fetched this file"}, []string{none}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			f := newQueueFixture(t)
			test.record(&f.runs.(*admittedRun).state)
			if _, err := f.work(); err != nil {
				t.Fatal(err)
			}
			provider := f.reviewer.reviewer.(review.Reviewer).Backend.(*orchestratortest.Backend)
			if len(provider.Requests) != 1 {
				t.Fatalf("the provider was asked %d times, want only the candidate's review", len(provider.Requests))
			}
			prompt := provider.Requests[0].Prompt
			for _, want := range test.want {
				if !strings.Contains(prompt, want) {
					t.Errorf("the candidate's reviewer was not told %q", want)
				}
			}
			for _, absent := range test.absent {
				if strings.Contains(prompt, absent) {
					t.Errorf("the candidate's reviewer was told %q", absent)
				}
			}
		})
	}
}
