package runstate

import (
	"strings"
	"testing"
	"time"
)

// A document keeps the latest returned runs the stop counts, and a record
// keeping more, or a run with no findings, is refused.
func TestReturnedRunsKeepTheLatestTheStopCounts(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 12, 9, 18, 30, 0, 0, time.UTC)
	var runs []ReturnedRun
	for _, name := range []string{"run-1", "run-2", "run-3", "run-4"} {
		runs = KeepReturnedRun(runs, ReturnedRun{Run: name, Findings: "returned by " + name, At: at})
	}
	if len(runs) != MaxDocumentReturns || runs[0].Run != "run-2" || runs[len(runs)-1].Run != "run-4" {
		t.Fatalf("kept %+v, want the latest %d", runs, MaxDocumentReturns)
	}
	if err := validateReturnedRuns(runs); err != nil {
		t.Fatalf("validateReturnedRuns() = %v", err)
	}
	for name, invalid := range map[string][]ReturnedRun{
		"too many":    append(runs, ReturnedRun{Run: "run-5", Findings: "more", At: at}),
		"no findings": {{Run: "run-1", At: at}},
		"no time":     {{Run: "run-1", Findings: "returned"}},
		"too long":    {{Run: "run-1", Findings: strings.Repeat("x", MaxHandedBackReasonBytes+1), At: at}},
	} {
		if validateReturnedRuns(invalid) == nil {
			t.Errorf("%s: validated, want it refused", name)
		}
	}
}
