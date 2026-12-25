package hookbd

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// hookNames are bd 1.1.2's five hooks.
var hookNames = []string{"pre-commit", "prepare-commit-msg", "post-merge", "post-checkout", "pre-push"}

// standInBD is the real bd for these tests: it appends its arguments to the
// marker file, so a hook that reached it leaves a line behind.
const standInBD = `#!/bin/sh
printf '%s\n' "$*" >> "$HOOKBD_MARKER"
`

// hookShim is the part of a hook bd installs, cut to what decides who runs:
// bd found on the search path, run with BD_GIT_HOOK=1. A hook may also start a
// harness process, as the tracker export step before a commit starts `yoyo
// tracker export`; HOOKBD_HARNESS names one for the test that needs it.
const hookShim = `#!/bin/sh
if command -v bd >/dev/null 2>&1; then
  export BD_GIT_HOOK=1
  bd hooks run %s "$@" || exit $?
fi
if [ -n "${HOOKBD_HARNESS:-}" ]; then
  "$HOOKBD_HARNESS" -test.run=TestHarnessProcessStartedInAHook || exit 1
fi
`

type fixture struct {
	marker   string
	hooks    string
	path     string
	stateDir string
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	base := t.TempDir()
	f := fixture{marker: filepath.Join(base, "marker"), hooks: filepath.Join(base, "hooks"), stateDir: filepath.Join(base, "state")}
	bin := filepath.Join(base, "bin")
	for _, directory := range []string{f.hooks, bin, f.stateDir} {
		if err := os.MkdirAll(directory, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	writeExecutable(t, func() error {
		return os.WriteFile(filepath.Join(bin, "bd"), []byte(standInBD), 0o700)
	})
	for _, hook := range hookNames {
		writeExecutable(t, func() error {
			return os.WriteFile(filepath.Join(f.hooks, hook), []byte(strings.Replace(hookShim, "%s", hook, 1)), 0o700)
		})
	}
	// The script's folder first, the real bd after it, and the rest of this
	// machine's search path for Git and the shell's own tools.
	f.path = strings.Join([]string{Folder(f.stateDir), bin, os.Getenv("PATH")}, string(filepath.ListSeparator))
	return f
}

// repository makes a repository whose hooks are the fixture's, as the managed
// repository's are .beads/hooks, with one commit on main.
func (f fixture) repository(t *testing.T, name string) string {
	t.Helper()
	directory := filepath.Join(filepath.Dir(f.hooks), name)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	f.git(t, directory, "init", "-q", "-b", "main")
	f.git(t, directory, "config", "core.hooksPath", f.hooks)
	f.commit(t, directory, "first")
	return directory
}

func (f fixture) environment(extra ...string) []string {
	environment := []string{"PATH=" + f.path, "HOME=" + filepath.Dir(f.hooks), "HOOKBD_MARKER=" + f.marker,
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com", "GIT_CONFIG_NOSYSTEM=1"}
	return append(environment, extra...)
}

func (f fixture) git(t *testing.T, directory string, args ...string) {
	t.Helper()
	f.gitWith(t, directory, nil, args...)
}

func (f fixture) gitWith(t *testing.T, directory string, extra []string, args ...string) {
	t.Helper()
	command := exec.Command("git", args...)
	command.Dir = directory
	command.Env = f.environment(extra...)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, output)
	}
}

// writeExecutable writes a program the test will run, holding off every fork
// in this test binary until the file is written and closed.
//
// Linux refuses to start a program while any process holds it open for
// writing, with "text file busy". Every file this process opens is
// close-on-exec, but a process another parallel test forks while the file is
// open still holds a copy of it until that process starts its own program, so
// a test that runs what it has just written could be refused through no fault
// of its own, and more often the busier the machine is. syscall.ForkLock is
// what the standard library holds for writing across every fork, so holding it
// for reading while the file is open means no process that holds it can exist
// once the write returns. write must start no process itself.
func writeExecutable(t *testing.T, write func() error) {
	t.Helper()
	syscall.ForkLock.RLock()
	err := write()
	syscall.ForkLock.RUnlock()
	if err != nil {
		t.Fatal(err)
	}
}

// ensure writes the script for want, as Ensure does, under writeExecutable.
func (f fixture) ensure(t *testing.T, want Want) Written {
	t.Helper()
	var written Written
	writeExecutable(t, func() (err error) {
		written, err = Ensure(f.stateDir, want)
		return err
	})
	return written
}

// runScript runs the script the fixture's state folder holds, in directory,
// with its arguments.
func (f fixture) runScript(directory string, extra []string, args ...string) ([]byte, error) {
	command := exec.Command(Path(f.stateDir), args...)
	command.Dir = directory
	command.Env = f.environment(extra...)
	return command.CombinedOutput()
}

func (f fixture) commit(t *testing.T, directory, file string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(directory, file), []byte(file+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f.git(t, directory, "add", file)
	f.git(t, directory, "commit", "-q", "-m", file)
}

func (f fixture) writeScriptFor(t *testing.T, managed string) {
	t.Helper()
	want, err := Wanted(context.Background(), nil, func(string) (string, error) {
		return filepath.Join(filepath.Dir(f.hooks), "bin", "bd"), nil
	}, managed)
	if err != nil {
		t.Fatal(err)
	}
	if written := f.ensure(t, want); written != Wrote {
		t.Fatalf("Ensure() = %q, want it written", written)
	}
	if written := f.ensure(t, want); written != Unchanged {
		t.Fatalf("second Ensure() = %q, want it left as it was", written)
	}
	if found := Inspect(f.stateDir, want); found.State != Current {
		t.Fatalf("Inspect() = %+v, want current", found)
	}
	// The repository's first commit was made before the script existed, and
	// its hooks reached the real bd; what follows starts from nothing.
	if err := os.Remove(f.marker); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

func (f fixture) reached(t *testing.T) string {
	t.Helper()
	content, err := os.ReadFile(f.marker)
	if os.IsNotExist(err) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

// TestBDHooksDoNothingInTheManagedRepository is decision 1's promise: a
// commit, a worktree, and a merge in the managed repository, and a commit in a
// worktree of it, leave nothing from bd's hooks; the same in another repository
// reaches the real bd.
func TestBDHooksDoNothingInTheManagedRepository(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	managed := f.repository(t, "managed")
	f.writeScriptFor(t, managed)

	f.commit(t, managed, "second")
	worktree := filepath.Join(filepath.Dir(f.hooks), "managed-worktree")
	f.git(t, managed, "worktree", "add", "-q", "-b", "side", worktree)
	f.commit(t, worktree, "on-the-side")
	f.git(t, managed, "merge", "-q", "--no-ff", "-m", "merge side", "side")
	if got := f.reached(t); got != "" {
		t.Fatalf("bd's hooks in the managed repository reached the real bd:\n%s", got)
	}

	other := f.repository(t, "other")
	f.commit(t, other, "second")
	f.git(t, other, "checkout", "-q", "-b", "side")
	f.commit(t, other, "on-the-side")
	f.git(t, other, "checkout", "-q", "main")
	f.git(t, other, "merge", "-q", "--no-ff", "-m", "merge side", "side")
	got := f.reached(t)
	for _, want := range []string{"hooks run pre-commit", "hooks run prepare-commit-msg", "hooks run post-checkout", "hooks run post-merge"} {
		if !strings.Contains(got, want) {
			t.Fatalf("bd's hooks in another repository did not reach the real bd with %q; it saw:\n%s", want, got)
		}
	}
}

// TestTheScriptHandsEveryOtherCallToTheRealBD: a call that is not a hook's, in
// the managed repository itself, reaches the real bd with its arguments.
func TestTheScriptHandsEveryOtherCallToTheRealBD(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	managed := f.repository(t, "managed")
	f.writeScriptFor(t, managed)

	for _, call := range [][]string{{"list", "--json"}, {"hooks", "list"}} {
		if output, err := f.runScript(managed, nil, call...); err != nil {
			t.Fatalf("bd %v through the script: %v\n%s", call, err, output)
		}
	}
	if got := f.reached(t); got != "list --json\nhooks list\n" {
		t.Fatalf("the real bd saw %q, want both calls passed on unchanged", got)
	}
}

// TestAHarnessProcessStartedInsideAHookReachesTheRealBD: a harness process a
// hook starts, as the hook before a commit starts `yoyo tracker export`, has the
// script first on its search path, and its bd still reaches the real bd.
func TestAHarnessProcessStartedInsideAHookReachesTheRealBD(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	managed := f.repository(t, "managed")
	f.writeScriptFor(t, managed)

	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(managed, "third"), []byte("third\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f.git(t, managed, "add", "third")
	f.gitWith(t, managed, []string{"HOOKBD_HARNESS=" + binary, "HOOKBD_INSIDE_HOOK=1"}, "commit", "-q", "-m", "third")
	got := f.reached(t)
	if strings.Contains(got, "hooks run") || !strings.Contains(got, "version from inside a hook") {
		t.Fatalf("the real bd saw %q, want only the harness process's own call", got)
	}
}

// TestHarnessProcessStartedInAHook is the harness process the hook above
// starts: it runs bd by name, as the tracker client does.
func TestHarnessProcessStartedInAHook(t *testing.T) {
	if os.Getenv("HOOKBD_INSIDE_HOOK") != "1" {
		t.Skip("run only inside the hook of TestAHarnessProcessStartedInsideAHookReachesTheRealBD")
	}
	result, err := (execution.OSProcessRunner{}).Run(context.Background(), execution.Command{
		Name: "bd",
		Args: []string{"version", "from", "inside", "a", "hook"},
		Env:  os.Environ(),
	}, nil)
	if err != nil || result.ExitCode != 0 {
		t.Fatalf("bd from inside a hook: %v, %+v", err, result)
	}
}

// TestTheScriptFindsBDPastItselfOnceTheOneItNamesIsGone: a bd moved since the
// script was written is still reached, and a hook with no bd anywhere does
// nothing rather than failing the Git command.
func TestTheScriptFindsBDPastItselfOnceTheOneItNamesIsGone(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	other := f.repository(t, "other")
	f.ensure(t, Want{RealBD: filepath.Join(filepath.Dir(f.hooks), "gone", "bd"), SharedGit: "/nonexistent/.git"})
	if err := os.Remove(f.marker); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if output, err := f.runScript(other, nil, "show", "x"); err != nil {
		t.Fatalf("bd through a script naming a bd that is gone: %v\n%s", err, output)
	}
	if got := f.reached(t); got != "show x\n" {
		t.Fatalf("the real bd saw %q, want the call passed on", got)
	}
	if err := os.Remove(filepath.Join(filepath.Dir(f.hooks), "bin", "bd")); err != nil {
		t.Fatal(err)
	}
	if output, err := f.runScript(other, []string{"BD_GIT_HOOK=1"}, "hooks", "run", "pre-commit"); err != nil {
		t.Fatalf("a hook with no bd anywhere: %v\n%s", err, output)
	}
}

// TestInspectSaysMissingAndWrong holds the two answers the doctor reports.
func TestInspectSaysMissingAndWrong(t *testing.T) {
	t.Parallel()
	state := t.TempDir()
	want := Want{RealBD: "/usr/local/bin/bd", SharedGit: "/repo/.git"}
	if found := Inspect(state, want); found.State != Missing {
		t.Fatalf("Inspect() of nothing = %+v, want missing", found)
	}
	if _, err := Ensure(state, Want{RealBD: "/elsewhere/bd", SharedGit: "/repo/.git"}); err != nil {
		t.Fatal(err)
	}
	if found := Inspect(state, want); found.State != Wrong {
		t.Fatalf("Inspect() of another script = %+v, want wrong", found)
	}
	if _, err := Ensure(state, want); err != nil {
		t.Fatal(err)
	}
	if found := Inspect(state, want); found.State != Current {
		t.Fatalf("Inspect() after Ensure = %+v, want current", found)
	}
}
