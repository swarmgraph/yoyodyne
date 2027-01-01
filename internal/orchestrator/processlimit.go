package orchestrator

// One run may not use up the machine's processes. The count and the stop are
// internal/execution's (runwatch.go); this file asks for them for every
// developer and reviewer session and every check of a run, records each stop on
// the run, and hands a developer's session the harness ended back to its
// developer (docs/designs/stopping-a-runaway-command.md).
//
// An ended session takes the route a refused push does (pushrefusal.go): the
// stop is on the run's record, the attempt's change is committed, and the
// round's checks hand it back first (endedSessionFailure in checkRoundChecks),
// so the repair loop charges one repair attempt for it and a spent budget ends
// the run as a failing check does, with the same words as the reason. It never
// spends a relaunch, because no connection was lost. A check that was stopped
// needs none of this: it has failed, and is handed back as any failing check is.
//
// A developer whose session went on is told at its next shell command, which
// the harness's check before it refuses with the words (`yoyo goals guard`).
// The check only reads the run's record; toldOfStop marks it here, when the
// session's output shows the refusal. One whose session ended first is told at
// the top of the run's next prompt (openWithUntoldStops).

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// watchProcesses is the watch a session or a check of this run is started with.
func (a *activeRun) watchProcesses() *execution.ProcessWatch {
	watch := &execution.ProcessWatch{RunID: a.state.RunID, Limit: a.pipeline.Config.Execution.RunProcesses(), Stopped: a.recordProcessStop, Told: a.toldOfStop}
	if store, ok := a.pipeline.Store.(interface {
		RecordPath(runID string) (string, error)
	}); ok {
		// Without the path the check says nothing, and the next prompt does.
		watch.Record, _ = store.RecordPath(a.state.RunID)
	}
	return watch
}

// recordProcessStop puts a stop on the run's record as it happens, through the
// record's own narrow update. One that could not be saved is kept on this
// process's copy, and goes with the run's next save.
func (a *activeRun) recordProcessStop(stop execution.ProcessStop) {
	a.unstopped = append(a.unstopped, stop.Left...)
	a.updateStops(runstate.ProcessStopRecorded{Stop: stop, At: a.pipeline.clock().Now()}, runstate.WithProcessStop(a.state.ProcessStops, stop))
}

// updateStops makes a narrow update to the run's stops. stops is what they
// become on this process's copy where the update could not be saved.
func (a *activeRun) updateStops(update runstate.RunUpdate, stops []execution.ProcessStop) {
	held := a.state.Revision
	written, err := a.pipeline.Store.Update(context.Background(), a.state.RunID, update)
	switch {
	case err != nil, written.Revision == held:
		a.state.ProcessStops = stops
	case written.Revision == held+1:
		a.state.ProcessStops, a.state.Revision, a.state.UpdatedAt = written.ProcessStops, written.Revision, written.UpdatedAt
	default:
		a.state = written
	}
}

// markStops marks the numbered stops told at that time, or still to be told
// where it is zero.
func (a *activeRun) markStops(numbers []int, at time.Time) {
	update := runstate.ProcessStopsTold{Numbers: numbers, At: at}
	stops, _ := update.Mark(a.state.ProcessStops)
	a.updateStops(update, stops)
}

// toldOfStop marks a stop the developer's session was just told of, in place of
// a shell command. Where the session is refused for the same stop again, and
// the record still says it was not told, the mark could not be saved: the
// session is ended with the stop it returns, and handed back as any the harness
// ended, so that its commands are not refused without end.
func (a *activeRun) toldOfStop(number int, again bool) *execution.ProcessStop {
	if !again {
		a.markStops([]int{number}, a.pipeline.clock().Now())
		return nil
	}
	if stored, err := a.pipeline.Store.Load(a.state.RunID); err == nil {
		if !slices.ContainsFunc(stored.UntoldStops(), func(stop execution.ProcessStop) bool { return stop.Number == number }) {
			return nil
		}
	}
	stops := slices.Clone(a.state.ProcessStops)
	for index := range stops {
		if stops[index].Number == number {
			stops[index].Ended = execution.EndedToldUnsaved
			a.state.ProcessStops = stops
			ended := stops[index]
			return &ended
		}
	}
	return nil
}

