package config

// An agent block's tools: which of the tools its role, or the role definition
// it fills, already holds one agent keeps, and how far each tool's limits are
// lowered for it.
//
// The key only ever narrows. A tool the agent does not already hold is refused
// when the file loads rather than granted, a limit above the tool's own is
// refused rather than raised, and a capability that is not a tool
// (capability.NotTools), such as writing the run's worktree, is neither named
// here nor removed by it, so narrowing the tools never changes what a run may
// do to its checkout. That is the invariant configuration-never-grants-authority:
// the key selects among what trusted Go code already gave the role, and nothing
// here names authority of its own.
//
// It is written in one of two forms. A list is the tools the agent keeps:
//
//	tools: [report.file, repository.read]
//
// A mapping says the same with `keep`, or names the tools taken away with
// `deny`, and lowers limits with `bounds`:
//
//	tools:
//	  deny: [amendment.propose]
//	  bounds:
//	    report.file: {requests_per_reply: 2}
//
// An agent with no key holds its role's or definition's tools whole, at their
// own limits. Every reader of what an agent holds (Holds, the conversation's
// authority table and tools section, the developer's and reviewer's run
// instructions, the checks on each request, and `yoyo config show`) reads the
// narrowed set and the lowered limits, through toolcatalog.HeldBy.

import (
	"fmt"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/mason-bryant/yoyodyne/internal/capability"
	"github.com/mason-bryant/yoyodyne/internal/rolecapability"
)

// AgentTools is an agent block's tools key as written: the tools it keeps, or
// the tools it takes away, and the limits it lowers.
type AgentTools struct {
	// Keep is the whole of the tools the agent keeps, and nil where the block
	// names none. A stated list, even an empty one, takes away every tool it
	// leaves out.
	Keep *[]capability.Capability `yaml:"keep,omitempty" json:"keep,omitempty"`
	// Deny is the tools the agent does not hold of those its role or definition
	// holds. A block names either Keep or Deny, never both.
	Deny []capability.Capability `yaml:"deny,omitempty" json:"deny,omitempty"`
	// Bounds lowers the limits of tools the agent still holds. A limit not
	// stated, or stated as zero, is the tool's own.
	Bounds map[capability.Capability]ToolLimits `yaml:"bounds,omitempty" json:"bounds,omitempty"`
}

// ToolLimits is how far one agent's use of one tool is held below the tool's
// own limits: how many requests one reply may make, and how many rounds of
// requests and results one message may take. Zero is the tool's own limit. The
// byte limits a tool returns evidence within are not lowered here, because not
// every tool measures what it hands back where these limits are checked.
type ToolLimits struct {
	RequestsPerReply int `yaml:"requests_per_reply,omitempty" json:"requests_per_reply,omitempty"`
	RoundsPerMessage int `yaml:"rounds_per_message,omitempty" json:"rounds_per_message,omitempty"`
}

// UnmarshalYAML reads the list form as Keep and the mapping form strictly: a
// key it does not know refuses the file, as an unknown key anywhere else does.
func (t *AgentTools) UnmarshalYAML(node *yaml.Node) error {
	switch node.Kind {
	case yaml.SequenceNode:
		var keep []capability.Capability
		if err := node.Decode(&keep); err != nil {
			return err
		}
		*t = AgentTools{Keep: &keep}
		return nil
	case yaml.MappingNode:
		for index := 0; index+1 < len(node.Content); index += 2 {
			switch key := node.Content[index].Value; key {
			case "keep", "deny", "bounds":
			default:
				return fmt.Errorf("line %d: tools has no key %q; it takes keep, deny, and bounds", node.Content[index].Line, key)
			}
		}
		for index := 0; index+1 < len(node.Content); index += 2 {
			if node.Content[index].Value != "bounds" {
				continue
			}
			for limit := 0; limit+1 < len(node.Content[index+1].Content); limit += 2 {
				for field := 0; field+1 < len(node.Content[index+1].Content[limit+1].Content); field += 2 {
					switch name := node.Content[index+1].Content[limit+1].Content[field]; name.Value {
					case "requests_per_reply", "rounds_per_message":
					default:
						return fmt.Errorf("line %d: tools.bounds.%s has no limit %q; it takes requests_per_reply and rounds_per_message", name.Line, node.Content[index+1].Content[limit].Value, name.Value)
					}
				}
			}
		}
		type plain AgentTools
		var decoded plain
		if err := node.Decode(&decoded); err != nil {
			return err
		}
		*t = AgentTools(decoded)
		return nil
	default:
		return fmt.Errorf("line %d: tools must be a list of the tools the agent keeps, or a mapping of keep, deny, and bounds", node.Line)
	}
}

