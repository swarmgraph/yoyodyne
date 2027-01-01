package cli

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// The round over pieces is made only where a reviewer is configured, without which
// no epic can be checked whole.
func TestTheRoundOverPiecesNeedsAReviewer(t *testing.T) {
	t.Parallel()
	cfg := answeringConfig()
	if epicJoinsFrom(components{config: cfg}) != nil {
		t.Error("a project with no reviewer makes the round over pieces")
	}
	cfg.Agents["reviewer"] = config.AgentConfig{Role: domain.RoleReviewer, Backend: domain.BackendCodex, Model: "gpt-6.1-sol"}
	if epicJoinsFrom(components{config: cfg}) == nil {
		t.Error("a project with a reviewer makes no round over pieces")
	}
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
