package toolcatalog

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/capability"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// heldProject is a configuration with one developer agent whose tools key is
// tools.
func heldProject(tools string) string {
	return `version: 1
product:
  id: yoyodyne
  repository: .
execution:
  max_concurrent_developers: 1
  worktree_root: auto
approvals:
  brief: human
  goals: human
  designs: automatic
  integration: human
checks:
  - go test ./...
agents:
  developers:
    role: developer
    backend: claude-code
    model: opus
    tools: ` + tools + `
`
}

// A limit the tools key lowers is held to the tool's own, read from its
// descriptor: one above it refuses the file, and one below it is the limit the
// agent's granted tools carry and its instructions describe.
func TestAnAgentsLoweredLimitIsHeldToTheToolsOwn(t *testing.T) {
	t.Parallel()

	own, _ := Registry().Lookup(string(capability.ReportFile))
	above := own.Tool.Bounds.RequestsPerReply + 1
	_, err := config.Decode(strings.NewReader(heldProject("{bounds: {report.file: {requests_per_reply: " + itoa(above) + "}}}")))
	if err == nil || !strings.Contains(err.Error(), "above the tool's own") {
		t.Fatalf("Decode() of a raised limit error = %v, want it refused", err)
	}
	_, err = config.Decode(strings.NewReader(heldProject("{bounds: {report.file: {rounds_per_message: " + itoa(own.Tool.Bounds.RoundsPerMessage+1) + "}}}")))
	if err == nil || !strings.Contains(err.Error(), "rounds_per_message") {
		t.Fatalf("Decode() of a raised round limit error = %v, want it refused", err)
	}

	cfg, err := config.Decode(strings.NewReader(heldProject("{bounds: {report.file: {requests_per_reply: 1}}}")))
	if err != nil {
		t.Fatalf("Decode() of a lowered limit error = %v", err)
	}
	held := HeldBy(cfg.Agents["developers"])
	if !held.Holds(capability.ReportFile) {
		t.Fatal("lowering a limit took the tool away")
	}
	report, found := Lookup(held.Granted(), capability.ReportFile)
	if !found || report.Tool.Bounds.RequestsPerReply != 1 || report.Tool.Bounds.RoundsPerMessage != own.Tool.Bounds.RoundsPerMessage {
		t.Fatalf("granted report tool = %+v, want one request a reply and its own rounds", report.Tool)
	}
	if !strings.Contains(held.RunContract(), "at most 1 request in one reply") || strings.Contains(RoleHeld(domain.RoleDeveloper).RunContract(), "at most 1 request in one reply") {
		t.Fatal("the run instructions do not give the lowered limit, or the shipped ones already did")
	}
	// Nothing reaching Limited can raise a limit, whatever it is handed.
	raised := Limited(GrantedHeld(held.Capabilities), map[capability.Capability]config.ToolLimits{capability.ReportFile: {RequestsPerReply: above}})
	if tool, _ := Lookup(raised, capability.ReportFile); tool.Tool.Bounds.RequestsPerReply != own.Tool.Bounds.RequestsPerReply {
		t.Fatalf("Limited raised the limit to %d", tool.Tool.Bounds.RequestsPerReply)
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

// The two examples the guide on narrowing one agent's tools gives load as they
// are written, so an operator who copies one gets a configuration that loads.
func TestTheGuidesToolsExamplesLoad(t *testing.T) {
	t.Parallel()

	guide, err := os.ReadFile(filepath.Join("..", "..", "docs", "guides", "configuration", "configuration-roles.md"))
	if err != nil {
		t.Fatal(err)
	}
	section := string(guide)
	start := strings.Index(section, "## Narrowing one agent's tools")
	if start < 0 {
		t.Fatal("the guide has no section on narrowing one agent's tools")
	}
	section = section[start:]
	if end := strings.Index(section[3:], "\n## "); end >= 0 {
		section = section[:end+3]
	}
	examples := strings.Split(section, "```yaml\n")[1:]
	if len(examples) != 2 {
		t.Fatalf("the section has %d examples, want the list form and the mapping form", len(examples))
	}
	for _, example := range examples {
		example = example[:strings.Index(example, "```")]
		agent := strings.SplitN(strings.TrimPrefix(example, "agents:\n"), "\n", 2)
		// The example's agent is added beside the fixture's own developer,
		// because a configuration needs one.
		document := heldProject("[report.file]") + agent[0] + "\n    backend: claude-code\n    model: opus\n" + agent[1]
		if _, err := config.Decode(strings.NewReader(document)); err != nil {
			t.Errorf("the guide's example does not load:\n%s\nerror: %v", example, err)
		}
	}
}
