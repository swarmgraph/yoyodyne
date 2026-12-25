package runstate

import (
	"fmt"
	"sort"
	"time"
)

// BuildMove is one move of a watch session onto a build deployed over it, as
// the watch log records it: the session that found the deploy, when its
// restart began holding work back, when it restarted, and when the session
// that replaced it wrote its first line.
//
// What the move held is from the moment the hold that leads to the restart
// began — the session declined a start into a free seat, did not start a
// recurring pass or merge queue pass that was due, or stopped a run, and no
// later pull filled a free seat or found every seat taken before a run was
// stopped — until the session on the new build was working; and, where the restart set a merge
// queue's work aside, until that queue was working again too: until a pass on
// the new build started a candidate's checks or review, landed or handed back
// an entry, or found nothing to move. The wait before the restart, while the
// session still pulled into its free seats, is not counted, so a move that
// waited for a merge queue check holds only the restart. A session that held
// nothing back before it restarted held only the restart itself.
type BuildMove struct {
	SessionID string
	// Build is the build the session was running, and NextBuild the one the
	// session that replaced it runs, where either was recorded.
	Build     string
	NextBuild string
	// Found is when the session found the deploy, where it recorded it.
	Found time.Time
	// HeldBack is when the restart began holding work back for the move, and
	// HeldBy what began that hold, as the session recorded it. HeldFrom says
	// where HeldBack was read from.
	HeldBack time.Time
	HeldBy   DrainHold
	HeldFrom MoveHeldFrom
	// Restarted is the session's last line, and Resumed the first line of the
	// session that replaced it; zero where none has been written yet.
	Restarted time.Time
	Resumed   time.Time
	// Ended marks a session that was winding down for the move and ended
	// without recording its restart — stopped by the supervisor past its limit
	// for winding down, killed, or stopped some other way — and was replaced by
	// another session. Its move is counted all the same, from when its last
	// line says its hold began, or from that last line where it says none.
	Ended bool
	// QueuesHeld is the target branches of the merge queues whose work the
	// restart set aside, and QueuesMoving when the last of them was working
	// again on the new build; zero where one has not been yet.
	QueuesHeld   []string
	QueuesMoving time.Time
}

// MoveHeldFrom is where a move's HeldBack was read from.
type MoveHeldFrom string

const (
	// MoveHeldFromHold is the hold the session recorded on its drain.
	MoveHeldFromHold MoveHeldFrom = "hold"
	// MoveHeldFromBound is the end of the drain bound, for a drain recorded
	// before sessions marked when they held work back.
	MoveHeldFromBound MoveHeldFrom = "bound"
	// MoveHeldFromRestart is the restart itself: the session held nothing back
	// before it restarted.
	MoveHeldFromRestart MoveHeldFrom = "restart"
)

// HoldBeganSays is what began the move's hold and at what time, in this
// machine's zone, as the move's line on the factory health check says it.
func (m BuildMove) HoldBeganSays() string {
	at := m.HeldBack.Local().Format("15:04 MST")
	switch m.HeldFrom {
	case MoveHeldFromHold:
		return fmt.Sprintf("its hold began at %s, when %s", at, m.HeldBy.Says())
	case MoveHeldFromBound:
		return fmt.Sprintf("its hold is counted from %s, when its limit for winding down ran out; the session's record does not say what began it", at)
	}
	return fmt.Sprintf("nothing was held back before its restart at %s, so only the restart is counted", at)
}

// End is when the move stopped costing anything: when the session on the new
// build was working, and every merge queue the restart set aside was working
// again. Zero is a move still costing something.
func (m BuildMove) End() time.Time {
	if m.Resumed.IsZero() {
		return time.Time{}
	}
	if len(m.QueuesHeld) == 0 {
		return m.Resumed
	}
	if m.QueuesMoving.IsZero() {
		return time.Time{}
	}
	if m.QueuesMoving.After(m.Resumed) {
		return m.QueuesMoving
	}
	return m.Resumed
}

// Cost is the time the move held work back: from HeldBack to End, or to now
// for a move that has not ended.
func (m BuildMove) Cost(now time.Time) time.Duration {
	end := m.End()
	if end.IsZero() {
		end = now
	}
	if end.Before(m.HeldBack) {
		return 0
	}
	return end.Sub(m.HeldBack)
}

