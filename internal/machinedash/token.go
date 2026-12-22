package machinedash

// The one dashboard's shared token, made at each start and published to
// director-dashboard/token under the machine's services folder, which every
// session the harness starts is refused
// (docs/decisions/developer-runs-and-local-services.md). It is held to the
// file rules the dashboard design sets for a factory's generated token: the
// folders mode 0700 and the file 0600, this user's, never followed through a
// link, refused rather than repaired, and written to a new file renamed over
// the old one so a reader never sees half a token. A clean stop removes the
// file it wrote and never one a later start wrote over it.

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/repowrite"
)

// TokenFolder is the one dashboard's folder under the services folder, and
// TokenFileName its token's file in it.
const (
	TokenFolder   = "director-dashboard"
	TokenFileName = "token"
)

// tokenBytes is how much randomness a token carries.
const tokenBytes = 32

// ErrNoToken is a token file that is not there: no one dashboard has published
// one, or the one that did stopped cleanly.
var ErrNoToken = errors.New("no one dashboard's token is published")

// TokenPath is the token's file under the machine home. It is the path, never
// the value.
func TokenPath(home string) string {
	return filepath.Join(home, execution.ServicesDirectoryName, TokenFolder, TokenFileName)
}

// NewToken is a fresh token, tokenBytes of randomness written as hex.
func NewToken() (string, error) {
	raw := make([]byte, tokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("make the one dashboard's token: %w", err)
	}
	return hex.EncodeToString(raw), nil
}

// Receipt is the file a publication wrote, so a stop removes that file only.
type Receipt struct {
	home string
	info fs.FileInfo
}

// safe is the check every folder and file of the token is held to.
func safe(info fs.FileInfo, directory bool) error {
	switch {
	case info.Mode()&fs.ModeSymlink != 0:
		return errors.New("is a symbolic link, which is refused rather than followed")
	case directory && !info.IsDir():
		return errors.New("is not a directory")
	case !directory && !info.Mode().IsRegular():
		return errors.New("is not a regular file")
	case !ownedByThisUser(info):
		return errors.New("is owned by another user")
	case info.Mode().Perm()&0o077 != 0:
		return fmt.Errorf("has mode %#o, readable beyond its owner; it is refused rather than repaired", info.Mode().Perm())
	}
	return nil
}

// folder pins the token's folder, creating it and the services folder with
// mode 0700 where create is set, and checking each one that is there.
func folder(home string, create bool) (*repowrite.PinnedRoot, error) {
	// The home itself may sit below a link, such as a temporary folder on
	// macOS, so it is resolved once, as the state root is
	// (internal/runstate/confinedroot.go); nothing below it is followed.
	resolved, err := filepath.EvalSymlinks(home)
	if err != nil {
		return nil, err
	}
	root, err := repowrite.OpenPinnedRoot(resolved)
	if err != nil {
		return nil, err
	}
	for _, name := range []string{execution.ServicesDirectoryName, TokenFolder} {
		info, err := root.Lstat(name)
		if errors.Is(err, fs.ErrNotExist) && create {
			if err = root.MakeDirectory(name, 0o700); err == nil {
				info, err = root.Lstat(name)
			}
		}
		if err == nil {
			err = safe(info, true)
			if err != nil {
				err = fmt.Errorf("the folder %s %w", filepath.Join(root.Path(), name), err)
			}
		}
		if err != nil {
			root.Close()
			return nil, err
		}
		child, err := root.OpenDirectory(name)
		root.Close()
		if err != nil {
			return nil, err
		}
		root = child
	}
	return root, nil
}

// PublishToken writes the token into its file under the machine home.
func PublishToken(home, token string) (Receipt, error) {
	if strings.TrimSpace(token) == "" || strings.ContainsAny(token, "\r\n") {
		return Receipt{}, errors.New("a token is one line, and this is not")
	}
	path := TokenPath(home)
	directory, err := folder(home, true)
	if err != nil {
		return Receipt{}, err
	}
	defer directory.Close()
	if info, err := directory.Lstat(TokenFileName); err == nil {
		if err := safe(info, false); err != nil {
			return Receipt{}, fmt.Errorf("the token file %s %w", path, err)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return Receipt{}, fmt.Errorf("look at the token file %s: %w", path, err)
	}
	if err := directory.WriteFile(TokenFileName, []byte(token+"\n"), 0o600, false); err != nil {
		return Receipt{}, fmt.Errorf("write the token file %s: %w", path, err)
	}
	if err := directory.Sync(); err != nil {
		return Receipt{}, fmt.Errorf("flush the folder of %s: %w", path, err)
	}
	info, err := directory.Lstat(TokenFileName)
	if err == nil {
		err = safe(info, false)
	}
	if err != nil {
		return Receipt{}, fmt.Errorf("the token file %s just written: %w", path, err)
	}
	return Receipt{home: home, info: info}, nil
}

// ReadToken reads the published token, under the same checks as the write.
func ReadToken(home string) (string, error) {
	path := TokenPath(home)
	directory, err := folder(home, false)
	if errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("%w at %s", ErrNoToken, path)
	}
	if err != nil {
		return "", err
	}
	defer directory.Close()
	info, err := directory.Lstat(TokenFileName)
	if errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("%w at %s", ErrNoToken, path)
	}
	if err == nil {
		err = safe(info, false)
	}
	if err != nil {
		return "", fmt.Errorf("the token file %s: %w", path, err)
	}
	content, err := directory.ReadFile(TokenFileName)
	if err != nil {
		return "", fmt.Errorf("read the token file %s: %w", path, err)
	}
	token := strings.TrimSpace(string(content))
	if token == "" {
		return "", fmt.Errorf("%w: the token file %s is empty", ErrNoToken, path)
	}
	return token, nil
}

// Withdraw removes the token file the publication wrote, and leaves alone a
// file a later start published over it.
func (r Receipt) Withdraw() error {
	if r.info == nil {
		return nil
	}
	directory, err := folder(r.home, false)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer directory.Close()
	current, err := directory.Lstat(TokenFileName)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !os.SameFile(current, r.info) {
		return nil
	}
	if err := directory.Remove(TokenFileName); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return directory.Sync()
}
