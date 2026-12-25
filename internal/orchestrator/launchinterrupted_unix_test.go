//go:build darwin || dragonfly || freebsd || illumos || linux || netbsd || openbsd

package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// These stop the harness partway through a developer launch on a slot's pair,
// by killing the process running it, and start the harness again over what it
// left. The first harness runs in a child process of the test, built from the
// same fixtures as the other routed-run tests, and kills itself with SIGKILL
// once its provider's launch is registered and marked launched and before any
// outcome is recorded: nothing it would have run on its way out runs. The test
// then runs the same item in its own process, as a restarted harness taking the
// run up again.

// launchInterruptEnv carries a child's configuration, and its absence tells
// TestInterruptedLaunchHarnessProcess it is an ordinary test with nothing to do.
const launchInterruptEnv = "YOYODYNE_TEST_INTERRUPTED_LAUNCH"

// interruptedLaunchBackstop bounds how long a provider process the test starts
// may outlive the test that should have let it go. No test waits on it.
const interruptedLaunchBackstop = 2 * time.Minute

// interruptedLaunch is what the child is told: where the repository, worktrees
// and state are, which launch to die in, and, for a provider that outlives the
// harness, the file whose appearance lets it go.
type interruptedLaunch struct {
	Mode         string `json:"mode"`
	Repository   string `json:"repository"`
	WorktreeRoot string `json:"worktree_root"`
	StoreBase    string `json:"store_base"`
	StateRoot    string `json:"state_root"`
	Release      string `json:"release,omitempty"`
}

const (
	// interruptOnPrimary dies in the first launch on the slot's primary, whose
	// provider process outlives the harness.
	interruptOnPrimary = "primary"
	// interruptOnAlternate dies in the first launch on the slot's alternate,
	// after the primary refused for its usage limit; its provider dies with it.
	interruptOnAlternate = "alternate"
	// survivingProvider is the provider process itself, which holds the
	// launch's hold until it is let go.
	survivingProvider = "provider"
)

// TestInterruptedLaunchHarnessProcess is not a test. It is the harness the tests
// below kill, or the provider process one of them leaves running.
func TestInterruptedLaunchHarnessProcess(t *testing.T) {
	raw := os.Getenv(launchInterruptEnv)
	if raw == "" {
		return
	}
	var config interruptedLaunch
	if err := json.Unmarshal([]byte(raw), &config); err != nil {
		fmt.Fprintln(os.Stderr, "config:", err)
		os.Exit(2)
	}
	if config.Mode == survivingProvider {
		for deadline := time.Now().Add(interruptedLaunchBackstop); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
			if _, err := os.Stat(config.Release); err == nil {
				break
			}
		}
		os.Exit(0)
	}
	store, err := runstate.NewStore(config.StoreBase, "yoyodyne")
	if err != nil {
		fmt.Fprintln(os.Stderr, "store:", err)
		os.Exit(2)
	}
	limit := backend.UsageLimit{Kind: "five_hour", ResetsAt: baseTime.Add(3 * time.Hour)}
	tracker := routedTracker()
	claude := newRoutedProvider(domain.BackendClaudeCode, "claude-session", limitedModels(limit, "opus"), writeRoutedFeature)
	codex := newRoutedProvider(domain.BackendCodex, "codex-session", refuseNothing, writeRoutedFeature)
	pipeline := waiting(routedPipeline(t, config.Repository, config.WorktreeRoot, store, tracker, claude, codex, interruptedLaunchSlots()),
		&pausingClock{now: baseTime}, 6*time.Hour, time.Minute)
	pipeline.StateRoot = config.StateRoot
	switch config.Mode {
	case interruptOnPrimary:
		pipeline.Backend = dyingLauncher{Backend: &orchestratortest.Backend{}, survivor: &config}
	case interruptOnAlternate:
		dying := dyingLauncher{Backend: &orchestratortest.Backend{}}
		pipeline.RecordedBackends = func(named domain.Backend) (backend.Backend, bool) {
			if named == domain.BackendCodex {
				return dying, true
			}
			return nil, false
		}
	default:
		fmt.Fprintln(os.Stderr, "unknown mode", config.Mode)
		os.Exit(2)
	}
	outcome, err := pipeline.Run(withDeveloperSlot(context.Background(), 1), tracker.Item.ID)
	fmt.Fprintf(os.Stderr, "the harness was not stopped in its launch: %#v, %v\n", outcome, err)
	os.Exit(3)
}

