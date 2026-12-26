package toolcatalog

import (
	"slices"

	"github.com/mason-bryant/yoyodyne/internal/action"
	"github.com/mason-bryant/yoyodyne/internal/capability"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// The descriptors are the one statement of each tool's own limits, so the
// configuration asks them when it checks an agent's lowered limits
// (config.SetToolLimitCeiling).
func init() {
	config.SetToolLimitCeiling(func(id capability.Capability) (config.ToolLimits, bool) {
		registered, found := Registry().Lookup(string(id))
		if !found || registered.Tool == nil {
			return config.ToolLimits{}, false
		}
		return config.ToolLimits{RequestsPerReply: registered.Tool.Bounds.RequestsPerReply, RoundsPerMessage: registered.Tool.Bounds.RoundsPerMessage}, true
	})
}

// Held is what one agent holds: the capabilities it may use, and the limits its
// tools key lowered. It is how every reader of an agent's tools reads both, so
// a tool the key took away is never described, granted, or carried out, and a
// lowered limit is the one described and the one each request is checked
// against.
type Held struct {
	// Capabilities is the agent's set. Nil is its role's shipped bundle, for a
	// caller that has no configured agent to read.
	Capabilities []capability.Capability
	// Limits is the limits the agent's tools key lowered, by tool.
	Limits map[capability.Capability]config.ToolLimits
}

// HeldBy is what a configured agent holds: its own set where a role definition
// or its tools key narrowed it, its role's bundle otherwise, and whatever
// limits its tools key lowered.
func HeldBy(agent config.AgentConfig) Held {
	return Held{Capabilities: agent.HeldCapabilities(), Limits: agent.ToolLimits()}
}

// RoleHeld is what an agent of a shipped role holds with nothing narrowed.
func RoleHeld(role domain.AgentRole) Held {
	return Held{Capabilities: RoleHolds(role)}
}

// Holds reports whether the set carries one capability.
func (h Held) Holds(id capability.Capability) bool {
	return slices.Contains(h.Capabilities, id)
}

// Granted is the tools the agent holds, each at its own limits or the lower
// ones the agent's tools key set.
func (h Held) Granted() []action.Action[Call] {
	return Limited(GrantedHeld(h.Capabilities), h.Limits)
}

// RunGranted is the subset of Granted a delivery run carries out.
func (h Held) RunGranted() []action.Action[Call] {
	return Limited(RunGrantedHeld(h.Capabilities), h.Limits)
}

// Contract is the generated tools section of a conversation's instructions.
func (h Held) Contract() string { return contract(h.Granted()) }

// RunContract is the generated tools section of a run's instructions.
func (h Held) RunContract() string { return contract(h.RunGranted()) }

// Limited is granted with each tool's request and round limits lowered to the
// agent's own where it set one. A lowered limit is never above the tool's own,
// which loading the configuration already refuses, and is held to it here too
// so nothing reaching this from elsewhere can raise one.
func Limited(granted []action.Action[Call], limits map[capability.Capability]config.ToolLimits) []action.Action[Call] {
	if len(limits) == 0 {
		return granted
	}
	limited := make([]action.Action[Call], 0, len(granted))
	for _, registered := range granted {
		if registered.Tool == nil {
			limited = append(limited, registered)
			continue
		}
		if lowered, found := limits[registered.Tool.ID]; found {
			tool := *registered.Tool
			if lowered.RequestsPerReply > 0 {
				tool.Bounds.RequestsPerReply = min(tool.Bounds.RequestsPerReply, lowered.RequestsPerReply)
			}
			if lowered.RoundsPerMessage > 0 {
				tool.Bounds.RoundsPerMessage = min(tool.Bounds.RoundsPerMessage, lowered.RoundsPerMessage)
			}
			registered.Tool = &tool
		}
		limited = append(limited, registered)
	}
	return limited
}

// Lookup is the tool id among granted, with the limits granted carries for it.
func Lookup(granted []action.Action[Call], id capability.Capability) (action.Action[Call], bool) {
	for _, registered := range granted {
		if registered.Tool != nil && registered.Tool.ID == id {
			return registered, true
		}
	}
	return action.Action[Call]{}, false
}
