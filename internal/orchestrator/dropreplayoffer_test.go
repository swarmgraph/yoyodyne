package orchestrator

import (
	"slices"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// For a run whose approved change the forge did not merge, the list offers a
// repair exactly where carrying one out would replay or repair it, with its
// branch and checkout in the repository: the offer (runstate.DecisionsAccepted)
// and the carry-out (replaysDroppedMerge, continuableRepair) read the same
// checks of the record.
func TestTheListOffersARepairOfADroppedMergeExactlyWhereOneIsCarriedOut(t *testing.T) {
	t.Parallel()
	dropped := continuableState()
	dropped.Status = runstate.StatusFailed
	dropped.Phase = runstate.PhaseIntegrating
	dropped.CheckFailure, dropped.ReviewFindingDetails, dropped.ReviewFindings = nil, nil, 0
	dropped.ReviewDecision, dropped.ReviewSessionID = runstate.ReviewApprove, "review-1"
	dropped.Integration = &runstate.Integration{TargetBranch: dropped.TargetBranch, SourceCommit: strings.Repeat("b", 40), ThroughPullRequest: true}
	dropped.PullRequest = &runstate.PullRequest{Remote: "origin", Branch: dropped.Branch, Number: 7, URL: "https://example.invalid/pull/7", HeadCommit: strings.Repeat("b", 40), State: "open"}
	dropped.MergeDrop = &runstate.MergeDrop{At: dropped.StartedAt, Reason: "the forge dropped it"}

	closed := dropped
	closedRequest := *dropped.PullRequest
	closedRequest.State = "closed"
	closed.PullRequest = &closedRequest
	unapproved := dropped
	unapproved.ReviewDecision = ""
	noSession := dropped
	noSession.ProviderSessionID = ""
	red := dropped
	redRequest := *dropped.PullRequest
	redRequest.Checks = &runstate.PullRequestChecks{HeadCommit: redRequest.HeadCommit, ReadAt: dropped.StartedAt, Failing: []runstate.FailingCheck{{Name: "test", OnChange: []string{"main.go"}}}}
	red.PullRequest = &redRequest
	local := dropped
	localIntegration := *dropped.Integration
	localIntegration.ThroughPullRequest = false
	local.Integration = &localIntegration

	found := triage.Found{BranchThere: true, WorktreeThere: true}
	for name, state := range map[string]runstate.State{
		"replayable": dropped, "closed pull request": closed, "no standing approval": unapproved,
		"no developer session": noSession, "failing forge checks": red, "promoted locally": local,
	} {
		accepted, refused := runstate.DecisionsAccepted(state)
		offered := slices.Contains(accepted, runstate.TriageDecisionRepair)
		carried := replaysDroppedMerge(state, found) || continuableRepair(state, found) == nil
		if offered != carried {
			t.Fatalf("%s: the list offers a repair = %v (refusal %q), and carrying one out goes ahead = %v", name, offered, refused[runstate.TriageDecisionRepair], carried)
		}
		if name == "replayable" && !replaysDroppedMerge(state, found) {
			t.Fatalf("the replayable dropped merge is not replayed, so the test does not reach the replay")
		}
		if name == "replayable" && !offered {
			t.Fatalf("a replayable dropped merge is not offered a repair: %q", refused[runstate.TriageDecisionRepair])
		}
	}
}
