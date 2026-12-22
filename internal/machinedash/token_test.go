package machinedash

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestTheTokenIsPublishedReadAndWithdrawnUnderTheServicesFolder(t *testing.T) {
	home := t.TempDir()
	receipt, err := PublishToken(home, "first")
	if err != nil {
		t.Fatalf("PublishToken: %v", err)
	}
	path := filepath.Join(home, "services", "director-dashboard", "token")
	if TokenPath(home) != path {
		t.Fatalf("TokenPath = %s, want %s", TokenPath(home), path)
	}
	for file, want := range map[string]os.FileMode{path: 0o600, filepath.Dir(path): 0o700, filepath.Dir(filepath.Dir(path)): 0o700} {
		info, err := os.Lstat(file)
		if err != nil || info.Mode().Perm() != want {
			t.Errorf("%s: %v, mode %v, want %v", file, err, info.Mode().Perm(), want)
		}
	}
	if token, err := ReadToken(home); err != nil || token != "first" {
		t.Fatalf("ReadToken = %q, %v", token, err)
	}
	// A later start's token is left in place by an earlier one's stop.
	if _, err := PublishToken(home, "second"); err != nil {
		t.Fatalf("PublishToken second: %v", err)
	}
	if err := receipt.Withdraw(); err != nil {
		t.Fatalf("Withdraw: %v", err)
	}
	if token, err := ReadToken(home); err != nil || token != "second" {
		t.Fatalf("after the earlier stop ReadToken = %q, %v, want the later token kept", token, err)
	}
}

func TestATokenFileThatIsALinkOrTooOpenIsRefused(t *testing.T) {
	home := t.TempDir()
	if _, err := ReadToken(home); !errors.Is(err, ErrNoToken) {
		t.Fatalf("ReadToken with none = %v, want ErrNoToken", err)
	}
	if _, err := PublishToken(home, "one"); err != nil {
		t.Fatalf("PublishToken: %v", err)
	}
	path := TokenPath(home)
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadToken(home); err == nil {
		t.Errorf("a token file readable by others was read")
	}
	if _, err := PublishToken(home, "two"); err == nil {
		t.Errorf("a token file readable by others was written over rather than refused")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(home, "elsewhere"), path); err != nil {
		t.Fatal(err)
	}
	if _, err := PublishToken(home, "three"); err == nil {
		t.Errorf("a token file that is a link was followed rather than refused")
	}
	if _, err := os.Lstat(filepath.Join(home, "elsewhere")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the link was written through")
	}
}
