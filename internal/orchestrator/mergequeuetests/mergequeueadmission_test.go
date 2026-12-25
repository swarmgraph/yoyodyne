package mergequeuetests

// The switch, end to end through a run: off, a run promotes its own change as
// it always has; on, the approved change is admitted to the queue with no
// replay of its own, the run ends holding no developer slot, and the queue
// lands a candidate it checked and had reviewed; and on while the target lands
// changes only through the forge's own queue, the change is held rather than
// merged the old way, with the repository setting that holds it named, until
// the requirement is removed or the switch is turned off.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/testharness"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func TestWithTheSwitchOffARunPromotesItsOwnChangeAndAdmitsNothing(t *testing.T) {
	t.Parallel()

	r := testharness.NewQueueRun(t, true)
	outcome := r.Run(t)
	if outcome.Status != runstate.StatusSucceeded || outcome.Integration == nil || outcome.MergeQueue != nil {
		t.Fatalf("Run() = %#v, want the change promoted by the run itself", outcome)
	}
	// It lost the race to the change that landed meanwhile, replayed onto it,
	// and was checked and reviewed again: the path the switch leaves alone.
	if outcome.IntegrationRetries != 1 {
		t.Fatalf("integration retries = %d, want the replay the switch off keeps", outcome.IntegrationRetries)
	}
	if keys, err := r.Queue.Keys(); err != nil || len(keys) != 0 {
		t.Fatalf("queues = %v, %v; want nothing admitted with the switch off", keys, err)
	}
	if !r.Tracker.Closed {
		t.Fatal("the item was not closed on the run's own landing")
	}
}

func TestWithTheSwitchOnTheQueueLandsACheckedAndReviewedCandidateWithNoReplay(t *testing.T) {
	t.Parallel()

	r := testharness.NewQueueRun(t, true)
	r.Pipeline.Config.Execution.MergeQueue = true
	base := testharness.GitLine(t, r.Repository, "rev-parse", "main")
	outcome := r.Run(t)
	if outcome.Status != runstate.StatusSucceeded || outcome.MergeQueue == nil || outcome.Integration != nil || outcome.IntegrationRetries != 0 {
		t.Fatalf("Run() = %#v, want the approved change admitted to the queue with no replay", outcome)
	}
	if testharness.ReadQueueFile(t, r.Repository, "feature.txt") != "" {
		t.Fatal("the run put its change on the target although it went to the queue")
	}
	if r.Tracker.Closed {
		t.Fatal("the item was closed on an admission, before anything landed")
	}
	state, err := r.Runs.Load(outcome.RunID)
	if err != nil || !state.AwaitingMergeQueue() || state.HoldsDeveloperSlot() || state.MergeQueue.ApprovedHead != state.HarnessCommit {
		t.Fatalf("run = %#v, %v; want it ended waiting on the queue, holding no slot, with its committed head admitted", state.MergeQueue, err)
	}
	key := outcome.MergeQueue.Key()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	pass := r.Driver().Pass(ctx, key)
	if pass.Outcome != runstate.MergeQueuePassLanded {
		t.Fatalf("Pass() = %#v, want the candidate landed", pass)
	}
	generations, err := r.Queue.Generations(key, outcome.MergeQueue.EntryID)
	if err != nil || len(generations) == 0 {
		t.Fatalf("generations = %#v, %v", generations, err)
	}
	landed := generations[len(generations)-1]
	// What landed is the target as it stood with the change merged onto it,
	// checked and reviewed as that candidate.
	if testharness.GitLine(t, r.Repository, "rev-parse", "main") != landed.Candidate || landed.TargetBase == base || landed.Review == nil || landed.Review.Decision != "approve" {
		t.Fatalf("main = %s, landed generation = %#v; want the verified candidate on the moved target", testharness.GitLine(t, r.Repository, "rev-parse", "main"), landed)
	}
	// The candidate's calls are recorded under its one entry's run, which is
	// charged them whole: a candidate of one entry lists no shares.
	if shares, err := landed.CallShares(); landed.CallsRecordedUnder != outcome.RunID || err != nil || shares != nil {
		t.Fatalf("the landed generation's calls are recorded under %q with shares %#v (%v), want under %s with none", landed.CallsRecordedUnder, shares, err, outcome.RunID)
	}
	if testharness.ReadQueueFile(t, r.Repository, "landed-meanwhile.txt") == "" || testharness.ReadQueueFile(t, r.Repository, "feature.txt") != "implemented\n" {
		t.Fatal("the target does not carry both the change and what landed meanwhile")
	}
	if settled, err := r.Runs.Load(outcome.RunID); err != nil || settled.Integration == nil || settled.Integration.TargetCommit != landed.Candidate {
		t.Fatalf("run integration = %#v, %v; want the landing recorded on the run", settled.Integration, err)
	}
	if !r.Tracker.Closed {
		t.Fatal("the item was not settled on the queue's landing")
	}
}

