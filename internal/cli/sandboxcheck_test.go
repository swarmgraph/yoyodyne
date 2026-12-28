package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend/claudecode/claudecodetest"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// answeringClaude runs Git for real and answers as an installed Claude Code
// whose sessions say they are done and do nothing.
type answeringClaude struct {
	sessions []execution.Command
	// limited has every session refused over an exhausted usage limit.
	limited bool
	// after, where set, is called once each session has answered.
	after func()
}

func (a *answeringClaude) Run(ctx context.Context, command execution.Command, observer execution.OutputObserver) (execution.ProcessResult, error) {
	succeeded := func(out string) (execution.ProcessResult, error) {
		return execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: out}, nil
	}
	switch {
	case command.Name == "git":
		return execution.OSProcessRunner{}.Run(ctx, command, observer)
	case slices.Equal(command.Args, []string{"--version"}):
		return succeeded("2.1.358 (Claude Code)\n")
	case slices.Contains(command.Args, "auth"):
		return succeeded(`{"loggedIn":true}`)
	case claudecodetest.IsReadingGuardCheck(command):
		return claudecodetest.AnswerReadingGuardCheck(command, false), nil
	}
	if why := command.Permission.For(command.Account); why != "" {
		return execution.ProcessResult{}, execution.ErrProcessNotStarted
	}
	a.sessions = append(a.sessions, command)
	line := fmt.Sprintf(`{"type":"result","subtype":"success","session_id":"session-%d","is_error":false,"total_cost_usd":0.001,"result":"done"}`, len(a.sessions))
	if a.limited {
		limit := `{"type":"rate_limit_event","session_id":"session-1","rate_limit_info":{"status":"rejected","resetsAt":1755300000,"rateLimitType":"five_hour"}}`
		observer(execution.Output{Stream: execution.StreamStdout, Text: limit})
		line = `{"type":"result","subtype":"success","session_id":"session-1","is_error":true,"result":"You've hit your limit"}`
	}
	observer(execution.Output{Stream: execution.StreamStdout, Text: line})
	if a.after != nil {
		a.after()
	}
	return succeeded(line + "\n")
}

// sandboxCheckProduct is a product on this machine with a `claude` to find.
func sandboxCheckProduct(t *testing.T) (components, *runstate.OperatorHoldStore) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\nexit 1\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("YOYODYNE_STATE_HOME", t.TempDir())
	parts, err := buildComponents(writeConfig(t, validConfig))
	if err != nil {
		t.Fatal(err)
	}
	return parts, parts.holds
}

// The checks go through the provider's own adapter: the program is asked its
// version, Git is run as Git, each session is on the lightest model at the
// lowest effort, and what each costs is in the cost log under the checks' kind.
func TestTheSandboxChecksRunOnTheConfiguredProviderAndAreMetered(t *testing.T) {
	parts, _ := sandboxCheckProduct(t)
	claude := &answeringClaude{}
	provider, none, err := sandboxProvider(parts, claude)
	if err != nil || none != "" || provider.Provider != domain.BackendClaudeCode {
		t.Fatalf("sandboxProvider() = %+v, %q, %v", provider, none, err)
	}
	if version, missing, err := provider.Version(context.Background()); version != "2.1.358 (Claude Code)" || missing != "" || err != nil {
		t.Fatalf("Version() = %q, %q, %v", version, missing, err)
	}
	if refused := provider.Refused(); refused != "" {
		t.Fatalf("Refused() = %q", refused)
	}
	taken, err := provider.Check(context.Background(), t.TempDir())
	if err != nil || len(taken) < 5 || !taken[0].Passed || taken[len(taken)-1].Passed {
		t.Fatalf("Check() = %+v, %v; want the start to pass and the writes nobody tried to fail", taken, err)
	}
	lightest, _ := parts.config.Execution.ModelOfKind(domain.BackendClaudeCode, config.ModelKindLightest)
	for _, session := range claude.sessions {
		if args := strings.Join(session.Args, " "); !strings.Contains(args, "--model "+lightest) || !strings.Contains(args, "--effort "+sandboxCheckEffort) {
			t.Errorf("a session was started with %q", args)
		}
	}
	read, err := parts.spend.Read()
	if err != nil || len(read.Lines) != len(taken) || len(claude.sessions) != len(taken) {
		t.Fatalf("cost log = %+v, %v; want a line for each of %d sessions and %d checks", read, err, len(claude.sessions), len(taken))
	}
	for _, line := range read.Lines {
		if line.Phase != runstate.SpendPhaseSandboxCheck || line.SandboxCheckID != sandboxCheckRunID(parts.config.Product.ID) || line.AmountUSD != 0.001 {
			t.Errorf("cost line = %+v", line)
		}
	}
}

