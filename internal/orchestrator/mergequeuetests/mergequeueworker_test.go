package mergequeuetests

// The merge queue worker's verification of a candidate. The project here is
// not a Go project: its checks are shell commands over its own files, which is
// all the harness ever assumes a project declares.

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/testharness"
	"github.com/mason-bryant/yoyodyne/internal/review"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func TestTheQueueWorkerVerifiesTheExactCandidateWithoutThePromotionLease(t *testing.T) {
	t.Parallel()

	f := testharness.NewQueueFixture(t)
	target := testharness.GitLine(t, f.Repository, "rev-parse", "main")
	// Whoever is promoting into the branch holds its promotion lease the whole
	// time; the queue's checks and review must not need it.
	promotion, err := f.Runs.LeasePromotion(context.Background(), "main")
	if err != nil {
		t.Fatal(err)
	}
	defer promotion.Release()

	verification, err := f.Work()
	if err != nil {
		t.Fatalf("Work() error = %v", err)
	}
	if !verification.Verified || verification.Drift != 0 || verification.Entry.EntryID != f.Entry.EntryID {
		t.Fatalf("Work() = %#v, want the entry verified", verification)
	}
	generation := verification.Generation
	if generation.Number != 1 || generation.TargetBase != target || len(generation.Heads) != 1 || generation.Heads[0] != f.Head ||
		generation.AuthorSession != "developer-session" || !generation.Checks.Same(f.Configured()) {
		t.Fatalf("generation = %#v, want the target, the approved head, the author and the configured checks", generation)
	}
	if parents := testharness.GitLine(t, f.Repository, "rev-list", "--parents", "-n", "1", generation.Candidate); parents != generation.Candidate+" "+target+" "+f.Head {
		t.Fatalf("candidate parents = %q, want the target then the approved head", parents)
	}
	if content := testharness.GitLine(t, f.Repository, "rev-parse", generation.Candidate+"^{tree}"); content != generation.Content {
		t.Fatalf("content = %s, recorded %s", content, generation.Content)
	}
	if len(generation.CheckRun.Results) != len(testharness.QueueChecks) {
		t.Fatalf("check results = %#v", generation.CheckRun.Results)
	}
	if generation.Review.SessionID != "reviewer-session" || generation.Review.Decision != string(review.DecisionApprove) {
		t.Fatalf("review = %#v, want the candidate's own approval", generation.Review)
	}
	// The run's own approval admitted the change and did not stand in for the
	// candidate's review, which was asked for the item the change was made for.
	if f.Reviewer.Calls() != 1 {
		t.Fatalf("reviewer asked %d times, want once for the candidate", f.Reviewer.Calls())
	}
	request := f.Reviewer.Last()
	if request.WorkItemID != "yoyodyne-task" || !strings.Contains(request.Changes.Patch, "+implemented") ||
		strings.Contains(request.Changes.Patch, "landed-before") || request.Spend.RunID != f.Entry.RunID || request.Spend.WorkItemID != "yoyodyne-task" ||
		!strings.Contains(request.Context, generation.Candidate) {
		t.Fatalf("review request = %#v, want the candidate over its base, charged to the entry's run and item", request)
	}
	if f.Checks.Directory() != generation.Checkout || testharness.ReadQueueFile(t, generation.Checkout, "feature.txt") != "implemented\n" {
		t.Fatalf("checks ran in %s, want the candidate's checkout %s", f.Checks.Directory(), generation.Checkout)
	}
	if f.Events.Count() == 0 {
		t.Fatal("the checks and the review recorded no events")
	}
	// Nothing moved: not the target, and not the change's own branch.
	if testharness.GitLine(t, f.Repository, "rev-parse", "main") != target || testharness.GitLine(t, f.Repository, "rev-parse", "change") != f.Head {
		t.Fatal("verifying the candidate moved a branch")
	}
	verified, err := f.Queue.VerifiedGeneration(testharness.QueueKey, f.Entry.EntryID, f.Configured())
	if err != nil || verified.Binding() != generation.Binding() {
		t.Fatalf("VerifiedGeneration() = %v, want the generation a promotion can read", err)
	}

	// Asking again finds the evidence and runs nothing again.
	again, err := f.Work()
	if err != nil || !again.Verified || again.Generation.Binding() != generation.Binding() {
		t.Fatalf("second Work() = %#v, %v", again, err)
	}
	if f.Checks.Calls() != 1 || f.Reviewer.Calls() != 1 {
		t.Fatalf("checks ran %d times and the review %d, want each once", f.Checks.Calls(), f.Reviewer.Calls())
	}
}

