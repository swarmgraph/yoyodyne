package orchestrator

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/protectedpath"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// refusedAnswer is the protected path the developer below writes in answer to
// the review.
const refusedAnswer = "docs/product/brief.md"

// answerReviewWithRefusedPath is a developer whose first attempt passes the
// checks and is sent back by the reviewer, and whose answer to the review
// touches a path the item never granted. Its third attempt takes the path back
// out and breaks a check instead; every later attempt fixes the check.
func answerReviewWithRefusedPath(t *testing.T) func(backend.RunRequest) error {
	attempts := 0
	return func(request backend.RunRequest) error {
		attempts++
		switch attempts {
		case 1:
			return os.WriteFile(filepath.Join(request.WorkingDirectory, "feature.txt"), []byte("implemented\n"), 0o600)
		case 2:
			return writeUpstream(t, request.WorkingDirectory, refusedAnswer, "a brief answering the review\n")
		case 3:
			if err := os.Remove(filepath.Join(request.WorkingDirectory, filepath.FromSlash(refusedAnswer))); err != nil {
				return err
			}
			return os.WriteFile(filepath.Join(request.WorkingDirectory, "broken.txt"), []byte("answering the review\n"), 0o600)
		default:
			return os.Remove(filepath.Join(request.WorkingDirectory, "broken.txt"))
		}
	}
}

// requireRefusalAndReview fails unless a developer prompt carries both the
// refused path and the findings of the review it came after, the refusal's
// account first and then the review it came after.
func requireRefusalAndReview(t *testing.T, label, prompt string) {
	t.Helper()
	for _, want := range []string{
		"# Protected paths: repair required",
		"- " + refusedAnswer,
		"## The review this refusal came after",
		"First an independent reviewer examined an earlier version of your change",
		"Then the change that answered them was refused for the paths above",
		"Reviewer summary: the change misses the acceptance criteria",
		`"message": "add the missing file"`,
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("%s is missing %q:\n%s", label, want, prompt)
		}
	}
}

// TestARefusedPathAfterAReviewKeepsTheReviewersFindings drives a review that
// sends findings back followed by a protected path refused on the answer to
// them. The run record keeps both, with the review recorded on the refusal as
// the one it came after, and both reach the developer: on the next attempt in
// the same process, on the attempt a restarted process reissues, and in a fresh
// session's briefing. A check that then fails on the attempt that took the path
// back out still carries the same review.
func TestARefusedPathAfterAReviewKeepsTheReviewersFindings(t *testing.T) {
	t.Parallel()

	t.Run("next attempts", func(t *testing.T) {
		t.Parallel()
		repository, worktreeRoot, store := restartableFixture(t)
		tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Task", Status: "open"}}
		provider := orchestratortest.RoleBackend(answerReviewWithRefusedPath(t), repairVerdict)
		pipeline := automatic(newSharedPipeline(t, repository, worktreeRoot, store, tracker, provider, []string{reviewThenBrokenCheck}), provider)
		pipeline.Config.Execution.RepairAttemptsBeforeReplan = 4
		if _, err := pipeline.Run(context.Background(), tracker.Item.ID); err == nil {
			t.Fatal("Run() error = nil, want the reviewer's standing repair to end the run")
		}
		developerRequests := provider.RequestsForRole(domain.RoleDeveloper)
		if len(developerRequests) < 4 {
			t.Fatalf("developer invocations = %d, want the attempts after the refusal and after the failing check", len(developerRequests))
		}
		requireRefusalAndReview(t, "the attempt after the refused path", developerRequests[2].Prompt)
		// The attempt between the refusal and the failing check reached no
		// reviewer, so the check failure keeps the same review.
		requireCheckAndReview(t, "the attempt after the check that failed past the refusal", developerRequests[3].Prompt)
	})

	t.Run("restarted and fresh session", func(t *testing.T) {
		t.Parallel()
		repository, worktreeRoot, store := restartableFixture(t)
		tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Task", Status: "open"}}
		// The process dies once the attempt answering the refusal is recorded
		// and before it is issued, so what the next developer is told comes from
		// the durable record alone.
		interrupted := &interruptedStore{StateStore: store, atAttempt: 2, allowSaves: 1}
		first := orchestratortest.RoleBackend(answerReviewWithRefusedPath(t), repairVerdict)
		firstPipeline := automatic(newSharedPipeline(t, repository, worktreeRoot, interrupted, tracker, first, []string{reviewThenBrokenCheck}), first)
		firstOutcome, err := firstPipeline.Run(context.Background(), tracker.Item.ID)
		if err == nil || !interrupted.stopped {
			t.Fatalf("interrupted Run() error = %v, stopped = %t", err, interrupted.stopped)
		}
		state, err := store.Load(firstOutcome.RunID)
		if err != nil {
			t.Fatalf("Load() interrupted state error = %v", err)
		}
		if state.Phase != runstate.PhaseDeveloping || state.RepairAttempts != 2 {
			t.Fatalf("interrupted state = phase %q at attempt %d, want the developing phase at attempt 2", state.Phase, state.RepairAttempts)
		}
		refusal := state.PathRefusal
		if refusal == nil || len(refusal.Paths) != 1 || refusal.Paths[0] != refusedAnswer {
			t.Fatalf("record lost the refused path: %#v", refusal)
		}
		// The review is on the record beside the refusal, as the one it came
		// after, rather than replaced by it.
		before := refusal.ReviewBefore
		if before == nil || len(before.Findings) != 1 || before.Findings[0].Message != "add the missing file" {
			t.Fatalf("record lost the reviewer's findings when the path was refused: %#v", before)
		}
		if before.Decision != runstate.ReviewRepair || before.Summary != "the change misses the acceptance criteria" || before.ReviewedCommit == "" {
			t.Fatalf("review before the refusal = %#v, want the repair verdict and the commit it read", before)
		}
		if state.ReviewDecision != "" || len(state.ReviewFindingDetails) != 0 {
			t.Fatalf("record still holds the review as a verdict on the refused change: decision %q, findings %#v", state.ReviewDecision, state.ReviewFindingDetails)
		}

		// A developer started fresh on the run is briefed from the same record.
		freshState := state
		freshState.ProviderSessionID = ""
		repair, err := resumedDeveloperPrompt(freshState, "", "", "# Assigned work item\n", scratchForTest, []string{reviewThenBrokenCheck}, gitworktree.DiffLimits{}, shippedDeveloperTools(), protectedpath.Protect(firstPipeline.Config), 3)
		if err != nil {
			t.Fatalf("resumedDeveloperPrompt() error = %v", err)
		}
		requireRefusalAndReview(t, "a fresh session's briefing", freshSessionRepairPrompt(repair, "", "# Assigned work item\n", freshState))

		// A restarted process reissues the recorded attempt with both, and the run
		// goes on to finish.
		second := orchestratortest.RoleBackend(func(request backend.RunRequest) error {
			return os.Remove(filepath.Join(request.WorkingDirectory, filepath.FromSlash(refusedAnswer)))
		}, approveVerdict)
		resumed := automatic(newSharedPipeline(t, repository, worktreeRoot, store, tracker, second, []string{reviewThenBrokenCheck}), second)
		if _, err := resumed.Run(context.Background(), tracker.Item.ID); err != nil {
			t.Fatalf("resumed Run() error = %v", err)
		}
		developerRequests := second.RequestsForRole(domain.RoleDeveloper)
		if len(developerRequests) != 1 {
			t.Fatalf("resumed developer invocations = %d, want the one recorded attempt reissued", len(developerRequests))
		}
		requireRefusalAndReview(t, "the reissued attempt", developerRequests[0].Prompt)
		finished, err := store.Load(firstOutcome.RunID)
		if err != nil {
			t.Fatalf("Load() finished state error = %v", err)
		}
		if finished.PathRefusal != nil {
			t.Fatalf("finished run kept the repaired refusal: %#v", finished.PathRefusal)
		}
	})
}

