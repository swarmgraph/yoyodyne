//go:build darwin || dragonfly || freebsd || illumos || linux || netbsd || openbsd

package orchestrator

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// These are the December 15 reproduction of work charged to an account the
// operator stood down (yoyodyne-rnjew). The pool chooses an eligible account,
// and then something after it — a slot's pinned pair, a switch to the
// alternate, a reviewer's route — puts the call on an account budgeted at
// zero. The budget is asked immediately before each launch with the account
// the call would be charged to, so no call is made on it.

// standDown budgets the Codex account at zero in a routed pipeline.
func standDown(pipeline *Pipeline) {
	zero := 0.0
	pipeline.Config.Accounts[routedCodexAlias] = config.Account{Provider: domain.BackendCodex, WeeklyBudgetUSD: &zero}
}

// A slot whose pinned primary is on an account budgeted at zero starts no
// developer on it: the pool's eligible account is replaced by the slot's, and
// the launch is refused with the budget's reason.
func TestASlotPinnedToAnAccountBudgetedAtZeroStartsNoDeveloperOnIt(t *testing.T) {
	t.Parallel()
	repository, worktreeRoot, store := restartableFixture(t)
	tracker := routedTracker()
	claude := newRoutedProvider(domain.BackendClaudeCode, "claude-session", refuseNothing, writeRoutedFeature)
	codex := newRoutedProvider(domain.BackendCodex, "codex-session", refuseNothing, writeRoutedFeature)
	pipeline := routedPipeline(t, repository, worktreeRoot, store, tracker, claude, codex, routedSlots([2]*domain.EndpointSpec{codexSol, claudeOpus}))
	standDown(&pipeline)

	outcome, err := pipeline.Run(withDeveloperSlot(context.Background(), 1), tracker.Item.ID)
	assertZeroBudgetRefusal(t, err, routedCodexAlias)
	if requests := codex.developerRequests(); len(requests) != 0 || codex.launches != 0 {
		t.Fatalf("the developer was invoked %d time(s), launched %d, on an account budgeted at zero", len(requests), codex.launches)
	}
	if len(claude.developerRequests()) != 0 || tracker.Closed {
		t.Fatalf("the run went on elsewhere: claude invocations %d, item closed %v", len(claude.developerRequests()), tracker.Closed)
	}
	assertSavedStopClass(t, store, outcome.RunID, runstate.StopDeveloperAccount)
}

// A switch to the alternate after a usage limit on the primary is asked again:
// an alternate on an account budgeted at zero is never invoked.
func TestASwitchOntoAnAccountBudgetedAtZeroStartsNoDeveloperOnIt(t *testing.T) {
	t.Parallel()
	repository, worktreeRoot, store := restartableFixture(t)
	tracker := routedTracker()
	limit := backend.UsageLimit{Kind: "five_hour", ResetsAt: baseTime.Add(3 * time.Hour)}
	claude := newRoutedProvider(domain.BackendClaudeCode, "claude-session", limitedModels(limit, "opus"), writeRoutedFeature)
	codex := newRoutedProvider(domain.BackendCodex, "codex-session", refuseNothing, writeRoutedFeature)
	pipeline := routedPipeline(t, repository, worktreeRoot, store, tracker, claude, codex, routedSlots([2]*domain.EndpointSpec{claudeOpus, codexSol}))
	standDown(&pipeline)

	outcome, err := pipeline.Run(withDeveloperSlot(context.Background(), 1), tracker.Item.ID)
	assertZeroBudgetRefusal(t, err, routedCodexAlias)
	if len(claude.developerRequests()) != 1 {
		t.Fatalf("the primary was invoked %d time(s), want its one refused attempt", len(claude.developerRequests()))
	}
	if requests := codex.developerRequests(); len(requests) != 0 || codex.launches != 0 {
		t.Fatalf("the alternate was invoked %d time(s), launched %d, on an account budgeted at zero", len(requests), codex.launches)
	}
	assertSavedStopClass(t, store, outcome.RunID, runstate.StopDeveloperAccount)
}

// A reviewer whose route moves the review onto an account budgeted at zero
// makes no review there, and the change is not landed on a review nobody made.
func TestAReviewerRouteOntoAnAccountBudgetedAtZeroMakesNoReviewOnIt(t *testing.T) {
	t.Parallel()
	f := newReviewFixture(t)
	limit := backend.UsageLimit{Kind: "weekly", ResetsAt: baseTime.Add(30 * time.Hour)}
	refuse := limitedReviewModels(limit, "opus")
	claude, codex := newReviewProvider(t, domain.BackendClaudeCode, refuse), newReviewProvider(t, domain.BackendCodex, refuse)
	pipeline := f.pipeline(t, reviewerPairSpec{claudeReviewerPrimary, toCodex}, claude, codex)
	standDown(&pipeline)

	outcome, err := pipeline.Run(context.Background(), f.tracker.Item.ID)
	if requests := codex.requests(); len(requests) != 0 || codex.launches != 0 {
		t.Fatalf("the reviewer was invoked %d time(s), launched %d, on an account budgeted at zero", len(requests), codex.launches)
	}
	if outcome.Integration != nil || f.tracker.Closed {
		t.Fatalf("outcome = %#v (err %v): the change landed with no review made", outcome, err)
	}
	if err == nil || !strings.Contains(err.Error(), "budgeted at $0") {
		t.Fatalf("Run() error = %v, want the review refused with the budget's reason", err)
	}
}

func assertZeroBudgetRefusal(t *testing.T, err error, alias string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), `account "`+alias+`" is budgeted at $0 a week`) {
		t.Fatalf("Run() error = %v, want the launch refused with the budget's reason", err)
	}
}
