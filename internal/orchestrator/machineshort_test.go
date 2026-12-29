package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// fedMachine is a machine whose readings a test feeds: short while a check's
// output is judged, and short at each look a wait ends in until looks have been
// made. It fills nothing.
type fedMachine struct {
	mu sync.Mutex
	// held is how many processes the check held, of 3900.
	held int
	// shortLooks is how many looks find the machine still short; negative is
	// every one.
	shortLooks int
	looks      int
	trials     int
	slept      []time.Duration
}

func (m *fedMachine) Read(of execution.CheckProcesses) execution.MachineReading {
	m.mu.Lock()
	defer m.mu.Unlock()
	short := execution.MachineReading{Processes: 3900, ProcessLimit: 4000, Held: m.held}
	if of.RunID != "" {
		return short
	}
	m.looks++
	if m.shortLooks < 0 || m.looks <= m.shortLooks {
		return short
	}
	return execution.MachineReading{Processes: 400, ProcessLimit: 4000}
}

func (m *fedMachine) TrialStart(context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.trials++
	return nil
}

func (m *fedMachine) sleep(ctx context.Context, duration time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.slept = append(m.slept, duration)
	return ctx.Err()
}

// Now is the machine's own clock, which only its sleeps move.
func (m *fedMachine) Now() time.Time {
	m.mu.Lock()
	defer m.mu.Unlock()
	return time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC).Add(m.sleptLocked())
}

func (m *fedMachine) sleptLocked() time.Duration {
	var total time.Duration
	for _, slept := range m.slept {
		total += slept
	}
	return total
}

func (m *fedMachine) trialStarts() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.trials
}

// onMachine gives a pipeline the fed machine for its checks and its waits.
func onMachine(pipeline *Pipeline, machine *fedMachine) {
	pipeline.Checks = checks.Runner{Process: execution.OSProcessRunner{}, Machine: machine}
	pipeline.Machine, pipeline.Sleep = machine, machine.sleep
}

// failsForTheMachine is a check that names a failing test and says a program
// could not be started the first times it runs, and passes after that.
func failsForTheMachine(t *testing.T, times int, line string) string {
	t.Helper()
	count := filepath.Join(t.TempDir(), "runs")
	return fmt.Sprintf(`echo run >> %q; if [ "$(wc -l < %q)" -le %d ]; then echo '--- FAIL: TestGit (0.00s)'; echo '%s'; exit 1; fi`, count, count, times, line)
}

func TestACheckTheMachineFailedRunsAgainOnTheSameChangeAndSpendsNothing(t *testing.T) {
	t.Parallel()

	for _, line := range []string{"fork/exec /usr/bin/git: resource temporarily unavailable", "/bin/sh: fork: Resource temporarily unavailable"} {
		t.Run(line, func(t *testing.T) {
			t.Parallel()

			tracker := newOutcomeTracker()
			provider := orchestratortest.RoleBackend(writeFeature, approveVerdict)
			after := "test -f feature.txt"
			pipeline, store := newAutomaticPipeline(t, pipelineRepository(t), tracker, provider, []string{failsForTheMachine(t, 1, line), after})
			machine := &fedMachine{shortLooks: 1}
			onMachine(&pipeline, machine)

			outcome, err := pipeline.Run(context.Background(), tracker.Item.ID)
			if err != nil || outcome.Integration == nil || outcome.RepairAttempts != 0 {
				t.Fatalf("Run() = %#v, %v; want the change landed with no repair", outcome, err)
			}
			if developers := len(provider.RequestsForRole(domain.RoleDeveloper)); developers != 1 {
				t.Fatalf("developer invocations = %d, want nothing asked of the developer again", developers)
			}
			state, err := store.Load(outcome.RunID)
			if err != nil {
				t.Fatal(err)
			}
			if len(state.MachineWaits) != 1 || state.MachineWaits[0].Reruns != 1 || state.MachineWaits[0].WaitedSeconds != 13 || state.MachineWaits[0].Waiting() ||
				!strings.Contains(state.MachineWaits[0].Output, "TestGit") {
				t.Fatalf("machine waits = %#v, want one rerun after waits of 5 and 8 seconds with the failure kept", state.MachineWaits)
			}
			if len(state.ChecksPassed.Commands) != 2 || state.ChecksPassed.Commands[1] != after {
				t.Fatalf("checks passed = %#v, want the check after it run too", state.ChecksPassed)
			}
			if machine.trialStarts() != 1 {
				t.Fatalf("%d trial starts, want one", machine.trialStarts())
			}
		})
	}
}