// A protection nobody can read holds the change in the same way, naming the
// read that failed, and is not a person's to clear unless the forge refused
// the harness's login.
func TestAProtectionThatCannotBeReadHoldsTheChangeNamingTheRead(t *testing.T) {
	t.Parallel()

	queue, err := runstate.NewMergeQueueStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	r := testharness.NewHeldQueueRun(t, queue, &testharness.FakeReports{})
	r.Unread = errors.New("gh: Server Error (HTTP 502)")
	outcome, err := r.Pipeline.Run(context.Background(), "yoyodyne-task")
	if !errors.Is(err, orchestrator.ErrMergeQueueHeld) || len(r.Forge.Merges) != 0 || outcome.MergeQueue != nil {
		t.Fatalf("Run() = %#v, %v with %d merges; want the change held", outcome, err, len(r.Forge.Merges))
	}
	if !strings.Contains(r.Tracker.BlockReason, "could not be read") || !strings.Contains(r.Tracker.BlockReason, "HTTP 502") {
		t.Fatalf("block reason = %q, want the failed read named", r.Tracker.BlockReason)
	}
	if len(r.Reports.Appended) != 1 || r.Reports.Appended[0].For != domain.RoleDevelopmentManager {
		t.Fatalf("reports = %#v, want one report for the development manager", r.Reports.Appended)
	}
	// It stays held while the protection still cannot be read.
	if pass := r.Held(t, outcome); pass.Held != 1 || pass.Resumed != 0 {
		t.Fatalf("held pass = %#v, want the change still held", pass)
	}
}

// Removing the requirement lifts the hold at the next reading: the held
// change is resumed at its promotion and admitted to the queue, charged
// nothing, and the condition's record is cleared so a later one is reported
// again.
func TestRemovingTheRequirementAdmitsTheHeldChangeAtTheNextReading(t *testing.T) {
	t.Parallel()

	queue, err := runstate.NewMergeQueueStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	r := testharness.NewHeldQueueRun(t, queue, &testharness.FakeReports{})
	outcome, err := r.Pipeline.Run(context.Background(), "yoyodyne-task")
	if !errors.Is(err, orchestrator.ErrMergeQueueHeld) {
		t.Fatalf("Run() error = %v, want the change held", err)
	}
	if pass := r.Held(t, outcome); pass.Held != 1 || pass.Resumed != 0 {
		t.Fatalf("held pass while required = %#v, want it still held", pass)
	}
	r.Required = false
	if pass := r.Held(t, outcome); pass.Held != 1 || pass.Resumed != 1 {
		t.Fatalf("held pass once the requirement is removed = %#v, want the change taken up", pass)
	}
	resumed, err := r.Runs.Load(outcome.RunID)
	if err != nil || !resumed.AwaitingMergeQueue() || resumed.IntegrationRetries != 0 || len(r.Forge.Merges) != 0 {
		t.Fatalf("run = %#v, %v with %d merges; want it admitted to the queue, unreplayed and unmerged", resumed.MergeQueue, err, len(r.Forge.Merges))
	}
	if entries, err := queue.Entries(testharness.MainQueueKey); err != nil || len(entries) != 1 || entries[0].RunID != outcome.RunID {
		t.Fatalf("entries = %#v, %v; want the held change admitted", entries, err)
	}
	if _, found, err := queue.Refusal(testharness.MainQueueKey); err != nil || found {
		t.Fatalf("Refusal() found = %t, %v; want the condition cleared", found, err)
	}
}

// A switch turned off while a change is held lifts the hold too, and the
// change is integrated the way changes integrate with the switch off.
func TestASwitchTurnedOffWhileAChangeIsHeldIntegratesItTheOldWay(t *testing.T) {
	t.Parallel()

	queue, err := runstate.NewMergeQueueStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	r := testharness.NewHeldQueueRun(t, queue, &testharness.FakeReports{})
	outcome, err := r.Pipeline.Run(context.Background(), "yoyodyne-task")
	if !errors.Is(err, orchestrator.ErrMergeQueueHeld) {
		t.Fatalf("Run() error = %v, want the change held", err)
	}
	r.Pipeline.Config.Execution.MergeQueue = false
	if pass := r.Held(t, outcome); pass.Resumed != 1 {
		t.Fatalf("held pass = %#v, want the change taken up", pass)
	}
	if len(r.Forge.Merges) != 1 {
		t.Fatalf("merges = %d, want the change merged through its pull request as with the switch off", len(r.Forge.Merges))
	}
	if entries, err := queue.Entries(testharness.MainQueueKey); err != nil || len(entries) != 0 {
		t.Fatalf("entries = %#v, %v; want nothing admitted with the switch off", entries, err)
	}
}

