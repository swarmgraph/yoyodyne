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

// continuationTried is one continuation a maintenance pass handed to a run's
// pipeline, as the shared limit on continuations reads it (boundContinuation).
type continuationTried struct {
	RunID string
	// Seen is the run's UpdatedAt as the pass first read it, before the pass
	// wrote anything of its own to the run.
	Seen time.Time
	// Tried says what the pass was trying to do for the run, in words: "carry
	// it on after its usage limit's wait passed", and the like.
	Tried string
	// Owed reports whether the run still owes the pass's continuation, read
	// again under the run's lease.
	Owed    func(runstate.State) bool
	Outcome *Outcome
	Failure string
}

// continuationBounded is what the shared limit did about one continuation:
// nothing, where the continuation took the run up or failed; Counted with
// Detail saying so, where it came back without taking the run up; and Stopped
// with Detail giving the reason, where that ending reached the limit.
type continuationBounded struct {
	Counted bool
	Stopped bool
	Detail  string
	Failure string
}

// boundContinuation is the one limit on how often the maintenance pass may
// continue a run that gets nowhere. Every path that hands a run with no
// process to Pipeline.Continue calls it with what came back: carrying a run
// on after a usage limit's wait (ContinueWaits), bringing a queued change up
// to date with its target (ContinueUpdates), and repairing it for feedback on
// its pull request (ContinueFeedbackRepairs).
//
// A continuation that came back without taking the run up (endedUnrecorded)
// is counted on the run's own record, so a later pass, in another process,
// reads the same count; one that took the run up writes to the run, and that
// starts the count again. At runstate.MaxUnrecordedContinuations in a row the
// run is stopped the way the sweep stops a run whose process vanished
// (settleVanished): the item blocked with the reason, the run ended, its
// branch and worktree left exactly as they are, and the stop put on the
// development manager's list. Before this, such a run was handed over again
// by every pass with nothing written, while it still counted as in flight,
// held its item, and kept ready work that shared its files waiting behind it.
//
// It writes under the run's lease. A run something else holds, or that no
// longer owes the continuation, is left as it stands.
func (r Reconciler) boundContinuation(ctx context.Context, tried continuationTried) continuationBounded {
	if tried.Failure != "" || !endedUnrecorded(tried.Outcome) {
		return continuationBounded{}
	}
	says := describeUnrecordedEnding(*tried.Outcome)
	state, lease, err := r.Store.AdoptRun(ctx, tried.RunID)
	switch {
	case errors.Is(err, runstate.ErrRunHeld):
		return continuationBounded{}
	case err != nil:
		return continuationBounded{Failure: fmt.Errorf("record the continuation of run %s that took nothing up: %w", tried.RunID, err).Error()}
	}
	defer lease.Release()
	if tried.Owed != nil && !tried.Owed(state) {
		return continuationBounded{}
	}
	now := r.clock().Now().UTC()
	state, err = r.Store.Update(ctx, state.RunID, runstate.UnrecordedContinuationRecorded{Says: says, At: now, Seen: tried.Seen})
	if err != nil {
		return continuationBounded{Failure: fmt.Errorf("record the continuation of run %s that took nothing up: %w", tried.RunID, err).Error()}
	}
	row, counted := state.CurrentUnrecordedContinuations()
	if !counted {
		return continuationBounded{}
	}
	if row.Count < runstate.MaxUnrecordedContinuations {
		return continuationBounded{Counted: true, Detail: fmt.Sprintf("%s; this is %d of %d such endings in a row, after which the harness stops the run for the development manager",
			says, row.Count, runstate.MaxUnrecordedContinuations)}
	}
	observation, err := r.observeArtifacts(ctx, state)
	if err != nil {
		return continuationBounded{Counted: true, Failure: err.Error()}
	}
	reason := unrecordedStopReason(state, row, tried.Tried)
	refusal := vanishedRefusal(&state, observation, recordedPark{since: row.Since}, now)
	refusal.Detail = singleLine(fmt.Sprintf(
		"no live process held run %s, and %d continuations of it in a row, since %s, came back without taking it up: %s",
		state.RunID, row.Count, row.Since.Format(time.RFC3339), says), runstate.MaxEnvironmentalDetailBytes)
	state.Environmental = refusal
	clearRecordedParks(&state)
	settled, err := r.abandonFor(ctx, state, observation, reason)
	if err != nil {
		return continuationBounded{Counted: true, Failure: err.Error()}
	}
	return continuationBounded{Counted: true, Stopped: true, Detail: reason, Failure: settled.DocketProblem}
}

// unrecordedStopReason is the account of stopping a run whose continuations
// kept coming back without taking it up: what the pass tried, how many times,
// and what came back. It is what the item, the run's record and the
// development manager's list all carry.
func unrecordedStopReason(state runstate.State, row runstate.UnrecordedContinuations, tried string) string {
	return fmt.Sprintf(
		"the run was recorded as running in the %s phase with no live process behind it, and the harness's maintenance pass tried %d times in a row, from %s, to %s; each time the continuation came back without taking the run up (the latest: %s), so the harness stopped the run rather than try again for good. The cause was outside the work, so nothing about the change was judged, and the change was kept: the branch and worktree are left exactly as the run left them. The development manager decides what happens to it",
		nonEmpty(string(state.Phase), "unrecorded"), row.Count, row.Since.Local().Format("2006-01-02 15:04 MST"), nonEmpty(tried, "carry it on"), row.Says)
}

// apply puts what the limit did onto a path's own result: its detail where it
// counted or stopped the run, a failure where one happened, and whether it
// stopped.
func (b continuationBounded) apply(detail, failure *string, stopped *bool) {
	if b.Counted && b.Detail != "" {
		*detail = b.Detail
	}
	if b.Failure != "" {
		*failure = b.Failure
	}
	*stopped = *stopped || b.Stopped
}
