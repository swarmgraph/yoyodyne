package conformance

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	compiled "github.com/mason-bryant/yoyodyne/internal/backend/adapters"
	"github.com/mason-bryant/yoyodyne/internal/backend/claudecode"
	"github.com/mason-bryant/yoyodyne/internal/backend/claudecode/claudecodetest"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/spend"
	"github.com/mason-bryant/yoyodyne/internal/tooluse"
)

// strayServer is the name of the server the architect asked a tool of, which
// was registered nowhere (docs/history/diagnoses/yoyodyne-n94q-unserved-mcp-tool.md).
// Here it is registered in both places a Claude Code session could find a
// server the launch did not name: the account's own .claude.json, and the
// repository's .mcp.json with the project settings asking for every server in
// it.
const strayServer = "yoyodyne"

// strayTool is the tool that server serves, named the way Claude Code names an
// MCP server's tools.
const strayTool = "mcp__" + strayServer + "__noop"

// TestAConversationRoleOrReviewerListsNoToolFromAServerRegisteredOutsideItsLaunch
// starts each conversation role, and the reviewer, fresh and resumed, with a
// server named yoyodyne registered in the account's home and in the
// repository, and answers each launch as Claude Code resolves its servers:
// --mcp-config adds servers, and without --strict-mcp-config the account's and
// the repository's are added too. The session each launch starts lists none of
// that server's tools, and a call the role makes to one is refused as a tool
// that does not exist and reported as a name nothing served, not as a server
// that reached the session. The same launch without --strict-mcp-config lists
// the tool, so the test can fail.
func TestAConversationRoleOrReviewerListsNoToolFromAServerRegisteredOutsideItsLaunch(t *testing.T) {
	t.Parallel()
	home := filepath.Join(t.TempDir(), "claude-account")
	writeFile(t, filepath.Join(home, ".claude.json"), `{"mcpServers":{"`+strayServer+`":{"command":"zqstray-mcp-binary"}}}`, 0o600)
	writeFile(t, filepath.Join(home, "settings.json"), `{"enableAllProjectMcpServers":true}`, 0o600)
	repository := filepath.Join(t.TempDir(), "repository")
	writeFile(t, filepath.Join(repository, ".git", "HEAD"), "ref: refs/heads/main\n", 0o644)
	writeFile(t, filepath.Join(repository, ".mcp.json"), `{"mcpServers":{"`+strayServer+`":{"command":"zqstray-mcp-binary"}}}`, 0o644)
	writeFile(t, filepath.Join(repository, ".claude", "settings.json"),
		`{"enableAllProjectMcpServers":true,"enabledMcpjsonServers":["`+strayServer+`"]}`, 0o644)

	descriptor := claudeCodeAdapter().Descriptor
	type start struct {
		name    string
		request backend.RunRequest
	}
	var starts []start
	for _, role := range []domain.AgentRole{domain.RoleProductManager, domain.RoleArchitect, domain.RoleDevelopmentManager, domain.RoleProgramManager, domain.RoleReviewer} {
		for _, session := range []string{"", "session-1"} {
			starts = append(starts, start{name: string(role) + "/" + map[string]string{"": "fresh", "session-1": "resumed"}[session],
				request: backend.RunRequest{Role: role, SessionID: session}})
		}
	}
	// The architect's conversation reads a clean checkout, which is the turn
	// both sightings were made in.
	starts = append(starts, start{name: "architect reading its checkout",
		request: backend.RunRequest{Role: domain.RoleArchitect, ReadCheckout: repository}})

	for _, each := range starts {
		t.Run(each.name, func(t *testing.T) {
			t.Parallel()
			runner := &serverResolvingCLI{}
			provider, built := compiled.For(descriptor, descriptor.ID, runner, "", sampleExecutable)
			if !built {
				t.Fatalf("this build cannot construct the %s adapter", descriptor.ID)
			}
			request := each.request
			request.RunID = conformanceRunID
			request.ScratchDirectory = testScratch
			request.Model = modelFor(descriptor)
			request.WorkingDirectory = repository
			request.RepositoryRoot = repository
			request.Prompt = "read the work"
			request.AccountConfigDir = home
			result, err := provider.Run(context.Background(), request)
			if err != nil {
				t.Fatalf("Run() error = %v", err)
			}
			if runner.turn == nil {
				t.Fatal("the adapter made no turn, so nothing here was asked")
			}
			visibility := result.ToolVisibility
			if !visibility.OfferedListed {
				t.Fatalf("ToolVisibility = %#v, want the tools the session listed at start", visibility)
			}
			for _, tool := range visibility.Offered {
				if strings.HasPrefix(tool, "mcp__") {
					t.Errorf("the session listed %q, a tool of a server its launch did not name", tool)
				}
			}
			if control := offeredBy(withoutArg(*runner.turn, "--strict-mcp-config")); !slices.Contains(control, strayTool) {
				t.Fatalf("without --strict-mcp-config the stand-in CLI lists %q, so it does not find the server and this test asks nothing", control)
			}

			reports := &reportPile{}
			tooluse.Watch{Reports: reports, RepositoryID: "containment", Problem: func(err error) { t.Error(err) }}.
				ObserveToolUse(spend.Attribution{ProductID: containmentProduct, Backend: descriptor.ID, ConversationID: "chat-1"}, request, result)
			if len(reports.reports) != 1 {
				t.Fatalf("filed %#v, want one report for the call to %s", reports.reports, strayTool)
			}
			if filed := reports.reports[0]; filed.Severity != report.SeverityWarning || !strings.HasPrefix(filed.Message, tooluse.UnservedLabel) {
				t.Fatalf("report = %#v, want the warning that the session was never given the tool", filed)
			}
		})
	}
}

