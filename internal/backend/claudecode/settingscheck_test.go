package claudecode

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/backend/claudecode/claudecodetest"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// The answers Claude Code 2.1.286 gave to the check's three questions, once for
// the developer's settings as passed and once for the same settings with one key
// of the wrong type. See testdata/settings-check/README.md.
const (
	recordedAccepted = "testdata/settings-check/claude-2.1.286-accepted.jsonl"
	recordedDropped  = "testdata/settings-check/claude-2.1.286-dropped.jsonl"
)

// scriptedCLI answers the check the way an installed CLI would: its version, its
// help, and its answers to the settings questions, which a test supplies as a
// function of the settings it was launched with.
type scriptedCLI struct {
	version string
	help    string
	answers func(settings string) string
	// probe is what its Bash tool does with the sandbox probe's command, which
	// is a working sandbox's refusal where it is nil; probeResult, where set, is
	// what the probe's launch comes to instead of any exchange with the stand-in.
	probe       probeBehaviour
	probeResult *execution.ProcessResult
	commands    []execution.Command
	stdin       []string
}

func (s *scriptedCLI) Run(_ context.Context, command execution.Command, _ execution.OutputObserver) (execution.ProcessResult, error) {
	s.commands = append(s.commands, command)
	if command.Stdin != nil {
		data, err := io.ReadAll(command.Stdin)
		if err != nil {
			return execution.ProcessResult{}, err
		}
		s.stdin = append(s.stdin, string(data))
	}
	switch {
	case slices.Equal(command.Args, []string{"--version"}):
		return execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: s.version + "\n"}, nil
	case slices.Equal(command.Args, []string{"--help"}):
		return execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: s.help}, nil
	case slices.Contains(command.Args, "--input-format"):
		settings, _ := optionValue(command.Args, "--settings")
		return execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: s.answers(settings)}, nil
	case isSandboxProbe(command):
		if s.probeResult != nil {
			return *s.probeResult, nil
		}
		behave := s.probe
		if behave == nil {
			behave = sandboxRefusing
		}
		return claudecodetest.AnswerSandboxProbe(command, behave), nil
	}
	return execution.ProcessResult{}, errors.New("unexpected process call")
}