// The candidate's own review is rendered under the project's review_limits, so a
// change its run was reviewed whole under is not measured against other limits
// in the queue.
func TestTheQueuesReviewIsRenderedUnderTheProjectsReviewLimits(t *testing.T) {
	t.Parallel()

	f := testharness.NewQueueFixture(t)
	f.Worker.Pipeline.Config.ReviewLimits = gitworktree.ReviewLimits{DiffKiB: 128, FileKiB: 96, Files: 300}
	recorded := &limitsRecorder{MergeQueueCandidates: f.Worker.Candidates}
	f.Worker.Candidates = recorded
	if _, err := f.Work(); err != nil {
		t.Fatalf("Work() error = %v", err)
	}
	want := gitworktree.DiffLimits{MaxTotalBytes: 128 << 10, MaxFileBytes: 96 << 10, MaxFiles: 300}
	if recorded.limits != want {
		t.Fatalf("the candidate was rendered under %+v, want the project's %+v", recorded.limits, want)
	}
}

// limitsRecorder keeps the limits a candidate's change was rendered under.
type limitsRecorder struct {
	orchestrator.MergeQueueCandidates
	limits gitworktree.DiffLimits
}

func (r *limitsRecorder) CandidateChanges(ctx context.Context, base, candidate string, limits gitworktree.DiffLimits) (gitworktree.BranchChange, error) {
	r.limits = limits
	return r.MergeQueueCandidates.CandidateChanges(ctx, base, candidate, limits)
}

func TestTheTargetMovingDuringTheChecksRebuildsAndVerifiesAfresh(t *testing.T) {
	t.Parallel()

	f := testharness.NewQueueFixture(t)
	f.Checks.Before = func(call int) {
		if call == 1 {
			testharness.MoveTarget(t, f.Repository, "landed-during-checks.txt")
		}
	}
	verification, err := f.Work()
	if err != nil || !verification.Verified || verification.Drift != 1 {
		t.Fatalf("Work() = %#v, %v; want one rebuild and a verified candidate", verification, err)
	}
	generations := f.Generations()
	if len(generations) != 2 {
		t.Fatalf("generations = %d, want the drifted one and its replacement", len(generations))
	}
	first, second := generations[0], generations[1]
	moved := testharness.GitLine(t, f.Repository, "rev-parse", "main")
	if first.Invalidated == nil || first.Invalidated.Reason != runstate.MergeQueueTargetMoved || first.Invalidated.ObservedTarget != moved {
		t.Fatalf("first generation invalidation = %#v, want the move recorded", first.Invalidated)
	}
	if second.TargetBase != moved || testharness.ReadQueueFile(t, second.Checkout, "landed-during-checks.txt") == "" {
		t.Fatalf("second generation base = %s, want it built on the moved target %s", second.TargetBase, moved)
	}
	// The first generation's checks stay where they were earned and authorize
	// nothing; the review was only ever asked about the second.
	if first.CheckRun == nil || first.CheckRun.Binding != first.Binding() || first.Review != nil {
		t.Fatalf("first generation evidence = %#v, %#v", first.CheckRun, first.Review)
	}
	if f.Checks.Calls() != 2 || f.Reviewer.Calls() != 1 {
		t.Fatalf("checks ran %d times and the review %d, want 2 and 1", f.Checks.Calls(), f.Reviewer.Calls())
	}
	// Drift is charged to nobody: the change's run is untouched.
	if state, err := f.Runs.Load(f.Entry.RunID); err != nil || state.RepairAttempts != 0 {
		t.Fatalf("run record = %#v, %v; drift must charge no repair", state, err)
	}
}

