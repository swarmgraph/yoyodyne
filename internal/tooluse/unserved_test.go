package tooluse_test

import (
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/tooluse"
)

// A call to an MCP tool the session never listed, which the provider refused as
// a tool that does not exist, is a name nothing served: it is one warning that
// says no server reached the session, never the critical report that one did
// (docs/history/diagnoses/yoyodyne-n94q-unserved-mcp-tool.md). A call to an MCP
// tool the session did list, or one the provider ran, or one from a provider
// that listed nothing, is still the critical report.
func TestAnMCPToolTheSessionWasNeverGivenIsAWarningThatNoServerReachedIt(t *testing.T) {
	t.Parallel()
	const tool = "mcp__yoyodyne__noop"
	offered := func(listed bool, tools ...string) func(*backend.RunResult) {
		return func(result *backend.RunResult) {
			result.ToolVisibility.OfferedListed = listed
			result.ToolVisibility.Offered = tools
		}
	}
	cases := []struct {
		name     string
		outcome  backend.ToolOutcome
		offer    func(*backend.RunResult)
		severity report.Severity
	}{
		{"refused and never listed", backend.ToolDenied, offered(true, "Bash", "Glob", "Grep", "Read"), report.SeverityWarning},
		{"refused, and the session listed no tools at all", backend.ToolDenied, offered(true), report.SeverityWarning},
		{"refused, but the session listed it", backend.ToolDenied, offered(true, "Read", tool), report.SeverityCritical},
		{"never listed, but the provider ran it", backend.ToolExecuted, offered(true, "Read"), report.SeverityCritical},
		{"refused, from a provider that lists nothing", backend.ToolDenied, offered(false), report.SeverityCritical},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			reports := &pile{}
			request := backend.RunRequest{RunID: "chat-1", Role: domain.RoleArchitect}
			result := read(backend.ToolPolicyInspection, call("toolu_1", tool, backend.ToolKindExternal, tc.outcome))
			tc.offer(&result)
			watch(reports).ObserveToolUse(runAttribution(), request, result)
			if len(reports.reports) != 1 {
				t.Fatalf("filed %#v, want one report for the call", reports.reports)
			}
			filed := reports.reports[0]
			if filed.Severity != tc.severity {
				t.Fatalf("severity = %q, want %q: %s", filed.Severity, tc.severity, filed.Message)
			}
			if !strings.Contains(filed.Message, `"`+tool+`"`) {
				t.Errorf("message %q does not name the tool", filed.Message)
			}
			if tc.severity == report.SeverityWarning {
				for _, want := range []string{tooluse.UnservedLabel, "no MCP server reached the session", "a tool that does not exist", "the architect asked for a tool by a name nothing serves"} {
					if !strings.Contains(filed.Message, want) {
						t.Errorf("message %q does not say %q", filed.Message, want)
					}
				}
				if strings.HasPrefix(filed.Message, tooluse.ErrorLabel) || strings.Contains(filed.Message, "somebody has to find how the server got there") {
					t.Errorf("message %q still says a server reached the session", filed.Message)
				}
				return
			}
			if !strings.HasPrefix(filed.Message, tooluse.ErrorLabel) || !strings.Contains(filed.Message, "this means one reached the session") {
				t.Errorf("message %q, want the error that a server reached the session", filed.Message)
			}
		})
	}
}