// interruptedLaunchSlots is one developer slot whose pair is Claude Code's Opus
// first and Codex second.
func interruptedLaunchSlots() []domain.DeveloperSlot {
	return routedSlots([2]*domain.EndpointSpec{claudeOpus, codexSol})
}

// dyingLauncher is a provider launch the harness dies inside. It registers its
// process through the launch gate, which writes the execution down and marks
// the attempt launched, writes part of the work into the worktree, and then
// kills the harness process before the command returns. With a survivor it
// first starts a provider process that holds the launch's hold, in a process
// group of its own, as a real provider does; without one the registered process
// has already exited, and the hold goes with the harness.
type dyingLauncher struct {
	*orchestratortest.Backend
	survivor *interruptedLaunch
}

func (d dyingLauncher) Run(_ context.Context, request backend.RunRequest) (backend.RunResult, error) {
	gate := request.LaunchGate
	if request.Role != domain.RoleDeveloper || gate == nil {
		return backend.RunResult{}, fmt.Errorf("the dying launcher was asked for an ungated %s invocation", request.Role)
	}
	process := execution.StartedProcess{StartedAt: time.Now()}
	if d.survivor == nil {
		exited := exec.Command("true")
		if err := exited.Run(); err != nil {
			return backend.RunResult{}, err
		}
		process.PID, process.ProcessGroup = exited.Process.Pid, exited.Process.Pid
	} else {
		config := *d.survivor
		config.Mode = survivingProvider
		encoded, err := json.Marshal(config)
		if err != nil {
			return backend.RunResult{}, err
		}
		provider := exec.Command(os.Args[0], "-test.run=^TestInterruptedLaunchHarnessProcess$")
		provider.Env = append(withoutEnv(os.Environ(), launchInterruptEnv), launchInterruptEnv+"="+string(encoded))
		provider.ExtraFiles = []*os.File{gate.Hold}
		provider.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		if err := provider.Start(); err != nil {
			return backend.RunResult{}, err
		}
		process.PID, process.ProcessGroup = provider.Process.Pid, provider.Process.Pid
	}
	if err := gate.Register(process); err != nil {
		fmt.Fprintln(os.Stderr, "register:", err)
		os.Exit(4)
	}
	if err := os.WriteFile(filepath.Join(request.WorkingDirectory, "partial.txt"), []byte("begun\n"), 0o600); err != nil {
		fmt.Fprintln(os.Stderr, "partial work:", err)
		os.Exit(4)
	}
	// Sleep rather than block until the kill lands: see crashHere in
	// internal/runstate/launch_unix_test.go for why a bare select {} can exit
	// with Go's deadlock report instead of being killed.
	for {
		_ = syscall.Kill(os.Getpid(), syscall.SIGKILL)
		time.Sleep(10 * time.Millisecond)
	}
}

func withoutEnv(environ []string, name string) []string {
	return slices.DeleteFunc(slices.Clone(environ), func(entry string) bool {
		return strings.HasPrefix(entry, name+"=")
	})
}

// killedInLaunch runs the harness in a child process until it kills itself in
// the launch the mode names, and answers the run's record as it left it.
func killedInLaunch(t *testing.T, config interruptedLaunch, store *runstate.Store) runstate.State {
	t.Helper()
	encoded, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	child := exec.Command(os.Args[0], "-test.run=^TestInterruptedLaunchHarnessProcess$")
	// The child's own temporary directories are left behind by its death, so
	// they are made where this test's are removed.
	scratch := filepath.Join(t.TempDir(), "child")
	if err := os.MkdirAll(scratch, 0o700); err != nil {
		t.Fatal(err)
	}
	child.Env = append(withoutEnv(withoutEnv(os.Environ(), launchInterruptEnv), "TMPDIR"), launchInterruptEnv+"="+string(encoded), "TMPDIR="+scratch)
	output, err := child.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		t.Fatalf("the harness child ended with %v, want it killed in its launch:\n%s", err, output)
	}
	status, ok := exit.Sys().(syscall.WaitStatus)
	if !ok || !status.Signaled() || status.Signal() != syscall.SIGKILL {
		t.Fatalf("the harness child ended with %v, want it killed in its launch:\n%s", err, output)
	}
	state, err := store.Load(pipelineRunID)
	if err != nil {
		t.Fatalf("Load() of what the killed harness left: %v\n%s", err, output)
	}
	return state
}

