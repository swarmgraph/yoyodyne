package runstate

// Where the harness keeps the secrets it once kept in the login keychain
// (docs/decisions/harness-secrets-out-of-the-keychain.md, point 1).
//
// An entry `security add-generic-password` made with no list of programs
// allowed to read it can be read by the `security` program itself, without
// asking anyone, and a session the harness starts can run that program. The
// services folder is the one place every session is already refused, by the
// settings every provider adapter writes, so every such secret is a file there
// instead: `services/secrets/<name>`, where name is the name the keychain entry
// had, such as `yoyo-slack-bot.<product>`. Keeping the name keeps one name for
// one secret across the move, in the code, in `yoyo doctor`, and in what the
// operator already knows.
//
// A secret file is readable and writable by its owner alone, in folders only
// its owner can open, and the reading refuses one that is a link, is not a
// plain file, belongs to another user, or is readable beyond its owner, rather
// than repairing it: a secret that has been readable by others may already have
// been read, and that is the owner's to settle.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/repowrite"
)

// HarnessSecretsFolderName is the folder under the services folder that holds
// every secret the harness once kept in the keychain.
const HarnessSecretsFolderName = "secrets"

// maxHarnessSecretBytes bounds a secret file, so a file that is not one is
// refused rather than read whole.
const maxHarnessSecretBytes = 64 << 10

// ErrHarnessSecretUnavailable is a secret the file would not produce: not
// there, empty, or refused for where or how it is kept. The error wrapping it
// names the file and never the value.
var ErrHarnessSecretUnavailable = errors.New("the stored secret could not be read")

// HarnessSecretsFolder is the folder the secret files are kept in, under a
// state root (or under the machine home, for the director's own).
func HarnessSecretsFolder(root string) string {
	return filepath.Join(filepath.Clean(root), execution.ServicesDirectoryName, HarnessSecretsFolderName)
}

// HarnessSecretFile is where the secret named name is kept. It is the path and
// never the value.
func HarnessSecretFile(root, name string) string {
	return filepath.Join(HarnessSecretsFolder(root), name)
}

// HarnessSecretStoreCommand is the command a person runs to store the secret
// in its file: the folders made readable by nobody else, then the secret
// pasted at the terminal and ended with Control-D, so it never reaches a shell
// history or an argument list.
func HarnessSecretStoreCommand(root, name string) string {
	file := HarnessSecretFile(root, name)
	return fmt.Sprintf("(umask 077 && mkdir -p %s && cat > %s)", quoteForShell(filepath.Dir(file)), quoteForShell(file))
}

// HarnessSecrets is the store of secret files under one root.
type HarnessSecrets struct {
	// named is the root as it was given, which every message names, so a path
	// said here is the path every other part of the harness says; root is it
	// with its links resolved, which every reading and write is held under.
	named  string
	root   string
	anchor string
	// owned reports whether a file is owned by this process's user; a test
	// replaces it to drive the refusal.
	owned func(fs.FileInfo) bool
}

// NewHarnessSecrets opens the secret files kept under root, which is a state
// root or the machine home.
func NewHarnessSecrets(root string) (*HarnessSecrets, error) {
	stateRoot, anchor, err := confinedStateRoot(root)
	if err != nil {
		return nil, fmt.Errorf("resolve where the harness keeps its secrets: %w", err)
	}
	return &HarnessSecrets{named: filepath.Clean(root), root: stateRoot, anchor: anchor, owned: ownedByThisUser}, nil
}

// SecretFiles reads secrets from their files under Root, opening the store at
// each reading. It is the value every caller hands to code that asks for a
// secret by name, in place of the keychain it once handed.
type SecretFiles struct {
	Root string
}

// Secret reads the secret named name from its file under Root.
func (f SecretFiles) Secret(ctx context.Context, name string) (string, error) {
	secrets, err := NewHarnessSecrets(f.Root)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrHarnessSecretUnavailable, err)
	}
	return secrets.Secret(ctx, name)
}

// Stored says whether the secret named name has a file a reading would
// accept, without opening it (HarnessSecrets.Stored).
func (f SecretFiles) Stored(name string) error {
	secrets, err := NewHarnessSecrets(f.Root)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrHarnessSecretUnavailable, err)
	}
	return secrets.Stored(name)
}

// Path is the secret named name's file, for a message to name.
func (s *HarnessSecrets) Path(name string) string { return HarnessSecretFile(s.named, name) }

