package orchestrator

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// A run's update whose continuation the pipeline keeps turning away before
// taking the run up — here because its item gained a dependency after the run
// started, which is what kept one run in flight for an evening — is counted on
// the run's record, and stopped for the development manager once
// runstate.MaxUnrecordedContinuations of those endings come in a row, with its
// branch and worktree kept. Before, every sweep handed it over again and
// recorded nothing.
func TestAnUpdateWhoseContinuationsKeepEndingUnrecordedIsStoppedForTheDevelopmentManager(t *testing.T) {
	t.Parallel()
	fixture, forge, _ := lostHostAt(t, runstate.PhaseChecking)
	sweep := fixture.sweep(t, forge, true)
	calls := 0
	sweep.Continue = func(_ context.Context, workItemID, _ string) (Outcome, error) {
		calls++
		return pauseWorkItemForDependencies(workItemID, []string{"yoyodyne-blocker"}), nil
	}

	for ending := 1; ending < runstate.MaxUnrecordedContinuations; ending++ {
		updates, err := sweep.ContinueUpdates(context.Background())
		if err != nil || len(updates) != 1 {
			t.Fatalf("sweep %d: ContinueUpdates() = %#v, %v; want the one run", ending, updates, err)
		}
		if update := updates[0]; update.Stopped || update.Failure != "" || !strings.Contains(update.Detail, "yoyodyne-blocker") {
			t.Fatalf("sweep %d: update = %#v; want the ending counted and named, and the run not yet stopped", ending, update)
		}
		record, err := fixture.store.Load(pipelineRunID)
		if err != nil {
			t.Fatal(err)
		}
		row, current := record.CurrentUnrecordedContinuations()
		if record.Status != runstate.StatusRunning || !current || row.Count != ending {
			t.Fatalf("sweep %d: status %q, row %#v (current %t); want the run still in flight with %d endings counted", ending, record.Status, row, current, ending)
		}
		if said := record.UnrecordedContinuationsSays(); !strings.Contains(said, "development manager") {
			t.Errorf("sweep %d: says %q, want the hand-back to the development manager named", ending, said)
		}
		if fixture.tracker.Record().Blocked {
			t.Fatalf("sweep %d: the item was blocked before the bound", ending)
		}
	}

	updates, err := sweep.ContinueUpdates(context.Background())
	if err != nil || len(updates) != 1 {
		t.Fatalf("ContinueUpdates() = %#v, %v; want the one run", updates, err)
	}
	if update := updates[0]; !update.Stopped || update.Failure != "" || !strings.Contains(update.Detail, "development manager decides") {
		t.Fatalf("update = %#v; want the run stopped for the development manager at the bound", update)
	}
	stopped, err := fixture.store.Load(pipelineRunID)
	if err != nil {
		t.Fatal(err)
	}
	if stopped.Status.InFlight() || stopped.Blocker == "" {
		t.Fatalf("record = status %q, blocker %q; want a stopped run that no longer counts as in flight", stopped.Status, stopped.Blocker)
	}
	if stopped.Environmental == nil || stopped.Environmental.Cause != runstate.CauseProcessVanished || !strings.Contains(stopped.Environmental.Detail, "came back without taking it up") {
		t.Errorf("stop outside the work = %#v, want it named as a run nothing was carrying on", stopped.Environmental)
	}
	if record := fixture.tracker.Record(); !record.Blocked || !strings.Contains(record.BlockReason, "tried 3 times in a row, from") {
		t.Errorf("blocked = %t; want the item handed back with the reason:\n%s", record.Blocked, record.BlockReason)
	}
	if _, err := os.Stat(stopped.WorktreePath); err != nil {
		t.Errorf("worktree %s: %v; want it kept", stopped.WorktreePath, err)
	}
	if out, err := exec.Command("git", "-C", fixture.repository, "rev-parse", "--verify", stopped.Branch).CombinedOutput(); err != nil {
		t.Errorf("branch %s: %v: %s; want it kept", stopped.Branch, err, out)
	}

	// The run is the development manager's now, so no later sweep hands it over.
	if again, err := sweep.ContinueUpdates(context.Background()); err != nil || len(again) != 0 {
		t.Errorf("ContinueUpdates() after the stop = %#v, %v; want nothing", again, err)
	}
	if calls != runstate.MaxUnrecordedContinuations {
		t.Errorf("continuations handed over = %d, want %d", calls, runstate.MaxUnrecordedContinuations)
	}
}

