package runstate

// What a run's record alone says about replaying an approved change the forge
// did not merge, or one that lost its race to land: bringing it up to date onto
// its target from its kept branch rather than handing it to a developer. Both
// the repair step that carries a replay out (orchestrator.replaysDroppedMerge,
// replaysLostRace and continuableRepair) and the list's offer of a repair
// (repairRefusal) answer from these, so the offer and the carry-out cannot
// disagree about what the record shows.

import (
	"fmt"
	"strings"
)

// DropReplayRefusal says why a repair cannot bring a run's change up to date
// onto its target, and nothing where it can: its approved change landed through
// an open pull request whose branch, worktree, approval and developer session
// the run still has, with a resumption left to spend (Unreplayable).
func (s State) DropReplayRefusal() string {
	switch {
	case s.Integration == nil:
		return "its record carries no approved change awaiting the merge"
	case s.PullRequest == nil:
		return "its record names no pull request"
	case s.PullRequest.Closed():
		return fmt.Sprintf("pull request %d is closed", s.PullRequest.Number)
	}
	return s.Unreplayable()
}

// Unreplayable says why a run whose change is promoted through a pull request
// cannot be put back at its promotion, and nothing for one that can. It reads
// s.Integration, which the caller has already found set.
func (s State) Unreplayable() string {
	switch {
	case !s.Integration.ThroughPullRequest:
		return "its change was promoted onto the local target already, so there is no unlanded head to bring up to date"
	case s.WorktreePath == "" || s.WorktreeRemoved:
		return "its worktree is gone"
	case s.Branch == "" || s.BranchRemoved:
		return "its branch is gone"
	case s.ReviewDecision != ReviewApprove || strings.TrimSpace(s.ReviewSessionID) == "":
		return "its record carries no standing approval"
	case strings.TrimSpace(s.ProviderSessionID) == "":
		return "its record names no developer session"
	case s.ResumptionsLeft() == 0:
		return fmt.Sprintf("its promotion has been resumed %d times, which is the record's bound", MaxIntegrationResumptions)
	}
	return ""
}

// MergeWithdrawnOverForgeChecksUnkept reports an older record whose merge was
// withdrawn with failing forge checks and that kept no failing check to hand a
// developer: a repair has nothing to give one and a replay would queue the
// same failing change again, so a re-run is what it supports.
func (s State) MergeWithdrawnOverForgeChecksUnkept() bool {
	return s.CheckFailure == nil && s.MergeDrop != nil && s.PullRequest != nil && s.PullRequest.Checks != nil && s.PullRequest.Checks.Red()
}

// ForgeChecksFailTheChange reports a pull request whose forge checks fail on
// the change itself, which a replay would only queue again.
func (s State) ForgeChecksFailTheChange() bool {
	return s.PullRequest != nil && s.PullRequest.Checks != nil && s.PullRequest.Checks.ChangeFails()
}

// LostRaceReplayableOnRecord reports a run that lost its race to land whose
// record holds what a replay of it needs: an approved change awaiting its
// promotion, a developer session, a resumption left to spend, and the kept
// worktree and branch named. Whether the branch is still there is asked of the
// repository when the replay is carried out.
func (s State) LostRaceReplayableOnRecord() bool {
	if !s.LostItsRace() || !s.ApprovedAwaitingIntegration() {
		return false
	}
	if strings.TrimSpace(s.ProviderSessionID) == "" || s.ResumptionsLeft() == 0 {
		return false
	}
	return s.WorktreePath != "" && s.Branch != "" && s.BaseCommit != "" && s.TargetBranch != ""
}
