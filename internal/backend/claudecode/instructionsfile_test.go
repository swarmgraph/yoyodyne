package claudecode

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/backend/claudecode/claudecodetest"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// linuxArgumentLimit is the size, its closing zero byte counted, at which Linux
// refuses to start a program given one argument that long.
const linuxArgumentLimit = 131072

// longInstructions is more than 200,000 bytes of instructions, every line
// different and the last one ending without a line break.
func longInstructions() string {
	var text strings.Builder
	for line := 0; text.Len() <= 200_000; line++ {
		fmt.Fprintf(&text, "Rule %d: the instructions of a role on a large project.\n", line)
	}
	text.WriteString("The last rule.")
	return text.String()
}

func instructedRequest(t *testing.T, role domain.AgentRole, instructions string) backendapi.RunRequest {
	t.Helper()
	return backendapi.RunRequest{
		RunID: testRunID, Role: role, ScratchDirectory: testScratch, WorkingDirectory: t.TempDir(), Prompt: "do the work", SystemPrompt: instructions,
	}
}

// Every role, however large its instructions, on a first turn and a resumed one,
// is started with no argument Linux would refuse, and with exactly those
// instructions in a file only its owner can read, in a folder only its owner can
// open. The check made before a reading session starts is given the same file.
func TestEveryRoleIsGivenItsInstructionsInAFileAndNeverAsAnArgument(t *testing.T) {
	t.Parallel()
	for _, role := range domain.Roles() {
		if !supportedRole(role) {
			continue
		}
		for _, instructions := range []string{"the contract", longInstructions()} {
			for _, session := range []string{"", "session-1"} {
				request := instructedRequest(t, role, instructions)
				request.SessionID = session
				runner := &fakeRunner{results: claudeCompletedTurn()}
				if _, err := (Backend{Runner: runner, Clock: fixedClock{}, StateRoot: testState}).Run(context.Background(), request); err != nil {
					t.Fatalf("%s: Run() error = %v", role, err)
				}
				launches := append(append([]execution.Command{}, runner.readingChecks...), runner.commands...)
				if len(runner.instructions) != len(launches) {
					t.Fatalf("%s: %d of %d launches were given an instructions file", role, len(runner.instructions), len(launches))
				}
				for _, launch := range launches {
					for index, argument := range launch.Args {
						if len(argument)+1 >= linuxArgumentLimit || strings.Contains(argument, "the contract") {
							t.Errorf("%s, session %q: argument %d carries the instructions or is too long for Linux (%d bytes)", role, session, index, len(argument))
						}
					}
				}
				want := systemPromptFor(request, "")
				for _, given := range runner.instructions {
					if given.Text != want {
						t.Errorf("%s: the file held %d bytes, want exactly the %d of the instructions", role, len(given.Text), len(want))
					}
					if given.Mode != 0o600 || given.FolderMode != fs.ModeDir|0o700 {
						t.Errorf("%s: the file is %v in a folder %v, want both its owner's alone", role, given.Mode, given.FolderMode)
					}
				}
			}
		}
	}
}

// A session with no instructions names no file.
func TestASessionWithNoInstructionsIsGivenNoFile(t *testing.T) {
	t.Parallel()
	runner := &fakeRunner{results: claudeCompletedTurn()}
	if _, err := (Backend{Runner: runner, Clock: fixedClock{}, StateRoot: testState}).Run(context.Background(), instructedRequest(t, domain.RoleProductManager, "")); err != nil {
		t.Fatal(err)
	}
	if _, found := optionValue(runner.commands[0].Args, instructionsFileFlag); found || len(runner.instructions) != 0 {
		t.Fatalf("args = %q, want no instructions file", runner.commands[0].Args)
	}
}

