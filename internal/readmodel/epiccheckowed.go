package readmodel

// Whether the check of the whole of an epic may be owed, read from the few
// records that decision rests on rather than from the whole standing.
//
// The scheduler asks at every pull whether a check of the whole epic is owed
// (internal/cli, epicChecks.Owed). Status answers it with EpicStanding.CheckDue,
// which needs the whole standing, and rebuilding that at every pull of an idle
// scheduler read every run record and kept a core busy. A check can only be owed
// where every member of the epic is done and no passed check stands for it
// (epicStandings.stateOf and checkOwed), and both are told from the epic's own
// progress, its members' runs and their status in the tracker. So the scheduler
// asks this first, and builds the whole standing only where this says a check
// may be owed, which is where a check is about to be made.

import (
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// EpicCheckReads is what EpicCheckMayBeOwed reads: one item's runs, and the
// tracker's record of the items named. An item the tracker holds nothing under is
// absent from the answer.
type EpicCheckReads struct {
	Runs  func(workItemID string) ([]runstate.State, error)
	Items func(ids []string) (map[string]beads.WorkItem, error)
}

// runsReader lets the reads stand where the standing's epic code reads runs.
type runsReader func(workItemID string) ([]runstate.State, error)

func (r runsReader) Runs(workItemID string) ([]runstate.State, error) { return r(workItemID) }

// EpicCheckMayBeOwed reports whether the check of the whole of an open epic may
// be owed. It answers false only where the standing, read whole, would not find
// the check owed or under way for that epic (EpicStanding.CheckDue), so a caller
// that builds the standing only on true decides exactly as before. Where it
// cannot tell, it answers true or returns the error, and the caller reads the
// standing whole.
//
// It reads the epic's progress, which the caller has already read, the runs of
// each of its items, and, only where no passed check stands for the epic and
// the runs leave a member possibly unfinished, the tracker's record of those
// members.
func EpicCheckMayBeOwed(epic epicscope.Epic, view epicprogress.View, reads EpicCheckReads) (bool, error) {
	naming := epicprogress.Of(epic)
	if reads.Runs == nil {
		return true, nil
	}
	if !epic.Open() || view.Unreadable(naming) != "" {
		// An ended epic is checked by nothing, and one whose progress cannot be
		// read has no state the standing could work out (stateOf).
		return false, nil
	}
	entry, _ := view.Entry(naming)
	s := &epicStandings{epicFacts: epicFacts{view: view}, recorded: map[string][]runstate.State{}, runs: runsReader(reads.Runs)}
	opened, err := s.openedAgain(epic, entry)
	if err != nil {
		return true, err
	}
	last := s.lastCheck(epic, entry, opened)
	members := s.view.Items(epic)
	if last != nil {
		if !last.Passed() {
			// A check that did not pass owes what it found, never a check afresh.
			return false, nil
		}
		// A passed check is made again only where a change handed over for a
		// person to merge was repaired since. Every head any run of the epic
		// hands over is a superset of the heads the standing reads.
		var heads []string
		for _, id := range members {
			runs, err := s.runsOf(id)
			if err != nil {
				return true, err
			}
			for _, run := range runs {
				if run.Discharges() && run.WaitingForPersonMerge() {
					heads = append(heads, run.PullRequest.HeadCommit)
				}
			}
		}
		if !entry.Repaired(epic, heads) {
			return false, nil
		}
	}
	if _, waiting := entry.CheckWaiting(); waiting {
		// A check whose answer could not be kept waits on the role its report is
		// for, and is neither owed afresh nor under way.
		return false, nil
	}
	// Every member has to be done. A member that is done has a run handing its
	// change over, a pull request a person closed unmerged that pieces may stand
	// for, or a tracker record that is closed or missing (epicStandings.member).
	var unsure []string
	for _, id := range members {
		runs, err := s.runsOf(id)
		if err != nil {
			return true, err
		}
		if handedOrReturned(runs) {
			continue
		}
		unsure = append(unsure, id)
	}
	if len(unsure) == 0 {
		return true, nil
	}
	if reads.Items == nil {
		return true, nil
	}
	items, err := reads.Items(unsure)
	if err != nil {
		return true, err
	}
	for _, id := range unsure {
		if item, held := items[id]; held && item.Status != trackerClosed {
			return false, nil
		}
	}
	return true, nil
}

// handedOrReturned reports runs, newest first, by which the standing may count
// their item done whatever the tracker says: one handing its change over for a
// person or the team to merge, or a newest run whose pull request a person
// closed unmerged, which the pieces standing for it may finish.
func handedOrReturned(runs []runstate.State) bool {
	for _, run := range runs {
		if run.Discharges() && (run.WaitingForPersonMerge() || run.WaitingForTeamMerge() && run.TeamMerge.PullRequest != nil) {
			return true
		}
	}
	return len(runs) > 0 && closedUnmerged(runs[0]) != nil
}
