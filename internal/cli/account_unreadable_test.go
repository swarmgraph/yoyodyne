package cli

// Account choice with a run record nobody can read (yoyodyne-rin3i). One old
// record a newer build wrote used to refuse every choice, because the pool
// decoded every past run for its cursor. These go through the pool the harness
// wires, with one account and with several, budgeted and not.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// spoilRecord writes a run record in a format this build does not read, naming
// the account, start and status what is left of it can still say.
func spoilRecord(t *testing.T, store *runstate.Store, alias string, status runstate.Status, started time.Time) string {
	t.Helper()
	runID, err := runstate.NewRunID()
	if err != nil {
		t.Fatalf("NewRunID() error = %v", err)
	}
	encoded := `{"schema_version": 9999, "run_id": "` + runID + `", "work_item_id": "yoyodyne-newer", "status": "` + string(status) + `", "account_alias": "` + alias + `", "started_at": "` + started.Format(time.RFC3339) + `"}`
	if err := os.MkdirAll(store.Root(), 0o700); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(store.Root(), runID+".json"), []byte(encoded), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	return runID
}

func oneAccount(account config.Account) config.Config {
	return config.Config{
		Accounts: map[string]config.Account{"work": account},
		Agents:   map[string]config.AgentConfig{"developers": pooledDeveloper()},
	}
}

func TestAFinishedRecordNobodyCanReadNeverStopsAccountChoice(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name  string
		cfg   config.Config
		alias string
		want  string
	}{
		{"one account, no budget", oneAccount(config.Account{}), "work", "work"},
		{"one account, budgeted", oneAccount(config.Account{WeeklyBudgetUSD: budgetOf(10)}), "work", "work"},
		{"several accounts, no budget", twoAccounts(config.Account{}, config.Account{}), "one", "two"},
		{"several accounts, budgeted", twoAccounts(config.Account{WeeklyBudgetUSD: budgetOf(10)}, config.Account{WeeklyBudgetUSD: budgetOf(10)}), "one", "two"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			stateRoot := t.TempDir()
			store, err := runstate.NewStore(stateRoot, "yoyodyne")
			if err != nil {
				t.Fatalf("NewStore() error = %v", err)
			}
			spoilRecord(t, store, tc.alias, runstate.StatusSucceeded, poolClock.Add(-time.Hour))
			pool := accountPool{config: tc.cfg, stateRoot: stateRoot, runs: store, now: func() time.Time { return poolClock }}
			chosen, err := pool.ChooseAccount()
			if err != nil {
				t.Fatalf("ChooseAccount() error = %v, want an account chosen past the record nobody can read", err)
			}
			if chosen.Alias != tc.want {
				t.Fatalf("ChooseAccount() chose %q, want %q", chosen.Alias, tc.want)
			}
		})
	}
}

// An account whose known spend already reaches its budget is still refused
// when another record's spend is unknown.
func TestAnIncompleteTotalStillRefusesAnAccountItsKnownSpendExhausted(t *testing.T) {
	t.Parallel()

	stateRoot := t.TempDir()
	store, err := runstate.NewStore(stateRoot, "yoyodyne")
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	spent := recordedRun(t, store, runstate.StatusSucceeded, "yoyodyne-spent", poolClock.Add(-48*time.Hour))
	spent.AccountAlias = "work"
	saveRun(t, store, spent)
	appendRunCost(t, store, spent.RunID, 12)
	spoilRecord(t, store, "work", runstate.StatusSucceeded, poolClock.Add(-time.Hour))
	pool := accountPool{config: oneAccount(config.Account{WeeklyBudgetUSD: budgetOf(10)}), stateRoot: stateRoot, runs: store, now: func() time.Time { return poolClock }}
	if _, err := pool.ChooseAccount(); err == nil || !strings.Contains(err.Error(), "weekly budget") {
		t.Fatalf("ChooseAccount() error = %v, want the spent budget named", err)
	}
}

func TestARecordNobodyCanReadThatMayStillBeGoingHoldsItsAccount(t *testing.T) {
	t.Parallel()

	newPool := func(t *testing.T, cfg config.Config) (accountPool, *runstate.Store) {
		stateRoot := t.TempDir()
		store, err := runstate.NewStore(stateRoot, "yoyodyne")
		if err != nil {
			t.Fatalf("NewStore() error = %v", err)
		}
		return accountPool{config: cfg, stateRoot: stateRoot, runs: store, now: func() time.Time { return poolClock }}, store
	}

	t.Run("one account", func(t *testing.T) {
		t.Parallel()
		pool, store := newPool(t, oneAccount(config.Account{}))
		going := spoilRecord(t, store, "work", runstate.StatusRunning, poolClock.Add(-time.Hour))
		_, err := pool.ChooseAccount()
		if err == nil || !strings.Contains(err.Error(), "work (by "+going+")") {
			t.Fatalf("ChooseAccount() error = %v, want the account refused as held by %s", err, going)
		}
	})
	t.Run("several accounts", func(t *testing.T) {
		t.Parallel()
		pool, store := newPool(t, twoAccounts(config.Account{}, config.Account{}))
		// The rotation would offer two next; two is held, so one serves.
		spoilRecord(t, store, "two", runstate.StatusRunning, poolClock.Add(-time.Hour))
		served := recordedRun(t, store, runstate.StatusSucceeded, "yoyodyne-earlier", poolClock.Add(-2*time.Hour))
		served.AccountAlias = "one"
		saveRun(t, store, served)
		for range 2 {
			chosen, err := pool.ChooseAccount()
			if err != nil {
				t.Fatalf("ChooseAccount() error = %v", err)
			}
			if chosen.Alias != "one" {
				t.Fatalf("ChooseAccount() chose %q, want one, the account no unreadable run holds", chosen.Alias)
			}
		}
	})
	t.Run("account cannot be made out", func(t *testing.T) {
		t.Parallel()
		pool, store := newPool(t, twoAccounts(config.Account{}, config.Account{}))
		going := spoilRecord(t, store, "", runstate.StatusRunning, poolClock.Add(-time.Hour))
		_, err := pool.ChooseAccount()
		if err == nil || !strings.Contains(err.Error(), going) {
			t.Fatalf("ChooseAccount() error = %v, want no account chosen, naming %s", err, going)
		}
	})
}