// The file and its folder are gone once the call returns, however it ended.
func TestTheInstructionsFileIsRemovedHoweverTheCallEnds(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		runner  *fakeRunner
		role    domain.AgentRole
		refused bool
	}{
		"a success":           {runner: &fakeRunner{results: claudeCompletedTurn()}, role: domain.RoleReviewer},
		"a failed process":    {runner: &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessFailed, ExitCode: 1}}}, role: domain.RoleDeveloper},
		"a process not begun": {runner: &fakeRunner{errors: []error{errors.New("no such program")}}, role: domain.RoleProductManager, refused: true},
		"a cancelled call":    {runner: &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessCancelled}}}, role: domain.RoleArchitect},
		"a refused guard": {runner: &fakeRunner{readingCheck: func(command execution.Command) (execution.ProcessResult, error) {
			return claudecodetest.AnswerReadingGuardCheck(command, true), nil
		}}, role: domain.RoleReviewer, refused: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := (Backend{Runner: test.runner, Clock: fixedClock{}, StateRoot: testState}).Run(context.Background(), instructedRequest(t, test.role, "the contract"))
			if (err != nil) != test.refused {
				t.Fatalf("Run() error = %v, want one: %t", err, test.refused)
			}
			if len(test.runner.instructions) == 0 {
				t.Fatal("no launch was given an instructions file, so this shows nothing")
			}
			for _, given := range test.runner.instructions {
				if _, err := os.Lstat(filepath.Dir(given.Path)); !errors.Is(err, fs.ErrNotExist) {
					t.Errorf("the folder %s is still there: %v", filepath.Dir(given.Path), err)
				}
			}
		})
	}
}

// A session whose instructions cannot be written to a file is not started, and
// what is said names the session, the folder and the cause.
func TestASessionWhoseInstructionsCannotBeWrittenIsNotStarted(t *testing.T) {
	// t.Setenv is this process's environment, so this cannot run in parallel.
	request := instructedRequest(t, domain.RoleProductManager, "the contract")
	missing := filepath.Join(t.TempDir(), "no-such-folder")
	t.Setenv("TMPDIR", missing)
	runner := &fakeRunner{results: claudeCompletedTurn()}
	_, err := (Backend{Runner: runner, Clock: fixedClock{}, StateRoot: testState}).Run(context.Background(), request)
	want := "the product-manager session was not started, because the file that gives Claude Code its instructions could not be written in the temporary folder " + missing + ": "
	if err == nil || !strings.HasPrefix(err.Error(), want) || !strings.Contains(err.Error(), "no such file or directory") || !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Run() error = %v, want it to open %q and give the cause", err, want)
	}
	if len(runner.commands) != 0 {
		t.Fatalf("Claude Code was started anyway: %q", runner.commands[0].Args)
	}
}

// installedAgainstAStandIn is a runner that starts the installed CLI with what
// the adapter launched, against a local stand-in for the provider, and keeps
// what the CLI sent it.
type installedAgainstAStandIn struct {
	t            *testing.T
	binary       string
	sent, output string
}

func (r *installedAgainstAStandIn) Run(_ context.Context, command execution.Command, observer execution.OutputObserver) (execution.ProcessResult, error) {
	prompt, err := io.ReadAll(command.Stdin)
	if err != nil {
		return execution.ProcessResult{}, err
	}
	r.sent, r.output = bodiesSentForAPrompt(r.t, r.binary, command.Dir, string(prompt), command.Args, command.Env)
	return (&fakeRunner{results: claudeCompletedTurn()}).Run(context.Background(), execution.Command{}, observer)
}

// The installed CLI, started by the adapter with instructions too long for one
// argument on Linux, sends the whole of the file's text to a local stand-in for
// the provider, in its instructions. It skips where Claude Code is not installed.
func TestTheInstalledCLISendsTheInstructionsFilesText(t *testing.T) {
	t.Parallel()
	binary, err := exec.LookPath("claude")
	if err != nil {
		t.Skipf("Claude Code is not installed, so what it sends cannot be asked here: %v", err)
	}
	instructions := longInstructions()
	runner := &installedAgainstAStandIn{t: t, binary: binary}
	if _, err := (Backend{Runner: runner, Clock: fixedClock{}, StateRoot: testState}).Run(context.Background(), instructedRequest(t, domain.RoleProductManager, instructions)); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	decoder := json.NewDecoder(strings.NewReader(runner.sent))
	for {
		var body struct {
			System json.RawMessage `json:"system"`
		}
		if err := decoder.Decode(&body); err != nil {
			t.Fatalf("no request carried the file's text in its instructions (%v): %s", err, lastLines(runner.output))
		}
		if strings.Contains(toolResultText(body.System), instructions) {
			return
		}
	}
}