// BuildMoves is every move onto a new build the watch log records, in the
// order the log has them. A move is the line a session wrote as it stopped to
// restart into a deployed build, or the last line of a session that was
// winding down for a move and ended without writing that stop, once another
// session has written after it. When the restart began holding work back is
// read from the drain that line carries, and when the session on the new
// build was working from the first line of any later session. queues is each
// merge queue's recent passes by target branch, oldest first: a queue with a
// pass that ended for the restart while the session drained had its work set
// aside, and was working again at the first pass after the restart that got
// it moving.
//
// A drain recorded before sessions marked when they first held work back
// carries no such moment. For one of those the move is reckoned from the end
// of its drain bound where the bound ran out, because from then the session
// pulled nothing into a free seat, and otherwise from the restart.
func BuildMoves(transitions []WatchTransition, queues map[string][]MergeQueuePass) []BuildMove {
	last := map[string]int{}
	for index, transition := range transitions {
		last[transition.SessionID] = index
	}
	var moves []BuildMove
	for index, transition := range transitions {
		restarting := transition.State == WatchStopped && transition.Restarting
		// A session whose last line still has it winding down for a move ended
		// without recording its restart; the move it was making is counted
		// once a later session shows the product came back.
		ended := !restarting && transition.Draining != nil && last[transition.SessionID] == index
		if !restarting && !ended {
			continue
		}
		move := BuildMove{
			SessionID: transition.SessionID,
			Build:     transition.Build,
			HeldBack:  transition.At,
			HeldFrom:  MoveHeldFromRestart,
			Restarted: transition.At,
			Ended:     ended,
		}
		if drain := transition.Draining; drain != nil {
			move.Found = drain.Since
			switch {
			case !drain.PausedSince.IsZero():
				move.HeldBack, move.HeldBy, move.HeldFrom = drain.PausedSince, drain.PausedBy, MoveHeldFromHold
			case drain.BoundReached && !drain.Until.IsZero() && drain.Until.Before(transition.At):
				move.HeldBack, move.HeldFrom = drain.Until, MoveHeldFromBound
			}
		}
		for _, later := range transitions[index+1:] {
			if later.SessionID != transition.SessionID && !later.At.Before(transition.At) {
				move.Resumed, move.NextBuild = later.At, later.Build
				break
			}
		}
		if ended && (move.Resumed.IsZero() || (move.Build != "" && move.Build == move.NextBuild)) {
			// Nothing has come back after it yet, so the session may still be
			// winding down; or what came back runs the same build, so whatever
			// ended it, it did not move onto a new one.
			continue
		}
		move.QueuesHeld, move.QueuesMoving = queuesAcross(move, queues)
		moves = append(moves, move)
	}
	return moves
}

// BuildMoveBudget is how much time moves onto new builds may hold work back
// in one day before a surface says the day is over it: thirty minutes, the
// most a day of ten landings, each of which deploys a build, may spend on them.
const BuildMoveBudget = 30 * time.Minute

// BuildMovesToday is the moves onto a new build since midnight in now's zone,
// each with the part of its held time before midnight left out, and the time
// they held work back together. A move counts towards the day it restarted in.
type BuildMovesToday struct {
	Midnight time.Time
	Moves    []BuildMove
	Total    time.Duration
}

// MovesToday reads the day's moves from the watch log's transitions and the
// merge queues' passes, as BuildMoves reads every move. Every surface that
// says what moves cost a day reads it from here, so the factory health check
// and the factory-flow program manager's reading give the same total.
func MovesToday(transitions []WatchTransition, queues map[string][]MergeQueuePass, now time.Time) BuildMovesToday {
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	today := BuildMovesToday{Midnight: midnight}
	for _, move := range BuildMoves(transitions, queues) {
		if move.Restarted.Before(midnight) {
			continue
		}
		if move.HeldBack.Before(midnight) {
			move.HeldBack = midnight
		}
		today.Moves = append(today.Moves, move)
		today.Total += move.Cost(now)
	}
	return today
}

// queuesAcross is the merge queues whose work a move set aside, sorted, and
// when the last of them was working again; zero where one has not been yet.
// A pass ended for the restart from when the session found the deploy until a
// minute after it restarted — the restart gives the passes still in flight
// half a minute to end — is the restart setting the queue's work aside.
func queuesAcross(move BuildMove, queues map[string][]MergeQueuePass) ([]string, time.Time) {
	from := move.HeldBack
	if !move.Found.IsZero() && move.Found.Before(from) {
		from = move.Found
	}
	until := move.Restarted.Add(time.Minute)
	var held []string
	var moving time.Time
	stillHeld := false
	for queue, passes := range queues {
		setAside := false
		for _, pass := range passes {
			if pass.ForRestart && !pass.At.Before(from) && !pass.At.After(until) {
				setAside = true
				break
			}
		}
		if !setAside {
			continue
		}
		held = append(held, queue)
		var again time.Time
		for _, pass := range passes {
			if pass.Moved != nil && !pass.Moved.Before(move.Restarted) {
				again = *pass.Moved
				break
			}
		}
		if again.IsZero() {
			stillHeld = true
		} else if again.After(moving) {
			moving = again
		}
	}
	sort.Strings(held)
	if stillHeld {
		return held, time.Time{}
	}
	return held, moving
}