func readRecorded(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// acceptingCLI answers as 2.1.286 did for settings it accepted: the hooks and
// sandbox answers it gave, and a settings answer whose merged settings are
// whatever it was launched with, since the patterns excluded above the
// directory differ from one test directory to the next.
func acceptingCLI(t *testing.T) func(string) string {
	t.Helper()
	recorded := readRecorded(t, recordedAccepted)
	return func(settings string) string {
		var lines []string
		for _, line := range strings.Split(strings.TrimSpace(recorded), "\n") {
			var envelope map[string]any
			if err := json.Unmarshal([]byte(line), &envelope); err != nil {
				t.Fatalf("recorded answer %q: %v", line, err)
			}
			response := envelope["response"].(map[string]any)
			if response["request_id"] == hooksQuestion {
				withRealNotesGuard(t, response["response"].(map[string]any))
				encoded, _ := json.Marshal(envelope)
				line = string(encoded)
			}
			if response["request_id"] == settingsQuestion {
				var passed map[string]any
				if err := json.Unmarshal([]byte(settings), &passed); err != nil {
					t.Fatalf("settings %q: %v", settings, err)
				}
				answer := response["response"].(map[string]any)
				answer["effective"] = passed
				answer["sources"] = []any{map[string]any{"source": "flagSettings", "settings": passed}}
				encoded, _ := json.Marshal(envelope)
				line = string(encoded)
			}
			lines = append(lines, line)
		}
		return strings.Join(lines, "\n") + "\n"
	}
}

// withRealNotesGuard puts the notes guard's command, which names the executable
// running the test, in place of the one the recording's Bash hook lists.
func withRealNotesGuard(t *testing.T, response map[string]any) {
	t.Helper()
	command, err := notesGuardCommand("")
	if err != nil {
		t.Fatal(err)
	}
	hooks, _ := response["hooks"].([]any)
	for _, hook := range hooks {
		if entry, _ := hook.(map[string]any); entry["matcher"] == guardMatcher {
			entry["commandText"] = command
		}
	}
}

func droppingCLI(t *testing.T) func(string) string {
	t.Helper()
	recorded := readRecorded(t, recordedDropped)
	return func(string) string { return recorded }
}

// A CLI that applied the developer's settings is active: the version it gave
// is the one the flags were read from, so its help is not asked for, and the
// check launched it exactly as a developer is launched in that directory and
// sent it questions and no prompt.
func TestACLIThatAppliedTheDevelopersSettingsIsInForce(t *testing.T) {
	t.Parallel()
	worktree := t.TempDir()
	cli := &scriptedCLI{version: "2.1.286 (Claude Code)", answers: acceptingCLI(t)}
	check, err := (Backend{Runner: cli}).CheckLaunchSettings(context.Background(), worktree)
	if err != nil {
		t.Fatalf("CheckLaunchSettings() error = %v", err)
	}
	if !check.InForce() || check.Version != "2.1.286 (Claude Code)" {
		t.Fatalf("check = %#v, want everything active on 2.1.286", check)
	}
	for _, command := range cli.commands {
		if slices.Equal(command.Args, []string{"--help"}) {
			t.Fatal("asked the recorded version for its help")
		}
	}

	var launched execution.Command
	for _, command := range cli.commands {
		if slices.Contains(command.Args, "--input-format") {
			launched = command
		}
	}
	if launched.Dir != worktree {
		t.Fatalf("checked in %q, want the directory a developer would start in", launched.Dir)
	}
	scratch, err := execution.PrepareScratchDirectory(t.TempDir(), testRunID)
	if err != nil {
		t.Fatal(err)
	}
	developer := &fakeRunner{results: claudeCompletedTurn()}
	if _, err := (Backend{Runner: developer, Clock: fixedClock{}}).Run(context.Background(), backendapi.RunRequest{
		RunID: testRunID, Role: domain.RoleDeveloper, WorkingDirectory: worktree, ScratchDirectory: scratch, Prompt: "do the work",
	}); err != nil {
		t.Fatal(err)
	}
	// The developer's sandbox grants the shared build cache and its scratch
	// folder and refuses the services folder; the check's grants the directory
	// it runs in, once for each, and refuses a folder inside it, which stand in
	// for them. Apart from those paths the two launches carry the same settings.
	checked, _ := optionValue(launched.Args, "--settings")
	given, _ := optionValue(developer.commands[0].Args, "--settings")
	if got := sandboxWrites(t, checked); !slices.Equal(got, []string{worktree, worktree}) {
		t.Fatalf("the check's sandbox grants %q, want the directory it runs in for each folder a developer is granted", got)
	}
	cache := filepath.Join(filepath.Dir(filepath.Dir(scratch)), "cache", "go-build")
	if got := sandboxWrites(t, given); !slices.Equal(got, []string{cache, scratch}) {
		t.Fatalf("the developer's sandbox grants %q, want the build cache %q and its scratch folder %q", got, cache, scratch)
	}
	if standIns(checked, worktree) != runFolders(given, scratch) {
		t.Fatalf("checked settings %s, want the developer's %s", checked, given)
	}
	for _, flag := range append(contextArgs(true), "--permission-mode", worktreeWriteSessionMode, "--allowedTools", "--no-session-persistence") {
		if !slices.Contains(launched.Args, flag) {
			t.Fatalf("check launched with %v, want %s as the developer has it", launched.Args, flag)
		}
	}
	for _, line := range strings.Split(strings.TrimSpace(cli.stdin[0]), "\n") {
		var sent struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal([]byte(line), &sent); err != nil || sent.Type != "control_request" {
			t.Fatalf("sent %q, want only control questions and no prompt", line)
		}
	}
	if value, _ := environmentValue(launched.Env, "CLAUDE_CODE_DISABLE_AUTO_MEMORY"); value != "1" {
		t.Fatalf("check environment %v, want the developer's", launched.Env)
	}
}

// A CLI that dropped the settings payload over one key it rejected is not in
// force, and what did not take is named: the rejected key in the CLI's own
// words, the sandbox not applied and not running, and the guard missing.
func TestACLIThatDroppedTheSettingsPayloadIsNotInForce(t *testing.T) {
	t.Parallel()
	cli := &scriptedCLI{version: "2.1.286 (Claude Code)", answers: droppingCLI(t)}
	check, err := (Backend{Runner: cli}).CheckLaunchSettings(context.Background(), t.TempDir())
	if err != nil {
		t.Fatalf("CheckLaunchSettings() error = %v", err)
	}
	if check.InForce() {
		t.Fatal("a dropped payload was found active")
	}
	said := check.Says()
	for _, want := range []string{
		"it rejected the setting autoMemoryEnabled (Expected boolean",
		"the setting sandbox is not applied as passed",
		"the sandbox that confines a developer's shell to its worktree is not running: it is not enabled, would run a command unconfined",
		"the notes guard (`yoyo goals guard` before every Bash command) is not among the hooks it will run",
		"the setting disableClaudeAiConnectors is not applied as passed",
	} {
		if !strings.Contains(said, want) {
			t.Fatalf("check says %q, want it to name %q", said, want)
		}
	}
}

// On a version other than the recorded one the installed CLI's own help is
// asked for, and a flag the adapter relies on that it no longer names is not in
// force even though every setting took.
func TestAnUpgradedCLIIsHeldToItsOwnHelp(t *testing.T) {
	t.Parallel()
	help := readRecorded(t, recordedHelp)
	cli := &scriptedCLI{version: "2.2.0 (Claude Code)", help: help, answers: acceptingCLI(t)}
	check, err := (Backend{Runner: cli}).CheckLaunchSettings(context.Background(), t.TempDir())
	if err != nil || !check.InForce() {
		t.Fatalf("check = %#v, %v; want an upgraded CLI that names every flag active", check, err)
	}

	var renamed []string
	for _, line := range strings.Split(help, "\n") {
		renamed = append(renamed, strings.Replace(line, "--setting-sources", "--settings-sources", 1))
	}
	cli = &scriptedCLI{version: "2.2.0 (Claude Code)", help: strings.Join(renamed, "\n"), answers: acceptingCLI(t)}
	check, err = (Backend{Runner: cli}).CheckLaunchSettings(context.Background(), t.TempDir())
	if err != nil {
		t.Fatalf("CheckLaunchSettings() error = %v", err)
	}
	if want := "the flag --setting-sources is not in its help (it was read from 2.1.286)"; check.Says() != want {
		t.Fatalf("check says %q, want %q", check.Says(), want)
	}
}

// The recorded help names the instructions file's flag only as
// --append-system-prompt[-file]. The check accepts that spelling and the flag
// written out, and refuses a help that has neither, such as one that names only
// the flag that takes the text itself.
func TestTheInstructionsFileFlagIsFoundInEitherSpelling(t *testing.T) {
	t.Parallel()
	help := readRecorded(t, recordedHelp)
	const together = "--append-system-prompt[-file]"
	if !strings.Contains(help, together) || strings.Contains(help, instructionsFileFlag) {
		t.Fatalf("the recorded help does not spell the flag only as %s, so this shows nothing", together)
	}
	neither := strings.ReplaceAll(help, together, "--append-system-prompt")
	for name, test := range map[string]struct {
		help, want string
	}{
		"as recorded":     {help: help},
		"written out":     {help: neither + "\n  " + instructionsFileFlag + " <path>  Read it from a file\n"},
		"neither":         {help: neither, want: "the flag --append-system-prompt-file is not in its help (it was read from 2.1.286)"},
		"only mentioned":  {help: neither + "\n  --other  Not the same as " + instructionsFileFlag + "\n", want: "the flag --append-system-prompt-file is not in its help (it was read from 2.1.286)"},
		"another command": {help: neither + "\n  --no" + together + "\n", want: "the flag --append-system-prompt-file is not in its help (it was read from 2.1.286)"},
	} {
		cli := &scriptedCLI{version: "2.2.0 (Claude Code)", help: test.help, answers: acceptingCLI(t)}
		check, err := (Backend{Runner: cli}).CheckLaunchSettings(context.Background(), t.TempDir())
		if err != nil {
			t.Fatalf("%s: CheckLaunchSettings() error = %v", name, err)
		}
		if check.InForce() != (test.want == "") || check.Says() != test.want {
			t.Errorf("%s: check says %q, want %q", name, check.Says(), test.want)
		}
	}
}

// A CLI that answered none of the questions is not active, and is said with
// its exit and what it printed; one that never answered in time is a check that
// could not be made.
func TestACLIThatDoesNotAnswerIsNotInForceAndOneThatHangsIsNoCheck(t *testing.T) {
	t.Parallel()
	silent := &scriptedCLI{version: "2.1.286 (Claude Code)", answers: func(string) string { return "" }}
	failing := failingSettingsRunner{scriptedCLI: silent, result: execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 1, Stderr: "error: unknown option '--input-format'"}}
	check, err := (Backend{Runner: failing}).CheckLaunchSettings(context.Background(), t.TempDir())
	if err != nil {
		t.Fatalf("CheckLaunchSettings() error = %v", err)
	}
	if !strings.Contains(check.Says(), "exit 1: error: unknown option '--input-format'") {
		t.Fatalf("check says %q, want the CLI's own refusal", check.Says())
	}

	hung := failingSettingsRunner{scriptedCLI: silent, result: execution.ProcessResult{Status: execution.ProcessTimedOut}}
	if _, err := (Backend{Runner: hung}).CheckLaunchSettings(context.Background(), t.TempDir()); err == nil {
		t.Fatal("a CLI that never answered was judged rather than reported as a check that could not be made")
	}
}

