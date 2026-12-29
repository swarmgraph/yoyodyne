package mergequeuetests

// A change the harness's merge queue hands back only because the target moved
// under it gets one of its run's attempts to catch up, end to end through a real
// run, a real queue, and a real run store: the run is put back live rather
// than stopped, a new developer session reconciles the conflict on top of the target,
// the change is checked and reviewed again and rejoins the queue by itself,
// and no repair attempt or fresh run is spent. A fourth conflict, or a
// catch-up whose result fails its checks with no repair attempts left, stops
// the run for the development manager as before, saying why.

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/testharness"
	"github.com/mason-bryant/yoyodyne/internal/review"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The attempt a conflict's hand-back caused, the review of it, and the queue's
// review of the candidate built from it each name that hand-back in the cost
// log, and nothing before it does.
func TestACatchUpAndEveryReviewAfterItNameTheHandbackThatCausedThem(t *testing.T) {
	t.Parallel()

	r, provider := testharness.NewCatchUpRun(t, testharness.ResolveBothSides)
	log := &testharness.RecordingSpendLog{}
	r.Pipeline.Spend = log
	r.Pipeline.Reviewer = review.Reviewer{Backend: provider, Model: testharness.TestReviewerModel, Spend: log}
	admitted := r.Run(t)
	key := admitted.MergeQueue.Key()
	before := len(log.Lines)
	if before != 2 {
		t.Fatalf("recorded %d lines before the conflict, want the development and its review", before)
	}
	testharness.ConflictOnTarget(t, r.Repository, "something else\n")
	if pass := r.CatchUpPass(t, key); pass.Outcome != runstate.MergeQueuePassHandedBack {
		t.Fatalf("Pass() = %#v, want the conflict handed back", pass)
	}
	landing, _, err := r.Queue.Landing(key, admitted.MergeQueue.EntryID)
	if err != nil || landing.Handback == nil || landing.Handback.Conflict == nil {
		t.Fatalf("landing = %#v, %v", landing, err)
	}
	if lines := landing.Handback.Conflict.Lines; lines == nil || *lines != 2 {
		t.Fatalf("conflict = %#v, want its two conflicting lines counted", landing.Handback.Conflict)
	}
	put, err := r.Runs.Load(admitted.RunID)
	if err != nil || len(put.ConflictHandbacks) != 1 {
		t.Fatalf("run hand-backs = %#v, %v; want one", put.ConflictHandbacks, err)
	}
	handback := put.ConflictHandbacks[0]
	if handback.ID != admitted.MergeQueue.EntryID || handback.Lines == nil || *handback.Lines != 2 || len(handback.Paths) != 1 || handback.Paths[0] != "feature.txt" {
		t.Fatalf("hand-back = %#v, want the entry, its file, and its lines", handback)
	}
	if !handback.At.Equal(landing.Handback.At) {
		t.Fatalf("hand-back at %s, want %s, when the queue found the conflict", handback.At, landing.Handback.At)
	}
	if put.Reconciliation.Handback != handback.ID || put.ReplayConflict.Handback != handback.ID {
		t.Fatalf("reconciliation %#v, conflict %#v; want the attempt to name its hand-back", put.Reconciliation, put.ReplayConflict)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if _, err := r.Pipeline.Continue(ctx, "yoyodyne-task", admitted.RunID); err != nil {
		t.Fatalf("Continue() error = %v", err)
	}
	if pass := r.CatchUpPass(t, key); pass.Outcome != runstate.MergeQueuePassLanded {
		t.Fatalf("Pass() = %#v, want the change landed", pass)
	}
	// The resolution is confined to the conflicting file, so it rejoins with
	// no review of its own and the candidate's review is its one review
	// (confinedresolution.go).
	if len(log.Lines) != before+2 {
		t.Fatalf("recorded %d lines after the conflict, want the attempt and the candidate's review", len(log.Lines)-before)
	}
	for index, line := range log.Lines {
		want, named := runstate.SpendConflictNone, ""
		if index >= before {
			want, named = runstate.SpendConflictHandback, handback.ID
		}
		if line.Conflict != want || line.ConflictHandback != named {
			t.Errorf("line %d (%s) says %q, %q; want %q, %q", index, line.Role, line.Conflict, line.ConflictHandback, want, named)
		}
	}
}

// Once the resolution fails its checks, what the repair after it costs cannot
// be told apart from the work's own repairs, and is said so.
func TestARepairAfterACatchUpIsRecordedAsUnclear(t *testing.T) {
	t.Parallel()

	r, provider := testharness.NewCatchUpRun(t, func(string) error { return nil })
	log := &testharness.RecordingSpendLog{}
	r.Pipeline.Spend = log
	r.Pipeline.Reviewer = review.Reviewer{Backend: provider, Model: testharness.TestReviewerModel, Spend: log}
	r.Pipeline.Config.Execution.RepairAttemptsBeforeReplan = 1
	admitted := r.Run(t)
	testharness.ConflictOnTarget(t, r.Repository, "something else\n")
	if pass := r.CatchUpPass(t, admitted.MergeQueue.Key()); pass.Outcome != runstate.MergeQueuePassHandedBack {
		t.Fatalf("Pass() = %#v, want the conflict handed back", pass)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	_, _ = r.Pipeline.Continue(ctx, "yoyodyne-task", admitted.RunID)
	var said []runstate.SpendConflict
	for _, line := range log.Lines {
		said = append(said, line.Conflict)
	}
	want := []runstate.SpendConflict{runstate.SpendConflictNone, runstate.SpendConflictNone, runstate.SpendConflictHandback, runstate.SpendConflictUnclear}
	if !slices.Equal(said, want) {
		t.Fatalf("lines say %v, want %v", said, want)
	}
	if last := log.Lines[len(log.Lines)-1]; last.ConflictHandback != admitted.MergeQueue.EntryID {
		t.Fatalf("the repair names %q, want the hand-back it came after", last.ConflictHandback)
	}
}

// A run gets three attempts to bring its queued change up to date, one for
// each conflict the queue hands it back for, each spending no repair attempt.
// The harness is started again between the third conflict and the fourth, and
// the fourth, read from the run's record by the new process, stops the run for
// the development manager.
func TestAFourthConflictInTheQueueStopsTheRunSayingItsCatchUpsWereUsed(t *testing.T) {
	t.Parallel()

	r, _ := testharness.NewCatchUpRun(t, testharness.ResolveBothSides)
	admitted := r.Run(t)
	key := admitted.MergeQueue.Key()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	answers := []string{"something else\n", "a second answer\n", "a third answer\n"}
	var rejoined orchestrator.Outcome
	for index, answer := range answers {
		testharness.ConflictOnTarget(t, r.Repository, answer)
		if pass := r.CatchUpPass(t, key); pass.Outcome != runstate.MergeQueuePassHandedBack {
			t.Fatalf("Pass() = %#v, want conflict %d handed back", pass, index+1)
		}
		var err error
		rejoined, err = r.Pipeline.Continue(ctx, "yoyodyne-task", admitted.RunID)
		if err != nil || rejoined.MergeQueue == nil {
			t.Fatalf("Continue() after conflict %d = %#v, %v; want the change back in the queue", index+1, rejoined, err)
		}
		key = rejoined.MergeQueue.Key()
		state, err := r.Runs.Load(admitted.RunID)
		if err != nil {
			t.Fatal(err)
		}
		used := state.Reconciliation
		if state.RepairAttempts != 0 || used == nil || used.Attempt != index+1 || used.TargetCommit == "" {
			t.Fatalf("after conflict %d: repair attempts %d, reconciliation %#v; want attempt %d naming the commit it conflicted with", index+1, state.RepairAttempts, used, index+1)
		}
		if wantHold := runstate.HoldMissedNoHold; index > 0 && used.HoldMissed != wantHold || index == 0 && used.HoldMissed != "" {
			t.Fatalf("attempt %d hold reason = %q", index+1, used.HoldMissed)
		}
	}

	// The harness starts again: a new store over the same records, and a new
	// queue driver, know only what the run's record says.
	reopened, err := runstate.NewStore(filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(r.Runs.Root())))), "yoyodyne")
	if err != nil || reopened.Root() != r.Runs.Root() {
		t.Fatalf("NewStore() = %v, %v; want the same records reopened", reopened, err)
	}
	r.Runs, r.Pipeline.Store = reopened, reopened

	testharness.ConflictOnTarget(t, r.Repository, "a fourth answer\n")
	if pass := r.CatchUpPass(t, key); pass.Outcome != runstate.MergeQueuePassHandedBack {
		t.Fatalf("Pass() = %#v, want the fourth conflict handed back", pass)
	}
	stopped, err := r.Runs.Load(admitted.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if stopped.Status != runstate.StatusFailed || strings.TrimSpace(stopped.Blocker) == "" || stopped.ReplayConflict == nil {
		t.Fatalf("run = status %q, blocker %q; want it stopped for the development manager with the conflict kept", stopped.Status, stopped.Blocker)
	}
	if stopped.ReconciliationsUsed() != runstate.MaxReconciliations || stopped.RepairAttempts != 0 {
		t.Fatalf("reconciliations %d, repair attempts %d; want three used and no repair spent", stopped.ReconciliationsUsed(), stopped.RepairAttempts)
	}
	if len(stopped.ConflictHandbacks) != 4 || stopped.ConflictHandbacks[3].ID != rejoined.MergeQueue.EntryID || stopped.ConflictSpending.Handback != rejoined.MergeQueue.EntryID {
		t.Fatalf("hand-backs = %#v, spending %#v; want the fourth recorded and charged from here", stopped.ConflictHandbacks, stopped.ConflictSpending)
	}
	if !strings.Contains(stopped.Blocker, "already used its 3 attempts to bring its change up to date") {
		t.Fatalf("blocker = %q, want it to say the catch-ups were already used", stopped.Blocker)
	}
	if record := r.Tracker.Record(); !record.Blocked {
		t.Fatal("the item was not blocked on the fourth conflict")
	}
}

