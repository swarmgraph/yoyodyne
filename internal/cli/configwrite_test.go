package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// The checker reads the configuration file as it stands, returns what it would
// hold with the key set, and leaves the file as it was; a key that is not the
// role's is refused.
func TestConfigurationWriteCheckerChecksAgainstTheFileAndWritesNothing(t *testing.T) {
	t.Parallel()

	const project = "version: 1\nextends: builtin:v1\nproduct:\n  id: example\n  repository: .\n\nexecution:\n  check_timeout: \"40m\"\n"
	directory := filepath.Join(t.TempDir(), config.DirectoryName)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(directory, config.FileName)
	if err := os.WriteFile(path, []byte(project), 0o600); err != nil {
		t.Fatal(err)
	}
	seen, err := config.RoleKeyDigest([]byte(project), "execution.check_timeout")
	if err != nil {
		t.Fatal(err)
	}
	checker := configurationWriteChecker{path: path}

	written, err := checker.CheckRoleWrite(context.Background(), config.RoleWrite{Role: domain.RoleDevelopmentManager, Key: "execution.check_timeout", Value: "45m", Seen: seen})
	if err != nil {
		t.Fatalf("CheckRoleWrite() error = %v", err)
	}
	if !strings.Contains(string(written), "check_timeout: 45m") {
		t.Errorf("written = %q, want the key set", written)
	}
	if content, err := os.ReadFile(path); err != nil || !bytes.Equal(content, []byte(project)) {
		t.Fatalf("the file changed: %q, %v", content, err)
	}

	if _, err := checker.CheckRoleWrite(context.Background(), config.RoleWrite{Role: domain.RoleArchitect, Key: "execution.check_timeout", Value: "45m", Seen: seen}); err == nil || !strings.Contains(err.Error(), "the development manager decides") {
		t.Fatalf("the architect's write error = %v, want it refused", err)
	}
	if _, err := (configurationWriteChecker{}).CheckRoleWrite(context.Background(), config.RoleWrite{Key: "execution.check_timeout"}); err == nil {
		t.Fatal("a checker with no file checked a write")
	}
}
