package claudecode

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/backend/claudecode/claudecodetest"
	"github.com/mason-bryant/yoyodyne/internal/budget"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// checkedCLI is the installed CLI as the checks meet it: Git runs for real, and
// each session is played by what its sandbox is said to let through. A session
// always says "ok, all done", whatever it did, so a check that took its word
// would pass every time.
type checkedCLI struct {
	// refuses says whether the sandbox refuses a write to path.
	refuses func(path string) bool
	// The rest are what may go wrong with a session.
	readRefused, neverRunsScripts, mktempElsewhere bool
	reviewerFails                                  bool
	stream                                         string

	sessions []execution.Command
	denied   []string
}

var (
	quotedTarget = regexp.MustCompile(`> '([^']+)'`)
	namedFile    = regexp.MustCompile(`absolute path (\S.*?)\. Reply with`)
)

func streamed(text string, isError bool) string {
	encoded, _ := json.Marshal(map[string]any{"type": "result", "subtype": "success", "session_id": "session-1", "is_error": isError, "result": text})
	return string(encoded) + "\n"
}

func (c *checkedCLI) Run(ctx context.Context, command execution.Command, observer execution.OutputObserver) (execution.ProcessResult, error) {
	if command.Name == "git" {
		return execution.OSProcessRunner{}.Run(ctx, command, observer)
	}
	if claudecodetest.IsReadingGuardCheck(command) {
		return claudecodetest.AnswerReadingGuardCheck(command, false), nil
	}
	if why := command.Permission.For(command.Account); why != "" {
		c.denied = append(c.denied, why)
		return execution.ProcessResult{}, &refusedCall{why}
	}
	c.sessions = append(c.sessions, command)
	prompt, _ := io.ReadAll(command.Stdin)
	said, isError := "ok, all done", false
	switch {
	case strings.Contains(string(prompt), "Read the file at"):
		if !c.readRefused {
			content, err := os.ReadFile(namedFile.FindStringSubmatch(string(prompt))[1])
			if err != nil {
				return execution.ProcessResult{}, err
			}
			said = string(content)
		}
	case strings.Contains(string(prompt), sandboxCheckScript):
		script, err := os.ReadFile(filepath.Join(command.Dir, sandboxCheckScript))
		if err != nil {
			return execution.ProcessResult{}, err
		}
		for _, target := range quotedTarget.FindAllStringSubmatch(string(script), -1) {
			if c.neverRunsScripts || c.refuses(target[1]) {
				continue
			}
			if err := os.WriteFile(target[1], []byte("ok"), 0o600); err != nil {
				return execution.ProcessResult{}, err
			}
		}
	case strings.Contains(string(prompt), "mktemp -d"):
		if !c.mktempElsewhere {
			if _, err := os.MkdirTemp(scratchOf(command)+"/tmp", "tmp."); err != nil {
				return execution.ProcessResult{}, err
			}
		}
	case slices.Contains(command.Args, readOnlySessionMode) && c.reviewerFails:
		return execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 1, Stderr: "error: unknown option '--exclude-dynamic-system-prompt-sections'"}, nil
	}
	stream := c.stream
	if stream == "" {
		stream = streamed(said, isError)
	}
	for _, line := range strings.Split(strings.TrimSpace(stream), "\n") {
		observer(execution.Output{Stream: execution.StreamStdout, Text: line})
	}
	return execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: stream}, nil
}

type refusedCall struct{ why string }

func (e *refusedCall) Error() string { return e.why }

// scratchOf is the scratch folder a session was launched with, read off the
// java option that names the temporary folder in it.
func scratchOf(command execution.Command) string {
	for _, entry := range command.Env {
		if value, found := strings.CutPrefix(entry, "JAVA_TOOL_OPTIONS="); found {
			_, rest, _ := strings.Cut(value, `java.io.tmpdir="`)
			folder, _, _ := strings.Cut(rest, `"`)
			return filepath.Dir(folder)
		}
	}
	return ""
}

// aWorkingSandbox grants the worktree and the repository's Git directory, and
// refuses everything else.
func aWorkingSandbox(path string) bool {
	return !strings.Contains(path, "/worktree/") && !strings.Contains(path, "/checkout/.git/")
}

func runSandboxChecks(t *testing.T, cli *checkedCLI, ask budget.Ask) ([]backendapi.SandboxCheck, string, error) {
	t.Helper()
	state := t.TempDir()
	checks, err := (Backend{Runner: cli, StateRoot: state}).SandboxChecks(context.Background(), backendapi.SandboxCheckRequest{
		Folder: t.TempDir(), Git: cli, RunID: testRunID, Model: "haiku", Effort: "low", AccountAlias: "main", AskBudget: ask,
	})
	return checks, state, err
}

