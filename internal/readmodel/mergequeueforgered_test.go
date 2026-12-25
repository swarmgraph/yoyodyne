package readmodel

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// forgeRedGeneration is a candidate whose one local check passed and whose
// required race check GitHub failed on it and at its base, with the failing
// test judged touched by the change or not.
func forgeRedGeneration(touched bool) runstate.MergeQueueGeneration {
	finished := time.Date(2026, 11, 28, 12, 9, 0, 0, time.UTC)
	g := runstate.MergeQueueGeneration{
		Number: 1, EntryID: "mqe-one", EntryOrder: 931, TargetBranch: "main", TargetBase: "b8d9410acc65aa3a76574fd68d17a8fbcf52465a",
		Heads: []string{"c63d040deeb6e984402e5b3b48f032a2e2d53bf1"}, Candidate: "514994deecea21588e6231f1a2a0bc936c966673",
		Checks: runstate.MergeQueueCheckConfiguration{Commands: []string{"make build"}, Digest: "digest", ForgeChecks: []string{"test", "race"}},
	}
	g.CheckRun = &runstate.MergeQueueCheckEvidence{Binding: g.Binding(), FinishedAt: &finished, Results: []runstate.MergeQueueCheckResult{{Command: "make build", Passed: true}}}
	g.CIChecks = &runstate.MergeQueueCIEvidence{
		Binding: g.Binding(), Commit: g.Candidate, Base: g.TargetBase,
		Checks: []runstate.CICheckEvidence{{Name: "test", Result: "passed", Commit: g.Candidate}, {Name: "race", Result: "failed", Commit: g.Candidate}},
		AtBase: []runstate.CICheckEvidence{{Name: "race", Result: "failed", Commit: g.TargetBase}},
		Failures: []runstate.MergeQueueFailedCheck{{Command: "race", ForgeTests: &runstate.ForgeTestJudgment{
			Tests: []runstate.ForgeTest{{Name: "TestAScopeQuestion", Package: "github.com/mason-bryant/yoyodyne/internal/epicjoin", Touched: touched}},
		}}},
	}
	return g
}

// An entry whose required check GitHub fails at the base too, in no test the
// change touches, is shown waiting on the target, naming the check; one whose
// failing test the change touches is not, because it is the change's failure.
func TestAnEntryWhoseRequiredCheckFailsOnTheTargetTooIsShownWaitingOnTheTarget(t *testing.T) {
	t.Parallel()

	var read QueueEntryStanding
	placeByCandidate(&read, []runstate.MergeQueueGeneration{forgeRedGeneration(false)})
	if read.State != QueueEntryTargetRed || !strings.Contains(read.Why, "GitHub's required check race fails on main") {
		t.Fatalf("standing = %q, %q; want it shown waiting on the target, naming the race check", read.State, read.Why)
	}

	read = QueueEntryStanding{}
	placeByCandidate(&read, []runstate.MergeQueueGeneration{forgeRedGeneration(true)})
	if read.State == QueueEntryTargetRed {
		t.Fatalf("standing = %q, %q; a failure in a test the change touches is not the target's", read.State, read.Why)
	}
}
