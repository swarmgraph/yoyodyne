package mcpcredential

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

func resolvedState(t *testing.T) string {
	t.Helper()
	state, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return state
}

func ownerOnly(t *testing.T, path string) {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0o700 {
		t.Fatalf("%s = %v, %v; want a folder only its owner can open", path, info, err)
	}
}

// A local server's own folder is made under the services folder, with it and
// every folder above it up to the state directory open to its owner alone.
func TestALocalServersFolderIsUnderTheServicesFolder(t *testing.T) {
	t.Parallel()
	state := resolvedState(t)
	folder, err := PrepareServerDirectory(state, product, "mail")
	if err != nil {
		t.Fatal(err)
	}
	services := filepath.Join(state, execution.ServicesDirectoryName)
	if want := ServerDirectory(state, product, "mail"); folder != want {
		t.Fatalf("PrepareServerDirectory() = %s, want %s", folder, want)
	}
	if !strings.HasPrefix(folder, services+string(filepath.Separator)) {
		t.Fatalf("the folder %s is not under the services folder %s", folder, services)
	}
	for _, path := range []string{services, filepath.Dir(folder), folder} {
		ownerOnly(t, path)
	}
	if again, err := PrepareServerDirectory(state, product, "mail"); err != nil || again != folder {
		t.Fatalf("PrepareServerDirectory() again = %s, %v", again, err)
	}
	if _, err := os.Lstat(LegacyServerDirectory(state, product, "mail")); !os.IsNotExist(err) {
		t.Fatalf("the old folder was made: %v", err)
	}
	if _, err := PrepareServerDirectory(state, product, "../mail"); err == nil {
		t.Fatal("a server name that climbs out was accepted")
	}
}

// A folder an earlier build left at mcp/<server>/ is moved into the services
// folder with what it holds, and nothing is left at the old place.
func TestAnEarlierServersFolderIsMovedIntoTheServicesFolder(t *testing.T) {
	t.Parallel()
	state := resolvedState(t)
	legacy := LegacyServerDirectory(state, product, "mail")
	writeCredential(t, filepath.Join(legacy, ".config", "login.json"), "login-secret", 0o600)
	writeCredential(t, File(state, product, "tickets"), "token", 0o600)
	folder, err := PrepareServerDirectory(state, product, "mail")
	if err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(folder, ".config", "login.json")); err != nil || string(data) != "login-secret" {
		t.Fatalf("the moved login = %q, %v", data, err)
	}
	ownerOnly(t, folder)
	if _, err := os.Lstat(legacy); !os.IsNotExist(err) {
		t.Fatalf("something is left at %s: %v", legacy, err)
	}
	if _, err := os.Stat(File(state, product, "tickets")); err != nil {
		t.Fatalf("another server's credential file beside it was touched: %v", err)
	}
}

// Where the services folder already holds the server's folder, that one is
// kept and the earlier one is removed.
func TestAnEarlierFolderBesideTheMovedOneIsRemoved(t *testing.T) {
	t.Parallel()
	state := resolvedState(t)
	if _, err := PrepareServerDirectory(state, product, "mail"); err != nil {
		t.Fatal(err)
	}
	current := ServerDirectory(state, product, "mail")
	writeCredential(t, filepath.Join(current, "login.json"), "current", 0o600)
	legacy := LegacyServerDirectory(state, product, "mail")
	writeCredential(t, filepath.Join(legacy, "login.json"), "earlier", 0o600)
	folder, err := PrepareServerDirectory(state, product, "mail")
	if err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(folder, "login.json")); err != nil || string(data) != "current" {
		t.Fatalf("the kept login = %q, %v; want the one in the services folder", data, err)
	}
	if _, err := os.Lstat(legacy); !os.IsNotExist(err) {
		t.Fatalf("something is left at %s: %v", legacy, err)
	}
}

// A link at the old place is refused and left as it is, since moving it would
// move the link rather than what it names; so is a services folder others can
// open.
func TestALinkAtTheOldPlaceOrAnOpenServicesFolderIsRefused(t *testing.T) {
	t.Parallel()
	state := resolvedState(t)
	legacy := LegacyServerDirectory(state, product, "mail")
	if err := os.MkdirAll(filepath.Dir(legacy), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), legacy); err != nil {
		t.Fatal(err)
	}
	if folder, err := PrepareServerDirectory(state, product, "mail"); err == nil {
		t.Fatalf("PrepareServerDirectory() = %s over a link at the old place, want a refusal", folder)
	}
	if info, err := os.Lstat(legacy); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("the link at the old place was not left as it is: %v, %v", info, err)
	}

	open := resolvedState(t)
	if err := os.Mkdir(filepath.Join(open, execution.ServicesDirectoryName), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(open, execution.ServicesDirectoryName), 0o755); err != nil {
		t.Fatal(err)
	}
	if folder, err := PrepareServerDirectory(open, product, "mail"); err == nil {
		t.Fatalf("PrepareServerDirectory() = %s under an open services folder, want a refusal", folder)
	}
}
