package cli

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/backend/codex"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

type codexTurnRunner struct{ session string }

func (r codexTurnRunner) Run(_ context.Context, command execution.Command, observer execution.OutputObserver) (execution.ProcessResult, error) {
	if observer != nil && len(command.Args) > 0 && command.Args[0] == "exec" {
		for _, line := range []string{`{"type":"thread.started","thread_id":"` + r.session + `"}`, `{"type":"turn.completed","usage":{"input_tokens":1,"output_tokens":1}}`} {
			observer(execution.Output{Stream: execution.StreamStdout, Text: line, Timestamp: time.Now()})
		}
	}
	return execution.ProcessResult{Status: execution.ProcessSucceeded}, nil
}

type turnClock struct{ at time.Time }

func (c turnClock) Now() time.Time { return c.at }

// The recorded Codex session record, read by the adapter a project's
// configuration builds, is what the product's record holds and what `yoyo
// status` and the dashboard print beside Claude Code's: 11% of the week,
// resetting November 4 at 14:40 UTC. Once the week is over it is said as stale.
func TestTheRecordedCodexWeeklyLimitIsRecordedAndShown(t *testing.T) {
	const session = "01a1904f-5501-7100-b3b3-3ab360c57e98"
	record, err := os.ReadFile(filepath.Join("..", "backend", "codex", "testdata", "sessions", "codex-cli-0.163.0-alpha.10.2", "first-and-resumed-turns.session.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	account, state := t.TempDir(), t.TempDir()
	directory := filepath.Join(account, "sessions", "2026", "10", "30")
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "rollout-2026-10-30T21-54-41-"+session+".jsonl"), record, 0o600); err != nil {
		t.Fatal(err)
	}
	// The adapter only has to find a program there; the runner answers for it.
	binary := filepath.Join(t.TempDir(), "codex")
	if err := os.WriteFile(binary, []byte("#!/bin/sh\nexit 2\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{
		Product:   config.Product{ID: "yoyodyne"},
		Providers: map[string]backend.ProviderPlugin{"codex": {Binary: binary}},
		Agents:    map[string]config.AgentConfig{"architect": {Role: domain.RoleArchitect, Backend: domain.BackendCodex, Model: "gpt-6-astra"}},
	}
	adapter, built := providerBackendIn(cfg, state, domain.BackendCodex, codexTurnRunner{session: session}, account).(codex.Backend)
	if !built {
		t.Fatal("the configuration built no Codex adapter")
	}
	adapter.Clock = turnClock{time.Date(2026, 10, 31, 4, 54, 40, 0, time.UTC)}
	if _, err := adapter.Run(context.Background(), backend.RunRequest{
		RunID: "run-0123456789abcdef0123456789abcdef", Role: domain.RoleArchitect, WorkingDirectory: t.TempDir(), Prompt: "look", Model: "gpt-6-astra",
	}); err != nil {
		t.Fatal(err)
	}

	store, err := runstate.NewUsageWindowStore(state, cfg.Product.ID)
	if err != nil {
		t.Fatal(err)
	}
	reset := time.Date(2026, 11, 4, 14, 40, 53, 0, time.UTC)
	readings, err := store.List()
	if err != nil || len(readings) != 1 || *readings[0].Utilization != 0.11 || !readings[0].ResetsAt.Equal(reset) || readings[0].Account != config.DefaultAccountAlias {
		t.Fatalf("recorded = %+v, %v; want 11%% resetting %s", readings, err, reset)
	}

	local := reset.Local().Format("2006-01-02 15:04 MST")
	for now, want := range map[time.Time]string{
		readings[0].At.Add(3 * time.Minute):    "  default on Codex: 11% of the week used, resets " + local + "; read 3 minutes ago\n",
		readings[0].At.Add(8 * 24 * time.Hour): "  default on Codex: 11% of the week used, stale: read 8 days ago, before the limit reset at " + local + "\n",
	} {
		standing := readmodel.Standing{UsageWindows: readmodel.ReadUsageWindows(store, usageWindowAccounts(cfg), 0, now)}
		if rendered := standing.RenderUsageWindows(); !strings.Contains(rendered, "  default: no reading yet\n"+want) {
			t.Errorf("status prints\n%s\nwant Claude Code's line and then\n%s", rendered, want)
		}
	}
}

func TestUsageLimitsAreSaidForTheProvidersAnAccountServes(t *testing.T) {
	t.Parallel()
	claude := func(alias string) readmodel.UsageAccount {
		return readmodel.UsageAccount{Provider: domain.BackendClaudeCode, Account: alias}
	}
	onCodex := func(alias string) readmodel.UsageAccount {
		return readmodel.UsageAccount{Provider: domain.BackendCodex, Account: alias}
	}
	codexAgent := map[string]config.AgentConfig{"architect": {Backend: domain.BackendCodex}}
	for name, test := range map[string]struct {
		cfg  config.Config
		want []readmodel.UsageAccount
	}{
		"no agent on Codex": {config.Config{}, []readmodel.UsageAccount{claude("default")}},
		"an agent on Codex": {config.Config{Agents: codexAgent}, []readmodel.UsageAccount{claude("default"), onCodex("default")}},
		"accounts stated": {config.Config{Agents: codexAgent, Accounts: map[string]config.Account{
			"a": {Provider: domain.BackendClaudeCode}, "b": {Provider: domain.BackendCodex},
		}}, []readmodel.UsageAccount{claude("a"), onCodex("b")}},
	} {
		if got := usageWindowAccounts(test.cfg); !reflect.DeepEqual(got, test.want) {
			t.Errorf("%s: %+v, want %+v", name, got, test.want)
		}
	}
}
