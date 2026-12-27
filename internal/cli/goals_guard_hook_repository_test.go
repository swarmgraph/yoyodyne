package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// goalsGuardHookPath is the hook an interactive Claude Code session in this
// checkout runs in front of every shell command. It is shell, so nothing in
// `make check` would execute it without these tests.
const goalsGuardHookPath = "../../scripts/goals-guard-hook.sh"

// currentYoyo stands in for a build that has the guard: it answers
// `goals guard` by denying with the tool call it was handed, so a test can see
// both which yoyo answered and that the payload reached it.
const currentYoyo = `#!/bin/sh
case "$1 $2" in
"goals guard") printf '{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"%s answered %s"}}\n' "$WHO" "$(cat | tr -d '"')" ;;
"version ") echo v0.8.0 ;;
"goals --help") echo 'Usage: yoyo goals <list|check|guard> [options]' ;;
*) exit 2 ;;
esac
`

// oldYoyo stands in for a build from before `goals guard`: like v0.1.0 it
// answers anything it does not know with its list of commands and status 2.
const oldYoyo = `#!/bin/sh
if [ "$1" = version ]; then echo v0.1.0; exit 0; fi
echo 'Usage: yoyo <init|run|status> [options]' >&2
exit 2
`

// guardHookCheckout fabricates a checkout holding the hook script, and a
// folder to put on the PATH, and returns both.
func guardHookCheckout(t *testing.T) (checkout, pathDir string) {
	t.Helper()
	root := t.TempDir()
	checkout = filepath.Join(root, "check out")
	pathDir = filepath.Join(root, "on path")
	for _, dir := range []string{filepath.Join(checkout, "scripts"), filepath.Join(checkout, "bin"), pathDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	script, err := os.ReadFile(goalsGuardHookPath)
	if err != nil {
		t.Fatal(err)
	}
	writeExecutable(t, filepath.Join(checkout, "scripts", "goals-guard-hook.sh"), string(script))
	return checkout, pathDir
}

func writeExecutable(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
}

// runGuardHook runs the hook as Claude Code does, with a tool call on stdin and
// only pathDir and the system's own folders on the PATH, and returns the reason
// of the decision it printed.
func runGuardHook(t *testing.T, checkout, pathDir string) string {
	t.Helper()
	hook := exec.Command("/bin/sh", filepath.Join(checkout, "scripts", "goals-guard-hook.sh"))
	hook.Dir = t.TempDir()
	hook.Env = []string{"PATH=" + pathDir + ":/usr/bin:/bin", "TMPDIR=" + t.TempDir(), "WHO=unset"}
	hook.Stdin = strings.NewReader(`{"tool_name":"Bash","tool_input":{"command":"git status"}}`)
	var stderr strings.Builder
	hook.Stderr = &stderr
	stdout, err := hook.Output()
	if err != nil {
		t.Fatalf("the hook exited with %v; it must answer with status 0 whatever it finds\nstdout: %s\nstderr: %s", err, stdout, stderr.String())
	}
	var decision hookDecision
	if err := json.Unmarshal(stdout, &decision); err != nil {
		t.Fatalf("the hook printed %q, which is not a hook decision: %v", stdout, err)
	}
	if decision.Output.Decision != "deny" || decision.Output.EventName != "PreToolUse" {
		t.Fatalf("decision = %+v, want a PreToolUse deny", decision.Output)
	}
	return decision.Output.Reason
}

func TestTheGuardHookPrefersTheCheckoutsOwnYoyo(t *testing.T) {
	t.Parallel()
	checkout, pathDir := guardHookCheckout(t)
	writeExecutable(t, filepath.Join(checkout, "bin", "yoyo"), strings.Replace(currentYoyo, `"$WHO"`, `checkout`, 1))
	writeExecutable(t, filepath.Join(pathDir, "yoyo"), strings.Replace(currentYoyo, `"$WHO"`, `path`, 1))

	reason := runGuardHook(t, checkout, pathDir)
	if !strings.HasPrefix(reason, "checkout answered ") {
		t.Fatalf("reason = %q, want the checkout's own bin/yoyo to have answered", reason)
	}
	if !strings.Contains(reason, "git status") {
		t.Fatalf("reason = %q, want the tool call handed to the guard", reason)
	}
}

func TestTheGuardHookPassesOverAnOldCheckoutYoyoForTheOneOnThePath(t *testing.T) {
	t.Parallel()
	checkout, pathDir := guardHookCheckout(t)
	writeExecutable(t, filepath.Join(checkout, "bin", "yoyo"), oldYoyo)
	writeExecutable(t, filepath.Join(pathDir, "yoyo"), strings.Replace(currentYoyo, `"$WHO"`, `path`, 1))

	if reason := runGuardHook(t, checkout, pathDir); !strings.HasPrefix(reason, "path answered ") {
		t.Fatalf("reason = %q, want the yoyo on the PATH to have answered", reason)
	}
}

func TestTheGuardHookFallsBackToTheYoyoOnThePath(t *testing.T) {
	t.Parallel()
	checkout, pathDir := guardHookCheckout(t)
	writeExecutable(t, filepath.Join(pathDir, "yoyo"), strings.Replace(currentYoyo, `"$WHO"`, `path`, 1))

	if reason := runGuardHook(t, checkout, pathDir); !strings.HasPrefix(reason, "path answered ") {
		t.Fatalf("reason = %q, want the yoyo on the PATH to have answered", reason)
	}
}

func TestTheGuardHookRefusesAndNamesAnOldYoyoOnThePath(t *testing.T) {
	t.Parallel()
	checkout, pathDir := guardHookCheckout(t)
	old := filepath.Join(pathDir, "yoyo")
	writeExecutable(t, old, oldYoyo)

	reason := runGuardHook(t, checkout, pathDir)
	for _, want := range []string{
		"This command was refused because the notes guard could not run.",
		"The yoyo at " + old + " is version v0.1.0, which is too old to run the notes guard",
		"run `make build` in ",
		"remove or rename it",
	} {
		if !strings.Contains(reason, want) {
			t.Errorf("reason = %q\nwant it to contain %q", reason, want)
		}
	}
	if strings.Contains(reason, "Usage:") {
		t.Errorf("reason = %q, want the old build's list of commands left out", reason)
	}
}

func TestTheGuardHookRefusesWhenNoYoyoIsFound(t *testing.T) {
	t.Parallel()
	checkout, pathDir := guardHookCheckout(t)

	reason := runGuardHook(t, checkout, pathDir)
	if !strings.Contains(reason, "No yoyo was found: there is none at ") || !strings.Contains(reason, "and none on the PATH.") {
		t.Fatalf("reason = %q, want it to say no yoyo was found", reason)
	}
	if !strings.Contains(reason, "run `make build` in ") {
		t.Fatalf("reason = %q, want it to say what to do", reason)
	}
}

// TestTheGuardHookRunsTheRealGuard runs the hook against this checkout's own
// build of the guard when one is there, so the hook and the guard are seen to
// agree on the decision's shape and not only the stubs.
func TestTheGuardHookRunsTheRealGuard(t *testing.T) {
	t.Parallel()
	built, err := filepath.Abs("../../bin/yoyo")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(built); err != nil {
		t.Skipf("no build at %s to run the guard with", built)
	}
	checkout, pathDir := guardHookCheckout(t)
	if err := os.Symlink(built, filepath.Join(checkout, "bin", "yoyo")); err != nil {
		t.Fatal(err)
	}
	hook := exec.Command("/bin/sh", filepath.Join(checkout, "scripts", "goals-guard-hook.sh"))
	hook.Env = []string{"PATH=" + pathDir + ":/usr/bin:/bin", "TMPDIR=" + t.TempDir()}
	hook.Stdin = strings.NewReader(`{"tool_name":"Bash","tool_input":{"command":"bd update yoyodyne-x --notes=gone"}}`)
	stdout, err := hook.Output()
	if err != nil {
		t.Fatalf("the hook exited with %v", err)
	}
	if !strings.Contains(string(stdout), `"permissionDecision":"deny"`) || !strings.Contains(string(stdout), "append-only") {
		t.Fatalf("the hook printed %q, want the guard's refusal of a notes replacement", stdout)
	}

	hook = exec.Command("/bin/sh", filepath.Join(checkout, "scripts", "goals-guard-hook.sh"))
	hook.Env = []string{"PATH=" + pathDir + ":/usr/bin:/bin", "TMPDIR=" + t.TempDir()}
	hook.Stdin = strings.NewReader(`{"tool_name":"Bash","tool_input":{"command":"git status"}}`)
	stdout, err = hook.Output()
	if err != nil || len(stdout) != 0 {
		t.Fatalf("the hook printed %q (%v) for an ordinary command, want nothing and status 0", stdout, err)
	}
}

// guardHookRepository fabricates a Git repository whose primary checkout and
// one linked worktree of it each hold the hook script, and a folder to put on
// the PATH, and returns the three. Neither checkout has a bin/yoyo until a test
// writes one, as a worktree the harness has just cut has none.
func guardHookRepository(t *testing.T) (primary, linked, pathDir string) {
	t.Helper()
	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed, so no linked worktree can be made")
	}
	root := t.TempDir()
	primary = filepath.Join(root, "primary checkout")
	linked = filepath.Join(root, "linked worktree")
	pathDir = filepath.Join(root, "on path")
	for _, dir := range []string{primary, pathDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	git := func(dir string, args ...string) {
		t.Helper()
		// Automatic maintenance is off because the commit below would otherwise
		// start it in the background, and its worktree prune can remove the
		// folder `worktree add` has just made before Git writes into it.
		command := exec.Command(gitPath, append([]string{"-c", "user.name=test", "-c", "user.email=test@example.invalid", "-c", "init.defaultBranch=main", "-c", "maintenance.auto=false", "-c", "gc.auto=0"}, args...)...)
		command.Dir = dir
		command.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + root, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null"}
		if out, err := command.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git(primary, "init", "-q")
	git(primary, "commit", "-q", "--allow-empty", "-m", "start")
	git(primary, "worktree", "add", "-q", "--detach", linked)

	script, err := os.ReadFile(goalsGuardHookPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, checkout := range []string{primary, linked} {
		for _, dir := range []string{filepath.Join(checkout, "scripts"), filepath.Join(checkout, "bin")} {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		writeExecutable(t, filepath.Join(checkout, "scripts", "goals-guard-hook.sh"), string(script))
	}
	// The hook resolves links in the paths it names, and a temporary folder on
	// macOS is reached through one.
	if primary, err = filepath.EvalSymlinks(primary); err != nil {
		t.Fatal(err)
	}
	if linked, err = filepath.EvalSymlinks(linked); err != nil {
		t.Fatal(err)
	}
	return primary, linked, pathDir
}

func stubYoyo(who string) string {
	return strings.Replace(currentYoyo, `"$WHO"`, who, 1)
}

// A worktree the harness has just cut has no build of its own, and a developer
// run's PATH may hold no yoyo, so the primary checkout's build is the one that
// answers rather than every command being refused.
func TestTheGuardHookInALinkedWorktreeWithNoBuildUsesThePrimaryCheckoutsYoyo(t *testing.T) {
	t.Parallel()
	primary, linked, pathDir := guardHookRepository(t)
	writeExecutable(t, filepath.Join(primary, "bin", "yoyo"), stubYoyo("primary"))

	reason := runGuardHook(t, linked, pathDir)
	if !strings.HasPrefix(reason, "primary answered ") || !strings.Contains(reason, "git status") {
		t.Fatalf("reason = %q, want the primary checkout's bin/yoyo to have been handed the tool call", reason)
	}
}

func TestTheGuardHookInALinkedWorktreeAsksThePrimaryCheckoutBeforeThePath(t *testing.T) {
	t.Parallel()
	primary, linked, pathDir := guardHookRepository(t)
	writeExecutable(t, filepath.Join(primary, "bin", "yoyo"), stubYoyo("primary"))
	writeExecutable(t, filepath.Join(pathDir, "yoyo"), stubYoyo("path"))

	if reason := runGuardHook(t, linked, pathDir); !strings.HasPrefix(reason, "primary answered ") {
		t.Fatalf("reason = %q, want the primary checkout's bin/yoyo ahead of the one on the PATH", reason)
	}
}

func TestTheGuardHookInALinkedWorktreePrefersItsOwnBuild(t *testing.T) {
	t.Parallel()
	primary, linked, pathDir := guardHookRepository(t)
	writeExecutable(t, filepath.Join(primary, "bin", "yoyo"), stubYoyo("primary"))
	writeExecutable(t, filepath.Join(linked, "bin", "yoyo"), stubYoyo("linked"))

	if reason := runGuardHook(t, linked, pathDir); !strings.HasPrefix(reason, "linked answered ") {
		t.Fatalf("reason = %q, want the worktree's own bin/yoyo to have answered", reason)
	}
}

func TestTheGuardHookInALinkedWorktreePassesOverAnOldPrimaryBuild(t *testing.T) {
	t.Parallel()
	primary, linked, pathDir := guardHookRepository(t)
	writeExecutable(t, filepath.Join(primary, "bin", "yoyo"), oldYoyo)
	writeExecutable(t, filepath.Join(pathDir, "yoyo"), stubYoyo("path"))

	if reason := runGuardHook(t, linked, pathDir); !strings.HasPrefix(reason, "path answered ") {
		t.Fatalf("reason = %q, want the yoyo on the PATH once the primary checkout's is too old", reason)
	}
}

// With no yoyo anywhere, every command is still refused, and the refusal names
// each place it looked and says where to build one.
func TestTheGuardHookInALinkedWorktreeWithNoYoyoAnywhereRefuses(t *testing.T) {
	t.Parallel()
	primary, linked, pathDir := guardHookRepository(t)

	reason := runGuardHook(t, linked, pathDir)
	for _, want := range []string{
		"This command was refused because the notes guard could not run.",
		"No yoyo was found: there is none at " + filepath.Join(linked, "bin", "yoyo"),
		"none at " + filepath.Join(primary, "bin", "yoyo") + " in the checkout this worktree belongs to, and none on the PATH.",
		"run `make build` in " + primary + " from a terminal outside this session",
	} {
		if !strings.Contains(reason, want) {
			t.Errorf("reason = %q\nwant it to contain %q", reason, want)
		}
	}
}

// The primary checkout itself is not a linked worktree: its own build answers,
// and the PATH is not asked.
func TestTheGuardHookInThePrimaryCheckoutUsesItsOwnYoyo(t *testing.T) {
	t.Parallel()
	primary, _, pathDir := guardHookRepository(t)
	writeExecutable(t, filepath.Join(primary, "bin", "yoyo"), stubYoyo("primary"))
	writeExecutable(t, filepath.Join(pathDir, "yoyo"), stubYoyo("path"))

	if reason := runGuardHook(t, primary, pathDir); !strings.HasPrefix(reason, "primary answered ") {
		t.Fatalf("reason = %q, want the primary checkout's own bin/yoyo to have answered", reason)
	}
}

func TestTheGuardHookInThePrimaryCheckoutWithNoYoyoNamesOnlyItsOwnBuild(t *testing.T) {
	t.Parallel()
	primary, _, pathDir := guardHookRepository(t)

	reason := runGuardHook(t, primary, pathDir)
	if !strings.Contains(reason, "No yoyo was found: there is none at "+filepath.Join(primary, "bin", "yoyo")+", and none on the PATH.") {
		t.Fatalf("reason = %q, want it to name the checkout's own build and the PATH only", reason)
	}
}
