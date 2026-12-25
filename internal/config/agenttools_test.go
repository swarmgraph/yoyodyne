package config

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/capability"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

func withAgentTools(agent, tools string) string {
	return strings.Replace(mcpProject, "  "+agent+":\n", "  "+agent+":\n    tools: "+tools+"\n", 1)
}

// A tools list keeps only the tools it names, leaves every capability that is
// not a tool alone, and is read by Holds and by HeldCapabilities, which every
// other reader goes through.
func TestAnAgentsToolsListNarrowsWhatItHolds(t *testing.T) {
	t.Parallel()

	resolved, err := DecodeResolved(strings.NewReader(withAgentTools("developers", "[report.file, repository.read]")))
	if err != nil {
		t.Fatalf("DecodeResolved() error = %v", err)
	}
	developer := resolved.Config.Agents["developers"]
	if !developer.OwnToolSet() || developer.Tools == nil || developer.Tools.Keep == nil || len(*developer.Tools.Keep) != 2 {
		t.Fatalf("developer tools = %v, want the list it states", developer.Tools)
	}
	if !developer.Holds(capability.ReportFile) || !developer.Holds(capability.RepositoryRead) {
		t.Fatal("the narrowed developer lost a tool its list names")
	}
	for _, removed := range []capability.Capability{capability.AmendmentPropose, capability.MCPRead, capability.WorkItemRead} {
		if developer.Holds(removed) || slices.Contains(developer.HeldCapabilities(), removed) {
			t.Fatalf("the narrowed developer still holds %s", removed)
		}
	}
	// What the harness does for the run is not a tool, so no list removes it.
	if !developer.Holds(capability.WorktreeMutate) || developer.Posture() != (AgentConfig{Role: domain.RoleDeveloper}).Posture() {
		t.Fatal("the tools list took away the developer's worktree write")
	}
	if got := resolved.Origins["agents.developers.capabilities"]; got != OriginAgentTools {
		t.Fatalf("capabilities origin = %q, want the tools list named", got)
	}
	encoded, err := json.Marshal(developer)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"tools":{"keep":["report.file","repository.read"]}`) || strings.Contains(string(encoded), `"amendment.propose"`) {
		t.Fatalf("the agent as reported = %s, want its list and none of what it left out", encoded)
	}

	// An agent with no list holds its role's bundle whole, and an empty list
	// holds no tool at all.
	if reviewer := resolved.Config.Agents["reviewer"]; reviewer.OwnToolSet() || !reviewer.Holds(capability.ReportFile) {
		t.Fatalf("an agent with no tools list = %+v, want its role's bundle", reviewer)
	}
	empty, err := Decode(strings.NewReader(withAgentTools("reviewer", "[]")))
	if err != nil {
		t.Fatalf("Decode() of an empty list error = %v", err)
	}
	if reviewer := empty.Agents["reviewer"]; !reviewer.OwnToolSet() || reviewer.Holds(capability.ReportFile) || !reviewer.Holds(capability.ReviewVerdict) {
		t.Fatalf("an agent with an empty tools list = %v, want no tool and its verdict kept", reviewer.Capabilities)
	}
}

// A name the agent does not already hold is refused when the file loads, and
// so is anything that is not a tool, a name twice, and an MCP list whose class
// the tools list left out.
func TestAnAgentsToolsListIsRefusedWhereItWouldWiden(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, document, want string
	}{
		{"a tool the role does not hold", withAgentTools("developers", "[report.file, backlog.admit]"),
			`agent "developers" tools names "backlog.admit", which the developer role does not hold; the tools key only narrows what an agent holds and never widens it`},
		{"a name the harness does not have", withAgentTools("reviewer", "[report.write]"),
			`agent "reviewer" tools names "report.write", which is not a tool the harness has`},
		{"something that is not a tool", withAgentTools("developers", "[worktree.mutate]"),
			`agent "developers" tools names "worktree.mutate", which is something the harness does for the role rather than a tool the agent asks for, so the tools key neither names nor removes it`},
		{"a tool twice", withAgentTools("reviewer", "[report.file, report.file]"),
			`agent "reviewer" tools names "report.file" twice`},
		{"an MCP list the tools list left out", withAgentTools("pm", "[report.file]\n    mcp_tools: [mail.search]"),
			`agent "pm" mcp_tools names "mail.search", a read tool, and the agent's tools list leaves out mcp.read`},
	} {
		_, err := Decode(strings.NewReader(tc.document))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: Decode() error = %v, want %q", tc.name, err, tc.want)
		}
	}
}

