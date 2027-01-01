package orchestrator

// A change the harness's merge queue hands back because a check failed on its
// candidate while the target alone passed it gets its run's one attempt to
// catch up, end to end through a real run, a real queue, and a real run store:
// the run is put back live rather than stopped, the change is moved onto the
// target and its developer is given the failing check, it is checked and
// reviewed again and rejoins the queue by itself, and no repair attempt or
// fresh run is spent. An attempt whose result still fails, or a second such
// hand-back, stops the run for the development manager as before, saying why.

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// fitsTheTarget passes on the change alone and on the target alone, and fails
// on the two together until feature.txt says it was fixed for target.txt, and,
// once second.txt is on the target too, for that as well.
const fitsTheTarget = "(test ! -f target.txt || test ! -f feature.txt || grep -q fixed feature.txt) && (test ! -f second.txt || test ! -f feature.txt || grep -q again feature.txt)"

// newCheckCatchUpRun is a queue run whose developer writes feature.txt on its
// first attempt and does what fix says on every later one.
func newCheckCatchUpRun(t *testing.T, fix func(dir string) error) (*queueRun, *orchestratortest.Backend) {
	t.Helper()
	repository := pipelineRepository(t)
	tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Add the feature", Status: "open"}}
	attempts := 0
	provider := orchestratortest.RoleBackend(func(request backend.RunRequest) error {
		attempts++
		if attempts == 1 {
			return os.WriteFile(filepath.Join(request.WorkingDirectory, "feature.txt"), []byte("implemented\n"), 0o600)
		}
		return fix(request.WorkingDirectory)
	}, approveVerdict)
	pipeline, runs := newAutomaticPipeline(t, repository, tracker, provider, []string{fitsTheTarget})
	queue, err := runstate.NewMergeQueueStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	pipeline.MergeQueue = queue
	pipeline.Config.Execution.MergeQueue = true
	return &queueRun{repository: repository, tracker: tracker, pipeline: pipeline, runs: runs, queue: queue}, provider
}

// landOnTarget commits a file of the target's own, which the queued change
// merges onto cleanly.
func landOnTarget(t *testing.T, repository, name string) {
	t.Helper()
	writeQueueFile(t, repository, name, "the target's own\n")
	runPipelineGit(t, repository, "add", name)
	runPipelineGit(t, repository, "commit", "-m", "the target's own "+name)
}

func fixForTarget(dir string) error {
	return os.WriteFile(filepath.Join(dir, "feature.txt"), []byte("implemented\nfixed\n"), 0o600)
}

