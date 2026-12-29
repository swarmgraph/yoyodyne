package orchestrator

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// endedForProcesses is a provider whose first sessions of one role are ended by
// the harness for the processes their run held. Each is told of as the process
// runner tells of it, and ends looking like a provider whose connection dropped,
// which is what it must not be taken for.
type endedForProcesses struct {
	backend.Backend
	role  domain.AgentRole
	times int
	why   execution.StopEnding
	asked int
	limit int
}

func (e *endedForProcesses) Run(ctx context.Context, request backend.RunRequest) (backend.RunResult, error) {
	result, err := e.Backend.Run(ctx, request)
	if err != nil || request.Role != e.role {
		return result, err
	}
	e.asked++
	if request.Watch != nil {
		e.limit = request.Watch.Limit
	}
	if e.asked > e.times || request.Watch == nil {
		return result, nil
	}
	stop := execution.ProcessStop{
		At: time.Now().UTC(), Whose: string(request.Role), Command: "make test", Held: 1412, RunHeld: 1430, Limit: 1333, UserTotal: 9000,
		Programs: []execution.ProgramCount{{Name: "git", Count: 1377}}, Ended: e.why,
	}
	request.Watch.Stopped(stop)
	result.IsError, result.FinalText = true, ""
	result.TransientFailure = &backend.TransientFailure{Detail: "the connection was lost"}
	result.Process.Status, result.Process.EndedForProcesses = execution.ProcessFailed, true
	result.Process.Stops = []execution.ProcessStop{stop}
	return result, nil
}

const stoppedWords = "it held 1,412 processes and one run may hold 1,333. The command was: make test. Most of its processes were git (1,377)."

func TestASessionEndedForItsProcessesIsHandedBackAndNotStartedAgainAsADroppedOne(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		why  execution.StopEnding
		says string
	}{
		"the third time it passed the limit": {execution.EndedThirdTime, "This was the third time in one session, so the harness ended the session."},
		"a Codex session":                    {execution.EndedNotTold, "The harness ended the session to say so."},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			tracker := newOutcomeTracker()
			provider := orchestratortest.RoleBackend(writeFeature, approveVerdict)
			ending := &endedForProcesses{Backend: provider, role: domain.RoleDeveloper, times: 1, why: test.why}
			pipeline, store := newAutomaticPipeline(t, pipelineRepository(t), tracker, ending, []string{"exit 0"})
			limit := 900
			pipeline.Config.Execution.RunProcessLimit = &limit

			outcome, err := pipeline.Run(context.Background(), tracker.Item.ID)
			if err != nil || outcome.Status != runstate.StatusSucceeded {
				t.Fatalf("Run() = %#v, %v, want the change repaired and landed", outcome, err)
			}
			if outcome.RepairAttempts != 1 || outcome.TransientRelaunches != 0 {
				t.Fatalf("%d repair attempts and %d relaunches, want one repair and no relaunch", outcome.RepairAttempts, outcome.TransientRelaunches)
			}
			if ending.limit != 900 {
				t.Fatalf("the session was watched with a limit of %d, want the configured 900", ending.limit)
			}
			requests := provider.RequestsForRole(domain.RoleDeveloper)
			if len(requests) != 2 {
				t.Fatalf("the developer was invoked %d times, want the ended session and its repair", len(requests))
			}
			if requests[1].SessionID != provider.DeveloperSession {
				t.Fatalf("the repair ran in session %q, want the one that did the work", requests[1].SessionID)
			}
			for _, want := range []string{"The harness ended your last session", "This is repair attempt 1 of", stoppedWords, test.says} {
				if !strings.Contains(requests[1].Prompt, want) {
					t.Errorf("the repair prompt does not say %q", want)
				}
			}
			state, err := store.Load(outcome.RunID)
			if err != nil {
				t.Fatal(err)
			}
			if len(state.ProcessStops) != 1 || state.ProcessStops[0].Number != 1 || !state.ProcessStops[0].HandedBack || state.ProcessStopOwed() != nil {
				t.Fatalf("stops on the record = %+v, want the one, handed back", state.ProcessStops)
			}
		})
	}
}

// With no attempt left the run ends as it does for a failing check, with the
// words as the reason.
func TestAnEndedSessionWithNoRepairLeftStopsTheRunWithTheWords(t *testing.T) {
	t.Parallel()

	tracker := newOutcomeTracker()
	provider := orchestratortest.RoleBackend(writeFeature, approveVerdict)
	ending := &endedForProcesses{Backend: provider, role: domain.RoleDeveloper, times: 100, why: execution.EndedStillOver}
	pipeline, _ := newAutomaticPipeline(t, pipelineRepository(t), tracker, ending, []string{"exit 0"})
	pipeline.Config.Execution.RepairAttemptsBeforeReplan = 1

	outcome, err := pipeline.Run(context.Background(), tracker.Item.ID)
	if err == nil || !strings.Contains(err.Error(), stoppedWords) {
		t.Fatalf("Run() error = %v, want the words", err)
	}
	if outcome.StopClass != runstate.StopRepairBudget || ending.asked != 2 {
		t.Fatalf("stopped as %q after %d sessions, want the repair budget spent after two", outcome.StopClass, ending.asked)
	}
}

