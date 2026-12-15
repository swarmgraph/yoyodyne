package runstate_test

import (
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The December 15 reproduction of a run's whole cost put on the last account
// it recorded (yoyodyne-rnjew), in the order-of-events suite. One process
// writes a run whose developer was refused on its first account and switched
// to a second, and whose review terminal predates terminals naming their
// account; the other process reads what each account was charged. Each
// account carries only its own invocations, and two fresh processes after a
// restart read the same.
func TestOrderARunAcrossTwoAccountsChargesEachAccountItsOwnCost(t *testing.T) {
	t.Parallel()
	w := newOrderWorld(t)
	state := orderRun(t, "yoyodyne-accounts", runstate.StatusSucceeded)
	// The record names the account the run was on last, after its switch.
	state.AccountAlias = "second"
	if err := w.first.Create(state); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	for sequence, payload := range []map[string]any{
		{"role": string(domain.RoleDeveloper), "session_id": "first-session", "account": "first", "total_cost_usd": 2.0},
		{"role": string(domain.RoleDeveloper), "session_id": "second-session", "account": "second", "total_cost_usd": 3.0},
		// Written before terminals named their account: the run's own.
		{"role": string(domain.RoleReviewer), "session_id": "review-session", "total_cost_usd": 1.0},
	} {
		event, err := execution.NewEvent(state.RunID, uint64(sequence+1), orderAt, execution.EventRunCompleted, "claude-code", payload)
		if err != nil {
			t.Fatalf("NewEvent() error = %v", err)
		}
		if err := w.first.AppendEvent(event); err != nil {
			t.Fatalf("AppendEvent() error = %v", err)
		}
	}
	want := map[string]float64{"first": 2.0, "second": 4.0}
	read := func(when string, store *runstate.Store) {
		t.Helper()
		spends, err := store.SpendByAccountSince(orderAt.Add(-time.Hour))
		if err != nil {
			t.Fatalf("%s: SpendByAccountSince() error = %v", when, err)
		}
		if len(spends) != len(want) {
			t.Fatalf("%s: SpendByAccountSince() = %+v, want an entry for each account the run was charged to", when, spends)
		}
		for _, spend := range spends {
			if spend.CostUSD != want[spend.Alias] || spend.Runs != 1 || !spend.Known() {
				t.Errorf("%s: account %q was charged $%.2f over %d run(s), want $%.2f over the one run", when, spend.Alias, spend.CostUSD, spend.Runs, want[spend.Alias])
			}
		}
		spent, err := store.SpentByAccountSince(orderAt.Add(-time.Hour))
		if err != nil {
			t.Fatalf("%s: SpentByAccountSince() error = %v", when, err)
		}
		if spent["first"] != 2.0 || spent["second"] != 4.0 {
			t.Errorf("%s: SpentByAccountSince() = %v, want what each account was charged", when, spent)
		}
	}
	read("the other process", w.second)
	w.restart()
	read("after a restart", w.first)
	read("after a restart, the other process", w.second)
}
