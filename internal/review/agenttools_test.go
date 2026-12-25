package review

import (
	"slices"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/capability"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/toolcatalog"
)

// A reviewer whose role definition or tools list took away report filing is
// told to reply with the verdict alone: its contract describes no report block
// and lists no report grant, at either scope.
func TestAReviewersInstructionsListOnlyTheToolsItHolds(t *testing.T) {
	t.Parallel()

	without := slices.DeleteFunc(toolcatalog.RoleHolds(domain.RoleReviewer), func(held capability.Capability) bool {
		return held == capability.ReportFile
	})
	for _, scope := range []Scope{ScopeWorkItem, ScopeBranch} {
		shipped := reviewSystemPrompt(scope, "")
		if !strings.Contains(shipped, "```yoyodyne-report") || !strings.Contains(shipped, "(grant: report.file;") {
			t.Fatalf("%s: the shipped reviewer is not offered a report, so this test asserts nothing", scope)
		}
		narrowed := backend.JoinedText(reviewSystemParts(scope, "", "", toolcatalog.Held{Capabilities: without}))
		if strings.Contains(narrowed, "yoyodyne-report") || strings.Contains(narrowed, "(grant: report.file;") || strings.Contains(narrowed, "report block") {
			t.Fatalf("%s: a reviewer without report.file is still offered a report:\n%s", scope, narrowed)
		}
		if !strings.Contains(narrowed, "Reply with a single JSON object and nothing else.") {
			t.Fatalf("%s: a reviewer without report.file is not told to reply with the verdict alone", scope)
		}
	}
}
