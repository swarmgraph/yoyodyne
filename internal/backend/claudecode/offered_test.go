package claudecode

import (
	"reflect"
	"strings"
	"testing"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/spend"
	"github.com/mason-bryant/yoyodyne/internal/tooluse"
)

// The architect's turn of December 5, 2026, as Claude Code streamed it: the
// session started with four tools and no server, asked for an MCP tool by a
// name nothing served, and Claude Code refused it as a tool that does not
// exist (docs/history/diagnoses/yoyodyne-n94q-unserved-mcp-tool.md). The
// result carries the tools the session started with, and the harness reports
// the call as a name nothing served rather than a server that reached it.
func TestAnMCPToolTheSessionWasNeverGivenIsReadAsUnserved(t *testing.T) {
	t.Parallel()
	result := runRoleStream(t, domain.RoleArchitect,
		`{"type":"system","subtype":"init","session_id":"session-tools","model":"claude-opus-5","tools":["Bash","Glob","Grep","Read"]}`,
		`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"toolu_01BkePLoNCgkkY9YDrmFRAio","name":"mcp__yoyodyne__noop","input":{}}]}}`,
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"toolu_01BkePLoNCgkkY9YDrmFRAio","is_error":true,"content":"<tool_use_error>Error: No such tool available: mcp__yoyodyne__noop</tool_use_error>"}]}}`,
		toolStreamResult)
	visibility := result.ToolVisibility
	if !visibility.OfferedListed || !reflect.DeepEqual(visibility.Offered, []string{"Bash", "Glob", "Grep", "Read"}) {
		t.Fatalf("ToolVisibility = %#v, want the four tools the init event listed", visibility)
	}
	want := backendapi.ToolCall{ID: "toolu_01BkePLoNCgkkY9YDrmFRAio", Tool: "mcp__yoyodyne__noop", Kind: backendapi.ToolKindExternal, Outcome: backendapi.ToolDenied}
	if len(result.ToolCalls) != 1 || result.ToolCalls[0] != want {
		t.Fatalf("ToolCalls = %#v, want %#v", result.ToolCalls, want)
	}
	if !visibility.NeverOffered(want.Tool) || visibility.NeverOffered("Read") {
		t.Fatalf("NeverOffered disagrees with the list %q", visibility.Offered)
	}

	reports := &reportPile{}
	tooluse.Watch{Reports: reports, RepositoryID: "yoyodyne", Problem: func(err error) { t.Error(err) }}.ObserveToolUse(
		spend.Attribution{ProductID: "yoyodyne", Backend: domain.BackendClaudeCode, ConversationID: "chat-1"},
		backendapi.RunRequest{RunID: "chat-1", Role: domain.RoleArchitect}, result)
	if len(reports.reports) != 1 || reports.reports[0].Severity != report.SeverityWarning ||
		!strings.HasPrefix(reports.reports[0].Message, tooluse.UnservedLabel) || !strings.Contains(reports.reports[0].Message, "Bash, Glob, Grep, Read") {
		t.Fatalf("filed %#v, want one warning naming the tools the session was given", reports.reports)
	}
}

// An init event with no tool list says nothing about what the session held, so
// nothing is concluded from it; one that lists no tools is a list.
func TestTheToolsListedAtStartAreKeptOnlyWhereTheProviderListedThem(t *testing.T) {
	t.Parallel()
	unlisted := runRoleStream(t, domain.RoleArchitect, toolStreamInit, toolStreamResult)
	if unlisted.ToolVisibility.OfferedListed || len(unlisted.ToolVisibility.Offered) != 0 {
		t.Errorf("an init with no tool list gave %#v", unlisted.ToolVisibility)
	}
	empty := runRoleStream(t, domain.RoleProductManager,
		`{"type":"system","subtype":"init","session_id":"session-tools","model":"claude-opus-5","tools":[]}`, toolStreamResult)
	if !empty.ToolVisibility.OfferedListed || len(empty.ToolVisibility.Offered) != 0 {
		t.Errorf("an init listing no tools gave %#v", empty.ToolVisibility)
	}
}

// reportPile is an in-memory pile of reports.
type reportPile struct {
	reports []report.Report
}

func (p *reportPile) Append(filed report.Report) error {
	p.reports = append(p.reports, filed)
	return nil
}

func (p *reportPile) List() ([]report.Report, error) { return p.reports, nil }
