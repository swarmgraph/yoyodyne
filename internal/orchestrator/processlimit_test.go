package orchestrator

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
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

// wentOn is a stop of a command in a developer's session that went on.
func wentOn() execution.ProcessStop {
	return execution.ProcessStop{
		At: time.Now().UTC(), Whose: string(domain.RoleDeveloper), Command: "make test", Held: 1412, RunHeld: 1430, Limit: 1333, UserTotal: 9000,
		Programs: []execution.ProgramCount{{Name: "git", Count: 1377}},
	}
}

// stoppingSession is a developer whose first session has a command stopped, and
// then does whatever then does before it ends.
type stoppingSession struct {
	backend.Backend
	asked int
	then  func(request backend.RunRequest, result *backend.RunResult)
}

func (s *stoppingSession) Run(ctx context.Context, request backend.RunRequest) (backend.RunResult, error) {
	result, err := s.Backend.Run(ctx, request)
	if err != nil || request.Role != domain.RoleDeveloper {
		return result, err
	}
	s.asked++
	if s.asked == 1 {
		request.Watch.Stopped(wentOn())
		if s.then != nil {
			s.then(request, &result)
		}
	}
	return result, nil
}

// The check reads the stop from the record the watch names, and the harness's
// mark, made when it sees the refusal, lets the next command run.
func TestADeveloperWhoseSessionWentOnIsToldAtTheirNextCommand(t *testing.T) {
	t.Parallel()

	tracker := newOutcomeTracker()
	provider := orchestratortest.RoleBackend(writeFeature, approveVerdict)
	session := &stoppingSession{Backend: provider}
	session.then = func(request backend.RunRequest, _ *backend.RunResult) {
		stop, err := runstate.UntoldStopIn(request.Watch.Record)
		if err != nil || stop == nil || stop.Number != 1 || !strings.Contains(stop.Refusal(), stoppedWords) {
			t.Errorf("the check before the next command reads %+v, %v, want the stop", stop, err)
		}
		if ending := request.Watch.Told(1, false); ending != nil {
			t.Errorf("the session was ended with %+v", ending)
		}
		if stop, err := runstate.UntoldStopIn(request.Watch.Record); err != nil || stop != nil {
			t.Errorf("the check before the command after it reads %+v, %v, want nothing", stop, err)
		}
		// The mark was saved, so a refusal that crossed it ends nothing.
		if ending := request.Watch.Told(1, true); ending != nil {
			t.Errorf("the session was ended with %+v though it is recorded as told", ending)
		}
	}
	pipeline, store := newAutomaticPipeline(t, pipelineRepository(t), tracker, session, []string{"exit 0"})
	outcome, err := pipeline.Run(context.Background(), tracker.Item.ID)
	if err != nil || outcome.RepairAttempts != 0 {
		t.Fatalf("Run() = %#v, %v, want the change landed with no repair", outcome, err)
	}
	state, err := store.Load(outcome.RunID)
	if err != nil || len(state.ProcessStops) != 1 || state.ProcessStops[0].ToTell || state.ProcessStops[0].ToldAt == nil {
		t.Fatalf("stops = %+v, %v, want the one, with when the developer was told", state.ProcessStops, err)
	}
}

// unmarkable is a store that cannot save that a developer was told.
type unmarkable struct{ *runstate.Store }

func (s unmarkable) Update(ctx context.Context, runID string, update runstate.RunUpdate) (runstate.State, error) {
	if _, marks := update.(runstate.ProcessStopsTold); marks {
		return runstate.State{}, errors.New("the disk is full")
	}
	return s.Store.Update(ctx, runID, update)
}

func TestASessionWhoseMarkCannotBeSavedIsEndedAndHandedBack(t *testing.T) {
	t.Parallel()

	tracker := newOutcomeTracker()
	provider := orchestratortest.RoleBackend(writeFeature, approveVerdict)
	session := &stoppingSession{Backend: provider}
	session.then = func(request backend.RunRequest, result *backend.RunResult) {
		if ending := request.Watch.Told(1, false); ending != nil {
			t.Errorf("the session was ended at its first refusal with %+v", ending)
		}
		ending := request.Watch.Told(1, true)
		if ending == nil {
			t.Fatal("the session goes on being refused")
		}
		result.IsError, result.FinalText = true, ""
		result.Process.Status, result.Process.EndedForProcesses, result.Process.Stops = execution.ProcessFailed, true, []execution.ProcessStop{*ending}
	}
	pipeline, store := newAutomaticPipeline(t, pipelineRepository(t), tracker, session, []string{"exit 0"})
	pipeline.Store = unmarkable{store}
	outcome, err := pipeline.Run(context.Background(), tracker.Item.ID)
	if err != nil || outcome.RepairAttempts != 1 || outcome.TransientRelaunches != 0 {
		t.Fatalf("Run() = %#v, %v, want one repair and then the change landed", outcome, err)
	}
	requests := provider.RequestsForRole(domain.RoleDeveloper)
	if len(requests) != 2 || strings.Count(requests[1].Prompt, stoppedWords) != 1 || !strings.Contains(requests[1].Prompt, "could not record that it had") {
		t.Fatalf("%d sessions, want the ended one and a repair that says why once", len(requests))
	}
	state, err := store.Load(outcome.RunID)
	if err != nil || len(state.ProcessStops) != 1 || state.ProcessStops[0].Ended != execution.EndedToldUnsaved || !state.ProcessStops[0].HandedBack {
		t.Fatalf("stops = %+v, %v, want the one, handed back", state.ProcessStops, err)
	}
}

