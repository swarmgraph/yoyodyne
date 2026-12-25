package health

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func TestHarnessActsSectionListsEachActWithItsStopReasonAndCheck(t *testing.T) {
	t.Parallel()
	if got := HarnessActsSection(nil); got != "" {
		t.Fatalf("no acts = %q, want nothing", got)
	}
	at := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	section := HarnessActsSection([]runstate.HarnessActOnStop{{RunID: "run-1", WorkItemID: "yoyodyne-1", WorkItemTitle: "Read closed items once",
		Stop:    runstate.RunStop{Attempt: 2, StoppedAt: at, Reason: runstate.StopUsagePause},
		Request: runstate.RecoveryRequest{Action: runstate.RecoverHold, Reason: "the limit has not reset.", RequestedAt: at.Add(time.Hour), Harness: &runstate.HarnessActing{Since: at, Verified: "wait-recorded: holds"}}}})
	actedAt := at.Add(time.Hour).Local().Format("Jan 2 15:04 MST")
	for _, want := range []string{"while you were unavailable", `hold on run run-1, of "Read closed items once" (yoyodyne-1)`, "attempt 2", "usage-pause",
		"at " + actedAt + ". Why: the limit has not reset.", "Check: wait-recorded: holds"} {
		if !strings.Contains(section, want) {
			t.Fatalf("section does not say %q:\n%s", want, section)
		}
	}
}

// An act on a run whose record keeps no title names its item by identifier
// alone, never by an empty title.
func TestHarnessActsSectionNamesAnUntitledItemByItsIdentifier(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	section := HarnessActsSection([]runstate.HarnessActOnStop{{RunID: "run-2", WorkItemID: "yoyodyne-2",
		Stop:    runstate.RunStop{Attempt: 1, StoppedAt: at, Reason: runstate.StopUsagePause},
		Request: runstate.RecoveryRequest{Action: runstate.RecoverContinue, Reason: "the limit reset.", RequestedAt: at, Harness: &runstate.HarnessActing{Since: at}}}})
	if !strings.Contains(section, "continue on run run-2, of yoyodyne-2, for") || strings.Contains(section, `""`) {
		t.Fatalf("section = %s, want the item named by its identifier alone", section)
	}
}
