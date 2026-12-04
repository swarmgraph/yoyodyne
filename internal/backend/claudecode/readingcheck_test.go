package claudecode

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/backend/claudecode/claudecodetest"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// The recorded answers of Claude Code 2.1.332 to the reading check: the guard
// listed as a hook it will run, and the same launch with --safe-mode added,
// where it lists the guard marked turned off.
const (
	recordedReadingGuard         = "testdata/settings-check/claude-2.1.332-reading-guard.jsonl"
	recordedReadingGuardSafeMode = "testdata/settings-check/claude-2.1.332-reading-guard-safe-mode.jsonl"
	recordedReadingGuardCommand  = "yoyo reads guard /checkout || exit 2"
)

// answeringRecorded answers the reading check with a recorded file, the guard
// command it was recorded with replaced by the one the check's launch carries.
func answeringRecorded(t *testing.T, name string) func(execution.Command) (execution.ProcessResult, error) {
	t.Helper()
	recorded := readRecorded(t, name)
	return func(command execution.Command) (execution.ProcessResult, error) {
		settings := command.Args[slices.Index(command.Args, "--settings")+1]
		_, hook, err := passedReadingGuard(settings)
		if err != nil {
			return execution.ProcessResult{}, err
		}
		quoted, _ := json.Marshal(hook)
		recordedQuoted, _ := json.Marshal(recordedReadingGuardCommand)
		return execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: strings.ReplaceAll(recorded, string(recordedQuoted), string(quoted))}, nil
	}
}

// A reviewer and an architect reading its checkout start where the CLI lists
// the guard as a hook it will run, as 2.1.332 did. The check is launched with
// the session's own flags and settings, in its directory and environment,
// reading questions instead of the prompt and writing no session.
func TestAReadingSessionStartsWhereTheCLIRunsItsGuard(t *testing.T) {
	t.Parallel()
	checkout := t.TempDir()
	for role, request := range readingRequests(checkout) {
		runner := &fakeRunner{results: claudeCompletedTurn(), readingCheck: answeringRecorded(t, recordedReadingGuard)}
		if _, err := (Backend{Runner: runner, Clock: fixedClock{}, StateRoot: testState}).Run(context.Background(), request); err != nil {
			t.Fatalf("%s: Run() error = %v, want the session started", role, err)
		}
		if len(runner.readingChecks) != 1 || len(runner.commands) != 1 {
			t.Fatalf("%s: %d checks and %d launches, want one check and then the session", role, len(runner.readingChecks), len(runner.commands))
		}
		check, launch := runner.readingChecks[0], runner.commands[0]
		if want := readingCheckArgs(launch.Args); !slices.Equal(check.Args, want) {
			t.Errorf("%s: the check was launched with %q, want the session's own flags %q", role, check.Args, want)
		}
		if check.Dir != launch.Dir || !slices.Equal(check.Env, launch.Env) {
			t.Errorf("%s: the check ran in %q with %q, want the session's %q with %q", role, check.Dir, check.Env, launch.Dir, launch.Env)
		}
		if asked, _ := io.ReadAll(check.Stdin); string(asked) != readingCheckQuestions {
			t.Errorf("%s: the check was sent %q, want its questions and no prompt", role, asked)
		}
	}
}

// A CLI that lists the guard but turned off, as 2.1.332 does under --safe-mode,
// starts no reading session, and the refusal says why in plain words and names
// the version the CLI gave.
func TestAReadingSessionDoesNotStartWhereTheCLIIgnoresItsGuard(t *testing.T) {
	t.Parallel()
	checkout := t.TempDir()
	for role, request := range readingRequests(checkout) {
		runner := &fakeRunner{results: claudeCompletedTurn(), readingCheck: answeringRecorded(t, recordedReadingGuardSafeMode)}
		_, err := (Backend{Runner: runner, Clock: fixedClock{}, StateRoot: testState}).Run(context.Background(), request)
		var refused ReadingGuardNotInForceError
		if !errors.As(err, &refused) {
			t.Fatalf("%s: Run() error = %v, want the session refused for its guard", role, err)
		}
		if len(runner.commands) != 0 {
			t.Fatalf("%s: the session was launched anyway: %q", role, runner.commands[0].Args)
		}
		said := err.Error()
		for _, want := range []string{"the " + string(request.Role) + " session was not started", "Claude Code 2.1.332", readingGuardWhat, "marked turned off"} {
			if !strings.Contains(said, want) {
				t.Errorf("%s: the refusal %q does not say %q", role, said, want)
			}
		}
	}
}

