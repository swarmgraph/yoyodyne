package orchestrator

import (
	"slices"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/action"
	"github.com/mason-bryant/yoyodyne/internal/capability"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/toolcatalog"
)

// withoutTool is the developer role's shipped set less one tool.
func withoutTool(tool capability.Capability) []capability.Capability {
	return slices.DeleteFunc(shippedDeveloperTools().Capabilities, func(held capability.Capability) bool { return held == tool })
}

// namesTool reports whether a developer's run instructions offer tool: its
// heading in the generated tools section, or the block it is written in.
func namesTool(prompt string, tool capability.Capability, block string) bool {
	return strings.Contains(prompt, "(grant: "+string(tool)+";") || strings.Contains(prompt, "```"+block)
}

// A developer whose tools list, or whose role definition, took away the
// proposal or the report is not offered it in any of its run instructions, is
// refused it when it asks, and still has the other.
func TestADevelopersRunInstructionsListOnlyTheToolsItHolds(t *testing.T) {
	t.Parallel()

	whole := developerContract("/scratch", nil, gitworktree.DiffLimits{}, shippedDeveloperTools())
	if !namesTool(whole, capability.AmendmentPropose, "yoyodyne-amendment") || !namesTool(whole, capability.ReportFile, "yoyodyne-report") {
		t.Fatal("the shipped developer is offered neither block, so this test asserts nothing")
	}

	keep := []capability.Capability{capability.ReportFile, capability.RepositoryRead}
	listed := config.AgentConfig{Role: domain.RoleDeveloper, Tools: &config.AgentTools{Keep: &keep}}
	listed.Capabilities = slices.DeleteFunc(shippedDeveloperTools().Capabilities, func(held capability.Capability) bool {
		return held.Tool() && !slices.Contains(keep, held)
	})
	defined := config.AgentConfig{Role: domain.RoleDeveloper, Capabilities: withoutTool(capability.ReportFile),
		Definition: &config.AgentDefinition{Name: "quiet", Digest: "digest", Source: "/project/.yoyodyne/roles/quiet.yaml"}}

	for _, tc := range []struct {
		name          string
		agent         config.AgentConfig
		removed, kept capability.Capability
		removedBlock  string
		keptBlock     string
	}{
		{"a tools list", listed, capability.AmendmentPropose, capability.ReportFile, "yoyodyne-amendment", "yoyodyne-report"},
		{"a role definition", defined, capability.ReportFile, capability.AmendmentPropose, "yoyodyne-report", "yoyodyne-amendment"},
	} {
		pipeline := Pipeline{Config: config.Config{Agents: map[string]config.AgentConfig{"developer": tc.agent}}}
		held := pipeline.developerTools()
		prompts := map[string]string{
			"first attempt": developerPrompt("", "", "# Assigned work item\n", "/scratch", nil, gitworktree.DiffLimits{}, held),
			"check repair":  checkRepairPrompt("", "/scratch", nil, gitworktree.DiffLimits{}, held, runstate.CheckFailure{Command: "go test ./...", ExitCode: 1}, 1, 2),
			"account":       accountPrompt("", "/scratch", "no summary", nil, gitworktree.DiffLimits{}, held),
		}
		repair, err := repairPrompt("", "fix it", "/scratch", nil, gitworktree.DiffLimits{}, held, []runstate.Finding{{Severity: "major", Message: "fix"}}, 1, 3)
		if err != nil {
			t.Fatal(err)
		}
		prompts["review repair"] = repair
		for kind, prompt := range prompts {
			if namesTool(prompt, tc.removed, tc.removedBlock) {
				t.Errorf("%s: the %s instructions still offer %s", tc.name, kind, tc.removed)
			}
			if !namesTool(prompt, tc.kept, tc.keptBlock) {
				t.Errorf("%s: the %s instructions lost %s, which the agent still holds", tc.name, kind, tc.kept)
			}
			// The opening sentence names the proposal block only where the
			// agent holds it.
			if offersProposal := strings.Contains(prompt, "in the block described below"); offersProposal != held.Holds(capability.AmendmentPropose) {
				t.Errorf("%s: the %s instructions say a proposal block is described below = %v, holding amendment.propose = %v", tc.name, kind, offersProposal, held.Holds(capability.AmendmentPropose))
			}
		}
		granted := agentTools(domain.RoleDeveloper, tc.agent)
		if slices.ContainsFunc(granted, func(tool action.Action[toolcatalog.Call]) bool { return tool.Tool.ID == tc.removed }) {
			t.Errorf("%s: a run would carry out %s for the agent", tc.name, tc.removed)
		}
	}
}

// A limit the developer's tools key lowered is the one its run instructions
// give, and the one the run holds its reports to.
func TestADevelopersLoweredLimitIsTheOneDescribedAndHeldTo(t *testing.T) {
	t.Parallel()

	agent := config.AgentConfig{Role: domain.RoleDeveloper, Tools: &config.AgentTools{Bounds: map[capability.Capability]config.ToolLimits{capability.ReportFile: {RequestsPerReply: 2}}}}
	pipeline := Pipeline{Config: config.Config{Agents: map[string]config.AgentConfig{"developer": agent}}}
	prompt := developerContract("/scratch", nil, gitworktree.DiffLimits{}, pipeline.developerTools())
	if !strings.Contains(prompt, "at most 2 requests in one reply") {
		t.Fatal("the developer's instructions do not give the lowered report limit")
	}
	report, found := toolcatalog.Lookup(agentTools(domain.RoleDeveloper, agent), capability.ReportFile)
	if !found || report.Tool.Bounds.RequestsPerReply != 2 {
		t.Fatalf("the run would hold reports to %+v, want two a reply", report.Tool)
	}
	whole, _ := toolcatalog.Lookup(agentTools(domain.RoleDeveloper, config.AgentConfig{Role: domain.RoleDeveloper}), capability.ReportFile)
	if whole.Tool.Bounds.RequestsPerReply <= 2 {
		t.Fatalf("the shipped report limit is %d, so this test asserts nothing", whole.Tool.Bounds.RequestsPerReply)
	}
}
