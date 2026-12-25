package harnesssecrets

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/mcpcredential"
)

// Each declared server's `file` credential an earlier build left under the
// product's state directory is moved into the services folder as the product
// starts, and the move says in plain words what it moved, naming no value; a
// server whose credential is kept in the other store, or that has nothing left
// behind, is not mentioned.
func TestMoveLegacyFilesSaysWhatItMoved(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	cfg := config.Config{
		Product: config.Product{ID: "acme"},
		MCP: config.MCP{Servers: map[string]config.MCPServer{
			"tickets":  {URL: "https://mcp.example.com/", Credential: config.MCPCredentialFile},
			"calendar": {URL: "https://cal.example.com/", Credential: config.MCPCredentialFile},
			"mail":     {URL: "https://mail.example.com/", Credential: config.MCPCredentialKeychain},
		}},
	}
	legacy := mcpcredential.LegacyFile(root, "acme", "tickets")
	if err := os.MkdirAll(filepath.Dir(legacy), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacy, []byte("not-a-real-credential\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	folder := mcpcredential.LegacyServerDirectory(root, "acme", "mail")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "login.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}

	lines := MoveLegacyFiles(context.Background(), root, cfg)
	if len(lines) != 2 || !strings.Contains(lines[0], "moved the own folder of MCP server mail") || !strings.Contains(lines[0], "out of "+folder) || !strings.Contains(lines[0], mcpcredential.ServerDirectory(root, "acme", "mail")) {
		t.Fatalf("the move said %q, want mail's folder named first", lines)
	}
	lines = lines[1:]
	if len(lines) != 1 || !strings.Contains(lines[0], "moved the credential of MCP server tickets out of "+legacy) || !strings.Contains(lines[0], mcpcredential.File(root, "acme", "tickets")) {
		t.Fatalf("the move said %q, want one line naming tickets' old and new files", lines)
	}
	if strings.Contains(lines[0], "not-a-real-credential") {
		t.Fatalf("the move printed the credential: %q", lines[0])
	}
	if again := MoveLegacyFiles(context.Background(), root, cfg); len(again) != 0 {
		t.Fatalf("a second start said %q, want nothing", again)
	}
}
