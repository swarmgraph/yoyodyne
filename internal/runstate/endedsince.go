package runstate

import "time"

// RunsEndedOrStartedSince lists the runs that started, or ended, at or after a
// moment, for a reading of what happened over a window such as the
// throughput's. It reads only the records the run index chooses: a run started
// inside the window, a run whose recorded end is inside it, a run that has not
// ended, and a finished run whose end the index does not hold, which may be
// inside any window. Every answer is read from the record itself, so the caller
// still holds each run to its own window.
//
// A record that will not read is skipped and named in the second list rather
// than refusing the whole listing: every record the index holds as unreadable,
// whatever its status. Nothing that acts on runs reads this listing; it is for
// counting what happened, where one record nobody can read costs that record
// and is said beside the count.
func (s *Store) RunsEndedOrStartedSince(since time.Time) ([]State, []Unreadable, error) {
	choose := func(entry runIndexEntry) bool {
		return !entry.StartedAt.Before(since) ||
			entry.InFlight || !entry.Status.Terminal() ||
			entry.EndedAt.IsZero() || !entry.EndedAt.Before(since)
	}
	return s.indexedReadable("ended or started", choose, func(State) bool { return true })
}