// A process that stopped between the end of the session and its hand-back
// leaves the stop on the record, and the run taken up again hands it back
// before it asks the developer for anything.
func TestAnEndedSessionIsHandedBackAfterARestart(t *testing.T) {
	t.Parallel()

	run := &activeRun{state: runstate.State{ProcessStops: runstate.WithProcessStop(nil, execution.ProcessStop{
		At: time.Now(), Whose: "developer", Command: "make test", Held: 1412, RunHeld: 1430, Limit: 1333, Ended: execution.EndedNotTold,
	})}}
	failing, owed := run.endedSessionFailure()
	if !owed || !strings.Contains(failing.Error(), "it held 1,412 processes") || failing.result.Command != endedSessionCommand {
		t.Fatalf("failure = %+v, owed %t", failing, owed)
	}
	if _, again := run.endedSessionFailure(); again {
		t.Fatal("the same stop was handed back twice")
	}
}

func TestAReviewEndedForItsProcessesIsAskedForOnceMore(t *testing.T) {
	t.Parallel()

	for _, times := range []int{1, 2} {
		tracker := newOutcomeTracker()
		provider := orchestratortest.RoleBackend(writeFeature, approveVerdict)
		ending := &endedForProcesses{Backend: provider, role: domain.RoleReviewer, times: times, why: execution.EndedThirdTime}
		pipeline, store := newAutomaticPipeline(t, pipelineRepository(t), tracker, ending, []string{"exit 0"})
		outcome, err := pipeline.Run(context.Background(), tracker.Item.ID)
		if ending.asked != 2 || outcome.TransientRelaunches != 0 || outcome.RepairAttempts != 0 {
			t.Fatalf("%d ended: the reviewer was asked %d times with %d relaunches and %d repairs", times, ending.asked, outcome.TransientRelaunches, outcome.RepairAttempts)
		}
		if times == 1 && (err != nil || outcome.Status != runstate.StatusSucceeded) {
			t.Fatalf("Run() = %#v, %v, want the second review taken", outcome, err)
		}
		if times == 2 && (err == nil || outcome.StopClass != runstate.StopReviewAccount) {
			t.Fatalf("Run() = %v, stopped as %q, want it stopped as a review that gave no verdict", err, outcome.StopClass)
		}
		state, err := store.Load(outcome.RunID)
		if err != nil || len(state.ProcessStops) != times || state.ProcessStopOwed() != nil {
			t.Fatalf("stops on the record = %+v, %v, want %d and none owed to the developer", state.ProcessStops, err, times)
		}
	}
}

// stoppingChecks runs a check and, the first time, says the harness stopped it
// for its processes.
type stoppingChecks struct {
	execution.ProcessRunner
	stopped bool
}

func (s *stoppingChecks) Run(ctx context.Context, command execution.Command, observer execution.OutputObserver) (execution.ProcessResult, error) {
	result, err := s.ProcessRunner.Run(ctx, command, observer)
	if err != nil || s.stopped || command.Watch == nil {
		return result, err
	}
	s.stopped = true
	stop := execution.ProcessStop{
		At: time.Now().UTC(), Whose: command.Watch.Whose, Command: command.Watch.Text, Held: 1412, RunHeld: 1412, Limit: 1333, UserTotal: 3900, Ended: execution.EndedWithIt,
	}
	command.Watch.Stopped(stop)
	result.Status, result.Stops, result.EndedForProcesses = execution.ProcessFailed, []execution.ProcessStop{stop}, true
	return result, nil
}

// The machine is short and the check's own output says a program could not be
// started, which by themselves are the machine's failure: the harness stopped
// the check, so it is the change's.
func TestACheckTheHarnessStoppedGoesBackToTheDeveloper(t *testing.T) {
	t.Parallel()

	tracker := newOutcomeTracker()
	provider := orchestratortest.RoleBackend(writeFeature, approveVerdict)
	pipeline, store := newAutomaticPipeline(t, pipelineRepository(t), tracker, provider, []string{"echo 'fork: Resource temporarily unavailable'"})
	pipeline.Checks = checks.Runner{Process: &stoppingChecks{ProcessRunner: execution.OSProcessRunner{}}, Machine: alwaysShort{}}

	outcome, err := pipeline.Run(context.Background(), tracker.Item.ID)
	if err != nil || outcome.RepairAttempts != 1 {
		t.Fatalf("Run() = %#v, %v, want one repair and then the change landed", outcome, err)
	}
	repair := provider.RequestsForRole(domain.RoleDeveloper)[1].Prompt
	if !strings.Contains(repair, "The harness stopped this check, because it held 1,412 processes and one run may hold 1,333.") {
		t.Fatalf("the repair prompt does not say why the check was stopped:\n%s", repair)
	}
	state, err := store.Load(outcome.RunID)
	if err != nil || len(state.ProcessStops) != 1 || state.ProcessStops[0].Whose != execution.StoppedCheck || len(state.MachineWaits) != 0 {
		t.Fatalf("stops = %+v, waits = %+v, %v, want the stop recorded and no wait for the machine", state.ProcessStops, state.MachineWaits, err)
	}
}

type alwaysShort struct{}

func (alwaysShort) Read(execution.CheckProcesses) execution.MachineReading {
	return execution.MachineReading{Processes: 3900, ProcessLimit: 4000, Held: 12}
}

// What a stop could not end is named on the run as the ordinary stop names it.
func TestWhatAStopCouldNotEndIsNamedOnTheRun(t *testing.T) {
	t.Parallel()

	run := &activeRun{unstopped: []execution.LeftProcess{{PID: 7, Command: "git"}, {PID: 8, Command: "git"}}}
	left := run.withUnstopped([]execution.LeftProcess{{PID: 7, Command: "git", Why: "found again"}})
	if len(left) != 2 || left[0].Why != "found again" || left[1].PID != 8 || run.unstopped != nil {
		t.Fatalf("left = %+v, still held %+v", left, run.unstopped)
	}
}
