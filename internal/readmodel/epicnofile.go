package readmodel

// A closed member whose whole work changed no file is done by the record its
// close made: a role's conversation carries it, that role recorded it finished,
// and the close said the work changes no file (epicprogress, nofile.go). There
// is no change to look for on a branch. The record counts only for the closing it
// was made for, and nothing is read from the words of a close reason.

import (
	"fmt"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// countRecorded reports a closed member done by what its close recorded: a tie
// to the item that delivered it, or that its work changes no file. It is asked
// only after the member's own runs, documents and children have not counted it.
func (s *epicStandings) countRecorded(id string) (bool, error) {
	if counted, err := s.countTie(id); err != nil || counted {
		return counted, err
	}
	found, counted := s.noFile(id)
	if counted {
		s.onBranch[id] = found
	}
	return counted, nil
}

// recordedAt is countRecorded for a member of an epic ended at a moment: what
// was recorded after the end counts for nothing there.
func (s *epicStandings) recordedAt(id string, at time.Time) (done, handed bool, err error) {
	if done, handed, err := s.tiedAt(id, at); err != nil || done {
		return done, handed, err
	}
	if recorded, found := s.view.NoFileClose(id); !found || recorded.At.After(at) {
		return false, false, nil
	}
	found, counted := s.noFile(id)
	if counted {
		s.onBranchAt[id] = found
	}
	return counted, false, nil
}

// noFile is the member's record as status names it, and whether it counts.
func (s *epicStandings) noFile(id string) (EpicLandedCommit, bool) {
	recorded, found := s.view.NoFileClose(id)
	if !found || !recorded.Stands(s.items[id]) {
		return EpicLandedCommit{}, false
	}
	return EpicLandedCommit{WorkItemID: id, NoFile: &EpicNoFileWork{FinishedBy: recorded.FinishedBy, ClosedBy: recorded.Role, Reason: recorded.Reason}}, true
}

// EpicNoFileWork is a member counted done with no change to land: the role that
// finished it, the role that closed it, and the reason given with the record.
type EpicNoFileWork struct {
	FinishedBy domain.AgentRole `json:"finished_by"`
	ClosedBy   domain.AgentRole `json:"closed_by"`
	Reason     string           `json:"reason"`
}

func (w EpicNoFileWork) line(name string) string {
	return fmt.Sprintf("%s is done, and its work changes no file: the %s recorded it finished and the %s closed it, saying: %s",
		name, w.FinishedBy.Title(), w.ClosedBy.Title(), singleLine(w.Reason, maxEpicReasonBytes))
}

// noFileWay says how a member closed without a landed change is settled where its
// work changes no file, and is empty where that way is refused: an item no role's
// conversation carries, or one retired without being done.
func (s *epicStandings) noFileWay(id string) string {
	item := s.items[id]
	carrier := item.Executor.Role()
	if !s.done(id) || carrier == "" || item.RetiredWithoutBeingDone() {
		return ""
	}
	return fmt.Sprintf("if its work changes no file and the %s recorded it finished before it was closed, close it again with \"changes_no_file\": true, which records that and does not reopen it; otherwise ", carrier.Title())
}
