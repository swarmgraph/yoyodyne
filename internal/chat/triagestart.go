package chat

// The development manager's decision to start one ready item directly, when the
// scheduler's pull of ready work fails (docs/designs/starting-an-item-directly.md).
// It names the item and no run, spends nothing, and is refused, with the reason
// in plain words, where the item may not be started. Carrying it out is the
// harness's (orchestrator's startitem.go): this records it.

import (
	"context"
	"errors"
	"fmt"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// StartDecisions records a start decision on one item once the item itself has
// been found startable, and refuses it otherwise with the reason in plain words.
// The refusals and the limit on how many may stand are the harness's, not the
// conversation's to work out.
type StartDecisions interface {
	RecordStart(ctx context.Context, workItemID string, decision runstate.TriageDecision) error
}

// carryOutStartDecision records the decision to start one item directly and
// notes it on the item, naming the development manager as the one who decided.
func (s *Session) carryOutStartDecision(ctx context.Context, outcome *TrackerOutcome, workItemID string) {
	action := outcome.Action
	if s.options.Starts == nil {
		outcome.fail(errors.New("no way to record a decision to start an item directly is wired to this conversation, so nothing was recorded"))
		return
	}
	if err := s.options.Starts.RecordStart(ctx, workItemID, runstate.TriageDecision{
		Decision:     decisionStart,
		RunID:        runstate.StartDecisionKey(workItemID),
		Reason:       action.Reason,
		DecidedBy:    RoleTitle(s.state.Role),
		Conversation: s.state.ConversationID,
		Turn:         s.state.Turns,
	}); err != nil {
		outcome.refused(fmt.Errorf("starting %s directly was not recorded: %w", workItemID, err))
		return
	}
	note := s.trackerProvenance(triageVerbs[decisionStart], action.Reason)
	if _, err := s.options.Tracker.Update(ctx, workItemID, beads.WorkItemChange{AppendNotes: note}); err != nil {
		outcome.fail(err)
		s.settleTrackerNote(ctx, outcome, workItemID, note, "the decision recorded on the item")
		return
	}
	outcome.applied("recorded the decision to start %s directly; the harness starts one developer run on it into the next free developer slot, without the scheduler's listing of ready work, and the decision stands until then",
		workItemID)
}