func TestTheTargetMovingDuringTheReviewRebuildsAndVerifiesAfresh(t *testing.T) {
	t.Parallel()

	f := testharness.NewQueueFixture(t)
	f.Reviewer.Before = func(call int) {
		if call == 1 {
			testharness.MoveTarget(t, f.Repository, "landed-during-review.txt")
		}
	}
	verification, err := f.Work()
	if err != nil || !verification.Verified || verification.Drift != 1 {
		t.Fatalf("Work() = %#v, %v; want one rebuild and a verified candidate", verification, err)
	}
	generations := f.Generations()
	if len(generations) != 2 || generations[0].Review == nil || generations[0].Invalidated == nil {
		t.Fatalf("generations = %#v, want the reviewed-then-drifted one and its replacement", generations)
	}
	if err := generations[0].Gate(f.Configured()); err == nil {
		t.Fatal("the drifted generation still passes its gate")
	}
	if generations[1].Review.Binding != generations[1].Binding() || generations[1].Review.Binding == generations[0].Review.Binding {
		t.Fatal("the second generation's review is not its own")
	}
	if f.Checks.Calls() != 2 || f.Reviewer.Calls() != 2 {
		t.Fatalf("checks ran %d times and the review %d, want each twice", f.Checks.Calls(), f.Reviewer.Calls())
	}
}

func TestChangedChecksInvalidateAVerifiedGeneration(t *testing.T) {
	t.Parallel()

	f := testharness.NewQueueFixture(t)
	if verification, err := f.Work(); err != nil || !verification.Verified {
		t.Fatalf("Work() = %#v, %v", verification, err)
	}
	f.Worker.Pipeline.Config.Checks = append(append([]string(nil), testharness.QueueChecks...), "test -f other.txt")
	verification, err := f.Work()
	if err != nil || !verification.Verified || verification.Generation.Number != 2 {
		t.Fatalf("Work() = %#v, %v; want a second generation verified under the new checks", verification, err)
	}
	if first := f.Generations()[0]; first.Invalidated == nil || first.Invalidated.Reason != runstate.MergeQueueChecksChanged {
		t.Fatalf("first generation invalidation = %#v", first.Invalidated)
	}
	if len(verification.Generation.CheckRun.Results) != 3 || f.Reviewer.Calls() != 2 {
		t.Fatalf("second generation checks = %#v, reviews = %d", verification.Generation.CheckRun.Results, f.Reviewer.Calls())
	}
}

func TestAFailingCheckOrARepairVerdictIsAVerificationThatDidNotPass(t *testing.T) {
	t.Parallel()

	failing := testharness.NewQueueFixture(t)
	failing.Worker.Pipeline.Config.Checks = []string{"test -f feature.txt", "test -f missing.txt"}
	verification, err := failing.Work()
	if err != nil || verification.Verified || !strings.Contains(verification.Refusal, "did not pass") {
		t.Fatalf("Work() = %#v, %v; want a refusal for the failing check", verification, err)
	}
	if failing.Reviewer.Calls() != 0 {
		t.Fatal("a candidate that failed its checks was sent for review")
	}

	repaired := testharness.NewQueueFixture(t, testharness.RepairVerdict)
	verification, err = repaired.Work()
	if err != nil || verification.Verified || !strings.Contains(verification.Refusal, `"repair"`) {
		t.Fatalf("Work() = %#v, %v; want a refusal for the repair verdict", verification, err)
	}
}

