package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// endedUnrecorded reports a continuation the pipeline returned from without
// taking the run up: an outcome, returned without an error, that names no run.
// Pipeline.Continue does that when it turns the item away before adopting the
// run — the item now waits on unfinished work, or a directive pauses it — and
// in that case nothing is written to the run, so the record still says it is
// owed the same continuation and the next sweep hands it over again.
//
// The operator's pause and the intake hold are not counted. Each is a hold a
// person placed and lifts, the run is meant to wait it out, and nothing about
// the run is wrong while it does.
func endedUnrecorded(outcome *Outcome) bool {
	if outcome == nil || outcome.RunID != "" || outcome.Retirement != nil {
		return false
	}
	return outcome.PausedByOperator == nil && outcome.PausedByIntake == nil
}

// describeUnrecordedEnding says what a continuation that took nothing up came
// to, in words the run's record, the item and the development manager read.
func describeUnrecordedEnding(outcome Outcome) string {
	switch {
	case outcome.PausedByDependency != nil:
		return "the item now waits on unfinished work (" + strings.Join(outcome.PausedByDependency.Blockers, ", ") + "), so the continuation turned it away before taking the run up"
	case outcome.PausedByDirective != nil:
		return "an unresolved directive pauses the item, so the continuation turned it away before taking the run up"
	case outcome.Paused:
		return "the continuation paused the item before taking the run up"
	default:
		return "the continuation returned without taking the run up"
	}
}

// settleUnrecordedUpdate records one continuation of a run's update that came
// back without the pipeline taking the run up, and stops the run once
// runstate.MaxUnrecordedContinuations of them have come back in a row.
//
// Before this, such a run was handed to its pipeline again by every sweep,
// each time with the same answer and nothing written, while it still counted
// as in flight: it held its item, and the race guard kept ready work that
// shared its files waiting behind a run nothing was working on. Counting the
// endings on the run's own record is what lets one sweep see what the sweeps
// before it saw, and the stop is the same one the sweep gives a run whose
// process vanished (settleVanished): the item blocked with the reason, the run
// terminal, its branch and worktree left exactly as they are, and the
// stoppage docketed for the development manager.
//
// It writes under the run's lease. A run something else has taken up since, or
// that no longer owes the continuation, is left as it stands.
func (r Reconciler) settleUnrecordedUpdate(ctx context.Context, result *UpdateContinuation) {
	says := describeUnrecordedEnding(*result.Outcome)
	state, lease, err := r.Store.AdoptRun(ctx, result.RunID)
	switch {
	case errors.Is(err, runstate.ErrRunHeld):
		return
	case err != nil:
		result.Failure = fmt.Errorf("record the continuation of run %s that took nothing up: %w", result.RunID, err).Error()
		return
	}
	defer lease.Release()
	if !owedUpdateContinuation(state) {
		return
	}
	now := r.clock().Now().UTC()
	state, err = r.Store.Update(ctx, state.RunID, runstate.UnrecordedContinuationRecorded{Says: says, At: now})
	if err != nil {
		result.Failure = fmt.Errorf("record the continuation of run %s that took nothing up: %w", result.RunID, err).Error()
		return
	}
	row, counted := state.CurrentUnrecordedContinuations()
	if !counted {
		return
	}
	if row.Count < runstate.MaxUnrecordedContinuations {
		result.Detail = fmt.Sprintf("%s; this is %d of %d such endings in a row, after which the harness stops the run for the development manager",
			says, row.Count, runstate.MaxUnrecordedContinuations)
		return
	}
	observation, err := r.observeArtifacts(ctx, state)
	if err != nil {
		result.Failure = err.Error()
		return
	}
	reason := unrecordedStopReason(state, row)
	refusal := vanishedRefusal(&state, observation, recordedPark{since: row.Since}, now)
	refusal.Detail = singleLine(fmt.Sprintf(
		"no live process held run %s, and %d continuations of it in a row, since %s, came back without taking it up: %s",
		state.RunID, row.Count, row.Since.Format(time.RFC3339), says), runstate.MaxEnvironmentalDetailBytes)
	state.Environmental = refusal
	clearRecordedParks(&state)
	settled, err := r.abandonFor(ctx, state, observation, reason)
	if err != nil {
		result.Failure = err.Error()
		return
	}
	result.Stopped = true
	result.Detail = reason
	if settled.DocketProblem != "" {
		result.Failure = settled.DocketProblem
	}
}

// unrecordedStopReason is the sweep's account of stopping a run whose
// continuations kept coming back without taking it up. It is what the item,
// the run's record and the development manager's list all carry.
func unrecordedStopReason(state runstate.State, row runstate.UnrecordedContinuations) string {
	return fmt.Sprintf(
		"the run was recorded as running in the %s phase with no live process behind it, and the harness's sweep tried %d times in a row, from %s, to carry it on; each time the continuation came back without taking the run up (the latest: %s), so the harness stopped the run rather than try again for good. The cause was outside the work, so nothing about the change was judged, and the change was kept: the branch and worktree are left exactly as the run left them. The development manager decides what happens to it",
		nonEmpty(string(state.Phase), "unrecorded"), row.Count, row.Since.Local().Format("2006-01-02 15:04 MST"), row.Says)
}
