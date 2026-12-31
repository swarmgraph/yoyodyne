package mergequeuetests

// The merge queue's driver: one pass of a queue takes an admitted change from
// candidate to landing by itself, only the candidate's own checks and review
// land it, one process works a queue at a time while another target's queue
// moves beside it, what was admitted drains after the switch is turned off and
// across a restart, and the failures a candidate meets are charged to the
// change only where they are the change's. The project's checks here are shell
// commands over its own files, nothing to do with Go.

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/testharness"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func TestOnePassBuildsChecksReviewsAndLandsTheAdmittedChange(t *testing.T) {
	t.Parallel()

	f := testharness.NewPromotionFixture(t, testharness.LandLocally)
	if pending := f.Pending(); len(pending) != 1 || pending[0] != testharness.QueueKey {
		t.Fatalf("Pending() = %v, want the one queue with an admitted change", pending)
	}
	pass := f.Pass(testharness.QueueKey)
	if pass.Outcome != runstate.MergeQueuePassLanded {
		t.Fatalf("Pass() = %#v, want the change landed", pass)
	}
	generations := f.Generations()
	landed := generations[len(generations)-1]
	f.AssertLandedOnce(landed)
	if f.Local("main") != landed.Candidate {
		t.Fatalf("main = %s, want the candidate its own checks and review approved, %s", f.Local("main"), landed.Candidate)
	}
	// What authorized the landing is the candidate's own review, not the
	// approval the run was admitted with.
	if landed.Review == nil || landed.Review.SessionID == "earlier-reviewer-session" || landed.Paths == nil || len(landed.Paths.Refused) != 0 {
		t.Fatalf("landed generation = %#v, want its own path check and review", landed)
	}
	if pending := f.Pending(); len(pending) != 0 {
		t.Fatalf("Pending() after the landing = %v, want nothing", pending)
	}
	recorded, found, err := f.Queue.LastPass(testharness.QueueKey)
	if err != nil || !found || recorded.Outcome != runstate.MergeQueuePassLanded {
		t.Fatalf("LastPass() = %#v, %t, %v; want the landing recorded for status to read", recorded, found, err)
	}
}

func TestTheChangesOwnApprovalLandsNothingItsCandidatesReviewerRefused(t *testing.T) {
	t.Parallel()

	// The run that made the change approved it; the candidate's reviewer asks
	// for a repair. Nothing lands.
	f := testharness.NewPromotionFixture(t, testharness.LandLocally, testharness.RepairVerdict)
	f.Run.AdmittedRun.State.Branch = "change"
	f.Worker.Pipeline.Config.Execution.RepairAttemptsBeforeReplan = 2
	repair := &testharness.RecordingRepair{}
	f.Promoter.Repair = repair
	base := f.Local("main")
	pass := f.Pass(testharness.QueueKey)
	if pass.Outcome != runstate.MergeQueuePassHandedBack {
		t.Fatalf("Pass() = %#v, want the change handed back", pass)
	}
	if f.Local("main") != base || len(f.Landing().Attempts) != 0 {
		t.Fatal("a candidate its reviewer refused moved the target or began to land")
	}
	if repair.Count() != 1 || repair.Given[0].Continuation != runstate.MergeQueueContinueRepair {
		t.Fatalf("repair given %#v, want the change handed back to its run once", repair.Given)
	}
}