// An exhausted usage limit is recorded where every process outside a run records
// one, naming what it stopped, and ends the round with no checks.
func TestTheSandboxChecksRecordAnExhaustedUsageLimit(t *testing.T) {
	parts, _ := sandboxCheckProduct(t)
	claude := &answeringClaude{limited: true}
	provider, _, err := sandboxProvider(parts, claude)
	if err != nil {
		t.Fatal(err)
	}
	if taken, err := provider.Check(context.Background(), t.TempDir()); err == nil || taken != nil || len(claude.sessions) != 1 {
		t.Fatalf("Check() = %+v, %v after %d sessions; want it stopped at the first", taken, err, len(claude.sessions))
	}
	recorded, err := parts.usageLimits.List()
	if err != nil || len(recorded) != 1 {
		t.Fatalf("usage limits recorded = %+v, %v; want one", recorded, err)
	}
	if got := recorded[0]; got.Kind != "five_hour" || got.ResetsAt == nil || got.Model != claude.model(t) || !strings.Contains(got.Waiting, "sandbox") {
		t.Fatalf("recorded = %+v", got)
	}
}

// model is the model the first session was started on.
func (a *answeringClaude) model(t *testing.T) string {
	t.Helper()
	at := slices.Index(a.sessions[0].Args, "--model")
	if at < 0 {
		t.Fatal("the session names no model")
	}
	return a.sessions[0].Args[at+1]
}

// The operator's pause is read before every call: one that comes on after the
// first check stops the second, and one that cannot be read refuses.
func TestTheSandboxChecksStopAtTheOperatorsPause(t *testing.T) {
	parts, holds := sandboxCheckProduct(t)
	claude := &answeringClaude{after: func() {
		if _, err := holds.Hold(time.Now()); err != nil {
			t.Error(err)
		}
	}}
	provider, _, err := sandboxProvider(parts, claude)
	if err != nil {
		t.Fatal(err)
	}
	if taken, err := provider.Check(context.Background(), t.TempDir()); err == nil || taken != nil || len(claude.sessions) != 1 {
		t.Fatalf("Check() = %+v, %v after %d sessions; want it stopped after the first with no checks", taken, err, len(claude.sessions))
	}
	if refused := provider.Refused(); !strings.Contains(refused, "the operator paused all harness activity") {
		t.Fatalf("Refused() = %q", refused)
	}
	if _, _, err := holds.Release(); err != nil {
		t.Fatal(err)
	}
	if refused := provider.Refused(); refused != "" {
		t.Fatalf("Refused() once lifted = %q", refused)
	}
}

// A project none of whose agents runs on Claude Code has nothing to check yet.
func TestAProjectWithNoClaudeCodeAgentHasNoSandboxToCheck(t *testing.T) {
	parts, _ := sandboxCheckProduct(t)
	parts.config.Agents = map[string]config.AgentConfig{"developer": {Role: domain.RoleDeveloper, Backend: domain.BackendCodex}}
	if _, none, err := sandboxProvider(parts, &answeringClaude{}); err != nil || !strings.Contains(none, "no agent of this project runs on Claude Code") {
		t.Fatalf("sandboxProvider() = %q, %v", none, err)
	}
}