func TestARestartDuringTheChecksKeepsWhatPassedOnTheSameCandidate(t *testing.T) {
	t.Parallel()

	f := testharness.NewQueueFixture(t)
	// The worker dies with the checks finished and the stage's result not
	// written: what is on the record is checks that began, and each check that
	// passed, written as it passed.
	f.Records.Fail = func(g runstate.MergeQueueGeneration) (bool, error) {
		if g.CheckRun != nil && g.CheckRun.FinishedAt != nil {
			return false, errors.New("the worker died")
		}
		return false, nil
	}
	if _, err := f.Work(); err == nil {
		t.Fatal("Work() succeeded past a lost record")
	}
	before := f.Generations()[0]
	f.Records.Fail = nil
	verification, err := f.Restart()
	if err != nil || !verification.Verified {
		t.Fatalf("Work() after the restart = %#v, %v", verification, err)
	}
	after := verification.Generation
	if after.Number != 1 || after.Candidate != before.Candidate || len(after.Interruptions) != 1 || after.Interruptions[0].Stage != runstate.MergeQueueStageChecks {
		t.Fatalf("generation = %#v, want the same candidate with the interrupted checks recorded", after)
	}
	if passed := after.Interruptions[0].Passed; len(passed) != len(testharness.QueueChecks) {
		t.Fatalf("interruption kept %#v, want every check that passed before the restart", passed)
	}
	if !slices.Equal(after.CheckRun.Kept, testharness.QueueChecks) || len(after.CheckRun.Results) != len(testharness.QueueChecks) || after.CheckRun.RunWhole != "" {
		t.Fatalf("checks = %#v, want every result kept from before the restart", after.CheckRun)
	}
	// Every check had passed, so none runs again.
	if f.Checks.Calls() != 1 || f.Reviewer.Calls() != 1 {
		t.Fatalf("checks ran %d times and the review %d, want 1 and 1", f.Checks.Calls(), f.Reviewer.Calls())
	}
}

func TestARestartDuringTheReviewAsksAgainAndKeepsTheChecks(t *testing.T) {
	t.Parallel()

	f := testharness.NewQueueFixture(t)
	f.Records.Fail = func(g runstate.MergeQueueGeneration) (bool, error) {
		if g.Review != nil && g.Review.FinishedAt != nil {
			return false, errors.New("the worker died")
		}
		return false, nil
	}
	if _, err := f.Work(); err == nil {
		t.Fatal("Work() succeeded past a lost record")
	}
	f.Records.Fail = nil
	// The restart comes once everything the earlier start began has ended, so
	// it is asked once and finds nothing to wait on. Whether a process an
	// earlier start left running is waited out is the business of the tests
	// of the stage's hold, not of this one.
	f.AwaitEnded()
	verification, err := f.Work()
	if err != nil || !verification.Verified || verification.Waiting != "" {
		t.Fatalf("Work() after the restart = %#v, %v", verification, err)
	}
	if interrupted := verification.Generation.Interruptions; len(interrupted) != 1 || interrupted[0].Stage != runstate.MergeQueueStageReview {
		t.Fatalf("interruptions = %#v, want the review", interrupted)
	}
	if f.Checks.Calls() != 1 || f.Reviewer.Calls() != 2 {
		t.Fatalf("checks ran %d times and the review %d, want 1 and 2", f.Checks.Calls(), f.Reviewer.Calls())
	}
}

