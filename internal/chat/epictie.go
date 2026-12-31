package chat

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
)

// A member of a named epic whose work landed under another item is closed with
// "delivered_by" naming that item. The harness checks the item's own landed
// change is on the target branch, records the tie in the epics' progress, and
// only then closes the member; on a member already closed it records the tie
// and closes nothing (docs/designs/epic-mode-design.md, section 4, "When a member
// is done", its point "A member whose work landed under another item"). Whether that item's change really did
// the member's work is the closing role's judgment, which the check of the whole
// epic is given; nothing here reads the close reason.

// EpicTies is where a tie is written: the progress store's own function, under
// its lock. It is satisfied by *epicprogress.Store, which refuses a member in no
// epic the operator has not ended. A conversation without one refuses
// "delivered_by".
type EpicTies interface {
	Tie(tie epicprogress.Tie) error
}

// ItemLandings reads an item's own landed change as epic status reads it. It is
// satisfied by readmodel.ItemLandings. A conversation without one refuses
// "delivered_by".
type ItemLandings interface {
	LandedChange(ctx context.Context, item beads.WorkItem) (readmodel.EpicLandedCommit, bool, error)
}

// deliveredByProblems refuses a delivered_by that cannot name another item.
func (a TrackerAction) deliveredByProblems() []error {
	by := strings.TrimSpace(a.DeliveredBy)
	switch {
	case by == "":
		return nil
	case !beads.ValidIssueID(by):
		return []error{fmt.Errorf("delivered_by: %q is not a work item's identifier; name the one item whose landed change did this work", by)}
	case by == strings.TrimSpace(a.ID):
		return []error{errors.New("delivered_by: an item cannot be delivered by itself; close it without delivered_by")}
	}
	return nil
}

// recordsOnClosed reports a close that is meaningful on an item already closed,
// where it makes its record alone: one that ties the item to the item that
// delivered it, or one that says its work changes no file (epicnofile.go).
func (a TrackerAction) recordsOnClosed() bool {
	return a.Action == actionClose && (strings.TrimSpace(a.DeliveredBy) != "" || a.ChangesNoFile)
}

// closeDeliveredBy checks the item delivered_by names, writes the tie, and then
// closes the member where it is open. Any refusal leaves nothing closed or
// recorded.
func (s *Session) closeDeliveredBy(ctx context.Context, outcome *TrackerOutcome) {
	action := outcome.Action
	id, by := strings.TrimSpace(action.ID), strings.TrimSpace(action.DeliveredBy)
	refuse := func(format string, args ...any) {
		outcome.Failure = singleLine("refused, and nothing was closed or recorded: "+fmt.Sprintf(format, args...), maxTrackerFailureBytes)
	}
	if s.options.EpicTies == nil || s.options.ItemLandings == nil {
		refuse("no record of the epics' progress is wired to this conversation, so no tie can be written; close it without delivered_by")
		return
	}
	if outcome.target == nil {
		refuse("%s could not be read, so whether it is open is not known", id)
		return
	}
	delivering, err := s.options.Tracker.Show(ctx, by)
	if err != nil {
		refuse("%s, which delivered_by names, could not be read: %v", by, err)
		return
	}
	if strings.TrimSpace(delivering.Status) != closedWorkItemStatus {
		refuse("%s, which delivered_by names, is not closed, so its work is not finished", by)
		return
	}
	change, landed, err := s.options.ItemLandings.LandedChange(ctx, delivering)
	if err != nil {
		refuse("whether %s has a landed change could not be read: %v", by, err)
		return
	}
	if !landed {
		refuse("%s has no landed change of its own on its target branch: no commit its runs recorded and no landed document answering it is there. "+
			"An item done only by a tie of its own, by its children, or by an approved run with no change cannot deliver another", by)
		return
	}
	tie := epicprogress.Tie{Member: id, DeliveredBy: by, Commit: change.Commit, Branch: change.Branch, Document: change.Document,
		Role: s.state.Role, Conversation: s.state.ConversationID, Turn: s.state.Turns, Reason: action.Reason}
	if err := s.options.EpicTies.Tie(tie); err != nil {
		refuse("%v", err)
		return
	}
	landing := fmt.Sprintf("commit %s on %s", change.Commit, change.Branch)
	if change.Document != "" {
		landing = fmt.Sprintf("document %s, landed as %s", change.Document, landing)
	}
	if strings.TrimSpace(outcome.TargetStatus) == closedWorkItemStatus {
		outcome.applied("recorded %s, already closed, as delivered by %s, whose own change is %s; nothing was closed again", id, by, landing)
		return
	}
	outcome.noteLanded("recorded %s as delivered by %s, whose own change is %s", id, by, landing)
	if _, err := s.options.Tracker.Complete(ctx, id, s.trackerProvenance("Closed as delivered by "+by, action.Reason)); err != nil {
		outcome.fail(err)
		return
	}
	outcome.applied("closed %s as delivered by %s, whose own change is %s%s%s", id, by, landing,
		s.closeDocketForItem(ctx, id, fmt.Sprintf("closed as delivered by %s by the %s in conversation %s", by, RoleTitle(s.state.Role), s.state.ConversationID)), endedParking(outcome.target))
}
