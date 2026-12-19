package claudecode

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// The two halves of one model response arrive as two assistant events with the
// same message id and the same usage, so the response is counted once. The
// sub-agent's response is left out, and the reading says so.
const (
	streamInit        = `{"type":"system","subtype":"init","session_id":"session-1","model":"claude-opus"}`
	firstResponseText = `{"type":"assistant","session_id":"session-1","message":{"id":"msg-1","usage":{"input_tokens":100,"cache_read_input_tokens":1000,"output_tokens":10},"content":[{"type":"text","text":"working"}]}}`
	firstResponseTool = `{"type":"assistant","session_id":"session-1","message":{"id":"msg-1","usage":{"input_tokens":100,"cache_read_input_tokens":1000,"output_tokens":20},"content":[{"type":"tool_use","id":"tool-1","name":"Read","input":{}}]}}`
	secondResponse    = `{"type":"assistant","session_id":"session-1","message":{"id":"msg-2","usage":{"input_tokens":5,"cache_read_input_tokens":2000,"output_tokens":7},"content":[{"type":"text","text":"more"}]}}`
	subagentResponse  = `{"type":"assistant","session_id":"session-1","parent_tool_use_id":"agent-1","message":{"id":"msg-3","usage":{"input_tokens":999999,"output_tokens":999999},"content":[{"type":"text","text":"sub"}]}}`
	// brokenTerminal is a terminal whose result text the masking broke: `\[`
	// is not an escape JSON allows, and here it comes with a stray quote the
	// repair cannot fix, so the line cannot be decoded at all.
	brokenTerminal = `{"type":"result","subtype":"success","session_id":"session-1","is_error":false,"result":"token:\[REDACTED]" x","total_cost_usd":4.5,"terminal_reason":"completed"}`
)

func runRecordedStream(t *testing.T, runner *fakeRunner) (backendapi.RunResult, []execution.Event, error) {
	t.Helper()
	var events []execution.Event
	result, err := (Backend{Runner: runner, Clock: fixedClock{}}).Run(context.Background(), backendapi.RunRequest{
		RunID: testRunID, Role: domain.RoleDeveloper, ScratchDirectory: testScratch, WorkingDirectory: "/worktree", Prompt: "implement",
		EventSink: func(event execution.Event) error {
			events = append(events, event)
			return nil
		},
	})
	return result, events, err
}

type undecodableEvent struct {
	Anomaly          string `json:"anomaly"`
	Line             int    `json:"line"`
	Error            string `json:"error"`
	ChangedByHarness bool   `json:"changed_by_harness"`
	Text             string `json:"text"`
}

func undecodableLines(t *testing.T, events []execution.Event) []undecodableEvent {
	t.Helper()
	var found []undecodableEvent
	for _, event := range events {
		if event.Type != execution.EventProcessOutput {
			continue
		}
		var payload undecodableEvent
		if err := json.Unmarshal(event.Payload, &payload); err != nil {
			t.Fatalf("decode event payload: %v", err)
		}
		if payload.Anomaly == execution.UndecodableLineAnomaly {
			if event.RunID != testRunID {
				t.Fatalf("undecodable line recorded under run %q, want %q", event.RunID, testRunID)
			}
			found = append(found, payload)
		}
	}
	return found
}

// A line the provider wrote that cannot be decoded is kept in the run's event
// log with its place in the stream and the reason, and the invocation fails
// on it as the provider's.
func TestAnUndecodableLineIsKeptWithItsPositionAndReason(t *testing.T) {
	t.Parallel()

	stream := streamInit + "\n" + firstResponseText + "\n" + "{not json\n" +
		`{"type":"result","subtype":"success","session_id":"session-1","is_error":false,"result":"done","total_cost_usd":1,"terminal_reason":"completed"}` + "\n"
	_, events, err := runRecordedStream(t, &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, Stdout: stream}}})
	if err == nil {
		t.Fatal("Run() error = nil, want the unreadable line reported")
	}
	if backendapi.HarnessChangedLine(err) {
		t.Fatalf("Run() error = %v, blamed on the harness for a line it did not change", err)
	}
	kept := undecodableLines(t, events)
	if len(kept) != 1 {
		t.Fatalf("recorded %d undecodable lines, want 1: %#v", len(kept), events)
	}
	if got := kept[0]; got.Line != 3 || got.Text != "{not json" || got.Error == "" || got.ChangedByHarness {
		t.Fatalf("kept line = %+v, want line 3, its text, a reason, and not changed by the harness", got)
	}
}

