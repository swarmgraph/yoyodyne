package runstate_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The December 15 reproduction of one unreadable old run record stopping
// every fresh start (yoyodyne-rin3i), in the order-of-events suite. Account
// choice used to decode every run the product had kept, so one record a
// newer build wrote refused the choice. One process records a priced run and
// a run whose record no build here can read; the other process reads what
// account choice reads. Two fresh processes after a restart read the same.

// unreadableRecord writes a run record in a format this build does not read,
// carrying the account, start and status what is left of it can still say.
func unreadableRecord(t *testing.T, store *runstate.Store, alias string, status runstate.Status, started time.Time) string {
	t.Helper()
	runID, err := runstate.NewRunID()
	if err != nil {
		t.Fatalf("NewRunID() error = %v", err)
	}
	encoded := `{"schema_version": 9999, "run_id": "` + runID + `", "work_item_id": "yoyodyne-newer", "status": "` + string(status) + `", "account_alias": "` + alias + `", "started_at": "` + started.Format(time.RFC3339) + `"}`
	if err := os.WriteFile(filepath.Join(store.Root(), runID+".json"), []byte(encoded), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	return runID
}

// pricedRun records a finished run on one account that cost what it says.
func pricedRun(t *testing.T, store *runstate.Store, alias string, started time.Time, cost float64) runstate.State {
	t.Helper()
	state := orderRun(t, "yoyodyne-priced-"+alias, runstate.StatusSucceeded)
	state.AccountAlias, state.StartedAt, state.UpdatedAt = alias, started, started
	completed := started
	state.CompletedAt = &completed
	if err := store.Create(state); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	event, err := execution.NewEvent(state.RunID, 1, started, execution.EventRunCompleted, "claude-code", map[string]any{"role": string(domain.RoleDeveloper), "session_id": "session", "account": alias, "total_cost_usd": cost})
	if err != nil {
		t.Fatalf("NewEvent() error = %v", err)
	}
	if err := store.AppendEvent(event); err != nil {
		t.Fatalf("AppendEvent() error = %v", err)
	}
	return state
}

func spendOf(reading runstate.AccountReading, alias string) runstate.AccountSpend {
	for _, spend := range reading.Spends {
		if spend.Alias == alias {
			return spend
		}
	}
	return runstate.AccountSpend{Alias: alias}
}

func TestOrderAFinishedRecordNobodyCanReadLeavesTheAccountsReadableAndNamesTheMissingRun(t *testing.T) {
	t.Parallel()
	w := newOrderWorld(t)
	pricedRun(t, w.first, "one", orderAt.Add(-2*time.Hour), 3)
	unreadable := unreadableRecord(t, w.first, "two", runstate.StatusSucceeded, orderAt.Add(-time.Hour))
	// A finished record from before the window costs nothing in it.
	old := unreadableRecord(t, w.first, "two", runstate.StatusFailed, orderAt.Add(-30*24*time.Hour))

	read := func(when string, store *runstate.Store) {
		t.Helper()
		reading, err := store.ReadAccounts(runstate.AccountQuery{Since: orderAt.Add(-7 * 24 * time.Hour), Priced: true})
		if err != nil {
			t.Fatalf("%s: ReadAccounts() error = %v, want the accounts read past the record nobody can read", when, err)
		}
		if reading.LastServed != "two" {
			t.Errorf("%s: LastServed = %q, want the account of the latest run, which its unreadable record still names", when, reading.LastServed)
		}
		if one := spendOf(reading, "one"); one.CostUSD != 3 || !one.Known() {
			t.Errorf("%s: account one = %+v, want its $3 known", when, one)
		}
		two := spendOf(reading, "two")
		if two.Known() || !slices.Equal(two.Unreadable, []string{unreadable}) {
			t.Errorf("%s: account two = %+v, want its total marked incomplete naming %s alone", when, two, unreadable)
		}
		if slices.Contains(two.Unreadable, old) {
			t.Errorf("%s: a record that started before the window was counted as missing from it", when)
		}
		if !reading.Incomplete() || len(reading.Held) != 0 || len(reading.HeldUnnamed) != 0 {
			t.Errorf("%s: reading = %+v, want an incomplete total and no account held by a run that ended", when, reading)
		}
		if alias, err := store.LastAccountAlias(); err != nil || alias != "two" {
			t.Errorf("%s: LastAccountAlias() = %q, %v; want two from the index alone", when, alias, err)
		}
	}
	read("the other process", w.second)
	w.restart()
	read("after a restart", w.first)
	read("after a restart, the other process", w.second)
}

func TestOrderARecordNobodyCanReadThatMayStillBeGoingKeepsItsAccountHeld(t *testing.T) {
	t.Parallel()
	w := newOrderWorld(t)
	pricedRun(t, w.first, "one", orderAt.Add(-2*time.Hour), 1)
	going := unreadableRecord(t, w.first, "two", runstate.StatusRunning, orderAt.Add(-time.Hour))
	unnamed := unreadableRecord(t, w.first, "", runstate.StatusRunning, orderAt.Add(-time.Hour))

	read := func(when string, store *runstate.Store) {
		t.Helper()
		for _, priced := range []bool{false, true} {
			reading, err := store.ReadAccounts(runstate.AccountQuery{Since: orderAt.Add(-7 * 24 * time.Hour), Priced: priced})
			if err != nil {
				t.Fatalf("%s (priced %t): ReadAccounts() error = %v", when, priced, err)
			}
			if !slices.Equal(reading.Held["two"], []string{going}) || len(reading.Held) != 1 {
				t.Errorf("%s (priced %t): Held = %v, want account two held by %s", when, priced, reading.Held, going)
			}
			if !slices.Equal(reading.HeldUnnamed, []string{unnamed}) {
				t.Errorf("%s (priced %t): HeldUnnamed = %v, want %s, whose account cannot be made out", when, priced, reading.HeldUnnamed, unnamed)
			}
		}
	}
	read("the other process", w.second)
	w.restart()
	read("after a restart", w.first)
	read("after a restart, the other process", w.second)
}
