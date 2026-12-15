//go:build darwin || dragonfly || freebsd || illumos || linux || netbsd || openbsd

package orchestrator

// The December 15 reproduction of work started on an account budgeted at zero
// (yoyodyne-rnjew), as it joins the order-of-events suite (internal/runstate's
// orderofevents_test.go, migration item 14 of
// docs/designs/one-owner-for-each-guarantee.md). The pipeline's routed fixtures
// are this package's own, so it follows that suite's pattern here: two stores
// opened over one state folder stand for two processes, every provider launch
// is counted as the outside act, and the same acts are played again from fresh
// stores over that folder, as processes started after a restart would.

import (
	"context"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// An eligible account is chosen, then the run's developer slot pins its
// primary to an account budgeted at zero. The first process's launch is
// refused with the budget's reason and starts nothing; the second process
// reads the stop and the pinned account from the shared record; and after a
// restart, a fresh process asked to run the item again launches nothing on
// that account either.
func TestOrderAZeroBudgetAccountPinnedAfterChoosingIsNeverLaunched(t *testing.T) {
	t.Parallel()
	repository, worktreeRoot, _ := restartableFixture(t)
	root := t.TempDir()
	open := func() *runstate.Store {
		t.Helper()
		store, err := runstate.NewStore(root, "yoyodyne")
		if err != nil {
			t.Fatalf("NewStore() error = %v", err)
		}
		return store
	}
	first, second := open(), open()
	tracker := routedTracker()
	// The outside world: every launch on either provider is counted, across
	// both processes and the restart.
	claude := newRoutedProvider(domain.BackendClaudeCode, "claude-session", refuseNothing, writeRoutedFeature)
	codex := newRoutedProvider(domain.BackendCodex, "codex-session", refuseNothing, writeRoutedFeature)
	launches := func() int {
		return len(claude.developerRequests()) + claude.launches + len(codex.developerRequests()) + codex.launches
	}
	slots := routedSlots([2]*domain.EndpointSpec{codexSol, claudeOpus})

	// The first process: the pool chooses the Claude Code account, the slot pins
	// the Codex account budgeted at zero, and the launch is refused.
	pipeline := routedPipeline(t, repository, worktreeRoot, first, tracker, claude, codex, slots)
	standDown(&pipeline)
	outcome, err := pipeline.Run(withDeveloperSlot(context.Background(), 1), tracker.Item.ID)
	assertZeroBudgetRefusal(t, err, routedCodexAlias)
	if launches() != 0 {
		t.Fatalf("launches after the refused start = %d, want none", launches())
	}

	// The second process reads what the first recorded.
	stopped, err := second.Load(outcome.RunID)
	if err != nil {
		t.Fatalf("Load() from the second process error = %v", err)
	}
	if stopped.StopClass != runstate.StopDeveloperAccount || stopped.AccountAlias != routedCodexAlias {
		t.Fatalf("the second process reads stop %q on account %q, want the developer's account stop on the pinned account", stopped.StopClass, stopped.AccountAlias)
	}

	// A restart: a fresh process over the same folder runs the item again,
	// given back as a decided rerun would give it, and the account is still
	// refused before anything starts.
	tracker.Item.Status = "open"
	restarted := routedPipeline(t, repository, worktreeRoot, open(), tracker, claude, codex, slots)
	standDown(&restarted)
	// A fresh process numbers its run afresh, as a real one does.
	restarted.NewRunID = runstate.NewRunID
	_, err = restarted.Run(withDeveloperSlot(context.Background(), 1), tracker.Item.ID)
	assertZeroBudgetRefusal(t, err, routedCodexAlias)
	if launches() != 0 {
		t.Fatalf("launches after the restart = %d, want none", launches())
	}
}
