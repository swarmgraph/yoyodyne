package chat

import (
	"context"
	"errors"
	"strings"
	"testing"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/tooluse"
)

// toolUsePile is the pile the tool-use watch files into in these tests.
type toolUsePile struct {
	reports []report.Report
}

func (p *toolUsePile) Append(reported report.Report) error {
	p.reports = append(p.reports, reported)
	return nil
}

func (p *toolUsePile) List() ([]report.Report, error) {
	return append([]report.Report(nil), p.reports...), nil
}

// blockCallReportEntry is a report the architect meant to send and sent as a
// call to a tool named after the report block instead.
const blockCallReportEntry = `{"severity":"warning","message":"the design still names a package that was removed."}`

// architectBlockCall is the architect's turn that called the report block as a
// tool, as the Claude Code adapter records one: refused, with what it was
// handed kept.
func architectBlockCall() backendapi.RunResult {
	return backendapi.RunResult{
		SessionID: "session-1",
		FinalText: "I have read the design and will report what I found.",
		ToolCalls: []backendapi.ToolCall{{
			ID:      "toolu_018tythTjBWSC3kSqMLUYwtU",
			Tool:    "yoyodyne-report",
			Kind:    backendapi.ToolKindBlock,
			Outcome: backendapi.ToolDenied,
			Content: `{"reports":[` + blockCallReportEntry + `]}`,
		}},
		ToolVisibility: backendapi.ToolVisibility{Read: true, Policy: backendapi.ToolPolicyInspection},
	}
}

func architectBlockCallSession(t *testing.T, root string, second backendapi.RunResult) (*Session, *fakeBackend, *fakeReports, *toolUsePile) {
	t.Helper()
	provider := &fakeBackend{results: []backendapi.RunResult{architectBlockCall(), second}}
	options := testOptions(t, provider)
	options.Role = domain.RoleArchitect
	options.Agent = string(domain.RoleArchitect)
	options.Store = newTestStore(t, root)
	reports := &fakeReports{}
	options.Reports = reports
	toolUse := &toolUsePile{}
	options.ToolUse = tooluse.Watch{Reports: toolUse, RepositoryID: "yoyodyne", Clock: fixedClock{}, Problem: func(err error) { t.Errorf("tool-use report: %v", err) }}
	return openTestSession(t, options), provider, reports, toolUse
}

// The architect's reading session called a tool named after one of the
// harness's blocks. The harness applies nothing from the call, hands its
// content back in the same message, and the architect resends it as a block,
// which is what the harness then acts on. The record and the report on the
// call both say it was resent.
func TestABlockCalledAsAToolIsHandedBackAndResent(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	session, provider, reports, toolUse := architectBlockCallSession(t, root, backendapi.RunResult{
		SessionID:      "session-1",
		FinalText:      reportReply("Sent as a block this time.", blockCallReportEntry),
		ToolVisibility: backendapi.ToolVisibility{Read: true, Policy: backendapi.ToolPolicyInspection},
	})
	reply, err := session.Send(context.Background(), "Check the design against main.")
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if len(provider.requests) != 2 {
		t.Fatalf("turns = %d, want the call handed back in a second turn of the same message", len(provider.requests))
	}
	if !provider.requests[0].HandsBackBlockCalls {
		t.Fatal("the architect's turn did not ask for block calls to be handed back")
	}
	handBack := provider.requests[1].Prompt
	if !strings.Contains(handBack, "```yoyodyne-report") || !strings.Contains(handBack, "a package that was removed") || !strings.Contains(handBack, "applied nothing") {
		t.Fatalf("the hand-back prompt does not carry the block's name and the call's content:\n%s", handBack)
	}
	if len(reports.appended) != 1 || len(reply.Reports) != 1 {
		t.Fatalf("collected = %#v, want only the resent block's one report", reports.appended)
	}
	if handed := onlyEventPayload(t, root, session, execution.EventBlockCallHandedBack); !strings.Contains(handed, `"block":"yoyodyne-report"`) {
		t.Fatalf("handed back = %s", handed)
	}
	if settled := onlyEventPayload(t, root, session, execution.EventBlockCallSettled); !strings.Contains(settled, `"resent":true`) || !strings.Contains(settled, `"handed_back":true`) {
		t.Fatalf("settled = %s, want the call recorded as handed back and resent", settled)
	}
	if len(toolUse.reports) != 1 {
		t.Fatalf("tool-use reports = %#v, want exactly one on the call", toolUse.reports)
	}
	filed := toolUse.reports[0]
	if filed.Severity != report.SeverityWarning || !strings.HasPrefix(filed.Message, tooluse.ResentLabel) || !strings.Contains(filed.Message, "then sent the yoyodyne-report block as text") {
		t.Fatalf("tool-use report = %s %q, want a warning saying the block was resent", filed.Severity, filed.Message)
	}
}