// TestARefusalKeepsTheReviewAnEarlierFailureOrRefusalKept is a refused path
// after a check failure or refusal that kept a review: no reviewer saw the
// attempts between, so the findings are as outstanding as they were.
func TestARefusalKeepsTheReviewAnEarlierFailureOrRefusalKept(t *testing.T) {
	reviewed := func() activeRun {
		return activeRun{state: runstate.State{
			ReviewDecision:       runstate.ReviewRepair,
			ReviewSummary:        "the change misses the acceptance criteria",
			ReviewFindings:       1,
			ReviewFindingDetails: []runstate.Finding{{Severity: "blocker", Message: "add the missing file"}},
		}}
	}
	refused := runstate.PathRefusal{Paths: []string{refusedAnswer}}
	requireKept := func(label string, refusal *runstate.PathRefusal) {
		t.Helper()
		if refusal == nil || refusal.ReviewBefore == nil || len(refusal.ReviewBefore.Findings) != 1 || refusal.ReviewBefore.Findings[0].Message != "add the missing file" {
			t.Fatalf("%s lost the review: %#v", label, refusal)
		}
		if err := refusal.Validate(); err != nil {
			t.Fatalf("%s does not validate: %v", label, err)
		}
	}

	afterCheck := reviewed()
	afterCheck.recordCheckFailure(checkFailure{result: checkResultExiting("make test", 2)})
	afterCheck.recordPathRefusal(refused)
	requireKept("a refusal after a check failure", afterCheck.state.PathRefusal)
	if afterCheck.state.CheckFailure != nil {
		t.Fatalf("refusal kept the check failure it replaced: %#v", afterCheck.state.CheckFailure)
	}

	twice := reviewed()
	twice.recordPathRefusal(refused)
	twice.recordPathRefusal(refused)
	requireKept("a second refusal", twice.state.PathRefusal)

	// A refusal with no review before it records none.
	none := activeRun{state: runstate.State{}}
	none.recordPathRefusal(refused)
	if none.state.PathRefusal.ReviewBefore != nil {
		t.Fatalf("refusal with no review before it recorded one: %#v", none.state.PathRefusal.ReviewBefore)
	}
}
