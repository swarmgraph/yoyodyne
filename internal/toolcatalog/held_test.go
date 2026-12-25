package toolcatalog

import (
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