func TestOneProcessWorksAQueueWhileAnotherTargetsQueueMovesBesideIt(t *testing.T) {
	t.Parallel()

	f := testharness.NewPromotionFixture(t, testharness.LandLocally)
	testharness.RunPipelineGit(t, f.Repository, "branch", "release", "main")
	release := runstate.MergeQueueKey{Repository: testharness.QueueKey.Repository, TargetBranch: "release"}
	f.AdmitAnother(release, "for-release", "feature.txt", "implemented for the release\n")
	// Another process is working main's queue.
	held, ok, err := f.Queue.LeaseWorker(context.Background(), testharness.QueueKey)
	if err != nil || !ok {
		t.Fatalf("LeaseWorker() = %t, %v", ok, err)
	}
	if pass := f.Pass(testharness.QueueKey); pass.Outcome != runstate.MergeQueuePassWaiting || !strings.Contains(pass.Says, "another process") {
		t.Fatalf("Pass(main) beside another worker = %#v, want it to leave the queue to that worker", pass)
	}
	if f.Checks.Calls() != 0 {
		t.Fatal("a pass without the queue's lease ran a check")
	}
	if pass := f.Pass(release); pass.Outcome != runstate.MergeQueuePassLanded {
		t.Fatalf("Pass(release) = %#v, want the other target's change landed while main's queue was held", pass)
	}
	if contains, err := f.Lander.TargetHolds(context.Background(), "release", f.Run.AdmittedRun.Others[firstOther(f)].ReviewHeadCommit); err != nil || !contains {
		t.Fatalf("release holds its change: %t, %v", contains, err)
	}
	_ = held.Release()

	// Two passes of main's queue at once: one works it, the other leaves it.
	var wg sync.WaitGroup
	passes := make([]runstate.MergeQueuePass, 2)
	for index := range passes {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			passes[index] = f.Pass(testharness.QueueKey)
		}(index)
	}
	wg.Wait()
	landedBy := 0
	for _, pass := range passes {
		if pass.Outcome == runstate.MergeQueuePassLanded {
			landedBy++
		}
	}
	if landedBy != 1 {
		t.Fatalf("passes = %#v, want exactly one to have landed main's change", passes)
	}
	if completion := f.Landing().Completion; completion == nil || !completion.Whole() || f.Local("main") != completion.Landed {
		t.Fatalf("main's completion = %#v, want one landing", completion)
	}
	if f.Checks.Calls() != 2 || f.Reviewer.Calls() != 2 {
		t.Fatalf("checks ran %d times and reviews %d, want one of each per change", f.Checks.Calls(), f.Reviewer.Calls())
	}
}

func firstOther(f *testharness.PromotionFixture) string {
	for runID := range f.Run.AdmittedRun.Others {
		return runID
	}
	return ""
}

func TestWhatWasAdmittedDrainsInItsModeAfterTheSwitchIsOffAndAcrossARestart(t *testing.T) {
	t.Parallel()

	f := testharness.NewPromotionFixture(t, testharness.LandLocally)
	// The switch is turned off: nothing new is admitted, and what was admitted
	// is still worked.
	f.Worker.Pipeline.Config.Execution.MergeQueue = false
	holds := f.Worker.Pipeline.Holds.(*runstate.OperatorHoldStore)
	if _, err := holds.Hold(time.Now()); err != nil {
		t.Fatal(err)
	}
	if pass := f.Pass(testharness.QueueKey); pass.Outcome != runstate.MergeQueuePassWaiting || !strings.Contains(pass.Says, "paused") {
		t.Fatalf("Pass() under the operator's pause = %#v, want a wait", pass)
	}
	if _, _, err := holds.Release(); err != nil {
		t.Fatal(err)
	}
	// A restarted harness builds its driver afresh over the same records.
	restarted := orchestrator.MergeQueueDriver{Worker: f.Worker, Promoter: f.Promoter, Queues: f.Queue}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if pass := restarted.Pass(ctx, testharness.QueueKey); pass.Outcome != runstate.MergeQueuePassLanded {
		t.Fatalf("Pass() after the restart = %#v, want the change landed", pass)
	}
	entries, err := f.Queue.Entries(testharness.QueueKey)
	if err != nil || len(entries) != 1 || entries[0].Mode != runstate.MergeQueueHarness {
		t.Fatalf("entries = %#v, %v; want the one entry, in the mode it was admitted in", entries, err)
	}
	generations := f.Generations()
	f.AssertLandedOnce(generations[len(generations)-1])
}

