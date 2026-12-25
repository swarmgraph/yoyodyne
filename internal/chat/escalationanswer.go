package chat

// The Lead Product Manager answering an escalation the development manager
// handed her.
//
// An escalation of a stopped run to the Lead Product Manager takes the stop off
// the development manager's list and holds the item, which is right while the
// question is the Lead Product Manager's. Once she has acted on the item, the
// question is the development manager's again, and nothing else put it back:
// an answer could sit unseen by her passes for hours while the finished work
// behind it waited. So the acts below, applied by the Lead Product Manager's
// own conversation, hand the stop back as they are recorded. Notes the harness
// writes never do, because they are not made here.

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// EscalationAnswers hands a stop escalated to the Lead Product Manager back to
// the development manager's list once the Lead Product Manager has acted on its
// item, and reports how many of the item's entries it handed back. An act made
// at or before the escalation is not an answer to it, and an item with no
// escalation to her standing hands nothing back. It is satisfied by
// orchestrator.EscalationAnswers, through the command line's wiring.
type EscalationAnswers interface {
	ReturnAnswered(ctx context.Context, answer EscalationAnswer) (int, error)
}

// EscalationAnswer is one act of the Lead Product Manager's on a work item.
type EscalationAnswer struct {
	WorkItemID string
	// Act is what she did, in words that follow "the Lead Product Manager".
	Act string
	// Where names the conversation and turn she did it in.
	Where string
	At    time.Time
}

// answeringAct is the words for an action that answers an escalation, and
// whether it is one: a note or another update, a release from parking, or a
// grant of a further raise of the item's limits.
func answeringAct(action TrackerAction) (string, bool) {
	switch action.Action {
	case actionUpdate:
		if strings.TrimSpace(action.Note) != "" && strings.TrimSpace(action.Title) == "" && strings.TrimSpace(action.Description) == "" {
			return "added a note to the item", true
		}
		return "updated the item", true
	case actionUnpark:
		return "released the item from parking", true
	case actionGrant:
		return "granted a further raise of the item's limits", true
	}
	return "", false
}

// returnAnsweredEscalation hands back any stop of the acted-on item that the
// development manager escalated to the Lead Product Manager, once one of the
// answering acts has been applied in her conversation, and says on the outcome
// what became of it. The act itself stands whatever this finds: a hand-back
// that fails is said, and the stop stays held until her next act on the item
// tries again.
func (s *Session) returnAnsweredEscalation(ctx context.Context, outcome *TrackerOutcome) {
	if !outcome.Applied || s.state.Role != domain.RoleProductManager || s.options.EscalationAnswers == nil {
		return
	}
	act, answers := answeringAct(outcome.Action)
	if !answers {
		return
	}
	id := strings.TrimSpace(outcome.WorkItemID)
	if id == "" {
		id = strings.TrimSpace(outcome.Action.ID)
	}
	if id == "" {
		return
	}
	returned, err := s.options.EscalationAnswers.ReturnAnswered(ctx, EscalationAnswer{
		WorkItemID: id,
		Act:        act,
		Where:      fmt.Sprintf("in conversation %s, after turn %d", s.state.ConversationID, s.state.Turns),
		At:         s.options.clock().Now(),
	})
	switch {
	case err != nil:
		outcome.Summary += fmt.Sprintf("; a stop of %s the development manager escalated to you could not be put back on her list (%s), so it stays held until your next note, update, release or grant on the item tries again",
			id, singleLine(err.Error(), maxTrackerFailureBytes))
	case returned > 0:
		outcome.Summary += fmt.Sprintf("; the stop of %s the development manager escalated to you is back on her list of stopped runs for a decision, saying what you did and when (%d entry(s))", id, returned)
	}
}
