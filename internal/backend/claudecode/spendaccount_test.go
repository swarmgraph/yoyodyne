package claudecode

import (
	"context"
	"strings"
	"testing"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/budget"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// The adapter hands the budget's permission, and the account the invocation is
// charged to, to the process it starts, so the runner can refuse a call whose
// account changed after the decision; and its terminal names that account, so
// the run's cost is put against the account that paid for each invocation.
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
	runner := &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, Stdout: `{"type":"result","subtype":"success","session_id":"session-1","is_error":false,"result":"done","total_cost_usd":0.5,"terminal_reason":"end_turn"}` + "\n"}}}
	var events []execution.Event
	if _, err := (Backend{Runner: runner, Clock: fixedClock{}}).Run(context.Background(), backendapi.RunRequest{
		RunID: testRunID, Role: domain.RoleDeveloper, ScratchDirectory: testScratch, WorkingDirectory: "/worktree", Prompt: "finish the work",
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
	if terminal.Type != execution.EventRunCompleted || !strings.Contains(string(terminal.Payload), `"account":"second"`) {
		t.Fatalf("terminal %s does not name the account it was charged to: %s", terminal.Type, terminal.Payload)
	}
}