type failingSettingsRunner struct {
	*scriptedCLI
	result execution.ProcessResult
}

func (f failingSettingsRunner) Run(ctx context.Context, command execution.Command, observer execution.OutputObserver) (execution.ProcessResult, error) {
	if slices.Contains(command.Args, "--input-format") {
		return f.result, nil
	}
	return f.scriptedCLI.Run(ctx, command, observer)
}

// Every flag any invocation of this adapter passes is one the check confirms
// on an upgraded CLI, and every one of those is in the recorded help.
func TestEveryFlagTheAdapterPassesIsOneTheCheckConfirms(t *testing.T) {
	t.Parallel()
	help := readRecorded(t, recordedHelp)
	for _, flag := range append(append([]string(nil), reliedFlags...), subagentFlags...) {
		if !helpNames(help, flag) {
			t.Fatalf("%s is not in %s", flag, recordedHelp)
		}
	}
	// A flag only a run with sub-agents passes is confirmed by the sub-agent
	// check (subagentcheck.go) rather than this one, so a CLI that dropped it
	// takes sub-agents away instead of holding every developer.
	confirmed := func(arg string, subagents bool) bool {
		return slices.Contains(reliedFlags, arg) || subagents && slices.Contains(subagentFlags, arg)
	}
	worktree := t.TempDir()
	if err := os.MkdirAll(filepath.Join(worktree, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, role := range domain.Roles() {
		if !supportedRole(role) {
			continue
		}
		for _, subagents := range []bool{false, true} {
			if subagents && role != domain.RoleDeveloper {
				continue
			}
			for _, session := range []string{"", "session-1"} {
				runner := &fakeRunner{results: claudeCompletedTurn()}
				request := backendapi.RunRequest{
					RunID: testRunID, Role: role, ScratchDirectory: testScratch, WorkingDirectory: worktree, Prompt: "do the work",
					SystemPrompt: "the contract", SessionID: session, Model: "opus", Effort: "high",
				}
				if role != domain.RoleDeveloper {
					request.AllowedTools = []string{}
				}
				if subagents {
					request.Subagents = &backendapi.SubagentRequest{Model: "sonnet", Effort: "medium"}
				}
				if _, err := (Backend{Runner: runner, Clock: fixedClock{}}).Run(context.Background(), request); err != nil {
					t.Fatalf("%s: %v", role, err)
				}
				for _, arg := range runner.commands[0].Args {
					if strings.HasPrefix(arg, "-") && !confirmed(arg, subagents) {
						t.Fatalf("%s (sub-agents %v) passes %s, which no check confirms", role, subagents, arg)
					}
				}
			}
		}
	}
	for _, arg := range settingsCheckArgs("{}") {
		if strings.HasPrefix(arg, "-") && !slices.Contains(reliedFlags, arg) {
			t.Fatalf("the check passes %s, which it does not confirm", arg)
		}
	}
}

// sandboxWrites is the sandbox's filesystem.allowWrite in settings.
func sandboxWrites(t *testing.T, settings string) []string {
	t.Helper()
	var decoded struct {
		Sandbox struct {
			Filesystem struct {
				AllowWrite []string `json:"allowWrite"`
			} `json:"filesystem"`
		} `json:"sandbox"`
	}
	if err := json.Unmarshal([]byte(settings), &decoded); err != nil {
		t.Fatalf("decode settings %s: %v", settings, err)
	}
	return decoded.Sandbox.Filesystem.AllowWrite
}

// standIns is settings a check is launched with in directory, and runFolders
// those a run is, each with the folders named alike so they can be compared.
// The names are quoted as they are in the settings, so a path they are part of,
// such as an instruction file above the worktree, is left as it is.
func standIns(settings, directory string) string {
	return nameFolders(settings, []string{directory}, filepath.Join(directory, execution.ServicesDirectoryName))
}

// runFolders names a run's write grants, the shared build cache and its
// scratch folder, and its services folder, all found from the scratch folder's
// state directory.
func runFolders(settings, scratch string) string {
	state := filepath.Dir(filepath.Dir(scratch))
	return nameFolders(settings, []string{filepath.Join(state, execution.BuildCacheDirectoryName, execution.GoBuildCacheDirectoryName), scratch}, filepath.Join(state, execution.ServicesDirectoryName))
}

func nameFolders(settings string, writable []string, services string) string {
	pairs := []string{`"` + services + `"`, `"SERVICES"`, "Read(/" + services, "Read(SERVICES"}
	for _, folder := range writable {
		pairs = append(pairs, `"`+folder+`"`, `"WRITABLE"`)
	}
	return strings.NewReplacer(pairs...).Replace(settings)
}

// loadOf is a machine reading the given one-minute load on cores.
func loadOf(load float64, cores int) func() (float64, int, bool) {
	return func() (float64, int, bool) { return load, cores, true }
}

// timingOutRunner times out the settings questions the first timeouts times
// they are put, and answers as its CLI does after that.
type timingOutRunner struct {
	*scriptedCLI
	timeouts int
	put      int
}

func (r *timingOutRunner) Run(ctx context.Context, command execution.Command, observer execution.OutputObserver) (execution.ProcessResult, error) {
	if slices.Contains(command.Args, "--input-format") {
		r.put++
		if r.put <= r.timeouts {
			r.commands = append(r.commands, command)
			return execution.ProcessResult{Status: execution.ProcessTimedOut}, nil
		}
	}
	return r.scriptedCLI.Run(ctx, command, observer)
}

// Each of the check's processes is given the idle limit on a machine at or
// below one load per core, the limit grown in proportion past that, and never
// more than ten times the idle limit however high the load. A machine whose
// load cannot be read gets the idle limit.
func TestTheSettingsCheckLimitScalesWithTheMachinesLoad(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name string
		load func() (float64, int, bool)
		want time.Duration
	}{
		{name: "normal load", load: loadOf(8, 16), want: 30 * time.Second},
		{name: "high load", load: loadOf(48, 16), want: 90 * time.Second},
		{name: "beyond the ceiling", load: loadOf(1600, 16), want: 300 * time.Second},
		{name: "unreadable load", load: func() (float64, int, bool) { return 0, 0, false }, want: 30 * time.Second},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			cli := &scriptedCLI{version: "2.1.286 (Claude Code)", answers: acceptingCLI(t)}
			check, err := (Backend{Runner: cli, MachineLoad: test.load}).CheckLaunchSettings(context.Background(), t.TempDir())
			if err != nil || !check.InForce() {
				t.Fatalf("check = %#v, %v; want it active", check, err)
			}
			for _, command := range cli.commands {
				if command.Timeout != test.want {
					t.Fatalf("%v was given %s, want %s", command.Args[:1], command.Timeout, test.want)
				}
			}
		})
	}
}

