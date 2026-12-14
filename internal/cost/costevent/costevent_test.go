package costevent

import (
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// The rule every reader of cost evidence shares: a line that may carry a cost
// and decodes is handed back, one that may and will not decode is counted as
// missing, and a line that cannot carry a cost is nobody's business however
// broken it is.
func TestTheReaderCountsUnreadableCostLinesAsMissing(t *testing.T) {
	var reader Reader
	priced, ok := reader.Read([]byte(`{"type":"run.completed","payload":{"session_id":"s","total_cost_usd":2.5}}`))
	if !ok || !priced.Terminal() || priced.Payload.TotalCostUSD != 2.5 || priced.NoCost() {
		t.Fatalf("Read() = %+v, %t; want the priced terminal", priced, ok)
	}
	if _, ok := reader.Read([]byte(`{"type":"process.output" not json`)); ok {
		t.Fatal("a broken line that cannot carry a cost was handed back")
	}
	if !reader.Complete() || reader.Missing() != "" {
		t.Fatalf("a broken line that cannot carry a cost made the total incomplete: %q", reader.Missing())
	}
	if _, ok := reader.Read([]byte(`{"type":"run.failed","payload":{"total_cost_usd":`)); ok {
		t.Fatal("an unreadable cost line was handed back as evidence")
	}
	if reader.Complete() || reader.Unreadable() != 1 {
		t.Fatalf("Unreadable() = %d, want the cost line counted as missing", reader.Unreadable())
	}
	if missing := reader.Missing(); !strings.Contains(missing, "1 line of the event log") || !strings.Contains(missing, "at least") {
		t.Fatalf("Missing() = %q, want what is missing said in words", missing)
	}
}

// A terminal recorded before the backends said whether the provider priced it
// is priced where it carries a figure at all.
func TestATerminalWithoutTheFlagIsPricedByWhetherItCarriesAFigure(t *testing.T) {
	var reader Reader
	unpriced, _ := reader.Read([]byte(`{"type":"run.completed","payload":{"session_id":"s"}}`))
	if !unpriced.NoCost() {
		t.Fatal("a terminal carrying no figure read as priced")
	}
	duplicate, ok := reader.Read([]byte(`{"type":"process.output","payload":{"anomaly":"` + execution.DuplicateTerminalAnomaly + `","total_cost_usd":1}}`))
	if !ok || !duplicate.DuplicateTerminal() || duplicate.Session("previous") != "previous" {
		t.Fatalf("Read() = %+v, %t; want a duplicate terminal priced against the session before it", duplicate, ok)
	}
}

func TestCarriesKeepsOnlyTheEventsACostIsRecordedOn(t *testing.T) {
	for _, test := range []struct {
		event execution.Event
		want  bool
	}{
		{execution.Event{Type: execution.EventRunCompleted}, true},
		{execution.Event{Type: execution.EventRunFailed}, true},
		{execution.Event{Type: execution.EventProcessOutput, Payload: []byte(`{"anomaly":"` + execution.DuplicateTerminalAnomaly + `","total_cost_usd":1}`)}, true},
		{execution.Event{Type: execution.EventProcessOutput, Payload: []byte(`{"text":"` + execution.DuplicateTerminalAnomaly + `"}`)}, false},
		{execution.Event{Type: execution.EventReviewStarted}, false},
		{execution.Event{Type: execution.EventReviewCompleted}, false},
	} {
		if got := Carries(test.event); got != test.want {
			t.Errorf("Carries(%s %s) = %v, want %v", test.event.Type, test.event.Payload, got, test.want)
		}
	}
}

// A terminal says which models the provider reported serving it, and where it
// is in its log; one that names no model reports none, which is unknown and
// not the model the harness asked for.
func TestATerminalSaysTheModelsTheProviderReportedAndItsPlace(t *testing.T) {
	var reader Reader
	named, ok := reader.Read([]byte(`{"sequence":7,"type":"run.completed","payload":{"total_cost_usd":1,"model_usage":{"claude-opus-4":{},"claude-haiku-4":{}}}}`))
	if !ok || named.Sequence != 7 || strings.Join(named.ReportedModels(), ",") != "claude-haiku-4,claude-opus-4" {
		t.Fatalf("Read() = %+v, %t; want sequence 7 and both models", named, ok)
	}
	unnamed, ok := reader.Read([]byte(`{"sequence":8,"type":"run.completed","payload":{"session_id":"thread"}}`))
	if !ok || len(unnamed.ReportedModels()) != 0 {
		t.Fatalf("Read() = %+v, %t; want no model reported", unnamed, ok)
	}
}
