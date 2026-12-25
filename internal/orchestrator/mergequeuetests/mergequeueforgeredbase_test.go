package mergequeuetests

// A required check GitHub fails on a merge queue candidate, and on the target
// at the candidate's base as well, is the change's where the failing test is
// in a directory the change touches, so it is handed back rather than waited
// on; and where it is not, the entry steps aside so the entries behind it go
// on, instead of staying first in the order on every pass (mergequeuequick.go,
// runstate's MergeQueueGeneration.WaitsOnTarget).

import (
	"context"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/testharness"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// extraPaths is the candidate's checkout with more paths said to be changed,
// so a test in a Go package can be judged touched by a fixture whose change is
// one text file.
type extraPaths struct {
	orchestrator.MergeQueueCandidates
	extra []string
}

func (e extraPaths) CandidatePaths(ctx context.Context, base, candidate string) ([]string, error) {
	paths, err := e.MergeQueueCandidates.CandidatePaths(ctx, base, candidate)
	return append(paths, e.extra...), err
}

func TestARequiredCheckFailingInATestTheChangeTouchesIsTheChangesThoughTheTargetFailsItToo(t *testing.T) {
	t.Parallel()

	f, _ := testharness.RaceRedEverywhere(t)
	f.Worker.Candidates = extraPaths{MergeQueueCandidates: f.Worker.Candidates, extra: []string{"internal/epicjoin/operator.go"}}
	if verification, err := f.Work(); err != nil || verification.Verified {
		t.Fatalf("Work() = %#v, %v; want the candidate refused for the failed race check", verification, err)
	}
	generations := f.Generations()
	latest := generations[len(generations)-1]
	if result, read := latest.CIChecks.ResultAtBase("race"); !read || result != "failed" {
		t.Fatalf("race at the base = %q, %v; want it read as failed there too", result, read)
	}
	if latest.WaitsOnTarget() {
		t.Fatal("a candidate failing in a test the change touches was set to wait on the target, which keeps it at the head of the queue")
	}
	failure, failed, err := orchestrator.ClassifyMergeQueueFailure(orchestrator.MergeQueueFailureEvidence{Generations: generations, Configured: latest.Checks})
	if err != nil || !failed || failure.Class != runstate.MergeQueueCandidateDefect || failure.Check != "race" || !failure.Attributed {
		t.Fatalf("ClassifyMergeQueueFailure() = %#v, %v, %v; want the change's defect on race, handed back to its run", failure, failed, err)
	}
	if failure.FailedCheck == nil || failure.FailedCheck.Command != "race" {
		t.Fatalf("the hand-back carries %#v, want the failed race job's record", failure.FailedCheck)
	}
	for _, want := range []string{"race", "a directory the change touches", "TestAScopeQuestion in example.com/shop/internal/epicjoin, a package the change touches"} {
		if !strings.Contains(failure.Reason, want) {
			t.Fatalf("the hand-back's reason does not say %q:\n%s", want, failure.Reason)
		}
	}
}