// afterKilled is when the restarted harness's clock starts: a minute after the
// later of now and the last write the killed harness made. The killed harness
// ran in its own process, whose clock started from that process's own start
// (baseTime is a minute before each process starts), so this test's baseTime
// can be minutes earlier than anything the child recorded when the test runs
// late in a long suite, and a restart may not record times before them.
func afterKilled(killed runstate.State) time.Time {
	latest := time.Now().UTC()
	if killed.UpdatedAt.After(latest) {
		latest = killed.UpdatedAt
	}
	return latest.Add(time.Minute).Truncate(time.Second)
}

// interruptedAttempt is the operation's one attempt that was launched and has
// no recorded ending, which is what a harness killed in its launch leaves.
func interruptedAttempt(t *testing.T, operation runstate.RoutedOperation) runstate.InvocationAttempt {
	t.Helper()
	var found []runstate.InvocationAttempt
	for _, attempt := range operation.Attempts {
		if attempt.LaunchedAt != nil && attempt.Ended == nil {
			found = append(found, attempt)
		}
	}
	if len(found) != 1 || found[0].Execution == nil {
		t.Fatalf("attempts = %#v, want exactly one launched with its execution registered and no ending", operation.Attempts)
	}
	return found[0]
}

// spentAllowances is what the run has spent that a restart must not spend
// again or give back: its repair attempts, review rounds and relaunches, its
// developer operation, and that operation's switch.
type spentAllowances struct {
	repairs, reviews, relaunches int
	operation                    string
	switchAllowance              int
	selected                     runstate.EndpointChoice
	switchID                     string
	branch, worktree, base       string
	claimedAt                    time.Time
}

func spentOf(t *testing.T, state runstate.State) spentAllowances {
	t.Helper()
	operations := developerOperations(state.Routing)
	if len(operations) != 1 {
		t.Fatalf("developer operations = %#v, want the one", operations)
	}
	spent := spentAllowances{
		repairs: state.RepairAttempts, reviews: state.ReviewRounds, relaunches: state.TransientRelaunches,
		operation: operations[0].ID, switchAllowance: operations[0].SwitchAllowance, selected: operations[0].Selected,
		branch: state.Branch, worktree: state.WorktreePath, base: state.BaseCommit,
	}
	if operations[0].Switch != nil {
		spent.switchID = operations[0].Switch.ID
	}
	if state.WorkItemClaimedAt != nil {
		spent.claimedAt = *state.WorkItemClaimedAt
	}
	return spent
}

// restartedProvider is a provider of the restarted harness. Its served attempt
// checks the killed harness's partial work is still in the worktree, and reads
// the run's record at that moment, which is after everything the restart did
// before launching.
func restartedProvider(t *testing.T, name domain.Backend, store *runstate.Store, atLaunch *[]runstate.State) *routedProvider {
	return newRoutedProvider(name, string(name)+"-restarted-session", refuseNothing, func(request backend.RunRequest) error {
		if _, err := os.Stat(filepath.Join(request.WorkingDirectory, "partial.txt")); err != nil {
			return fmt.Errorf("the killed harness's partial work is gone: %w", err)
		}
		state, err := store.Load(pipelineRunID)
		if err != nil {
			return err
		}
		*atLaunch = append(*atLaunch, state)
		return writeRoutedFeature(request)
	})
}

