package orchestrator

import (
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// A candidate whose review would be charged to an account budgeted at zero is
// not reviewed: no reviewer is asked, the candidate's record says why, nothing
// lands, and the queue stops with the reason, which waiting cannot change. A
// later pass stops on the same reason and asks no reviewer either
// (yoyodyne-rnjew).
func TestAQueueReviewOnAnAccountBudgetedAtZeroAsksNoReviewer(t *testing.T) {
	t.Parallel()

	f := newPromotionFixture(t, landLocally)
	zero := 0.0
	f.run.admittedRun.state.AccountAlias = "spare"
	if f.worker.Pipeline.Config.Accounts == nil {
		f.worker.Pipeline.Config.Accounts = map[string]config.Account{}
	}
	f.worker.Pipeline.Config.Accounts["spare"] = config.Account{WeeklyBudgetUSD: &zero}

	first := f.pass(queueKey)
	if first.Outcome != runstate.MergeQueuePassStopped || !strings.Contains(first.Says, "budgeted at $0") || f.reviewer.calls() != 0 {
		t.Fatalf("Pass() = %#v with %d review(s) asked for, want no review on an account budgeted at zero", first, f.reviewer.calls())
	}
	generations := f.generations()
	refused := generations[len(generations)-1].Review
	if refused == nil || !strings.Contains(refused.Problem, `account "spare" is budgeted at $0 a week`) {
		t.Fatalf("the candidate's review record = %#v, want it to say the budget refused the account", refused)
	}
	second := f.pass(queueKey)
	if second.Outcome != runstate.MergeQueuePassStopped || f.reviewer.calls() != 0 {
		t.Fatalf("a later Pass() = %#v with %d review(s) asked for, want the refusal not retried into a review", second, f.reviewer.calls())
	}
}
