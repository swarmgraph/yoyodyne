// Package hookbd writes the bd script the harness puts first on the search path
// of every process it launches, and says whether the script is the one it
// would write (docs/designs/bd-inside-the-turn.md, decision 1).
//
// The managed repository's Git hooks folder is .beads/hooks, and bd's part of
// each hook there runs `bd hooks run <hook>` with BD_GIT_HOOK=1. Run by a Git
// command the harness, a developer or a check makes, that is a bd outside the
// harness's turn at the store. The script makes bd's part do nothing in the
// managed repository and hands every other call to the real bd unchanged, so
// the project's own part of a hook, such as the tracker export before a commit,
// still runs, and a repository that is not the managed one, such as one a test
// sets up with hooks of its own, still runs the real bd.
//
// What each of bd 1.1.2's five hooks does, and why skipping it loses nothing the
// harness relies on, is in docs/parts/tracker.md under the known traps.
package hookbd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

const (
	// toolsDirectoryName is the harness's tools folder under its state
	// directory, shared with the harness's own dolt (internal/dolttool).
	toolsDirectoryName = "tools"
	// pathDirectoryName is the folder under it that goes first on the search
	// path. It holds the script and nothing else, so putting it first puts no
	// other program, the harness's dolt among them, ahead of a launched
	// process's own.
	pathDirectoryName = "path"
	scriptName        = "bd"

	gitTimeout = 30 * time.Second
)

// Folder is the folder the script is in, under the state directory.
func Folder(stateRoot string) string {
	return filepath.Join(stateRoot, toolsDirectoryName, pathDirectoryName)
}

// Path is where the script is, under the state directory.
func Path(stateRoot string) string { return filepath.Join(Folder(stateRoot), scriptName) }

// Script is the script's content for the real bd at realBD and the managed
// repository's shared Git folder at sharedGit, both absolute.
//
// The script is plain sh, so it runs wherever a hook does. Where the real bd
// it names is gone, it looks for one past its own folder, so a bd moved since
// the script was written still answers; where there is none, a hook's call
// does nothing, as bd's hook does when no bd is installed.
func Script(realBD, sharedGit string) []byte {
	var script bytes.Buffer
	script.WriteString("#!/bin/sh\n")
	script.WriteString(execution.ToolsFirstMarker + "\n")
	script.WriteString(`# Written by the yoyodyne harness (internal/hookbd) and written again whenever
# it differs, so an edit here does not last. bd's own Git hooks do nothing in
# the managed repository, whose bd calls the harness makes itself, in turn;
# every other call goes to the real bd unchanged.
`)
	fmt.Fprintf(&script, "real=%s\nmanaged=%s\n", shellQuote(realBD), shellQuote(sharedGit))
	script.WriteString(`if [ "$1" = hooks ] && [ "${BD_GIT_HOOK:-}" = 1 ]; then
  here=$(git rev-parse --path-format=absolute --git-common-dir 2>/dev/null) &&
    here=$(cd "$here" 2>/dev/null && pwd -P) &&
    [ "$here" = "$managed" ] && exit 0
fi
if [ ! -x "$real" ]; then
  real=
  own=$(cd "$(dirname "$0")" 2>/dev/null && pwd -P)
  set -f
  saved_ifs=$IFS
  IFS=:
  for directory in $PATH; do
    [ -n "$directory" ] || continue
    [ "$(cd "$directory" 2>/dev/null && pwd -P)" = "$own" ] && continue
    if [ -x "$directory/bd" ] && ! grep -q 'yoyodyne: the bd script' "$directory/bd" 2>/dev/null; then
      real=$directory/bd
      break
    fi
  done
  IFS=$saved_ifs
  set +f
  if [ -z "$real" ]; then
    [ "$1" = hooks ] && [ "${BD_GIT_HOOK:-}" = 1 ] && exit 0
    echo "bd: not found on the search path past $own" >&2
    exit 127
  fi
fi
exec "$real" "$@"
`)
	return script.Bytes()
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

// Want is what the script should say on this machine: the real bd on this
// process's search path, past the script, and the managed repository's shared
// Git folder, asked of Git.
type Want struct {
	RealBD    string
	SharedGit string
}

// Wanted works out the script's two paths for the managed repository: the
// real bd through lookPath, stepping past the script where it stands first, and
// the shared Git folder through runner. A nil lookPath is exec.LookPath and a
// nil runner the operating system's.
func Wanted(ctx context.Context, runner execution.ProcessRunner, lookPath func(string) (string, error), repository string) (Want, error) {
	realBD, err := lookRealBD(lookPath)
	if err != nil {
		return Want{}, err
	}
	sharedGit, err := SharedGitFolder(ctx, runner, repository)
	if err != nil {
		return Want{}, err
	}
	return Want{RealBD: realBD, SharedGit: sharedGit}, nil
}

func lookRealBD(lookPath func(string) (string, error)) (string, error) {
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	found, err := lookPath("bd")
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrNoBD, err)
	}
	// A process started inside one of bd's hooks has the script first; the
	// script stands in front of the real bd and is never it.
	if execution.CarriesToolsFirstMarker(found) {
		real, past := execution.PastToolsFirst("bd")
		if !past {
			return "", fmt.Errorf("%w: the only bd on the search path is the bd script at %s", ErrNoBD, found)
		}
		found = real
	}
	if absolute, err := filepath.Abs(found); err == nil {
		found = absolute
	}
	return found, nil
}

