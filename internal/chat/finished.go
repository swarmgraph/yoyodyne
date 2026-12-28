package chat

// A role saying it finished an item carried in its own conversation, and the
// Lead Product Manager sending such an item back
// (docs/designs/finished-conversation-work.md).
//
// Only she closes work, so a role that finishes an item marked to be carried
// in its own conversation records that it did, with its reason, and the
// harness hands the item to her next sweep under a heading of its own. The act
// is internal/finishedwork.Record, the same one a recurring pass's "left"
// entry carrying "waits_on":"close" reaches. Where she judges the item
// unfinished, "send-back" closes the follow-up as its owner with her reason
// and the item returns to the role's work to take.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/finishedwork"
)

// finishedClause is what a role that carries items in its own conversation is
// told about the "finished" action.
const finishedClause = `When you have finished an item carried in your own conversation (its executor is your conversation) and only closing it is left, record it with "finished": {"action":"finished","id":"beads-id","reason":"why it is finished"}. Only the Lead Product Manager closes work: the harness writes a note on the item saying you finished it and why, and hands it to her next sweep to close, or to send back to you with her reason. While it waits, your recurring passes list it apart from your work to take and write no note saying they left it. The harness refuses an item not carried in your own conversation, an item already closed, and one already recorded finished, and then writes nothing.`

// trackerNoteWriter appends a note through the conversation's tracker.
type trackerNoteWriter struct{ tracker Tracker }

func (w trackerNoteWriter) AppendNote(ctx context.Context, id, note string) error {
	_, err := w.tracker.Update(ctx, id, beads.WorkItemChange{AppendNotes: note})
	return err
}

// recordFinished carries out one "finished" action.
func (s *Session) recordFinished(ctx context.Context, outcome *TrackerOutcome) {
	action := outcome.Action
	id := strings.TrimSpace(action.ID)
	if s.options.FinishedWork == nil {
		outcome.fail(errors.New("no follow-up store is wired to this conversation, so nothing can be recorded finished and nothing was changed"))
		return
	}
	where := fmt.Sprintf("in conversation %s, after turn %d", s.state.ConversationID, s.state.Turns)
	recorded, err := finishedwork.Record(ctx, s.options.Tracker, trackerNoteWriter{s.options.Tracker}, s.options.FinishedWork, s.state.Role, id, action.Reason, where, time.Now())
	switch {
	case errors.Is(err, finishedwork.ErrRefused):
		outcome.refused(err)
		return
	case err != nil && recorded.Note != "":
		outcome.noteLanded("the note on %s saying it is finished", id)
		outcome.fail(err)
		return
	case err != nil:
		outcome.fail(err)
		return
	}
	outcome.applied("recorded %s finished as follow-up %s: the Lead Product Manager is handed it at her next sweep to close or send back, and your passes list it apart until then", id, recorded.FollowUp.ID)
}

// sendBackFinishedWork sends back an item another role recorded finished,
// where an open follow-up of that kind stands for it, and reports whether it
// did; otherwise the send-back is the epic work's. Where the follow-ups could
// not be read and the epic work refuses it too, the answer says both, because
// the unread record may be the finish she means.
func (s *Session) sendBackFinishedWork(ctx context.Context, outcome *TrackerOutcome) bool {
	if s.options.FinishedWork == nil {
		return false
	}
	action := outcome.Action
	id := strings.TrimSpace(action.ID)
	closed, found, err := finishedwork.SendBack(s.options.FinishedWork, id, action.Reason, time.Now())
	if !found {
		if err == nil {
			return false
		}
		if s.options.EpicSendBack == nil {
			outcome.fail(err)
			return true
		}
		s.sendBackEpicWork(ctx, outcome)
		if !outcome.Applied && len(outcome.Landed) == 0 && !errors.Is(err, finishedwork.ErrRefused) {
			outcome.refused(fmt.Errorf("%w. It was not sent back as epic work either: %s", err, outcome.Failure))
		}
		return true
	}
	if err != nil {
		outcome.fail(err)
		return true
	}
	role := closed.Origin.Role.Title()
	outcome.noteLanded("follow-up %s, closed with your reason", closed.ID)
	note := s.trackerProvenance(fmt.Sprintf("Sent back to the %s, which recorded it finished, as not finished", role), action.Reason)
	if _, err := s.options.Tracker.Update(ctx, id, beads.WorkItemChange{AppendNotes: note}); err != nil {
		outcome.fail(err)
		s.settleTrackerNote(ctx, outcome, id, note, "the note saying it was sent back")
		return true
	}
	outcome.applied("sent %s back to the %s as not finished: follow-up %s is closed with your reason, the item is back in the %s's work to take, and its next pass is told your reason", id, role, closed.ID, role)
	return true
}