// Handed back and not resent: what the call carried is still not acted on,
// and the record says the block never came. The call is kept for a later turn
// (unsentcalls_test.go), so its report is a warning that nothing is lost yet.
func TestABlockCalledAsAToolAndNotResentIsNeverApplied(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	session, provider, reports, toolUse := architectBlockCallSession(t, root, backendapi.RunResult{
		SessionID:      "session-1",
		FinalText:      "Nothing further to add.",
		ToolVisibility: backendapi.ToolVisibility{Read: true, Policy: backendapi.ToolPolicyInspection},
	})
	if _, err := session.Send(context.Background(), "Check the design against main."); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if len(provider.requests) != 2 {
		t.Fatalf("turns = %d, want the call handed back in a second turn", len(provider.requests))
	}
	if len(reports.appended) != 0 {
		t.Fatalf("collected = %#v, want nothing: the harness never applies a call's content", reports.appended)
	}
	if settled := onlyEventPayload(t, root, session, execution.EventBlockCallSettled); !strings.Contains(settled, `"resent":false`) || !strings.Contains(settled, `"handed_back":true`) {
		t.Fatalf("settled = %s, want the call recorded as handed back and not resent", settled)
	}
	if len(toolUse.reports) != 1 {
		t.Fatalf("tool-use reports = %#v, want exactly one on the call", toolUse.reports)
	}
	filed := toolUse.reports[0]
	if filed.Severity != report.SeverityWarning || !strings.HasPrefix(filed.Message, tooluse.KeptLabel) || !strings.Contains(filed.Message, "did not send a yoyodyne-report block afterwards") || !strings.Contains(filed.Message, "kept what the call carried") {
		t.Fatalf("tool-use report = %s %q, want a warning saying the block was not resent and is kept", filed.Severity, filed.Message)
	}
}

// A reply that carries the block as text beside the call sent what it meant
// to, so nothing is handed back and the call is recorded as sent.
func TestABlockCalledAsAToolBesideTheBlockIsNotHandedBack(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	first := architectBlockCall()
	first.FinalText = reportReply("Reported.", blockCallReportEntry)
	provider := &fakeBackend{results: []backendapi.RunResult{first}}
	options := testOptions(t, provider)
	options.Role = domain.RoleArchitect
	options.Agent = string(domain.RoleArchitect)
	options.Store = newTestStore(t, root)
	reports := &fakeReports{}
	options.Reports = reports
	toolUse := &toolUsePile{}
	options.ToolUse = tooluse.Watch{Reports: toolUse, RepositoryID: "yoyodyne", Clock: fixedClock{}, Problem: func(err error) { t.Errorf("tool-use report: %v", err) }}
	session := openTestSession(t, options)
	if _, err := session.Send(context.Background(), "Check the design."); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if len(provider.requests) != 1 || len(reports.appended) != 1 {
		t.Fatalf("turns = %d, reports = %d, want one turn and the block's one report", len(provider.requests), len(reports.appended))
	}
	if settled := onlyEventPayload(t, root, session, execution.EventBlockCallSettled); !strings.Contains(settled, `"resent":true`) || !strings.Contains(settled, `"handed_back":false`) {
		t.Fatalf("settled = %s", settled)
	}
	if len(toolUse.reports) != 1 || !strings.Contains(toolUse.reports[0].Message, "the same reply also carried the yoyodyne-report block") {
		t.Fatalf("tool-use reports = %#v", toolUse.reports)
	}
}

