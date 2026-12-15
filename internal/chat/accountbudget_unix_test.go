//go:build darwin || dragonfly || freebsd || illumos || linux || netbsd || openbsd

package chat

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/budget"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// launchingBackend starts a process for every turn the way the provider
// adapters do: it asks the request's budget about the account the request
// carries and hands the answer to the process runner with that account. The
// process only touches a file, so whether it started is whether the file is
// there.
type launchingBackend struct {
	marker string
}

func (b launchingBackend) Run(ctx context.Context, request backendapi.RunRequest) (backendapi.RunResult, error) {
	_, err := execution.OSProcessRunner{}.Run(ctx, execution.Command{
		Name: "sh", Args: []string{"-c", fmt.Sprintf(`touch %q`, b.marker)},
		Timeout:    10 * time.Second,
		Replied:    func() bool { return true },
		Permission: request.BudgetPermission(),
		Account:    request.AccountAlias,
	}, nil)
	if err != nil {
		return backendapi.RunResult{}, err
	}
	return backendapi.RunResult{SessionID: "session-1", FinalText: "Noted."}, nil
}

// A conversation turn on an account budgeted at zero starts no provider
// process, and one on an account with money in its budget does (yoyodyne-rnjew).
func TestAConversationTurnOnAnAccountBudgetedAtZeroStartsNoProcess(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name    string
		weekly  float64
		started bool
	}{{name: "budgeted at zero", weekly: 0}, {name: "budgeted above zero", weekly: 50, started: true}} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			marker := filepath.Join(t.TempDir(), "started")
			options := testOptions(t, launchingBackend{marker: marker})
			options.AccountAlias = "spare"
			options.AccountBudget = func(alias string) budget.Account {
				return budget.Account{Alias: alias, Budgeted: true, WeeklyUSD: test.weekly}
			}
			session := openTestSession(t, options)
			_, err := session.Send(context.Background(), "What is the state of the backlog?")
			_, statErr := os.Stat(marker)
			if test.started {
				if statErr != nil {
					t.Fatalf("a turn on a budgeted account started no process: Send() error = %v", err)
				}
				return
			}
			if !errors.Is(statErr, os.ErrNotExist) {
				t.Fatalf("a turn on an account budgeted at zero started a provider process (Send() error = %v)", err)
			}
			if !errors.Is(err, execution.ErrSpendNotPermitted) {
				t.Fatalf("Send() error = %v, want the turn refused by the budget", err)
			}
		})
	}
}
