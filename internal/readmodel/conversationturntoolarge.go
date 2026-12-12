package readmodel

// A role's conversation that cannot take a turn because the turn, with
// everything that may be shortened shortened, is still past the limit on one
// turn's input. The conversation records the refusal (runstate.TurnTooLarge)
// and the first turn the provider serves clears it; this is how status says
// the conversation is stopped, whose role it is, and how large the turn was.

import (
	"fmt"
	"sort"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// ConversationTurnTooLarge is one conversation whose latest turn was refused
// as too large to send.
type ConversationTurnTooLarge struct {
	ConversationID string                `json:"conversation_id"`
	Role           domain.AgentRole      `json:"role"`
	Agent          string                `json:"agent,omitempty"`
	Refused        runstate.TurnTooLarge `json:"refused"`
}

// Says is the stop as a sentence: whose conversation, since when, how many
// turns, and the sizes.
func (c ConversationTurnTooLarge) Says() string {
	who := "the " + c.Role.Title() + "'s conversation"
	if c.Agent != "" && c.Agent != string(c.Role) {
		who = fmt.Sprintf("the conversation with %s (%s)", c.Agent, c.Role.Title())
	}
	return fmt.Sprintf("%s %s is stopped: %s not sent since %s, because the latest was %d bytes with everything that may be shortened shortened, and one turn may carry at most %d; latest: %s",
		who, c.ConversationID, count(c.Refused.Refusals, "turn"), localMoment(c.Refused.FirstAt),
		c.Refused.RequestBytes, c.Refused.LimitBytes, singleLine(c.Refused.Problem, maxRefusalBytes))
}

// ConversationsTurnTooLarge is an entry for each conversation whose latest turn
// was refused as too large, in conversation order.
func ConversationsTurnTooLarge(conversations []runstate.Conversation) []Attention {
	var entries []Attention
	for _, conversation := range conversations {
		if conversation.TurnTooLarge == nil {
			continue
		}
		stopped := ConversationTurnTooLarge{
			ConversationID: conversation.ConversationID,
			Role:           conversation.Role,
			Agent:          conversation.Agent,
			Refused:        *conversation.TurnTooLarge,
		}
		entries = append(entries, resolved(Attention{Kind: AttentionTurnTooLarge, ID: conversation.ConversationID, TurnTooLarge: &stopped}))
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].ID < entries[j].ID })
	return entries
}

// readConversationsTurnTooLarge reads the recorded conversations for it. A
// reading that cannot list the conversations says nothing here: the working
// line already says they could not be read.
func readConversationsTurnTooLarge(sources Sources) []Attention {
	if sources.Conversations == nil {
		return nil
	}
	recorded, err := sources.Conversations.Recorded()
	if err != nil {
		return nil
	}
	return ConversationsTurnTooLarge(recorded)
}