// A continuation that does take the run up breaks the row: the run's record
// has moved since the last ending, so an earlier ending counts towards nothing.
func TestAContinuationThatTakesTheRunUpEndsTheRowOfUnrecordedEndings(t *testing.T) {
	t.Parallel()
	fixture, forge, _ := lostHostAt(t, runstate.PhaseChecking)
	turnedAway := fixture.sweep(t, forge, true)
	turnedAway.Continue = func(_ context.Context, workItemID, _ string) (Outcome, error) {
		return pauseWorkItemForDependencies(workItemID, []string{"yoyodyne-blocker"}), nil
	}
	if updates, err := turnedAway.ContinueUpdates(context.Background()); err != nil || len(updates) != 1 || updates[0].Stopped {
		t.Fatalf("ContinueUpdates() = %#v, %v; want one ending counted", updates, err)
	}

	updates, err := fixture.sweep(t, forge, true).ContinueUpdates(context.Background())
	if err != nil || len(updates) != 1 || !updates[0].Continued || updates[0].Stopped || updates[0].Outcome == nil || updates[0].Outcome.RunID == "" {
		t.Fatalf("ContinueUpdates() = %#v, %v; want the run carried on", updates, err)
	}
	carried, err := fixture.store.Load(pipelineRunID)
	if err != nil {
		t.Fatal(err)
	}
	if _, current := carried.CurrentUnrecordedContinuations(); current || carried.UnrecordedContinuationsSays() != "" {
		t.Errorf("row = %#v; want it broken by the continuation that took the run up", carried.UnrecordedContinuations)
	}
	if carried.Blocker != "" || fixture.tracker.Record().Blocked {
		t.Errorf("blocker = %q; want nothing handed back", carried.Blocker)
	}
}

// Only a continuation that came back naming no run, on something other than a
// hold a person placed, is an unrecorded ending.
func TestOnlyAContinuationThatTookNothingUpEndsUnrecorded(t *testing.T) {
	t.Parallel()
	if !endedUnrecorded(&Outcome{WorkItemID: "a"}) {
		t.Error("an outcome naming no run was not read as an unrecorded ending")
	}
	if !endedUnrecorded(ptr(pauseWorkItemForDependencies("a", []string{"b"}))) {
		t.Error("a dependency pause before the run was taken up was not read as an unrecorded ending")
	}
	for name, outcome := range map[string]*Outcome{
		"no outcome":      nil,
		"taken up":        {RunID: "run", WorkItemID: "a"},
		"operator's hold": {WorkItemID: "a", Paused: true, PausedByOperator: &runstate.OperatorHold{}},
		"intake hold":     {WorkItemID: "a", Paused: true, PausedByIntake: &runstate.IntakeHold{}},
		"retired":         {WorkItemID: "a", Retirement: &runstate.RunRetirement{}},
	} {
		if endedUnrecorded(outcome) {
			t.Errorf("%s: read as an unrecorded ending", name)
		}
	}
}

func ptr[T any](value T) *T { return &value }

// The same limit holds on the path that carries a run on after its usage
// limit's wait has passed. That path records its own continuation on the run
// before handing it over, and the row still counts across passes, because what
// joins a row is what each pass first read of the run.
func TestAUsageLimitWaitWhoseContinuationsKeepEndingUnrecordedIsStopped(t *testing.T) {
	t.Parallel()
	repository, worktreeRoot, store := restartableFixture(t)
	tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Task", Status: "open"}}
	resetsAt := baseTime.Add(2 * time.Hour)
	limit := &backend.UsageLimit{Kind: "five_hour", ResetsAt: resetsAt}
	first := usageLimitBackend(1, limit, approveVerdict)
	firstPipeline := waiting(automatic(newSharedPipeline(t, repository, worktreeRoot, store, tracker, first, []string{"exit 0"}), first),
		&pausingClock{now: baseTime}, 6*time.Hour, time.Minute)
	paused, err := firstPipeline.Run(context.Background(), tracker.Item.ID)
	if err != nil || !paused.Paused {
		t.Fatalf("Run() error = %v, paused = %t", err, paused.Paused)
	}

	clock := &pausingClock{now: resetsAt.Add(time.Minute)}
	calls := 0
	reconciler := Reconciler{
		Tracker:   tracker,
		Worktrees: newObserver(t, repository, worktreeRoot),
		Store:     store,
		Clock:     clock,
		Continue: func(_ context.Context, workItemID, _ string) (Outcome, error) {
			calls++
			return pauseWorkItemForDependencies(workItemID, []string{"yoyodyne-blocker"}), nil
		},
	}
	for pass := 1; pass <= runstate.MaxUnrecordedContinuations; pass++ {
		continuations, err := reconciler.ContinueWaits(context.Background())
		if err != nil || len(continuations) != 1 || !continuations[0].Continued || continuations[0].Failure != "" {
			t.Fatalf("pass %d: ContinueWaits() = %#v, %v; want the run continued", pass, continuations, err)
		}
		stopped := continuations[0].Stopped
		if stopped != (pass == runstate.MaxUnrecordedContinuations) {
			t.Fatalf("pass %d: stopped = %t, detail %q", pass, stopped, continuations[0].Detail)
		}
		clock.now = clock.now.Add(sweepContinuationEntry)
	}
	settled, err := store.Load(paused.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if settled.Status.InFlight() || settled.Blocker == "" || !strings.Contains(settled.Blocker, "after its wait for") {
		t.Fatalf("record = status %q, blocker %q; want the run stopped naming what the pass tried", settled.Status, settled.Blocker)
	}
	if again, err := reconciler.ContinueWaits(context.Background()); err != nil || len(again) != 0 {
		t.Errorf("ContinueWaits() after the stop = %#v, %v; want nothing", again, err)
	}
	if calls != runstate.MaxUnrecordedContinuations {
		t.Errorf("continuations handed over = %d, want %d", calls, runstate.MaxUnrecordedContinuations)
	}
}