// A check whose settings questions timed out once is asked again at once, and
// the answer to the second asking is the check's: one slow answer does not
// refuse the start.
func TestASettingsCheckThatTimedOutIsAskedAgainAndPasses(t *testing.T) {
	t.Parallel()
	runner := &timingOutRunner{scriptedCLI: &scriptedCLI{version: "2.1.286 (Claude Code)", answers: acceptingCLI(t)}, timeouts: 1}
	check, err := (Backend{Runner: runner, MachineLoad: loadOf(40, 16)}).CheckLaunchSettings(context.Background(), t.TempDir())
	if err != nil || !check.InForce() {
		t.Fatalf("check = %#v, %v; want the second asking to pass", check, err)
	}
	if runner.put != 2 {
		t.Fatalf("the settings questions were put %d times, want 2", runner.put)
	}
}

// A check that times out on every try is never passed: it is a check that
// could not be made, and what it says names the timeout, the load, and the
// limit it was given.
func TestASettingsCheckThatTimesOutEveryTryRefusesAndSaysTheLoadAndLimit(t *testing.T) {
	t.Parallel()
	runner := &timingOutRunner{scriptedCLI: &scriptedCLI{version: "2.1.286 (Claude Code)", answers: acceptingCLI(t)}, timeouts: settingsCheckTries}
	check, err := (Backend{Runner: runner, MachineLoad: loadOf(40, 16)}).CheckLaunchSettings(context.Background(), t.TempDir())
	var timedOut SettingsCheckTimedOutError
	if !errors.As(err, &timedOut) {
		t.Fatalf("check = %#v, %v; want a check that could not be made because it timed out", check, err)
	}
	if runner.put != settingsCheckTries || timedOut.Tries != settingsCheckTries {
		t.Fatalf("put %d times, error says %d tries; want %d", runner.put, timedOut.Tries, settingsCheckTries)
	}
	want := "timed out under load: no answer in 1m15s, the limit for a load of 40.0 on 16 cores, on 2 tries; asked the settings questions, it wrote nothing"
	if err.Error() != want {
		t.Fatalf("error = %q, want %q", err.Error(), want)
	}
}