// A line the harness's own masking changed and that then cannot be decoded is
// the harness's failure: the error says so, for the orchestrator to record the
// stop as the harness's, and so does the kept line.
func TestAnUndecodableLineTheMaskingChangedIsBlamedOnTheHarness(t *testing.T) {
	t.Parallel()

	stream := streamInit + "\n" + brokenTerminal + "\n"
	_, events, err := runRecordedStream(t, &fakeRunner{maskedLine: brokenTerminal, results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, Stdout: stream}}})
	if !backendapi.HarnessChangedLine(err) {
		t.Fatalf("Run() error = %v, want it named as a line the harness changed", err)
	}
	var changed backendapi.HarnessChangedLineError
	if !errors.As(err, &changed) || changed.Line != 2 {
		t.Fatalf("Run() error = %#v, want line 2 named", err)
	}
	kept := undecodableLines(t, events)
	if len(kept) != 1 || kept[0].Line != 2 || !kept[0].ChangedByHarness {
		t.Fatalf("kept lines = %+v, want line 2 marked as changed by the harness", kept)
	}
}

// An invocation whose terminal is lost has still been billed for the model
// responses it had, so the usage they reported is handed back, marked as
// partial, for the meter to price.
func TestAFailedCallHandsBackTheUsageItsResponsesReported(t *testing.T) {
	t.Parallel()

	stream := streamInit + "\n" + firstResponseText + "\n" + firstResponseTool + "\n" + subagentResponse + "\n" + secondResponse + "\n" + brokenTerminal + "\n"
	result, _, err := runRecordedStream(t, &fakeRunner{maskedLine: brokenTerminal, results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, Stdout: stream}}})
	if err == nil {
		t.Fatal("Run() error = nil, want the lost terminal reported")
	}
	if !result.IsError || result.CostReported {
		t.Fatalf("result = %+v, want a failure the provider never priced", result)
	}
	reading := result.UsageReading
	if reading == nil || !result.UsagePartial {
		t.Fatalf("usage = %+v (partial %t), want the responses' usage handed back as partial", reading, result.UsagePartial)
	}
	counters := reading.Counters
	if counters.FreshInput.Tokens != 105 || counters.CachedInput.Tokens != 3000 || counters.Output.Tokens != 27 {
		t.Fatalf("counters = %+v, want each response counted once at its last usage, sub-agent left out", counters)
	}
	if reading.Running || reading.Session != "session-1" || len(reading.Adjustments) != 1 {
		t.Fatalf("reading = %+v, want this call's own usage on session-1, saying the sub-agent was left out", reading)
	}
}

// A process the harness stopped before its terminal hands back what its
// responses reported in the same way.
func TestAStoppedCallHandsBackTheUsageItsResponsesReported(t *testing.T) {
	t.Parallel()

	stream := streamInit + "\n" + secondResponse + "\n"
	result, _, _ := runRecordedStream(t, &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessStalled, Stdout: stream}}})
	if !result.IsError || result.UsageReading == nil || !result.UsagePartial || result.UsageReading.Counters.Output.Tokens != 7 {
		t.Fatalf("result = %+v, want the stopped call's usage handed back as partial", result)
	}
}

// A terminal that arrives decides the usage, and the responses before it are
// not added to it.
func TestATerminalsUsageIsNotJoinedByItsResponses(t *testing.T) {
	t.Parallel()

	stream := streamInit + "\n" + secondResponse + "\n" +
		`{"type":"result","subtype":"success","session_id":"session-1","is_error":false,"result":"done","total_cost_usd":1,"usage":{"input_tokens":1,"output_tokens":2},"terminal_reason":"completed"}` + "\n"
	result, _, err := runRecordedStream(t, &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, Stdout: stream}}})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.UsagePartial || result.UsageReading == nil || result.UsageReading.Counters.Output.Tokens != 2 {
		t.Fatalf("usage = %+v (partial %t), want the terminal's own", result.UsageReading, result.UsagePartial)
	}
}