func TestACheckThatFilledTheMachineIsHandedBackWithTheNumberItHeld(t *testing.T) {
	t.Parallel()

	tracker := newOutcomeTracker()
	provider := orchestratortest.RoleBackend(writeFeature, approveVerdict)
	pipeline, _ := newAutomaticPipeline(t, pipelineRepository(t), tracker, provider, []string{failsForTheMachine(t, 1, "fork: Resource temporarily unavailable")})
	onMachine(&pipeline, &fedMachine{held: 3000})

	outcome, err := pipeline.Run(context.Background(), tracker.Item.ID)
	if err != nil || outcome.RepairAttempts != 1 {
		t.Fatalf("Run() = %#v, %v; want one repair spent", outcome, err)
	}
	if prompt := provider.RequestsForRole(domain.RoleDeveloper)[1].Prompt; !strings.Contains(prompt, "held 3000 of the 3900 processes") {
		t.Fatalf("repair prompt does not say how many processes the check held:\n%s", prompt)
	}
}

func TestARunStopsWithItsChangeKeptWhereTheMachineNeverHasRoom(t *testing.T) {
	t.Parallel()

	tracker := newOutcomeTracker()
	provider := orchestratortest.RoleBackend(writeFeature, approveVerdict)
	pipeline, store := newAutomaticPipeline(t, pipelineRepository(t), tracker, provider, []string{"true", failsForTheMachine(t, 9, "fork: Resource temporarily unavailable")})
	machine := &fedMachine{shortLooks: -1}
	onMachine(&pipeline, machine)
	docket := newStoreDocket(t)
	pipeline.Docket = docketerOverStore(docket, store, pipeline.Config)

	outcome, err := pipeline.Run(context.Background(), tracker.Item.ID)
	if err == nil || !strings.Contains(err.Error(), "the machine could not start programs") {
		t.Fatalf("Run() error = %v, want the stop to name the machine", err)
	}
	if outcome.Integration != nil || !tracker.Blocked || len(provider.RequestsForRole(domain.RoleReviewer)) != 0 {
		t.Fatalf("outcome = %#v, blocked %t; want no review, nothing landed, and the item blocked", outcome, tracker.Blocked)
	}
	assertSavedStopClass(t, store, outcome.RunID, runstate.CauseMachineCouldNotStart.StopClass())
	state, err := store.Load(outcome.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if len(state.MachineWaits) != 1 || state.MachineWaits[0].Waited() != runstate.MaxMachineWait || state.MachineWaits[0].Reruns != 0 || machine.trialStarts() != 0 {
		t.Fatalf("machine waits = %#v with %d trial starts, want 15 minutes and no rerun", state.MachineWaits, machine.trialStarts())
	}
	if state.RepairAttempts != 0 || state.ChecksPassed != nil || state.CheckFailure != nil || state.Environmental == nil || !state.Environmental.Refused {
		t.Fatalf("state = repairs %d, passed %#v, failure %#v, environmental %#v; want nothing spent", state.RepairAttempts, state.ChecksPassed, state.CheckFailure, state.Environmental)
	}
	if content := gitLine(t, outcome.WorktreePath, "status", "--porcelain"); content == "" && state.HarnessCommit == "" {
		t.Fatal("the change was not kept")
	}
	if len(docket.Entries()) != 1 {
		t.Fatalf("docket = %#v, want the stop in front of the development manager", docket.Entries())
	}
}

func machineFailed(command string) checks.Result {
	failed := failedCheckNaming(command, alphaTest)
	failed.MachineShort = &checks.MachineShortage{Line: "fork: Resource temporarily unavailable"}
	return failed
}

// waitingFixture is rerunFixture on a fed machine.
func waitingFixture(machine *fedMachine, answers ...scriptedAnswer) (*activeRun, *scriptedChecks, checks.Request, []checks.Result) {
	a, runner, _, request, stage := rerunFixture(answers...)
	a.pipeline.Machine, a.pipeline.Sleep, a.pipeline.Clock = machine, machine.sleep, machine
	return a, runner, request, stage
}

func answer(results ...checks.Result) scriptedAnswer { return scriptedAnswer{results: results} }

func TestACheckTheMachineFailsIsRunAgainThreeTimesAndNoMore(t *testing.T) {
	t.Parallel()

	failed := answer(machineFailed("make fmtcheck"))
	a, runner, request, _ := waitingFixture(&fedMachine{}, failed, failed, failed, failed, failed)
	results, _, err := a.pipeline.runChecks(context.Background(), request, nil, a.machineLedger(context.Background()))
	var short machineCouldNotStart
	if !errors.As(err, &short) || len(results) != 1 {
		t.Fatalf("runChecks() = %#v, %v; want the machine's stop", results, err)
	}
	if len(runner.requests) != 4 || short.wait.Reruns != 3 || !strings.Contains(err.Error(), "run again 3 times") {
		t.Fatalf("asked %d times, wait %#v, error %q; want the first run and three more", len(runner.requests), short.wait, err)
	}
}

// The waits are really slept, whole, on a clock only the sleeps move: 15 minutes
// with a look at the machine after each, and nothing run meanwhile.
func TestTheWaitsForTheMachineAreSleptWholeAndStopAtFifteenMinutes(t *testing.T) {
	t.Parallel()

	machine := &fedMachine{shortLooks: -1}
	a, runner, request, _ := waitingFixture(machine, answer(machineFailed("make fmtcheck")))
	began := machine.Now()
	_, _, err := a.pipeline.runChecks(context.Background(), request, nil, a.machineLedger(context.Background()))
	var short machineCouldNotStart
	if !errors.As(err, &short) || !short.wait.Waiting() {
		t.Fatalf("runChecks() error = %v, want the machine's stop with a look still due", err)
	}
	if slept := machine.Now().Sub(began); slept != runstate.MaxMachineWait || machine.looks != 19 || len(runner.requests) != 1 {
		t.Fatalf("slept %s with %d looks and %d runs, want 15 minutes, 19 looks and the one run", slept, machine.looks, len(runner.requests))
	}
}

// A session that ends during a wait leaves it on the record, and the one that
// comes back finishes it, with what was spent kept, before the check runs.
func TestARestartDuringAWaitComesBackToWhatWasSpent(t *testing.T) {
	t.Parallel()

	machine := &fedMachine{shortLooks: 2}
	a, runner, request, _ := waitingFixture(machine, answer(machineFailed("make fmtcheck")),
		answer(passedCheck("make fmtcheck"), passedCheck("make test"), passedCheck("make vet")))
	ctx, stop := context.WithCancel(context.Background())
	a.pipeline.Sleep = func(ctx context.Context, duration time.Duration) error {
		if machine.looks == 2 {
			stop()
		}
		return machine.sleep(ctx, duration)
	}
	results, _, err := a.pipeline.runChecks(ctx, request, nil, a.machineLedger(ctx))
	if err != nil || len(results) != 1 || !results[0].NotLaunched || !results[0].StoppedByCaller {
		t.Fatalf("runChecks() = %#v, %v; want the check stopped without being launched", results, err)
	}
	if wait := a.state.MachineWaits[0]; !wait.Waiting() || wait.WaitedSeconds != 26 || len(runner.requests) != 1 {
		t.Fatalf("wait = %#v after %d runs, want 5, 8 and 13 seconds on the record", wait, len(runner.requests))
	}
	a.pipeline.Sleep = machine.sleep
	results, _, err = a.pipeline.runChecks(context.Background(), request, nil, a.machineLedger(context.Background()))
	if err != nil || len(results) != 3 {
		t.Fatalf("runChecks() after the restart = %#v, %v; want every check run", results, err)
	}
	if wait := a.state.MachineWaits[0]; wait.Waiting() || wait.WaitedSeconds != 26 || wait.Reruns != 1 {
		t.Fatalf("wait = %#v, want nothing waited twice and one rerun spent", wait)
	}
}

// The rerun of untouched tests, and their run on the base commit, are waited
// out like any other check rather than leaving the first failure standing.
func TestARerunTheMachineFailedDoesNotLeaveTheFirstFailureStanding(t *testing.T) {
	t.Parallel()

	a, _, request, stage := waitingFixture(&fedMachine{}, answer(machineFailed("make test")), answer(passedCheck("make test")), answer(passedCheck("make vet")))
	results, _, err := a.rerunUntouched(context.Background(), request, stage, 0, []string{"feature.txt"})
	if err != nil || !stageVerdictClear(results) || len(results) != 3 {
		t.Fatalf("rerunUntouched() = %#v, %v; want the rerun waited out and the stage passed", results, err)
	}

	a, _, request, stage = waitingFixture(&fedMachine{shortLooks: -1}, answer(machineFailed("make test")))
	var short machineCouldNotStart
	if _, _, err := a.rerunUntouched(context.Background(), request, stage, 0, []string{"feature.txt"}); !errors.As(err, &short) {
		t.Fatalf("rerunUntouched() error = %v, want the machine's stop", err)
	}

	base, _, checkouts, request, stage := baseFixture(failedAgain(), answer(machineFailed("make test")))
	machine := &fedMachine{shortLooks: -1}
	base.pipeline.Machine, base.pipeline.Sleep = machine, machine.sleep
	if _, _, err := base.rerunUntouched(context.Background(), request, stage, 0, []string{"feature.txt"}); !errors.As(err, &short) {
		t.Fatalf("rerunUntouched() error = %v, want the base run's failure to be the machine's stop", err)
	}
	assertRemoved(t, checkouts)
}