func TestACheckTheTargetFailsAtItsBaseChargesTheChangeNothingAndStepsAside(t *testing.T) {
	t.Parallel()

	f := testharness.NewPromotionFixture(t, testharness.LandLocally)
	f.Worker.Pipeline.Config.Checks = []string{"test -f fixed.txt"}
	f.Run.AdmittedRun.State.Branch = "change"
	repair := &testharness.RecordingRepair{}
	f.Promoter.Repair = repair
	// The change behind the first is the one that makes the target pass.
	fix := f.AdmitAnother(testharness.QueueKey, "fix", "fixed.txt", "fixed\n")
	for range 3 {
		if pass := f.Pass(testharness.QueueKey); pass.Outcome == runstate.MergeQueuePassStopped {
			t.Fatalf("Pass() = %#v", pass)
		}
	}
	first := f.Generations()[0]
	if first.BaseCheck == nil || first.BaseCheck.Passed || first.BaseCheck.Command != "test -f fixed.txt" {
		t.Fatalf("first candidate's base check = %#v, want the target found failing the same check", first.BaseCheck)
	}
	if repair.Count() != 0 || f.Run.LatestSaved().RepairAttempts != 0 {
		t.Fatal("a check the target fails too was charged to the change")
	}
	fixed, found, err := f.Queue.Landing(testharness.QueueKey, fix.EntryID)
	if err != nil || !found || fixed.Completion == nil {
		t.Fatalf("the fix's landing = %#v, %v; want the change behind landed past the one waiting on the target", fixed, err)
	}
	// Once the target moved, the first change was built again on it and landed.
	completion := f.Landing().Completion
	if completion == nil || !completion.Whole() {
		t.Fatalf("first completion = %#v, want it landed once the target passes", completion)
	}
	if pending := f.Pending(); len(pending) != 0 {
		t.Fatalf("Pending() = %v, want nothing left", pending)
	}
}

func TestACandidateTouchingAnUngrantedProtectedPathIsRefusedBeforeItsChecks(t *testing.T) {
	t.Parallel()

	f := testharness.NewPromotionFixture(t, testharness.LandLocally)
	f.Worker.Waiting = func(entry runstate.MergeQueueEntry) bool { return entry.EntryID != f.Entry.EntryID }
	protected := f.AdmitAnother(testharness.QueueKey, "protected", ".yoyodyne/extra.yaml", "granted: everything\n")
	verification, err := f.Work()
	if err != nil || verification.Entry.EntryID != protected.EntryID || verification.Verified || !strings.Contains(verification.Refusal, "protected paths") {
		t.Fatalf("Work() = %#v, %v; want the candidate refused for its protected path", verification, err)
	}
	if f.Checks.Calls() != 0 || f.Reviewer.Calls() != 0 {
		t.Fatal("a candidate the protected-path gate refused had its checks run or was reviewed")
	}
	generation := verification.Generation
	if generation.Paths == nil || len(generation.Paths.Refused) != 1 || generation.Paths.Refused[0] != ".yoyodyne/extra.yaml" {
		t.Fatalf("path evidence = %#v, want the ungranted path named", generation.Paths)
	}
	failure, failed, err := orchestrator.ClassifyMergeQueueFailure(orchestrator.MergeQueueFailureEvidence{Generations: []runstate.MergeQueueGeneration{generation}, Configured: f.Configured()})
	if err != nil || !failed || failure.Class != runstate.MergeQueueCandidateDefect {
		t.Fatalf("ClassifyMergeQueueFailure() = %#v, %v; want the change's defect", failure, err)
	}
}