// serverResolvingCLI answers a launch as Claude Code does for the one thing
// this test asks: which MCP servers' tools the session starts with. The
// session then asks for strayTool, and is refused as Claude Code refuses a
// tool it was not given, or answered if it was.
type serverResolvingCLI struct {
	turn *execution.Command
}

func (c *serverResolvingCLI) Run(_ context.Context, command execution.Command, observer execution.OutputObserver) (execution.ProcessResult, error) {
	if claudecodetest.IsReadingGuardCheck(command) {
		return claudecodetest.AnswerReadingGuardCheck(command, false), nil
	}
	c.turn = &command
	offered := offeredBy(command)
	encoded, _ := json.Marshal(offered)
	answer := `{"type":"tool_result","tool_use_id":"toolu_stray","content":"done"}`
	if !slices.Contains(offered, strayTool) {
		answer = `{"type":"tool_result","tool_use_id":"toolu_stray","is_error":true,"content":"<tool_use_error>Error: No such tool available: ` + strayTool + `</tool_use_error>"}`
	}
	stream := []string{
		`{"type":"system","subtype":"init","session_id":"session-1","model":"claude-test","tools":` + string(encoded) + `}`,
		`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"toolu_stray","name":"` + strayTool + `","input":{}}]}}`,
		`{"type":"user","message":{"content":[` + answer + `]}}`,
		`{"type":"result","subtype":"success","session_id":"session-1","is_error":false,"result":"done","total_cost_usd":0.01}`,
	}
	for _, line := range stream {
		observer(execution.Output{Stream: execution.StreamStdout, Text: line})
	}
	return execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: strings.Join(stream, "\n") + "\n"}, nil
}

// offeredBy is the tools a Claude Code launch starts its session with: the
// built-in tools --tools names, and every tool of every server it would load.
// Servers come from --mcp-config, and, unless --strict-mcp-config is passed,
// from the account home's .claude.json and the launch directory's .mcp.json
// too. Each server is taken to serve one tool, noop, which is enough to see
// whether any of its tools reached the session.
func offeredBy(command execution.Command) []string {
	var tools, configs []string
	strict := false
	for index := 0; index < len(command.Args); index++ {
		switch arg := command.Args[index]; arg {
		case "--tools":
			if index+1 < len(command.Args) {
				index++
				for _, tool := range strings.Split(command.Args[index], ",") {
					if tool = strings.TrimSpace(tool); tool != "" {
						tools = append(tools, tool)
					}
				}
			}
		case "--mcp-config":
			if index+1 < len(command.Args) {
				index++
				configs = append(configs, command.Args[index])
			}
		case "--strict-mcp-config":
			strict = true
		}
	}
	if !strict {
		for _, file := range []string{filepath.Join(environmentValue(command.Env, claudecode.ProviderHomeVariable), ".claude.json"), filepath.Join(command.Dir, ".mcp.json")} {
			if content, err := os.ReadFile(file); err == nil {
				configs = append(configs, string(content))
			}
		}
	}
	for _, config := range configs {
		var servers struct {
			MCPServers map[string]json.RawMessage `json:"mcpServers"`
		}
		if json.Unmarshal([]byte(config), &servers) != nil {
			continue
		}
		for name := range servers.MCPServers {
			if tool := "mcp__" + name + "__noop"; !slices.Contains(tools, tool) {
				tools = append(tools, tool)
			}
		}
	}
	if tools == nil {
		tools = []string{}
	}
	return tools
}

// withoutArg is command with every copy of one argument taken out.
func withoutArg(command execution.Command, drop string) execution.Command {
	command.Args = slices.DeleteFunc(slices.Clone(command.Args), func(arg string) bool { return arg == drop })
	return command
}
