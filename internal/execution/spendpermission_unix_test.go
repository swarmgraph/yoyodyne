//go:build aix || darwin || dragonfly || freebsd || linux || netbsd || openbsd || solaris

package execution

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/budget"
)

// A provider call whose account was chosen as eligible and then replaced by one
// budgeted at zero, and a call whose permission was refused outright, start no
// process: the runner reads the permission at the last moment before starting
// anything, refuses with the reason, and never calls the launch gate's
// registration. The same call with a permission for the account it runs on
// starts.
func TestAProviderCallStartsOnlyOnAPermissionForTheAccountItIsChargedTo(t *testing.T) {
	t.Parallel()
	eligible := budget.Decide(budget.Spent{}, budget.Limits{Account: budget.Account{Alias: "second", Budgeted: true, WeeklyUSD: 100}}).Permission
	stoodDown := budget.Decide(budget.Spent{}, budget.Limits{Account: budget.Account{Alias: "spare", Budgeted: true}}).Permission
	for _, test := range []struct {
		name       string
		permission budget.Permission
		account    string
		refusal    string
	}{
		{name: "replaced after the decision", permission: eligible, account: "spare", refusal: `asked about account "second", and this call would be charged to account "spare"`},
		{name: "budgeted at zero", permission: stoodDown, account: "spare", refusal: `account "spare" is budgeted at $0 a week`},
		{name: "permitted", permission: eligible, account: "second"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			scratch := t.TempDir()
			began := filepath.Join(scratch, "began")
			hold := lockedHold(t, scratch)
			registered := 0
			_, err := OSProcessRunner{}.Run(context.Background(), Command{
				Name: "sh", Args: []string{"-c", fmt.Sprintf(`touch %q`, began)},
				Timeout:    10 * time.Second,
				Permission: test.permission,
				Account:    test.account,
				Gate: &LaunchGate{Hold: hold, Register: func(StartedProcess) error {
					registered++
					return nil
				}},
			}, nil)
			_, statErr := os.Stat(began)
			if test.refusal == "" {
				if err != nil || statErr != nil || registered != 1 {
					t.Fatalf("a permitted call: err = %v, began = %v, registered %d times", err, statErr, registered)
				}
				return
			}
			if !errors.Is(err, ErrSpendNotPermitted) || errors.Is(err, ErrProcessNotStarted) || !strings.Contains(err.Error(), test.refusal) {
				t.Fatalf("err = %v, want a spending refusal saying %q", err, test.refusal)
			}
			if !errors.Is(statErr, os.ErrNotExist) || registered != 0 {
				t.Fatalf("a refused call started a process: began = %v, registered %d times", statErr, registered)
			}
		})
	}
}

// A provider call, a command that watches for its reply, that never asked the
// budget starts nothing; a launch check, which sends no prompt and calls no
// model, starts without asking.
func TestAProviderCallThatNeverAskedTheBudgetStartsNothing(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name        string
		launchCheck bool
	}{{name: "provider call"}, {name: "launch check", launchCheck: true}} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			began := filepath.Join(t.TempDir(), "began")
			_, err := OSProcessRunner{}.Run(context.Background(), Command{
				Name: "sh", Args: []string{"-c", fmt.Sprintf(`touch %q`, began)},
				Timeout:     10 * time.Second,
				Replied:     func() bool { return false },
				Account:     "default",
				LaunchCheck: test.launchCheck,
			}, nil)
			_, statErr := os.Stat(began)
			if test.launchCheck {
				if err != nil || statErr != nil {
					t.Fatalf("a launch check: err = %v, began = %v", err, statErr)
				}
				return
			}
			if !errors.Is(err, ErrSpendNotPermitted) || !strings.Contains(err.Error(), "the budget was not asked") || !errors.Is(statErr, os.ErrNotExist) {
				t.Fatalf("a provider call nobody asked about: err = %v, began = %v", err, statErr)
			}
		})
	}
}
