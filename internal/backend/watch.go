package backend

import "github.com/mason-bryant/yoyodyne/internal/execution"

// WatchSession is the watch an adapter starts a session with, from what the
// request asks for: the session's own programs named, so that none of them is
// ever taken for a command it runs, and each thing the watch says written into
// the session's own log by record before the caller has it. endOnStop is a
// session its provider gives no way to tell while it goes on. A request that
// asks for no watch gets none.
func (r RunRequest) WatchSession(programs []string, endOnStop bool, record func(said string) error) *execution.ProcessWatch {
	if r.Watch == nil {
		return nil
	}
	watch := *r.Watch
	watch.RunID, watch.Whose = r.RunID, string(r.Role)
	watch.OwnPrograms, watch.EndOnStop = programs, endOnStop
	watch.Stopped = func(stop execution.ProcessStop) {
		_ = record(stop.Describe())
		if r.Watch.Stopped != nil {
			r.Watch.Stopped(stop)
		}
	}
	watch.Crowded = func(crowding execution.ProcessCrowding) {
		_ = record(crowding.Describe())
		if r.Watch.Crowded != nil {
			r.Watch.Crowded(crowding)
		}
	}
	watch.Told = func(number int, again bool) *execution.ProcessStop {
		if r.Watch.Told == nil {
			return nil
		}
		stop := r.Watch.Told(number, again)
		if stop != nil {
			_ = record(stop.Describe())
		}
		return stop
	}
	return &watch
}