// Every other answer that does not show the guard running refuses the
// session: a guard missing from the listing, a policy that turns hooks off, a
// listing the CLI would not give, and a CLI that answered nothing. Where the
// CLI did not name its version in the check, the refusal asks it plainly.
func TestAReadingSessionDoesNotStartUnlessItsGuardIsShownRunning(t *testing.T) {
	t.Parallel()
	listed := func(hooks string, policy string) string {
		return `{"type":"control_response","response":{"subtype":"success","request_id":"initialize","response":{"claude_code_version":"9.9.9"}}}` + "\n" +
			`{"type":"control_response","response":{"subtype":"success","request_id":"hooks","response":{"hooks":` + hooks + `,"policy":` + policy + `}}}` + "\n"
	}
	for name, test := range map[string]struct {
		stdout  string
		version string
		says    string
	}{
		"not listed":       {listed(`[]`, `{}`), "9.9.9", "is not among the hooks it will run"},
		"another command":  {listed(`[{"event":"PreToolUse","matcher":"Read|Glob|Grep|Bash","commandText":"exit 0"}]`, `{}`), "9.9.9", "is not among the hooks it will run"},
		"all off":          {listed(`[]`, `{"allDisabled":true}`), "9.9.9", "its policy turns every hook off"},
		"off by policy":    {listed(`[]`, `{"disabledByPolicy":true}`), "9.9.9", "its policy turns every hook off"},
		"managed only":     {listed(`[]`, `{"managedOnly":true}`), "9.9.9", "only the hooks the machine's administrator set"},
		"listing refused":  {`{"type":"control_response","response":{"subtype":"error","request_id":"hooks","error":"unknown request"}}` + "\n", "8.8.8", `it answered "unknown request"`},
		"answered nothing": {"", "8.8.8", "it answered none of the harness's questions"},
	} {
		runner := &fakeRunner{
			results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, Stdout: "8.8.8 (Claude Code)\n"}},
			readingCheck: func(execution.Command) (execution.ProcessResult, error) {
				return execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: test.stdout}, nil
			},
		}
		request := readingRequests(t.TempDir())["reviewer"]
		_, err := (Backend{Runner: runner, Clock: fixedClock{}, StateRoot: testState}).Run(context.Background(), request)
		var refused ReadingGuardNotInForceError
		if !errors.As(err, &refused) {
			t.Fatalf("%s: Run() error = %v, want the session refused for its guard", name, err)
		}
		if !strings.Contains(err.Error(), "Claude Code "+test.version+" ") || !strings.Contains(err.Error(), test.says) {
			t.Errorf("%s: the refusal %q does not name version %s and say %q", name, err, test.version, test.says)
		}
		for _, command := range runner.commands {
			if !slices.Equal(command.Args, []string{"--version"}) {
				t.Errorf("%s: launched %q after the check refused", name, command.Args)
			}
		}
	}
}