// overfillMergeQueue writes a queue record for main past the size limit the
// harness sets for it, as a queue that has seen many admissions comes to be,
// and returns a function that takes it away again.
func overfillMergeQueue(t *testing.T, queue *runstate.MergeQueueStore) func() {
	t.Helper()
	sum := sha256.Sum256([]byte(testharness.MainQueueKey.Repository + "\x00" + testharness.MainQueueKey.TargetBranch))
	directory := filepath.Join(queue.Root(), hex.EncodeToString(sum[:16]))
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	record := filepath.Join(directory, "queue.json")
	if err := os.WriteFile(record, bytes.Repeat([]byte(" "), 16<<20+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if room, says, err := queue.RoomForAdmission(testharness.MainQueueKey); err != nil || room {
		t.Fatalf("RoomForAdmission() = %t, %q, %v; want the overfilled record to leave no room", room, says, err)
	}
	return func() {
		if err := os.Remove(record); err != nil {
			t.Fatal(err)
		}
	}
}

// A merge queue whose own record is over the harness's size limit for it
// refuses the approved change for a reason that is not about the change: the
// stop charges no repair attempt or review round, the hold on new work leaves
// it out, and the change is held at its promotion with its approval and review
// standing. Nothing tries it again, and no AI provider is asked anything,
// while the record has no room; once it has, the next look admits the change.
func TestAMergeQueueOverItsOwnSizeLimitHoldsTheApprovedChangeUnchargedUntilItHasRoom(t *testing.T) {
	t.Parallel()

	queue, err := runstate.NewMergeQueueStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	r := testharness.NewHeldQueueRun(t, queue, &testharness.FakeReports{})
	r.Required = false
	emptied := overfillMergeQueue(t, queue)

	outcome, err := r.Pipeline.Run(context.Background(), "yoyodyne-task")
	if !errors.Is(err, runstate.ErrMergeQueueFull) {
		t.Fatalf("Run() error = %v, want the queue's own size limit named", err)
	}
	if outcome.IntegrationStop == nil || outcome.IntegrationStop.Cause != runstate.CauseMergeQueueFull || len(r.Forge.Merges) != 0 {
		t.Fatalf("integration stop = %#v with %d merges, want the change held at its promotion and nothing merged", outcome.IntegrationStop, len(r.Forge.Merges))
	}
	stopped, err := r.Runs.Load(outcome.RunID)
	if err != nil {
		t.Fatal(err)
	}
	stop, ok := stopped.CurrentStop()
	if !ok || stop.Reason != runstate.CauseMergeQueueFull.StopClass() || stop.Cause != runstate.StopCauseOutside || stop.Charged || !stop.Kept || stop.Unrecognised {
		t.Fatalf("stop = %#v (%t), want it outside the work, uncharged, with the change kept", stop, ok)
	}
	if runstate.StopKeptOutOfHoldAfter(stopped.RecordedStopClass(), stopped.Retries) == false {
		t.Fatalf("the hold on new work counts a stop of %q, want it left out", stopped.RecordedStopClass())
	}
	if !stopped.ResumableIntegration() || stopped.ReviewDecision != runstate.ReviewApprove || stopped.RepairAttempts != 0 {
		t.Fatalf("run = approved %v, resumable %t, %d repair attempts; want the approval and review standing and no repair spent",
			stopped.ReviewDecision, stopped.ResumableIntegration(), stopped.RepairAttempts)
	}
	if r.Developed != 1 {
		t.Fatalf("developer invoked %d times, want once", r.Developed)
	}

	// While the record has no room the change stays held and nothing is paid
	// for: the same refusal would end any try.
	for look := 1; look <= 2; look++ {
		if pass := r.Held(t, outcome); pass.Held != 1 || pass.Resumed != 0 || !strings.Contains(pass.Says, "no room") {
			t.Fatalf("look %d with the record full = %#v, want the change held, saying there is no room", look, pass)
		}
	}
	if again, err := r.Runs.Load(outcome.RunID); err != nil || len(again.IntegrationResumptions) != 0 || r.Developed != 1 {
		t.Fatalf("resumptions = %d, %v, developer invoked %d times; want nothing tried while the record is full", len(again.IntegrationResumptions), err, r.Developed)
	}

	// Once the record has room the next look takes the change up at its
	// promotion and admits it, with no developer invoked and nothing replayed.
	emptied()
	if pass := r.Held(t, outcome); pass.Held != 1 || pass.Resumed != 1 {
		t.Fatalf("look once the record has room = %#v, want the change taken up", pass)
	}
	resumed, err := r.Runs.Load(outcome.RunID)
	if err != nil || !resumed.AwaitingMergeQueue() || resumed.IntegrationRetries != 0 || resumed.RepairAttempts != 0 || r.Developed != 1 {
		t.Fatalf("run = %#v, %v, developer invoked %d times; want it admitted to the queue, unreplayed and uncharged", resumed.MergeQueue, err, r.Developed)
	}
	if entries, err := queue.Entries(testharness.MainQueueKey); err != nil || len(entries) != 1 || entries[0].RunID != outcome.RunID {
		t.Fatalf("entries = %#v, %v; want the held change admitted", entries, err)
	}
}