// A harness killed after a launch on its slot's primary began, and before the
// launch's outcome was recorded, leaves a provider process still running. The
// restarted harness settles that launch before it does anything else: it
// launches nothing while the provider may still be running, and once the
// provider has stopped it ends the attempt as interrupted and launches the next
// attempt of the same operation, on the same primary, and only that one. The
// operation, the run's change and claim, and every allowance spent stay as the
// killed harness left them.
func TestAHarnessKilledInALaunchOnThePrimarySettlesItBeforeLaunchingAgain(t *testing.T) {
	t.Parallel()
	repository, worktreeRoot, store := restartableFixture(t)
	release := filepath.Join(t.TempDir(), "release")
	config := interruptedLaunch{
		Mode: interruptOnPrimary, Repository: repository, WorktreeRoot: worktreeRoot,
		StoreBase: stateRootOf(store.Root()), StateRoot: t.TempDir(), Release: release,
	}
	// However the test ends, the provider it left is let go.
	t.Cleanup(func() { _ = os.WriteFile(release, nil, 0o600) })

	killed := killedInLaunch(t, config, store)
	operation := developerOperations(killed.Routing)[0]
	interrupted := interruptedAttempt(t, operation)
	if interrupted.Choice != runstate.EndpointPrimary || interrupted.Endpoint.Provider != domain.BackendClaudeCode || operation.Switch != nil {
		t.Fatalf("operation = %#v, want it killed in its first launch on the Claude Code primary", operation)
	}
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
	waits := 0
	clock.onSleep = func() {
		// Each wait is the restarted harness finding the provider still running.
		// Nothing has been launched beside it, and the attempt is not settled.
		waits++
		if launched := len(claude.developerRequests()) + len(codex.developerRequests()); launched != 0 {
			t.Errorf("the restarted harness launched %d attempt(s) while the interrupted provider was still running", launched)
		}
		waiting, err := store.Load(pipelineRunID)
		if err != nil {
			t.Errorf("Load() while waiting: %v", err)
			return
		}
		if attempt, _ := waiting.Routing.Operation(before.operation); attempt == nil || attempt.Reconciling == nil {
			t.Errorf("operation while waiting = %#v, want it recording what recovery waits on", attempt)
		}
		if waits == 1 {
			letProviderGo(t, release, interrupted.Execution.PID)
		}
	}
	restarted := waiting(routedPipeline(t, repository, worktreeRoot, store, tracker, claude, codex, interruptedLaunchSlots()), clock, 6*time.Hour, time.Minute)
	restarted.StateRoot = config.StateRoot

	outcome, err := restarted.Run(context.Background(), tracker.Item.ID)
	if err != nil {
		t.Fatalf("restarted Run() error = %v", err)
	}
	if outcome.RunID != killed.RunID || outcome.Integration == nil || !tracker.Closed {
		t.Fatalf("outcome = %#v, want the killed run taken up and landed", outcome)
	}
	if waits == 0 {
		t.Fatal("the restarted harness never waited on the provider the killed harness left running")
	}
	if len(codex.developerRequests()) != 0 || len(claude.developerRequests()) != 1 || claude.launches != 1 {
		t.Fatalf("restarted invocations: claude %d (%d launched), codex %d; want one launch on the primary",
			len(claude.developerRequests()), claude.launches, len(codex.developerRequests()))
	}
	if slices.Contains(tracker.Calls, "claim") {
		t.Fatalf("tracker calls = %v, want the killed harness's claim kept rather than taken again", tracker.Calls)
	}
	assertSettledBeforeLaunch(t, atLaunch, before, interrupted.ID, runstate.EndpointPrimary)

	landed, routing := loadRouting(t, store, killed.RunID)
	operations := developerOperations(routing)
	if len(operations) != 1 || operations[0].ID != before.operation || operations[0].Switch != nil || operations[0].SwitchAllowance != before.switchAllowance {
		t.Fatalf("operations = %#v, want the one operation, never switched", operations)
	}
	if landed.RepairAttempts != before.repairs || landed.TransientRelaunches != before.relaunches {
		t.Fatalf("repair attempts %d relaunches %d after landing, want %d and %d", landed.RepairAttempts, landed.TransientRelaunches, before.repairs, before.relaunches)
	}
}

// letProviderGo lets the provider process the killed harness left running go,
// and waits until it has gone.
func letProviderGo(t *testing.T, release string, pid int) {
	t.Helper()
	if err := os.WriteFile(release, nil, 0o600); err != nil {
		t.Errorf("let the provider go: %v", err)
		return
	}
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
			return
		}
	}
	t.Errorf("the provider process %d did not stop once let go", pid)
}

