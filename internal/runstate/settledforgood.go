package runstate

// Which stops of a run are settled for good, so the run index stops naming the
// run for them (docs/designs/stopped-runs-decisions.md, section 6).
//
// The harness carries decisions out, and closes entries, by reading the
// docket's listing (DocketStore.List), and that listing reads only the runs the
// index names and the runs its lines name. So a run leaves the index's field for
// marked stops (runIndexEntry.ListedStops) only once nothing is left for anyone
// to do about any stop the listing would list from its record, the harness
// included. Until the record carries how a decision of the development
// manager's ended (slice 4b), only the harness's own closures that end an entry
// count: confirming a merge, finding the item closed, and settling a stop left
// by a stall the harness continued. A decision still to be carried out, a wait,
// an escalation, and a closure by which the harness takes the work on, such as
// continuing a run, keep the run named, because the harness's later steps for
// that run still find it through the listing.
//
// The merge queue landing the change is the fourth such closure in the design.
// Its closure is of the run's publication, which the decision log keeps, and
// the record already says the publication finished (LandedByMergeQueue), so
// the publication field drops the run without anything here. The field for a
// document run handed over (DocumentMayBeListed) is narrowed by its own entries
// in the same way already: a retry or a retirement is carried out by the
// decision itself (orchestrator's DocumentDecider) before it is written on the
// record, so a decided document run has nothing left for anyone to do and
// leaves the field.

import (
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// stopSettledForGood reports a stop whose standing decision on the run's record
// is a closure by the harness that ends it: nothing about the stop is left for
// anyone to do. A closure is read by its word, and continuing after a stall is
// two closures under one word, so that word ends a stop only where the stop is
// the one an earlier build left on a run the harness had already continued
// (StopLeftByStallContinuation), which docketcontinuedstall.go settles; on a
// stall the harness continues now, it is the harness taking the work on.
func (s State) stopSettledForGood(stop RunStop) bool {
	decision, decided := s.StopDecisionOf(stop)
	if !decided || !decision.Harness {
		return false
	}
	switch strings.TrimSpace(decision.Decision) {
	case triage.SettledDecision, triage.ItemClosedDecision:
		return true
	case triage.ContinuedStallDecision:
		left, _, found := s.StopLeftByStallContinuation()
		return found && left.Attempt == stop.Attempt && left.StoppedAt.Equal(stop.StoppedAt)
	}
	return false
}

// keepsUnsettledListedStop reports a run the index names for a stop listed from
// its record: one whose stops, from its earliest marked one on, are not all
// settled for good. The listing lists every stop from the earliest marked one,
// marked or not (runStopEntries), so a later stop with no mark still keeps the
// run named until it too is settled for good.
func (s State) keepsUnsettledListedStop() bool {
	first := s.earliestListedStop()
	if first < 0 {
		return false
	}
	for _, stop := range s.Stops[first:] {
		if !s.stopSettledForGood(stop) {
			return true
		}
	}
	return false
}
