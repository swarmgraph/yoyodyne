package review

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

// scriptedReviewer answers each invocation with the next result, recording
// what it was asked.
type scriptedReviewer struct {
	results  []backendapi.RunResult
	errs     []error
	requests []backendapi.RunRequest
}

func (s *scriptedReviewer) Run(_ context.Context, request backendapi.RunRequest) (backendapi.RunResult, error) {
	index := len(s.requests)
	s.requests = append(s.requests, request)
	if index < len(s.errs) && s.errs[index] != nil {
		return backendapi.RunResult{LastEvent: request.LastSequence}, s.errs[index]
	}
	result := s.results[index]
	result.Backend = domain.BackendClaudeCode
	result.Process = execution.ProcessResult{Status: execution.ProcessSucceeded}
	result.ToolVisibility = backendapi.ToolVisibility{Read: true, Policy: backendapi.ToolPolicyInspection}
	result.LastEvent = request.LastSequence
	return result, nil
}

const (
	blockCallVerdict = `{"decision":"approve","approves":"implementation","summary":"the change does what the item asks"}`
	blockCallReport  = `{"reports":[{"severity":"warning","message":"the part description still names the old function."}]}`
)

// reviewWithBlockCall runs a review whose first answer called the report block
// as a tool, and whose second answer is second.
func reviewWithBlockCall(t *testing.T, second string) (Result, *scriptedReviewer, *toolUsePile, []execution.Event) {
	t.Helper()
	return reviewWithBlockCallAs(t, second, nil, nil)
}

// reviewWithBlockCallAs is reviewWithBlockCall with the review's launch
// registered ahead of time as launch, and with the second invocation failing
// with secondErr.
func reviewWithBlockCallAs(t *testing.T, second string, launch *execution.LaunchGate, secondErr error) (Result, *scriptedReviewer, *toolUsePile, []execution.Event) {
	t.Helper()
	provider := &scriptedReviewer{errs: []error{nil, secondErr}, results: []backendapi.RunResult{
		{
			SessionID: "review-session",
			FinalText: blockCallVerdict,
			ToolCalls: []backendapi.ToolCall{{ID: "toolu_1", Tool: "yoyodyne-report", Kind: backendapi.ToolKindBlock, Outcome: backendapi.ToolDenied, Content: blockCallReport}},
		},
		{SessionID: "review-session", FinalText: second},
	}}
	pile := &toolUsePile{}
	var events []execution.Event
	request := newRequest(func(event execution.Event) error {
		events = append(events, event)
		return nil
	})
	request.Spend.ProductID = "yoyodyne"
	request.LaunchGate = launch
	reviewer := Reviewer{Backend: provider, Clock: reviewClock{}, Model: testReviewModel,
		ToolUse: tooluse.Watch{Reports: pile, RepositoryID: "yoyodyne", Clock: reviewClock{}, Problem: func(err error) { t.Errorf("tool-use report: %v", err) }}}
	result, err := reviewer.Review(context.Background(), request)
	if err != nil {
		t.Fatalf("Review() error = %v", err)
	}
	return result, provider, pile, events
}

func eventPayload(events []execution.Event, eventType execution.EventType) string {
	for _, event := range events {
		if event.Type == eventType {
			return string(event.Payload)
		}
	}
	return ""
}

// The reviewer called a tool named after its report block. The call is handed
// back in its own session, it resends the verdict with the block as text, and
// the report reaches the review from that block and not from the call.
func TestAReviewerBlockCallIsHandedBackAndResent(t *testing.T) {
	t.Parallel()

	result, provider, pile, events := reviewWithBlockCall(t, blockCallVerdict+"\n\n```yoyodyne-report\n"+blockCallReport+"\n```\n")
	if len(provider.requests) != 2 {
		t.Fatalf("invocations = %d, want the call handed back once", len(provider.requests))
	}
	second := provider.requests[1]
	if second.SessionID != "review-session" || second.HandsBackBlockCalls || !strings.Contains(second.Prompt, "```yoyodyne-report") || !strings.Contains(second.Prompt, "names the old function") {
		t.Fatalf("hand-back request = session %q, hands back %v, prompt:\n%s", second.SessionID, second.HandsBackBlockCalls, second.Prompt)
	}
	if result.Decision != DecisionApprove || len(result.Reports) != 1 {
		t.Fatalf("result = decision %q, %d report(s), want the approval and the resent report", result.Decision, len(result.Reports))
	}
	if settled := eventPayload(events, execution.EventBlockCallSettled); !strings.Contains(settled, `"resent":true`) {
		t.Fatalf("settled = %q, want the call recorded as resent", settled)
	}
	if eventPayload(events, execution.EventBlockCallHandedBack) == "" {
		t.Fatal("the hand-back was not recorded")
	}
	if len(pile.reports) != 1 || pile.reports[0].Severity != report.SeverityWarning || !strings.HasPrefix(pile.reports[0].Message, tooluse.ResentLabel) {
		t.Fatalf("tool-use reports = %#v, want one warning saying the block was resent", pile.reports)
	}
}