// ErrNoBD is no real bd on the search path: no bd hook can then run bd, so
// there is nothing for the script to keep quiet.
var ErrNoBD = errors.New("bd is not on the search path, so there is no real bd for the script to hand calls to")

// SharedGitFolder is the shared Git folder of the repository at repository,
// with every link resolved, which is how the script compares the folder a hook
// runs in against it.
func SharedGitFolder(ctx context.Context, runner execution.ProcessRunner, repository string) (string, error) {
	if runner == nil {
		runner = execution.OSProcessRunner{}
	}
	result, err := runner.Run(ctx, execution.Command{
		Name:    "git",
		Args:    []string{"-C", repository, "rev-parse", "--path-format=absolute", "--git-common-dir"},
		Env:     execution.GitEnvironment(nil),
		Timeout: gitTimeout,
	}, nil)
	if err != nil {
		return "", fmt.Errorf("ask Git for the shared Git folder of %s: %w", repository, err)
	}
	if result.ExitCode != 0 || result.Status != execution.ProcessSucceeded {
		return "", fmt.Errorf("ask Git for the shared Git folder of %s: %s", repository, strings.TrimSpace(result.Stderr))
	}
	folder := strings.TrimSpace(result.Stdout)
	if resolved, err := filepath.EvalSymlinks(folder); err == nil {
		folder = resolved
	}
	return folder, nil
}

// Written says what Ensure did.
type Written string

const (
	// Unchanged is a script already saying what it should.
	Unchanged Written = "unchanged"
	// Wrote is a script written where there was none, or replacing one that said
	// something else.
	Wrote Written = "wrote"
)

// Ensure writes the script for want into the state directory when the one
// there differs or is missing. Putting its folder first on the search path of
// what this process launches is the caller's (execution.PutToolsFirst).
func Ensure(stateRoot string, want Want) (Written, error) {
	content := Script(want.RealBD, want.SharedGit)
	written := Unchanged
	if current, err := os.ReadFile(Path(stateRoot)); err != nil || !bytes.Equal(current, content) || !executable(Path(stateRoot)) {
		if err := write(stateRoot, content); err != nil {
			return "", err
		}
		written = Wrote
	}
	return written, nil
}

func executable(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o100 != 0
}

func write(stateRoot string, content []byte) error {
	root, err := runstate.PinStateRoot(stateRoot)
	if err != nil {
		return fmt.Errorf("open the state directory: %w", err)
	}
	defer root.Close()
	relative := filepath.Join(toolsDirectoryName, pathDirectoryName)
	if err := root.MakeDirectory(relative, 0o700); err != nil {
		return fmt.Errorf("create the folder for the bd script: %w", err)
	}
	folder, err := root.OpenDirectory(relative)
	if err != nil {
		return fmt.Errorf("open the folder for the bd script: %w", err)
	}
	defer folder.Close()
	if err := folder.Unchanged(); err != nil {
		return err
	}
	if err := folder.WriteFile(scriptName, content, 0o700, false); err != nil {
		return fmt.Errorf("write the bd script: %w", err)
	}
	return errors.Join(folder.Unchanged(), folder.Sync())
}

// State is what Inspect found.
type State string

const (
	// Current is the script saying what it should.
	Current State = "current"
	// Missing is no script.
	Missing State = "missing"
	// Wrong is a script, or another file, that says something else.
	Wrong State = "wrong"
)

// Inspection is what the state directory holds.
type Inspection struct {
	State  State
	Detail string
}

// Inspect says whether the script in the state directory is the one Ensure
// would write for want. It only reads.
func Inspect(stateRoot string, want Want) Inspection {
	path := Path(stateRoot)
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Inspection{State: Missing, Detail: "there is no file at " + path}
	}
	if err != nil {
		return Inspection{State: Wrong, Detail: err.Error()}
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0o100 == 0 {
		return Inspection{State: Wrong, Detail: path + " is not a program file"}
	}
	current, err := os.ReadFile(path)
	if err != nil {
		return Inspection{State: Wrong, Detail: err.Error()}
	}
	if !bytes.Equal(current, Script(want.RealBD, want.SharedGit)) {
		return Inspection{State: Wrong, Detail: fmt.Sprintf("%s is not the script for the real bd at %s and the shared Git folder %s", path, want.RealBD, want.SharedGit)}
	}
	return Inspection{State: Current, Detail: fmt.Sprintf("%s hands calls to %s, and does nothing in bd's hooks in %s", path, want.RealBD, want.SharedGit)}
}
