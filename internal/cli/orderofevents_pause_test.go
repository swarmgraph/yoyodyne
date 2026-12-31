package cli

// Every kind of caller outside a run asking to start a paid call while the
// operator's pause stands or cannot be read, as it joins the order-of-events
// suite (internal/runstate's orderofevents_test.go). The pause is placed through
// one store and read through another, the processes a provider's command was
// started as are the outside act counted, and the same calls are made again from
// stores opened afresh, as after a restart. A run's own wait is in
// internal/orchestrator, and a round's and a daily pass's in internal/doccheck,
// each in its orderofevents_pause_test.go.

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/budget"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/doccheck"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epiccheck"
	"github.com/mason-bryant/yoyodyne/internal/epicjoin"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/intake"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func TestOrderNoCallerStartsAPaidCallWhilePausedAndEachDoesOnceLifted(t *testing.T) {
	t.Parallel()
	answer := `{"findings":[{"asks":"it","answer":"met","says":"the test"}]}`
	callers := map[string]func(context.Context, components) error{
		"document check": func(ctx context.Context, parts components) error {
			asker := documentAsker{parts: parts, agent: "reviewer", model: "gpt-6.1-sol", backend: domain.BackendCodex,
				account: config.AccountEndpoint{Alias: "reviewing", Directory: config.AccountConfigDirectory(parts.stateRoot, "reviewing")}}
			_, err := asker.Ask(ctx, budget.Decide(budget.Spent{}, budget.Limits{}).Permission, doccheck.Request{ID: "document-check-1", System: "check it", Prompt: "the document"})
			return err
		},
		"check of a whole epic": func(ctx context.Context, parts components) error {
			_, err := epicChecks{parts, parts.runner, nil}.judge(ctx, epiccheck.Request{ID: "review-0123456789abcdef0123456789abcdef", System: "check it", Prompt: "the epic"}, func(runstate.Spend) {})
			return err
		},
		"judgment of an epic's join": func(ctx context.Context, parts components) error {
			_, err := epicJoins{parts: parts, runner: parts.runner}.judge(ctx, epicjoin.Request{ID: "review-fedcba9876543210fedcba9876543210", System: "judge it", Prompt: "the item",
				Permission: budget.Decide(budget.Spent{}, budget.Limits{}).Permission}, func(runstate.Spend) {})
			return err
		},
		"message reader": func(ctx context.Context, parts components) error {
			_, err := messageReaderLaunch(parts)(ctx, intake.ReaderCall{Reading: "intake-1-1", Query: "bugs", System: "read it", Prompt: "the message",
				Reader: config.IntakeReader{Provider: domain.BackendClaudeCode, Model: "haiku"}})
			return err
		},
	}
	for name, call := range callers {
		for _, unreadable := range []bool{false, true} {
			said := "paused"
			if unreadable {
				said = "unreadable"
			}
			t.Run(name+", "+said, func(t *testing.T) {
				t.Parallel()
				root, repository := t.TempDir(), t.TempDir()
				started := filepath.Join(t.TempDir(), "started")
				binary := filepath.Join(t.TempDir(), "provider")
				// The one command stands in for both providers; only a session is
				// counted, never a question such as which version it is.
				script := "#!/bin/sh\ncase \" $* \" in\n*' --print '*|*' -p '*) echo started >> '" + started + "'; cat > /dev/null\n" +
					"echo '{\"type\":\"result\",\"subtype\":\"success\",\"is_error\":false,\"session_id\":\"session\",\"result\":\"read\"}'; exit 0 ;;\n" +
					"*' exec '*) echo started >> '" + started + "' ;;\n*) exit 0 ;;\nesac\ncat > /dev/null\n" +
					"echo '{\"type\":\"thread.started\",\"thread_id\":\"session\"}'\n" +
					"echo '{\"type\":\"item.completed\",\"item\":{\"type\":\"agent_message\",\"text\":" + strconvQuote(answer) + "}}'\n" +
					"echo '{\"type\":\"turn.completed\",\"usage\":{\"input_tokens\":1,\"output_tokens\":1}}'\n"
				if err := os.WriteFile(binary, []byte(script), 0o755); err != nil {
					t.Fatal(err)
				}
				cfg := answeringConfig()
				cfg.Providers = map[string]backend.ProviderPlugin{string(domain.BackendCodex): {Binary: binary}, string(domain.BackendClaudeCode): {Binary: binary}}
				cfg.Accounts = isolatedReviewingAccounts()
				cfg.Agents["reviewer"] = config.AgentConfig{Role: domain.RoleReviewer, Backend: domain.BackendCodex, Model: "gpt-6.1-sol", Account: "reviewing"}
				pause := func() *runstate.OperatorHoldStore {
					store, err := runstate.NewOperatorHoldStore(root)
					if err != nil {
						t.Fatal(err)
					}
					return store
				}
				spends, err := runstate.NewSpendStore(root, cfg.Product.ID)
				if err != nil {
					t.Fatal(err)
				}
				reviews, err := runstate.NewBranchReviewStore(root, cfg.Product.ID)
				if err != nil {
					t.Fatal(err)
				}
				// process is a harness process started afresh over the state folder.
				process := func() components {
					return components{config: cfg, repository: repository, stateRoot: root, runner: execution.OSProcessRunner{}, spend: spends, branchReviews: reviews, holds: pause()}
				}
				count := func() int {
					content, err := os.ReadFile(started)
					if err != nil && !os.IsNotExist(err) {
						t.Fatal(err)
					}
					return strings.Count(string(content), "started")
				}

				held := filepath.Join(root, "operator-hold.json")
				why := "the operator paused all harness activity"
				if unreadable {
					why = "could not be read"
					if err := os.WriteFile(held, []byte("{torn"), 0o600); err != nil {
						t.Fatal(err)
					}
				} else if _, err := pause().Hold(time.Now()); err != nil {
					t.Fatal(err)
				}
				for range 2 {
					err := call(context.Background(), process())
					if paused := budget.PausedBy(err); paused == nil || !strings.Contains(paused.Error(), why) {
						t.Fatalf("the call returned %v, want it refused because %s", err, why)
					}
					if count() != 0 {
						t.Fatalf("%d provider process(es) started", count())
					}
				}
				if lines, err := spends.List(); err != nil || len(lines) != 0 {
					t.Fatalf("the cost log holds %+v, %v; want nothing for a call that never started", lines, err)
				}
				if name == "check of a whole epic" {
					if _, looked, err := (epicChecks{process(), nil, nil}).lookUp("review-0123456789abcdef0123456789abcdef"); err != nil || looked != epicprogress.NotSent {
						t.Fatalf("the check looks up as %v, %v; want it still to be sent", looked, err)
					}
				}
				if err := os.Remove(held); err != nil {
					t.Fatal(err)
				}
				if err := call(context.Background(), process()); err != nil {
					t.Fatalf("once the pause lifted the call returned %v", err)
				}
				if count() != 1 {
					t.Fatalf("%d provider process(es) started once the pause lifted, want one", count())
				}
			})
		}
	}
}
