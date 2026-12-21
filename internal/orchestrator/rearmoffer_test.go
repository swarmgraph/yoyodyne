package orchestrator

import (
	"slices"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The list offers a re-arm of a published change exactly where the step that
// carries one out finds, from the run's record, the merge it would repeat: the
// offer (runstate.DecisionsAccepted) and the carry-out (rearmablePublication)
// read the same checks (runstate.State.RearmRefusal).
func TestTheListOffersARearmExactlyWhereOneIsCarriedOut(t *testing.T) {
	t.Parallel()
	head := strings.Repeat("b", 40)
	dropped := continuableState()
	dropped.Phase = runstate.PhaseIntegrating
	dropped.CheckFailure, dropped.ReviewFindingDetails, dropped.ReviewFindings = nil, nil, 0
	dropped.ReviewDecision, dropped.ReviewSessionID = runstate.ReviewApprove, "review-1"
	dropped.Integration = &runstate.Integration{TargetBranch: dropped.TargetBranch, SourceCommit: head, ThroughPullRequest: true}
	dropped.PullRequest = &runstate.PullRequest{Remote: "origin", Branch: dropped.Branch, Number: 7, URL: "https://example.invalid/pull/7", HeadCommit: head, State: "open", MergeMethod: "squash"}
	dropped.MergeDrop = &runstate.MergeDrop{At: dropped.StartedAt, Reason: "the forge dropped it"}

	with := func(change func(*runstate.State)) runstate.State {
		state := dropped
		request := *dropped.PullRequest
		state.PullRequest = &request
		integration := *dropped.Integration
		state.Integration = &integration
		change(&state)
		return state
	}
	for name, testCase := range map[string]struct {
		state runstate.State
		want  bool
	}{
		"a dropped merge to repeat": {dropped, true},
		"nothing published":         {with(func(s *runstate.State) { s.PullRequest = nil }), false},
		"failed its forge checks": {with(func(s *runstate.State) {
			s.CheckFailure = &runstate.CheckFailure{Command: "forge", ExitCode: 1, Output: "FAIL", ForgeHeadCommit: head}
		}), false},
		"no promotion":      {with(func(s *runstate.State) { s.Integration = nil }), false},
		"already merged":    {with(func(s *runstate.State) { s.PullRequest.Merged = true }), false},
		"no merge method":   {with(func(s *runstate.State) { s.PullRequest.MergeMethod = "" }), false},
		"head not promoted": {with(func(s *runstate.State) { s.PullRequest.HeadCommit = strings.Repeat("c", 40) }), false},
	} {
		accepted, refused := runstate.DecisionsAccepted(testCase.state)
		offered := slices.Contains(accepted, runstate.TriageDecisionRearm)
		_, _, err := rearmablePublication(testCase.state)
		if offered != (err == nil) {
			t.Fatalf("%s: the list offers a re-arm = %v (refusal %q), and carrying one out refuses with %v", name, offered, refused[runstate.TriageDecisionRearm], err)
		}
		if offered != testCase.want {
			t.Fatalf("%s: the list offers a re-arm = %v, want %v (refusal %q)", name, offered, testCase.want, refused[runstate.TriageDecisionRearm])
		}
	}
}
