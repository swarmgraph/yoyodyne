//go:build darwin || dragonfly || freebsd || illumos || linux || netbsd || openbsd

package orchestrator

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// These take up a run whose developer attempt is still running after the
// process that launched it was killed, as a maintenance pass's reconcile is
// killed at its time limit while it hosts a run. The attempt leads a process
// group of its own, so it outlives its host, and nothing is reading it.

// groupStopper stands in for execution.RunProcesses, which finds a run's
// processes by its identifier and the files its launches were handed. The
// provider the killed harness left holds its launch's file, so the stopper ends
// its group when asked with that file named, as the real one would find and end
// it, and leaves every other process on the machine alone.
type groupStopper struct {
	mu       sync.Mutex
	group    int
	hold     string
	requests []execution.RunProcessesRequest
}

func (s *groupStopper) Stop(_ context.Context, request execution.RunProcessesRequest) []execution.LeftProcess {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = append(s.requests, request)
	for _, hold := range request.Holds {
		if strings.HasSuffix(hold, s.hold) && syscall.Kill(-s.group, 0) == nil {
			_ = syscall.Kill(-s.group, syscall.SIGKILL)
			for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
				if errors.Is(syscall.Kill(-s.group, 0), syscall.ESRCH) {
					return nil
				}
			}
			return []execution.LeftProcess{{PID: s.group, Why: "it did not stop"}}
		}
	}
	return nil
}

// A developer attempt still running when its run is taken up again, launched by
// a process that no longer holds the run, is ended by the harness rather than
// waited for: the restarted harness ends it and everything it started, settles
// it as interrupted, says so on the run, and launches the next attempt of the
// same operation without a wait, keeping the change the attempt had begun.
func TestAnAttemptLeftRunningByAProcessThatLetGoOfItsRunIsEndedAndTheRunGoesOn(t *testing.T) {
	t.Parallel()
	repository, worktreeRoot, store := restartableFixture(t)
	release := filepath.Join(t.TempDir(), "release")
	config := interruptedLaunch{
		Mode: interruptOnPrimary, Repository: repository, WorktreeRoot: worktreeRoot,
		StoreBase: stateRootOf(store.Root()), StateRoot: t.TempDir(), Release: release,
	}
	t.Cleanup(func() { _ = os.WriteFile(release, nil, 0o600) })

	killed := killedInLaunch(t, config, store)
	interrupted := interruptedAttempt(t, developerOperations(killed.Routing)[0])
	if syscall.Kill(interrupted.Execution.PID, 0) != nil {
		t.Fatalf("the provider process %d did not outlive the harness", interrupted.Execution.PID)
	}
	before := spentOf(t, killed)

	tracker := routedTracker()
	tracker.Item.Status, tracker.Claimed = "in_progress", true
	var atLaunch []runstate.State
	claude := restartedProvider(t, domain.BackendClaudeCode, store, &atLaunch)
	codex := restartedProvider(t, domain.BackendCodex, store, &atLaunch)
	clock := &pausingClock{now: afterKilled(killed)}
	clock.onSleep = func() {
		if len(atLaunch) == 0 {
			t.Errorf("the restarted harness waited before its launch, rather than ending the attempt nobody was supervising")
		}
	}
	restarted := waiting(routedPipeline(t, repository, worktreeRoot, store, tracker, claude, codex, interruptedLaunchSlots()), clock, 6*time.Hour, time.Minute)
	restarted.StateRoot = config.StateRoot
	stopper := &groupStopper{group: interrupted.Execution.ProcessGroup, hold: interrupted.Execution.Hold}
	restarted.RunProcesses = stopper

	outcome, err := restarted.Run(context.Background(), tracker.Item.ID)
	if err != nil {
		t.Fatalf("restarted Run() error = %v", err)
	}
	if outcome.RunID != killed.RunID || outcome.Integration == nil || !tracker.Closed {
		t.Fatalf("outcome = %#v, want the run taken up and landed", outcome)
	}
	if _, err := os.Stat(release); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("the provider was let go by the test, so nothing shows the harness ended it")
	}
	if !errors.Is(syscall.Kill(interrupted.Execution.PID, 0), syscall.ESRCH) {
		t.Fatalf("the provider process %d the killed harness left is still running", interrupted.Execution.PID)
	}
	if len(stopper.requests) == 0 || stopper.requests[0].RunID != killed.RunID {
		t.Fatalf("stop requests = %#v, want the run's processes stopped first of all", stopper.requests)
	}
	if len(codex.developerRequests()) != 0 || len(claude.developerRequests()) != 1 {
		t.Fatalf("restarted invocations: claude %d, codex %d; want one launch on the primary", len(claude.developerRequests()), len(codex.developerRequests()))
	}
	assertSettledBeforeLaunch(t, atLaunch, before, interrupted.ID, runstate.EndpointPrimary)
	events, err := os.ReadFile(filepath.Join(store.Root(), killed.RunID+".events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(events), "the process that started it no longer holds the run") {
		t.Fatalf("the run's events do not say why the harness ended the attempt:\n%s", events)
	}
}