// A check whose process could not be started refuses the session as a check
// that could not be made, rather than starting it.
func TestAReadingSessionDoesNotStartWhereItsGuardCannotBeAskedAbout(t *testing.T) {
	t.Parallel()
	runner := &fakeRunner{
		results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, Stdout: "2.1.332 (Claude Code)\n"}},
		readingCheck: func(execution.Command) (execution.ProcessResult, error) {
			return execution.ProcessResult{}, errors.New("exec: no such file")
		},
	}
	_, err := (Backend{Runner: runner, Clock: fixedClock{}, StateRoot: testState}).Run(context.Background(), readingRequests(t.TempDir())["architect"])
	var refused ReadingGuardNotInForceError
	if !errors.As(err, &refused) || refused.Err == nil || !strings.Contains(err.Error(), "could not be checked") || !strings.Contains(err.Error(), "Claude Code 2.1.332 ") {
		t.Fatalf("Run() error = %v, want the session refused as unchecked, naming 2.1.332", err)
	}
}

// Only a session that reads a directory is checked: a developer has its own
// check before it is dispatched, and a role with no tools has no guard.
func TestOnlyAReadingSessionIsCheckedForItsGuard(t *testing.T) {
	t.Parallel()
	for _, request := range []backendapi.RunRequest{
		{RunID: testRunID, Role: domain.RoleDeveloper, WorkingDirectory: t.TempDir(), ScratchDirectory: testScratch, Prompt: "work"},
		{RunID: testRunID, Role: domain.RoleProductManager, WorkingDirectory: t.TempDir(), Prompt: "answer"},
	} {
		runner := &fakeRunner{results: claudeCompletedTurn()}
		if _, err := (Backend{Runner: runner, Clock: fixedClock{}, StateRoot: testState}).Run(context.Background(), request); err != nil {
			t.Fatalf("%s: Run() error = %v", request.Role, err)
		}
		if len(runner.readingChecks) != 0 {
			t.Errorf("%s: was checked for the reading guard", request.Role)
		}
	}
}

// The shared fake's answers are the shape the recorded CLI gave, so a test
// elsewhere that relies on it is relying on what the CLI says.
func TestTheSharedFakeAnswersTheReadingCheckAsTheCLIDoes(t *testing.T) {
	t.Parallel()
	checkout := t.TempDir()
	for _, disabled := range []bool{false, true} {
		runner := &fakeRunner{results: claudeCompletedTurn(), readingCheck: func(command execution.Command) (execution.ProcessResult, error) {
			return claudecodetest.AnswerReadingGuardCheck(command, disabled), nil
		}}
		_, err := (Backend{Runner: runner, Clock: fixedClock{}, StateRoot: testState}).Run(context.Background(), readingRequests(checkout)["reviewer"])
		if refused := err != nil; refused != disabled {
			t.Errorf("disabled %v: Run() error = %v", disabled, err)
		}
	}
}

// The installed CLI, asked with a reading session's own launch, shows the
// guard running; asked with --safe-mode added, it does not, and the session is
// refused. It skips where Claude Code is not installed.
func TestTheInstalledCLIIsSeenToRunTheReadingGuard(t *testing.T) {
	t.Parallel()
	binary, err := exec.LookPath("claude")
	if err != nil {
		t.Skipf("Claude Code is not installed, so it cannot be asked here: %v", err)
	}
	checkout, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(checkout, "inside.txt"), []byte("inside\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, launch := readingHook(t, readingRequests(checkout)["reviewer"])
	settings := launch[slices.Index(launch, "--settings")+1]
	environment := append(execution.ExplicitEnvironment(nil), "CLAUDE_CONFIG_DIR="+t.TempDir(), "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1")
	adapter := Backend{Runner: execution.OSProcessRunner{}, Binary: binary}
	if err := adapter.requireReadingGuard(context.Background(), domain.RoleReviewer, checkout, environment, launch, settings, t.TempDir()); err != nil {
		t.Fatalf("the installed CLI was not seen to run the reading guard: %v", err)
	}
	err = adapter.requireReadingGuard(context.Background(), domain.RoleReviewer, checkout, environment, append(slices.Clone(launch), "--safe-mode"), settings, t.TempDir())
	var refused ReadingGuardNotInForceError
	if !errors.As(err, &refused) {
		t.Fatalf("under --safe-mode the check returned %v, want the session refused", err)
	}
}