// A harness killed after its run moved to the slot's alternate, in the first
// launch there, is taken up on the alternate: the restarted harness ends the
// interrupted attempt and launches the next one on the alternate, makes no
// second switch and counts none, and never goes back to the primary. The
// operation, the run's change and claim, and every allowance spent stay as the
// killed harness left them.
func TestAHarnessKilledInALaunchOnTheAlternateStaysThereWithNoSecondSwitch(t *testing.T) {
	t.Parallel()
	repository, worktreeRoot, store := restartableFixture(t)
	config := interruptedLaunch{
		Mode: interruptOnAlternate, Repository: repository, WorktreeRoot: worktreeRoot,
		StoreBase: stateRootOf(store.Root()), StateRoot: t.TempDir(),
	}

	killed := killedInLaunch(t, config, store)
	operation := developerOperations(killed.Routing)[0]
	interrupted := interruptedAttempt(t, operation)
	sw := operation.Switch
	if interrupted.Choice != runstate.EndpointAlternate || interrupted.Endpoint.Provider != domain.BackendCodex ||
		sw == nil || sw.Trigger != runstate.SwitchUsageLimit || sw.DestinationAttempt != interrupted.ID || operation.SwitchAllowance != 0 {
		t.Fatalf("operation = %#v, want it killed in its first launch on the Codex alternate after one switch", operation)
	}
	before := spentOf(t, killed)

	tracker := routedTracker()
	tracker.Item.Status, tracker.Claimed = "in_progress", true
	var atLaunch []runstate.State
	claude := restartedProvider(t, domain.BackendClaudeCode, store, &atLaunch)
	codex := restartedProvider(t, domain.BackendCodex, store, &atLaunch)
	restarted := waiting(routedPipeline(t, repository, worktreeRoot, store, tracker, claude, codex, interruptedLaunchSlots()),
		&pausingClock{now: afterKilled(killed)}, 6*time.Hour, time.Minute)
	restarted.StateRoot = config.StateRoot

	outcome, err := restarted.Run(context.Background(), tracker.Item.ID)
	if err != nil {
		t.Fatalf("restarted Run() error = %v", err)
	}
	if outcome.RunID != killed.RunID || outcome.Integration == nil || !tracker.Closed {
		t.Fatalf("outcome = %#v, want the killed run taken up and landed", outcome)
	}
	if len(claude.developerRequests()) != 0 || len(codex.developerRequests()) != 1 || codex.launches != 1 {
		t.Fatalf("restarted invocations: claude %d, codex %d (%d launched); want one launch on the alternate",
			len(claude.developerRequests()), len(codex.developerRequests()), codex.launches)
	}
	if request := codex.developerRequests()[0]; request.Model != routedCodexModel || request.AccountAlias != routedCodexAlias {
		t.Fatalf("restarted request on model %q account %q, want the pinned alternate's", request.Model, request.AccountAlias)
	}
	if slices.Contains(tracker.Calls, "claim") {
		t.Fatalf("tracker calls = %v, want the killed harness's claim kept rather than taken again", tracker.Calls)
	}
	assertSettledBeforeLaunch(t, atLaunch, before, interrupted.ID, runstate.EndpointAlternate)

	landed, routing := loadRouting(t, store, killed.RunID)
	operations := developerOperations(routing)
	if len(operations) != 1 || operations[0].ID != before.operation || operations[0].Switch == nil || operations[0].Switch.ID != before.switchID ||
		operations[0].SwitchAllowance != 0 || operations[0].Selected != runstate.EndpointAlternate {
		t.Fatalf("operations = %#v, want the one operation with its one switch", operations)
	}
	if landed.RepairAttempts != before.repairs || landed.TransientRelaunches != before.relaunches {
		t.Fatalf("repair attempts %d relaunches %d after landing, want %d and %d", landed.RepairAttempts, landed.TransientRelaunches, before.repairs, before.relaunches)
	}
}