// A session that ended before it was told has the words at the top of the run's
// next prompt, and only that one. An attempt the provider refused did not reach
// the developer, so it does not count.
func TestAStopASessionWasNotToldOfOpensTheNextPromptOnce(t *testing.T) {
	t.Parallel()

	tracker := newOutcomeTracker()
	provider := orchestratortest.RoleBackend(writeFeature, repairVerdict, repairVerdict, approveVerdict)
	session := &stoppingSession{Backend: provider}
	pipeline, store := newAutomaticPipeline(t, pipelineRepository(t), tracker, session, []string{"exit 0"})
	outcome, err := pipeline.Run(context.Background(), tracker.Item.ID)
	if err != nil || outcome.Status != runstate.StatusSucceeded {
		t.Fatalf("Run() = %#v, %v", outcome, err)
	}
	requests := provider.RequestsForRole(domain.RoleDeveloper)
	if len(requests) != 3 {
		t.Fatalf("the developer was invoked %d times, want 3", len(requests))
	}
	if !strings.HasPrefix(requests[1].Prompt, "# What the harness stopped in your last session") || strings.Count(requests[1].Prompt, stoppedWords) != 1 {
		t.Fatalf("the next prompt does not open with the words:\n%.400s", requests[1].Prompt)
	}
	if strings.Contains(requests[0].Prompt+requests[2].Prompt, stoppedWords) {
		t.Fatal("the words are in another prompt too")
	}
	state, err := store.Load(outcome.RunID)
	if err != nil || len(state.UntoldStops()) != 0 || state.ProcessStops[0].ToldAt == nil {
		t.Fatalf("stops = %+v, %v, want it told", state.ProcessStops, err)
	}
}

// A prompt the developer never answered, because the attempt failed first, may
// not have reached them, so the next one says it again.
func TestAStopIsStillToBeToldAfterAPromptThatReachedNobody(t *testing.T) {
	t.Parallel()

	run := &activeRun{state: runstate.State{RunID: "run-x", ProcessStops: runstate.WithProcessStop(nil, wentOn())}}
	run.pipeline = Pipeline{Store: unmarkable{}}
	prompt, told := run.openWithUntoldStops("the work")
	if !strings.HasSuffix(prompt, "\n\nthe work") || len(told) != 1 || len(run.state.UntoldStops()) != 0 {
		t.Fatalf("prompt = %q, told = %v, stops = %+v", prompt, told, run.state.ProcessStops)
	}
	run.markStops(told, time.Time{})
	if again, _ := run.openWithUntoldStops("the work"); again != prompt {
		t.Fatalf("the next prompt is %q, want the words again", again)
	}
}

// The harness restarts between the stop and the developer's next command: the
// stop is in the record the next process loads, and it tells the developer.
func TestAStopIsStillToldAfterTheHarnessRestarts(t *testing.T) {
	t.Parallel()

	repository, worktreeRoot, store := restartableFixture(t)
	tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Task", Status: "open"}}
	first := orchestratortest.RoleBackend(writeFeature, approveVerdict)
	ctx, restart := context.WithCancelCause(context.Background())
	defer restart(nil)
	session := &stoppingSession{Backend: first, then: func(_ backend.RunRequest, result *backend.RunResult) {
		restart(RedeployDrain{At: time.Now(), Bound: 15 * time.Minute, SessionID: "watch-before"})
		result.IsError, result.FinalText, result.Process.Status = true, "", execution.ProcessCancelled
	}}
	paused, err := automatic(newSharedPipeline(t, repository, worktreeRoot, store, tracker, session, []string{"exit 0"}), session).Run(ctx, tracker.Item.ID)
	if err != nil || !paused.Paused {
		t.Fatalf("Run() = %#v, %v, want it stopped for the restart", paused, err)
	}
	stored, err := store.Load(paused.RunID)
	if err != nil || len(stored.UntoldStops()) != 1 {
		t.Fatalf("stops after the restart = %+v, %v, want one still to be told", stored.ProcessStops, err)
	}

	second := orchestratortest.RoleBackend(writeFeature, approveVerdict)
	outcome, err := automatic(newSharedPipeline(t, repository, worktreeRoot, store, tracker, second, []string{"exit 0"}), second).Run(context.Background(), tracker.Item.ID)
	if err != nil || outcome.RunID != paused.RunID {
		t.Fatalf("resumed Run() = %#v, %v", outcome, err)
	}
	requests := second.RequestsForRole(domain.RoleDeveloper)
	if len(requests) == 0 || strings.Count(requests[0].Prompt, stoppedWords) != 1 {
		t.Fatalf("%d sessions after the restart, want the first told of the stop", len(requests))
	}
}
