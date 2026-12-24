package runstate

import (
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// Her last completed pass is the latest one that took a turn, did not fail and
// was not a skipped firing.
func TestLastCompletedPassEndSkipsPassesThatDidNotComplete(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	passes := []Sweep{
		{Role: domain.RoleDevelopmentManager, Turns: 1, StartedAt: at, EndedAt: at.Add(time.Minute)},
		{Role: domain.RoleDevelopmentManager, Turns: 1, Failed: true, StartedAt: at.Add(time.Hour), EndedAt: at.Add(time.Hour + time.Minute)},
		{Role: domain.RoleDevelopmentManager, StartedAt: at.Add(2 * time.Hour)},
		{Role: domain.RoleArchitect, Turns: 1, StartedAt: at.Add(3 * time.Hour), EndedAt: at.Add(3 * time.Hour)},
	}
	if got := LastCompletedPassEnd(passes, domain.RoleDevelopmentManager); !got.Equal(at.Add(time.Minute)) {
		t.Fatalf("LastCompletedPassEnd() = %v, want %v", got, at.Add(time.Minute))
	}
	if got := LastCompletedPassEnd(nil, domain.RoleDevelopmentManager); !got.IsZero() {
		t.Fatalf("LastCompletedPassEnd(nil) = %v, want zero", got)
	}
}

// Only an applied continue the harness asked for on its own, on an ended run
// it still continues, is outstanding; her own request is not, and nor is one
// already taken up.
func TestHarnessContinueOutstandingIsOnlyTheHarnessesOwn(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	stopped := State{RunID: "run-1", Status: StatusFailed, Phase: PhaseChecking, WorktreePath: "/w", Branch: "b", BaseCommit: "c", TargetBranch: "main",
		ProviderSessionID: "s", Stops: []RunStop{{Attempt: 1, StoppedAt: at, Step: PhaseChecking, Kept: true, Reason: StopUsagePause, Cause: StopCauseOutside}}}
	settled := at.Add(time.Minute)
	stopped.RecoveryRequests = []RecoveryRequest{{ID: "h", Action: RecoverContinue, Outcome: RecoveryApplied, SettledAt: &settled, RequestedAt: settled,
		Harness: &HarnessActing{Since: at}}}
	stopped.RecoveryContinuation = &RecoveryContinuation{RequestID: "h", Action: RecoverContinue, RequestedAt: settled}
	if why := HarnessContinuable(stopped); why != "" {
		t.Fatalf("HarnessContinuable() = %q", why)
	}
	if _, outstanding := stopped.HarnessContinueOutstanding(); !outstanding {
		t.Fatal("the harness's own applied continue is outstanding")
	}
	hers := stopped
	hers.RecoveryRequests = []RecoveryRequest{{ID: "h", Action: RecoverContinue, Outcome: RecoveryApplied, SettledAt: &settled, RequestedAt: settled}}
	if _, outstanding := hers.HarnessContinueOutstanding(); outstanding {
		t.Fatal("her own continue is not the harness's to take up")
	}
	taken := stopped
	taken.TakeUpRecoveryContinuation(RecoverContinue, settled)
	if _, outstanding := taken.HarnessContinueOutstanding(); outstanding {
		t.Fatal("a continue taken up is not outstanding")
	}
	// Carried out, it counts once as the harness's continue, not again as a
	// stall's continuation.
	taken.RepairContinuations = []RepairContinuation{{ContinuedAt: settled, Stall: true, ByHarness: true, RecoveryRequest: "h"}}
	if acts := ActsOnStops([]State{taken}, nil); len(acts) != 1 || !acts[0].ByHarness {
		t.Fatalf("ActsOnStops() = %#v, want the one continue", acts)
	}
	if got := taken.HarnessStallContinuations(); got != 0 {
		t.Fatalf("HarnessStallContinuations() = %d, want 0", got)
	}
}
