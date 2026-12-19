package runstate

// These tests are the evidence that every token the dashboard keeps in a file
// is kept under the harness's services folder, which every session the harness
// starts is refused, and never in the product's state directory, which every
// session can read; and that a token an earlier build kept there is moved
// rather than replaced, so the person holding it is asked for nothing.

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/home"
)

func secretStore(t *testing.T) (*DashboardStore, string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	store, err := NewDashboardStore(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	return store, root
}

// writeLegacy puts a token where an earlier build kept it.
func writeLegacy(t *testing.T, root, name, content string, mode os.FileMode) string {
	t.Helper()
	path := LegacyDashboardSecret(root, "yoyodyne", name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	return path
}

// Every one of the dashboard's token files, the generated one included, is in
// the dashboard's folder under the services folder, and none is in the
// product's state directory.
func TestEveryDashboardTokenIsKeptUnderTheServicesFolder(t *testing.T) {
	t.Parallel()
	store, root := secretStore(t)
	services := filepath.Join(root, execution.ServicesDirectoryName) + string(filepath.Separator)
	product := home.ProductDirectory(root, "yoyodyne") + string(filepath.Separator)
	for _, path := range []string{store.TokenPath(), store.SecretPath("dashboard.token"), store.SecretPath("dashboard.mason.token"), DashboardSecretsFolder(root, "yoyodyne")} {
		if !strings.HasPrefix(path, services) || strings.HasPrefix(path, product) {
			t.Errorf("%s is not under %s", path, services)
		}
	}
	if _, err := store.PublishToken("generated"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.CreateSecret("dashboard.mason.token", []byte("person\n")); err != nil {
		t.Fatal(err)
	}
	for _, folder := range []string{filepath.Join(root, execution.ServicesDirectoryName), store.SecretsDirectory()} {
		info, err := os.Lstat(folder)
		if err != nil || !info.IsDir() || info.Mode().Perm() != 0o700 {
			t.Errorf("%s = %v, %v, want a directory of mode 0700", folder, info, err)
		}
	}
	// The services folder the sandbox refuses is the one these are in.
	if denied, err := execution.ServicesDirectoryDenied(root); err != nil || !strings.HasPrefix(store.TokenPath(), denied+string(filepath.Separator)) {
		t.Errorf("the refused folder is %q (%v), and the token is at %s", denied, err, store.TokenPath())
	}
	err := filepath.WalkDir(home.ProductDirectory(root, "yoyodyne"), func(path string, entry os.DirEntry, err error) error {
		if err == nil && !entry.IsDir() && strings.Contains(entry.Name(), "token") {
			t.Errorf("a token file is in the product's state directory: %s", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// A token that is not there is created readable and writable by its owner
// alone.
func TestCreateSecretCreatesAMissingFileForItsOwnerAlone(t *testing.T) {
	t.Parallel()
	store, _ := secretStore(t)
	path, created, err := store.CreateSecret("dashboard.mason.token", []byte("secret\n"))
	if err != nil || !created || path != store.SecretPath("dashboard.mason.token") {
		t.Fatalf("CreateSecret() = %q, %v, %v", path, created, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("permissions = %o, want 600", perm)
	}
	if contents, _ := os.ReadFile(path); string(contents) != "secret\n" {
		t.Fatalf("contents = %q", contents)
	}
}

// A file already there is never replaced, whatever it holds.
func TestCreateSecretLeavesAnExistingFileAsItIs(t *testing.T) {
	t.Parallel()
	store, _ := secretStore(t)
	if _, _, err := store.CreateSecret("dashboard.mason.token", []byte("kept")); err != nil {
		t.Fatal(err)
	}
	got, created, err := store.CreateSecret("dashboard.mason.token", []byte("new"))
	if err != nil || created || got != store.SecretPath("dashboard.mason.token") {
		t.Fatalf("CreateSecret() = %q, %v, %v", got, created, err)
	}
	if contents, _ := os.ReadFile(got); !bytes.Equal(contents, []byte("kept")) {
		t.Fatalf("contents = %q, want them unchanged", contents)
	}
}

// A name that would reach outside the dashboard's folder is refused.
func TestCreateSecretRefusesANameWithADirectory(t *testing.T) {
	t.Parallel()
	store, _ := secretStore(t)
	for _, name := range []string{"", ".", "..", "../escape", "a/b"} {
		if _, _, err := store.CreateSecret(name, []byte("x")); err == nil {
			t.Fatalf("CreateSecret(%q) was not refused", name)
		}
		if _, err := store.MoveSecret(name); err == nil {
			t.Fatalf("MoveSecret(%q) was not refused", name)
		}
	}
}

// A token an earlier build kept in the product's state directory is moved,
// byte for byte, and is no longer readable where it was; creating the token
// then finds it rather than making a new one the person would have to be given.
func TestATokenKeptWhereEverySessionCouldReadItIsMovedNotReplaced(t *testing.T) {
	t.Parallel()
	store, root := secretStore(t)
	legacy := writeLegacy(t, root, "dashboard.mason.token", "the token the browser holds\n", 0o600)
	path, created, err := store.CreateSecret("dashboard.mason.token", []byte("a new one\n"))
	if err != nil || created {
		t.Fatalf("CreateSecret() = %q, %v, %v, want the old token moved rather than one created", path, created, err)
	}
	if contents, _ := os.ReadFile(path); string(contents) != "the token the browser holds\n" {
		t.Fatalf("contents = %q", contents)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("the moved token = %v, %v, want mode 0600", info, err)
	}
	if _, err := os.Lstat(legacy); !os.IsNotExist(err) {
		t.Fatalf("the old file is still there: %v", err)
	}
	// Nothing left to move.
	if moved, err := store.MoveSecret("dashboard.mason.token"); err != nil || moved {
		t.Fatalf("MoveSecret() again = %v, %v", moved, err)
	}
}

// A token already in the services folder is the one read; an old one beside
// it is neither moved over it nor touched.
func TestAnOldTokenNeverReplacesOneInTheServicesFolder(t *testing.T) {
	t.Parallel()
	store, root := secretStore(t)
	if _, _, err := store.CreateSecret("dashboard.token", []byte("current\n")); err != nil {
		t.Fatal(err)
	}
	legacy := writeLegacy(t, root, "dashboard.token", "old\n", 0o600)
	if moved, err := store.MoveSecret("dashboard.token"); err != nil || moved {
		t.Fatalf("MoveSecret() = %v, %v, want nothing moved", moved, err)
	}
	if contents, _ := os.ReadFile(store.SecretPath("dashboard.token")); string(contents) != "current\n" {
		t.Fatalf("the current token became %q", contents)
	}
	if contents, _ := os.ReadFile(legacy); string(contents) != "old\n" {
		t.Fatalf("the old file became %q", contents)
	}
}

// An old token readable beyond its owner, or reached through a link, is
// refused and left as it is.
func TestAnUnsafeOldTokenIsRefusedAndLeftAsItIs(t *testing.T) {
	t.Parallel()
	t.Run("readable beyond its owner", func(t *testing.T) {
		store, root := secretStore(t)
		legacy := writeLegacy(t, root, "dashboard.token", "old\n", 0o644)
		if _, err := store.MoveSecret("dashboard.token"); err == nil || !strings.Contains(err.Error(), "readable beyond its owner") {
			t.Fatalf("MoveSecret() = %v, want it refused", err)
		}
		if info, err := os.Lstat(legacy); err != nil || info.Mode().Perm() != 0o644 {
			t.Fatalf("the old file = %v, %v, want it left as it is", info, err)
		}
		if _, err := os.Lstat(store.SecretPath("dashboard.token")); !os.IsNotExist(err) {
			t.Fatalf("the refused token was moved: %v", err)
		}
	})
	t.Run("a link", func(t *testing.T) {
		store, root := secretStore(t)
		elsewhere := filepath.Join(t.TempDir(), "elsewhere")
		if err := os.WriteFile(elsewhere, []byte("untouched\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		legacy := LegacyDashboardSecret(root, "yoyodyne", "dashboard.token")
		if err := os.MkdirAll(filepath.Dir(legacy), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(elsewhere, legacy); err != nil {
			t.Fatal(err)
		}
		if _, err := store.MoveSecret("dashboard.token"); err == nil || !strings.Contains(err.Error(), "symbolic link") {
			t.Fatalf("MoveSecret() = %v, want it refused", err)
		}
		if contents, _ := os.ReadFile(elsewhere); string(contents) != "untouched\n" {
			t.Fatalf("the link's target became %q", contents)
		}
	})
}

// A services folder opened to other users is refused rather than written
// into or repaired.
func TestADashboardFolderOpenToOthersIsRefused(t *testing.T) {
	t.Parallel()
	store, _ := secretStore(t)
	if err := os.MkdirAll(store.SecretsDirectory(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Dir(store.SecretsDirectory()), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.CreateSecret("dashboard.token", []byte("x\n")); err == nil || !strings.Contains(err.Error(), "readable beyond its owner") {
		t.Fatalf("CreateSecret() = %v, want it refused", err)
	}
	if _, err := os.Lstat(store.SecretPath("dashboard.token")); !os.IsNotExist(err) {
		t.Fatalf("a token was written: %v", err)
	}
}