func TestAChangeWhoseCheckFailsOnlyOnTheMergedCopyCatchesUpAndRejoinsTheQueue(t *testing.T) {
	t.Parallel()

	r, provider := newCheckCatchUpRun(t, fixForTarget)
	admitted := r.run(t)
	if admitted.MergeQueue == nil {
		t.Fatalf("Run() = %#v, want the approved change admitted to the queue", admitted)
	}
	key := admitted.MergeQueue.Key()
	landOnTarget(t, r.repository, "target.txt")

	if pass := r.catchUpPass(t, key); pass.Outcome != runstate.MergeQueuePassHandedBack {
		t.Fatalf("Pass() = %#v, want the change handed back for its failing check", pass)
	}
	landing, _, err := r.queue.Landing(key, admitted.MergeQueue.EntryID)
	if err != nil || landing.Handback == nil || !landing.Handback.BasePassed || landing.Handback.FailedCheck == nil {
		t.Fatalf("landing = %#v, %v; want a hand-back for a check the target passes", landing.Handback, err)
	}
	put, err := r.runs.Load(admitted.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if put.Status != runstate.StatusRunning || put.Phase != runstate.PhaseDeveloping || strings.TrimSpace(put.Blocker) != "" {
		t.Fatalf("run = status %q, phase %q, blocker %q; want it live at its developer attempt", put.Status, put.Phase, put.Blocker)
	}
	if put.QueueCheckCatchUp == nil || put.QueueCheckCatchUp.Check != fitsTheTarget || put.CheckFailure == nil || put.RepairAttempts != 0 || put.Reconciliation != nil {
		t.Fatalf("run = catch-up %#v, check failure %#v, repair attempts %d; want the failed check recorded as its one free attempt", put.QueueCheckCatchUp, put.CheckFailure, put.RepairAttempts)
	}
	if !put.MakingQueueCheckCatchUp() || !catchUpNotTakenUp(put) || !owedUpdateContinuation(put) || !put.CatchingUpWithMergeQueueTarget() {
		t.Fatal("the run put back is not one the reconciling sweep hosts")
	}
	if record := r.tracker.Record(); record.Blocked || !strings.Contains(record.Notes, "gets its one attempt to bring the change up to date") || !strings.Contains(record.Notes, "not a repair attempt and not a fresh run") {
		t.Fatalf("blocked = %t, notes:\n%s\nwant the item told, not blocked", record.Blocked, record.Notes)
	}
	// The same hand-back given again changes nothing and writes the note once.
	entry, _, err := r.catchUpDriver().Promoter.entry(key, admitted.MergeQueue.EntryID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.catchUpDriver().Promoter.Repair.HandBack(context.Background(), entry, *landing.Handback); err != nil {
		t.Fatalf("HandBack() again error = %v", err)
	}
	if notes := r.tracker.Record().Notes; strings.Count(notes, "gets its one attempt to bring the change up to date") != 1 {
		t.Fatalf("notes:\n%s\nwant the catch-up said once", notes)
	}

	// What the sweep's ContinueUpdates does for it.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	rejoined, err := r.pipeline.Continue(ctx, "yoyodyne-task", admitted.RunID)
	if err != nil {
		t.Fatalf("Continue() error = %v", err)
	}
	if rejoined.Status != runstate.StatusSucceeded || rejoined.MergeQueue == nil || rejoined.MergeQueue.EntryID == admitted.MergeQueue.EntryID {
		t.Fatalf("Continue() = %#v, want the change admitted to the queue again", rejoined)
	}
	if provider.DeveloperAttempts != 2 || rejoined.RepairAttempts != 0 {
		t.Fatalf("developer attempts = %d, repair attempts = %d; want one catch-up attempt charged to nothing", provider.DeveloperAttempts, rejoined.RepairAttempts)
	}
	caught, err := r.runs.Load(admitted.RunID)
	if err != nil || caught.QueueCheckCatchUp == nil || !caught.QueueCheckCatchUp.Moved || caught.QueueCheckCatchUp.MovedOnto == "" {
		t.Fatalf("catch-up = %#v, %v; want the change recorded as moved onto the target", caught.QueueCheckCatchUp, err)
	}
	if runs, err := r.runs.Recorded(); err != nil || len(runs) != 1 {
		t.Fatalf("runs = %d, %v; want the same run, no fresh one", len(runs), err)
	}

	if pass := r.catchUpPass(t, rejoined.MergeQueue.Key()); pass.Outcome != runstate.MergeQueuePassLanded {
		t.Fatalf("Pass() = %#v, want the caught-up change landed", pass)
	}
	if got := readQueueFile(t, r.repository, "feature.txt"); got != "implemented\nfixed\n" {
		t.Fatalf("feature.txt on the target = %q, want the caught-up change", got)
	}
	if !r.tracker.Closed {
		t.Fatal("the item was not closed when the caught-up change landed")
	}
}

func TestACheckCatchUpThatStillFailsStopsForTheDevelopmentManager(t *testing.T) {
	t.Parallel()

	// The developer changes nothing, every time.
	r, _ := newCheckCatchUpRun(t, func(string) error { return nil })
	r.pipeline.Config.Execution.RepairAttemptsBeforeReplan = 1
	admitted := r.run(t)
	landOnTarget(t, r.repository, "target.txt")
	if pass := r.catchUpPass(t, admitted.MergeQueue.Key()); pass.Outcome != runstate.MergeQueuePassHandedBack {
		t.Fatalf("Pass() = %#v, want the change handed back", pass)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	outcome, _ := r.pipeline.Continue(ctx, "yoyodyne-task", admitted.RunID)
	stopped, err := r.runs.Load(admitted.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if stopped.Status != runstate.StatusFailed || strings.TrimSpace(stopped.Blocker) == "" || stopped.CheckFailure == nil {
		t.Fatalf("run = status %q, blocker %q, check failure %#v (outcome %#v); want it stopped on its failing check", stopped.Status, stopped.Blocker, stopped.CheckFailure, outcome)
	}
	if stopped.QueueCheckCatchUp == nil || stopped.MergeQueue == nil || stopped.MergeQueue.EntryID != admitted.MergeQueue.EntryID {
		t.Fatalf("catch-up = %#v, queue admission = %#v; want the attempt recorded and nothing admitted again", stopped.QueueCheckCatchUp, stopped.MergeQueue)
	}
	if record := r.tracker.Record(); !record.Blocked {
		t.Fatal("the item was not blocked when the catch-up still failed")
	}
}

func TestASecondCheckFailureOnTheMergedCopyStopsSayingTheAttemptWasUsed(t *testing.T) {
	t.Parallel()

	r, _ := newCheckCatchUpRun(t, fixForTarget)
	admitted := r.run(t)
	landOnTarget(t, r.repository, "target.txt")
	if pass := r.catchUpPass(t, admitted.MergeQueue.Key()); pass.Outcome != runstate.MergeQueuePassHandedBack {
		t.Fatalf("Pass() = %#v, want the change handed back", pass)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	rejoined, err := r.pipeline.Continue(ctx, "yoyodyne-task", admitted.RunID)
	if err != nil || rejoined.MergeQueue == nil {
		t.Fatalf("Continue() = %#v, %v; want the change back in the queue", rejoined, err)
	}

	landOnTarget(t, r.repository, "second.txt")
	if pass := r.catchUpPass(t, rejoined.MergeQueue.Key()); pass.Outcome != runstate.MergeQueuePassHandedBack {
		t.Fatalf("Pass() = %#v, want the change handed back a second time", pass)
	}
	stopped, err := r.runs.Load(admitted.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if stopped.Status != runstate.StatusFailed || stopped.CheckFailure == nil || !strings.Contains(stopped.CheckFailure.Output, fitsTheTarget) {
		t.Fatalf("run = status %q, check failure %#v; want it stopped naming the failing check", stopped.Status, stopped.CheckFailure)
	}
	if record := r.tracker.Record(); !record.Blocked || !strings.Contains(stopped.Blocker, "already used its one attempt to bring its change up to date after a check failed") {
		t.Fatalf("blocked = %t, blocker:\n%s\nwant the item blocked, saying the attempt was used", record.Blocked, stopped.Blocker)
	}
}

// The attempt's record and the item's note name the failing tests the queue's
// reading of the check named, local and on the forge alike.
func TestACheckCatchUpNamesTheFailingTests(t *testing.T) {
	t.Parallel()

	failed := &runstate.MergeQueueFailedCheck{
		Command: "make test",
		Tests:   &checks.FailingTests{Tests: []checks.FailingTest{{Name: "TestTimings", File: "internal/beads/timing_test.go"}}},
		Output:  "--- FAIL: TestTimings",
	}
	tests := failedQueueCheckTests(failed)
	if len(tests) != 1 || tests[0] != "TestTimings (internal/beads/timing_test.go)" {
		t.Fatalf("tests = %q, want the failing test with its file", tests)
	}
	forge := failedQueueCheckTests(&runstate.MergeQueueFailedCheck{Command: "test", ForgeTests: &runstate.ForgeTestJudgment{Tests: []runstate.ForgeTest{{Name: "TestMove", Package: "internal/orchestrator"}}}})
	if len(forge) != 1 || forge[0] != "TestMove (internal/orchestrator)" {
		t.Fatalf("forge tests = %q, want the failing test with its package", forge)
	}
	entry := runstate.MergeQueueEntry{EntryID: "mqe-1", RunID: "run-1", TargetBranch: "main", Order: 72}
	handback := runstate.MergeQueueHandback{BasePassed: true, TargetBase: strings.Repeat("a", 40), FailedCheck: failed}
	notes := mergeQueueCheckCatchUpNotes(entry, handback, "make test", tests, "marker")
	for _, want := range []string{"make test, failing TestTimings (internal/beads/timing_test.go)", "as entry 72", "--- FAIL: TestTimings", "not a repair attempt and not a fresh run"} {
		if !strings.Contains(notes, want) {
			t.Errorf("notes:\n%s\nwant %q", notes, want)
		}
	}
	state := checkCatchUpState(runstate.State{RunID: "run-1", Status: runstate.StatusSucceeded, RepairAttempts: 2}, entry, handback, "make test", tests, "marker", time.Now())
	if state.QueueCheckCatchUp == nil || len(state.QueueCheckCatchUp.Tests) != 1 || state.QueueCheckCatchUp.RepairAttempts != 2 || !state.MakingQueueCheckCatchUp() {
		t.Fatalf("catch-up = %#v, want the attempt recorded with its test and the repair count it leaves alone", state.QueueCheckCatchUp)
	}
	if err := state.QueueCheckCatchUp.Validate(); err != nil {
		t.Fatalf("Validate() = %v", err)
	}
}