// StoreCommand is the command that stores the secret named name by hand.
func (s *HarnessSecrets) StoreCommand(name string) string {
	return HarnessSecretStoreCommand(s.named, name)
}

func (s *HarnessSecrets) within() []string {
	services := execution.ServicesDirectoryName
	return []string{services, filepath.Join(services, HarnessSecretsFolderName)}
}

// Secret reads the secret named name, which is the reading every caller that
// once asked the keychain now makes. The value goes to the caller and nowhere
// else; nothing here prints or records it.
func (s *HarnessSecrets) Secret(_ context.Context, name string) (string, error) {
	if err := validHarnessSecretName(name); err != nil {
		return "", fmt.Errorf("%w: %v", ErrHarnessSecretUnavailable, err)
	}
	path := s.Path(name)
	folder, err := s.existing()
	if errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("%w: the file %s is not there; store it with: %s", ErrHarnessSecretUnavailable, path, s.StoreCommand(name))
	}
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrHarnessSecretUnavailable, err)
	}
	defer folder.Close()
	before, err := folder.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("%w: the file %s is not there; store it with: %s", ErrHarnessSecretUnavailable, path, s.StoreCommand(name))
	}
	if err != nil {
		return "", fmt.Errorf("%w: look at %s: %v", ErrHarnessSecretUnavailable, path, err)
	}
	if err := s.safe(before, false); err != nil {
		return "", fmt.Errorf("%w: the file %s %v", ErrHarnessSecretUnavailable, path, err)
	}
	if before.Size() > maxHarnessSecretBytes {
		return "", fmt.Errorf("%w: the file %s holds more than %d bytes, which is not a secret", ErrHarnessSecretUnavailable, path, maxHarnessSecretBytes)
	}
	content, err := folder.ReadFile(name)
	if err != nil {
		return "", fmt.Errorf("%w: read %s: %v", ErrHarnessSecretUnavailable, path, err)
	}
	// The file is looked at again after the reading, so one swapped for
	// another between the look and the read is refused rather than trusted.
	after, err := folder.Lstat(name)
	if err != nil || !os.SameFile(before, after) {
		return "", fmt.Errorf("%w: the file %s changed while it was read", ErrHarnessSecretUnavailable, path)
	}
	value := strings.TrimSpace(string(content))
	if value == "" {
		return "", fmt.Errorf("%w: the file %s holds no value; store it with: %s", ErrHarnessSecretUnavailable, path, s.StoreCommand(name))
	}
	return value, nil
}

// Stored says whether the secret named name has a file a reading would
// accept, for a diagnosis to ask, and never opens the file: it looks at the
// file and its folders and holds them to the checks a reading makes (no link,
// a plain file, this user's, readable by nobody else) and to a size above
// nothing and within the bound. What the file holds is never read, so a
// diagnosis that asks this reads no credential's value. A refusal says why in
// words that never carry the value.
func (s *HarnessSecrets) Stored(name string) error {
	if err := validHarnessSecretName(name); err != nil {
		return fmt.Errorf("%w: %v", ErrHarnessSecretUnavailable, err)
	}
	path := s.Path(name)
	folder, err := s.existing()
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%w: the file %s is not there; store it with: %s", ErrHarnessSecretUnavailable, path, s.StoreCommand(name))
	}
	if err != nil {
		return fmt.Errorf("%w: %v", ErrHarnessSecretUnavailable, err)
	}
	defer folder.Close()
	info, err := folder.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%w: the file %s is not there; store it with: %s", ErrHarnessSecretUnavailable, path, s.StoreCommand(name))
	}
	if err != nil {
		return fmt.Errorf("%w: look at %s: %v", ErrHarnessSecretUnavailable, path, err)
	}
	if err := s.safe(info, false); err != nil {
		return fmt.Errorf("%w: the file %s %v", ErrHarnessSecretUnavailable, path, err)
	}
	switch {
	case info.Size() == 0:
		return fmt.Errorf("%w: the file %s holds no value; store it with: %s", ErrHarnessSecretUnavailable, path, s.StoreCommand(name))
	case info.Size() > maxHarnessSecretBytes:
		return fmt.Errorf("%w: the file %s holds more than %d bytes, which is not a secret", ErrHarnessSecretUnavailable, path, maxHarnessSecretBytes)
	}
	return nil
}