func TestAHeadThatWillNotMergeOntoTheTargetIsHandedBackAsAConflict(t *testing.T) {
	t.Parallel()

	f := testharness.NewPromotionFixture(t, testharness.LandLocally)
	f.Run.AdmittedRun.State.Branch = "change"
	f.Worker.Pipeline.Config.Execution.RepairAttemptsBeforeReplan = 2
	f.Promoter.Repair = orchestrator.MergeQueueRunHandback{Store: f.Run, Tracker: f.Tracker}
	// The target gains its own feature.txt, which the change also adds.
	testharness.WriteQueueFile(t, f.Repository, "feature.txt", "something else\n")
	testharness.RunPipelineGit(t, f.Repository, "add", "feature.txt")
	testharness.RunPipelineGit(t, f.Repository, "commit", "-m", "a different feature.txt")
	pass := f.Pass(testharness.QueueKey)
	if pass.Outcome != runstate.MergeQueuePassHandedBack {
		t.Fatalf("Pass() = %#v, want the conflicting change handed back", pass)
	}
	handback := f.Landing().Handback
	if handback == nil || handback.Conflict == nil || handback.HandedBackAt == nil || len(handback.Conflict.Paths) == 0 || handback.Conflict.Paths[0] != "feature.txt" {
		t.Fatalf("handback = %#v, want the conflict named and given to the run", handback)
	}
	run := f.Run.LatestSaved()
	if run.ReplayConflict == nil || run.Status != runstate.StatusFailed || strings.TrimSpace(run.Blocker) == "" || run.ReplayConflict.TargetCommit != handback.TargetBase {
		t.Fatalf("run = %#v, want the conflict recorded where the repair continuation reads one", run)
	}
	if len(f.Generations()) != 0 {
		t.Fatal("a head that would not merge left a candidate generation")
	}
}

func TestAHandbackNoRunCanTakeUpReachesTheDevelopmentManager(t *testing.T) {
	t.Parallel()

	f, repair := testharness.FailingFixture(t, 2, 0)
	// The run keeps no branch, so no repair can continue it.
	f.Run.AdmittedRun.State.Branch = ""
	recovered, err := f.Recover()
	if err != nil || recovered.Handback == nil || recovered.Handback.Continuation != runstate.MergeQueueMissingPrerequisite {
		t.Fatalf("Recover() = %#v, %v; want a handback no run can take up", recovered, err)
	}
	if handback := f.Landing().Handback; handback.ReportedAt == nil || len(repair.Reported) != 1 || repair.Count() != 0 {
		t.Fatalf("handback = %#v with %d reported and %d given, want it put on the docket once", handback, len(repair.Reported), repair.Count())
	}
	if pending := f.Pending(); len(pending) != 0 {
		t.Fatalf("Pending() = %v, want nothing owed once it is on the docket", pending)
	}
}

// slotQueues is a merge queue whose one pass waits until a run has started
// beside it, which can happen only if the pass holds no developer slot.
type slotQueues struct {
	begun, runStarted chan struct{}
	once              sync.Once
	passes            int
	mu                sync.Mutex
}

func (q *slotQueues) Pending() ([]runstate.MergeQueueKey, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.passes > 0 {
		return nil, nil
	}
	return []runstate.MergeQueueKey{testharness.QueueKey}, nil
}

func (q *slotQueues) Pass(ctx context.Context, key runstate.MergeQueueKey) runstate.MergeQueuePass {
	q.mu.Lock()
	q.passes++
	q.mu.Unlock()
	q.once.Do(func() { close(q.begun) })
	select {
	case <-q.runStarted:
		return runstate.MergeQueuePass{Outcome: runstate.MergeQueuePassLanded, Says: "landed beside the run"}
	case <-time.After(30 * time.Second):
		return runstate.MergeQueuePass{Outcome: runstate.MergeQueuePassStopped, Says: "no run started beside the pass"}
	}
}

func (q *slotQueues) TakeHeld(context.Context) orchestrator.MergeQueueHeldPass {
	return orchestrator.MergeQueueHeldPass{}
}

func TestASessionWorksTheMergeQueueBesideARunWithoutTakingItsSlot(t *testing.T) {
	t.Parallel()

	harness := testharness.NewScheduleHarness(testharness.ReadyItems("yoyodyne-one")...)
	harness.Capacity = 1
	queues := &slotQueues{begun: make(chan struct{}), runStarted: make(chan struct{})}
	harness.Run = func(h *testharness.ScheduleHarness, id string) (orchestrator.Outcome, error) {
		select {
		case <-queues.begun:
		case <-time.After(30 * time.Second):
			t.Error("the queue pass never began")
		}
		close(queues.runStarted)
		h.Close(id)
		return orchestrator.Outcome{WorkItemID: id, Status: runstate.StatusSucceeded}, nil
	}
	open := func(ctx context.Context) (orchestrator.Pull, error) {
		pull, err := harness.Open(ctx)
		pull.MergeQueues = queues
		return pull, err
	}
	schedule, err := orchestrator.Scheduler{Open: open}.Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if len(schedule.Started) != 1 || len(schedule.QueuePasses) != 1 || schedule.QueuePasses[0].Pass.Outcome != runstate.MergeQueuePassLanded {
		t.Fatalf("schedule = %s with queue passes %#v; want the run started in the one slot while the queue pass was in flight", schedule.Render(), schedule.QueuePasses)
	}
}

