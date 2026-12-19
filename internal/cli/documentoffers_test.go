package cli

import (
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// Only a conversation holding a write with no publication on it is opened for
// an offer: one whose every write is confirmed has nothing to offer.
func TestOnlyAConversationHoldingAnUnconfirmedWriteIsOffered(t *testing.T) {
	t.Parallel()

	confirmed := runstate.PendingWrite{ID: "document-1.1", Publication: &runstate.DocumentPublication{WriteID: "document-1.1"}}
	held := runstate.PendingWrite{ID: "document-2.1", WaitsBehind: "its earlier revision document-1.1 is being published in run run-1"}
	for name, test := range map[string]struct {
		writes []runstate.PendingWrite
		want   bool
	}{
		"no writes":              {nil, false},
		"every write confirmed":  {[]runstate.PendingWrite{confirmed}, false},
		"one write held back":    {[]runstate.PendingWrite{confirmed, held}, true},
		"one write for a person": {[]runstate.PendingWrite{{ID: "document-3.1"}}, true},
	} {
		if got := holdsUnconfirmedWrite(runstate.Conversation{PendingWrites: test.writes}); got != test.want {
			t.Errorf("%s: offered = %v, want %v", name, got, test.want)
		}
	}
}

// A record is opened as the agent it belongs to: a configured agent by name,
// the role's own agent for a record named for the role, and the architect for
// her document upkeep conversation.
func TestAnOfferedConversationIsOpenedAsTheAgentItBelongsTo(t *testing.T) {
	t.Parallel()

	agents := map[string]struct{}{"architect": {}, "lane-pm": {}}
	for _, test := range []struct {
		identity runstate.ConversationIdentity
		agent    string
		upkeep   bool
	}{
		{runstate.ConversationIdentity{Agent: "architect", Role: domain.RoleArchitect}, "", false},
		{runstate.ConversationIdentity{Role: domain.RoleProductManager}, "", false},
		{runstate.ConversationIdentity{Agent: "lane-pm", Role: domain.RoleProgramManager}, "lane-pm", false},
		{runstate.ConversationIdentity{Agent: UpkeepConversationName("architect"), Role: domain.RoleArchitect}, "architect", true},
	} {
		agent, upkeep := offerAgent(agents, test.identity)
		if agent != test.agent || upkeep != test.upkeep {
			t.Errorf("%s: opened as %q (upkeep %v), want %q (upkeep %v)", test.identity, agent, upkeep, test.agent, test.upkeep)
		}
	}
}