func TestACatchUpThatFailsItsChecksStopsForTheDevelopmentManager(t *testing.T) {
	t.Parallel()

	// The developer leaves the conflict markers where they are, every time.
	r, _ := testharness.NewCatchUpRun(t, func(string) error { return nil })
	r.Pipeline.Config.Execution.RepairAttemptsBeforeReplan = 1
	admitted := r.Run(t)
	key := admitted.MergeQueue.Key()
	testharness.ConflictOnTarget(t, r.Repository, "something else\n")
	if pass := r.CatchUpPass(t, key); pass.Outcome != runstate.MergeQueuePassHandedBack {
		t.Fatalf("Pass() = %#v, want the conflict handed back", pass)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	outcome, _ := r.Pipeline.Continue(ctx, "yoyodyne-task", admitted.RunID)
	stopped, err := r.Runs.Load(admitted.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if stopped.Status != runstate.StatusFailed || strings.TrimSpace(stopped.Blocker) == "" || stopped.CheckFailure == nil {
		t.Fatalf("run = status %q, blocker %q, check failure %#v (outcome %#v); want it stopped on its failing check", stopped.Status, stopped.Blocker, stopped.CheckFailure, outcome)
	}
	if stopped.Reconciliation == nil || stopped.MergeQueue == nil || stopped.MergeQueue.EntryID != admitted.MergeQueue.EntryID {
		t.Fatalf("reconciliation = %#v, queue admission = %#v; want the catch-up recorded and nothing admitted again", stopped.Reconciliation, stopped.MergeQueue)
	}
	if record := r.Tracker.Record(); !record.Blocked {
		t.Fatal("the item was not blocked when the catch-up failed")
	}
}

func TestAHandedBackChangeWithNoCheckoutAndNoBranchStopsSayingTheBranchIsGone(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name string
		// recordBranchRemoved is whether the record says the branch went, or the
		// record still names it and the ref itself is missing.
		recordBranchRemoved bool
		want                string
	}{
		{name: "recorded removed", recordBranchRemoved: true, want: "the run's worktree is gone, and so is the branch it would be rebuilt from"},
		{name: "ref missing", recordBranchRemoved: false, want: "could not be rebuilt from its branch"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			r, provider := testharness.NewCatchUpRun(t, testharness.ResolveBothSides)
			admitted := r.Run(t)
			key := admitted.MergeQueue.Key()
			cleared := r.ClearCheckout(t, admitted.RunID, true)
			if !test.recordBranchRemoved {
				cleared.BranchRemoved = false
				cleared.BranchSweptAt = nil
				if err := r.Runs.Save(cleared); err != nil {
					t.Fatal(err)
				}
			}
			testharness.ConflictOnTarget(t, r.Repository, "something else\n")

			if pass := r.CatchUpPass(t, key); pass.Outcome != runstate.MergeQueuePassHandedBack {
				t.Fatalf("Pass() = %#v, want the conflicting change handed back", pass)
			}
			stopped, err := r.Runs.Load(admitted.RunID)
			if err != nil {
				t.Fatal(err)
			}
			if stopped.Status != runstate.StatusFailed || stopped.Reconciliation != nil || provider.DeveloperAttempts != 1 {
				t.Fatalf("run = status %q, reconciliation %#v, developer attempts %d; want it stopped with no catch-up", stopped.Status, stopped.Reconciliation, provider.DeveloperAttempts)
			}
			if !strings.Contains(stopped.Blocker, test.want) {
				t.Fatalf("blocker = %q, want it to say %q", stopped.Blocker, test.want)
			}
			if record := r.Tracker.Record(); !record.Blocked || !strings.Contains(record.BlockReason, test.want) {
				t.Fatalf("blocked = %t, reason:\n%s\nwant the item blocked saying %q", record.Blocked, record.BlockReason, test.want)
			}
		})
	}
}
