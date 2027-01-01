package chat

import (
	"slices"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/capability"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/toolcatalog"
	"github.com/mason-bryant/yoyodyne/internal/workflow/handoffs"
)

// MayGive reports whether a configured agent may hand work over by the act an
// entry of the list of handoffs names. It asks the tables a conversation checks
// before it carries the act out, so what it says of an agent is what that
// agent's conversation does. An entry given by a party rather than an act is
// not a conversation's to answer, and is false.
func MayGive(agent config.AgentConfig, gives handoffs.Giver) bool {
	if gives.Act == "" || gives.Only != "" && gives.Only != agent.Role {
		return false
	}
	act := string(gives.Act)
	if strings.HasPrefix(act, "yoyodyne-") {
		return mayGiveBlock(agent, act, gives.Scope)
	}
	everywhere := agent.Holds(trackerCapabilities[act])
	switch gives.Scope {
	case handoffs.InLane:
		// An agent with no lane has no item inside one (refuseOutsideLane).
		return !everywhere && strings.TrimSpace(agent.Lane) != "" && holdsLaneScoped(agent.Holds, act)
	case handoffs.Addressed:
		return !everywhere && holdsAddressed(agent.Holds, act)
	}
	return everywhere
}

// mayGiveBlock is whether the agent holds a tool that is asked for in a block.
// Documents are the one block with a tool for each scope.
func mayGiveBlock(agent config.AgentConfig, block string, scope handoffs.Scope) bool {
	documents := map[handoffs.Scope]capability.Capability{
		handoffs.ProductDocuments: capability.ArtifactProductMutate,
		handoffs.DesignDocuments:  capability.ArtifactDesignMutate,
	}
	registry := toolcatalog.Registry()
	for _, name := range registry.Names() {
		declared, known := registry.Lookup(name)
		if !known || declared.Tool == nil || declared.Tool.Block != block {
			continue
		}
		if only, scoped := documents[scope]; scoped && declared.Tool.ID != only {
			continue
		}
		if !slices.ContainsFunc(declared.Capabilities, func(needed capability.Capability) bool { return !agent.Holds(needed) }) {
			return true
		}
	}
	return false
}
