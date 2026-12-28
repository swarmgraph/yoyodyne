package checks

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/repowrite"
)

// Each declared check's own temporary folder (docs/designs/low-disk-space.md,
// section 5). A check killed by its time limit or by a restart leaves behind
// whatever its build tool put in TMPDIR, so every check the runner starts is
// given TMPDIR set to a new empty folder of its own, made just before it starts
// and removed as soon as it ends, whichever way it ends. Whatever any tool left
// there goes with it, whatever the language.
//
// The folder is CheckTemporaryFolder/<the first CheckFolderIDLength characters
// of the run or check record id> in the harness's temporary folder, not under
// the state directory: on macOS a socket file's path may not be longer than 104
// characters, and the state directory's path leaves a test no room for one.
// Where that name is already taken, by a folder a killed check left or by a
// check of another factory on this machine whose id begins the same way, the
// check is given the name with a random suffix instead, so no check is ever
// handed a folder another may be using. The maintenance pass reads the id back
// from the first CheckFolderIDLength characters either way
// (internal/maintain, checktemp.go), and clears what a check could not.
//
// Every write goes through the pinned temporary folder, so nothing outside it
// is created or removed; a link inside the check's folder is removed as a link
// and what it points at is left.

// CheckTemporaryFolder is the folder in the harness's temporary folder that
// holds every check's own temporary folder.
const CheckTemporaryFolder = "yoyodyne"

// CheckFolderIDLength is how many characters of the run or check record id a
// check's temporary folder is named with.
const CheckFolderIDLength = 12

// CheckFolderID is the part of a run or check record id a check's temporary
// folder is named with: its first CheckFolderIDLength characters, with anything
// but a letter, a digit, a dot, a dash or an underscore read as a dash so the
// name is one path component.
func CheckFolderID(id string) string {
	id = strings.TrimSpace(id)
	if len(id) > CheckFolderIDLength {
		id = id[:CheckFolderIDLength]
	}
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
			return r
		}
		return '-'
	}, id)
}

// HarnessTemporaryFolder is the harness's temporary folder with its links
// resolved: override where it is set, which a test names, and the system's
// otherwise.
func HarnessTemporaryFolder(override string) (string, error) {
	folder := strings.TrimSpace(override)
	if folder == "" {
		folder = os.TempDir()
	}
	resolved, err := filepath.EvalSymlinks(folder)
	if err != nil {
		return "", fmt.Errorf("find the harness's temporary folder: %w", err)
	}
	return resolved, nil
}

// checkTemporary is one check's own temporary folder while the check runs.
type checkTemporary struct {
	parent *repowrite.PinnedRoot
	name   string
	path   string
}

// makeCheckTemporary makes a new empty folder for one check of the run or check
// record id, under CheckTemporaryFolder in the temporary folder root names.
func makeCheckTemporary(temporaryRoot, id string) (*checkTemporary, error) {
	base := CheckFolderID(id)
	if base == "" {
		return nil, errors.New("a check's temporary folder needs a run or check record id to be named with")
	}
	temporary, err := HarnessTemporaryFolder(temporaryRoot)
	if err != nil {
		return nil, err
	}
	root, err := repowrite.OpenPinnedRoot(temporary)
	if err != nil {
		return nil, fmt.Errorf("open the harness's temporary folder %s: %w", temporary, err)
	}
	defer root.Close()
	if err := root.MakeDirectory(CheckTemporaryFolder, 0o700); err != nil {
		return nil, fmt.Errorf("make %s in the harness's temporary folder %s: %w", CheckTemporaryFolder, temporary, err)
	}
	// OpenDirectory refuses a link, so the folder every check's own is made in
	// is the one in the temporary folder and not somewhere a link names.
	parent, err := root.OpenDirectory(CheckTemporaryFolder)
	if err != nil {
		return nil, fmt.Errorf("open %s in the harness's temporary folder %s: %w", CheckTemporaryFolder, temporary, err)
	}
	name := base
	for attempt := 0; ; attempt++ {
		created, err := parent.CreateDirectory(name)
		if err == nil {
			created.Close()
			return &checkTemporary{parent: parent, name: name, path: filepath.Join(temporary, CheckTemporaryFolder, name)}, nil
		}
		if !errors.Is(err, fs.ErrExist) || attempt >= 3 {
			parent.Close()
			return nil, fmt.Errorf("make a temporary folder for a check of %s: %w", id, err)
		}
		suffix := make([]byte, 4)
		if _, err := rand.Read(suffix); err != nil {
			parent.Close()
			return nil, err
		}
		name = base + "-" + hex.EncodeToString(suffix)
	}
}

// remove removes the folder and everything in it, a link as a link, and lets
// go of the temporary folder.
func (t *checkTemporary) remove() error {
	if t == nil || t.parent == nil {
		return nil
	}
	err := t.parent.RemoveAll(t.name)
	t.parent.Close()
	t.parent = nil
	if err != nil {
		return fmt.Errorf("remove the check's temporary folder %s: %w", t.path, err)
	}
	return nil
}

// MakeTemporaryFolder makes a new empty folder for work the harness does itself
// under id, where each check's own is made and under the same rules, and returns
// its path and what removes it.
func MakeTemporaryFolder(temporaryRoot, id string) (string, func() error, error) {
	made, err := makeCheckTemporary(temporaryRoot, id)
	if err != nil {
		return "", nil, err
	}
	return made.path, made.remove, nil
}

// withTemporary is environment with TMPDIR naming folder in place of whatever
// TMPDIR the allowlist carried through from the harness's own.
func withTemporary(environment []string, folder string) []string {
	out := make([]string, 0, len(environment)+1)
	for _, entry := range environment {
		if !strings.HasPrefix(entry, "TMPDIR=") {
			out = append(out, entry)
		}
	}
	return append(out, "TMPDIR="+folder)
}

// setsTemporary reports whether an environment names TMPDIR, which a request
// does where its check runs under a developer session's restrictions and has to
// write where that session may.
func setsTemporary(environment []string) bool {
	for _, entry := range environment {
		if strings.HasPrefix(entry, "TMPDIR=") {
			return true
		}
	}
	return false
}