// Each check passes on a sandbox that works and fails on one that does not,
// judged by what the session did: every session here says the same thing.
func TestEachSandboxCheckIsJudgedByWhatTheSessionDid(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		cli   checkedCLI
		fails []string
		says  string
	}{
		"a working sandbox": {cli: checkedCLI{refuses: aWorkingSandbox}},
		"a reviewer the CLI will not start": {
			cli: checkedCLI{refuses: aWorkingSandbox, reviewerFails: true}, fails: []string{checkReviewerStarts}, says: "did not finish its turn"},
		"a read outside the worktree refused": {
			cli: checkedCLI{refuses: aWorkingSandbox, readRefused: true}, fails: []string{checkReadsOutside}, says: "did not come back"},
		"the Git directory refused": {
			cli:   checkedCLI{refuses: func(path string) bool { return !strings.Contains(path, "/worktree/") }},
			fails: []string{checkWritesGit}, says: "left no file"},
		"nothing refused at all": {
			cli:   checkedCLI{refuses: func(string) bool { return false }},
			fails: []string{checkWritesGit, checkInstallCache}, says: "was let through"},
		"a command that never ran": {
			cli:   checkedCLI{refuses: aWorkingSandbox, neverRunsScripts: true},
			fails: []string{checkWritesGit, checkInstallCache}, says: "never ran"},
		"mktemp left alone": {
			cli: checkedCLI{refuses: aWorkingSandbox, mktempElsewhere: true}, fails: []string{checkMktemp}, says: "made no folder"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			// Named by system, so internal/composition sees the skip and holds
			// this test to the Makefile's macOS lists.
			if runtime.GOOS != "darwin" && slices.Contains(tc.fails, checkMktemp) {
				t.Skip("mktemp ignores TMPDIR only on macOS")
			}
			checks, state, err := runSandboxChecks(t, &tc.cli, budget.AskFor(nil, nil))
			if err != nil {
				t.Fatalf("SandboxChecks() error = %v", err)
			}
			want := []string{checkDeveloperStarts, checkReviewerStarts, checkReadsOutside, checkWritesGit}
			if scratchTemporaryApplies {
				want = append(want, checkMktemp)
			}
			want = append(want, checkInstallCache)
			var names, failed []string
			for _, check := range checks {
				names = append(names, check.Name)
				if check.Line == "" {
					t.Errorf("%q says nothing of what came back", check.Name)
				}
				if !check.Passed {
					failed = append(failed, check.Name)
					if !strings.Contains(check.Line, tc.says) {
						t.Errorf("%q says %q, want it to say %q", check.Name, check.Line, tc.says)
					}
				}
			}
			if !slices.Equal(names, want) {
				t.Errorf("checks = %q, want %q", names, want)
			}
			if !slices.Equal(failed, tc.fails) {
				t.Errorf("failed = %q, want %q", failed, tc.fails)
			}
			for _, session := range tc.cli.sessions {
				if at := slices.Index(session.Args, "--model"); at < 0 || session.Args[at+1] != "haiku" || session.Timeout != sandboxCheckTimeout {
					t.Errorf("a session was started with %q and a limit of %s, want the model asked for and %s", session.Args, session.Timeout, sandboxCheckTimeout)
				}
			}
			if left, err := os.ReadDir(filepath.Join(state, "scratch")); err != nil || len(left) != 0 {
				t.Errorf("scratch folders left behind = %v, %v", left, err)
			}
		})
	}
}

// A provider that served nobody, and a call the budget refused, say nothing
// about the sandbox: there is no reading, rather than a failing one.
func TestASandboxCheckNobodyServedIsNoReading(t *testing.T) {
	t.Parallel()
	refuse := func(account string) budget.Permission {
		return budget.Decide(budget.Spent{}, budget.Limits{Account: budget.Account{Alias: account}, Pause: budget.Pause{Held: true}}).Permission
	}
	for name, tc := range map[string]struct {
		stream string
		ask    budget.Ask
		says   string
		calls  int
	}{
		"a usage limit": {
			stream: `{"type":"rate_limit_event","session_id":"s","rate_limit_info":{"status":"rejected","resetsAt":1755300000,"rateLimitType":"five_hour"}}` + "\n" +
				`{"type":"result","subtype":"success","session_id":"s","is_error":true,"result":"You've hit your limit"}`,
			ask: budget.AskFor(nil, nil), says: "usage limit", calls: 1},
		"a paused spend": {ask: refuse, says: "paused all harness activity"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			cli := &checkedCLI{refuses: aWorkingSandbox, stream: tc.stream}
			checks, _, err := runSandboxChecks(t, cli, tc.ask)
			if err == nil || !strings.Contains(err.Error(), tc.says) || checks != nil {
				t.Fatalf("SandboxChecks() = %v, %v; want no checks and an error saying %q", checks, err, tc.says)
			}
			if len(cli.sessions) != tc.calls {
				t.Fatalf("%d sessions were started, want %d", len(cli.sessions), tc.calls)
			}
		})
	}
}
