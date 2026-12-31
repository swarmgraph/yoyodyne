package chat

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/finishedwork"
)

// A member of a named epic whose whole work is something a role did in its own
// conversation, such as a note, is closed with "changes_no_file". The harness
// checks that a role's conversation carries the item and that the role recorded
// it finished, closes it, and records in the epics' progress that this closing
// was of work that changes no file, which is what epic status counts it done by.
// On an item already closed as done it makes the record and closes nothing.
// Whether the work was really done is for the check of the whole epic, which is
// given the reasons; nothing here reads the words of a close reason.

// EpicNoFile is where the record is written: the progress store, under its lock.
// It is satisfied by *epicprogress.Store. A conversation without one refuses
// "changes_no_file".
type EpicNoFile interface {
	InOpenEpic(member string) error
	CloseNoFile(closed epicprogress.NoFileClose) error
}

// changesNoFileProblems refuses a close that says both that another item's change
// did the work and that the work has no change.
func (a TrackerAction) changesNoFileProblems() []error {
	if a.ChangesNoFile && strings.TrimSpace(a.DeliveredBy) != "" {
		return []error{errors.New("changes_no_file: an item delivered by another item's landed change is not work that changes no file; give delivered_by or changes_no_file, not both")}
	}
	return nil
}

// closeChangesNoFile carries out a close with "changes_no_file". Every refusal
// comes before anything is closed or recorded.
func (s *Session) closeChangesNoFile(ctx context.Context, outcome *TrackerOutcome) {
	action := outcome.Action
	id := strings.TrimSpace(action.ID)
	refuse := func(format string, args ...any) {
		outcome.Failure = singleLine("refused, and nothing was closed or recorded: "+fmt.Sprintf(format, args...), maxTrackerFailureBytes)
	}
	item := outcome.target
	if item == nil {
		refuse("%s could not be read, so what carries it and whether it is open are not known", id)
		return
	}
	if item.RetiredWithoutBeingDone() {
		refuse("%s was retired without being done, so there is no finished work to record", id)
		return
	}
	carrier := item.Executor.Role()
	switch {
	case item.Executor.DeveloperRun():
		refuse("%s is carried by a developer run, whose landed change or approved review is what shows it done; changes_no_file is only for work carried in a role's conversation", id)
		return
	case carrier == "":
		refuse("%s does not say which role's conversation carries it, so no role can have recorded it finished", id)
		return
	case s.options.EpicNoFile == nil || s.options.FinishedWork == nil:
		refuse("the epics' progress or the record of finished work is not available to this conversation; close it without changes_no_file")
		return
	}
	if err := s.options.EpicNoFile.InOpenEpic(id); err != nil {
		refuse("%v; close it without changes_no_file", err)
		return
	}
	kept, err := s.options.FinishedWork.List()
	if err != nil {
		refuse("whether the %s recorded %s finished could not be read: %v", carrier.Title(), id, err)
		return
	}
	alreadyClosed := strings.TrimSpace(item.Status) == closedWorkItemStatus
	finish, finished := finishedwork.FinishStanding(kept, id)
	if !finished || finish.Origin.Role != carrier || alreadyClosed && finish.CreatedAt.After(item.ClosedAt) {
		refuse("the %s, whose conversation carries %s, has no standing record that it finished the item before it was closed; a role records that with \"finished\" while the item is open", carrier.Title(), id)
		return
	}

	said, closedAt := "", item.ClosedAt
	if !alreadyClosed {
		closed, err := s.options.Tracker.Complete(ctx, id, s.trackerProvenance("Closed as done, as work that changes no file", action.Reason))
		if err != nil {
			outcome.fail(err)
			return
		}
		// The record belongs to this closing, so it needs when the tracker made it.
		if closedAt = closed.ClosedAt; closedAt.IsZero() {
			if read, err := s.options.Tracker.Show(ctx, id); err == nil {
				closedAt = read.ClosedAt
			}
		}
		said = s.closeDocketForItem(ctx, id, fmt.Sprintf("closed as done by the %s in conversation %s", RoleTitle(s.state.Role), s.state.ConversationID)) + endedParking(item)
		outcome.noteLanded("closed %s as done%s", id, said)
	}
	reason, _ := finishedwork.ReasonIn(item.Notes)
	if err := s.options.EpicNoFile.CloseNoFile(epicprogress.NoFileClose{Member: id, FinishedBy: carrier, FollowUp: finish.ID, FinishedAt: finish.CreatedAt, Finished: reason,
		ClosedAt: closedAt, Role: s.state.Role, Conversation: s.state.ConversationID, Turn: s.state.Turns, Reason: action.Reason}); err != nil {
		if alreadyClosed {
			refuse("%v", err)
			return
		}
		outcome.fail(fmt.Errorf("%s is closed, but that it changes no file was not recorded, so its epic does not count it done; give the same close again to record it: %w", id, err))
		return
	}
	if alreadyClosed {
		outcome.applied("recorded that %s, already closed, changes no file and that the %s finished it; nothing was closed again", id, carrier.Title())
		return
	}
	outcome.applied("closed %s as done and recorded that it changes no file and that the %s finished it%s", id, carrier.Title(), said)
}