func TestAnUncertainSaveIsSettledFromTheRecordBeforeAnythingRunsAgain(t *testing.T) {
	t.Parallel()

	// The checks' result landed and the save said it might not have: the next
	// worker reads the record, finds the checks finished, and does not run them.
	landed := testharness.NewQueueFixture(t)
	landed.Records.Fail = func(g runstate.MergeQueueGeneration) (bool, error) {
		if g.CheckRun != nil && g.CheckRun.FinishedAt != nil {
			return true, runstate.ErrMergeQueueGenerationSaveUncertain
		}
		return false, nil
	}
	if _, err := landed.Work(); !errors.Is(err, runstate.ErrMergeQueueGenerationSaveUncertain) {
		t.Fatalf("Work() error = %v, want the uncertain save reported", err)
	}
	landed.Records.Fail = nil
	verification, err := landed.Work()
	if err != nil || !verification.Verified || landed.Checks.Calls() != 1 || len(verification.Generation.Interruptions) != 0 {
		t.Fatalf("Work() = %#v, %v with %d check runs; want the landed checks kept", verification, err, landed.Checks.Calls())
	}

	// The candidate's generation is the uncertain save: where it landed the
	// candidate is taken up as it is, and where it did not one is built anew.
	for _, wrote := range []bool{true, false} {
		f := testharness.NewQueueFixture(t)
		f.Records.Fail = func(g runstate.MergeQueueGeneration) (bool, error) {
			if g.CheckRun == nil {
				return wrote, runstate.ErrMergeQueueGenerationSaveUncertain
			}
			return false, nil
		}
		if _, err := f.Work(); !errors.Is(err, runstate.ErrMergeQueueGenerationSaveUncertain) {
			t.Fatalf("Work() error = %v, want the uncertain save reported", err)
		}
		recorded := f.Generations()
		f.Records.Fail = nil
		verification, err := f.Work()
		if err != nil || !verification.Verified || verification.Generation.Number != 1 {
			t.Fatalf("Work() after an uncertain generation save (landed %t) = %#v, %v", wrote, verification, err)
		}
		if wrote && verification.Generation.Candidate != recorded[0].Candidate {
			t.Fatal("a generation that landed was built again")
		}
		if f.Checks.Calls() != 1 {
			t.Fatalf("checks ran %d times, want once", f.Checks.Calls())
		}
	}
}

func TestALostCandidateCheckoutIsRestoredNotRebuilt(t *testing.T) {
	t.Parallel()

	f := testharness.NewQueueFixture(t)
	f.Records.Fail = func(g runstate.MergeQueueGeneration) (bool, error) {
		if g.Review != nil {
			return false, errors.New("the worker died")
		}
		return false, nil
	}
	if _, err := f.Work(); err == nil {
		t.Fatal("Work() succeeded past a lost record")
	}
	generation := f.Generations()[0]
	if err := os.RemoveAll(generation.Checkout); err != nil {
		t.Fatal(err)
	}
	testharness.RunPipelineGit(t, f.Repository, "worktree", "prune")
	f.Records.Fail = nil
	verification, err := f.Restart()
	if err != nil || !verification.Verified || verification.Generation.Candidate != generation.Candidate || verification.Generation.Number != 1 {
		t.Fatalf("Work() = %#v, %v; want the recorded candidate verified", verification, err)
	}
	if f.Checks.Calls() != 1 {
		t.Fatalf("checks ran %d times; the finished checks belong to the restored candidate", f.Checks.Calls())
	}
}

