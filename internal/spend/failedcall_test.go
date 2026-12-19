package spend

import (
	"errors"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/pricing"
	"github.com/mason-bryant/yoyodyne/internal/usage"
)

// A call that failed after its responses reported usage, with no terminal to
// price it, is recorded at what that usage costs and marked as a failed call.
func TestAFailedCallIsRecordedAtTheUsageItReportedAndMarkedFailed(t *testing.T) {
	t.Parallel()

	lost := errors.New("parse Claude Code stream: the harness's secret masking changed this line before it was read: decode stream event: invalid character 'x'")
	result := backend.RunResult{
		Backend:       "codex",
		SessionID:     "session-1",
		ResolvedModel: "gpt-test",
		IsError:       true,
		UsageReading: &usage.Reading{Session: "session-1", Counters: usage.Counters{
			FreshInput: usage.Measured(1_000_000), CachedInput: usage.Measured(0), CacheWrite: usage.Measured(0),
			Output: usage.Measured(100_000), Reasoning: usage.Measured(0),
		}},
		UsagePartial: true,
	}
	line := runOnce(t, codexMetered(t, testStore(t), usage.BillingAPIKey, result, lost))
	if !line.Failed || !strings.Contains(line.Failure, "secret masking changed this line") {
		t.Fatalf("line failed=%t failure=%q, want a failed call saying why", line.Failed, line.Failure)
	}
	if line.Known() || !line.UsagePartial {
		t.Fatalf("line = %+v, want the provider's cost unknown and the usage marked partial", line)
	}
	if line.Cost == nil || line.Cost.Kind != pricing.KindEstimated || line.Cost.USD != 2 {
		t.Fatalf("cost = %+v, want the reported usage priced at 2 dollars", line.Cost)
	}
}

// A call the provider ended as an error with no adapter error is marked
// failed in the provider's words, and one that succeeded carries no mark.
func TestOnlyAFailedCallIsMarkedFailed(t *testing.T) {
	t.Parallel()

	failed := codexTurn("thread-1", 10, 0, 1, 0)
	failed.IsError = true
	failed.StopReason = "error_during_execution"
	line := runOnce(t, codexMetered(t, testStore(t), usage.BillingAPIKey, failed, nil))
	if !line.Failed || line.Failure != "error_during_execution" {
		t.Fatalf("line failed=%t failure=%q, want the provider's reason", line.Failed, line.Failure)
	}

	served := runOnce(t, codexMetered(t, testStore(t), usage.BillingAPIKey, codexTurn("thread-2", 10, 0, 1, 0), nil))
	if served.Failed || served.Failure != "" {
		t.Fatalf("served line failed=%t failure=%q, want no mark", served.Failed, served.Failure)
	}
}
