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
	section := HarnessActsSection([]runstate.HarnessActOnStop{{RunID: "run-1", WorkItemID: "yoyodyne-1",
		Stop:    runstate.RunStop{Attempt: 2, StoppedAt: at, Reason: runstate.StopUsagePause},
		Request: runstate.RecoveryRequest{Action: runstate.RecoverHold, Reason: "the limit has not reset.", RequestedAt: at.Add(time.Hour), Harness: &runstate.HarnessActing{Since: at, Verified: "wait-recorded: holds"}}}})
	for _, want := range []string{"while you were unavailable", "hold on run run-1 (yoyodyne-1)", "attempt 2", "usage-pause", "the limit has not reset.", "Check: wait-recorded: holds"} {
		if !strings.Contains(section, want) {
			t.Fatalf("section does not say %q:\n%s", want, section)
		}
	}
}