// assertSettledBeforeLaunch reads the run's record as the restarted harness's
// one launch found it. The interrupted attempt is ended as interrupted with its
// stop confirmed, and the attempt launched is a new one following it on the
// endpoint the operation was on; the operation, the change, the claim, and
// every allowance are as the killed harness left them.
func assertSettledBeforeLaunch(t *testing.T, atLaunch []runstate.State, before spentAllowances, interruptedID string, on runstate.EndpointChoice) {
	t.Helper()
	if len(atLaunch) != 1 {
		t.Fatalf("the restarted harness's provider served %d attempt(s), want one", len(atLaunch))
	}
	state := atLaunch[0]
	if after := spentOf(t, state); after != before {
		t.Fatalf("at the restarted launch the run had %+v, want what the killed harness left: %+v", after, before)
	}
	operation, _ := state.Routing.Operation(before.operation)
	// The interrupted attempt and the next; on the alternate, the primary's
	// refused attempt comes before them.
	want := 2
	if operation.Switch != nil {
		want = 3
	}
	if len(operation.Attempts) != want {
		t.Fatalf("attempts at the restarted launch = %#v, want %d: any refused before the switch, the interrupted one, and the next", operation.Attempts, want)
	}
	var settled, next runstate.InvocationAttempt
	for index, attempt := range operation.Attempts {
		if attempt.ID == interruptedID && index+1 < len(operation.Attempts) {
			settled, next = attempt, operation.Attempts[index+1]
		}
	}
	if settled.ID != interruptedID || settled.Ended == nil || settled.Ended.Classification != runstate.InterruptedClassification ||
		settled.Ended.Termination != runstate.TerminationConfirmed {
		t.Fatalf("interrupted attempt at the restarted launch = %#v, want it ended as interrupted with its stop confirmed", settled)
	}
	if next.ID == interruptedID || next.Predecessor != interruptedID || next.Choice != on || next.Execution == nil || next.Ended != nil {
		t.Fatalf("attempt launched by the restarted harness = %#v, want a new attempt after %s on the %s", next, interruptedID, on)
	}
	if operation.Reconciling != nil || operation.Completed != nil {
		t.Fatalf("operation at the restarted launch = %#v, want it open with nothing left to reconcile", operation)
	}
}