// Handed back and not resent, the call's content is never applied: the review
// carries no report, and the record and the report on the call say so.
func TestAReviewerBlockCallNotResentIsNeverApplied(t *testing.T) {
	t.Parallel()

	result, provider, pile, events := reviewWithBlockCall(t, blockCallVerdict)
	if len(provider.requests) != 2 {
		t.Fatalf("invocations = %d, want the call handed back once", len(provider.requests))
	}
	if result.Decision != DecisionApprove || len(result.Reports) != 0 {
		t.Fatalf("result = decision %q, %d report(s), want the approval and no report", result.Decision, len(result.Reports))
	}
	if settled := eventPayload(events, execution.EventBlockCallSettled); !strings.Contains(settled, `"resent":false`) || !strings.Contains(settled, `"handed_back":true`) {
		t.Fatalf("settled = %q, want the call recorded as handed back and not resent", settled)
	}
	if len(pile.reports) != 1 || pile.reports[0].Severity != report.SeverityCritical || !strings.Contains(pile.reports[0].Message, "did not send a yoyodyne-report block afterwards") {
		t.Fatalf("tool-use reports = %#v, want one critical report saying the block was not resent", pile.reports)
	}
}

// A review whose reviewer may be started only once cannot hand the call
// back, and the record and the report say so and why
// rather than claiming a hand-back that could not happen.
func TestAReviewStartedOnlyOnceSaysItsBlockCallWasNotHandedBack(t *testing.T) {
	t.Parallel()

	result, provider, pile, events := reviewWithBlockCallAs(t, "", &execution.LaunchGate{}, nil)
	if len(provider.requests) != 1 {
		t.Fatalf("invocations = %d, want the reviewer started once", len(provider.requests))
	}
	if result.Decision != DecisionApprove || len(result.Reports) != 0 {
		t.Fatalf("result = decision %q, %d report(s), want the first answer judged and nothing applied from the call", result.Decision, len(result.Reports))
	}
	if eventPayload(events, execution.EventBlockCallHandedBack) != "" {
		t.Fatal("a hand-back was recorded that never happened")
	}
	if settled := eventPayload(events, execution.EventBlockCallSettled); !strings.Contains(settled, `"handed_back":false`) || !strings.Contains(settled, "started only once") {
		t.Fatalf("settled = %q, want the call recorded as not handed back, with why", settled)
	}
	if len(pile.reports) != 1 || pile.reports[0].Severity != report.SeverityCritical || !strings.Contains(pile.reports[0].Message, "could not hand it back to the reviewer, because the review was started in a way that allows the reviewer to be started only once") {
		t.Fatalf("tool-use reports = %#v", pile.reports)
	}
}

// A resumed turn that fails never put the hand-back in front of the reviewer,
// so the call is recorded and reported as not handed back, with the failure.
func TestAReviewerBlockCallWhoseResumeFailsWasNotHandedBack(t *testing.T) {
	t.Parallel()

	result, provider, pile, events := reviewWithBlockCallAs(t, "", nil, errors.New("the provider refused the resume"))
	if len(provider.requests) != 2 {
		t.Fatalf("invocations = %d, want one hand-back tried", len(provider.requests))
	}
	if result.Decision != DecisionApprove {
		t.Fatalf("result = %#v, want the first answer judged", result)
	}
	if settled := eventPayload(events, execution.EventBlockCallSettled); !strings.Contains(settled, `"handed_back":false`) || !strings.Contains(settled, "the provider refused the resume") {
		t.Fatalf("settled = %q, want the call recorded as not handed back, with the failure", settled)
	}
	if len(pile.reports) != 1 || !strings.Contains(pile.reports[0].Message, "could not hand it back to the reviewer, because the turn it was handed back in failed: the provider refused the resume") {
		t.Fatalf("tool-use reports = %#v", pile.reports)
	}
}