// openWithUntoldStops puts what was stopped in a session that ended before its
// developer was told at the top of the prompt, and marks it told on this
// process's copy, which the caller saves before it sends the prompt. A stop
// that ended the session is marked without its words, which the hand-back the
// prompt carries already has. It returns the stops it marked, for a prompt that
// turns out never to have reached the developer.
func (a *activeRun) openWithUntoldStops(prompt string) (string, []int) {
	var words strings.Builder
	var numbers []int
	for _, stop := range a.state.UntoldStops() {
		numbers = append(numbers, stop.Number)
		if !stop.EndedTheSession() {
			words.WriteString(stop.Describe() + "\n\n")
		}
	}
	a.state.ProcessStops, _ = runstate.ProcessStopsTold{Numbers: numbers, At: a.pipeline.clock().Now()}.Mark(a.state.ProcessStops)
	if words.Len() == 0 {
		return prompt, numbers
	}
	return "# What the harness stopped in your last session\n\nThat session ended before it could be told this.\n\n" + words.String() + prompt, numbers
}

// withUnstopped is what the ordinary stop left running, with what a stop over
// the process limit could not end beside it: such a process may show only the
// group it was in, which the ordinary stop does not read.
func (a *activeRun) withUnstopped(left []execution.LeftProcess) []execution.LeftProcess {
	for _, process := range a.unstopped {
		found := false
		for _, one := range left {
			found = found || one.PID == process.PID
		}
		if !found {
			left = append(left, process)
		}
	}
	a.unstopped = nil
	return left
}

// endedSessionCommand is what an ended session is named as where a failed
// check's command would be.
const endedSessionCommand = "the developer's session"

// finishEndedSession closes a developer attempt the harness ended, and reports
// whether it was one. Its change is already committed, and the session is kept
// for the repair to go on in.
func (a *activeRun) finishEndedSession(ctx context.Context, route *developerRoute, result backend.RunResult, sessionID string) (bool, error) {
	if _, ended := result.Process.EndingStop(); !ended {
		return false, nil
	}
	a.carrySession(result.SessionID, sessionID)
	a.state.LastSequence = max(a.state.LastSequence, result.LastEvent)
	return true, a.completeDeveloperOperation(ctx, route, "the harness ended its session, because its run held too many processes")
}

// endedSessionFailure is a session the harness ended as a failed check, the
// first time it is asked for. It is marked handed back here and saved with the
// repair attempt the loop spends on it, so a process that stops before then
// hands it back again.
func (a *activeRun) endedSessionFailure() (checkFailure, bool) {
	stop := a.state.ProcessStopOwed()
	if stop == nil {
		return checkFailure{}, false
	}
	stop.HandedBack = true
	return checkFailure{result: checks.Result{
		Command:       endedSessionCommand,
		Process:       execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: -1, Stops: []execution.ProcessStop{*stop}, EndedForProcesses: true},
		FailureOutput: stop.Describe(),
	}}, true
}

// errEndedSession is a session the harness ended in a run that has no repair to
// hand it back through.
func (a *activeRun) errEndedSession() error {
	if stop := a.state.ProcessStopOwed(); stop != nil {
		return stoppedBy(runstate.StopChecks, errors.New(stop.Describe()))
	}
	return nil
}

// processStopSays is the words for a failure that was the harness stopping a
// check or a session for the processes it held, and empty for any other.
func processStopSays(failure checkFailure) string {
	if stop, ended := failure.result.Process.EndingStop(); ended {
		return stop.Describe()
	}
	return ""
}

// endedSessionRepairOpening is how the repair prompt opens for a session the
// harness ended.
func endedSessionRepairOpening(attempt, limit int) string {
	return fmt.Sprintf("The harness ended your last session after this run held more processes than one run may on this machine. This is repair attempt %d of %d. The change already in your worktree is as you left it and is committed: continue it instead of starting over.\n\n", attempt, limit)
}