// A decided repair whose run still has an earlier attempt running that the
// harness cannot end stops without launching anything beside it, and the stop
// spends nothing: it is recorded as stopped by something outside the work, of
// which nothing ran, and the repair the development manager granted is given
// back rather than recorded as carried out.
func TestARepairRefusedForAnAttemptStillRunningSpendsNoAttempt(t *testing.T) {
	t.Parallel()
	repository, worktreeRoot, store := restartableFixture(t)
	release := filepath.Join(t.TempDir(), "release")
	config := interruptedLaunch{
		Mode: interruptOnPrimary, Repository: repository, WorktreeRoot: worktreeRoot,
		StoreBase: stateRootOf(store.Root()), StateRoot: t.TempDir(), Release: release,
	}
	t.Cleanup(func() { _ = os.WriteFile(release, nil, 0o600) })

	killed := killedInLaunch(t, config, store)
	interrupted := interruptedAttempt(t, developerOperations(killed.Routing)[0])
	if syscall.Kill(interrupted.Execution.PID, 0) != nil {
		t.Fatalf("the provider process %d did not outlive the harness", interrupted.Execution.PID)
	}
	decideRepair(t, store, killed)

	tracker := routedTracker()
	tracker.Item.Status, tracker.Claimed = "in_progress", true
	var atLaunch []runstate.State
	claude := restartedProvider(t, domain.BackendClaudeCode, store, &atLaunch)
	codex := restartedProvider(t, domain.BackendCodex, store, &atLaunch)
	clock := &pausingClock{now: afterKilled(killed).Add(time.Minute)}
	restarted := waiting(routedPipeline(t, repository, worktreeRoot, store, tracker, claude, codex, interruptedLaunchSlots()), clock, 6*time.Hour, time.Minute)
	restarted.StateRoot = config.StateRoot
	// A stopper that ends nothing: the process cannot be stopped from here.
	restarted.RunProcesses = &recordingStopper{}

	outcome, _ := restarted.Run(context.Background(), tracker.Item.ID)
	if launched := len(claude.developerRequests()) + len(codex.developerRequests()); launched != 0 {
		t.Fatalf("the restarted harness launched %d attempt(s) beside the one still running", launched)
	}
	stopped, err := store.Load(killed.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if stopped.Status.InFlight() || !strings.Contains(stopped.Failure, "may still be running, so no other attempt is started beside it") {
		t.Fatalf("run = status %s failure %q, want it stopped saying an earlier attempt may still be running", stopped.Status, stopped.Failure)
	}
	refusal := stopped.Environmental
	if refusal == nil || refusal.Cause != runstate.CauseEarlierAttemptRunning || !refusal.NothingRan || !refusal.Refused {
		t.Fatalf("environmental refusal = %#v (outcome %#v), want the stop recorded as outside the work, with nothing of the round run", refusal, outcome.Environmental)
	}
	if stopped.StopClass != runstate.CauseEarlierAttemptRunning.StopClass() {
		t.Fatalf("stop class = %q, want %q", stopped.StopClass, runstate.CauseEarlierAttemptRunning.StopClass())
	}
	last := stopped.RepairContinuations[len(stopped.RepairContinuations)-1]
	if !last.Returned || !refusal.GrantReturned || stopped.CarriedOutRepairAttempts() != 0 {
		t.Fatalf("repair continuation = %#v, carried out %d; want the granted repair given back and none of it spent", last, stopped.CarriedOutRepairAttempts())
	}
}

// decideRepair records on the killed harness's run that the development
// manager decided a repair of it, granting one attempt, as the harness puts a
// run back for a repair continuation: the attempt is counted before any
// developer is invoked, so the round asks for a new operation and the one the
// killed harness left is superseded.
func decideRepair(t *testing.T, store *runstate.Store, killed runstate.State) {
	t.Helper()
	decided := killed
	decided.RepairAttempts = killed.RepairAttempts + 1
	decided.RepairContinuations = append(decided.RepairContinuations, runstate.RepairContinuation{
		GrantedAttempts: 1, Reason: "the development manager decided a repair of the stopped run", ContinuedAt: afterKilled(killed), DispatchPending: true,
	})
	if err := store.Save(decided); err != nil {
		t.Fatalf("Save() of the decided repair: %v", err)
	}
}

// The incident's own path: a decided repair is taken up while the attempt the
// killed harness launched is still running. The harness ends that attempt
// rather than waiting for it, settles the operation it belonged to, and
// launches the repair's attempt at once, under a new operation, so the repair
// the development manager decided is carried out rather than given back.
func TestADecidedRepairEndsTheAttemptLeftRunningAndStarts(t *testing.T) {
	t.Parallel()
	repository, worktreeRoot, store := restartableFixture(t)
	release := filepath.Join(t.TempDir(), "release")
	config := interruptedLaunch{
		Mode: interruptOnPrimary, Repository: repository, WorktreeRoot: worktreeRoot,
		StoreBase: stateRootOf(store.Root()), StateRoot: t.TempDir(), Release: release,
	}
	t.Cleanup(func() { _ = os.WriteFile(release, nil, 0o600) })

	killed := killedInLaunch(t, config, store)
	left := developerOperations(killed.Routing)[0]
	interrupted := interruptedAttempt(t, left)
	if syscall.Kill(interrupted.Execution.PID, 0) != nil {
		t.Fatalf("the provider process %d did not outlive the harness", interrupted.Execution.PID)
	}
	decideRepair(t, store, killed)

	tracker := routedTracker()
	tracker.Item.Status, tracker.Claimed = "in_progress", true
	var atLaunch []runstate.State
	claude := restartedProvider(t, domain.BackendClaudeCode, store, &atLaunch)
	codex := restartedProvider(t, domain.BackendCodex, store, &atLaunch)
	clock := &pausingClock{now: afterKilled(killed).Add(time.Minute)}
	clock.onSleep = func() {
		if len(atLaunch) == 0 {
			t.Errorf("the repair waited before its launch, rather than ending the attempt nobody was supervising")
		}
	}
	restarted := waiting(routedPipeline(t, repository, worktreeRoot, store, tracker, claude, codex, interruptedLaunchSlots()), clock, 6*time.Hour, time.Minute)
	restarted.StateRoot = config.StateRoot
	restarted.RunProcesses = &groupStopper{group: interrupted.Execution.ProcessGroup, hold: interrupted.Execution.Hold}

	outcome, err := restarted.Run(context.Background(), tracker.Item.ID)
	if err != nil {
		t.Fatalf("restarted Run() error = %v", err)
	}
	if _, err := os.Stat(release); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("the provider was let go by the test, so nothing shows the harness ended it")
	}
	if !errors.Is(syscall.Kill(interrupted.Execution.PID, 0), syscall.ESRCH) {
		t.Fatalf("the provider process %d the killed harness left is still running", interrupted.Execution.PID)
	}
	if len(atLaunch) != 1 || len(codex.developerRequests()) != 0 || len(claude.developerRequests()) != 1 {
		t.Fatalf("restarted invocations: claude %d, codex %d; want the repair's one launch on the primary", len(claude.developerRequests()), len(codex.developerRequests()))
	}
	// At the repair's launch the operation the killed harness left is settled,
	// its attempt ended as interrupted, and the repair runs under a new one.
	atRepair := atLaunch[0]
	settled, _ := atRepair.Routing.Operation(left.ID)
	if settled == nil || settled.Completed == nil || settled.Reconciling != nil {
		t.Fatalf("the operation the killed harness left = %#v at the repair's launch, want it settled and closed", settled)
	}
	for _, attempt := range settled.Attempts {
		if attempt.ID == interrupted.ID && (attempt.Ended == nil || attempt.Ended.Classification != runstate.InterruptedClassification) {
			t.Fatalf("the attempt left running = %#v, want it ended as interrupted", attempt)
		}
	}
	operations := developerOperations(atRepair.Routing)
	repair := operations[len(operations)-1]
	if repair.ID == left.ID || repair.Kind != runstate.OperationRepair || repair.Findings != "repair-attempt-1" {
		t.Fatalf("operation at the repair's launch = %#v, want a new repair operation for repair attempt 1", repair)
	}
	if outcome.RunID != killed.RunID {
		t.Fatalf("outcome = %#v, want the killed run carried on", outcome)
	}
	carried, err := store.Load(killed.RunID)
	if err != nil {
		t.Fatal(err)
	}
	last := carried.RepairContinuations[len(carried.RepairContinuations)-1]
	if last.Returned || carried.CarriedOutRepairAttempts() != 1 || (carried.Environmental != nil && carried.Environmental.Cause == runstate.CauseEarlierAttemptRunning) {
		t.Fatalf("repair continuation = %#v, carried out %d, refusal %#v; want the decided repair carried out and nothing given back",
			last, carried.CarriedOutRepairAttempts(), carried.Environmental)
	}
}
