package cli

// The scheduler's offer of a conversation's held-back document writes
// (orchestrator.ScheduleOffers; docs/designs/confirming-waiting-documents.md).

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// conversationOffers is how a pull offers a conversation's held-back document
// writes: the conversation store, read without any hold, says which
// conversations hold one, and each is opened with the options `yoyo chat` uses,
// with no briefing gathered and no turn taken.
type conversationOffers struct {
	parts  components
	stderr io.Writer
}

// Waiting names every conversation whose saved record holds a write that is
// neither decided nor confirmed. A decided write leaves the record, so that is
// a write with no publication on it. A record that will not decode is passed
// over: the conversation's own next message meets it.
func (o conversationOffers) Waiting() ([]runstate.ConversationIdentity, error) {
	store, err := runstate.NewConversationStore(o.parts.stateRoot, o.parts.config.Product.ID)
	if err != nil {
		return nil, err
	}
	conversations, _, err := store.RecordedReadable()
	if err != nil {
		return nil, err
	}
	var waiting []runstate.ConversationIdentity
	for _, conversation := range conversations {
		if holdsUnconfirmedWrite(conversation) {
			waiting = append(waiting, runstate.ConversationIdentity{Agent: conversation.Agent, Role: conversation.Role})
		}
	}
	return waiting, nil
}

func holdsUnconfirmedWrite(conversation runstate.Conversation) bool {
	for _, write := range conversation.PendingWrites {
		if write.Publication == nil {
			return true
		}
	}
	return false
}

// Offer takes the conversation's hold without waiting for it, opens the
// conversation with no briefing and no turn, runs the document step a message
// starts with, which saves the conversation, and puts the hold down. A
// conversation a turn holds is reported as not offered.
func (o conversationOffers) Offer(ctx context.Context, identity runstate.ConversationIdentity) (bool, error) {
	stderr := o.stderr
	if stderr == nil {
		stderr = io.Discard
	}
	prepared, err := o.prepare(ctx, identity, stderr)
	if err != nil {
		return false, err
	}
	hold, err := prepared.store.TryClaim(prepared.identity)
	if errors.Is(err, runstate.ErrConversationHeld) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer hold.Release()
	session, err := prepared.open(ctx, hold, false, false, stderr)
	if err != nil {
		return false, err
	}
	if err := session.PublishDocuments(ctx); err != nil {
		return true, err
	}
	return true, nil
}

// prepare resolves the conversation a record names to the agent that fills it
// (offerAgent) and readies it to open with no briefing.
func (o conversationOffers) prepare(ctx context.Context, identity runstate.ConversationIdentity, stderr io.Writer) (preparedChat, error) {
	agent, upkeep := offerAgent(o.parts.config.Agents, identity)
	prepared, err := prepareChat(ctx, identity.Role, agent, o.parts.configPath, stderr)
	if err != nil {
		return preparedChat{}, fmt.Errorf("open the %s conversation %s: %w", identity.Role, identity, err)
	}
	if upkeep {
		prepared.identity = identity
		prepared.spendPhase = runstate.SpendPhaseDocumentUpkeep
	}
	// No conversation opens with a briefing gathered: it takes no turn here, so
	// it lists nothing for a picture nobody reads.
	return prepared, nil
}

// offerAgent is the agent a conversation record belongs to: a configured agent
// by its name, the role's own agent (named "") for a record that names none or
// names the role, and the architect whose document upkeep conversation it is
// for a record kept under that conversation's name (UpkeepConversationName).
func offerAgent[A any](agents map[string]A, identity runstate.ConversationIdentity) (string, bool) {
	agent := strings.TrimSpace(identity.Agent)
	if agent == string(identity.Role) {
		agent = ""
	}
	if identity.Role == domain.RoleArchitect && agent != "" {
		if _, configured := agents[agent]; !configured {
			if architect, found := strings.CutSuffix(agent, UpkeepConversationName("")); found && architect != "" {
				return architect, true
			}
		}
	}
	return agent, false
}