// recordingRunner runs every command on the machine, as OSProcessRunner does,
// with a limit long enough that no machine however slow runs a command out of
// it, and keeps what became of the settings questions' process.
type recordingRunner struct {
	limit    time.Duration
	answered *execution.AfterReply
	asked    int
}

func (r *recordingRunner) Run(ctx context.Context, command execution.Command, observer execution.OutputObserver) (execution.ProcessResult, error) {
	command.Timeout = r.limit
	result, err := execution.OSProcessRunner{}.Run(ctx, command, observer)
	if slices.Contains(command.Args, "--input-format") {
		r.asked++
		r.answered = result.AfterReply
	}
	return result, err
}

// heldOutputFor is how long the background process the CLI below leaves behind
// holds its output open. It only bounds how long a broken check takes to fail
// this test; nothing is judged by it.
const heldOutputFor = 2 * time.Minute

// A CLI that answers all three questions and then leaves a process holding its
// output open — what keeps the check's process from finishing although the CLI
// has said everything it will say — is judged on its answers once the short wait
// after them is over, not timed out at the check's limit.
//
// The test reads what the process runner reports, not a clock: the settings
// questions' process has to have been ended by the runner because the wait after
// its answers ran out (execution.AfterReplyEnded). Every command is given a limit
// far longer than the held output, so that limit cannot be what ended it, and a
// check that waited for the held output instead sees the process exit on its own
// (execution.AfterReplyExited, or no account at all) and fails here. A slow
// machine only makes the working check take longer; it cannot fail it.
func TestACLIThatAnswersButHoldsItsOutputOpenIsJudgedOnItsAnswers(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	launched, err := checkedDeveloperSettings(directory)
	if err != nil {
		t.Fatal(err)
	}
	settings, err := settingsFor(launched, true, directory)
	if err != nil {
		t.Fatal(err)
	}
	tools := t.TempDir()
	answers := filepath.Join(tools, "answers.jsonl")
	if err := os.WriteFile(answers, []byte(acceptingCLI(t)(settings)), 0o644); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(tools, "claude")
	// The probe's launch is played by this test binary, as a working sandbox.
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\n" +
		"if [ \"$1\" = --version ]; then echo '2.1.286 (Claude Code)'; exit 0; fi\n" +
		"case \" $* \" in *\" --input-format \"*) ;; *) exec env " + playProbeVariable + "=1 '" + self + "' ;; esac\n" +
		"cat >/dev/null\n" +
		"cat '" + answers + "'\n" +
		"sleep " + strconv.Itoa(int(heldOutputFor/time.Second)) + " &\n" +
		"exit 0\n"
	if err := os.WriteFile(binary, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	runner := &recordingRunner{limit: 5 * heldOutputFor}
	check, err := (Backend{Binary: binary, Runner: runner, MachineLoad: loadOf(1, 16)}).CheckLaunchSettings(context.Background(), directory)
	if err != nil {
		t.Fatalf("CheckLaunchSettings() error = %v; want the answers judged", err)
	}
	if !check.InForce() {
		t.Fatalf("check says %q, want everything active", check.Says())
	}
	if runner.asked != 1 {
		t.Fatalf("the settings questions were put %d times, want once", runner.asked)
	}
	if runner.answered == nil || runner.answered.Outcome != execution.AfterReplyEnded {
		t.Fatalf("after its answers the settings questions' process came to %+v; want it ended by the runner once the wait after the answers ran out, not waited for until the held output closed", runner.answered)
	}
}

// A timeout says which question was waited on, how many answers had come back,
// and the CLI's last words, after the figures that have to survive a cut line.
func TestASettingsCheckTimeoutSaysWhatItWasWaitingOn(t *testing.T) {
	t.Parallel()
	silent := &scriptedCLI{version: "2.1.286 (Claude Code)", answers: func(string) string { return "" }}
	hung := failingSettingsRunner{scriptedCLI: silent, result: execution.ProcessResult{Status: execution.ProcessTimedOut, Stderr: "waiting for the keychain\n"}}
	_, err := (Backend{Runner: hung, MachineLoad: loadOf(8, 16)}).CheckLaunchSettings(context.Background(), t.TempDir())
	want := "timed out: no answer in 30s, the limit for a load of 8.0 on 16 cores, on 2 tries; asked the settings questions, it last wrote: waiting for the keychain"
	if err == nil || err.Error() != want {
		t.Fatalf("error = %v, want %q", err, want)
	}
	partly := SettingsCheckTimedOutError{Limit: settingsCheckLimit{Limit: 30 * time.Second}, Tries: 1, Asked: "the settings questions", Answered: 2}
	if got := partly.Error(); !strings.HasSuffix(got, "asked the settings questions, 2 of 3 answered, it wrote nothing") {
		t.Fatalf("error = %q, want how many answers had come back", got)
	}
}