// narrows reports whether the key takes any tool away.
func (t *AgentTools) narrows() bool {
	return t != nil && (t.Keep != nil || len(t.Deny) > 0)
}

// trimmed is the key with every name's surrounding space removed, as every
// other list of names in the file is read.
func (t AgentTools) trimmed() AgentTools {
	trim := func(names []capability.Capability) []capability.Capability {
		out := make([]capability.Capability, 0, len(names))
		for _, name := range names {
			out = append(out, capability.Capability(strings.TrimSpace(string(name))))
		}
		return out
	}
	trimmed := AgentTools{}
	if t.Keep != nil {
		keep := trim(*t.Keep)
		trimmed.Keep = &keep
	}
	if t.Deny != nil {
		trimmed.Deny = trim(t.Deny)
	}
	if t.Bounds != nil {
		trimmed.Bounds = make(map[capability.Capability]ToolLimits, len(t.Bounds))
		for tool, limits := range t.Bounds {
			trimmed.Bounds[capability.Capability(strings.TrimSpace(string(tool)))] = limits
		}
	}
	return trimmed
}

// OwnToolSet reports whether this agent is held to its own capability set
// rather than its shipped role's bundle: it fills a role definition, or its
// tools key takes a tool away.
func (a AgentConfig) OwnToolSet() bool {
	return a.Definition != nil || a.Tools.narrows()
}

// HeldCapabilities is everything the harness may do on this agent's behalf:
// its own set where a role definition or its tools key narrowed it, and its
// shipped role's bundle otherwise.
func (a AgentConfig) HeldCapabilities() []capability.Capability {
	if a.OwnToolSet() {
		return append([]capability.Capability{}, a.Capabilities...)
	}
	bundle, _ := rolecapability.MustDefault().Bundle(a.Role)
	return append([]capability.Capability{}, bundle.Holds...)
}

// ToolLimits is the limits this agent's tools key lowers, by tool, and nil
// where it lowers none.
func (a AgentConfig) ToolLimits() map[capability.Capability]ToolLimits {
	if a.Tools == nil || len(a.Tools.Bounds) == 0 {
		return nil
	}
	limits := make(map[capability.Capability]ToolLimits, len(a.Tools.Bounds))
	for tool, limit := range a.Tools.Bounds {
		limits[tool] = limit
	}
	return limits
}

// narrowTools is held with every tool the key takes away removed. A key that
// takes nothing away leaves held as it is; a capability that is not a tool
// always stays; and a name the agent does not hold is never added, which is
// what makes the key unable to widen anything whatever it says.
func narrowTools(held []capability.Capability, tools *AgentTools) []capability.Capability {
	if !tools.narrows() {
		return held
	}
	narrowed := make([]capability.Capability, 0, len(held))
	for _, candidate := range held {
		kept := !slices.Contains(tools.Deny, candidate)
		if tools.Keep != nil {
			kept = slices.Contains(*tools.Keep, candidate)
		}
		if !candidate.Tool() || kept {
			narrowed = append(narrowed, candidate)
		}
	}
	return narrowed
}

// toolLimitCeiling answers a tool's own limits from its descriptor. The
// descriptors are built in internal/toolcatalog, which depends on this package,
// so that package sets it as it initialises; a reader of the configuration
// built without it refuses every lowered limit rather than accept one it cannot
// hold to the tool's own.
var toolLimitCeiling func(capability.Capability) (ToolLimits, bool)

// SetToolLimitCeiling is how internal/toolcatalog tells this package each
// tool's own limits. It is called once, as that package initialises.
func SetToolLimitCeiling(ceiling func(capability.Capability) (ToolLimits, bool)) {
	toolLimitCeiling = ceiling
}

