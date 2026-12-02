package readmodel

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// What the development manager is told to do about a pull request the
// clean-up of earlier runs kept or could not close says what is true of that
// case, not the instruction meant for a leftover remote branch.
func TestAKeptOrUnclosedPullRequestTellsTheDevelopmentManagerWhatIsTrue(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		problem string
		says    []string
	}{
		"a closed item's kept request": {
			problem: "the work item is closed, but nothing shows its change on main or names what replaced it, so this may be the only copy of the work; pull request #863 " + ownership.PublicationKeptForDecision + " to decide",
			says:    []string{"harness closes this pull request and keeps its branch", "closed a week", "names a commit on the target branch", "retire-kept-change", "reopened"},
		},
		"a retired item's kept request": {
			problem: "the work item was retired without being done, and nothing shows its change on main or names what replaced it; pull request #959 " + ownership.PublicationKeptForDecision,
			says:    []string{"next `yoyo reconcile` closes this pull request", "reopen the item before then"},
		},
		"a close the forge refused": {
			problem: "pull request #1496 " + ownership.PublicationNotClosed + ": gh: timed out",
			says:    []string{"tries the close again"},
		},
	}
	for name, c := range cases {
		whose := reconcileFindingWhose(MoverDevelopmentManager, []runstate.ReconcileFinding{{Step: runstate.ReconcileSuperseded, Problem: c.problem}})
		for _, said := range c.says {
			if !strings.Contains(whose, said) {
				t.Errorf("%s: %q does not say %q", name, whose, said)
			}
		}
		if strings.Contains(whose, "retries the deletion") || strings.Contains(whose, "leftover remote branch") {
			t.Errorf("%s: %q gives the leftover-branch instruction", name, whose)
		}
	}
}

// A publication on the development manager's list can belong to a closed
// item, which nothing will merge, so the entry says how the harness clears it
// rather than sending anybody to the forge.
func TestAPublicationSaysHowItClearsIfItsItemIsClosed(t *testing.T) {
	t.Parallel()
	completed := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	stuck := runstate.State{
		RunID: "run-11112222333344445555666677778888", WorkItemID: "yoyodyne-task", Status: runstate.StatusSucceeded, Phase: runstate.PhaseComplete,
		CompletedAt: &completed, ReviewDecision: runstate.ReviewApprove, Branch: "yoyodyne/task/11112222",
		Integration: &runstate.Integration{TargetBranch: "main", ThroughPullRequest: true},
		PullRequest: &runstate.PullRequest{Number: 5, Branch: "yoyodyne/task/11112222", State: "OPEN"},
		MergeDrop:   &runstate.MergeDrop{At: completed, Reason: "the forge removed it from the merge queue"},
	}
	waiting := stuck
	waiting.MergeDrop = nil
	for label, state := range map[string]runstate.State{"merge stuck": stuck, "merge waiting": waiting} {
		entry := awaitingForgeAttention(state)
		if entry.Label() != label {
			t.Errorf("label = %q, want %q", entry.Label(), label)
		}
		if whose := entry.Whose(); !strings.Contains(whose, "if its item is closed, the harness closes this pull request and keeps its branch") || !strings.Contains(whose, "retire-kept-change") {
			t.Errorf("%s: %q does not say how it clears once its item is closed", label, whose)
		}
	}
}