// The clean-up sweep reaching a run whose harness was killed in a launch on its
// alternate settles it as any run whose process died is settled: it keeps the
// change, records the stop, and lists the run for the development manager. It
// starts no provider, and it changes no attempt, switch, or allowance.
func TestTheSweepOverAHarnessKilledInALaunchStartsNothingAndSpendsNothing(t *testing.T) {
	t.Parallel()
	repository, worktreeRoot, store := restartableFixture(t)
	config := interruptedLaunch{
		Mode: interruptOnAlternate, Repository: repository, WorktreeRoot: worktreeRoot,
		StoreBase: stateRootOf(store.Root()), StateRoot: t.TempDir(),
	}
	killed := killedInLaunch(t, config, store)
	before := spentOf(t, killed)
	attemptsBefore := developerOperations(killed.Routing)[0].Attempts

	tracker := routedTracker()
	tracker.Item.Status, tracker.Claimed = "in_progress", true
	docket, err := runstate.NewDocketStore(stateRootOf(store.Root()), "yoyodyne")
	if err != nil {
		t.Fatalf("NewDocketStore() error = %v", err)
	}
	// The reconciler is given no provider at all: nothing it holds could start
	// one. The pipeline's configuration is the docket's only use of it.
	var unused []runstate.State
	pipeline := routedPipeline(t, repository, worktreeRoot, store, tracker,
		restartedProvider(t, domain.BackendClaudeCode, store, &unused), restartedProvider(t, domain.BackendCodex, store, &unused), interruptedLaunchSlots())
	reconciler := Reconciler{
		Tracker:   tracker,
		Worktrees: newObserver(t, repository, worktreeRoot),
		Store:     store,
		Docket:    docketerOverStore(docket, store, pipeline.Config),
	}
	results, err := reconciler.Reconcile(context.Background())
	if err != nil {
		t.Fatalf("Reconcile() error = %v", err)
	}
	if len(results) != 1 || results[0].RunID != killed.RunID || results[0].DocketProblem != "" {
		t.Fatalf("reconciliation = %#v, want the killed run settled and listed", results)
	}
	if len(unused) != 0 {
		t.Fatalf("a provider served %d attempt(s) during the sweep", len(unused))
	}

	settled, err := store.Load(killed.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if settled.Status.InFlight() || settled.WorktreeRemoved || settled.BranchRemoved {
		t.Fatalf("settled run = status %s, worktree removed %t, branch removed %t; want it stopped with its change kept",
			settled.Status, settled.WorktreeRemoved, settled.BranchRemoved)
	}
	if _, err := os.Stat(filepath.Join(settled.WorktreePath, "partial.txt")); err != nil {
		t.Fatalf("the killed harness's partial work is gone after the sweep: %v", err)
	}
	after := spentOf(t, settled)
	after.claimedAt = before.claimedAt // the claim time is not an allowance; the sweep may release the item
	if after != before {
		t.Fatalf("after the sweep the run had %+v, want what the killed harness left: %+v", after, before)
	}
	operation := developerOperations(settled.Routing)[0]
	if len(operation.Attempts) != len(attemptsBefore) {
		t.Fatalf("attempts after the sweep = %#v, want the %d the killed harness left", operation.Attempts, len(attemptsBefore))
	}
	for index, attempt := range operation.Attempts {
		if attempt.ID != attemptsBefore[index].ID {
			t.Fatalf("attempt %d after the sweep is %s, want %s", index, attempt.ID, attemptsBefore[index].ID)
		}
	}
	entries, err := docket.List()
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(entries) != 1 || entries[0].RunID != killed.RunID || entries[0].Closed != nil {
		t.Fatalf("docket = %#v, want the stopped run listed for the development manager", entries)
	}
}

// A watch session the supervisor had to kill while one of its routed runs was
// in a launch leaves that run with no record of how it is continued. The
// supervisor's stop for the forced session is recorded on it as on any run at
// its developer step, and the session that comes back continues it, settling
// the launch first: the operation, its one switch, and every allowance are
// kept, and only the alternate is launched.
func TestARoutedRunOfAForcedSessionKilledInALaunchIsGivenItsStopAndContinued(t *testing.T) {
	t.Parallel()
	repository, worktreeRoot, store := restartableFixture(t)
	config := interruptedLaunch{
		Mode: interruptOnAlternate, Repository: repository, WorktreeRoot: worktreeRoot,
		StoreBase: stateRootOf(store.Root()), StateRoot: t.TempDir(),
	}
	killed := killedInLaunch(t, config, store)
	if killed.Worker == nil {
		t.Fatalf("the killed run records no worker: %#v", killed)
	}
	before := spentOf(t, killed)
	interrupted := interruptedAttempt(t, developerOperations(killed.Routing)[0])

	at := afterKilled(killed)
	preserved, err := PreserveRunsOfForcedHost(context.Background(), store, ForcedHost{
		PID: killed.Worker.PID, StartedAt: killed.Worker.StartedAt, SessionID: "watch-session", At: at,
		Bound: 15 * time.Minute, Why: "the session did not stop when asked",
	})
	if err != nil {
		t.Fatalf("PreserveRunsOfForcedHost() error = %v", err)
	}
	if !slices.Equal(preserved.Preserved, []string{killed.RunID}) {
		t.Fatalf("preserved = %#v, want the killed routed run given its stop", preserved)
	}
	stopped, err := store.Load(killed.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if stopped.RedeployStop == nil || !stoppedForRedeployIsResumable(stopped) {
		t.Fatalf("run after the forced stop = %#v, want it carrying the stop the next session continues from", stopped.RedeployStop)
	}

	tracker := routedTracker()
	tracker.Item.Status, tracker.Claimed = "in_progress", true
	var atLaunch []runstate.State
	claude := restartedProvider(t, domain.BackendClaudeCode, store, &atLaunch)
	codex := restartedProvider(t, domain.BackendCodex, store, &atLaunch)
	restarted := waiting(routedPipeline(t, repository, worktreeRoot, store, tracker, claude, codex, interruptedLaunchSlots()),
		&pausingClock{now: at.Add(time.Minute)}, 6*time.Hour, time.Minute)
	restarted.StateRoot = config.StateRoot
	outcome, err := restarted.Run(context.Background(), tracker.Item.ID)
	if err != nil {
		t.Fatalf("restarted Run() error = %v", err)
	}
	if outcome.RunID != killed.RunID || outcome.Integration == nil || !tracker.Closed {
		t.Fatalf("outcome = %#v, want the stopped run continued and landed", outcome)
	}
	if len(claude.developerRequests()) != 0 || len(codex.developerRequests()) != 1 {
		t.Fatalf("continued invocations: claude %d, codex %d; want one launch on the alternate", len(claude.developerRequests()), len(codex.developerRequests()))
	}
	assertSettledBeforeLaunch(t, atLaunch, before, interrupted.ID, runstate.EndpointAlternate)
}
