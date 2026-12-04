package readmodel

// The scheduler moving onto a newly installed build, as an account of a quiet
// line.
//
// While it moves the scheduler starts nothing on purpose: it winds down,
// declining to pull into a free slot once its wind-down bound is less than a
// poll away, stops to restart, and the session on the new build starts
// choosing again. Every step is on the watch log — the drain on each line the
// winding-down session writes, the restart on its last — so the stall reading
// and the empty-slot line read it from there, and a move within its limit is
// neither a stall nor a problem. A move past its limit is both again, and the
// stall says the move overran.

import (
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// BuildMoveRestartGrace is how long the session on the new build may take to
// write its first line after the scheduler stops to restart. The scheduler
// re-executes itself in a moment, and the supervisor starts it from the
// deployed binary if it is not back within half a minute
// (supervise.SelfRestartGrace), so a restart not back after several of those
// is a restart that went wrong rather than one under way.
const BuildMoveRestartGrace = 5 * time.Minute

// BuildMove is the scheduler's move onto a new build as the watch log has it
// under way: winding down, or stopped to restart with no session back yet.
type BuildMove struct {
	// Since is when the scheduler began winding down for the move, and
	// Restarted when it stopped to restart, zero while it is still winding down.
	Since     time.Time
	Restarted time.Time
	// By is the move's limit: the wind-down's own bound, or the latest check it
	// says it waits out past that bound, and then BuildMoveRestartGrace for the
	// session on the new build to come up. For a session that has stopped to
	// restart it is BuildMoveRestartGrace after the stop.
	By time.Time
}

// ReadBuildMove is the move onto a new build the watch log has under way, and
// false where it has none: the latest stop marked as a restart with no line
// from another session after it, or else the drain the newest session still
// running last recorded. A session that has come back on the new build has no
// drain, and from its first line the wait for ready work is dated from its
// start (ReadyWaitingSince), which is what covers its first pulls.
func ReadBuildMove(sessions []runstate.WatchTransition) (BuildMove, bool) {
	var restart *runstate.WatchTransition
	for index := range sessions {
		transition := &sessions[index]
		if transition.State == runstate.WatchStopped && transition.Restarting && (restart == nil || transition.At.After(restart.At)) {
			restart = transition
		}
	}
	if restart != nil {
		back := false
		for _, transition := range sessions {
			if transition.SessionID != restart.SessionID && !transition.At.Before(restart.At) {
				back = true
				break
			}
		}
		if !back {
			move := BuildMove{Since: restart.At, Restarted: restart.At, By: restart.At.Add(BuildMoveRestartGrace)}
			if restart.Draining != nil {
				move.Since = restart.Draining.Since
			}
			return move, true
		}
	}
	newest := newestSession(sessions)
	if newest == "" {
		return BuildMove{}, false
	}
	var drain *runstate.WatchDrain
	var drainAt time.Time
	for _, transition := range sessions {
		if transition.SessionID != newest || transition.Draining == nil {
			continue
		}
		if drain == nil || !transition.At.Before(drainAt) {
			drain, drainAt = transition.Draining, transition.At
		}
	}
	if drain == nil {
		return BuildMove{}, false
	}
	return BuildMove{Since: drain.Since, By: drainLimit(*drain).Add(BuildMoveRestartGrace)}, true
}

// drainLimit is the latest moment a wind-down says it lasts to: its bound, or
// a check it waits out past the bound, where that runs later.
func drainLimit(drain runstate.WatchDrain) time.Time {
	limit := drain.Until
	for _, until := range []time.Time{drain.ChecksUntil, drain.QueueChecksUntil} {
		if until.After(limit) {
			limit = until
		}
	}
	return limit
}

// Standing reports a move still within its limit at now.
func (m BuildMove) Standing(now time.Time) bool {
	return now.Before(m.By)
}

// Says is the move within its limit, as what accounts for nothing starting.
func (m BuildMove) Says() string {
	if !m.Restarted.IsZero() {
		return "the scheduler stopped at " + localMoment(m.Restarted) +
			" to restart onto a newly installed build, and the session on it is to be back by " + localMoment(m.By)
	}
	return "the scheduler has been winding down to move onto a newly installed build since " + localMoment(m.Since) +
		", and starts nothing new until it is on it, which is to be by " + localMoment(m.By)
}

// Overran is the move past its limit, in the words a stall carries.
func (m BuildMove) Overran() string {
	if !m.Restarted.IsZero() {
		return "the scheduler stopped at " + localMoment(m.Restarted) +
			" to restart onto a newly installed build, was to be back by " + localMoment(m.By) +
			", and no session on the new build has written anything since"
	}
	return "the scheduler began winding down to move onto a newly installed build at " + localMoment(m.Since) +
		", was to be on it by " + localMoment(m.By) + ", and is still winding down"
}