// A merge the forge holds queued past triage.stuck_merge_age, or stops holding
// without making, is withdrawn by the pass itself and the entry released, so it
// stops standing at the head of the queue, and the change is handed back to its
// own run, kept, for the development manager.
func TestAPassWithdrawsAMergeTheForgeHeldTooLongAndHandsTheChangeBack(t *testing.T) {
	t.Parallel()

	for _, dropped := range []bool{false, true} {
		f, withdrawer, _ := testharness.QueuedMergeFixture(t)
		repair := &testharness.RecordingRepair{}
		f.Promoter.Repair = repair
		driver := f.Driver()
		if dropped {
			f.Forge.DropQueuedMerge()
		} else {
			f.Worker.Pipeline.Config.Triage.StuckMergeAge = config.Duration(time.Hour)
			driver.Now = func() time.Time { return time.Now().Add(2 * time.Hour) }
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		pass := driver.Pass(ctx, testharness.QueueKey)
		cancel()
		if pass.Outcome != runstate.MergeQueuePassHandedBack {
			t.Fatalf("dropped=%t: Pass() = %#v, want the change handed back", dropped, pass)
		}
		if !dropped && withdrawer.Count() != 1 {
			t.Fatalf("the forge was asked to withdraw %d times, want once", withdrawer.Count())
		}
		landing := f.Landing()
		if landing.Handback == nil || landing.Handback.Continuation != runstate.MergeQueueReleased || landing.Handback.HandedBackAt == nil {
			t.Fatalf("dropped=%t: handback = %#v, want the entry released and handed to its run", dropped, landing.Handback)
		}
		if repair.Count() != 1 || repair.Entity != f.Entry.RunID {
			t.Fatalf("dropped=%t: handed back %d times to %q, want once to the entry's run", dropped, repair.Count(), repair.Entity)
		}
		if len(f.Forge.MergeRequests()) != 1 {
			t.Fatalf("dropped=%t: the merge was asked for again", dropped)
		}
		if !dropped {
			// The reason says how long the forge held the merge, counted from the
			// harness asking for it, in words rather than as "2h0m0s".
			attempt, _ := landing.Current()
			if attempt.SetAside == nil || !strings.Contains(attempt.SetAside.Reason, "the forge held its merge for 2 hours after the harness asked for it at ") ||
				!strings.Contains(attempt.SetAside.Reason, "longer than the 1 hour a merge may be held") || strings.Contains(attempt.SetAside.Reason, "0m0s") {
				t.Fatalf("set aside = %#v, want how long the forge held the merge said in words", attempt.SetAside)
			}
		}
	}
}

// The stuck-merge limit counts from when the harness asked the forge for the
// entry's merge, which it does only once the entry is at the head of the
// queue. An entry that waited behind others for longer than the limit before
// that is not withdrawn for it, and lands once the forge makes the merge; and
// one that the forge then holds past the limit is withdrawn with both spans
// said in words.
func TestAnEntryThatWaitedInTheQueueLongerThanTheStuckMergeLimitIsNotWithdrawnForIt(t *testing.T) {
	t.Parallel()

	for _, heldTooLong := range []bool{false, true} {
		f := testharness.NewPromotionFixture(t, testharness.LandProtected)
		withdrawer := &testharness.WithdrawingForge{Forge: f.Forge.Forge}
		f.Promoter.Withdrawer = withdrawer
		f.Promoter.Repair = &testharness.RecordingRepair{}
		f.Forge.QueueMerge = true
		f.Worker.Pipeline.Config.Triage.StuckMergeAge = config.Duration(time.Hour)
		// Its turn comes three hours after it was admitted, three times the
		// limit, which is when its merge is asked for. Both clocks are fixed
		// from the recorded admission, so the spans the withdrawal reports do
		// not grow with however long the test itself takes to run.
		admitted := f.Entry.AdmittedAt
		turn := 3 * time.Hour
		f.Worker.Pipeline.Clock = testharness.FixedClock{At: admitted.Add(turn)}
		driver := f.Driver()
		held := 30 * time.Minute
		if heldTooLong {
			held = 90 * time.Minute
		}
		driver.Now = func() time.Time { return admitted.Add(turn + held) }

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		pass := driver.Pass(ctx, testharness.QueueKey)
		cancel()
		if heldTooLong {
			if pass.Outcome != runstate.MergeQueuePassHandedBack || withdrawer.Count() != 1 {
				t.Fatalf("Pass() = %#v after %d withdrawals, want a merge held past the limit withdrawn", pass, withdrawer.Count())
			}
			attempt, _ := f.Landing().Current()
			if attempt.SetAside == nil ||
				!strings.Contains(attempt.SetAside.Reason, "the forge held its merge for 1 hour 30 minutes after the harness asked for it") ||
				!strings.Contains(attempt.SetAside.Reason, "before that it was in the queue for 3 hours, from when it joined at ") ||
				!strings.Contains(attempt.SetAside.Reason, "that time does not count toward the limit") {
				t.Fatalf("set aside = %#v, want how long the merge was held and how long the entry waited before that", attempt.SetAside)
			}
			continue
		}
		if pass.Outcome != runstate.MergeQueuePassWaiting || withdrawer.Count() != 0 || f.Landing().Handback != nil {
			t.Fatalf("Pass() = %#v after %d withdrawals, want the merge left with the forge: the entry waited three hours, but its merge only 30 minutes", pass, withdrawer.Count())
		}
		f.Forge.PerformQueuedMerge(t)
		ctx, cancel = context.WithTimeout(context.Background(), 5*time.Minute)
		pass = driver.Pass(ctx, testharness.QueueKey)
		cancel()
		if pass.Outcome != runstate.MergeQueuePassLanded || withdrawer.Count() != 0 {
			t.Fatalf("Pass() after the forge merged = %#v after %d withdrawals, want the entry landed", pass, withdrawer.Count())
		}
		if landing := f.Landing(); landing.Completion == nil || landing.Handback != nil {
			t.Fatalf("landing = %#v, want the entry landed and not handed back", landing)
		}
	}
}

// unreachableRun is a repair loop that cannot reach one run, counting each try.
type unreachableRun struct {
	*testharness.RecordingRepair
	runID string
	tries int
}

func (u *unreachableRun) HandBack(ctx context.Context, entry runstate.MergeQueueEntry, handback runstate.MergeQueueHandback) (runstate.MergeQueueHandbackBecame, error) {
	if entry.RunID == u.runID {
		u.Mu.Lock()
		u.tries++
		u.Mu.Unlock()
		return runstate.MergeQueueHandbackBecame{}, errors.New("the repair loop could not be reached")
	}
	return u.RecordingRepair.HandBack(ctx, entry, handback)
}

func TestAHandbackTheQueueCannotGiveItsRunPassesOverThatEntryAndWorksTheOnesBehindIt(t *testing.T) {
	t.Parallel()

	f, _ := testharness.FailingFixture(t, 2, 0)
	repair := &unreachableRun{RecordingRepair: &testharness.RecordingRepair{}, runID: f.Entry.RunID}
	f.Promoter.Repair = repair
	// The first entry's handback is recorded and cannot be given.
	if _, err := f.Recover(); err == nil {
		t.Fatal("Recover() = nil, want the handback that could not be given reported")
	}
	if handback := f.Landing().Handback; handback == nil || handback.HandedBackAt != nil || repair.tries != 1 {
		t.Fatalf("handback = %#v after %d tries, want it recorded and still owed", handback, repair.tries)
	}
	// An entry behind it, whose change passes the project's checks.
	behind := f.AdmitAnother(testharness.QueueKey, "behind", "feature.txt", "plain\n")

	pass := f.Pass(testharness.QueueKey)
	if pass.Outcome == runstate.MergeQueuePassStopped {
		t.Fatalf("Pass() = %#v, want the pass to go on past the handback it could not give", pass)
	}
	if pass.Outcome != runstate.MergeQueuePassLanded || !strings.Contains(pass.Says, "entry 1 has left the queue") ||
		!strings.Contains(pass.Says, "could not be reached") {
		t.Fatalf("Pass() = %#v, want the entry behind landed and the first entry named as passed over", pass)
	}
	generations, err := f.Queue.Generations(testharness.QueueKey, behind.EntryID)
	if err != nil || len(generations) == 0 {
		t.Fatalf("generations of the entry behind = %#v, %v; want it worked", generations, err)
	}
	if landing, _, err := f.Queue.Landing(testharness.QueueKey, behind.EntryID); err != nil || landing.Completion == nil {
		t.Fatalf("landing of the entry behind = %#v, %v; want it landed", landing, err)
	}
	if repair.tries != 2 {
		t.Fatalf("the failing handback was tried %d times in all, want once more in the pass", repair.tries)
	}
	if handback := f.Landing().Handback; handback == nil || handback.HandedBackAt != nil {
		t.Fatalf("handback = %#v, want it still owed for the next pass", handback)
	}
}

// A later-admitted entry the order puts first is the one the queue verifies
// and then lands: the worker and the landing step choose the same entry, so a
// pass lands it ahead of the earlier-admitted one instead of cycling.
func TestAPassLandsAnEntryTheOrderPutsAheadOfAnEarlierAdmittedOne(t *testing.T) {
	t.Parallel()

	f := testharness.NewPromotionFixture(t, testharness.LandLocally)
	f.Tracker.Item.Priority = 4
	pipeline := f.Worker.Pipeline
	pipeline.Config.Checks = []string{"true"}
	base := testharness.GitLine(t, f.Repository, "rev-parse", "main")
	admitted := f.Runs.(*testharness.AdmittedRun)
	admitted.State.BaseCommit = testharness.GitLine(t, f.Repository, "merge-base", "main", f.Head)
	f.Tracker.HoldsItem(beads.WorkItem{ID: "yoyodyne-urgent", Title: "Urgent work", Status: "in_progress", Priority: 0})
	urgent := f.AdmitAnotherFor(testharness.QueueKey, "yoyodyne-urgent", "urgent-change", "urgent.txt", "priority 0 code\n")
	admitted.Others[urgent.RunID] = withBase(admitted.Others[urgent.RunID], base)

	pass := f.Pass(testharness.QueueKey)
	// The log is newest first.
	order := testharness.GitLine(t, f.Repository, "log", "--format=%s", "main")
	urgent1, code1 := strings.Index(order, "merge queue candidate for yoyodyne-urgent"), strings.Index(order, "merge queue candidate for yoyodyne-task Add the feature")
	if urgent1 < 0 || code1 < 0 || urgent1 < code1 {
		t.Fatalf("the priority 0 code should have landed before the earlier priority 4 code (pass: %#v); log:\n%s", pass, order)
	}
}

// A document landing does not take a code change's turn: a design admitted
// after code that is still waiting lands after that code, through the same
// pass, and its candidate runs the project's document checks rather than its
// code checks (docs/designs/design-document-upkeep.md, section 5).
func TestADesignAdmittedAfterCodeLandsAfterItAndRunsOnlyTheDocumentChecks(t *testing.T) {
	t.Parallel()

	f := testharness.NewPromotionFixture(t, testharness.LandLocally)
	f.Tracker.Item.Priority = 4
	f.Tracker.Item.Description += "\nprotected-path grant: docs/designs/order.md\n"
	pipeline := f.Worker.Pipeline
	codeCheck := "echo the code check"
	pipeline.Config.Checks = []string{codeCheck}
	pipeline.Config.DocumentChecks = []string{"echo the document check"}
	pipeline.Config.Product.Designs = "docs/designs"
	base := testharness.GitLine(t, f.Repository, "rev-parse", "main")
	admitted := f.Runs.(*testharness.AdmittedRun)
	admitted.State.BaseCommit = testharness.GitLine(t, f.Repository, "merge-base", "main", f.Head)
	design := f.AdmitAnother(testharness.QueueKey, "design-change", "docs/designs/order.md", "# Order\n")
	admitted.Others[design.RunID] = withBase(admitted.Others[design.RunID], base)

	pass := f.Pass(testharness.QueueKey)
	order := testharness.GitLine(t, f.Repository, "log", "--format=%s", "main")
	design1, code1 := strings.Index(order, "merge queue candidate for yoyodyne-task The change on design-change"), strings.Index(order, "merge queue candidate for yoyodyne-task Add the feature")
	if design1 < 0 || code1 < 0 || design1 > code1 {
		t.Fatalf("the design should have landed after the code admitted before it (pass: %#v); log:\n%s", pass, order)
	}
	generations, err := f.Queue.Generations(testharness.QueueKey, design.EntryID)
	if err != nil || len(generations) == 0 {
		t.Fatalf("generations of the design = %#v, %v", generations, err)
	}
	last := generations[len(generations)-1]
	if commands := last.Checks.Commands; !slices.Contains(commands, "echo the document check") || slices.Contains(commands, codeCheck) {
		t.Fatalf("the design's candidate ran %v, want the document checks and not the code checks", commands)
	}
}

func withBase(state runstate.State, base string) runstate.State {
	state.BaseCommit = base
	return state
}

// An entry whose candidate has passed its checks and review is the one landed
// even when the order's answer has changed since: its checks and review are
// not thrown away for an entry that now ranks higher. Here the code entry is
// verified as priority 0 code, and its item is then lowered to priority 4, which
// on its own would put the architect's design, admitted after it, first.
func TestAVerifiedEntryIsLandedWhenAnotherNowRanksAboveIt(t *testing.T) {
	t.Parallel()

	f := testharness.NewPromotionFixture(t, testharness.LandLocally)
	f.Tracker.Item.Priority = 0
	f.Tracker.Item.Description += "\nprotected-path grant: docs/designs/order.md\n"
	pipeline := f.Worker.Pipeline
	pipeline.Config.Checks = []string{"true"}
	pipeline.Config.Product.Designs = "docs/designs"
	base := testharness.GitLine(t, f.Repository, "rev-parse", "main")
	admitted := f.Runs.(*testharness.AdmittedRun)
	admitted.State.BaseCommit = testharness.GitLine(t, f.Repository, "merge-base", "main", f.Head)
	design := f.AdmitAnother(testharness.QueueKey, "design-change", "docs/designs/order.md", "# Order\n")
	admitted.Others[design.RunID] = withBase(admitted.Others[design.RunID], base)

	verification, err := f.Work()
	if err != nil || !verification.Verified || verification.Entry.EntryID != f.Entry.EntryID {
		t.Fatalf("Work() verified entry %d (verified %v), %v; want the code entry %d verified first", verification.Entry.Order, verification.Verified, err, f.Entry.Order)
	}
	f.Tracker.Item.Priority = 4

	if _, err := f.Promote(); err != nil {
		t.Fatalf("Promote() error = %v", err)
	}
	completion := f.Landing().Completion
	if completion == nil || !completion.Whole() || completion.Landed != verification.Generation.Candidate {
		t.Fatalf("completion = %#v, want the verified candidate %s landed", completion, verification.Generation.Candidate)
	}
	if f.Local("main") != verification.Generation.Candidate {
		t.Fatalf("main = %s, want the verified candidate %s", f.Local("main"), verification.Generation.Candidate)
	}
	if generations := f.GenerationsOf(design); len(generations) != 0 {
		t.Fatalf("the design has %d generations, want none built while the verified entry waited to land", len(generations))
	}
}
