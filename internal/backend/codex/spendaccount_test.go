package codex

import (
	"context"
	"strings"
	"testing"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/budget"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// As for Claude Code: the permission and the account reach the process the
// adapter starts, and the terminal names the account the invocation was
// charged to.
func TestAnInvocationCarriesItsSpendingPermissionAndNamesItsAccount(t *testing.T) {
	t.Parallel()
	// The request is made out for one account and a fallback moved it to
	// another before launch: the budget is asked about the account the
	// request carries when the process starts.
	var asked []string
	ask := func(account string) budget.Permission {
		asked = append(asked, account)
		return budget.AskFor(nil, nil)(account)
	}
	runner := &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, Stdout: lines(
		`{"id":"0","msg":{"type":"session_configured","session_id":"session-1","model":"gpt-6.1-sol"}}`,
		`{"id":"1","msg":{"type":"task_complete","last_agent_message":"done"}}`,
	)}}}
	var events []execution.Event
	if _, err := (Backend{Runner: runner, Clock: fixedClock{}}).Run(context.Background(), backendapi.RunRequest{Model: "gpt-6.1-sol",
		RunID: testRunID, Role: domain.RoleDeveloper, ScratchDirectory: testScratch, WorkingDirectory: "/worktree", Prompt: "do the work",
		AccountAlias: "second", AskBudget: ask,
		EventSink: func(event execution.Event) error { events = append(events, event); return nil },
	}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	command := runner.commands[len(runner.commands)-1]
	if len(asked) != 1 || asked[0] != "second" {
		t.Fatalf("the budget was asked about %q, want once about the account the call is made on", asked)
	}
	if command.Account != "second" || command.Permission.For("second") != "" {
		t.Fatalf("the process was started with account %q and a permission that says %q", command.Account, command.Permission.For("second"))
	}
	terminal := events[len(events)-1]
	if !strings.Contains(string(terminal.Payload), `"account":"second"`) {
		t.Fatalf("terminal %s does not name the account it was charged to: %s", terminal.Type, terminal.Payload)
	}
}
