package runstate

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newTestSecrets(t *testing.T) (*HarnessSecrets, string) {
	t.Helper()
	temporary, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(temporary, "state")
	secrets, err := NewHarnessSecrets(root)
	if err != nil {
		t.Fatal(err)
	}
	return secrets, root
}

func TestASecretIsWrittenToAnOwnerOnlyFileInTheServicesFolderAndReadBack(t *testing.T) {
	secrets, root := newTestSecrets(t)
	if err := secrets.Write("yoyo-slack-bot.example", "xoxb-the-token\n"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "services", "secrets", "yoyo-slack-bot.example")
	if secrets.Path("yoyo-slack-bot.example") != path {
		t.Fatalf("the secret's file is %s, want %s", secrets.Path("yoyo-slack-bot.example"), path)
	}
	for _, check := range []struct {
		path string
		mode fs.FileMode
	}{{filepath.Join(root, "services"), 0o700}, {filepath.Join(root, "services", "secrets"), 0o700}, {path, 0o600}} {
		info, err := os.Lstat(check.path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != check.mode {
			t.Fatalf("%s has mode %#o, want %#o", check.path, info.Mode().Perm(), check.mode)
		}
	}
	value, err := secrets.Secret(context.Background(), "yoyo-slack-bot.example")
	if err != nil || value != "xoxb-the-token" {
		t.Fatalf("read back %q, %v; want the token with no newline", value, err)
	}
	// A second write replaces the value rather than refusing.
	if err := secrets.Write("yoyo-slack-bot.example", "xoxb-another"); err != nil {
		t.Fatal(err)
	}
	if value, _ := (SecretFiles{Root: root}).Secret(context.Background(), "yoyo-slack-bot.example"); value != "xoxb-another" {
		t.Fatalf("after a second write read %q", value)
	}
}

func TestASecretFileOthersCanReadIsRefusedAndLeftAsItIs(t *testing.T) {
	secrets, _ := newTestSecrets(t)
	if err := secrets.Write("yoyo-dashboard.example", "token"); err != nil {
		t.Fatal(err)
	}
	path := secrets.Path("yoyo-dashboard.example")
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := secrets.Secret(context.Background(), "yoyo-dashboard.example")
	if !errors.Is(err, ErrHarnessSecretUnavailable) || !strings.Contains(err.Error(), "readable beyond its owner") {
		t.Fatalf("a file readable by others was not refused: %v", err)
	}
	if strings.Contains(err.Error(), "token") && strings.Contains(err.Error(), ": token") {
		t.Fatalf("the refusal carries the value: %v", err)
	}
	if info, _ := os.Lstat(path); info.Mode().Perm() != 0o644 {
		t.Fatalf("the refused file was changed to %#o rather than left as it is", info.Mode().Perm())
	}
	if err := secrets.Write("yoyo-dashboard.example", "other"); err == nil {
		t.Fatal("a write over a file readable by others was accepted")
	}
}

func TestASecretFolderOthersCanOpenIsRefused(t *testing.T) {
	secrets, root := newTestSecrets(t)
	if err := secrets.Write("yoyo-dashboard.example", "token"); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(root, "services", "secrets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := secrets.Secret(context.Background(), "yoyo-dashboard.example"); err == nil || !strings.Contains(err.Error(), "readable beyond its owner") {
		t.Fatalf("a folder others can open was not refused: %v", err)
	}
}

func TestASecretFileOwnedByAnotherUserOrALinkIsRefused(t *testing.T) {
	secrets, root := newTestSecrets(t)
	if err := secrets.Write("owned", "token"); err != nil {
		t.Fatal(err)
	}
	secrets.owned = func(info fs.FileInfo) bool { return info.IsDir() }
	if _, err := secrets.Secret(context.Background(), "owned"); err == nil || !strings.Contains(err.Error(), "another user") {
		t.Fatalf("a file owned by another user was not refused: %v", err)
	}
	secrets.owned = ownedByThisUser

	outside := filepath.Join(root, "outside")
	if err := os.WriteFile(outside, []byte("elsewhere"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, secrets.Path("linked")); err != nil {
		t.Fatal(err)
	}
	if _, err := secrets.Secret(context.Background(), "linked"); err == nil || !strings.Contains(err.Error(), "symbolic link") {
		t.Fatalf("a link was followed rather than refused: %v", err)
	}
}

func TestAMissingOrEmptySecretSaysHowToStoreIt(t *testing.T) {
	secrets, root := newTestSecrets(t)
	_, err := secrets.Secret(context.Background(), "yoyo-slack-app.example")
	if !errors.Is(err, ErrHarnessSecretUnavailable) || !strings.Contains(err.Error(), "umask 077") {
		t.Fatalf("a missing secret said %v, want the command that stores it", err)
	}
	if err := secrets.Write("empty", "   "); err == nil {
		t.Fatal("an empty secret was written")
	}
	for _, name := range []string{"", "../escape", "a/b", ".hidden", "a b"} {
		if err := secrets.Write(name, "value"); err == nil {
			t.Fatalf("the name %q was accepted", name)
		}
	}
	if command := HarnessSecretStoreCommand(root, "x"); !strings.Contains(command, "cat > ") || strings.Contains(command, "security") {
		t.Fatalf("the store command is %q", command)
	}
}

// fakeKeychain stands in for the login keychain, which a test must not touch.
type fakeKeychain struct {
	entries   map[string]string
	deleteErr error
	deleted   []string
}

func (k *fakeKeychain) Secret(_ context.Context, name string) (string, error) {
	value, ok := k.entries[name]
	if !ok {
		return "", errors.New("The specified item could not be found in the keychain.")
	}
	return value + "\n", nil
}

func (k *fakeKeychain) Delete(_ context.Context, name string) error {
	if k.deleteErr != nil {
		return k.deleteErr
	}
	delete(k.entries, name)
	k.deleted = append(k.deleted, name)
	return nil
}

func TestKeychainEntriesAreMovedIntoTheirFilesAndDeletedOnlyOnceTheFileReadsBack(t *testing.T) {
	secrets, _ := newTestSecrets(t)
	keychain := &fakeKeychain{entries: map[string]string{"yoyo-slack-bot.example": "xoxb-bot", "yoyo-slack-app.example": "xapp-app"}}
	names := []string{"yoyo-slack-bot.example", "yoyo-slack-app.example", "yoyo-dashboard.example"}
	moves := MoveFromKeychain(context.Background(), keychain, secrets, names)
	if len(moves) != 2 || !moves[0].Moved || !moves[1].Moved {
		t.Fatalf("moves = %+v, want the two entries the keychain held moved", moves)
	}
	if len(keychain.entries) != 0 {
		t.Fatalf("entries left in the keychain: %v", keychain.entries)
	}
	for name, want := range map[string]string{"yoyo-slack-bot.example": "xoxb-bot", "yoyo-slack-app.example": "xapp-app"} {
		if value, err := secrets.Secret(context.Background(), name); err != nil || value != want {
			t.Fatalf("%s reads %q, %v", name, value, err)
		}
	}
	lines := DescribeKeychainMoves(moves)
	if len(lines) != 2 || !strings.Contains(lines[0], "moved the secret yoyo-slack-bot.example out of the login keychain into ") || !strings.Contains(lines[0], "deleted it from the keychain") {
		t.Fatalf("the move said %q", lines)
	}
	for _, line := range lines {
		if strings.Contains(line, "xoxb-bot") || strings.Contains(line, "xapp-app") {
			t.Fatalf("the move printed a value: %q", line)
		}
	}
	// A second start finds nothing left to move and says nothing.
	if again := MoveFromKeychain(context.Background(), keychain, secrets, names); len(again) != 0 {
		t.Fatalf("a second move reported %+v", again)
	}
}

func TestAKeychainEntryIsLeftWhereItIsWhenItsFileCannotBeWritten(t *testing.T) {
	secrets, root := newTestSecrets(t)
	// A services folder others can open refuses every write into it.
	if err := os.MkdirAll(filepath.Join(root, "services"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(root, "services"), 0o755); err != nil {
		t.Fatal(err)
	}
	keychain := &fakeKeychain{entries: map[string]string{"yoyo-slack-bot.example": "xoxb-bot"}}
	moves := MoveFromKeychain(context.Background(), keychain, secrets, []string{"yoyo-slack-bot.example"})
	if len(moves) != 1 || moves[0].Moved || !strings.Contains(moves[0].Left, "could not be written") {
		t.Fatalf("moves = %+v, want the entry left because its file could not be written", moves)
	}
	if len(keychain.deleted) != 0 || keychain.entries["yoyo-slack-bot.example"] != "xoxb-bot" {
		t.Fatalf("the entry was deleted though its file was never written: %v", keychain.deleted)
	}
}

func TestAKeychainEntryWhoseDeletionFailedIsDeletedAtTheNextStart(t *testing.T) {
	secrets, _ := newTestSecrets(t)
	keychain := &fakeKeychain{entries: map[string]string{"yoyo-slack-bot.example": "xoxb-bot"}, deleteErr: errors.New("User interaction is not allowed.")}
	first := MoveFromKeychain(context.Background(), keychain, secrets, []string{"yoyo-slack-bot.example"})
	if len(first) != 1 || first[0].Moved || !strings.Contains(first[0].Left, "would not delete the entry") {
		t.Fatalf("first = %+v", first)
	}
	if value, err := secrets.Secret(context.Background(), "yoyo-slack-bot.example"); err != nil || value != "xoxb-bot" {
		t.Fatalf("the file was not kept after the deletion failed: %q, %v", value, err)
	}
	keychain.deleteErr = nil
	second := MoveFromKeychain(context.Background(), keychain, secrets, []string{"yoyo-slack-bot.example"})
	if len(second) != 1 || !second[0].Moved || len(keychain.entries) != 0 {
		t.Fatalf("second = %+v, entries %v", second, keychain.entries)
	}
}

func TestAKeychainEntryDifferentFromItsFileIsLeftForTheOwner(t *testing.T) {
	secrets, _ := newTestSecrets(t)
	if err := secrets.Write("yoyo-slack-bot.example", "xoxb-new"); err != nil {
		t.Fatal(err)
	}
	keychain := &fakeKeychain{entries: map[string]string{"yoyo-slack-bot.example": "xoxb-old"}}
	moves := MoveFromKeychain(context.Background(), keychain, secrets, []string{"yoyo-slack-bot.example"})
	if len(moves) != 1 || moves[0].Moved || !strings.Contains(moves[0].Left, "different value") {
		t.Fatalf("moves = %+v", moves)
	}
	if len(keychain.deleted) != 0 {
		t.Fatal("an entry that differs from its file was deleted")
	}
	if value, _ := secrets.Secret(context.Background(), "yoyo-slack-bot.example"); value != "xoxb-new" {
		t.Fatalf("the file was overwritten with the keychain's value: %q", value)
	}
}

// Stored answers whether a secret's file would be accepted without opening
// it: a file its owner may write but not read still counts as stored, which a
// check that read it could not say, and every file a reading refuses is
// refused here too.
func TestStoredAnswersWithoutReadingTheFile(t *testing.T) {
	t.Parallel()
	secrets, root := newTestSecrets(t)
	if err := secrets.Write("written-only", "token"); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(secrets.Path("written-only"), 0o200); err != nil {
		t.Fatal(err)
	}
	if err := secrets.Stored("written-only"); err != nil {
		t.Fatalf("Stored() of a file it never opens = %v, want it counted as stored", err)
	}
	if _, err := secrets.Secret(context.Background(), "written-only"); err == nil {
		t.Fatal("the file was readable, so the test shows nothing")
	}
	if err := (SecretFiles{Root: root}).Stored("written-only"); err != nil {
		t.Fatalf("SecretFiles.Stored() = %v", err)
	}

	if err := secrets.Stored("missing"); !errors.Is(err, ErrHarnessSecretUnavailable) || !strings.Contains(err.Error(), "umask 077") {
		t.Fatalf("Stored() of a missing secret = %v, want the store command", err)
	}
	if err := secrets.Write("open", "token"); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(secrets.Path("open"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := secrets.Stored("open"); err == nil || !strings.Contains(err.Error(), "readable beyond its owner") {
		t.Fatalf("Stored() of a file others can read = %v, want it refused", err)
	}
	if err := os.WriteFile(filepath.Join(root, "outside"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "outside"), secrets.Path("linked")); err != nil {
		t.Fatal(err)
	}
	if err := secrets.Stored("linked"); err == nil || !strings.Contains(err.Error(), "symbolic link") {
		t.Fatalf("Stored() of a link = %v, want it refused", err)
	}
	if err := os.WriteFile(secrets.Path("empty"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := secrets.Stored("empty"); err == nil || !strings.Contains(err.Error(), "holds no value") {
		t.Fatalf("Stored() of an empty file = %v, want it refused", err)
	}
}