// A call named after a grant, beside the block the same reply writes as text,
// is a corrected mistake: it is not handed back, the block is what is acted on,
// and the one report on the call is a warning, never a critical error.
func TestAGrantCalledAsAToolBesideItsBlockIsAWarning(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	first := architectBlockCall()
	first.ToolCalls[0].Tool = "report.file"
	first.ToolCalls[0].Kind = backendapi.ClassifyTool("report.file")
	first.FinalText = reportReply("Reported.", blockCallReportEntry)
	provider := &fakeBackend{results: []backendapi.RunResult{first}}
	options := testOptions(t, provider)
	options.Role = domain.RoleArchitect
	options.Agent = string(domain.RoleArchitect)
	options.Store = newTestStore(t, root)
	reports := &fakeReports{}
	options.Reports = reports
	toolUse := &toolUsePile{}
	options.ToolUse = tooluse.Watch{Reports: toolUse, RepositoryID: "yoyodyne", Clock: fixedClock{}, Problem: func(err error) { t.Errorf("tool-use report: %v", err) }}
	session := openTestSession(t, options)
	if _, err := session.Send(context.Background(), "Check the design."); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if len(provider.requests) != 1 || len(reports.appended) != 1 {
		t.Fatalf("turns = %d, reports = %d, want one turn and the block's one report", len(provider.requests), len(reports.appended))
	}
	if settled := onlyEventPayload(t, root, session, execution.EventBlockCallSettled); !strings.Contains(settled, `"resent":true`) || !strings.Contains(settled, `"block":"yoyodyne-report"`) {
		t.Fatalf("settled = %s", settled)
	}
	if len(toolUse.reports) != 1 {
		t.Fatalf("tool-use reports = %#v, want one", toolUse.reports)
	}
	filed := toolUse.reports[0]
	if filed.Severity != report.SeverityWarning || !strings.HasPrefix(filed.Message, tooluse.ResentLabel) ||
		!strings.Contains(filed.Message, `called a tool named "report.file"`) || !strings.Contains(filed.Message, "the name of a grant used through the yoyodyne-report block") ||
		!strings.Contains(filed.Message, "the same reply also carried the yoyodyne-report block") {
		t.Fatalf("report = %s %q", filed.Severity, filed.Message)
	}
}

// A turn the call was handed back in that fails never put it in front of the
// architect, so it is recorded and reported as not handed back, with why.
func TestABlockCallWhoseHandBackTurnFailsWasNotHandedBack(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	session, provider, reports, toolUse := architectBlockCallSession(t, root, backendapi.RunResult{})
	provider.errs = []error{nil, errors.New("the provider went away")}
	if _, err := session.Send(context.Background(), "Check the design against main."); err == nil {
		t.Fatal("Send() succeeded over a failed turn")
	}
	if len(reports.appended) != 0 {
		t.Fatalf("collected = %#v, want nothing applied from the call", reports.appended)
	}
	if settled := onlyEventPayload(t, root, session, execution.EventBlockCallSettled); !strings.Contains(settled, `"handed_back":false`) || !strings.Contains(settled, "the provider went away") {
		t.Fatalf("settled = %s, want the call recorded as not handed back, with the failure", settled)
	}
	if len(toolUse.reports) != 1 || !strings.Contains(toolUse.reports[0].Message, "could not hand it back in the same message, because the turn it was handed back in failed") {
		t.Fatalf("tool-use reports = %#v", toolUse.reports)
	}
}
