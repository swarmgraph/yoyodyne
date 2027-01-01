package chat

import (
	"slices"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/capability"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/workflow/handoffs"
)

// What MayGive says of a role is what that role's conversation would carry out.
func TestMayGiveAgreesWithTheConversation(t *testing.T) {
	t.Parallel()
	for _, role := range ConversationalRoles() {
		authority, _ := AuthorityFor(role)
		agent := config.AgentConfig{Role: role, Lane: testLane}
		for _, entry := range handoffs.All() {
			act := string(entry.Gives.Act)
			var want bool
			switch {
			case act == "" || entry.Gives.Only != "" && entry.Gives.Only != role:
			case entry.Gives.Act == handoffs.Concern:
				want = authority.Concerns
			case entry.Gives.Act == handoffs.Proposal:
				want = authority.Proposals
			case entry.Gives.Act == handoffs.Report:
				want = true
			case entry.Gives.Act == handoffs.LaneReport:
				want = authority.LaneReport
			case entry.Gives.Act == handoffs.PassRequest:
				want = authority.PassRequests
			case entry.Gives.Act == handoffs.Amendment:
				want = authority.Amendments
			case entry.Gives.Scope == handoffs.ProductDocuments:
				want = role == domain.RoleProductManager
			case entry.Gives.Scope == handoffs.DesignDocuments:
				want = role == domain.RoleArchitect
			case entry.Gives.Scope == handoffs.InLane:
				want = authority.LaneScoped(act)
			case entry.Gives.Scope == handoffs.Addressed:
				want = authority.AddressedOnly(act)
			default:
				want = authority.MayAct(act) && !authority.LaneScoped(act) && !authority.AddressedOnly(act)
			}
			if got := MayGive(agent, entry.Gives); got != want {
				t.Errorf("MayGive(%s, %q) = %v, want %v", role, entry.ID, got, want)
			}
		}
	}
}

func TestMayGiveAsksTheAgentAndNotItsRole(t *testing.T) {
	t.Parallel()
	held := func(role domain.AgentRole, without capability.Capability) config.AgentConfig {
		agent := config.AgentConfig{Role: role, Definition: &config.AgentDefinition{Name: "narrowed"}}
		for _, each := range capability.All() {
			if each != without && (config.AgentConfig{Role: role}).Holds(each) {
				agent.Capabilities = append(agent.Capabilities, each)
			}
		}
		return agent
	}
	triage := handoffs.Find(handoffs.RepairDecided).Gives
	if !MayGive(held(domain.RoleDevelopmentManager, ""), triage) || MayGive(held(domain.RoleDevelopmentManager, capability.WorkTriage), triage) {
		t.Error("an agent whose definition takes triage away may still decide")
	}
	if slices.ContainsFunc(handoffs.All(), func(entry handoffs.Entry) bool {
		return entry.Gives.Scope == handoffs.InLane && MayGive(config.AgentConfig{Role: domain.RoleProgramManager}, entry.Gives)
	}) {
		t.Error("a program manager with no lane may act inside one")
	}
}
