package cli

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/machinedash"
)

func TestDirectorDashboardTokenIsPrintedForAPersonAndRefusedToARolesProcess(t *testing.T) {
	home := t.TempDir()
	withDirectorReader(t, func(_ context.Context, _ string, _ []string, _ string, _ time.Duration) ([]byte, error) {
		return []byte(`{"home":` + strconvQuote(home) + `,"projects":[]}`), nil
	})
	t.Setenv(execution.AgentRoleVariable, "")
	_, stderr, code := runCLI(t, "director", "dashboard", "token")
	if code != 1 || !strings.Contains(stderr, "yoyo director dashboard` publishes one") {
		t.Fatalf("token with none published = %d, %q", code, stderr)
	}
	if _, err := machinedash.PublishToken(home, "the-token"); err != nil {
		t.Fatalf("PublishToken: %v", err)
	}
	stdout, stderr, code := runCLI(t, "director", "dashboard", "token")
	if code != 0 || stdout != "the-token\n" {
		t.Fatalf("token = %d, %q, %q", code, stdout, stderr)
	}
	t.Setenv(execution.AgentRoleVariable, string(domain.RoleDeveloper))
	for _, args := range [][]string{{"director", "dashboard", "token"}, {"director", "dashboard", "--port", "0"}} {
		stdout, stderr, code = runCLI(t, args...)
		if code != 1 || strings.Contains(stdout, "the-token") || !strings.Contains(stderr, "is refused from a process the harness launched") {
			t.Errorf("%v from a role's process = %d, %q, %q", args, code, stdout, stderr)
		}
	}
}

func TestDirectorDashboardRefusesAnAddressThatIsNotLoopback(t *testing.T) {
	home := t.TempDir()
	withDirectorReader(t, func(_ context.Context, _ string, _ []string, _ string, _ time.Duration) ([]byte, error) {
		return []byte(`{"home":` + strconvQuote(home) + `,"projects":[]}`), nil
	})
	t.Setenv(execution.AgentRoleVariable, "")
	_, stderr, code := runCLI(t, "director", "dashboard", "--bind", "0.0.0.0", "--port", "0")
	if code != 1 || !strings.Contains(stderr, "not a loopback address") {
		t.Fatalf("dashboard on 0.0.0.0 = %d, %q", code, stderr)
	}
	if _, err := machinedash.ReadToken(home); err == nil {
		t.Errorf("a dashboard that did not serve published a token")
	}
}