// A tools list narrows a role definition's set exactly as it narrows a shipped
// role's, and may not name a tool the definition removed.
func TestAnAgentsToolsListNarrowsARoleDefinition(t *testing.T) {
	t.Parallel()
	project := t.TempDir()
	writeProject(t, project, minimalProjectConfig+"agents:\n  developer:\n    role: quiet\n    tools: [report.file, repository.read]\n  other:\n    role: quiet\n    tools: [amendment.propose]\n", nil)
	directory := filepath.Join(project, DirectoryName)
	writeRoleDefinition(t, directory, "quiet", "extends: developer\ntools:\n  remove: [amendment.propose]\n")
	activated := func(Resolved) (RoleActivationCheck, error) {
		return func(RoleDefinition) error { return nil }, nil
	}
	_, err := LoadResolvedActivated(filepath.Join(directory, FileName), activated)
	want := `agent "other" tools names "amendment.propose", which role definition "quiet" does not hold`
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("LoadResolvedActivated() error = %v, want %q", err, want)
	}

	writeProject(t, project, minimalProjectConfig+"agents:\n  developer:\n    role: quiet\n    tools: [report.file, repository.read]\n", nil)
	resolved, err := LoadResolvedActivated(filepath.Join(directory, FileName), activated)
	if err != nil {
		t.Fatalf("LoadResolvedActivated() error = %v", err)
	}
	developer := resolved.Config.Agents["developer"]
	if developer.Definition == nil || !developer.Holds(capability.ReportFile) || developer.Holds(capability.WorkItemRead) || developer.Holds(capability.AmendmentPropose) {
		t.Fatalf("developer = %v, want the definition's set narrowed to its list", developer.Capabilities)
	}
	if got := resolved.Origins["agents.developer.capabilities"]; got != OriginAgentTools {
		t.Fatalf("capabilities origin = %q", got)
	}
}

// The mapping form takes tools away with deny exactly as the list form keeps
// them, and refuses keep and deny together, a denied tool the role does not
// hold, and a key it does not know.
func TestAnAgentsToolsKeyMayDenyTools(t *testing.T) {
	t.Parallel()

	cfg, err := Decode(strings.NewReader(withAgentTools("developers", "{deny: [amendment.propose]}")))
	if err != nil {
		t.Fatalf("Decode() error = %v", err)
	}
	developer := cfg.Agents["developers"]
	if !developer.OwnToolSet() || developer.Holds(capability.AmendmentPropose) || !developer.Holds(capability.ReportFile) || !developer.Holds(capability.WorktreeMutate) {
		t.Fatalf("developer = %v, want everything but the proposal", developer.Capabilities)
	}
	for _, tc := range []struct{ document, want string }{
		{withAgentTools("developers", "{keep: [report.file], deny: [amendment.propose]}"), `agent "developers" tools names both keep and deny`},
		{withAgentTools("developers", "{deny: [backlog.admit]}"), `agent "developers" tools.deny names "backlog.admit", which the developer role does not hold`},
		{withAgentTools("developers", "{remove: [report.file]}"), `tools has no key "remove"; it takes keep, deny, and bounds`},
		{withAgentTools("developers", "{bounds: {report.file: {bytes_per_reply: 10}}}"), `tools.bounds.report.file has no limit "bytes_per_reply"`},
		{withAgentTools("developers", "report.file"), "tools must be a list of the tools the agent keeps, or a mapping of keep, deny, and bounds"},
	} {
		if _, err := Decode(strings.NewReader(tc.document)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("Decode() error = %v, want %q", err, tc.want)
		}
	}
}

// A lowered limit has to name a tool the agent still holds and lower
// something, and this package alone cannot read a tool's own limits, so it
// refuses every lowered limit rather than accept one it cannot check; the
// check against the tool's own is in internal/toolcatalog's tests.
func TestAnAgentsLoweredLimitsAreRefusedWhereTheyCannotBeHeld(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct{ document, want string }{
		{withAgentTools("developers", "{deny: [report.file], bounds: {report.file: {requests_per_reply: 1}}}"), `agent "developers" tools.bounds names "report.file", which the agent does not hold, so it has no limit to lower`},
		{withAgentTools("developers", "{bounds: {report.file: {}}}"), `agent "developers" tools.bounds names "report.file" and lowers nothing`},
		{withAgentTools("developers", "{bounds: {report.file: {requests_per_reply: -1}}}"), "with a limit below zero"},
		{withAgentTools("developers", "{bounds: {mcp.read: {requests_per_reply: 1}}}"), "whose calls are limited by the MCP call code"},
		{withAgentTools("developers", "{bounds: {report.file: {requests_per_reply: 1}}}"), "this reader of the configuration cannot read the tool's own limits"},
	} {
		if _, err := Decode(strings.NewReader(tc.document)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("Decode() error = %v, want %q", err, tc.want)
		}
	}
}
