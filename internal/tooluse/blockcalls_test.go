package tooluse_test

import (
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/spend"
	"github.com/mason-bryant/yoyodyne/internal/tooluse"
)

// A block-named call made where the caller hands it back is not reported when
// the invocation is observed, but once the caller says what became of it, and
// only once; made anywhere else it is reported at once, as a block.
func TestABlockCallIsReportedOnceItsOutcomeIsKnown(t *testing.T) {
	t.Parallel()
	reports := &pile{}
	w := watch(reports)
	blockCall := backend.ToolCall{ID: "toolu_1", Tool: "yoyodyne-memory", Kind: backend.ToolKindBlock, Outcome: backend.ToolDenied, Content: "note"}
	result := read(backend.ToolPolicyInspection, blockCall)
	request := backend.RunRequest{RunID: "chat-1", Role: domain.RoleArchitect, HandsBackBlockCalls: true}
	attribution := spend.Attribution{ProductID: "yoyodyne", Backend: domain.BackendClaudeCode, ConversationID: "chat-1"}

	w.ObserveToolUse(attribution, request, result)
	if len(reports.reports) != 0 {
		t.Fatalf("reports = %#v, want none before the outcome is known", reports.reports)
	}
	if _, ok := spend.ReportsBlockCalls(w); !ok {
		t.Fatal("the watch does not report block calls")
	}
	outcome := []backend.BlockCallOutcome{{Call: blockCall, HandedBack: true}}
	w.ObserveBlockCalls(attribution, request, result, outcome)
	w.ObserveBlockCalls(attribution, request, result, outcome)
	if len(reports.reports) != 1 {
		t.Fatalf("reports = %#v, want exactly one", reports.reports)
	}
	filed := reports.reports[0]
	if filed.Severity != report.SeverityCritical || !strings.HasPrefix(filed.Message, tooluse.ErrorLabel) ||
		!strings.Contains(filed.Message, `called a tool named "yoyodyne-memory"`) || !strings.Contains(filed.Message, "did not send a yoyodyne-memory block afterwards") {
		t.Fatalf("report = %s %q", filed.Severity, filed.Message)
	}

	elsewhere := &pile{}
	request.HandsBackBlockCalls = false
	watch(elsewhere).ObserveToolUse(attribution, request, result)
	if len(elsewhere.reports) != 1 || !strings.Contains(elsewhere.reports[0].Message, "the name of one of the harness's own blocks") {
		t.Fatalf("reports where nothing hands back = %#v", elsewhere.reports)
	}
}

// A call that could not be handed back says why.
func TestABlockCallNotHandedBackSaysWhy(t *testing.T) {
	t.Parallel()
	reports := &pile{}
	blockCall := backend.ToolCall{ID: "toolu_2", Tool: "yoyodyne-artifact", Kind: backend.ToolKindBlock, Outcome: backend.ToolDenied}
	result := read(backend.ToolPolicyInspection, blockCall)
	request := backend.RunRequest{RunID: "chat-2", Role: domain.RoleArchitect, HandsBackBlockCalls: true}
	watch(reports).ObserveBlockCalls(spend.Attribution{ProductID: "yoyodyne", Backend: domain.BackendClaudeCode, ConversationID: "chat-2"}, request, result,
		[]backend.BlockCallOutcome{{Call: blockCall, Why: "the message's budget allowed no further turn"}})
	if len(reports.reports) != 1 || !strings.Contains(reports.reports[0].Message, "could not hand it back to the architect, because the message's budget allowed no further turn") {
		t.Fatalf("reports = %#v", reports.reports)
	}
}