func TestOneWorkerVerifiesAQueueAtATimeInAdmissionOrder(t *testing.T) {
	t.Parallel()

	f := testharness.NewQueueFixture(t)
	held, ok, err := f.Queue.LeaseWorker(context.Background(), testharness.QueueKey)
	if err != nil || !ok {
		t.Fatalf("LeaseWorker() = %t, %v", ok, err)
	}
	if _, err := f.Work(); !errors.Is(err, orchestrator.ErrMergeQueueWorkerBusy) {
		t.Fatalf("Work() error = %v, want the queue reported as worked by another", err)
	}
	if f.Checks.Calls() != 0 || len(f.Generations()) != 0 {
		t.Fatal("a worker without the lease built or checked something")
	}
	_ = held.Release()

	runID, err := runstate.NewRunID()
	if err != nil {
		t.Fatal(err)
	}
	later, _, err := f.Queue.Admit(context.Background(), runstate.MergeQueueAdmission{
		Key: testharness.QueueKey, WorkItemID: "yoyodyne-task", WorkItemTitle: "Later work on the same item", RunID: runID,
		ApprovedHead: f.Head, IntegrationPolicy: "automatic", Mode: runstate.MergeQueueHarness,
		ModeEvidence: testharness.HarnessModeEvidence(),
	})
	if err != nil {
		t.Fatal(err)
	}
	verification, err := f.Work()
	if err != nil || verification.Entry.EntryID != f.Entry.EntryID {
		t.Fatalf("Work() = %#v, %v; want the first admitted entry", verification, err)
	}
	f.Worker.Waiting = func(entry runstate.MergeQueueEntry) bool { return entry.EntryID != f.Entry.EntryID }
	f.Runs.(*testharness.AdmittedRun).State.RunID = runID
	verification, err = f.Work()
	if err != nil || verification.Entry.EntryID != later.EntryID {
		t.Fatalf("Work() = %#v, %v; want the next entry once the first no longer waits", verification, err)
	}
}

func TestEveryCheckIsWrittenDownBeforeItRunsAndHoldsItsStage(t *testing.T) {
	t.Parallel()

	f := testharness.NewQueueFixture(t)
	// Descriptor 4 is the stage's hold, which every check inherits.
	f.Worker.Pipeline.Config.Checks = append(append([]string(nil), testharness.QueueChecks...), "test -e /dev/fd/4")
	verification, err := f.Work()
	if err != nil || !verification.Verified {
		t.Fatalf("Work() = %#v, %v", verification, err)
	}
	launches := verification.Generation.Launches
	if len(launches) != 3 {
		t.Fatalf("launches = %#v, want one for each check", launches)
	}
	for index, launch := range launches {
		if launch.Stage != runstate.MergeQueueStageChecks || launch.Command != f.Worker.Pipeline.Config.Checks[index] || launch.PID <= 0 || launch.Host == "" {
			t.Fatalf("launch %d = %#v, want the check's process written down", index, launch)
		}
	}
}

