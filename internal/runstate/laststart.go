package runstate

import "time"

// LastRunStartedSince is when the latest run that started at or after since
// started, and zero where none did. It reads the run index alone, never a
// record, because it is asked at every pull of the recurring trigger: the
// unmet-goal review asks it whether a developer run has started since a
// stretch of idleness began, which ends the stretch
// (readmodel.IdleStretch.After).
//
// A document publication's run is left out, because it takes no developer
// slot. The index does not say which other runs take none, such as a landing
// of the weekly header, so one of those starting is read as a developer run;
// that ends a stretch early and so only puts a review off, never starts one.
func (s *Store) LastRunStartedSince(since time.Time) (time.Time, error) {
	index, err := s.runIndex()
	if err != nil {
		return time.Time{}, err
	}
	var latest time.Time
	for _, entry := range index.Runs {
		if entry.Document != "" || entry.StartedAt.IsZero() || entry.StartedAt.Before(since) {
			continue
		}
		if entry.StartedAt.After(latest) {
			latest = entry.StartedAt
		}
	}
	for _, left := range index.Unreadable {
		if !left.StartedAt.IsZero() && !left.StartedAt.Before(since) && left.StartedAt.After(latest) {
			latest = left.StartedAt
		}
	}
	return latest, nil
}