// Write keeps value as the secret named name, replacing what the file held.
// The folders are made readable by nobody else where they are not there, and
// refused where they are a link, another user's, or readable beyond their
// owner; the value is published as a new file of mode 0600, so a reader sees
// the old value or the new one whole, and nothing linked to the old file is
// changed.
func (s *HarnessSecrets) Write(name, value string) error {
	if err := validHarnessSecretName(name); err != nil {
		return err
	}
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("the secret %s is empty, and an empty secret is not kept", name)
	}
	folder, err := s.open()
	if err != nil {
		return err
	}
	defer folder.Close()
	if info, err := folder.Lstat(name); err == nil {
		if err := s.safe(info, false); err != nil {
			return fmt.Errorf("the file %s %w", s.Path(name), err)
		}
	}
	if err := folder.WriteFile(name, []byte(strings.TrimSpace(value)+"\n"), 0o600, false); err != nil {
		return fmt.Errorf("write %s: %w", s.Path(name), err)
	}
	return folder.Sync()
}

// open pins the secrets folder for a write, creating it and the services
// folder with mode 0700 where they are not there.
func (s *HarnessSecrets) open() (*repowrite.PinnedRoot, error) {
	root, err := pinStateRoot(s.root, s.anchor)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	within := s.within()
	for _, folder := range within {
		info, err := root.Lstat(folder)
		if errors.Is(err, fs.ErrNotExist) {
			if err := root.MakeDirectory(folder, 0o700); err != nil {
				return nil, fmt.Errorf("create %s: %w", filepath.Join(s.root, folder), err)
			}
			info, err = root.Lstat(folder)
		}
		if err != nil {
			return nil, fmt.Errorf("look at %s: %w", filepath.Join(s.root, folder), err)
		}
		if err := s.safe(info, true); err != nil {
			return nil, fmt.Errorf("the folder %s %w", filepath.Join(s.root, folder), err)
		}
	}
	return root.OpenDirectory(within[len(within)-1])
}

// existing pins the secrets folder for a reading, which creates nothing.
func (s *HarnessSecrets) existing() (*repowrite.PinnedRoot, error) {
	for _, folder := range s.within() {
		path := filepath.Join(s.root, folder)
		info, err := os.Lstat(path)
		if err != nil {
			return nil, err
		}
		if err := s.safe(info, true); err != nil {
			return nil, fmt.Errorf("the folder %s %w", path, err)
		}
	}
	parent, err := repowrite.OpenPinnedRoot(filepath.Dir(HarnessSecretsFolder(s.root)))
	if err != nil {
		return nil, err
	}
	defer parent.Close()
	return parent.OpenDirectory(HarnessSecretsFolderName)
}

// safe is the check every secret file and its folders are held to: no link,
// the type expected, this user's, and readable by nobody else.
func (s *HarnessSecrets) safe(info fs.FileInfo, directory bool) error {
	switch {
	case info.Mode()&fs.ModeSymlink != 0:
		return errors.New("is a symbolic link, which is refused rather than followed")
	case directory && !info.IsDir():
		return errors.New("is not a directory")
	case !directory && !info.Mode().IsRegular():
		return errors.New("is not a regular file")
	case !s.owned(info):
		return errors.New("is owned by another user")
	case info.Mode().Perm()&0o077 != 0:
		return fmt.Errorf("has mode %#o, readable beyond its owner, so it is refused rather than used; make it readable by its owner alone with chmod 600, or 700 for a folder, once you are sure nobody else has read it", info.Mode().Perm())
	}
	return nil
}

// validHarnessSecretName holds a secret's name to one plain file name, so no
// name can lead a reading or a write out of the secrets folder.
func validHarnessSecretName(name string) error {
	if name == "" || strings.HasPrefix(name, ".") || filepath.Base(name) != name {
		return fmt.Errorf("%q is not a secret's name: a secret is named by one file name, with no folder in it", name)
	}
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '-' || r == '_') {
			return fmt.Errorf("%q is not a secret's name: it may hold only letters, digits, dots, dashes and underscores", name)
		}
	}
	return nil
}

// quoteForShell makes a path safe to paste into a command.
func quoteForShell(value string) string {
	if value == "" {
		return "''"
	}
	if !strings.ContainsAny(value, " \t\n\"'\\$`*?[]{}()|&;<>#~!") {
		return value
	}
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}
