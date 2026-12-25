package execution

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
)

// The folder put first on the search path of every process the harness
// launches, and the tracker client's way past it
// (docs/designs/bd-inside-the-turn.md, decision 1).
//
// The folder holds one program, a script named bd that the supervisor writes
// (internal/hookbd). When bd's own Git hooks run it in the managed repository it
// does nothing, so a commit, a `git worktree add` or a merge made by the
// harness, by a developer, or by a check never runs bd outside the harness's
// turn at the store. Everything else it hands to the real bd unchanged.
//
// The folder is named once per process, by whatever resolved the state root
// (PutToolsFirst), and is put first only once the script is in it, so a
// machine where no supervisor has written it launches exactly as before.

// ToolsFirstMarker is a line the script carries, by which a bd on a search path
// is told to be the script rather than the tracker's own program. The tracker
// client steps past any file carrying it (PastToolsFirst), so a harness process
// started inside a hook, whose search path the hook gave the script first, still
// reaches the real bd.
const ToolsFirstMarker = "# yoyodyne: the bd script first on the search path"

// toolsFirst is the folder this process puts first, or empty for none.
var toolsFirst atomic.Pointer[string]

// PutToolsFirst names the folder every process this one launches is given first
// on its search path. A folder with no bd in it is not put first, and an empty
// folder clears the setting. It is safe to call more than once: the last call
// stands.
func PutToolsFirst(folder string) {
	if folder == "" {
		toolsFirst.Store(nil)
		return
	}
	if info, err := os.Stat(filepath.Join(folder, "bd")); err != nil || !info.Mode().IsRegular() {
		toolsFirst.Store(nil)
		return
	}
	toolsFirst.Store(&folder)
}

// ToolsFirstFolder is the folder PutToolsFirst named, or empty for none.
func ToolsFirstFolder() string {
	if folder := toolsFirst.Load(); folder != nil {
		return *folder
	}
	return ""
}

// WithToolsFirst returns environment with the tools folder first on its PATH,
// once and only once: an entry for the folder further along is taken out, so a
// harness process launched by a harness process does not grow a copy per
// generation. With no folder named it returns environment unchanged. A nil
// environment starts from this process's own.
func WithToolsFirst(environment []string) []string {
	folder := ToolsFirstFolder()
	if folder == "" {
		return environment
	}
	if environment == nil {
		environment = os.Environ()
	}
	out := make([]string, 0, len(environment)+1)
	found := false
	for _, entry := range environment {
		name, value, named := strings.Cut(entry, "=")
		if !named || name != "PATH" {
			out = append(out, entry)
			continue
		}
		if found {
			// A second PATH entry is left out rather than kept below the first:
			// which of two a process reads is the operating system's to decide.
			continue
		}
		found = true
		out = append(out, "PATH="+pathWithFirst(folder, value))
	}
	if !found {
		out = append(out, "PATH="+folder)
	}
	return out
}

func pathWithFirst(folder, path string) string {
	kept := []string{folder}
	for _, entry := range filepath.SplitList(path) {
		if entry == "" || filepath.Clean(entry) == filepath.Clean(folder) {
			continue
		}
		kept = append(kept, entry)
	}
	return strings.Join(kept, string(filepath.ListSeparator))
}

// PastToolsFirst finds name on this process's search path stepping past the
// tools folder and past any file carrying ToolsFirstMarker. It reports false
// where nothing needed stepping past -- where the first match on the search path
// is already the real program, or nothing matches -- so a caller keeps resolving
// the program by name exactly as it always has.
func PastToolsFirst(name string) (string, bool) {
	return pastToolsFirstOn(os.Getenv("PATH"), name)
}

func pastToolsFirstOn(path, name string) (string, bool) {
	folder := ToolsFirstFolder()
	skipped := false
	for _, directory := range filepath.SplitList(path) {
		if directory == "" {
			continue
		}
		candidate := filepath.Join(directory, name)
		if !executableFile(candidate) {
			continue
		}
		if (folder != "" && filepath.Clean(directory) == filepath.Clean(folder)) || CarriesToolsFirstMarker(candidate) {
			skipped = true
			continue
		}
		if !skipped {
			return "", false
		}
		if absolute, err := filepath.Abs(candidate); err == nil {
			candidate = absolute
		}
		return candidate, true
	}
	return "", false
}

func executableFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
}

// CarriesToolsFirstMarker reports whether the file at path opens with the
// script's marker in its first few lines. A file that cannot be read is not the
// script.
func CarriesToolsFirstMarker(path string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	head := make([]byte, 512)
	read, err := io.ReadFull(file, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return false
	}
	return bytes.Contains(head[:read], []byte(ToolsFirstMarker))
}
