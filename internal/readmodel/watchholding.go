package readmodel

import (
	"fmt"
	"time"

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
//
// Where the lock can be asked and cannot settle it — it will not answer, its
// holder's stamp names no session, or its holder has not written its first
// line — a session that never recorded stopping and that a later session
// followed is still read as stopped (supersededStopped). Only one session can
// hold the watch, so a session that started after another's last line took the
// watch from a process that had already let it go. While a session restarting
// onto a new build hands the watch to the one that replaces it, the new holder
// has written nothing yet, and reading the whole log as it is there named a
// session that died a month before as stuck winding down.
func SessionsAsTheyStand(sessions []runstate.WatchTransition, holding WatchHolding) []runstate.WatchTransition {
	if holding == nil {
		return sessions
	}
	holder, held, err := holding.Holding()
	if err != nil || (held && holder == "") {
		return supersededStopped(sessions)
	}
	return goneStopped(sessions, holder, held)
}

// supersededStopped is the log with each session that has not recorded
// stopping, and whose last line came before a later session's first, read as
// stopped there (stopsAdded). Only the latest session to start is spoken of as
// running, unless the lock says otherwise.
func supersededStopped(sessions []runstate.WatchTransition) []runstate.WatchTransition {
	first := map[string]time.Time{}
	for _, transition := range sessions {
		if begun, seen := first[transition.SessionID]; !seen || transition.At.Before(begun) {
			first[transition.SessionID] = transition.At
		}
	}
	gone := map[string]bool{}
	for _, session := range Live(sessions) {
		last := lastLine(sessions, session.SessionID)
		for other, begun := range first {
			if other != session.SessionID && begun.After(last) {
				gone[session.SessionID] = true
				break
			}
		}
	}
	return stopsAdded(sessions, gone, "it never recorded stopping, and a later watch session started after its last line, which only one that had let the product's watch go could have")
}

// lastLine is the moment of a session's latest line on the log, notes included.
func lastLine(sessions []runstate.WatchTransition, session string) time.Time {
	var at time.Time
	for _, line := range sessions {
		if line.SessionID == session && line.At.After(at) {
			at = line.At
		}
	}
	return at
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

// goneStopped reads each session that has not recorded stopping and is not the
// holder as stopped (stopsAdded).
//
// A holder the log has not heard from yet, one that has just taken the watch
// and not written its first line, leaves the rest of the log as it is: for
// those moments the log has no running session to name, and reading every
// other one as stopped would say nobody is watching while somebody is. A
// session a later one followed is still read as stopped (supersededStopped),
// so what is left as it is is the latest session alone.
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
	if held && !holderSpoke {
		return supersededStopped(sessions)
	}
	return stopsAdded(sessions, gone, goneReason(holder, held))
}

// stopsAdded adds, right after the last line of each session gone names, a
// stop marked as one no session wrote, for the reason given. The stop carries
// the moment of the session's last line, which is the last anything showed it
// alive, so a stall it leaves behind is dated from there.
func stopsAdded(sessions []runstate.WatchTransition, gone map[string]bool, reason string) []runstate.WatchTransition {
	if len(gone) == 0 {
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
		read = append(read, runstate.WatchTransition{
			SchemaVersion: transition.SchemaVersion,
			ProductID:     transition.ProductID,
			SessionID:     transition.SessionID,
			State:         runstate.WatchStopped,
			At:            lastLine(sessions, transition.SessionID),
			Reason:        reason,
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