// agentToolProblems refuses an agent's tools key naming anything but a tool
// its role or definition holds, a tool twice, keep and deny together, a limit
// for a tool it no longer holds, and a limit above the tool's own, naming the
// agent, the tool and why.
func agentToolProblems(agent string, configured AgentConfig) []string {
	if configured.Tools == nil {
		return nil
	}
	tools := configured.Tools
	before := configured.heldBeforeTools
	if before == nil {
		before = configured.Capabilities
	}
	held := fmt.Sprintf("the %s role", configured.Role)
	if configured.Definition != nil {
		held = fmt.Sprintf("role definition %q", configured.Definition.Name)
	}
	var problems []string
	if tools.Keep != nil && len(tools.Deny) > 0 {
		problems = append(problems, fmt.Sprintf("agent %q tools names both keep and deny; name the tools it keeps or the tools it takes away, not both", agent))
	}
	names := func(key string, list []capability.Capability) {
		seen := map[capability.Capability]bool{}
		for _, tool := range list {
			said := fmt.Sprintf("agent %q tools%s names %q", agent, key, tool)
			switch {
			case !tool.Known():
				problems = append(problems, said+", which is not a tool the harness has")
			case !tool.Tool():
				problems = append(problems, said+", which is something the harness does for the role rather than a tool the agent asks for, so the tools key neither names nor removes it")
			case seen[tool]:
				problems = append(problems, said+" twice")
			case !slices.Contains(before, tool):
				problems = append(problems, fmt.Sprintf("%s, which %s does not hold; the tools key only narrows what an agent holds and never widens it", said, held))
			}
			seen[tool] = true
		}
	}
	if tools.Keep != nil {
		names("", *tools.Keep)
	}
	names(".deny", tools.Deny)
	limited := make([]capability.Capability, 0, len(tools.Bounds))
	for tool := range tools.Bounds {
		limited = append(limited, tool)
	}
	slices.Sort(limited)
	for _, tool := range limited {
		limits := tools.Bounds[tool]
		said := fmt.Sprintf("agent %q tools.bounds names %q", agent, tool)
		if !tool.Known() || !tool.Tool() {
			problems = append(problems, said+", which is not a tool the harness has")
			continue
		}
		if !slices.Contains(configured.Capabilities, tool) {
			problems = append(problems, said+", which the agent does not hold, so it has no limit to lower")
			continue
		}
		if tool == capability.MCPRead || tool == capability.MCPAct {
			problems = append(problems, said+", whose calls are limited by the MCP call code rather than by the limits a tools key lowers, so a limit here would not be held to")
			continue
		}
		if limits.RequestsPerReply < 0 || limits.RoundsPerMessage < 0 {
			problems = append(problems, said+" with a limit below zero; a limit is a count of at least one")
			continue
		}
		if limits == (ToolLimits{}) {
			problems = append(problems, said+" and lowers nothing; give requests_per_reply or rounds_per_message, or leave the tool out")
			continue
		}
		if toolLimitCeiling == nil {
			problems = append(problems, said+", and this reader of the configuration cannot read the tool's own limits to hold the lowered one to them")
			continue
		}
		own, found := toolLimitCeiling(tool)
		if !found {
			problems = append(problems, said+", which has no limits of its own to lower")
			continue
		}
		if limits.RequestsPerReply > own.RequestsPerReply {
			problems = append(problems, fmt.Sprintf("%s with requests_per_reply %d, above the tool's own %d; a limit here only lowers the tool's own and never raises it", said, limits.RequestsPerReply, own.RequestsPerReply))
		}
		if limits.RoundsPerMessage > own.RoundsPerMessage {
			problems = append(problems, fmt.Sprintf("%s with rounds_per_message %d, above the tool's own %d; a limit here only lowers the tool's own and never raises it", said, limits.RoundsPerMessage, own.RoundsPerMessage))
		}
	}
	return problems
}

// agentToolsProblems is agentToolProblems for every configured agent.
func (c Config) agentToolsProblems() []string {
	var problems []string
	for _, name := range sortedNames(c.Agents) {
		problems = append(problems, agentToolProblems(name, c.Agents[name])...)
	}
	return problems
}
