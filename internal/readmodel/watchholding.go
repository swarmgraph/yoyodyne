package readmodel

import (
	"fmt"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// WatchHolding is a watch log that can also say which session holds the
// product's watch at the moment of asking. *runstate.WatchStore is one.
type WatchHolding interface {
	Holding() (sessionID string, held bool, err error)
}

// WatchPulls reads the stamp the session holding the watch wrote beside the
// lock, which says when its latest pull began (runstate.WatchHolder.PulledAt).
// *runstate.WatchStore is one.
type WatchPulls interface {
	Holder() (runstate.WatchHolder, bool, error)
}

// SessionsAsTheyStand is the watch log with every session whose process is
// gone read as stopped: a session that never recorded stopping, while the
// product's watch is held by another session or by none.
//
// The log alone cannot tell such a session from one still running. A session
// killed with the machine, or by a signal nothing caught, writes no stop, so its
// last line reads as a live session for ever. Where that line was a wind-down
// for a move onto a new build, every surface reported it as stuck past its
// limit and stopping all work, for weeks, while no process was behind it and,
// some of the time, another session was watching. Only one session can hold the
// watch, and the lock is dropped when its process dies, so the lock is what
// settles which of the log's sessions are still running.
//
// Where the lock cannot be asked, or is held by a process whose stamp names no
// session, the log is returned as it is: what it says is then the best reading
// there is.
func SessionsAsTheyStand(sessions []runstate.WatchTransition, holding WatchHolding) []runstate.WatchTransition {
	if holding == nil {
		return sessions
	}
	holder, held, err := holding.Holding()
	if err != nil || (held && holder == "") {
		return sessions
	}
	return goneStopped(sessions, holder, held)
}

// SessionsHeld is the watch log read as it stands: each listing is
// SessionsAsTheyStand of the log, asking holding at that moment. It is how a
// reader handed a Sessions rather than Sources — the stall check `yoyo
// reconcile` takes, the one a watching session takes of itself, and the
// availability a missed recurring pass is diagnosed against — reads the same
// sessions as running that `yoyo status` does. A nil holding returns sessions
// as they are.
func SessionsHeld(sessions Sessions, holding WatchHolding) Sessions {
	if sessions == nil || holding == nil {
		return sessions
	}
	return heldSessions{sessions: sessions, holding: holding}
}

// heldSessions is a watch log whose every listing is read as it stands.
type heldSessions struct {
	sessions Sessions
	holding  WatchHolding
}

func (s heldSessions) List() ([]runstate.WatchTransition, error) {
	transitions, err := s.sessions.List()
	if err != nil {
		return nil, err
	}
	return SessionsAsTheyStand(transitions, s.holding), nil
}

// goneStopped adds, right after the last line of each session that has not
// recorded stopping and is not the holder, a stop marked as one no session
// wrote. The stop carries the moment of the session's last line, which is the
// last anything showed it alive, so a stall it leaves behind is dated from
// there.
//
// A holder the log has not heard from yet, one that has just taken the watch
// and not written its first line, leaves the log as it is: for those moments
// the log has no running session to name, and reading every other one as
// stopped would say nobody is watching while somebody is.
func goneStopped(sessions []runstate.WatchTransition, holder string, held bool) []runstate.WatchTransition {
	gone := map[string]bool{}
	holderSpoke := false
	for _, session := range Live(sessions) {
		if held && session.SessionID == holder {
			holderSpoke = true
			continue
		}
		gone[session.SessionID] = true
	}
	if len(gone) == 0 || (held && !holderSpoke) {
		return sessions
	}
	last := map[string]int{}
	for index, transition := range sessions {
		if gone[transition.SessionID] {
			last[transition.SessionID] = index
		}
	}
	read := make([]runstate.WatchTransition, 0, len(sessions)+len(gone))
	for index, transition := range sessions {
		read = append(read, transition)
		if !gone[transition.SessionID] || last[transition.SessionID] != index {
			continue
		}
		at := transition.At
		for _, line := range sessions {
			if line.SessionID == transition.SessionID && line.At.After(at) {
				at = line.At
			}
		}
		read = append(read, runstate.WatchTransition{
			SchemaVersion: transition.SchemaVersion,
			ProductID:     transition.ProductID,
			SessionID:     transition.SessionID,
			State:         runstate.WatchStopped,
			At:            at,
			Reason:        goneReason(holder, held),
			Build:         transition.Build,
			ProcessGone:   true,
		})
	}
	return read
}

// goneReason is why a session that recorded no stop is read as stopped.
func goneReason(holder string, held bool) string {
	if held {
		return fmt.Sprintf("it never recorded stopping, and the product's watch is held by %s, which replaced it", holder)
	}
	return "it never recorded stopping, and no process holds the product's watch"
}
