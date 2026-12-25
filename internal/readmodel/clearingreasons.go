package readmodel

// A watch session clearing old reasons for not starting items, as the watch
// log has it (runstate.ClearingReasons): the session writes how many are left
// when the count changes, and once more at zero when it is done.

import "github.com/mason-bryant/yoyodyne/internal/runstate"

// ClearingReasonsOf is the latest count of old reasons the given session still
// has to clear, where it stands: more than none left, and no stop of that
// session written since. It answers nothing for a session that never wrote
// one, or whose latest count was zero.
func ClearingReasonsOf(sessions []runstate.WatchTransition, sessionID string) (runstate.ClearingReasons, bool) {
	var latest *runstate.ClearingReasons
	var stopped *runstate.WatchTransition
	for index := range sessions {
		transition := &sessions[index]
		if transition.SessionID != sessionID {
			continue
		}
		if transition.State == runstate.WatchStopped && (stopped == nil || transition.At.After(stopped.At)) {
			stopped = transition
		}
		if transition.ClearingReasons == nil {
			continue
		}
		if latest == nil || !transition.ClearingReasons.At.Before(latest.At) {
			latest = transition.ClearingReasons
		}
	}
	if latest == nil || latest.Left == 0 {
		return runstate.ClearingReasons{}, false
	}
	if stopped != nil && !stopped.At.Before(latest.At) {
		return runstate.ClearingReasons{}, false
	}
	return *latest, true
}
