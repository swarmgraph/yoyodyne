package runstate

import (
	"sort"
	"time"
)

// RunOutline is what the run index holds of one run for a reader placing every
// work item: whose run it is, when it started, and whether its change landed.
type RunOutline struct {
	RunID      string
	WorkItemID string
	StartedAt  time.Time
	// Answers is each work item a document run's document answers.
	Answers []string
	// Landed and LandedAt are State.RecordedLanding as the index holds it.
	Landed   bool
	LandedAt time.Time
	// Unreadable is what refused the run's record, empty where it reads.
	Unreadable string
}

// RunOutlines is every run the index names, the most recently started first and
// in Runs' order where two started together. It decodes no run record, so a
// surface may ask it as often as it is drawn. A process that died between
// writing the index and a run's record can leave a landing named here that the
// record does not say yet; nothing may act on one without reading the record.
func (s *Store) RunOutlines() ([]RunOutline, error) {
	index, err := s.runIndex()
	if err != nil {
		return nil, err
	}
	outlines := make([]RunOutline, 0, len(index.Runs)+len(index.Unreadable))
	for runID, entry := range index.Runs {
		outlines = append(outlines, RunOutline{RunID: runID, WorkItemID: entry.WorkItemID, StartedAt: entry.StartedAt,
			Answers: entry.Answers, Landed: entry.Landed, LandedAt: entry.LandedAt})
	}
	for runID, left := range index.Unreadable {
		outlines = append(outlines, RunOutline{RunID: runID, WorkItemID: left.WorkItemID, StartedAt: left.StartedAt, Unreadable: left.Reason})
	}
	sort.Slice(outlines, func(i, j int) bool {
		older, newer := State{RunID: outlines[j].RunID, StartedAt: outlines[j].StartedAt}, State{RunID: outlines[i].RunID, StartedAt: outlines[i].StartedAt}
		return startedBefore(&older, &newer)
	})
	return outlines, nil
}

// RecordedLanding is whether the run's own record says its change landed, and
// when: merged by a person, by its pull request, or by the harness. A merge the
// forge made after the run ended is recorded with no moment, so its time is
// zero.
func (s State) RecordedLanding() (time.Time, bool) {
	if s.PersonMerge != nil && s.PersonMerge.Merged() {
		return s.PersonMerge.MergedAt.UTC(), true
	}
	merged := s.PullRequest != nil && s.PullRequest.Merged
	if !merged && !s.RecordedAsMerged() {
		return time.Time{}, false
	}
	if s.MergeQueue != nil || s.CompletedAt == nil || (s.PullRequest != nil && s.PullRequest.QueuedAt != nil) {
		return time.Time{}, true
	}
	return s.CompletedAt.UTC(), true
}
