package orchestrator

// A fresh start with a run record nobody can read (yoyodyne-rin3i). One old
// finished record a newer build wrote used to refuse the account choice, and
// with it every fresh start, because the choice decoded every past run.

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// readingPool chooses as the harness's pool does (internal/cli's accountPool):
// the cursor, the week's spend and the held accounts read off the run records
// through the index, and the configuration's rotation over them.
type readingPool struct {
	config    config.Config
	stateRoot string
	runs      *runstate.Store
}

func (p readingPool) ChooseAccount() (config.AccountEndpoint, error) {
	reading, err := p.runs.ReadAccounts(runstate.AccountQuery{Since: time.Now().Add(-7 * 24 * time.Hour), Priced: true})
	if err != nil {
		return config.AccountEndpoint{}, err
	}
	return p.config.ChooseAccountHolding(p.stateRoot, reading.LastServed, reading.Spent(), reading.Held)
}

func TestAFreshStartGoesAheadPastAFinishedRecordNobodyCanRead(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name     string
		accounts map[string]config.Account
		spoiled  string
		want     string
	}{
		{"one account", map[string]config.Account{"work": {}}, "work", "work"},
		{"several accounts", map[string]config.Account{"one": {}, "two": {}}, "one", "two"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			repository := pipelineRepository(t)
			tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Work", Status: "open"}}
			provider := orchestratortest.RoleBackend(func(request backend.RunRequest) error {
				return os.WriteFile(filepath.Join(request.WorkingDirectory, "feature.txt"), []byte("implemented\n"), 0o600)
			}, approveVerdict)
			pipeline, store := newAutomaticPipeline(t, repository, tracker, provider, []string{"exit 0"})
			pipeline.Config.Accounts = tc.accounts
			pipeline.Accounts = readingPool{config: pipeline.Config, stateRoot: pipeline.StateRoot, runs: store}

			runID, err := runstate.NewRunID()
			if err != nil {
				t.Fatalf("NewRunID() error = %v", err)
			}
			spoiled := `{"schema_version": 9999, "run_id": "` + runID + `", "work_item_id": "yoyodyne-old", "status": "succeeded", "account_alias": "` + tc.spoiled + `", "started_at": "` + time.Now().Add(-time.Hour).UTC().Format(time.RFC3339) + `"}`
			if err := os.MkdirAll(store.Root(), 0o700); err != nil {
				t.Fatalf("MkdirAll() error = %v", err)
			}
			if err := os.WriteFile(filepath.Join(store.Root(), runID+".json"), []byte(spoiled), 0o600); err != nil {
				t.Fatalf("WriteFile() error = %v", err)
			}

			outcome, err := pipeline.Run(context.Background(), tracker.Item.ID)
			if err != nil {
				t.Fatalf("Run() error = %v, want the start to go ahead past the record nobody can read", err)
			}
			state, err := store.Load(outcome.RunID)
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			if state.AccountAlias != tc.want {
				t.Fatalf("recorded account = %q, want %q", state.AccountAlias, tc.want)
			}
		})
	}
}
