package chat

// The Lead Product Manager sending work of a named epic back to the role that
// carried it.
//
// While epic mode is on, work a role leaves as it was through two passes moves up
// to her, and after two of hers it is put on status as a problem
// (internal/epicwake). Where the role below her is the one that can finish it,
// such as the architect writing one document a turn, neither parking nor
// releasing the item changes that record, so this is how the work goes back: the
// harness gives it to that role with her reason, its count of passes started
// again, and wakes that role for it. The operator does the same with
// `yoyo epic send-back`, which status names beside each such problem.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/epicwake"
)

// EpicSendBack gives the work about one item that moved up back to the role it
// moved up from, and answers each event it gave back. It is satisfied by the
// harness from the record of epic events, which answers whether the role has a
// conversation a pass could be taken in and names her as the one sending.
type EpicSendBack interface {
	SendBack(workItemID, reason string) ([]epicwake.Kept, error)
}

// sendBackEpicWork carries out one send-back and notes it on the item. The record
// of epic events is written first, so a process that dies before the note has
// sent the work back without saying so on the item, and the record carries the
// reason either way.
func (s *Session) sendBackEpicWork(ctx context.Context, outcome *TrackerOutcome) {
	action := outcome.Action
	id := strings.TrimSpace(action.ID)
	if s.options.EpicSendBack == nil {
		outcome.fail(errors.New("no record of the named epics' events is wired to this conversation, so nothing can be sent back and nothing was changed"))
		return
	}
	sent, err := s.options.EpicSendBack.SendBack(id, action.Reason)
	if err != nil {
		// Each refusal says why: nothing waits about the item, the work is hers
		// and never moved up, or the role below has no pass to take it in.
		outcome.refused(err)
		return
	}
	roles := make([]string, 0, len(sent))
	for _, event := range sent {
		if title := "the " + event.Role.Title(); !slices.Contains(roles, title) {
			roles = append(roles, title)
		}
	}
	to := strings.Join(roles, " and ")
	outcome.noteLanded("%d piece(s) of epic work about %s went back to %s with their count of passes started again", len(sent), id, to)
	note := s.trackerProvenance(fmt.Sprintf("Sent back to %s, which carried it before it moved up, with its count of passes started again", to), action.Reason)
	if _, err := s.options.Tracker.Update(ctx, id, beads.WorkItemChange{AppendNotes: note}); err != nil {
		outcome.fail(err)
		s.settleTrackerNote(ctx, outcome, id, note, "the note saying it was sent back")
		return
	}
	outcome.applied("sent the epic work about %s back to %s, which is woken for it about %d minutes after the harness next looks at the named epics, told your reason, and moves it up again only after %d more passes leave it as it is",
		id, to, int(epicwake.Gather.Minutes()), epicwake.PassesBeforeMoving)
}