func TestARestartWaitsOutAStageAnEarlierWorkerLeftRunning(t *testing.T) {
	t.Parallel()

	f := testharness.NewQueueFixture(t)
	f.Records.Fail = func(g runstate.MergeQueueGeneration) (bool, error) {
		if g.CheckRun != nil && g.CheckRun.FinishedAt != nil {
			return false, errors.New("the worker died")
		}
		return false, nil
	}
	if _, err := f.Work(); err == nil {
		t.Fatal("Work() succeeded past a lost record")
	}
	f.Records.Fail = nil
	generation := f.Generations()[0]
	testharness.WriteQueueFile(t, generation.Checkout, "still-building.out", "half\n")

	// A process the dead worker started still holds the checks' hold.
	orphan, err := os.OpenFile(f.Queue.StageHoldPath(testharness.QueueKey, generation, runstate.MergeQueueStageChecks), os.O_RDONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	lockOrphan(t, orphan)
	verification, err := f.Work()
	if err != nil || verification.Waiting == "" || verification.Verified || !strings.Contains(verification.Waiting, "still running") {
		t.Fatalf("Work() = %#v, %v; want it to wait for the running checks", verification, err)
	}
	if f.Checks.Calls() != 1 || testharness.ReadQueueFile(t, generation.Checkout, "still-building.out") != "half\n" {
		t.Fatal("a second run of the checks started, or their checkout was touched, while the first was still running")
	}
	if recorded := f.Generations()[0]; len(recorded.Interruptions) != 0 || recorded.CheckRun == nil || recorded.CheckRun.FinishedAt != nil {
		t.Fatalf("generation = %#v, want the running checks left exactly as recorded", recorded)
	}

	// Once it has ended, the checks are set aside, and since each had passed
	// and was written down as it passed, none runs again.
	orphan.Close()
	verification, err = f.Restart()
	if err != nil || !verification.Verified || len(verification.Generation.Interruptions) != 1 || f.Checks.Calls() != 1 {
		t.Fatalf("Work() = %#v, %v with %d check runs; want the passed checks kept once the first ended", verification, err, f.Checks.Calls())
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

	f := testharness.NewQueueFixture(t)
	holds := f.Worker.Pipeline.Holds.(*runstate.OperatorHoldStore)
	if _, err := holds.Hold(time.Now()); err != nil {
		t.Fatal(err)
	}
	verification, err := f.Work()
	if err != nil || !strings.Contains(verification.Waiting, "paused harness activity") || f.Checks.Calls() != 0 {
		t.Fatalf("Work() = %#v, %v with %d check runs; want nothing started while paused", verification, err, f.Checks.Calls())
	}
	if _, _, err := holds.Release(); err != nil {
		t.Fatal(err)
	}

	// Paused while the checks run: the checks finish, and the review waits.
	f.Checks.Before = func(call int) {
		if call == 1 {
			if _, err := holds.Hold(time.Now()); err != nil {
				t.Error(err)
			}
		}
	}
	verification, err = f.Work()
	if err != nil || !strings.Contains(verification.Waiting, "review") || f.Reviewer.Calls() != 0 {
		t.Fatalf("Work() = %#v, %v with %d reviews; want the review held", verification, err, f.Reviewer.Calls())
	}
	if _, _, err := holds.Release(); err != nil {
		t.Fatal(err)
	}
	verification, err = f.Work()
	if err != nil || !verification.Verified || f.Checks.Calls() != 1 || f.Reviewer.Calls() != 1 {
		t.Fatalf("Work() = %#v, %v; want the review asked once the pause lifted, and the checks kept", verification, err)
	}
}

func TestAReviewTheProviderRefusedIsAWaitThatEarnsNothing(t *testing.T) {
	t.Parallel()

	f := testharness.NewQueueFixture(t)
	limits := &countingUsageLimits{}
	f.Worker.UsageLimits = limits
	f.Reviewer.Instead = func(call int) (review.Result, error, bool) {
		if call != 1 {
			return review.Result{}, nil, false
		}
		return review.Result{UsageLimit: &backend.UsageLimit{Kind: "five_hour"}}, errors.New("usage limit reached"), true
	}
	verification, err := f.Work()
	if err != nil || verification.Verified || !strings.Contains(verification.Waiting, "usage limit") || limits.count != 1 {
		t.Fatalf("Work() = %#v, %v; want a wait with the refusal recorded", verification, err)
	}
	if err := verification.Generation.Gate(f.Configured()); err == nil {
		t.Fatal("a refused review passed the gate")
	}
	verification, err = f.Restart()
	if err != nil || !verification.Verified || f.Reviewer.Calls() != 2 || f.Checks.Calls() != 1 {
		t.Fatalf("Work() = %#v, %v; want the review asked again and approved", verification, err)
	}
	if set := verification.Generation.Interruptions; len(set) != 1 || set[0].Stage != runstate.MergeQueueStageReview || !strings.Contains(set[0].Problem, "usage limit") {
		t.Fatalf("interruptions = %#v, want the refused review set aside", set)
	}
}

func TestAKnownUsageLimitHoldsTheReviewBeforeTheProviderIsAsked(t *testing.T) {
	t.Parallel()

	f := testharness.NewQueueFixture(t)
	f.Worker.Pipeline.EndpointLimits = knownLimit{says: "the five-hour limit"}
	verification, err := f.Work()
	if err != nil || !strings.Contains(verification.Waiting, "out of capacity") || f.Reviewer.Calls() != 0 || f.Checks.Calls() != 1 {
		t.Fatalf("Work() = %#v, %v; want the checks run and the review held", verification, err)
	}
}

type countingUsageLimits struct{ count int }

func (c *countingUsageLimits) Record(runstate.UsageLimitExhaustion) error {
	c.count++
	return nil
}

type knownLimit struct{ says string }

func (k knownLimit) KnownLimited(string, string, time.Time) (orchestrator.KnownLimit, bool, error) {
	return orchestrator.KnownLimit{Says: k.says}, true, nil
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
	f := testharness.NewQueueFixture(t)
	f.Worker.Pipeline.Config.Checks = []string{testharness.QueueChecks[0], slow}
	runner, ok := f.Checks.Runner.(checks.Runner)
	if !ok {
		t.Fatalf("the fixture's check runner is %T, want checks.Runner", f.Checks.Runner)
	}
	runner.Timeout = limit
	f.Checks.Runner = runner
	var mu sync.Mutex
	var launches []checks.Result
	f.Checks.Finished = func(_ int, result checks.Result) {
		if result.Command == slow {
			mu.Lock()
			launches = append(launches, result)
			mu.Unlock()
		}
	}
	says := "and was stopped at its own 1s execution.check_timeout limit, and judged nothing"

	for attempt := 1; attempt <= 2; attempt++ {
		verification, err := f.Restart()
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
		recorded := f.Generations()[0]
		if recorded.CheckRun == nil || !strings.Contains(recorded.CheckRun.Problem, slow) || !strings.Contains(recorded.CheckRun.Problem, says) {
			t.Fatalf("attempt %d: checks = %#v, want %q recorded as stopped at its limit: %q", attempt, recorded.CheckRun, slow, says)
		}
	}

	// The second pass set the first attempt aside and launched only the check
	// that had not passed, under the same limit.
	if ran := f.Checks.Ran(); len(ran) != 2 || !slices.Equal(ran[1], []string{slow}) {
		t.Fatalf("checks asked for %v, want the whole list and then only %q", ran, slow)
	}
	if interrupted := f.Generations()[0].Interruptions; len(interrupted) != 1 || !strings.Contains(interrupted[0].Problem, says) {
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
		during func(f *testharness.QueueFixture, move func())
		want   []runstate.SpendConflict
	}{
		{"the target moves during the review", func(f *testharness.QueueFixture, move func()) {
			f.Reviewer.Before = func(call int) {
				if call == 1 {
					move()
				}
			}
		}, []runstate.SpendConflict{runstate.SpendConflictHandback, runstate.SpendConflictUnclear}},
		{"the target moves during the checks", func(f *testharness.QueueFixture, move func()) {
			f.Checks.Before = func(call int) {
				if call == 1 {
					move()
				}
			}
		}, []runstate.SpendConflict{runstate.SpendConflictHandback}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			f := testharness.NewQueueFixture(t)
			run := f.Runs.(*testharness.AdmittedRun)
			run.State.AccountAlias = "default"
			run.State.ConflictSpending = &runstate.ConflictSpending{Handback: "mqe-earlier"}
			log := &testharness.RecordingSpendLog{}
			reviewer := f.Reviewer.Reviewer.(review.Reviewer)
			reviewer.Spend = log
			f.Reviewer.Reviewer = reviewer
			test.during(f, func() { testharness.MoveTarget(t, f.Repository, "landed-meanwhile.txt") })
			if verification, err := f.Work(); err != nil || !verification.Verified || verification.Drift != 1 {
				t.Fatalf("Work() = %#v, %v; want one rebuild and a verified candidate", verification, err)
			}
			var said []runstate.SpendConflict
			for _, line := range log.Lines {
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

			f := testharness.NewQueueFixture(t)
			test.record(&f.Runs.(*testharness.AdmittedRun).State)
			if _, err := f.Work(); err != nil {
				t.Fatal(err)
			}
			provider := f.Reviewer.Reviewer.(review.Reviewer).Backend.(*orchestratortest.Backend)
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
