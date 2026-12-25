package claudecode

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/mcpcredential"
)

// deniesReading reports whether settings refuse reading path to both the
// shell's sandbox and the file tools.
func deniesReading(settings servicesSettings, path string) bool {
	for _, denied := range settings.Sandbox.Filesystem.DenyRead {
		if strings.HasPrefix(path, denied+string(filepath.Separator)) && slices.Contains(settings.Permissions.Deny, "Read(/"+denied+"/**)") {
			return true
		}
	}
	return false
}

// A local MCP server's own folder, where its login writes the secrets it signs
// in with, cannot be read by any session the harness starts: a developer run,
// a review, a management conversation, or a helper. On macOS, outside a
// developer run, a shell under the sandbox rules a developer's settings become
// is refused the login file too, where the same shell unconfined reads it.
func TestNoSessionCanReadALocalMCPServersLogin(t *testing.T) {
	t.Parallel()
	state, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	folder, err := mcpcredential.PrepareServerDirectory(state, "yoyodyne", "mail")
	if err != nil {
		t.Fatal(err)
	}
	login := filepath.Join(folder, "login.json")
	if err := os.WriteFile(login, []byte(`{"refresh_token":"login-secret"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	developer := developerServicesSettings(t, state, "", nil)
	if !deniesReading(developer, login) {
		t.Fatalf("a developer's settings %+v do not refuse reading %s", developer, login)
	}
	for _, role := range domain.Roles() {
		if role == domain.RoleDeveloper {
			continue
		}
		request := backendapi.RunRequest{RunID: testRunID, Role: role, WorkingDirectory: t.TempDir(), Prompt: "answer"}
		_, settings, _ := sessionServicesSettings(t, state, request)
		if !slices.Contains(settings.Permissions.Deny, "Read(/"+filepath.Join(state, execution.ServicesDirectoryName)+"/**)") ||
			!strings.HasPrefix(login, filepath.Join(state, execution.ServicesDirectoryName)+string(filepath.Separator)) {
			t.Errorf("%s: the session's settings %+v do not refuse reading %s", role, settings.Permissions, login)
		}
	}

	if runtime.GOOS != "darwin" || os.Getenv(execution.AgentRoleVariable) == string(domain.RoleDeveloper) {
		return
	}
	ctx := context.Background()
	if out, err := exec.CommandContext(ctx, "/bin/cat", login).CombinedOutput(); err != nil || !strings.Contains(string(out), "login-secret") {
		t.Fatalf("unconfined, the login file could not be read: %v: %s", err, out)
	}
	out, err := exec.CommandContext(ctx, "/usr/bin/sandbox-exec", "-p", seatbeltProfile(developer), "/bin/cat", login).CombinedOutput()
	if err == nil || strings.Contains(string(out), "login-secret") {
		t.Fatalf("under a developer's settings the login file was read: %v: %s", err, out)
	}
}
