package cli

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/budget"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicjoin"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The judgment is a read-only session of the reviewer's that resumes none, and its
// cost is recorded under its own identifier.
func TestTheJudgmentOfAReviewCommentIsAFreshReadOnlyReviewerSession(t *testing.T) {
	t.Parallel()
	cfg := answeringConfig()
	if epicJoinsFrom(components{config: cfg, branchReviews: &runstate.BranchReviewStore{}}) != nil {
		t.Fatal("a project with no reviewer makes the round over pieces")
	}
	if epicCommentsFrom(components{config: cfg, branchReviews: &runstate.BranchReviewStore{}}) != nil {
		t.Fatal("a project with no reviewer judges review comments")
	}
	binary := filepath.Join(t.TempDir(), "codex")
	if err := os.WriteFile(binary, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg.Providers = map[string]backend.ProviderPlugin{string(domain.BackendCodex): {Binary: binary}}
	cfg.Accounts = isolatedReviewingAccounts()
	cfg.Agents["reviewer"] = config.AgentConfig{Role: domain.RoleReviewer, Backend: domain.BackendCodex, Model: "gpt-6.1-sol", Account: "reviewing"}
	if epicCommentsFrom(components{config: cfg, branchReviews: &runstate.BranchReviewStore{}}) == nil {
		t.Fatal("a project with a reviewer does not judge review comments")
	}
	cli := &answeringCLIRunner{}
	root := t.TempDir()
	spends, err := runstate.NewSpendStore(root, cfg.Product.ID)
	if err != nil {
		t.Fatal(err)
	}
	joins := epicJoins{components{config: cfg, repository: t.TempDir(), stateRoot: root, spend: spends}, cli}
	id, err := runstate.NewBranchReviewID()
	if err != nil {
		t.Fatal(err)
	}
	request := epicjoin.Request{ID: id, System: "judge it", Prompt: "the comment", Sink: func(execution.Event) error { return nil }}
	if _, err := joins.judge(context.Background(), request); err == nil || len(cli.commands) != 0 {
		t.Fatalf("a call nothing permitted was made: %v", err)
	}
	request.Permission = budget.Decide(budget.Spent{}, budget.Limits{}).Permission
	result, err := joins.judge(context.Background(), request)
	if err != nil || result.SessionID != "answer-session" || result.FinalText != "The answer." {
		t.Fatalf("result = %+v, %v", result, err)
	}
	args := cli.commands[0].Args
	if slices.Contains(args, "resume") || !strings.Contains(strings.Join(args, "\n"), `default_permissions="yoyodyne-read-only-`) {
		t.Errorf("the session may write, or continues another: %v", args)
	}
	if lines, err := spends.List(); err != nil || len(lines) != 1 || lines[0].Role != domain.RoleReviewer || lines[0].BranchReviewID != id || lines[0].AccountAlias != "reviewing" {
		t.Errorf("the cost lines are %+v, %v", lines, err)
	}
	assertCodexHomeUnder(t, cli.commands[0], root)
}

// isolatedReviewingAccounts are the accounts the epic judgment tests run their
// Codex reviewer under. Declaring a second account makes the project's accounts
// a pool, so the reviewer's account has a provider home of its own under the
// test's state root rather than the machine's own Codex home: a project's single
// account authenticates where the machine does, which is ~/.codex, which a
// developer run's sandbox refuses and a machine without Codex does not have.
func isolatedReviewingAccounts() map[string]config.Account {
	return map[string]config.Account{"default": {Provider: domain.BackendClaudeCode}, "reviewing": {Provider: domain.BackendCodex}}
}

// assertCodexHomeUnder fails unless command runs Codex with its provider home
// inside root, so the session read nothing from the home of whoever runs the
// tests.
func assertCodexHomeUnder(t *testing.T, command execution.Command, root string) {
	t.Helper()
	for _, entry := range command.Env {
		if home, found := strings.CutPrefix(entry, "CODEX_HOME="); found {
			// The adapter makes the home under the resolved state directory,
			// so the root is compared resolved as well as written.
			resolved, _ := filepath.EvalSymlinks(root)
			if !strings.HasPrefix(home, root+string(filepath.Separator)) && (resolved == "" || !strings.HasPrefix(home, resolved+string(filepath.Separator))) {
				t.Errorf("the session's Codex home %q is outside the test's folder %q", home, root)
			}
			return
		}
	}
	t.Errorf("the session names no Codex home, so it reads the machine's own: %v", command.Env)
}
