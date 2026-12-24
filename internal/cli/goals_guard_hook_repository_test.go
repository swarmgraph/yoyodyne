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
