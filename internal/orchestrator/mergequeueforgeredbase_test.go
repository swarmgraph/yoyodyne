package orchestrator

// A required check GitHub fails on a merge queue candidate, and on the target
// at the candidate's base as well, is the change's where the failing test is
// in a directory the change touches, so it is handed back rather than waited
// on; and where it is not, the entry steps aside so the entries behind it go
// on, instead of staying first in the order on every pass (mergequeuequick.go,
// runstate's MergeQueueGeneration.WaitsOnTarget).

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/review"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// extraPaths is the candidate's checkout with more paths said to be changed,
// so a test in a Go package can be judged touched by a fixture whose change is
// one text file.
type extraPaths struct {
	MergeQueueCandidates
	extra []string
}

func (e extraPaths) CandidatePaths(ctx context.Context, base, candidate string) ([]string, error) {
	paths, err := e.MergeQueueCandidates.CandidatePaths(ctx, base, candidate)
	return append(paths, e.extra...), err
}

// raceRedEverywhere is a quick fixture whose forge fails the required race
// check on every commit, the candidate's base included, and whose log of that
// job names one failing test in internal/epicjoin.
func raceRedEverywhere(t *testing.T) (*queueFixture, *queueForge) {
	t.Helper()
	f, forge := quickFixture(t, func(_, name string, _ int) publish.CheckResult {
		if name == "race" {
			return publish.CheckFailed
		}
		return publish.CheckPassed
	})
	forge.output = func(check publish.RequiredCheck) (publish.CheckOutput, error) {
		if check.Name != "race" {
			return publish.CheckOutput{}, errors.New("only race failed")
		}
		return publish.CheckOutput{FailingTests: []string{"TestAScopeQuestion"}, Tail: "--- FAIL: TestAScopeQuestion (0.01s)\n" +
			"    operator_test.go:40: data race\nFAIL\nFAIL\texample.com/shop/internal/epicjoin\t1.2s\n"}, nil
	}
	return f, forge
}

func TestARequiredCheckFailingInATestTheChangeTouchesIsTheChangesThoughTheTargetFailsItToo(t *testing.T) {
	t.Parallel()

	f, _ := raceRedEverywhere(t)
	f.worker.Candidates = extraPaths{MergeQueueCandidates: f.worker.Candidates, extra: []string{"internal/epicjoin/operator.go"}}
	if verification, err := f.work(); err != nil || verification.Verified {
		t.Fatalf("Work() = %#v, %v; want the candidate refused for the failed race check", verification, err)
	}
	generations := f.generations()
	latest := generations[len(generations)-1]
	if result, read := latest.CIChecks.ResultAtBase("race"); !read || result != "failed" {
		t.Fatalf("race at the base = %q, %v; want it read as failed there too", result, read)
	}
	if latest.WaitsOnTarget() {
		t.Fatal("a candidate failing in a test the change touches was set to wait on the target, which keeps it at the head of the queue")
	}
	failure, failed, err := ClassifyMergeQueueFailure(MergeQueueFailureEvidence{Generations: generations, Configured: latest.Checks})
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

func TestARequiredCheckTheTargetFailsTooInTestsTheChangeDoesNotTouchStepsAsideForTheEntriesBehind(t *testing.T) {
	t.Parallel()

	f, _ := raceRedEverywhere(t)
	if verification, err := f.work(); err != nil || verification.Verified || verification.Entry.EntryID != f.entry.EntryID {
		t.Fatalf("Work() = %#v, %v; want the first entry refused for the failed race check", verification, err)
	}
	generations := f.generations()
	latest := generations[len(generations)-1]
	failure, failed, err := ClassifyMergeQueueFailure(MergeQueueFailureEvidence{Generations: generations, Configured: latest.Checks})
	if err != nil || !failed || failure.Class != runstate.MergeQueueTargetFailure || failure.Class.Charged() {
		t.Fatalf("ClassifyMergeQueueFailure() = %#v, %v, %v; want the target's failure, charged to nobody", failure, failed, err)
	}
	if !latest.WaitsOnTarget() {
		t.Fatal("a candidate whose race check fails on the target too does not step aside, so it stays at the head of the queue")
	}

	// A change admitted behind it is taken next, while the target stays put.
	behind := admitBehind(t, f, "behind", "behind.txt")
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	choice, found, err := f.worker.next(ctx, queueKey)
	if err != nil || !found || choice.Entry.EntryID != behind.EntryID {
		t.Fatalf("next() = %#v, %v, %v; want the entry behind taken while the first waits on the target", choice, found, err)
	}
	if verification, err := f.work(); err != nil || verification.Entry.EntryID != behind.EntryID {
		t.Fatalf("Work() = %#v, %v; want the queue working the entry behind", verification, err)
	}
	if count := len(f.generations()); count != len(generations) {
		t.Fatalf("the first entry has %d candidates, want it left at %d while the target has not moved", count, len(generations))
	}
}

// admitBehind admits a second change behind the fixture's entry, on a branch of
// its own adding file, approved by a review of its own.
func admitBehind(t *testing.T, f *queueFixture, branch, file string) runstate.MergeQueueEntry {
	t.Helper()
	runPipelineGit(t, f.repository, "switch", "-c", branch, "main")
	writeQueueFile(t, f.repository, file, "behind\n")
	runPipelineGit(t, f.repository, "add", file)
	runPipelineGit(t, f.repository, "commit", "-m", "the change on "+branch)
	head := gitLine(t, f.repository, "rev-parse", "HEAD")
	runPipelineGit(t, f.repository, "switch", "main")
	runID, err := runstate.NewRunID()
	if err != nil {
		t.Fatal(err)
	}
	runs := f.runs.(*admittedRun)
	if runs.others == nil {
		runs.others = map[string]runstate.State{}
	}
	runs.others[runID] = runstate.State{
		RunID: runID, WorkItemID: "yoyodyne-task", ProviderSessionID: "developer-session-" + branch, Branch: branch,
		ReviewDecision: string(review.DecisionApprove), ReviewSessionID: "earlier-reviewer-session", ReviewHeadCommit: head,
	}
	entry, _, err := f.queue.Admit(context.Background(), runstate.MergeQueueAdmission{
		Key: queueKey, WorkItemID: "yoyodyne-task", WorkItemTitle: "The change on " + branch, RunID: runID,
		ApprovedHead: head, IntegrationPolicy: "automatic", Mode: runstate.MergeQueueHarness, ModeEvidence: harnessModeEvidence(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if entries, err := f.queue.Entries(queueKey); err != nil || !slices.ContainsFunc(entries, func(e runstate.MergeQueueEntry) bool { return e.EntryID == entry.EntryID }) {
		t.Fatalf("entries = %#v, %v; want the change behind admitted", entries, err)
	}
	return entry
}
