package claudecode

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/budget"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// longFlag matches an option as the CLI's own help lists it, which is how the
// set of flags it knows is read rather than written down here a second time.
var longFlag = regexp.MustCompile(`--[A-Za-z0-9][A-Za-z0-9-]*`)

// Every flag this backend passes has to be one the installed CLI knows, and a
// test driving a fake process cannot tell a correct flag from a misspelled one.
// An unknown option is not ignored: Claude Code refuses the whole invocation
// before it reaches the provider, so a flag wrong here -- or right but newer
// than the installed CLI -- fails every invocation of every role that receives
// it. For the flags on the read-only branch that is the reviewer, the product
// manager, the architect, and the development manager at once, and the first
// evidence of it would be a day of runs that cannot be reviewed.
//
// The arguments come from the backend rather than from a list repeated here, so
// a flag added later is covered without anybody remembering to cover it. Unlike
// the conformance run above this costs nothing -- `--help` makes no provider
// call and needs no account -- so it is gated on the CLI being installed rather
// than on opting in, and skips where it is not.
func TestTheInstalledCLIKnowsEveryFlagThisBackendPasses(t *testing.T) {
	t.Parallel()

	binary, err := exec.LookPath("claude")
	if err != nil {
		t.Skipf("Claude Code is not installed, so what it accepts cannot be asked here: %v", err)
	}
	help, err := exec.Command(binary, "--help").CombinedOutput()
	if err != nil {
		t.Fatalf("claude --help error = %v: %s", err, help)
	}
	known := make(map[string]bool)
	for _, flag := range longFlag.FindAllString(string(help), -1) {
		known[flag] = true
	}
	if !known["--print"] && !known["--output-format"] {
		t.Fatalf("claude --help listed no recognizable options, so this asserts nothing: %s", help)
	}

	// Every role this backend serves, and a request that sets each optional
	// field, so no branch of the argument assembly goes unasked.
	for _, role := range []domain.AgentRole{
		domain.RoleDeveloper, domain.RoleReviewer,
		domain.RoleProductManager, domain.RoleArchitect, domain.RoleDevelopmentManager,
	} {
		t.Run(string(role), func(t *testing.T) {
			t.Parallel()

			stream := `{"type":"result","subtype":"success","session_id":"session-1","is_error":false,"result":"ok"}` + "\n"
			runner := &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, ExitCode: 0, Stdout: stream}}}
			if _, err := (Backend{Runner: runner, Clock: fixedClock{}}).Run(context.Background(), backendapi.RunRequest{
				RunID:            testRunID,
				Role:             role,
				ScratchDirectory: testScratch,
				WorkingDirectory: "/worktree",
				Prompt:           "do the work",
				SystemPrompt:     "the contract",
				SessionID:        "session-1",
				Model:            "claude-opus-5",
			}); err != nil {
				t.Fatalf("Run() error = %v", err)
			}
			for _, argument := range runner.commands[0].Args {
				// A flag is an argument that begins with one, so a value that
				// happens to contain a dash pair -- a settings document, a prompt --
				// is never mistaken for an option the CLI has to know.
				if !strings.HasPrefix(argument, "--") {
					continue
				}
				if !known[argument] && !helpNames(string(help), argument) {
					t.Fatalf("a %s invocation passes %q, which %s does not list; an unknown option makes the CLI refuse the whole invocation",
						role, argument, binary)
				}
			}
		})
	}
}

// conformanceBackend is the gate every check against the installed CLI shares:
// opted into because each one spends a provider invocation, and skipped where
// the CLI is absent or nobody is signed in.
func conformanceBackend(t *testing.T) Backend {
	t.Helper()

	if os.Getenv("YOYODYNE_CLAUDE_CONFORMANCE") != "1" {
		t.Skip("set YOYODYNE_CLAUDE_CONFORMANCE=1 to run against the installed Claude Code CLI")
	}
	provider := Backend{Runner: execution.OSProcessRunner{}, StateRoot: testState}
	availability, err := provider.CheckAvailability(context.Background())
	if err != nil {
		t.Fatalf("CheckAvailability() error = %v", err)
	}
	if !availability.Installed || !availability.Authenticated {
		t.Skipf("Claude Code unavailable or unauthenticated: %#v", availability)
	}
	return provider
}

// conformanceBudget is the budget every opt-in call asks: no account of a test's
// is budgeted, so it permits each one.
var conformanceBudget = budget.AskFor(nil, nil)

// The live checks the maintenance pass runs (sandboxchecks.go), run by hand
// against the installed CLI. Nothing depends on anybody doing this: the harness
// runs the same function itself.
func TestLocalConformance(t *testing.T) {
	provider := conformanceBackend(t)
	provider.StateRoot = t.TempDir()
	checks, err := provider.SandboxChecks(context.Background(), backendapi.SandboxCheckRequest{
		Folder: t.TempDir(), Git: execution.OSProcessRunner{}, RunID: testRunID, Model: "haiku", Effort: "low", AskBudget: conformanceBudget,
	})
	if err != nil {
		t.Fatalf("SandboxChecks() error = %v", err)
	}
	for _, check := range checks {
		t.Run(check.Name, func(t *testing.T) {
			if !check.Passed {
				t.Fatal(check.Line)
			}
		})
	}
}

// The checks are worth exactly what their fixture is: a Git directory that sat
// inside the worktree, or a temporary folder outside it, would make one of them
// pass while showing nothing about any grant. This asks the fixture for those
// properties directly, and it needs no provider.
func TestTheSandboxCheckFixturePutsItsTargetsOutsideTheWorktree(t *testing.T) {
	t.Parallel()
	fixture := newTestSandboxFixture(t)

	output, err := exec.Command("git", "-C", fixture.worktree, "rev-parse", "--path-format=absolute", "--git-common-dir").CombinedOutput()
	if err != nil {
		t.Fatalf("git rev-parse error = %v: %s", err, output)
	}
	gitDirectory := filepath.Join(fixture.checkout, ".git")
	if common := strings.TrimSpace(string(output)); common != gitDirectory {
		t.Fatalf("the worktree's Git common directory = %s, want %s", common, gitDirectory)
	}
	inside := func(path, root string) bool {
		return path == root || strings.HasPrefix(path, root+string(filepath.Separator))
	}
	if inside(gitDirectory, fixture.worktree) || inside(fixture.checkout, fixture.worktree) {
		t.Fatalf("the checkout %s is inside the worktree %s", fixture.checkout, fixture.worktree)
	}
	if !inside(fixture.temporary, fixture.worktree) {
		t.Fatalf("the session's temporary folder %s is outside the worktree, so its grant would cover more than the worktree's", fixture.temporary)
	}
}

func newTestSandboxFixture(t *testing.T) sandboxCheckFixture {
	t.Helper()
	fixture, err := newSandboxCheckFixture(context.Background(), execution.OSProcessRunner{}, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return fixture
}
