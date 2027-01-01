package claudecode

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/backend/claudecode/claudecodetest"
	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

const testRunID = "run-0123456789abcdef0123456789abcdef"

// readOnlyTestSettings is what a read-only role is passed with --settings: the
// account's memory and claude.ai connectors kept out, reading the services folder
// refused, and nothing else.
func readOnlyTestSettings() string {
	services := servicesBeside(testScratch)
	return `{"autoMemoryEnabled":false,"disableClaudeAiConnectors":true,"permissions":{"deny":["Read(/` + services + `)","Read(/` + services + `/**)"]}}`
}

func TestCheckAvailability(t *testing.T) {
	t.Parallel()

	runner := &fakeRunner{results: []execution.ProcessResult{
		{Status: execution.ProcessSucceeded, ExitCode: 0, Stdout: "2.1.222 (Claude Code)\n"},
		{Status: execution.ProcessFailed, ExitCode: 1, Stdout: `{"loggedIn":false,"authMethod":"none","apiProvider":"firstParty"}`},
	}}
	availability, err := (Backend{Runner: runner}).CheckAvailability(context.Background())
	if err != nil {
		t.Fatalf("CheckAvailability() error = %v", err)
	}
	if !availability.Installed || availability.Authenticated || availability.AuthMethod != "none" || availability.Version != "2.1.222 (Claude Code)" {
		t.Fatalf("CheckAvailability() = %#v", availability)
	}
}

// An executable that is not on PATH is the one case that reads as not
// installed, and it says which PATH it was looked for on: a scheduler started by
// launchd searches one the operator's shell does not have.
func TestCheckAvailabilityMissingCLI(t *testing.T) {
	t.Setenv("PATH", "/nowhere/bin:/also/nowhere")

	availability, err := (Backend{Runner: &fakeRunner{errors: []error{exec.ErrNotFound}}}).CheckAvailability(context.Background())
	if err != nil {
		t.Fatalf("CheckAvailability() error = %v", err)
	}
	if availability.Installed || availability.Missing != "claude was not found on PATH /nowhere/bin:/also/nowhere" {
		t.Fatalf("CheckAvailability() = %#v", availability)
	}
}

// A version check that ran and did not answer is not a missing executable. It is
// an error saying how it went -- out of time and after how long, stopped with
// whatever asked for it, or exited with a status and what it wrote to stderr --
// and never Installed false, which every caller renders as "not installed". The
// cancelled case is factory-flow-pm's first pass, refused on 2026-09-27 as a
// backend that was not installed because the scheduler was stopped under it.
func TestCheckAvailabilitySaysWhatAVersionCheckThatDidNotAnswerCameTo(t *testing.T) {
	t.Parallel()

	stopped, cancel := context.WithCancel(context.Background())
	cancel()
	for _, test := range []struct {
		name      string
		ctx       context.Context
		result    execution.ProcessResult
		want      string
		cancelled bool
	}{
		{
			name:   "timed out",
			ctx:    context.Background(),
			result: execution.ProcessResult{Status: execution.ProcessTimedOut, ExitCode: -1},
			want:   "`claude --version` did not answer and timed out after 10s",
		},
		{
			name:   "exited nonzero",
			ctx:    context.Background(),
			result: execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 2, Stderr: "error: this install\nis damaged\n"},
			want:   "`claude --version` exited with status 2: error: this install is damaged",
		},
		{
			name:   "exited nonzero silently",
			ctx:    context.Background(),
			result: execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 1},
			want:   "`claude --version` exited with status 1 and wrote nothing to stderr",
		},
		{
			name:      "stopped with its caller",
			ctx:       stopped,
			result:    execution.ProcessResult{Status: execution.ProcessCancelled, ExitCode: -1},
			want:      "`claude --version` was stopped before it answered, because what asked for it was stopped: context canceled",
			cancelled: true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			availability, err := (Backend{Runner: &fakeRunner{results: []execution.ProcessResult{test.result}}}).CheckAvailability(test.ctx)
			if err == nil {
				t.Fatalf("CheckAvailability() = %#v, want an error saying what the check came to", availability)
			}
			if !strings.Contains(err.Error(), test.want) || strings.Contains(err.Error(), "not installed") {
				t.Fatalf("CheckAvailability() error = %q, want it to say %q", err, test.want)
			}
			if errors.Is(err, context.Canceled) != test.cancelled {
				t.Fatalf("CheckAvailability() error = %v carries the cancellation: %t, want %t", err, !test.cancelled, test.cancelled)
			}
		})
	}
}

func TestRunParsesStructuredSuccessAndToolActivity(t *testing.T) {
	t.Parallel()

	stream := strings.Join([]string{
		`{"type":"system","subtype":"init","session_id":"session-1","model":"claude-test","permissionMode":"acceptEdits","tools":["Read","Edit"],"capabilities":["msg_lifecycle_v1"]}`,
		`{"type":"assistant","session_id":"session-1","message":{"content":[{"type":"text","text":"working"},{"type":"tool_use","id":"tool-1","name":"Edit","input":{"file_path":"main.go"}}]}}`,
		`{"type":"user","session_id":"session-1","message":{"content":[{"type":"tool_result","tool_use_id":"tool-1","content":"updated","is_error":false}]}}`,
		`{"type":"result","subtype":"success","session_id":"session-1","is_error":false,"result":"done","total_cost_usd":0.01,"usage":{"input_tokens":10},"stop_reason":"end_turn"}`,
	}, "\n") + "\n"
	runner := &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, ExitCode: 0, Stdout: stream}}}
	var events []execution.Event
	result, err := (Backend{Runner: runner, Clock: fixedClock{}}).Run(context.Background(), backendapi.RunRequest{
		RunID:            testRunID,
		Role:             domain.RoleDeveloper,
		ScratchDirectory: testScratch,
		WorkingDirectory: "/worktree",
		Prompt:           "implement the task",
		EventSink: func(event execution.Event) error {
			events = append(events, event)
			return nil
		},
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.IsError || result.FinalText != "done" || result.SessionID != "session-1" || result.LastEvent != 5 {
		t.Fatalf("Run() result = %#v", result)
	}
	// The model the provider resolved the requested selector to is first-class
	// result evidence, not something a caller has to dig out of an event.
	if result.ResolvedModel != "claude-test" {
		t.Fatalf("Run() resolved model = %q, want claude-test", result.ResolvedModel)
	}
	wantTypes := []execution.EventType{
		execution.EventRunStarted,
		execution.EventAgentMessage,
		execution.EventCommandStarted,
		execution.EventCommandCompleted,
		execution.EventRunCompleted,
	}
	gotTypes := make([]execution.EventType, 0, len(events))
	for _, event := range events {
		gotTypes = append(gotTypes, event.Type)
	}
	if !reflect.DeepEqual(gotTypes, wantTypes) {
		t.Fatalf("event types = %#v, want %#v", gotTypes, wantTypes)
	}
	for _, event := range events {
		payload := string(event.Payload)
		if strings.Contains(payload, "main.go") || strings.Contains(payload, "updated") {
			t.Fatalf("tool payload persisted raw input or result content: %s", payload)
		}
	}
	if !strings.Contains(string(events[2].Payload), `"input_bytes"`) || !strings.Contains(string(events[3].Payload), `"content_bytes"`) {
		t.Fatalf("tool events do not retain safe size metadata: started=%s completed=%s", events[2].Payload, events[3].Payload)
	}
	if runner.prompts[0] != "implement the task" {
		t.Fatalf("prompt = %q", runner.prompts[0])
	}
	developer, err := developerSettingsFor([]string{testCache, testScratch}, servicesBeside(testScratch), "")
	if err != nil {
		t.Fatal(err)
	}
	settings, err := settingsFor(developer, true, "/worktree")
	if err != nil {
		t.Fatal(err)
	}
	wantArgs := []string{"-p", "--output-format", "stream-json", "--verbose", "--permission-mode", "acceptEdits", "--name", "yoyodyne-01234567", "--settings", settings, "--setting-sources", "project", "--strict-mcp-config", "--disable-slash-commands", "--tools", "Bash,Read,Edit,Write,Glob,Grep", "--allowedTools", "Bash", "Read", "Edit(/**)", "Write(/**)", "Glob", "Grep"}
	if !reflect.DeepEqual(runner.commands[0].Args, wantArgs) {
		t.Fatalf("args = %#v, want %#v", runner.commands[0].Args, wantArgs)
	}
}

// An invocation's terminal is the only event carrying what it cost, and a run's
// log holds several invocations: the developer's attempts and the reviewer's
// beside them. So the terminal has to say whose invocation it ended, or the
// money on it can only be attributed by guessing from where in the log it sits
// -- which is a fact about the order the harness happened to do things in, and
// silently wrong for any invocation nobody anticipated. What reads this is the
// phase split in internal/runstate.
func TestATerminalNamesTheRoleTheInvocationWasMadeAs(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name    string
		role    domain.AgentRole
		tools   []string
		stream  string
		wanted  execution.EventType
		isError bool
	}{
		{
			name:   "a developer that finished",
			role:   domain.RoleDeveloper,
			stream: `{"type":"result","subtype":"success","session_id":"session-1","is_error":false,"result":"done","total_cost_usd":12.5,"terminal_reason":"end_turn"}`,
			wanted: execution.EventRunCompleted,
		},
		{
			// A failed invocation is priced with the money it spent, so its terminal
			// has to be attributable for the same reason a successful one does.
			name:    "a developer the provider ended badly",
			role:    domain.RoleDeveloper,
			stream:  `{"type":"result","subtype":"error","session_id":"session-1","is_error":true,"result":"API Error","total_cost_usd":1.5,"terminal_reason":"api_error"}`,
			wanted:  execution.EventRunFailed,
			isError: true,
		},
		{
			name:   "a reviewer",
			role:   domain.RoleReviewer,
			tools:  []string{},
			stream: `{"type":"result","subtype":"success","session_id":"session-1","is_error":false,"result":"{}","total_cost_usd":0.75,"terminal_reason":"end_turn"}`,
			wanted: execution.EventRunCompleted,
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			runner := &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, ExitCode: 0, Stdout: testCase.stream + "\n"}}}
			var terminal *execution.Event
			if _, err := (Backend{Runner: runner, Clock: fixedClock{}}).Run(context.Background(), backendapi.RunRequest{
				RunID:            testRunID,
				Role:             testCase.role,
				ScratchDirectory: testScratch,
				WorkingDirectory: "/worktree",
				Prompt:           "do the work",
				AllowedTools:     testCase.tools,
				EventSink: func(event execution.Event) error {
					if event.Type == execution.EventRunCompleted || event.Type == execution.EventRunFailed {
						recorded := event
						terminal = &recorded
					}
					return nil
				},
			}); err != nil {
				t.Fatalf("Run() error = %v", err)
			}
			if terminal == nil {
				t.Fatal("no terminal event was recorded")
			}
			if terminal.Type != testCase.wanted {
				t.Fatalf("terminal type = %q, want %q", terminal.Type, testCase.wanted)
			}
			var payload struct {
				Role    string `json:"role"`
				IsError bool   `json:"is_error"`
			}
			if err := json.Unmarshal(terminal.Payload, &payload); err != nil {
				t.Fatalf("decode terminal payload: %v", err)
			}
			if payload.Role != string(testCase.role) || payload.IsError != testCase.isError {
				t.Fatalf("terminal payload = %s, want role %q", terminal.Payload, testCase.role)
			}
		})
	}
}

// The cache-read share `yoyo cost` reports is decoded off this terminal, by
// internal/runstate, from one object under "usage" on the payload and by the
// provider's own key names. Nothing else in the repository states that the two
// sides agree: a usage object recorded one level deeper, under another key, or
// flattened into the payload would leave every real run reporting no token usage
// at all, while every test on the reading side went on passing against a fixture
// it wrote itself. So the shape is asserted here, where it is written.
//
// The usage object is copied verbatim from a recorded invocation — run
// run-bd535e5ee0027b61fc5b190053699e0b, developing yoyodyne-ifd.84 on
// 2026-08-23, sequence 439 — so what is pinned is what a provider really sends
// rather than the four fields the reader happens to want. The nested breakdowns
// beside them matter: `cache_creation` and each entry of `iterations` repeat the
// same key names, and a reader that descended into either would count the same
// tokens two and three times over.
func TestATerminalCarriesTheProvidersUsageWhereThePriceReaderLooksForIt(t *testing.T) {
	t.Parallel()

	const usage = `{"cache_creation":{"ephemeral_1h_input_tokens":187181,"ephemeral_5m_input_tokens":0},` +
		`"cache_creation_input_tokens":187181,"cache_read_input_tokens":7796697,"inference_geo":"not_available",` +
		`"input_tokens":114,"iterations":[{"cache_creation_input_tokens":31672,"cache_read_input_tokens":118409,` +
		`"input_tokens":7,"output_tokens":1204}],"output_tokens":58231,"service_tier":"standard"}`
	stream := `{"type":"result","subtype":"success","session_id":"session-1","is_error":false,"result":"done",` +
		`"total_cost_usd":12.5,"usage":` + usage + `,"terminal_reason":"end_turn"}`

	runner := &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, ExitCode: 0, Stdout: stream + "\n"}}}
	var terminal *execution.Event
	if _, err := (Backend{Runner: runner, Clock: fixedClock{}}).Run(context.Background(), backendapi.RunRequest{
		RunID:            testRunID,
		Role:             domain.RoleDeveloper,
		ScratchDirectory: testScratch,
		WorkingDirectory: "/worktree",
		Prompt:           "do the work",
		EventSink: func(event execution.Event) error {
			if event.Type == execution.EventRunCompleted {
				recorded := event
				terminal = &recorded
			}
			return nil
		},
	}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if terminal == nil {
		t.Fatal("no terminal event was recorded")
	}
	// Decoded exactly as internal/runstate decodes it: a pointer, so that a
	// terminal carrying no usage at all stays distinguishable from one reporting
	// noughts, and by the provider's key names at the top level of the object.
	var payload struct {
		Usage *struct {
			InputTokens         int64 `json:"input_tokens"`
			OutputTokens        int64 `json:"output_tokens"`
			CacheReadTokens     int64 `json:"cache_read_input_tokens"`
			CacheCreationTokens int64 `json:"cache_creation_input_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(terminal.Payload, &payload); err != nil {
		t.Fatalf("decode terminal payload: %v", err)
	}
	if payload.Usage == nil {
		t.Fatalf(`terminal payload = %s, want the provider's usage object under "usage"`, terminal.Payload)
	}
	if payload.Usage.CacheReadTokens != 7796697 || payload.Usage.CacheCreationTokens != 187181 ||
		payload.Usage.InputTokens != 114 || payload.Usage.OutputTokens != 58231 {
		t.Fatalf("usage = %#v, want the recorded invocation's own top-level figures", *payload.Usage)
	}

	// And a terminal the provider ended without reporting usage records none,
	// rather than an object of noughts. That is the whole reason the reader holds
	// a pointer: an invocation nobody measured must not read as one measured at
	// nothing.
	unpriced := &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, ExitCode: 0, Stdout: `{"type":"result","subtype":"success","session_id":"session-1","is_error":false,"result":"done","total_cost_usd":12.5,"terminal_reason":"end_turn"}` + "\n"}}}
	terminal = nil
	if _, err := (Backend{Runner: unpriced, Clock: fixedClock{}}).Run(context.Background(), backendapi.RunRequest{
		RunID:            testRunID,
		Role:             domain.RoleDeveloper,
		ScratchDirectory: testScratch,
		WorkingDirectory: "/worktree",
		Prompt:           "do the work",
		EventSink: func(event execution.Event) error {
			if event.Type == execution.EventRunCompleted {
				recorded := event
				terminal = &recorded
			}
			return nil
		},
	}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if terminal == nil {
		t.Fatal("no terminal event was recorded")
	}
	payload.Usage = nil
	if err := json.Unmarshal(terminal.Payload, &payload); err != nil {
		t.Fatalf("decode terminal payload: %v", err)
	}
	if payload.Usage != nil {
		t.Fatalf("terminal payload = %s, want no usage object where the provider reported none", terminal.Payload)
	}
}

// What a developer run is given beyond its tools, asserted from the settings
// themselves rather than against the constant that produced them.
//
// The argument comparison above proves developerSettings is what reached the CLI
// and says nothing whatever about what is inside it: written against the same
// constant, it goes on passing on the day either clause is edited out. Both
// clauses are load-bearing and neither is visible in an argument list -- the
// sandbox is what confines Bash, and the PreToolUse hook is what stops
// `bd update --notes` in a developer run destroying a recorded attribution.
//
// Each is matched whole rather than by its words in any order, so what passes is
// the hook nested on the Bash matcher and not three strings that happen to be
// present. That makes this sensitive to how the constant is punctuated, which is
// the intended trade: it is a literal in the same file, and reformatting it is
// something somebody does deliberately and can re-read here.
//
// What it does not prove is that Claude Code accepts the block or that the hook
// fires. That is an end-to-end fact about the provider, checked against the
// installed CLI before every developer starts (settingscheck.go); this asserts
// only what the harness controls: the wiring it hands over.
func TestADeveloperRunIsSandboxedAndCarriesTheAttributionGuard(t *testing.T) {
	t.Parallel()

	settings, err := developerSettingsFor([]string{testCache, testScratch}, servicesBeside(testScratch), "")
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid([]byte(settings)) {
		t.Fatalf("developer settings are not valid JSON, so Claude Code would refuse them: %s", settings)
	}
	sandbox := `"sandbox":{"enabled":true,"failIfUnavailable":true,"allowUnsandboxedCommands":false,`
	if !strings.Contains(developerSettings, sandbox) {
		t.Fatalf("a developer run's Bash is not confined: %s", developerSettings)
	}
	var decoded struct {
		Hooks struct {
			PreToolUse []struct {
				Matcher string `json:"matcher"`
				Hooks   []struct {
					Type    string `json:"type"`
					Command string `json:"command"`
				} `json:"hooks"`
			} `json:"PreToolUse"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal([]byte(settings), &decoded); err != nil {
		t.Fatal(err)
	}
	pre := decoded.Hooks.PreToolUse
	if len(pre) != 1 || pre[0].Matcher != "Bash" || len(pre[0].Hooks) != 1 || pre[0].Hooks[0].Type != "command" {
		t.Fatalf("a developer run carries no PreToolUse guard on Bash, so a `bd update <id> --notes` in one would destroy an attribution unremarked: %s", settings)
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if want := shellQuote(executable) + " goals guard || "; !strings.HasPrefix(pre[0].Hooks[0].Command, want) {
		t.Fatalf("guard command = %q, want it to run this executable's guard, %q, rather than whatever yoyo the run's PATH finds", pre[0].Hooks[0].Command, want)
	}
}

// The guard's hook answers as the guard does when the guard runs, and refuses
// in plain words, with the status Claude Code reads as a block, when the
// executable cannot be run at all -- where a bare command would be a failed
// hook that Claude Code reports and then runs the command anyway.
func TestTheNotesGuardHookRefusesWhenTheGuardCannotRun(t *testing.T) {
	t.Parallel()
	command, err := notesGuardCommand("")
	if err != nil {
		t.Fatal(err)
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	missing := strings.Replace(command, shellQuote(executable), shellQuote(filepath.Join(t.TempDir(), "no-such-yoyo")), 1)
	hook := exec.Command("/bin/sh", "-c", missing)
	hook.Stdin = strings.NewReader(`{"tool_name":"Bash","tool_input":{"command":"ls"}}`)
	var stderr strings.Builder
	hook.Stderr = &stderr
	err = hook.Run()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 2 {
		t.Fatalf("hook with no executable ended %v, want exit status 2, which Claude Code reads as a refusal", err)
	}
	if !strings.Contains(stderr.String(), "This command was refused because the notes guard could not run") {
		t.Fatalf("hook said %q, want the refusal in plain words", stderr.String())
	}

	// A guard that answers is passed through, whatever it answered.
	stub := filepath.Join(t.TempDir(), "yoyo")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\n[ \"$1 $2\" = \"goals guard\" ] && { cat >/dev/null; echo answered; exit 0; }\nexit 9\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	answered := strings.Replace(command, shellQuote(executable), shellQuote(stub), 1)
	out, err := exec.Command("/bin/sh", "-c", answered).Output()
	if err != nil || strings.TrimSpace(string(out)) != "answered" {
		t.Fatalf("hook with a working guard printed %q (%v), want the guard's own answer and status 0", out, err)
	}
}

// A developer's Bash may bind a local port, on a fresh invocation and on a
// resumed one, and that is the whole of what its sandbox opens: the network
// block holds the one grant and nothing that reaches another host or a Unix
// socket, the filesystem block grants the scratch folder and refuses the
// services folder, the only permission rules deny, and commands still cannot leave the
// sandbox. No other role is given the grant.
//
// This reads the settings the CLI was actually passed. That Claude Code turns
// them into a profile under which a bind succeeds is a fact about the CLI, and
// is shown by a developer run's own `make test` passing the tests that start a
// server on 127.0.0.1.
func TestADeveloperSandboxAllowsLocalBindingAndNothingElseFreshOrResumed(t *testing.T) {
	t.Parallel()

	for _, session := range []string{"", "session-1"} {
		runner := &fakeRunner{results: claudeCompletedTurn()}
		if _, err := (Backend{Runner: runner, Clock: fixedClock{}}).Run(context.Background(), backendapi.RunRequest{
			RunID: testRunID, Role: domain.RoleDeveloper, ScratchDirectory: testScratch, WorkingDirectory: t.TempDir(),
			Prompt: "do the work", SessionID: session,
		}); err != nil {
			t.Fatalf("session %q: %v", session, err)
		}
		args := runner.commands[0].Args
		if session != "" {
			if resumed, _ := optionValue(args, "--resume"); resumed != session {
				t.Fatalf("session %q is not resumed: %v", session, args)
			}
		}
		settings := invocationSettings(t, args)
		sandbox, _ := settings["sandbox"].(map[string]any)
		if sandbox["enabled"] != true || sandbox["failIfUnavailable"] != true || sandbox["allowUnsandboxedCommands"] != false {
			t.Fatalf("session %q: the sandbox is not enforced: %v", session, sandbox)
		}
		network, _ := sandbox["network"].(map[string]any)
		if !reflect.DeepEqual(network, map[string]any{"allowLocalBinding": true, "allowAllUnixSockets": false}) {
			t.Fatalf("session %q: sandbox.network = %v, want local binding and no other network grant", session, network)
		}
		for key := range sandbox {
			if !slices.Contains([]string{"enabled", "failIfUnavailable", "allowUnsandboxedCommands", "network", "filesystem"}, key) {
				t.Fatalf("session %q: the sandbox carries %q, which widens it beyond local binding: %v", session, key, sandbox)
			}
		}
		if filesystem, _ := sandbox["filesystem"].(map[string]any); len(filesystem) != 2 || filesystem["allowWrite"] == nil || filesystem["denyRead"] == nil {
			t.Fatalf("session %q: sandbox.filesystem = %v, want the scratch grant and the services denial", session, filesystem)
		}
		if permissions, _ := settings["permissions"].(map[string]any); len(permissions) != 1 || permissions["deny"] == nil {
			t.Fatalf("session %q: the settings carry permission rules beside the services denial, which could widen what Bash may reach or write: %v", session, permissions)
		}
	}

	for _, role := range domain.Roles() {
		if role == domain.RoleDeveloper || !supportedRole(role) {
			continue
		}
		request := backendapi.RunRequest{RunID: testRunID, Role: role, ScratchDirectory: testScratch, WorkingDirectory: t.TempDir(), Prompt: "do the work"}
		runner := &fakeRunner{results: claudeCompletedTurn()}
		if _, err := (Backend{Runner: runner, Clock: fixedClock{}}).Run(context.Background(), request); err != nil {
			t.Fatalf("%s: %v", role, err)
		}
		sandbox, _ := invocationSettings(t, runner.commands[0].Args)["sandbox"].(map[string]any)
		if network, found := sandbox["network"]; found && !reflect.DeepEqual(network, map[string]any{"allowAllUnixSockets": false}) {
			t.Fatalf("%s is given a network grant meant for developers alone: %v", role, network)
		}
	}
}

func TestRunPassesTheRequestedModelAndReportsWhatServedIt(t *testing.T) {
	t.Parallel()

	stream := strings.Join([]string{
		`{"type":"system","subtype":"init","session_id":"session-1","model":"claude-opus-5-20260514"}`,
		`{"type":"result","subtype":"success","session_id":"session-1","is_error":false,"result":"done","model":"ignored-late-model"}`,
	}, "\n") + "\n"
	runner := &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, ExitCode: 0, Stdout: stream}}}
	result, err := (Backend{Runner: runner, Clock: fixedClock{}}).Run(context.Background(), backendapi.RunRequest{
		RunID:            testRunID,
		Role:             domain.RoleDeveloper,
		ScratchDirectory: testScratch,
		WorkingDirectory: "/worktree",
		Prompt:           "implement the task",
		Model:            "opus",
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	// A floating alias is requested; the model the run actually started on is
	// what gets recorded, and a later event cannot rewrite it.
	if result.ResolvedModel != "claude-opus-5-20260514" {
		t.Fatalf("Run() resolved model = %q", result.ResolvedModel)
	}
	var sawModel bool
	for index, arg := range runner.commands[0].Args {
		if arg == "--model" && index+1 < len(runner.commands[0].Args) && runner.commands[0].Args[index+1] == "opus" {
			sawModel = true
		}
	}
	if !sawModel {
		t.Fatalf("args did not pass the requested selector: %#v", runner.commands[0].Args)
	}
}

func TestRunKeepsTheDecidedResultWhenTheProviderKeepsWriting(t *testing.T) {
	t.Parallel()

	// The provider legitimately writes after its terminal result. The outcome is
	// already decided, so the trailing events are recorded as evidence and must
	// not rewrite the result, session, model, usage, or cost.
	stream := strings.Join([]string{
		`{"type":"system","subtype":"init","session_id":"session-1","model":"claude-test"}`,
		`{"type":"result","subtype":"success","session_id":"session-1","is_error":false,"result":"done","total_cost_usd":0.25,"usage":{"input_tokens":10},"terminal_reason":"end_turn"}`,
		`{"type":"rate_limit_event","session_id":"session-2","subtype":"upgrade"}`,
		`{"type":"assistant","session_id":"session-2","message":{"content":[{"type":"text","text":"trailing chatter"}]}}`,
		`{"type":"system","subtype":"init","session_id":"session-2","model":"late-model"}`,
		`{"type":"result","session_id":"session-2","result":"","terminal_reason":"","usage":{}}`,
	}, "\n") + "\n"
	var events []execution.Event
	result, err := (Backend{Runner: &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, ExitCode: 0, Stdout: stream}}}, Clock: fixedClock{}}).Run(context.Background(), backendapi.RunRequest{
		RunID:            testRunID,
		Role:             domain.RoleDeveloper,
		ScratchDirectory: testScratch,
		WorkingDirectory: "/worktree",
		Prompt:           "implement the task",
		EventSink: func(event execution.Event) error {
			events = append(events, event)
			return nil
		},
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.IsError || result.FinalText != "done" || result.StopReason != "end_turn" {
		t.Fatalf("Run() result = %#v", result)
	}
	if result.SessionID != "session-1" || result.ResolvedModel != "claude-test" || result.CostUSD != 0.25 || string(result.Usage) != `{"input_tokens":10}` {
		t.Fatalf("trailing events rewrote the terminal envelope: %#v", result)
	}
	// The trailing events stay in the stream so a late notice such as a usage
	// limit is still diagnosable, and the sequence checkpoint covers them. The
	// last of them is a nested agent finishing after the parent did, which is
	// recorded like the rest and is not a second terminal.
	if len(events) != 6 || result.LastEvent != 6 {
		t.Fatalf("events = %d, last event = %d, want 6 events recorded", len(events), result.LastEvent)
	}
	if !strings.Contains(string(events[2].Payload), "rate_limit_event") {
		t.Fatalf("post-result event payload = %s", events[2].Payload)
	}
	if !strings.Contains(string(events[3].Payload), "trailing chatter") {
		t.Fatalf("post-result message payload = %s", events[3].Payload)
	}
}

// TestRunHonorsTheParentTerminalWhenANestedAgentFinishesFirst replays the
// stream that killed run-841f5ee1866addb533c02a30e67f001a. Its developer had
// spawned subagents, one finished, and its completion arrived in the parent's
// stream as a result envelope — which the parser of the day took for this
// invocation's terminal, so the real terminal was rejected as a second one and
// a finished piece of work was thrown away.
//
// The fixture is what the run recorded. The provider's raw stdout is
// deliberately not retained (see Backend.Run), so the envelopes are rebuilt from
// the normalized events: the system init at sequence 1185, the nested result at
// 1186 with its usage object byte for byte, and the second init at 1187, each
// carrying only fields the record actually holds. The parent's own terminal is
// the one thing that cannot be recovered — the guard fired before it was
// recorded — so it is written here in the shape every genuine terminal in that
// history has.
func TestRunHonorsTheParentTerminalWhenANestedAgentFinishesFirst(t *testing.T) {
	t.Parallel()

	stream, err := os.ReadFile("testdata/run-841f5ee1-nested-agent-result.jsonl")
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	var events []execution.Event
	result, err := (Backend{Runner: &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, ExitCode: 0, Stdout: string(stream)}}}, Clock: fixedClock{}}).Run(context.Background(), backendapi.RunRequest{
		RunID:            testRunID,
		Role:             domain.RoleDeveloper,
		ScratchDirectory: testScratch,
		WorkingDirectory: "/worktree",
		Prompt:           "resolve the review findings",
		EventSink: func(event execution.Event) error {
			events = append(events, event)
			return nil
		},
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	// The parent's terminal decides the invocation: its text, its reason, its
	// cost. None of that survives if the nested result is taken for a terminal,
	// because the first result seen is the one every later field defers to.
	if result.IsError || result.FinalText != "All three findings resolved." || result.StopReason != "completed" {
		t.Fatalf("Run() result = %#v", result)
	}
	if result.CostUSD != 9.410398 || result.ResolvedModel != "claude-opus-5" {
		t.Fatalf("the nested result displaced the terminal envelope: %#v", result)
	}
	// A nested result is recorded rather than dropped — it is the only evidence
	// a subagent ran at all — but as stream noise, not as this run completing.
	wantTypes := []execution.EventType{
		execution.EventProcessOutput,
		execution.EventRunStarted,
		execution.EventProcessOutput,
		execution.EventRunStarted,
		execution.EventAgentMessage,
		execution.EventRunCompleted,
	}
	gotTypes := make([]execution.EventType, 0, len(events))
	for _, event := range events {
		gotTypes = append(gotTypes, event.Type)
	}
	if !reflect.DeepEqual(gotTypes, wantTypes) {
		t.Fatalf("event types = %#v, want %#v", gotTypes, wantTypes)
	}
	if !strings.Contains(string(events[2].Payload), `"provider_type":"result"`) {
		t.Fatalf("nested result payload = %s", events[2].Payload)
	}
}

// duplicateTerminalStream replays what killed run-e2b8d016, developing
// yoyodyne-ifd.117.1 on 2026-08-23: the provider ended one invocation twice, and
// the parser of the day rejected the second as a malformed stream, which failed
// a run whose change was all but finished. Recovering it took a triage rerun at
// triage-grant price.
//
// The envelopes are written rather than recorded. The provider's raw stdout is
// deliberately not retained (see Backend.Run), and the parse error ended the
// invocation before anything past the first terminal reached the event log, so
// what the record holds of the duplicate is its existence. It is therefore
// written in the shape a genuine terminal has.
//
// Its first terminal is clean and carries the invocation's own marks, so this
// stream is the answered case: the first terminal is the invocation's answer and
// the second is recorded without relaunching anything.
func duplicateTerminalStream() string {
	terminal := `{"type":"result","subtype":"success","session_id":"session-1","is_error":false,"result":"Reconciled the disposition table.","total_cost_usd":7.5,"usage":{"input_tokens":10},"terminal_reason":"completed"}`
	return strings.Join([]string{
		`{"type":"system","subtype":"init","session_id":"session-1","model":"claude-opus-5"}`,
		`{"type":"assistant","session_id":"session-1","message":{"content":[{"type":"text","text":"Reconciled the disposition table."}]}}`,
		terminal,
		terminal,
	}, "\n") + "\n"
}

// runStream drives one provider stream through the backend and returns what the
// invocation answered with and everything it recorded on the way.
func runStream(t *testing.T, stream string, prompt string) (backendapi.RunResult, []execution.Event) {
	t.Helper()
	var events []execution.Event
	result, err := (Backend{
		Runner: &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, ExitCode: 0, Stdout: stream}}},
		Clock:  fixedClock{},
	}).Run(context.Background(), backendapi.RunRequest{
		RunID:            testRunID,
		Role:             domain.RoleDeveloper,
		ScratchDirectory: testScratch,
		WorkingDirectory: "/worktree",
		Prompt:           prompt,
		EventSink: func(event execution.Event) error {
			events = append(events, event)
			return nil
		},
	})
	// Nothing about a duplicate terminal is unreadable, so nothing about it may
	// end the run with a parse error.
	if err != nil {
		t.Fatalf("Run() error = %v, want a duplicate terminal to be reported rather than to fail the stream", err)
	}
	return result, events
}

// findAnomaly returns the one event recording a duplicate terminal, and fails
// where there is not exactly one: an anomaly recorded twice and an anomaly
// recorded not at all are both answers this behaviour must not give.
func findAnomaly(t *testing.T, events []execution.Event) execution.Event {
	t.Helper()
	var found []execution.Event
	for _, event := range events {
		if strings.Contains(string(event.Payload), `"anomaly":"`+duplicateTerminalReason+`"`) {
			found = append(found, event)
		}
	}
	if len(found) != 1 {
		t.Fatalf("duplicate terminal anomalies recorded = %d, want exactly one", len(found))
	}
	if found[0].Type != execution.EventProcessOutput {
		t.Fatalf("duplicate terminal recorded as %q, want stream noise rather than a second completion", found[0].Type)
	}
	return found[0]
}

// An invocation whose first terminal was a clean result carrying its own marks
// has been answered, and the answer is that terminal. A second one is the
// provider saying something after it had already said what it came to say: it is
// recorded as the anomaly it is, and nothing is asked again.
func TestADuplicateTerminalAfterACleanOneIsRecordedWithoutRelaunching(t *testing.T) {
	t.Parallel()

	result, events := runStream(t, duplicateTerminalStream(), "reconcile the disposition table")
	// The whole of what the relaunch path reads: internal/orchestrator takes a
	// death only where a transient failure is reported beside an invocation that
	// failed, so an answered invocation is asked again by nothing.
	if result.TransientFailure != nil || result.IsError {
		t.Fatalf("Run() asked for a relaunch of an invocation that had answered: %#v", result)
	}
	// The first terminal is the answer: its text, its reason, and the session a
	// later round of this run continues in.
	if result.FinalText != "Reconciled the disposition table." || result.StopReason != "completed" {
		t.Fatalf("Run() result = %#v, want the first terminal's own answer", result)
	}
	if result.SessionID != "session-1" || result.ResolvedModel != "claude-opus-5" || result.CostUSD != 7.5 {
		t.Fatalf("the duplicate terminal displaced the decided result: %#v", result)
	}
	// Nothing about this is a refusal, and reading it as one would park the run
	// waiting for a condition nobody named.
	if result.ServerOverload != nil || result.UsageLimit != nil {
		t.Fatalf("a duplicate terminal became a refusal: overload=%#v limit=%#v", result.ServerOverload, result.UsageLimit)
	}
	// The anomaly is recorded whole, because a dialect that drifted cannot be
	// diagnosed from a record that kept only the fact that it drifted, and it
	// says which way it was read.
	if len(events) != 4 {
		t.Fatalf("events = %d, want the duplicate recorded beside the three the invocation produced", len(events))
	}
	anomaly := string(findAnomaly(t, events).Payload)
	for _, want := range []string{`"answered_by_first_terminal":true`, `"terminal_reason":"completed"`, `"total_cost_usd":7.5`} {
		if !strings.Contains(anomaly, want) {
			t.Fatalf("duplicate terminal payload is missing %s: %s", want, anomaly)
		}
	}
}

// TestAFinishedDeveloperIsNotInvokedAgainOnASecondTerminal replays the stream
// shape run-f3755e3fb4f8148277ed7bcae48b2fc0 recorded while developing
// yoyodyne-ifd.425. The developer finished its round, the CLI's leftover
// background watchers woke the session after its terminal, the agent answered a
// second time, and the harness read the second terminal as an invocation it
// could not trust and relaunched a developer that had nothing left to do.
//
// The fixture is rebuilt from the normalized events the run recorded, because
// the provider's raw stdout is deliberately not retained (see Backend.Run).
// Every envelope carries the field values the record holds, including each
// result's usage object; what is elided is the tools list on the init events,
// which nothing here reads.
func TestAFinishedDeveloperIsNotInvokedAgainOnASecondTerminal(t *testing.T) {
	t.Parallel()

	stream, err := os.ReadFile("testdata/run-f3755e3f-second-terminal.jsonl")
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	result, events := runStream(t, string(stream), "resolve the review findings")

	// No relaunch. The relaunch is asked for by a transient failure beside a
	// failed invocation, and this is neither.
	if result.TransientFailure != nil || result.IsError {
		t.Fatalf("Run() asked for a relaunch of a developer that had finished: %#v", result)
	}
	if result.ServerOverload != nil || result.UsageLimit != nil || result.ProviderOutage != nil {
		t.Fatalf("a second terminal became a refusal: %#v", result)
	}
	// The answer is the first terminal's. Its cost carries what the second
	// terminal added, since the provider charged for that turn too.
	if result.StopReason != "completed" || math.Abs(result.CostUSD-44.8557805000001) > 1e-9 {
		t.Fatalf("Run() result = %#v, want the first terminal's own answer priced with the second's increment", result)
	}
	if !strings.HasPrefix(result.FinalText, "`make check` passed on the finished tree") {
		t.Fatalf("FinalText = %q, want the first terminal's own text", result.FinalText)
	}
	if result.SessionID != "6c07cbe3-a25d-4c89-a6a4-e62c3ab9b437" || result.ResolvedModel != "claude-opus-5" {
		t.Fatalf("the second terminal displaced the decided result: %#v", result)
	}
	// One invocation in the log. The bare result envelope between the two
	// terminals is a nested agent's and is stream noise; the second terminal is
	// the anomaly.
	var completions int
	for _, event := range events {
		if event.Type == execution.EventRunCompleted || event.Type == execution.EventRunFailed {
			completions++
		}
	}
	if completions != 1 {
		t.Fatalf("invocations recorded as ending = %d, want the one the stream answered with", completions)
	}
	anomaly := string(findAnomaly(t, events).Payload)
	for _, want := range []string{`"answered_by_first_terminal":true`, `"terminal_reason":"completed"`, `"total_cost_usd":44.8557805000001`} {
		if !strings.Contains(anomaly, want) {
			t.Fatalf("second terminal payload is missing %s: %s", want, anomaly)
		}
	}
}

// Where the first terminal did not answer the invocation, neither ending can be
// told from the other and the invocation is not trusted to have produced one at
// all. That is the relaunch the harness has always made: a transient death
// reissued in the same worktree and the same session, against the run's own
// budget, rather than a parse error that ends the run.
func TestADuplicateTerminalStillRelaunchesWhenTheFirstEndingCannotBeTrusted(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name  string
		first string
		want  string
	}{
		{
			// The provider reported a failure. What the second terminal then
			// contradicts is a verdict, so which of the two this invocation ended
			// on decides whether anything went wrong at all.
			name:  "the first terminal reported a failure",
			first: `{"type":"result","subtype":"error","session_id":"session-1","is_error":true,"result":"something went wrong","terminal_reason":"api_error","total_cost_usd":7.5,"usage":{}}`,
			want:  `the provider ended this invocation twice, first with "api_error" and again with "completed"`,
		},
		{
			// No ending named. An ending without one is an ending whose
			// provenance is exactly what the duplicate puts in question.
			name:  "the first terminal named no ending",
			first: `{"type":"result","subtype":"success","session_id":"session-1","is_error":false,"result":"Reconciled the disposition table.","total_cost_usd":7.5,"usage":{}}`,
			want:  `the provider ended this invocation twice, first with no terminal reason and again with "completed"`,
		},
		{
			// No text. A terminal that said nothing is the shape a subagent's
			// completion arrives in, one mark short of the nested-agent test.
			name:  "the first terminal carried no text",
			first: `{"type":"result","subtype":"success","session_id":"session-1","is_error":false,"result":"","terminal_reason":"completed","total_cost_usd":7.5,"usage":{}}`,
			want:  `the provider ended this invocation twice, first with "completed" and again with "completed"`,
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			stream := strings.Join([]string{
				`{"type":"system","subtype":"init","session_id":"session-1","model":"claude-opus-5"}`,
				testCase.first,
				`{"type":"result","subtype":"success","session_id":"session-1","is_error":false,"result":"Reconciled the disposition table.","total_cost_usd":7.5,"usage":{},"terminal_reason":"completed"}`,
			}, "\n") + "\n"
			result, events := runStream(t, stream, "reconcile the disposition table")
			if result.TransientFailure == nil {
				t.Fatalf("Run() reported no transient failure, so nothing would relaunch: %#v", result)
			}
			// Both endings travel with the death, because which of them was this
			// invocation's is exactly what the duplicate makes unanswerable.
			if result.TransientFailure.Detail != testCase.want {
				t.Fatalf("transient failure detail = %q, want %q", result.TransientFailure.Detail, testCase.want)
			}
			// Neither of the provider's own reasons is the recorded one: the
			// harness names the anomaly rather than picking an ending it cannot
			// tell apart. The session the relaunch continues in is intact.
			if !result.IsError || result.StopReason != duplicateTerminalReason || result.SessionID != "session-1" {
				t.Fatalf("Run() result = %#v, want a failed invocation stopped by %q", result, duplicateTerminalReason)
			}
			anomaly := string(findAnomaly(t, events).Payload)
			if !strings.Contains(anomaly, `"answered_by_first_terminal":false`) {
				t.Fatalf("duplicate terminal payload does not say it was not answered: %s", anomaly)
			}
		})
	}
}

// An overload is the transient death the harness already has a wait for, and the
// two answers are never reported together. A duplicate arriving after one leaves
// that wait to answer the invocation rather than adding a second answer beside
// it.
func TestRunLeavesADuplicateTerminalAfterAnOverloadToTheWait(t *testing.T) {
	t.Parallel()

	duplicated, err := json.Marshal(map[string]any{
		"type":            "result",
		"subtype":         "error",
		"session_id":      "session-1",
		"is_error":        true,
		"terminal_reason": "api_error",
		"result":          overloadedMessage,
		"usage":           map[string]any{},
	})
	if err != nil {
		t.Fatalf("Marshal() duplicate terminal error = %v", err)
	}
	result, _ := runUsageLimitStream(t, terminalErrorStream("api_error", overloadedMessage)+string(duplicated)+"\n")
	if result.ServerOverload == nil {
		t.Fatalf("Run() lost the overload behind the duplicate: %#v", result)
	}
	if result.TransientFailure != nil {
		t.Fatalf("an overload was also reported as a transient death: %#v", result.TransientFailure)
	}
}

// An exhausted limit is the other refusal the harness answers with a wait, and
// unlike an overload it is still moving while the stream runs: the provider
// re-reports as the limit changes, and a serving report supersedes an exhausted
// one. Which answer the invocation carries is therefore decided from the whole
// stream rather than from the order two envelopes happened to arrive in.
func TestRunLeavesADuplicateTerminalBesideAnExhaustedLimitToTheWait(t *testing.T) {
	t.Parallel()

	const exhausted = `{"status":"rejected","resetsAt":1755300000,"rateLimitType":"five_hour"}`
	const duplicate = `{"type":"result","subtype":"error","session_id":"session-1","is_error":true,"terminal_reason":"usage_limit","result":"limit reached","usage":{}}` + "\n"
	const lifted = `{"type":"rate_limit_event","session_id":"session-1","rate_limit_info":{"status":"allowed","rateLimitType":"five_hour"}}` + "\n"

	for _, testCase := range []struct {
		name     string
		stream   string
		wantWait bool
	}{
		{
			// The account will not serve another attempt, so relaunching into it
			// would spend the run's budget on invocations the provider has already
			// declined. The wait reissues into the same worktree and the same
			// session the relaunch would have continued, and costs no attempt.
			name:     "a limit still refusing when the stream ends",
			stream:   usageLimitStream(exhausted) + duplicate,
			wantWait: true,
		},
		{
			// Nothing is left to wait out, so the duplicate is answered the way it
			// is answered on its own. Deciding at the end is what makes this
			// independent of the order the two arrived in.
			name:     "a limit that lifted after the duplicate arrived",
			stream:   usageLimitStream(exhausted) + duplicate + lifted,
			wantWait: false,
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			result, _ := runUsageLimitStream(t, testCase.stream)
			// Whichever answer it carries, the invocation is not trusted to have
			// produced one of its own.
			if !result.IsError || result.StopReason != duplicateTerminalReason {
				t.Fatalf("Run() result = %#v, want a failed invocation stopped by %q", result, duplicateTerminalReason)
			}
			if testCase.wantWait {
				if result.UsageLimit == nil {
					t.Fatalf("Run() lost the exhausted limit behind the duplicate: %#v", result)
				}
				// Two answers to one invocation is one answer too many: which one a
				// run took would depend on the order the caller read them.
				if result.TransientFailure != nil {
					t.Fatalf("a duplicate beside an exhausted limit was also reported as a relaunch: %#v", result.TransientFailure)
				}
				return
			}
			if result.UsageLimit != nil {
				t.Fatalf("a limit that had lifted was still reported as refusing: %#v", result.UsageLimit)
			}
			if result.TransientFailure == nil {
				t.Fatalf("Run() reported no transient failure, so nothing would relaunch: %#v", result)
			}
		})
	}
}

func TestRunClassifiesProviderError(t *testing.T) {
	t.Parallel()

	stream := strings.Join([]string{
		`{"type":"system","subtype":"init","session_id":"session-1","model":"claude-test"}`,
		`{"type":"assistant","session_id":"session-1","message":{"content":[{"type":"text","text":"Not logged in"}]}}`,
		`{"type":"result","subtype":"success","session_id":"session-1","is_error":true,"terminal_reason":"api_error","result":"Not logged in","total_cost_usd":0,"usage":{}}`,
	}, "\n") + "\n"
	result, err := (Backend{Runner: &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessFailed, ExitCode: 1, Stdout: stream}}}}).Run(context.Background(), backendapi.RunRequest{
		RunID:            testRunID,
		Role:             domain.RoleDeveloper,
		ScratchDirectory: testScratch,
		WorkingDirectory: "/worktree",
		Prompt:           "implement",
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if !result.IsError || result.StopReason != "api_error" || result.FinalText != "Not logged in" {
		t.Fatalf("Run() result = %#v", result)
	}
}

func TestRunRedactsDecodedProviderStringsContainingJSONEscapes(t *testing.T) {
	t.Parallel()

	secret := "quoted\"and\\slashed"
	assistant, err := json.Marshal(map[string]any{
		"type":       "assistant",
		"session_id": "session-1",
		"message": map[string]any{"content": []map[string]any{{
			"type": "text",
			"text": "working with " + secret,
		}}},
	})
	if err != nil {
		t.Fatalf("Marshal() assistant error = %v", err)
	}
	completed, err := json.Marshal(map[string]any{
		"type":       "result",
		"subtype":    "success",
		"session_id": "session-1",
		"is_error":   false,
		"result":     "done with " + secret,
		"usage":      map[string]any{"provider_note": secret},
	})
	if err != nil {
		t.Fatalf("Marshal() result error = %v", err)
	}
	stream := string(assistant) + "\n" + string(completed) + "\n"
	if strings.Contains(stream, secret) {
		t.Fatal("test stream did not JSON-escape the secret")
	}
	var events []execution.Event
	result, err := (Backend{Runner: &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, Stdout: stream}}}}).Run(context.Background(), backendapi.RunRequest{
		RunID:            testRunID,
		Role:             domain.RoleDeveloper,
		ScratchDirectory: testScratch,
		WorkingDirectory: "/worktree",
		Prompt:           "implement",
		RedactValues:     []string{secret},
		EventSink: func(event execution.Event) error {
			events = append(events, event)
			return nil
		},
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if strings.Contains(result.FinalText, secret) || !strings.Contains(result.FinalText, "[REDACTED]") {
		t.Fatalf("FinalText = %q", result.FinalText)
	}
	if result.Process.Stdout != "" {
		t.Fatalf("raw provider JSON was retained: %q", result.Process.Stdout)
	}
	var usage any
	if err := json.Unmarshal(result.Usage, &usage); err != nil {
		t.Fatalf("Unmarshal() usage error = %v", err)
	}
	if strings.Contains(fmt.Sprint(usage), secret) {
		t.Fatalf("usage persisted decoded secret: %s", result.Usage)
	}
	for _, event := range events {
		var payload any
		if err := json.Unmarshal(event.Payload, &payload); err != nil {
			t.Fatalf("Unmarshal() event payload error = %v", err)
		}
		if strings.Contains(fmt.Sprint(payload), secret) {
			t.Fatalf("event persisted decoded secret: %s", event.Payload)
		}
	}
}

func TestRunRejectsMalformedOrIncompleteStream(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name   string
		stream string
		want   string
	}{
		{name: "malformed", stream: "{\n", want: "decode stream event"},
		{name: "missing type", stream: "{}\n", want: "type is required"},
		{name: "no result", stream: `{"type":"system","subtype":"init","session_id":"session-1"}` + "\n", want: "without a result"},
		// A second terminal result is deliberately not in this class. It is a
		// stream this parser can read perfectly well, saying something the
		// provider's dialect should not say, and it is answered by its first
		// terminal or by a relaunch —
		// TestADuplicateTerminalStillRelaunchesWhenTheFirstEndingCannotBeTrusted.
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			_, err := (Backend{Runner: &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, ExitCode: 0, Stdout: test.stream}}}}).Run(context.Background(), backendapi.RunRequest{
				RunID: testRunID, Role: domain.RoleDeveloper, ScratchDirectory: testScratch, WorkingDirectory: "/worktree", Prompt: "implement",
			})
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("Run() error = %v, want %q", err, test.want)
			}
		})
	}
}

func TestRunClassifiesCancellation(t *testing.T) {
	t.Parallel()

	result, err := (Backend{Runner: &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessCancelled, ExitCode: -1}}}}).Run(context.Background(), backendapi.RunRequest{
		RunID: testRunID, Role: domain.RoleDeveloper, ScratchDirectory: testScratch, WorkingDirectory: "/worktree", Prompt: "implement",
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if !result.IsError || result.StopReason != string(execution.ProcessCancelled) {
		t.Fatalf("Run() result = %#v", result)
	}
}

// What a stream cut off mid-turn actually leaves on the result, field by field,
// because a caller now decides something from it: a delivery to the development
// manager gives its attempt back on a turn that produced no answer, and which
// fields prove that is the whole of whether the give-back reaches the case it
// was written for.
//
// The session identifier is the trap. It is recorded from the first envelope
// carrying one — the init event, which arrives before the model has done
// anything — so a killed turn has one, and reading it as evidence the
// invocation ended would make every such turn look answered. What only a
// terminal leaves is the answer text and the priced cost.
func TestRunLeavesAKilledTurnCarryingNoAnswer(t *testing.T) {
	t.Parallel()

	// The provider opened the session and said nothing else before the process
	// group was torn down under it.
	stream := `{"type":"system","subtype":"init","session_id":"session-1","model":"claude-test"}` + "\n"
	result, err := (Backend{StateRoot: testState, Runner: &fakeRunner{results: []execution.ProcessResult{{
		Status: execution.ProcessCancelled, ExitCode: -1, Stdout: stream,
	}}}, Clock: fixedClock{}}).Run(context.Background(), backendapi.RunRequest{
		RunID: testRunID, Role: domain.RoleDevelopmentManager, WorkingDirectory: "/worktree", Prompt: "judge this stoppage",
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.Process.Status != execution.ProcessCancelled {
		t.Fatalf("process status = %q, want the cancellation carried on the result", result.Process.Status)
	}
	// The session is on the result despite nothing having been answered in it.
	if result.SessionID != "session-1" {
		t.Fatalf("session = %q, want the one the init event named", result.SessionID)
	}
	// And nothing a terminal writes is: no answer of hers, and no priced cost.
	if result.FinalText != "" || result.CostReported {
		t.Fatalf("final text = %q, cost reported = %v, want a turn that reached no terminal", result.FinalText, result.CostReported)
	}
	// The failure a person reads is the one the twelve abandoned escalations of
	// yoyodyne-ifd.250 all carried.
	if result.DescribeFailure() != string(execution.ProcessCancelled) {
		t.Fatalf("described failure = %q, want the sentence those records carried", result.DescribeFailure())
	}
}

// The two ways the harness stops a provider invocation on time are reported
// apart, so nothing downstream has to guess whether the process was working.
func TestRunClassifiesAStallApartFromAnExhaustedBudget(t *testing.T) {
	t.Parallel()

	for _, status := range []execution.ProcessStatus{execution.ProcessStalled, execution.ProcessTimedOut} {
		t.Run(string(status), func(t *testing.T) {
			t.Parallel()

			result, err := (Backend{Runner: &fakeRunner{results: []execution.ProcessResult{{Status: status, ExitCode: -1}}}}).Run(context.Background(), backendapi.RunRequest{
				RunID: testRunID, Role: domain.RoleDeveloper, ScratchDirectory: testScratch, WorkingDirectory: "/worktree", Prompt: "implement",
			})
			if err != nil {
				t.Fatalf("Run() error = %v", err)
			}
			if !result.IsError || result.StopReason != string(status) {
				t.Fatalf("Run() result = %#v, want the stop named as %q", result, status)
			}
		})
	}
}

// A provider invocation is bounded by both questions: whether it is doing
// anything, which the idle bound answers far sooner, and whether it is worth
// continuing, which the total budget answers.
func TestRunBoundsAProviderInvocationByActivityAndByTotalBudget(t *testing.T) {
	t.Parallel()

	runner := &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, ExitCode: 0,
		Stdout: `{"type":"result","subtype":"success","session_id":"session-1","is_error":false,"result":"done"}` + "\n"}}}
	if _, err := (Backend{Runner: runner}).Run(context.Background(), backendapi.RunRequest{
		RunID: testRunID, Role: domain.RoleDeveloper, ScratchDirectory: testScratch, WorkingDirectory: "/worktree", Prompt: "implement",
	}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	command := runner.commands[0]
	if command.IdleTimeout != defaultIdleTimeout || command.Timeout != defaultTimeout {
		t.Fatalf("command bounds = idle %s, total %s; want %s and %s", command.IdleTimeout, command.Timeout, defaultIdleTimeout, defaultTimeout)
	}
	// The bound on being stuck has to be far shorter than the bound on being
	// unproductive, or the first is answered by the second all over again.
	if command.IdleTimeout >= command.Timeout {
		t.Fatalf("idle bound %s is not shorter than the total budget %s", command.IdleTimeout, command.Timeout)
	}
}

func TestRunReportsEventSinkFailure(t *testing.T) {
	t.Parallel()

	stream := `{"type":"system","subtype":"init","session_id":"session-1"}` + "\n"
	_, err := (Backend{Runner: &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, ExitCode: 0, Stdout: stream}}}}).Run(context.Background(), backendapi.RunRequest{
		RunID: testRunID, Role: domain.RoleDeveloper, ScratchDirectory: testScratch, WorkingDirectory: "/worktree", Prompt: "implement",
		EventSink: func(execution.Event) error { return errors.New("disk full") },
	})
	if err == nil || !strings.Contains(err.Error(), "disk full") {
		t.Fatalf("Run() error = %v", err)
	}
}

func TestRunKeepsReviewersReadOnly(t *testing.T) {
	t.Parallel()

	stream := `{"type":"result","subtype":"success","session_id":"session-1","is_error":false,"result":"{\"decision\":\"approve\",\"summary\":\"fine\"}"}` + "\n"
	runner := &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, ExitCode: 0, Stdout: stream}}}
	if _, err := (Backend{StateRoot: testState, Runner: runner, Clock: fixedClock{}}).Run(context.Background(), backendapi.RunRequest{
		RunID: testRunID, Role: domain.RoleReviewer, WorkingDirectory: "/worktree", Prompt: "review",
	}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	settings, err := reviewerSettings("/worktree", servicesBeside(testScratch))
	if err != nil {
		t.Fatal(err)
	}
	settings, err = settingsFor(settings, false, "/worktree")
	if err != nil {
		t.Fatal(err)
	}
	wantArgs := []string{"-p", "--output-format", "stream-json", "--verbose", "--permission-mode", "manual", "--name", "yoyodyne-01234567", "--settings", settings, "--setting-sources", "", "--strict-mcp-config", "--disable-slash-commands", "--exclude-dynamic-system-prompt-sections", "--tools", "Read,Glob,Grep,Bash", "--append-system-prompt-file", runner.instructions[0].Path}
	if got := runner.instructions[0].Text; got != reviewerToolsNote {
		t.Fatalf("the reviewer was given the instructions %q, want the note on its tools", got)
	}
	// No --safe-mode: it turns off hooks, and the guard in front of the
	// reviewer's tools is one (readguard.go).
	if !reflect.DeepEqual(runner.commands[0].Args, wantArgs) {
		t.Fatalf("args = %#v, want %#v", runner.commands[0].Args, wantArgs)
	}
	if runner.commands[0].Dir != "/worktree" {
		t.Fatalf("the reviewer ran in %q, want the worktree it reads", runner.commands[0].Dir)
	}
	for _, want := range []string{"GIT_OPTIONAL_LOCKS=0", "GIT_PAGER=cat"} {
		if !slices.Contains(runner.commands[0].Env, want) {
			t.Fatalf("the reviewer's environment carries no %s, so a read could rewrite what it reads: %#v", want, runner.commands[0].Env)
		}
	}

	for _, test := range []struct {
		name    string
		request backendapi.RunRequest
		want    string
	}{
		{
			name:    "write tool",
			request: backendapi.RunRequest{AllowedTools: []string{"Read", "Edit"}},
			want:    "cannot be granted tools",
		},
		{
			name:    "command execution",
			request: backendapi.RunRequest{AllowedTools: []string{"Bash"}},
			want:    "cannot be granted tools",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			request := test.request
			request.RunID, request.Role, request.WorkingDirectory, request.Prompt = testRunID, domain.RoleReviewer, "/worktree", "review"
			blocked := &fakeRunner{}
			if _, err := (Backend{StateRoot: testState, Runner: blocked}).Run(context.Background(), request); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("Run() error = %v, want it to contain %q", err, test.want)
			}
			if len(blocked.commands) != 0 {
				t.Fatalf("a rejected reviewer run still started %d process(es)", len(blocked.commands))
			}
		})
	}
}

// A one-shot invocation's whole hope of reading anything back from the
// provider's cache is the prefix it shares with the last one, and Claude Code
// puts the working directory into the cached system prompt above whatever the
// harness appends. A review runs in the developer's worktree, so that one
// section is unique per review and takes the review contract, the persona, and
// every other identical byte behind it off the shared prefix -- which is exactly
// what the recorded runs showed: a cache read of nothing on every review while
// each wrote its whole prompt into the cache.
//
// The developer is deliberately not given it. Its session re-reads its own
// conversation on every turn and already reads nearly all of its input from the
// cache, so what the flag would buy there is a first turn, and what it would
// cost is a change to what a tool-using role is told about its own working
// directory.
func TestAOneShotInvocationSharesItsPrefixAndTheDevelopersDoesNot(t *testing.T) {
	t.Parallel()

	for _, role := range []domain.AgentRole{domain.RoleReviewer, domain.RoleProductManager, domain.RoleArchitect, domain.RoleDevelopmentManager} {
		t.Run(string(role), func(t *testing.T) {
			t.Parallel()

			stream := `{"type":"result","subtype":"success","session_id":"session-1","is_error":false,"result":"answered"}` + "\n"
			runner := &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, ExitCode: 0, Stdout: stream}}}
			if _, err := (Backend{Runner: runner, Clock: fixedClock{}}).Run(context.Background(), backendapi.RunRequest{
				RunID: testRunID, Role: role, ScratchDirectory: testScratch, WorkingDirectory: "/worktree", Prompt: "judge this",
				SystemPrompt: "the contract",
			}); err != nil {
				t.Fatalf("Run() error = %v", err)
			}
			args := runner.commands[0].Args
			if !slices.Contains(args, stableSystemPromptFlag) {
				t.Fatalf("a %s invocation carries no %s, so the working directory of the run it was made for decides its cache key: %#v",
					role, stableSystemPromptFlag, args)
			}
			// The flag is a modification of the provider's own default system
			// prompt and its documented behaviour is to be ignored where a caller
			// replaces that prompt outright. The harness appends to it, which is why
			// this works at all, so a later change from appending to replacing would
			// take the fix with it and leave the flag sitting in the arguments
			// looking as though it still did something.
			if !slices.Contains(args, "--append-system-prompt-file") || slices.Contains(args, "--system-prompt") {
				t.Fatalf("a %s invocation does not append to the default system prompt, so %s is ignored: %#v",
					role, stableSystemPromptFlag, args)
			}
		})
	}

	stream := `{"type":"result","subtype":"success","session_id":"session-1","is_error":false,"result":"done"}` + "\n"
	runner := &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, ExitCode: 0, Stdout: stream}}}
	if _, err := (Backend{Runner: runner, Clock: fixedClock{}}).Run(context.Background(), backendapi.RunRequest{
		RunID: testRunID, Role: domain.RoleDeveloper, ScratchDirectory: testScratch, WorkingDirectory: "/worktree", Prompt: "make the change",
	}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if slices.Contains(runner.commands[0].Args, stableSystemPromptFlag) {
		t.Fatalf("a developer invocation carries %s, which moves what it is told about its own worktree: %#v",
			stableSystemPromptFlag, runner.commands[0].Args)
	}
}

func TestRunKeepsTheProductManagerAdvisory(t *testing.T) {
	t.Parallel()

	stream := `{"type":"result","subtype":"success","session_id":"session-1","is_error":false,"result":"the brief is thin"}` + "\n"
	runner := &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, ExitCode: 0, Stdout: stream}}}
	result, err := (Backend{StateRoot: testState, Runner: runner, Clock: fixedClock{}}).Run(context.Background(), backendapi.RunRequest{
		RunID: testRunID, Role: domain.RoleProductManager, WorkingDirectory: "/repository", Prompt: "what is missing?",
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.FinalText != "the brief is thin" || result.SessionID != "session-1" {
		t.Fatalf("Run() result = %#v", result)
	}
	// No sandbox settings, because there is nothing to sandbox: the role has no
	// tools at all and cannot apply an edit it proposes.
	wantArgs := []string{"-p", "--output-format", "stream-json", "--verbose", "--permission-mode", "manual", "--name", "yoyodyne-01234567", "--settings", readOnlyTestSettings(), "--setting-sources", "", "--strict-mcp-config", "--disable-slash-commands", "--safe-mode", "--exclude-dynamic-system-prompt-sections", "--tools", ""}
	if !reflect.DeepEqual(runner.commands[0].Args, wantArgs) {
		t.Fatalf("args = %#v, want %#v", runner.commands[0].Args, wantArgs)
	}

	for _, test := range []struct {
		name    string
		request backendapi.RunRequest
		want    string
	}{
		{
			name:    "repository writes",
			request: backendapi.RunRequest{AllowedTools: []string{"Write(/**)"}},
			want:    "product-manager runs cannot be granted tools",
		},
		{
			name:    "tracker and git commands",
			request: backendapi.RunRequest{AllowedTools: []string{"Bash"}},
			want:    "product-manager runs cannot be granted tools",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			request := test.request
			request.RunID, request.Role, request.WorkingDirectory, request.Prompt = testRunID, domain.RoleProductManager, "/repository", "advise"
			blocked := &fakeRunner{}
			if _, err := (Backend{StateRoot: testState, Runner: blocked}).Run(context.Background(), request); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("Run() error = %v, want it to contain %q", err, test.want)
			}
			if len(blocked.commands) != 0 {
				t.Fatalf("a rejected product-manager run still started %d process(es)", len(blocked.commands))
			}
		})
	}
}

// Every role the harness holds a conversation with has to be able to take a
// turn through the default backend. The list is the one the conversation
// machinery keeps rather than a copy of it, because a role added there and left
// out here is the whole failure: the architect carried a contract for days
// before its first message was refused by this backend for a role it did not
// know.
func TestRunServesEveryConversationalRole(t *testing.T) {
	t.Parallel()

	roles := chat.ConversationalRoles()
	if len(roles) == 0 {
		t.Fatal("ConversationalRoles() is empty; the coverage below asserts nothing")
	}
	for _, role := range roles {
		t.Run(string(role), func(t *testing.T) {
			t.Parallel()

			stream := `{"type":"result","subtype":"success","session_id":"session-1","is_error":false,"result":"answered"}` + "\n"
			runner := &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, ExitCode: 0, Stdout: stream}}}
			result, err := (Backend{Runner: runner, Clock: fixedClock{}}).Run(context.Background(), backendapi.RunRequest{
				RunID:            testRunID,
				Role:             role,
				ScratchDirectory: testScratch,
				WorkingDirectory: "/repository",
				Prompt:           "what do you make of this?",
				// The shape a conversation sends whichever role is answering: no
				// tools at all, and no session mode, because it does not get to name
				// one.
				AllowedTools: []string{},
			})
			if err != nil {
				t.Fatalf("Run() error = %v", err)
			}
			if result.IsError || result.FinalText != "answered" || result.SessionID != "session-1" {
				t.Fatalf("Run() result = %#v", result)
			}
			if len(runner.commands) != 1 {
				t.Fatalf("the turn started %d process(es), want 1", len(runner.commands))
			}
		})
	}
}

// The two management roles ifd.4 delivered are toolless for the same reason the
// product manager is. Each owns documents and decides what they say, and every
// change either authorizes is recorded by the harness on its behalf, so the
// authority never takes the form of a tool this process could be talked into
// using. The program manager is held to the same posture: it writes no code,
// and everything it may change is a tracker write the harness makes for it.
func TestRunKeepsTheManagementRolesToolless(t *testing.T) {
	t.Parallel()

	for _, role := range []domain.AgentRole{domain.RoleArchitect, domain.RoleDevelopmentManager, domain.RoleProgramManager} {
		t.Run(string(role), func(t *testing.T) {
			t.Parallel()

			stream := `{"type":"result","subtype":"success","session_id":"session-1","is_error":false,"result":"the lease is the architect's"}` + "\n"
			runner := &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, ExitCode: 0, Stdout: stream}}}
			// No permission mode and no tool list, so the defaults this backend
			// chooses for the role are what get asserted.
			if _, err := (Backend{StateRoot: testState, Runner: runner, Clock: fixedClock{}}).Run(context.Background(), backendapi.RunRequest{
				RunID: testRunID, Role: role, ScratchDirectory: testScratch, WorkingDirectory: "/repository", Prompt: "where is the promotion lease recorded?",
			}); err != nil {
				t.Fatalf("Run() error = %v", err)
			}
			wantArgs := []string{"-p", "--output-format", "stream-json", "--verbose", "--permission-mode", "manual", "--name", "yoyodyne-01234567", "--settings", readOnlyTestSettings(), "--setting-sources", "", "--strict-mcp-config", "--disable-slash-commands", "--safe-mode", "--exclude-dynamic-system-prompt-sections", "--tools", ""}
			if !reflect.DeepEqual(runner.commands[0].Args, wantArgs) {
				t.Fatalf("args = %#v, want %#v", runner.commands[0].Args, wantArgs)
			}

			for _, test := range []struct {
				name    string
				request backendapi.RunRequest
				want    string
			}{
				{
					name:    "repository writes",
					request: backendapi.RunRequest{AllowedTools: []string{"Write(/**)"}},
					want:    string(role) + " runs cannot be granted tools",
				},
				{
					name:    "tracker and git commands",
					request: backendapi.RunRequest{AllowedTools: []string{"Bash"}},
					want:    string(role) + " runs cannot be granted tools",
				},
			} {
				t.Run(test.name, func(t *testing.T) {
					t.Parallel()

					request := test.request
					request.RunID, request.Role, request.WorkingDirectory, request.Prompt = testRunID, role, "/repository", "advise"
					blocked := &fakeRunner{}
					if _, err := (Backend{StateRoot: testState, Runner: blocked}).Run(context.Background(), request); err == nil || !strings.Contains(err.Error(), test.want) {
						t.Fatalf("Run() error = %v, want it to contain %q", err, test.want)
					}
					if len(blocked.commands) != 0 {
						t.Fatalf("a rejected %s run still started %d process(es)", role, len(blocked.commands))
					}
				})
			}
		})
	}
}

// TestReadOnlyPostureIsTheContractsPostureFor pins where this backend's
// read-only posture comes from. The authority inventory's backend.read-only-role
// and backend.no-tools-for-read-only rows (docs/guides/developing-yoyo/authority-inventory-runs.md) say the
// roles no caller can grant a tool here -- toolless, or the reviewer with only
// the adapter's own reads -- are the ones backend.PostureFor derives as
// read-only, the program manager among them; a table restated beside PostureFor could agree
// with it today and drift tomorrow with nothing failing, so every role is asked
// of both and driven through Run. The roles come from the vocabulary rather than
// a list here, so a seventh role reaches this test without anybody adding it,
// and one nobody has decided a posture for fails it rather than passing through.
func TestReadOnlyPostureIsTheContractsPostureFor(t *testing.T) {
	t.Parallel()

	if posture := backendapi.PostureFor(domain.RoleProgramManager); posture != backendapi.PostureReadOnly {
		t.Fatalf("PostureFor(program manager) = %q, want %q", posture, backendapi.PostureReadOnly)
	}
	if !readOnlyRole(domain.RoleProgramManager) {
		t.Fatal("this backend does not hold the program manager read-only, though PostureFor derives that posture for it")
	}
	// A name nobody has decided a posture for is not read-only here either: the
	// derivation is not "everything but the developer".
	if readOnlyRole("security-reviewer") {
		t.Fatal("a name with no posture is held read-only, so the posture is not the one PostureFor derives")
	}

	for _, role := range domain.Roles() {
		t.Run(string(role), func(t *testing.T) {
			t.Parallel()

			posture := backendapi.PostureFor(role)
			if got, want := readOnlyRole(role), posture == backendapi.PostureReadOnly; got != want {
				t.Fatalf("readOnlyRole(%q) = %v, but PostureFor derives %q", role, got, posture)
			}
			if role == domain.RoleDeveloper {
				if posture != backendapi.PostureWorktreeWrite {
					t.Fatalf("PostureFor(developer) = %q, want %q", posture, backendapi.PostureWorktreeWrite)
				}
				return
			}
			// Every role but the developer is a management role or the reviewer,
			// and decides something the harness carries out for it.
			if posture != backendapi.PostureReadOnly {
				t.Fatalf("PostureFor(%q) = %q, want %q: decide this role's posture in PostureFor before this backend runs it", role, posture, backendapi.PostureReadOnly)
			}

			stream := `{"type":"result","subtype":"success","session_id":"session-1","is_error":false,"result":"done"}` + "\n"
			runner := &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, ExitCode: 0, Stdout: stream}}}
			if _, err := (Backend{Runner: runner, Clock: fixedClock{}}).Run(context.Background(), backendapi.RunRequest{
				RunID: testRunID, Role: role, ScratchDirectory: testScratch, WorkingDirectory: "/repository", Prompt: "advise",
			}); err != nil {
				t.Fatalf("Run() error = %v", err)
			}
			args := runner.commands[0].Args
			wantTools := ""
			if role == domain.RoleReviewer {
				wantTools = strings.Join(reviewerTools, ",")
			}
			if index := slices.Index(args, "--tools"); index < 0 || index+1 >= len(args) || args[index+1] != wantTools || slices.Contains(args, "--allowedTools") {
				t.Fatalf("args = %#v, want the tools %q for a read-only role", args, wantTools)
			}

			blocked := &fakeRunner{}
			if _, err := (Backend{Runner: blocked}).Run(context.Background(), backendapi.RunRequest{
				RunID: testRunID, Role: role, ScratchDirectory: testScratch, WorkingDirectory: "/repository", Prompt: "advise", AllowedTools: []string{"Read"},
			}); err == nil || !strings.Contains(err.Error(), string(role)+" runs cannot be granted tools") {
				t.Fatalf("Run() with a tool error = %v", err)
			}
			if len(blocked.commands) != 0 {
				t.Fatalf("a %s run granted a tool still started %d process(es)", role, len(blocked.commands))
			}
		})
	}
}

// A role this backend has decided nothing for is refused rather than served on
// the developer's terms, which are the only terms it would otherwise have.
func TestRunRefusesARoleItHasNoPostureFor(t *testing.T) {
	t.Parallel()

	runner := &fakeRunner{}
	_, err := (Backend{Runner: runner}).Run(context.Background(), backendapi.RunRequest{
		RunID: testRunID, Role: "security-reviewer", WorkingDirectory: "/repository", Prompt: "advise",
	})
	if err == nil || !strings.Contains(err.Error(), `does not support role "security-reviewer"`) {
		t.Fatalf("Run() error = %v", err)
	}
	if len(runner.commands) != 0 {
		t.Fatalf("a refused role still started %d process(es)", len(runner.commands))
	}
}

func TestRunRejectsAllowedToolListDelimiterInjection(t *testing.T) {
	t.Parallel()

	for _, tool := range []string{"Read,Edit", "Read Edit", "Read\nEdit"} {
		runner := &fakeRunner{}
		_, err := (Backend{Runner: runner}).Run(context.Background(), backendapi.RunRequest{
			RunID:            testRunID,
			Role:             domain.RoleDeveloper,
			ScratchDirectory: testScratch,
			WorkingDirectory: "/worktree",
			Prompt:           "implement",
			AllowedTools:     []string{tool},
		})
		if err == nil || !strings.Contains(err.Error(), "list delimiters") {
			t.Fatalf("Run() with %q error = %v", tool, err)
		}
		if len(runner.commands) != 0 {
			t.Fatalf("rejected tool rule still started %d process(es)", len(runner.commands))
		}
	}
}

func TestRunRequiresWorktreeScopedDeveloperWriteTools(t *testing.T) {
	t.Parallel()

	for _, tool := range []string{"Edit", "Write", "Edit(//tmp/**)", "Write(~/outside/**)"} {
		runner := &fakeRunner{}
		_, err := (Backend{Runner: runner}).Run(context.Background(), backendapi.RunRequest{
			RunID:            testRunID,
			Role:             domain.RoleDeveloper,
			ScratchDirectory: testScratch,
			WorkingDirectory: "/worktree",
			Prompt:           "implement",
			AllowedTools:     []string{"Read", tool},
		})
		if err == nil || !strings.Contains(err.Error(), "must be scoped to the worktree") {
			t.Fatalf("Run() with %s error = %v", tool, err)
		}
		if len(runner.commands) != 0 {
			t.Fatalf("rejected developer run still started %d process(es)", len(runner.commands))
		}
	}
}

func TestCapabilities(t *testing.T) {
	t.Parallel()

	capabilities := (Backend{}).Capabilities()
	if !capabilities.StructuredEvents || !capabilities.SessionResumption || !capabilities.ToolControl || !capabilities.LocalAuth {
		t.Fatalf("Capabilities() = %#v", capabilities)
	}
}

// An invocation whose output outran what the runner retains completes on its
// own merits and is priced from its own result event. What the bound cut is the
// copy the runner kept, and the record says so in the same stream a follower is
// watching -- a run that dies of its own verbosity records no cost at all and
// then looks like silence, which is the failure this is here to stop.
func TestAnInvocationTooVerboseToRetainStillCompletesAndSaysItWasCut(t *testing.T) {
	t.Parallel()

	stream := strings.Join([]string{
		`{"type":"system","subtype":"init","session_id":"session-1","model":"claude-test","permissionMode":"acceptEdits","tools":["Read"],"capabilities":[]}`,
		`{"type":"result","subtype":"success","session_id":"session-1","is_error":false,"result":"done","total_cost_usd":4.62,"usage":{"input_tokens":10},"stop_reason":"end_turn"}`,
	}, "\n") + "\n"
	marker := "[output truncated at 8388608 bytes; the whole of it is in " + execution.EventLogOf(testRunID) + "]"
	runner := &fakeRunner{results: []execution.ProcessResult{{
		Status:           execution.ProcessSucceeded,
		ExitCode:         0,
		Stdout:           stream,
		OutputTruncation: marker,
	}}}
	var events []execution.Event
	result, err := (Backend{Runner: runner, Clock: fixedClock{}}).Run(context.Background(), backendapi.RunRequest{
		RunID:            testRunID,
		Role:             domain.RoleDeveloper,
		ScratchDirectory: testScratch,
		WorkingDirectory: "/worktree",
		Prompt:           "implement the task",
		EventSink: func(event execution.Event) error {
			events = append(events, event)
			return nil
		},
	})
	if err != nil {
		t.Fatalf("Run() error = %v, want a verbose invocation to be no error at all", err)
	}
	if result.IsError || result.FinalText != "done" {
		t.Fatalf("Run() result = %#v, want the invocation judged on its own result event", result)
	}
	if !result.CostReported || result.CostUSD != 4.62 {
		t.Fatalf("Run() cost = %v (reported %t), want the result event's own figure", result.CostUSD, result.CostReported)
	}
	if runner.commands[0].OutputRecord != execution.EventLogOf(testRunID) {
		t.Fatalf("invocation ran with OutputRecord %q, want the run's event log named", runner.commands[0].OutputRecord)
	}
	var said bool
	for _, event := range events {
		if event.Type == execution.EventProcessOutput && strings.Contains(string(event.Payload), "output truncated") {
			said = true
		}
	}
	if !said {
		t.Fatal("no event says the invocation's output was truncated, so the record is silent about a cut copy")
	}
}

// A provider line too long for the runner to hold is skipped with a loud record
// and the invocation carries on to its own result. Handing that line to the
// parser could only produce a decode error, and a decode error fails the run --
// which for one oversized tool result is the same self-inflicted death the
// retained-output bound no longer causes, one layer down.
func TestAStreamLineTooLongToHoldIsRecordedRatherThanFatal(t *testing.T) {
	t.Parallel()

	// What a cut line actually looks like: a prefix of an envelope, ending in the
	// runner's marker, and invalid JSON because of where it stops.
	cut := `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"tool-1","content":"xxxx` +
		"…[line truncated at 1048576 bytes; 65536 further bytes were not retained]"
	stream := strings.Join([]string{
		`{"type":"system","subtype":"init","session_id":"session-1","model":"claude-test"}`,
		cut,
		`{"type":"result","subtype":"success","session_id":"session-1","is_error":false,"result":"done","total_cost_usd":1.25,"usage":{"input_tokens":10},"terminal_reason":"end_turn"}`,
	}, "\n") + "\n"
	runner := &fakeRunner{
		results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, ExitCode: 0, Stdout: stream}},
		cutLine: cut,
	}
	var events []execution.Event
	result, err := (Backend{Runner: runner, Clock: fixedClock{}}).Run(context.Background(), backendapi.RunRequest{
		RunID:            testRunID,
		Role:             domain.RoleDeveloper,
		ScratchDirectory: testScratch,
		WorkingDirectory: "/worktree",
		Prompt:           "implement the task",
		EventSink: func(event execution.Event) error {
			events = append(events, event)
			return nil
		},
	})
	if err != nil {
		t.Fatalf("Run() error = %v, want one unreadable line to be no error at all", err)
	}
	if result.IsError || result.FinalText != "done" {
		t.Fatalf("Run() result = %#v, want the invocation judged on its own result event", result)
	}
	if !result.CostReported || result.CostUSD != 1.25 {
		t.Fatalf("Run() cost = %v (reported %t), want the terminal past the cut line still read", result.CostUSD, result.CostReported)
	}
	var said bool
	for _, event := range events {
		if event.Type == execution.EventProcessOutput && strings.Contains(string(event.Payload), truncatedStreamLine) {
			said = true
		}
	}
	if !said {
		t.Fatalf("no event names %q, so the record is silent about a line the harness dropped", truncatedStreamLine)
	}
}

// Claude Code has written a backslash before `[` inside a JSON string, which
// JSON does not allow, when a tool result held Markdown-escaped brackets such
// as `\[see notes\]`. The line is read with the stray backslash kept as text,
// the repair is recorded, and the invocation goes on to its own result.
func TestAStreamLineWithAnInvalidEscapeIsRepairedRatherThanFatal(t *testing.T) {
	t.Parallel()

	toolResult := `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"tool-1","content":"Status: \[see notes\]"}]}}`
	agentText := `{"type":"assistant","message":{"content":[{"type":"text","text":"The comment says \[not checked\]."}]}}`
	stream := strings.Join([]string{
		`{"type":"system","subtype":"init","session_id":"session-1","model":"claude-test"}`,
		`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"tool-1","name":"Bash","input":{"command":"cat notes.md"}}]}}`,
		toolResult,
		agentText,
		`{"type":"result","subtype":"success","session_id":"session-1","is_error":false,"result":"done","total_cost_usd":1.25,"usage":{"input_tokens":10},"terminal_reason":"end_turn"}`,
	}, "\n") + "\n"
	var events []execution.Event
	result, err := (Backend{
		Runner: &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, ExitCode: 0, Stdout: stream}}},
		Clock:  fixedClock{},
	}).Run(context.Background(), backendapi.RunRequest{
		RunID:            testRunID,
		Role:             domain.RoleDeveloper,
		ScratchDirectory: testScratch,
		WorkingDirectory: "/worktree",
		Prompt:           "implement the task",
		EventSink: func(event execution.Event) error {
			events = append(events, event)
			return nil
		},
	})
	if err != nil {
		t.Fatalf("Run() error = %v, want a line with an invalid escape repaired, not fatal", err)
	}
	if result.IsError || result.FinalText != "done" || !result.CostReported || result.CostUSD != 1.25 {
		t.Fatalf("Run() result = %#v, want the invocation judged on its own result event", result)
	}
	var repairs, agentSaid int
	for _, event := range events {
		payload := string(event.Payload)
		if event.Type == execution.EventProcessOutput && strings.Contains(payload, repairedStreamLine) {
			repairs++
		}
		if event.Type == execution.EventAgentMessage && strings.Contains(payload, `The comment says \\[not checked\\].`) {
			agentSaid++
		}
	}
	if repairs != 2 {
		t.Fatalf("%d events name %q, want one for each repaired line", repairs, repairedStreamLine)
	}
	if agentSaid != 1 {
		t.Fatalf("the agent's message was not recorded with its backslashes kept as text: %#v", events)
	}
}

func TestRepairInvalidEscapes(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name, line, want string
		ok               bool
	}{
		{name: "escaped bracket", line: `{"a":"\[x\]"}`, want: `{"a":"\\[x\\]"}`, ok: true},
		{name: "valid escapes untouched", line: `{"a":"\"\\\/\b\f\n\r\t\u00e9\["}`, want: `{"a":"\"\\\/\b\f\n\r\t\u00e9\\["}`, ok: true},
		{name: "an escaped backslash before a bracket is already valid", line: `{"a":"\\["}`, ok: false},
		{name: "a backslash outside a string is not a string escape", line: `{"a":1}\[`, ok: false},
		{name: "quotes inside a string do not end it when escaped", line: `{"a":"say \"\[\""}`, want: `{"a":"say \"\\[\""}`, ok: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			got, ok := repairInvalidEscapes(test.line)
			if ok != test.ok || (ok && got != test.want) {
				t.Fatalf("repairInvalidEscapes(%q) = %q, %t; want %q, %t", test.line, got, ok, test.want, test.ok)
			}
		})
	}
}

type fakeRunner struct {
	results  []execution.ProcessResult
	errors   []error
	commands []execution.Command
	prompts  []string
	// cutLine is the stdout line this runner reports as one it had to cut at its
	// per-line bound. It is how a test drives that path without a fixture a
	// megabyte long, and it is empty for every stream that was read whole.
	cutLine string
	// maskedLine is the stdout line this runner reports as one its secret
	// masking changed (execution.Output.Masked), and empty for a stream it
	// changed nothing in.
	maskedLine string
	// readingCheck is what the check made before a reading session starts is
	// answered with. Nil answers it as a CLI that runs the guard, and the
	// check is neither recorded among commands nor given a result, so a test
	// about the session itself sees only the session.
	readingCheck  func(execution.Command) (execution.ProcessResult, error)
	readingChecks []execution.Command
	// instructions is the instructions file each command and each reading check
	// named, read while the process would have been running, in the order they
	// were started; one naming none is left out.
	instructions []claudecodetest.InstructionsFile
}

func (f *fakeRunner) Run(_ context.Context, command execution.Command, observer execution.OutputObserver) (execution.ProcessResult, error) {
	given, found, err := claudecodetest.ReadInstructions(command)
	if err != nil {
		return execution.ProcessResult{}, err
	}
	if found {
		f.instructions = append(f.instructions, given)
	}
	if claudecodetest.IsReadingGuardCheck(command) {
		f.readingChecks = append(f.readingChecks, command)
		if f.readingCheck != nil {
			return f.readingCheck(command)
		}
		return claudecodetest.AnswerReadingGuardCheck(command, false), nil
	}
	index := len(f.commands)
	f.commands = append(f.commands, command)
	if command.Stdin != nil {
		data, _ := io.ReadAll(command.Stdin)
		f.prompts = append(f.prompts, string(data))
	}
	if index < len(f.errors) && f.errors[index] != nil {
		return execution.ProcessResult{}, f.errors[index]
	}
	if index >= len(f.results) {
		return execution.ProcessResult{}, errors.New("unexpected process call")
	}
	result := f.results[index]
	if observer != nil {
		for _, line := range strings.Split(strings.TrimSuffix(result.Stdout, "\n"), "\n") {
			if line != "" {
				observer(execution.Output{
					Stream:        execution.StreamStdout,
					Text:          line,
					Timestamp:     time.Now(),
					LineTruncated: f.cutLine != "" && line == f.cutLine,
					Masked:        f.maskedLine != "" && line == f.maskedLine,
				})
			}
		}
		for _, line := range strings.Split(strings.TrimSuffix(result.Stderr, "\n"), "\n") {
			if line != "" {
				observer(execution.Output{Stream: execution.StreamStderr, Text: line, Timestamp: time.Now()})
			}
		}
	}
	return result, nil
}

type fixedClock struct{}

func (fixedClock) Now() time.Time {
	return time.Date(2026, 8, 14, 12, 0, 0, 0, time.UTC)
}

// usageLimitStream is a provider stream that reports a rate limit and then ends
// the way the CLI ends when the limit refused the work: a non-zero exit with no
// terminal result of its own.
func usageLimitStream(rateLimitInfo string) string {
	return strings.Join([]string{
		`{"type":"system","subtype":"init","session_id":"session-1","model":"claude-test"}`,
		`{"type":"rate_limit_event","session_id":"session-1","rate_limit_info":` + rateLimitInfo + `}`,
		`{"type":"result","subtype":"error","session_id":"session-1","is_error":true,"terminal_reason":"usage_limit","result":"limit reached","usage":{}}`,
	}, "\n") + "\n"
}

func runUsageLimitStream(t *testing.T, stream string) (backendapi.RunResult, []execution.Event) {
	t.Helper()
	var events []execution.Event
	result, err := (Backend{
		Runner: &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessFailed, ExitCode: 1, Stdout: stream}}},
		Clock:  fixedClock{},
	}).Run(context.Background(), backendapi.RunRequest{
		RunID:            testRunID,
		Role:             domain.RoleDeveloper,
		ScratchDirectory: testScratch,
		WorkingDirectory: "/worktree",
		Prompt:           "implement",
		EventSink: func(event execution.Event) error {
			events = append(events, event)
			return nil
		},
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	return result, events
}

// The exact payload here is the shape the shipped Claude Code CLI builds: a
// required status, an optional whole-second resetsAt, and the provider's own
// name for the limit, alongside overage accounting the harness does not read.
func TestRunReportsAnExhaustedUsageLimitAndPreservesItsWholePayload(t *testing.T) {
	t.Parallel()

	result, events := runUsageLimitStream(t, usageLimitStream(
		`{"status":"rejected","resetsAt":1755300000,"rateLimitType":"five_hour","utilization":1.02,"overageStatus":"rejected","overageDisabledReason":"out_of_credits"}`))
	if result.UsageLimit == nil {
		t.Fatalf("Run() reported no usage limit: %#v", result)
	}
	if result.UsageLimit.Kind != "five_hour" {
		t.Fatalf("usage limit kind = %q, want five_hour", result.UsageLimit.Kind)
	}
	if want := time.Unix(1755300000, 0).UTC(); !result.UsageLimit.ResetsAt.Equal(want) {
		t.Fatalf("usage limit resets at %s, want %s", result.UsageLimit.ResetsAt, want)
	}
	// Stage one of this feature: the payload survives whole. Reducing it to the
	// fields this version reads is what made the shape unanswerable before.
	payload := string(events[1].Payload)
	for _, fragment := range []string{`"status":"rejected"`, `"resetsAt":1755300000`, `"rateLimitType":"five_hour"`, `"utilization":1.02`, `"overageStatus":"rejected"`, `"overageDisabledReason":"out_of_credits"`} {
		if !strings.Contains(payload, fragment) {
			t.Fatalf("rate limit event payload dropped %s: %s", fragment, payload)
		}
	}
}

func TestRunTreatsAServingRateLimitReportAsEvidenceRatherThanExhaustion(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name string
		info string
	}{
		// Most reports arrive on a run with capacity to spare. Reading these as
		// exhaustion would stop runs that are being served.
		{name: "allowed", info: `{"status":"allowed","resetsAt":1755300000,"rateLimitType":"five_hour","utilization":0.4}`},
		{name: "warning", info: `{"status":"allowed_warning","resetsAt":1755300000,"rateLimitType":"five_hour","utilization":0.85}`},
		// A rejected primary limit with overage already in use is still being
		// served; this is the provider's own rule for a hard limit.
		{name: "rejected but served from overage", info: `{"status":"rejected","resetsAt":1755300000,"rateLimitType":"five_hour","isUsingOverage":true}`},
		// A payload the harness cannot read says nothing about capacity, and must
		// not fail the stream either.
		{name: "unreadable payload", info: `"not an object"`},
		{name: "empty payload", info: `{}`},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			result, events := runUsageLimitStream(t, usageLimitStream(testCase.info))
			if result.UsageLimit != nil {
				t.Fatalf("a serving rate limit report became an exhausted limit: %#v", result.UsageLimit)
			}
			// It is still recorded, because the payload is the only evidence of
			// what the provider said about capacity.
			if !strings.Contains(string(events[1].Payload), "rate_limit_info") {
				t.Fatalf("rate limit event payload = %s", events[1].Payload)
			}
		})
	}
}

// A limit reported without a usable reset time is still an exhausted limit. The
// harness refuses to guess the wait, not to notice the refusal.
func TestRunReportsAnExhaustedUsageLimitWithNoUsableResetTime(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name string
		info string
	}{
		{name: "absent", info: `{"status":"rejected","rateLimitType":"seven_day"}`},
		{name: "not a number", info: `{"status":"rejected","rateLimitType":"seven_day","resetsAt":"soon"}`},
		{name: "not positive", info: `{"status":"rejected","rateLimitType":"seven_day","resetsAt":0}`},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			result, _ := runUsageLimitStream(t, usageLimitStream(testCase.info))
			if result.UsageLimit == nil {
				t.Fatalf("Run() reported no usage limit: %#v", result)
			}
			if !result.UsageLimit.ResetsAt.IsZero() {
				t.Fatalf("usage limit invented a reset time: %s", result.UsageLimit.ResetsAt)
			}
		})
	}
}

// The provider re-reports as its limits change, so a later report that the limit
// is serving again supersedes an earlier exhausted one.
func TestRunLetsALaterRateLimitReportSupersedeAnEarlierOne(t *testing.T) {
	t.Parallel()

	stream := strings.Join([]string{
		`{"type":"system","subtype":"init","session_id":"session-1","model":"claude-test"}`,
		`{"type":"rate_limit_event","session_id":"session-1","rate_limit_info":{"status":"rejected","resetsAt":1755300000,"rateLimitType":"five_hour"}}`,
		`{"type":"rate_limit_event","session_id":"session-1","rate_limit_info":{"status":"allowed","resetsAt":1755300000,"rateLimitType":"five_hour"}}`,
		`{"type":"result","subtype":"success","session_id":"session-1","is_error":false,"result":"done","usage":{}}`,
	}, "\n") + "\n"
	result, _ := runUsageLimitStream(t, stream)
	if result.UsageLimit != nil {
		t.Fatalf("a superseded usage limit survived: %#v", result.UsageLimit)
	}
}

// A transient throttle is the provider CLI's own business: it retries those
// itself and reports them as api_retry. Mistaking one for a hard limit would
// make the harness duplicate a wait the CLI already took.
func TestRunDoesNotTreatATransientRetryAsAnExhaustedUsageLimit(t *testing.T) {
	t.Parallel()

	stream := strings.Join([]string{
		`{"type":"system","subtype":"init","session_id":"session-1","model":"claude-test"}`,
		`{"type":"system","subtype":"api_retry","session_id":"session-1","attempt":2,"max_retries":5,"error":"rate limited, retrying"}`,
		`{"type":"result","subtype":"success","session_id":"session-1","is_error":false,"result":"done","usage":{}}`,
	}, "\n") + "\n"
	result, events := runUsageLimitStream(t, stream)
	if result.UsageLimit != nil {
		t.Fatalf("an api_retry became an exhausted usage limit: %#v", result.UsageLimit)
	}
	if !strings.Contains(string(events[1].Payload), `"attempt":2`) {
		t.Fatalf("api_retry event lost its retry accounting: %s", events[1].Payload)
	}
}

// overloadedMessage is what the provider CLI wrote, byte for byte, on the two
// runs that failed instantly to a 529 on 2026-08-18. The em dash and the trailing
// status-page sentence are its own; nothing here normalizes them, because a
// recognizer tested against a cleaned-up copy of the evidence is a recognizer
// tested against something the provider never sends.
const overloadedMessage = "API Error: 529 Overloaded. This is a server-side issue, usually temporary — try again in a moment. If it persists, check https://status.claude.com."

// terminalErrorStream ends the way the CLI ends when the API refused it: a
// terminal result carrying the reason and the message it wrote for the operator.
func terminalErrorStream(reason, message string) string {
	encoded, err := json.Marshal(message)
	if err != nil {
		panic(err)
	}
	return strings.Join([]string{
		`{"type":"system","subtype":"init","session_id":"session-1","model":"claude-test"}`,
		`{"type":"result","subtype":"error","session_id":"session-1","is_error":true,"terminal_reason":"` + reason + `","result":` + string(encoded) + `,"usage":{}}`,
	}, "\n") + "\n"
}

// A terminal 529 is the most retryable condition the provider has, and it is the
// one the harness used to fail a run on outright.
func TestRunReportsATransientServerOverload(t *testing.T) {
	t.Parallel()

	result, _ := runUsageLimitStream(t, terminalErrorStream("api_error", overloadedMessage))
	if result.ServerOverload == nil {
		t.Fatalf("Run() reported no server overload: %#v", result)
	}
	// The provider's own message is the evidence, so it is carried rather than
	// summarized into a category the harness invented.
	if result.ServerOverload.Detail != overloadedMessage {
		t.Fatalf("server overload detail = %q, want the provider's own message", result.ServerOverload.Detail)
	}
	// An overload is not an exhausted account, and describing it as one would send
	// the run into the wrong wait and the operator to the wrong question.
	if result.UsageLimit != nil {
		t.Fatalf("a server overload became an exhausted usage limit: %#v", result.UsageLimit)
	}
}

// Everything else fails the run exactly as it did before. Waiting is only ever
// justified by a refusal the harness actually recognized.
func TestRunTreatsAnUnrecognizedTerminalErrorAsAFailure(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name   string
		stream string
	}{
		{name: "another api error", stream: terminalErrorStream("api_error", "API Error: 400 Bad Request. Your request could not be read.")},
		{name: "an authentication failure", stream: terminalErrorStream("api_error", "Not logged in")},
		// The status alone is not the claim: it is a terminal API error saying it
		// that makes a refusal, and prose that merely mentions one is an agent
		// talking about an error rather than the provider reporting one.
		{name: "prose that mentions the status", stream: terminalErrorStream("error_during_execution", "the retry loop I wrote handles API Error: 529 Overloaded")},
		{name: "a refusal the agent itself reported", stream: terminalErrorStream("error_max_turns", overloadedMessage)},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			result, _ := runUsageLimitStream(t, testCase.stream)
			if result.ServerOverload != nil {
				t.Fatalf("an unrecognized terminal error became a server overload: %#v", result.ServerOverload)
			}
			if !result.IsError {
				t.Fatalf("Run() lost the reported failure: %#v", result)
			}
		})
	}
}

// connectionClosedMessage is what the provider CLI wrote, byte for byte, on the
// run that died developing yoyodyne-ifd.68.2 on 2026-08-19 — the second time that
// week a person reconciled, reopened, and relaunched a run by hand, and the
// latest of the two. It quotes no HTTP status because nothing answered: the
// transport went away mid-reply.
const connectionClosedMessage = "API Error: Connection closed mid-response. The response above may be incomplete."

// A provider that dies without judging the work is a relaunch rather than the
// end of a run, and the shapes it dies in are what the harness has to recognize.
func TestRunReportsATransientProviderDeath(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name   string
		stream string
		detail string
	}{
		{
			name:   "a connection that dropped mid-response",
			stream: terminalErrorStream("api_error", connectionClosedMessage),
			detail: "api_error: " + connectionClosedMessage,
		},
		{
			// Every record of this shape in the local run history reads exactly like
			// this: the category and nothing else. That it says so little is not a
			// reason to read it as a judgement of the work.
			name:   "the bare category the older records carry",
			stream: terminalErrorStream("api_error", ""),
			detail: "api_error",
		},
		{
			name:   "a server-side status that named no wait",
			stream: terminalErrorStream("api_error", "API Error: 500 Internal Server Error"),
			detail: "api_error: API Error: 500 Internal Server Error",
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			result, _ := runUsageLimitStream(t, testCase.stream)
			if result.TransientFailure == nil {
				t.Fatalf("Run() reported no transient failure: %#v", result)
			}
			// The provider's own account travels with the death, because the
			// category alone leaves whoever reads the blocker afterwards with no
			// idea which of these happened.
			if result.TransientFailure.Detail != testCase.detail {
				t.Fatalf("transient failure detail = %q, want %q", result.TransientFailure.Detail, testCase.detail)
			}
			// None of these is a refusal, and describing one as either would send
			// the run into a wait for a condition nobody named.
			if result.ServerOverload != nil || result.UsageLimit != nil {
				t.Fatalf("a transient death became a refusal: overload=%#v limit=%#v", result.ServerOverload, result.UsageLimit)
			}
		})
	}
}

// loginRefusedOnStderr is the CLI's own title for an account it will not
// accept, paired with the remedy it prints beside it — the words Claude Code
// 2.1.276 carries, and what a CLI that refuses before writing any envelope has
// to say on the only channel left to it.
const loginRefusedOnStderr = "Not logged in · Please run /login"

// runProcessFailure runs a process that wrote the given stream, said the given
// things on stderr, and exited 1, and returns what the adapter made of it
// beside every event it recorded.
func runProcessFailure(t *testing.T, stream, stderr string) (backendapi.RunResult, []execution.Event) {
	t.Helper()
	var events []execution.Event
	result, err := (Backend{
		Runner: &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessFailed, ExitCode: 1, Stdout: stream, Stderr: stderr}}},
		Clock:  fixedClock{},
	}).Run(context.Background(), backendapi.RunRequest{
		RunID:            testRunID,
		Role:             domain.RoleDeveloper,
		ScratchDirectory: testScratch,
		WorkingDirectory: "/worktree",
		Prompt:           "implement",
		EventSink: func(event execution.Event) error {
			events = append(events, event)
			return nil
		},
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	return result, events
}

// A CLI that refuses an expired login before it writes any stream envelope hands
// the dialect no terminal, so until yoyodyne-ifd.393 the attempt ended as a
// process failure nobody classified — relaunched into the same login, budget
// spent, run blocked, exactly as on 2026-09-17. The refusal is on stderr, which
// is the only channel left to a process that wrote nothing structured, and it
// is read there as the same wait the terminal form earns, with the channel it
// came on recorded beside it.
func TestRunClassifiesARefusalMadeOnStderrBeforeAnyEnvelope(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name   string
		stderr string
		cause  domain.ProviderOutageCause
		// words is what the provider said that the record has to carry.
		words string
	}{
		{name: "a login the CLI will not accept", stderr: loginRefusedOnStderr + "\n", cause: domain.ProviderUnauthenticated, words: loginRefusedOnStderr},
		{name: "a login that expired, in the CLI's other words", stderr: "Login expired · Please run /login\n", cause: domain.ProviderUnauthenticated, words: "Login expired"},
		{
			// Node's own warnings arrive on stderr ahead of anything the CLI says,
			// and a refusal read off stderr has to be found behind them.
			name:   "a refusal behind the runtime's own noise",
			stderr: "(node:4242) ExperimentalWarning: something is experimental\nOAuth token revoked · Please run /login\n",
			cause:  domain.ProviderUnauthenticated,
			words:  "OAuth token revoked",
		},
		{name: "nothing answering at the API", stderr: "API Error: Can't reach the API server\n", cause: domain.ProviderUnreachable, words: "Can't reach the API server"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			result, events := runProcessFailure(t, "", testCase.stderr)
			if result.ProviderOutage == nil {
				t.Fatalf("Run() reported no provider outage: %#v", result)
			}
			if result.ProviderOutage.Cause != testCase.cause {
				t.Fatalf("outage cause = %q, want %q", result.ProviderOutage.Cause, testCase.cause)
			}
			if result.ProviderOutage.Channel != domain.ProviderChannelStderr {
				t.Fatalf("outage channel = %q, want %q: the record has to say the provider died before writing a terminal", result.ProviderOutage.Channel, domain.ProviderChannelStderr)
			}
			if !strings.Contains(result.ProviderOutage.Detail, testCase.words) {
				t.Fatalf("outage detail = %q, want the CLI's own words %q", result.ProviderOutage.Detail, testCase.words)
			}
			// The process still ended the way it ended: the exit is the stop reason
			// and the failure stands beside the wait, exactly as a terminal outage
			// travels beside IsError.
			if !result.IsError || result.StopReason != "process_exit_1" {
				t.Fatalf("Run() = IsError %t, StopReason %q, want the process failure kept beside the wait", result.IsError, result.StopReason)
			}
			// A wait that spends nothing is never also a death to relaunch on.
			if result.TransientFailure != nil || result.ServerOverload != nil || result.UsageLimit != nil {
				t.Fatalf("a refusal read off stderr also became something to relaunch or wait on a clock for: %#v", result)
			}
			// What the process said on stderr is in the record whether or not the
			// dialect read anything off it.
			var recorded bool
			for _, event := range events {
				if event.Type == execution.EventProcessOutput && strings.Contains(string(event.Payload), `"stream":"stderr"`) {
					recorded = true
				}
			}
			if !recorded {
				t.Fatalf("stderr was read and not recorded: %#v", events)
			}
		})
	}
}

// A CLI that refuses an expired login as plain text on stdout — where its
// stream should have been — has written a line the parser cannot decode, and
// until yoyodyne-ifd.400 that failed the invocation as an unreadable stream
// before stderr was ever read: the gap yoyodyne-ifd.393 reported after closing
// the stderr one. The refusal is read off the held stdout the way stderr is,
// it earns the same wait, the decode errors it arrived as are not the
// invocation's failure, and the record says it came off stdout.
func TestRunClassifiesARefusalMadeAsPlainTextOnStdoutBeforeAnyEnvelope(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name   string
		stdout string
		cause  domain.ProviderOutageCause
		words  string
	}{
		{name: "a login the CLI will not accept", stdout: loginRefusedOnStderr + "\n", cause: domain.ProviderUnauthenticated, words: loginRefusedOnStderr},
		{
			// A banner ahead of the refusal is more plain text, and the refusal
			// has to be found behind it.
			name:   "a refusal behind a banner",
			stdout: "Claude Code v2.1.276\nOAuth token revoked · Please run /login\n",
			cause:  domain.ProviderUnauthenticated,
			words:  "OAuth token revoked",
		},
		{name: "nothing answering at the API", stdout: "API Error: Can't reach the API server\n", cause: domain.ProviderUnreachable, words: "Can't reach the API server"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			result, events := runProcessFailure(t, testCase.stdout, "")
			if result.ProviderOutage == nil {
				t.Fatalf("Run() reported no provider outage: %#v", result)
			}
			if result.ProviderOutage.Cause != testCase.cause {
				t.Fatalf("outage cause = %q, want %q", result.ProviderOutage.Cause, testCase.cause)
			}
			if result.ProviderOutage.Channel != domain.ProviderChannelStdout {
				t.Fatalf("outage channel = %q, want %q: the record has to say the CLI wrote prose where its stream should have been", result.ProviderOutage.Channel, domain.ProviderChannelStdout)
			}
			if !strings.Contains(result.ProviderOutage.Detail, testCase.words) {
				t.Fatalf("outage detail = %q, want the CLI's own words %q", result.ProviderOutage.Detail, testCase.words)
			}
			if !result.IsError || result.StopReason != "process_exit_1" {
				t.Fatalf("Run() = IsError %t, StopReason %q, want the process failure kept beside the wait", result.IsError, result.StopReason)
			}
			if result.TransientFailure != nil || result.ServerOverload != nil || result.UsageLimit != nil {
				t.Fatalf("a refusal read off stdout also became something to relaunch or wait on a clock for: %#v", result)
			}
			// What the process wrote to stdout is in the record as the plain
			// output it was, not lost with the decode error it earned.
			var recorded bool
			for _, event := range events {
				if event.Type == execution.EventProcessOutput && strings.Contains(string(event.Payload), `"stream":"stdout"`) && strings.Contains(string(event.Payload), testCase.words) {
					recorded = true
				}
			}
			if !recorded {
				t.Fatalf("plain stdout was read and not recorded: %#v", events)
			}
		})
	}
}

// Reading plain stdout changes nothing about a stream the parser genuinely
// cannot read: a line that is not an envelope and not a refusal still fails the
// invocation with the decode error it always did, whether it came before any
// envelope or after one. The same holds for a refusal that arrives after an
// envelope, which is a stream that broke rather than a CLI that refused before
// writing one.
func TestAPlainStdoutLineThatIsNotARefusalStillFailsTheStream(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name   string
		stream string
	}{
		{name: "a banner and nothing else", stream: "Claude Code v2.1.276\n"},
		{name: "a line broken after an envelope", stream: `{"type":"system","subtype":"init","session_id":"session-1","model":"claude-test"}` + "\n{not json\n"},
		{name: "a refusal after an envelope", stream: `{"type":"system","subtype":"init","session_id":"session-1","model":"claude-test"}` + "\n" + loginRefusedOnStderr + "\n"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			_, err := (Backend{
				Runner: &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessFailed, ExitCode: 1, Stdout: testCase.stream}}},
				Clock:  fixedClock{},
			}).Run(context.Background(), backendapi.RunRequest{
				RunID:            testRunID,
				Role:             domain.RoleDeveloper,
				ScratchDirectory: testScratch,
				WorkingDirectory: "/worktree",
				Prompt:           "implement",
			})
			if err == nil || !strings.Contains(err.Error(), "decode stream event") {
				t.Fatalf("Run() error = %v, want the stream's decode error", err)
			}
		})
	}
}

// When a CLI says the same thing on both plain channels the record names one of
// them, and it is stderr: the channel a refusal conventionally goes to, and the
// one the first classified refusal was read off. Stdout is read only when
// stderr answered nothing — including when stderr had plenty to say that the
// dialect does not read for.
func TestRunReadsStderrBeforePlainStdout(t *testing.T) {
	t.Parallel()

	both, _ := runProcessFailure(t, loginRefusedOnStderr+"\n", loginRefusedOnStderr+"\n")
	if both.ProviderOutage == nil || both.ProviderOutage.Channel != domain.ProviderChannelStderr {
		t.Fatalf("ProviderOutage = %#v, want the refusal read off stderr when both channels carried it", both.ProviderOutage)
	}
	noisy, _ := runProcessFailure(t, loginRefusedOnStderr+"\n", "(node:4242) ExperimentalWarning: something is experimental\n")
	if noisy.ProviderOutage == nil || noisy.ProviderOutage.Channel != domain.ProviderChannelStdout {
		t.Fatalf("ProviderOutage = %#v, want the refusal read off stdout when stderr said nothing the dialect reads", noisy.ProviderOutage)
	}
}

// Stderr is read narrowly and only when nothing else answered. A process that
// died with a terminal has been answered by the terminal, whatever its
// diagnostics say; one that reported a limit has been answered by the limit;
// and one whose stderr says something the dialect does not read for — an
// overload, a refused request, a crash — stays the process failure it always
// was rather than becoming a wait nobody can justify.
func TestRunReadsStderrOnlyForAProcessNothingElseAnswered(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name   string
		stream string
		stderr string
		// wantOutage is the outage the terminal or the stderr earns, and nil for
		// a process failure that stays unclassified.
		wantOutage *backendapi.ProviderOutage
	}{
		{
			name:   "an overload said on stderr is not a wait",
			stderr: overloadedMessage + "\n",
		},
		{
			name:   "a request refused on stderr is not a wait",
			stderr: "API Error: 400 Bad Request. Your request could not be read.\n",
		},
		{
			name:   "a crash that mentions nothing this dialect reads",
			stderr: "TypeError: Cannot read properties of undefined\n    at main (/cli.js:1:1)\n",
		},
		{
			// The terminal is the provider's account of the ending and stderr does
			// not second-guess it: an agent's tool wrote about being logged out,
			// and the provider ended on a refusal that stands.
			name:       "a terminal the provider wrote is not overridden by stderr",
			stream:     terminalErrorStream("refusal", "I cannot help with that"),
			stderr:     loginRefusedOnStderr + "\n",
			wantOutage: nil,
		},
		{
			// A terminal outage still says which channel it came on.
			name:       "a terminal outage names the envelope",
			stream:     terminalErrorStream("api_error", loginRefusedOnStderr),
			wantOutage: &backendapi.ProviderOutage{Cause: domain.ProviderUnauthenticated, Detail: "api_error: " + loginRefusedOnStderr, Channel: domain.ProviderChannelEnvelope},
		},
		{
			// A limit reported before the process died has already been answered.
			name:   "a limit reported before the death is the answer",
			stream: `{"type":"system","subtype":"init","session_id":"session-1","model":"claude-test"}` + "\n" + `{"type":"rate_limit_event","session_id":"session-1","rate_limit_info":{"status":"rejected","rateLimitType":"five_hour"}}` + "\n",
			stderr: loginRefusedOnStderr + "\n",
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			result, _ := runProcessFailure(t, testCase.stream, testCase.stderr)
			if !result.IsError {
				t.Fatalf("Run() lost the reported failure: %#v", result)
			}
			if !reflect.DeepEqual(result.ProviderOutage, testCase.wantOutage) {
				t.Fatalf("ProviderOutage = %#v, want %#v", result.ProviderOutage, testCase.wantOutage)
			}
		})
	}
}

// An overload is the transient death the harness already has a wait for. Two
// answers to the same terminal would leave which one a run took depending on the
// order the caller happened to read them.
func TestRunReportsAnOverloadOnlyAsAnOverload(t *testing.T) {
	t.Parallel()

	result, _ := runUsageLimitStream(t, terminalErrorStream("api_error", overloadedMessage))
	if result.ServerOverload == nil {
		t.Fatalf("Run() reported no server overload: %#v", result)
	}
	if result.TransientFailure != nil {
		t.Fatalf("an overload was also reported as a transient death: %#v", result.TransientFailure)
	}
}

// A refusal that stands is not weather. Relaunching would put the identical
// request in front of the provider and earn the identical answer, so these fail
// the run exactly as they always have.
func TestRunDoesNotRelaunchOnARefusalThatStands(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name   string
		stream string
	}{
		{name: "a request the provider could not read", stream: terminalErrorStream("api_error", "API Error: 400 Bad Request. Your request could not be read.")},
		{name: "a key that is not permitted", stream: terminalErrorStream("api_error", "API Error: 403 Forbidden")},
		{name: "a limit the provider is enforcing", stream: terminalErrorStream("api_error", "API Error: 429 Too Many Requests")},
		// The terminal reason is the claim. An agent that ended some other way is
		// reporting on its own work, however much its message looks like an API's.
		{name: "an ending that was not the API's", stream: terminalErrorStream("error_during_execution", connectionClosedMessage)},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			result, _ := runUsageLimitStream(t, testCase.stream)
			if result.TransientFailure != nil {
				t.Fatalf("a refusal that stands became a relaunch: %#v", result.TransientFailure)
			}
			if !result.IsError {
				t.Fatalf("Run() lost the reported failure: %#v", result)
			}
		})
	}
}

// The CLI retries an overload ten times on its own before it gives up. Those
// retries are its business and stay its business: only the terminal result it
// ends on asks the harness for anything.
func TestRunDoesNotTreatATransientRetryAsAServerOverload(t *testing.T) {
	t.Parallel()

	stream := strings.Join([]string{
		`{"type":"system","subtype":"init","session_id":"session-1","model":"claude-test"}`,
		`{"type":"system","subtype":"api_retry","session_id":"session-1","attempt":1,"max_retries":10,"error":"overloaded"}`,
		`{"type":"result","subtype":"success","session_id":"session-1","is_error":false,"result":"done","usage":{}}`,
	}, "\n") + "\n"
	result, _ := runUsageLimitStream(t, stream)
	if result.ServerOverload != nil {
		t.Fatalf("an api_retry became a server overload: %#v", result.ServerOverload)
	}
}

func TestRunRedactsSecretsInsideARateLimitPayload(t *testing.T) {
	t.Parallel()

	var events []execution.Event
	_, err := (Backend{
		Runner: &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessFailed, ExitCode: 1, Stdout: usageLimitStream(
			`{"status":"rejected","resetsAt":1755300000,"rateLimitType":"five_hour","overageDisabledReason":"super-secret-value"}`)}}},
		Clock: fixedClock{},
	}).Run(context.Background(), backendapi.RunRequest{
		RunID:            testRunID,
		Role:             domain.RoleDeveloper,
		ScratchDirectory: testScratch,
		WorkingDirectory: "/worktree",
		Prompt:           "implement",
		RedactValues:     []string{"super-secret-value"},
		EventSink: func(event execution.Event) error {
			events = append(events, event)
			return nil
		},
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if strings.Contains(string(events[1].Payload), "super-secret-value") {
		t.Fatalf("rate limit payload leaked a redacted value: %s", events[1].Payload)
	}
}

// TestTheReplyReachesAWatcherRedactedRecordedAndBeforeTheResult is the whole
// contract the streaming display rests on. What a watcher may be shown is
// bounded at both ends: it has been through the redactor, and the event that
// records it has already been persisted, so nothing can be put on a screen that
// the durable record does not hold.
func TestTheReplyReachesAWatcherRedactedRecordedAndBeforeTheResult(t *testing.T) {
	t.Parallel()

	const secret = "super-secret-value"
	assistant, err := json.Marshal(map[string]any{
		"type":       "assistant",
		"session_id": "session-1",
		"message":    map[string]any{"content": []any{map[string]any{"type": "text", "text": "the token is " + secret}}},
	})
	if err != nil {
		t.Fatalf("Marshal() assistant error = %v", err)
	}
	stream := string(assistant) + "\n" +
		`{"type":"result","subtype":"success","session_id":"session-1","is_error":false,"result":"the token is [REDACTED]"}` + "\n"

	// recorded counts the events persisted when each fragment arrived, so
	// "recorded first, shown second" is an assertion about order rather than a
	// claim about the code.
	var events []execution.Event
	var fragments []string
	var recordedWhenShown []int
	result, err := (Backend{StateRoot: testState, Runner: &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, Stdout: stream}}}}).Run(context.Background(), backendapi.RunRequest{
		RunID:            testRunID,
		Role:             domain.RoleProductManager,
		WorkingDirectory: "/repository",
		Prompt:           "what next?",
		AllowedTools:     []string{},
		RedactValues:     []string{secret},
		EventSink: func(event execution.Event) error {
			events = append(events, event)
			return nil
		},
		ReplySink: func(fragment string) {
			fragments = append(fragments, fragment)
			recordedWhenShown = append(recordedWhenShown, len(events))
		},
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(fragments) != 1 {
		t.Fatalf("fragments = %#v, want the one assistant message", fragments)
	}
	if strings.Contains(fragments[0], secret) || fragments[0] != "the token is [REDACTED]" {
		t.Fatalf("a watcher was shown %q", fragments[0])
	}
	// The fragment arrived after the event that records it and before the
	// terminal result the turn is built from, which is the whole reason there is
	// anything to show early.
	if recordedWhenShown[0] != 1 {
		t.Fatalf("the fragment was shown with %d event(s) recorded, want the one that records it", recordedWhenShown[0])
	}
	if events[len(events)-1].Type != execution.EventRunCompleted {
		t.Fatalf("last event = %s, want the terminal result after the fragment", events[len(events)-1].Type)
	}
	if result.FinalText != "the token is [REDACTED]" {
		t.Fatalf("FinalText = %q", result.FinalText)
	}
}

// TestAWatchedInvocationRecordsAndReturnsWhatAnUnwatchedOneDoes is the promise
// that showing a reply as it forms is presentation and nothing else. The same
// stream is parsed with and without somebody watching, and the events and the
// result are compared.
func TestAWatchedInvocationRecordsAndReturnsWhatAnUnwatchedOneDoes(t *testing.T) {
	t.Parallel()

	stream := strings.Join([]string{
		`{"type":"system","subtype":"init","session_id":"session-1","model":"claude-test","permissionMode":"plan"}`,
		`{"type":"assistant","session_id":"session-1","message":{"content":[{"type":"text","text":"Two goals, then."}]}}`,
		`{"type":"result","subtype":"success","session_id":"session-1","is_error":false,"result":"Two goals, then.","total_cost_usd":0.0125}`,
	}, "\n") + "\n"

	run := func(watch bool) ([]execution.Event, backendapi.RunResult) {
		t.Helper()

		var events []execution.Event
		request := backendapi.RunRequest{
			RunID:            testRunID,
			Role:             domain.RoleProductManager,
			WorkingDirectory: "/repository",
			Prompt:           "what next?",
			AllowedTools:     []string{},
			EventSink: func(event execution.Event) error {
				events = append(events, event)
				return nil
			},
		}
		if watch {
			request.ReplySink = func(string) {}
		}
		result, err := (Backend{StateRoot: testState, Runner: &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, Stdout: stream}}}}).Run(context.Background(), request)
		if err != nil {
			t.Fatalf("Run(watch=%v) error = %v", watch, err)
		}
		return events, result
	}

	watchedEvents, watchedResult := run(true)
	unwatchedEvents, unwatchedResult := run(false)
	if len(watchedEvents) != len(unwatchedEvents) {
		t.Fatalf("recorded %d event(s) watched and %d unwatched", len(watchedEvents), len(unwatchedEvents))
	}
	for index := range watchedEvents {
		if watchedEvents[index].Type != unwatchedEvents[index].Type ||
			string(watchedEvents[index].Payload) != string(unwatchedEvents[index].Payload) {
			t.Fatalf("event %d differs: watched %s %s, unwatched %s %s", index,
				watchedEvents[index].Type, watchedEvents[index].Payload,
				unwatchedEvents[index].Type, unwatchedEvents[index].Payload)
		}
	}
	if !reflect.DeepEqual(watchedResult, unwatchedResult) {
		t.Fatalf("watching changed the result:\nwatched   %#v\nunwatched %#v", watchedResult, unwatchedResult)
	}
}

// The build cache the run's own probe will need.
//
// A developer's first act is to execute the project's declared checks, and the
// toolchain writes what it compiles to a directory under the user's home that
// the run's sandbox does not grant. Left alone, the probe dies at setup with
// "operation not permitted" and reads as a broken toolchain rather than as a
// directory nobody granted, which is what five reports across four work items
// each rediscovered by hand. The invocation carries the redirect instead.
func TestAnInvocationCarriesABuildCacheTheRunMayWrite(t *testing.T) {
	t.Parallel()

	worktree := t.TempDir()
	if err := os.MkdirAll(filepath.Join(worktree, ".git"), 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	stream := `{"type":"result","subtype":"success","session_id":"s","is_error":false,"result":"done","total_cost_usd":0.01}` + "\n"
	runner := &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, Stdout: stream}}}
	if _, err := (Backend{Runner: runner, Clock: fixedClock{}}).Run(context.Background(), backendapi.RunRequest{
		RunID:            testRunID,
		Role:             domain.RoleDeveloper,
		ScratchDirectory: testScratch,
		WorkingDirectory: worktree,
		Prompt:           "implement the task",
	}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if want := "GOCACHE=" + testCache; !slices.Contains(runner.commands[0].Env, want) {
		t.Fatalf("the invocation's environment does not carry %q: %v", want, runner.commands[0].Env)
	}
	if settings, _ := optionValue(runner.commands[0].Args, "--settings"); !slices.Contains(sandboxWrites(t, settings), testCache) {
		t.Fatalf("GOCACHE names %q, which the developer's sandbox does not grant: %s", testCache, settings)
	}
	if _, err := os.Lstat(filepath.Join(worktree, ".git", "yoyodyne")); !os.IsNotExist(err) {
		t.Fatalf("something was made for the run inside the repository's Git directory (err = %v)", err)
	}
}

// The environment an invocation is made in is built from the allowlist rather
// than inherited, so a Slack token exported where the harness would inherit it
// -- a shell profile -- never reaches the provider or anything it starts. What
// does reach it is what it needs to run, and the provider's own settings, less
// any that is a credential: the provider authenticates from its home, not from
// a key in the environment.
func TestAnInvocationIsGivenAnExplicitEnvironmentWithoutTheSlackTokens(t *testing.T) {
	// t.Setenv is this process's environment, so this cannot run in parallel.
	t.Setenv("SLACK_BOT_TOKEN", "xoxb-exported-in-the-parent")
	t.Setenv("SLACK_APP_TOKEN", "xapp-exported-in-the-parent")
	t.Setenv("ANTHROPIC_API_KEY", "sk-exported-in-the-parent")
	t.Setenv("ANTHROPIC_BASE_URL", "https://proxy.example")

	stream := `{"type":"result","subtype":"success","session_id":"s","is_error":false,"result":"done","total_cost_usd":0.01}` + "\n"
	runner := &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, Stdout: stream}}}
	if _, err := (Backend{Runner: runner, Clock: fixedClock{}}).Run(context.Background(), backendapi.RunRequest{
		RunID:            testRunID,
		Role:             domain.RoleDeveloper,
		ScratchDirectory: testScratch,
		WorkingDirectory: t.TempDir(),
		Prompt:           "implement the task",
	}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	environment := runner.commands[0].Env
	for _, name := range []string{"SLACK_BOT_TOKEN", "SLACK_APP_TOKEN", "ANTHROPIC_API_KEY"} {
		if hasEnvironmentName(environment, name) {
			t.Errorf("the invocation's environment carries %s, which was exported in the parent and must not reach it: %v", name, environment)
		}
	}
	for _, name := range []string{"PATH", "HOME"} {
		if !hasEnvironmentName(environment, name) {
			t.Errorf("the invocation's environment does not carry %s, without which the provider cannot run: %v", name, environment)
		}
	}
	if !slices.Contains(environment, "ANTHROPIC_BASE_URL=https://proxy.example") {
		t.Errorf("the invocation's environment does not carry the provider's own setting: %v", environment)
	}
	// And it says which role it was made for, which is what lets a verb that
	// records a person's decision refuse a shell this agent opens.
	if role, launched := execution.LaunchedForRole(environment); !launched || role != domain.RoleDeveloper {
		t.Errorf("the invocation's environment does not mark it as launched for the developer: %v", environment)
	}
}

// A review is one turn nobody resumes, and what it writes into the cache is
// mostly the patch it is judging, which nothing reads back. Its invocation is
// given the five-minute cache lifetime, which keeps the prefix read where the
// next review follows soon and cuts the premium on the rest from double to a
// quarter over. No role that resumes a session — the developer or any
// management role — is given the five-minute lifetime, which would let the
// transcript it re-reads expire between turns; what the management roles are
// given instead is TestAManagementRoleIsCachedForAnHour's. An operator's own
// setting of the variable, carried through from the harness's environment, does
// not decide the reviewer's: the lifetime is a fact about the invocation's
// shape, and this adapter is what knows the shape.
func TestAReviewIsCachedForFiveMinutesAndNoResumedSessionIs(t *testing.T) {
	// t.Setenv is this process's environment, so this cannot run in parallel.
	t.Setenv(promptCacheLifetimeVariable, "1h")

	invoke := func(role domain.AgentRole, sessionID string) []string {
		t.Helper()
		stream := `{"type":"result","subtype":"success","session_id":"s","is_error":false,"result":"done","total_cost_usd":0.01}` + "\n"
		runner := &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, Stdout: stream}}}
		if _, err := (Backend{Runner: runner, Clock: fixedClock{}}).Run(context.Background(), backendapi.RunRequest{
			RunID:            testRunID,
			Role:             role,
			ScratchDirectory: testScratch,
			WorkingDirectory: t.TempDir(),
			Prompt:           "judge this",
			SystemPrompt:     "the contract",
			SessionID:        sessionID,
		}); err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		return runner.commands[0].Env
	}

	review := invoke(domain.RoleReviewer, "")
	if !slices.Contains(review, promptCacheLifetimeVariable+"="+singleTurnCacheLifetime) {
		t.Fatalf("a review's environment does not set the %s cache lifetime, so what it writes for nobody is kept an hour at double the rate: %v", singleTurnCacheLifetime, review)
	}
	if slices.Contains(review, promptCacheLifetimeVariable+"=1h") {
		t.Fatalf("a review's environment carries the operator's own lifetime beside the reviewer's: %v", review)
	}
	for _, role := range []domain.AgentRole{domain.RoleDeveloper, domain.RoleProductManager, domain.RoleDevelopmentManager, domain.RoleArchitect, domain.RoleProgramManager} {
		for _, sessionID := range []string{"", "session-to-resume"} {
			environment := invoke(role, sessionID)
			if slices.Contains(environment, promptCacheLifetimeVariable+"="+singleTurnCacheLifetime) {
				t.Fatalf("a %s invocation resuming %q is given the single-turn lifetime, which lets the transcript it re-reads every turn expire between turns: %v", role, sessionID, environment)
			}
		}
	}
}

// A management role's recurring turns start a new session about 45 minutes
// after the last, and read the unchanging part of their instructions from the
// cache the last one wrote, so their invocations are given the hour's lifetime
// whatever this machine's environment says; the provider's own choice is an
// hour only on a subscription. The developer is left to the provider.
func TestAManagementRoleIsCachedForAnHour(t *testing.T) {
	// t.Setenv is this process's environment, so this cannot run in parallel.
	t.Setenv(promptCacheLifetimeVariable, "5m")
	invoke := func(role domain.AgentRole) []string {
		t.Helper()
		stream := `{"type":"result","subtype":"success","session_id":"s","is_error":false,"result":"done","total_cost_usd":0.01}` + "\n"
		runner := &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, Stdout: stream}}}
		if _, err := (Backend{Runner: runner, Clock: fixedClock{}}).Run(context.Background(), backendapi.RunRequest{
			RunID: testRunID, Role: role, ScratchDirectory: testScratch, WorkingDirectory: t.TempDir(), Prompt: "a pass", SystemPrompt: "the contract",
		}); err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		return runner.commands[0].Env
	}
	for _, role := range []domain.AgentRole{domain.RoleProductManager, domain.RoleDevelopmentManager, domain.RoleArchitect, domain.RoleProgramManager} {
		environment := invoke(role)
		if !slices.Contains(environment, promptCacheLifetimeVariable+"="+conversationCacheLifetime) || slices.Contains(environment, promptCacheLifetimeVariable+"=5m") {
			t.Fatalf("a %s invocation is not given exactly the hour's cache lifetime, so its next recurring turn cannot read what this one wrote: %v", role, environment)
		}
	}
	if developer := invoke(domain.RoleDeveloper); slices.Contains(developer, promptCacheLifetimeVariable+"="+conversationCacheLifetime) {
		t.Fatalf("a developer invocation is given the management roles' lifetime: %v", developer)
	}
}

// A management role's invocation is made with Claude Code's git status snapshot
// turned off, whatever the harness's own environment says, because that
// snapshot is sent ahead of the briefing marked for the cache and changes every
// time the checkout's branch moves, so the next pass could never read the
// briefing back. The developer, who works with git, and the reviewer keep it.
func TestAManagementRoleIsNotSentTheCheckoutsGitStatus(t *testing.T) {
	// t.Setenv is this process's environment, so this cannot run in parallel.
	t.Setenv(gitSnapshotVariable, "0")
	invoke := func(role domain.AgentRole) []string {
		t.Helper()
		stream := `{"type":"result","subtype":"success","session_id":"s","is_error":false,"result":"done","total_cost_usd":0.01}` + "\n"
		runner := &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, Stdout: stream}}}
		if _, err := (Backend{Runner: runner, Clock: fixedClock{}}).Run(context.Background(), backendapi.RunRequest{
			RunID: testRunID, Role: role, ScratchDirectory: testScratch, WorkingDirectory: t.TempDir(), Prompt: "a pass", SystemPrompt: "the contract",
			CachedPromptBytes: len("a "),
		}); err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		return runner.commands[0].Env
	}
	for _, role := range []domain.AgentRole{domain.RoleProductManager, domain.RoleDevelopmentManager, domain.RoleArchitect, domain.RoleProgramManager} {
		environment := invoke(role)
		if !slices.Contains(environment, gitSnapshotVariable+"=1") || slices.Contains(environment, gitSnapshotVariable+"=0") {
			t.Fatalf("a %s invocation is sent the checkout's git status ahead of its cached briefing, so a pass after any landing writes the briefing again: %v", role, environment)
		}
	}
	for _, role := range []domain.AgentRole{domain.RoleDeveloper, domain.RoleReviewer} {
		if environment := invoke(role); slices.Contains(environment, gitSnapshotVariable+"=1") {
			t.Fatalf("a %s invocation has the git status snapshot turned off: %v", role, environment)
		}
	}
}

// A request naming an opening of its message that the next invocation will send
// the same is sent as stream-json input: one user message whose first text block
// is that opening and carries a cache marker with the invocation's own lifetime,
// and whose second is the rest. A request naming none, one outside the message,
// one that splits a character, or one for a role whose lifetime the adapter
// does not set is sent the plain prompt exactly as before.
func TestAMessageOpeningIsSentAsACachedBlockOfItsOwn(t *testing.T) {
	t.Parallel()
	invoke := func(role domain.AgentRole, prompt string, opening int) ([]string, string) {
		t.Helper()
		stream := `{"type":"result","subtype":"success","session_id":"s","is_error":false,"result":"done","total_cost_usd":0.01}` + "\n"
		runner := &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, Stdout: stream}}}
		if _, err := (Backend{Runner: runner, Clock: fixedClock{}}).Run(context.Background(), backendapi.RunRequest{
			RunID: testRunID, Role: role, ScratchDirectory: testScratch, WorkingDirectory: t.TempDir(), Prompt: prompt, SystemPrompt: "the contract",
			CachedPromptBytes: opening,
		}); err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		return runner.commands[0].Args, runner.prompts[0]
	}
	const opening, rest = "the work items, the same as last pass\n", "memories and this pass's message"
	for role, lifetime := range map[domain.AgentRole]string{domain.RoleArchitect: conversationCacheLifetime, domain.RoleReviewer: singleTurnCacheLifetime} {
		args, stdin := invoke(role, opening+rest, len(opening))
		if !slices.Contains(args, "--input-format") || !slices.Contains(args, "stream-json") {
			t.Fatalf("a %s invocation naming an opening was not given stream-json input: %v", role, args)
		}
		var line struct {
			Type    string `json:"type"`
			Message struct {
				Role    string `json:"role"`
				Content []struct {
					Type         string `json:"type"`
					Text         string `json:"text"`
					CacheControl *struct {
						Type string `json:"type"`
						TTL  string `json:"ttl"`
					} `json:"cache_control"`
				} `json:"content"`
			} `json:"message"`
		}
		if !strings.HasSuffix(stdin, "\n") || strings.Count(stdin, "\n") != 1 {
			t.Fatalf("stream-json input is not one line: %q", stdin)
		}
		if err := json.Unmarshal([]byte(stdin), &line); err != nil {
			t.Fatalf("stream-json input does not parse: %v: %q", err, stdin)
		}
		content := line.Message.Content
		if line.Type != "user" || line.Message.Role != "user" || len(content) != 2 {
			t.Fatalf("stream-json input is not one user message of two blocks: %q", stdin)
		}
		if content[0].Text != opening || content[1].Text != rest || content[1].CacheControl != nil {
			t.Fatalf("the blocks do not split the message at its opening: %q", stdin)
		}
		if marker := content[0].CacheControl; marker == nil || marker.Type != "ephemeral" || marker.TTL != lifetime {
			t.Fatalf("a %s invocation's opening is not marked for the cache with the %s lifetime its other markers carry: %q", role, lifetime, stdin)
		}
	}
	for _, plain := range []struct {
		name    string
		role    domain.AgentRole
		prompt  string
		opening int
	}{
		{"no opening", domain.RoleArchitect, opening + rest, 0},
		{"the whole message", domain.RoleArchitect, opening + rest, len(opening + rest)},
		{"past the message", domain.RoleArchitect, opening + rest, len(opening+rest) + 1},
		{"inside a character", domain.RoleArchitect, "café" + rest, len("caf") + 1},
		{"a developer", domain.RoleDeveloper, opening + rest, len(opening)},
	} {
		args, stdin := invoke(plain.role, plain.prompt, plain.opening)
		if slices.Contains(args, "--input-format") || stdin != plain.prompt {
			t.Fatalf("%s: the prompt was not sent plain: %v %q", plain.name, args, stdin)
		}
	}
}

func hasEnvironmentName(environment []string, name string) bool {
	for _, entry := range environment {
		if strings.HasPrefix(entry, name+"=") {
			return true
		}
	}
	return false
}

// run-f3755e3f's developer was ended twice: a terminal at $44.4602215, and after
// a watcher woke the session for one more turn, a second at $44.8557805. The
// invocation's cost is every ending's increment -- the first terminal's figure
// plus the $0.40 the second moved the session's total by -- so the meter prices
// the whole of it against the session's last figure rather than losing the turn
// to the anomaly event. A total that fell is one that restarted, and the figure
// after a restart counts whole, as it does for any terminal.
func TestRunCostsEveryTerminalAnInvocationEndedWith(t *testing.T) {
	t.Parallel()

	terminal := func(cost float64) string {
		encoded, err := json.Marshal(map[string]any{
			"type":            "result",
			"subtype":         "success",
			"session_id":      "session-1",
			"is_error":        false,
			"result":          "done",
			"terminal_reason": "completed",
			"total_cost_usd":  cost,
			"usage":           map[string]any{"input_tokens": 1},
		})
		if err != nil {
			t.Fatalf("Marshal() terminal error = %v", err)
		}
		return string(encoded)
	}
	for _, testCase := range []struct {
		name    string
		endings []float64
		want    float64
	}{
		{name: "one ending", endings: []float64{44.4602215}, want: 44.4602215},
		{name: "run-f3755e3f's two endings", endings: []float64{44.4602215, 44.8557805}, want: 44.4602215 + (44.8557805 - 44.4602215)},
		{name: "three endings", endings: []float64{1, 1.5, 2.25}, want: 2.25},
		{name: "a total that restarted", endings: []float64{3, 0.5}, want: 3.5},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			lines := []string{`{"type":"system","subtype":"init","session_id":"session-1","model":"claude-opus-5"}`}
			for _, cost := range testCase.endings {
				lines = append(lines, terminal(cost))
			}
			var events []execution.Event
			result, err := (Backend{
				Runner: &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, ExitCode: 0, Stdout: strings.Join(lines, "\n") + "\n"}}},
				Clock:  fixedClock{},
			}).Run(context.Background(), backendapi.RunRequest{
				RunID:            testRunID,
				Role:             domain.RoleDeveloper,
				ScratchDirectory: testScratch,
				WorkingDirectory: "/worktree",
				Prompt:           "finish the work",
				EventSink: func(event execution.Event) error {
					events = append(events, event)
					return nil
				},
			})
			if err != nil {
				t.Fatalf("Run() error = %v", err)
			}
			if !result.CostReported || math.Abs(result.CostUSD-testCase.want) > 1e-9 {
				t.Fatalf("CostUSD = %v (reported %v), want %v", result.CostUSD, result.CostReported, testCase.want)
			}
			// The anomaly still names the duplicate, and now says whose invocation
			// and which session its figure belongs to.
			anomalies := 0
			for _, event := range events {
				if !strings.Contains(string(event.Payload), `"anomaly":"duplicate_terminal_result"`) {
					continue
				}
				anomalies++
				for _, want := range []string{`"session_id":"session-1"`, `"role":"developer"`} {
					if !strings.Contains(string(event.Payload), want) {
						t.Fatalf("duplicate terminal payload is missing %s: %s", want, event.Payload)
					}
				}
			}
			if anomalies != len(testCase.endings)-1 {
				t.Fatalf("recorded %d duplicate terminal(s), want %d", anomalies, len(testCase.endings)-1)
			}
		})
	}
}

// The two readers take a duplicate's money off the anomaly event and hand it to
// the invocation whose terminal came before it, so they are right only while the
// backend records the terminal first. This drives the backend's own events into
// a run's log rather than a sequence a test wrote by hand: run-f3755e3f's first
// attempt ending twice, then the attempt that resumed its session, priced by the
// ledger behind `yoyo cost` and by the listing behind `yoyo status --spend`.
func TestRecordedDuplicateTerminalIsPricedOnTheInvocationItFollowed(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	runs, err := runstate.NewStore(root, "yoyodyne")
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	runID, err := runstate.NewRunID()
	if err != nil {
		t.Fatalf("NewRunID() error = %v", err)
	}
	now := fixedClock{}.Now()
	if err := runs.Create(runstate.State{
		SchemaVersion: runstate.StateSchemaVersion,
		RunID:         runID,
		ProductID:     "yoyodyne",
		RepositoryID:  "yoyodyne",
		WorkItemID:    "yoyodyne-ifd.435.2",
		Backend:       domain.BackendClaudeCode,
		Status:        runstate.StatusSucceeded,
		StartedAt:     now,
		UpdatedAt:     now,
		CompletedAt:   &now,
	}); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	terminal := func(cost float64) string {
		encoded, err := json.Marshal(map[string]any{
			"type":            "result",
			"subtype":         "success",
			"session_id":      "session-1",
			"is_error":        false,
			"result":          "done",
			"terminal_reason": "completed",
			"total_cost_usd":  cost,
			"usage":           map[string]any{"input_tokens": 1},
		})
		if err != nil {
			t.Fatalf("Marshal() terminal error = %v", err)
		}
		return string(encoded)
	}
	var sequence uint64
	for _, endings := range [][]float64{{44.4602215, 44.8557805}, {45.694919}} {
		lines := []string{`{"type":"system","subtype":"init","session_id":"session-1","model":"claude-opus-5"}`}
		for _, cost := range endings {
			lines = append(lines, terminal(cost))
		}
		scratch, err := execution.PrepareScratchDirectory(t.TempDir(), runID)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := (Backend{
			Runner: &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, ExitCode: 0, Stdout: strings.Join(lines, "\n") + "\n"}}},
			Clock:  fixedClock{},
		}).Run(context.Background(), backendapi.RunRequest{
			RunID:            runID,
			Role:             domain.RoleDeveloper,
			ScratchDirectory: scratch,
			WorkingDirectory: "/worktree",
			Prompt:           "finish the work",
			EventSink: func(event execution.Event) error {
				sequence++
				event.Sequence = sequence
				return runs.AppendEvent(event)
			},
		}); err != nil {
			t.Fatalf("Run() error = %v", err)
		}
	}

	// Every ending's increment in the one session: $44.46, the duplicate's $0.40,
	// and the resumed attempt's $0.84 -- which is the session's last figure.
	const want = 45.694919
	price, err := runs.Price("yoyodyne-ifd.435.2")
	if err != nil {
		t.Fatalf("Price() error = %v", err)
	}
	run := price.Runs[0]
	if math.Abs(run.CostUSD-want) > 1e-9 {
		t.Fatalf("ledger prices the run at %v, want %v", run.CostUSD, want)
	}
	// The duplicate lands on the first attempt, which is the order the backend
	// records it in, and adds no invocation of its own.
	if math.Abs(run.Phases.Development.CostUSD-44.8557805) > 1e-9 || run.Phases.Development.Invocations != 1 {
		t.Fatalf("development = %#v, want the first terminal and its duplicate as one invocation", run.Phases.Development)
	}
	if run.Phases.Repair.Invocations != 1 || math.Abs(run.Phases.Repair.CostUSD-(45.694919-44.8557805)) > 1e-9 {
		t.Fatalf("repair = %#v, want the resumed attempt priced against the duplicate's figure", run.Phases.Repair)
	}

	streams, err := runstate.NewStreamStore(root, "yoyodyne")
	if err != nil {
		t.Fatalf("NewStreamStore() error = %v", err)
	}
	report, err := streams.Spend(runstate.SpendQuery{Now: now})
	if err != nil {
		t.Fatalf("Spend() error = %v", err)
	}
	if totals := report.Totals(); totals.Calls != 2 || math.Abs(totals.CostUSD-want) > 1e-9 {
		t.Fatalf("listing reads %d invocation(s) at %v, want 2 at %v", totals.Calls, totals.CostUSD, want)
	}
}

// A routed attempt's gate reaches the command that runs the provider, so the
// attempt is registered before the provider can begin.
func TestRunStartsTheProviderBehindTheRequestsLaunchGate(t *testing.T) {
	t.Parallel()

	runner := &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, ExitCode: 0,
		Stdout: `{"type":"result","subtype":"success","session_id":"session-1","is_error":false,"result":"done"}` + "\n"}}}
	gate := &execution.LaunchGate{}
	if _, err := (Backend{Runner: runner}).Run(context.Background(), backendapi.RunRequest{
		RunID: testRunID, Role: domain.RoleDeveloper, ScratchDirectory: testScratch, WorkingDirectory: "/worktree", Prompt: "implement", LaunchGate: gate,
	}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if runner.commands[0].Gate != gate {
		t.Fatalf("the provider command's gate = %p, want the request's %p", runner.commands[0].Gate, gate)
	}
}

func TestFailedSessionKeepsLongProcessDiagnosticThroughTheRealAdapter(t *testing.T) {
	for _, count := range []int{2 * execution.MaxEventTextBytes, 2 << 20} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			root := t.TempDir()
			binary := filepath.Join(root, "provider")
			script := "#!/bin/sh\n" + fmt.Sprintf(`awk 'BEGIN { for(i=0;i<%d;i++) printf "x"; print " secret-value LAST_PROCESS_DIAGNOSTIC" }' >&2`, count) + "\n"
			script += "cat <<'RESULT'\n" + terminalErrorStream("process_exit_1", "terminal failure") + "RESULT\nexit 1\n"
			if err := os.WriteFile(binary, []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			conversations, err := runstate.NewConversationStore(root, "example")
			if err != nil {
				t.Fatal(err)
			}
			session, err := chat.Open(chat.Options{Role: domain.RoleArchitect, Agent: "architect", Backend: Backend{StateRoot: testState, Binary: binary, Runner: execution.OSProcessRunner{}}, Store: conversations, Model: "claude-test", Provider: domain.BackendClaudeCode, AccountAlias: "default", Repository: root, ProductID: "example", RepositoryID: "example", Briefing: chat.Briefing{Text: "Inspect the product.", GatheredAt: time.Now()}, RedactValues: []string{"secret-value"}})
			if err != nil {
				t.Fatal(err)
			}
			passes, _ := runstate.NewSweepStore(root, "example")
			reports, _ := runstate.NewReportStore(root, "example")
			for i := 0; i < 3; i++ {
				if _, err := session.Send(context.Background(), "inspect this scheduled pass"); err == nil {
					t.Fatal("session unexpectedly succeeded")
				}
				output := session.FailureOutput()
				if !strings.Contains(output, "LAST_PROCESS_DIAGNOSTIC") || strings.Contains(output, "secret-value") || !strings.Contains(output, "earlier output omitted") || len(output) > runstate.MaxSweepTextBytes {
					t.Fatalf("failure output = %q", output)
				}
				at := time.Now().Add(time.Duration(i) * time.Hour)
				if err := passes.Append(runstate.Sweep{Task: "architect-pass", Role: domain.RoleArchitect, StartedAt: at, EndedAt: at.Add(time.Minute), Failed: true, Problem: "session failed", FailureOutput: output}); err != nil {
					t.Fatal(err)
				}
			}
			if err := passes.RecordPassFailures(context.Background(), reports, report.Attribution{RepositoryID: "example"}, "factory-watch"); err != nil {
				t.Fatal(err)
			}
			findings, err := reports.List()
			if err != nil || len(findings) != 1 || !strings.Contains(findings[0].Message, "LAST_PROCESS_DIAGNOSTIC") || strings.Contains(findings[0].Message, "secret-value") {
				t.Fatalf("findings = %+v, %v", findings, err)
			}
		})
	}
}

// Claude Code prints credentials of its own, which the harness never held, when
// it fails, so the redactor it hands the process runner for its output removes a
// secret by its shape as well as the values it was given. The sample key is put
// together from pieces so no file carries one whole.
func TestRunRedactsTheProviderOutputBySecretShape(t *testing.T) {
	t.Parallel()

	key := "sk-" + "ant-" + "api03-" + strings.Repeat("A", 48)
	runner := &fakeRunner{results: []execution.ProcessResult{{
		Status: execution.ProcessSucceeded,
		Stdout: `{"type":"result","subtype":"success","session_id":"session-1","is_error":false,"result":"done"}` + "\n",
	}}}
	if _, err := (Backend{Runner: runner}).Run(context.Background(), backendapi.RunRequest{
		RunID:            testRunID,
		Role:             domain.RoleDeveloper,
		ScratchDirectory: testScratch,
		WorkingDirectory: "/worktree",
		Prompt:           "implement",
	}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(runner.commands) == 0 {
		t.Fatal("no process was run")
	}
	if got := runner.commands[0].Redactor.Redact("invalid x-api-key: " + key); strings.Contains(got, key) {
		t.Fatalf("the provider's output redactor kept a key it can recognize: %q", got)
	}
}

// A document a role writes reaches the harness inside its reply, and the reply
// passes through secret masking on the way. A configuration line whose value
// is an ordinary store name is part of the document, so it arrives exactly as
// the role wrote it, in the reply and in the reply's recorded events, while a
// real key beside it is still removed.
func TestADocumentInTheReplyKeepsAnOrdinaryConfigurationLine(t *testing.T) {
	t.Parallel()

	key := "sk-" + "ant-" + "api03-" + strings.Repeat("Q2xhdWRlS2V5", 5)
	const line = "      credential: keychain           # or file; never a path"
	reply := "Revised.\n```yoyodyne-artifact\n" + `{"documents":[{"action":"revise","id":"mcp-tools","body":"servers:\n` + line + `\n","reason":"example"}]}` + "\n```\nkey seen: " + key
	assistant, err := json.Marshal(map[string]any{
		"type":       "assistant",
		"session_id": "session-1",
		"message":    map[string]any{"content": []any{map[string]any{"type": "text", "text": reply}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := json.Marshal(map[string]any{"type": "result", "subtype": "success", "session_id": "session-1", "is_error": false, "result": reply})
	if err != nil {
		t.Fatal(err)
	}
	var events []execution.Event
	run, err := (Backend{StateRoot: testState, Runner: &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, Stdout: string(assistant) + "\n" + string(result) + "\n"}}}}).Run(context.Background(), backendapi.RunRequest{
		RunID:            testRunID,
		Role:             domain.RoleArchitect,
		WorkingDirectory: "/repository",
		Prompt:           "revise the design",
		AllowedTools:     []string{},
		EventSink: func(event execution.Event) error {
			events = append(events, event)
			return nil
		},
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if !strings.Contains(run.FinalText, line) {
		t.Fatalf("the configuration line did not reach the reply as written:\n%s", run.FinalText)
	}
	if strings.Contains(run.FinalText, key) || !strings.Contains(run.FinalText, "key seen: [REDACTED]") {
		t.Fatalf("the key beside it was not removed:\n%s", run.FinalText)
	}
	recorded := false
	for _, event := range events {
		if strings.Contains(string(event.Payload), key) {
			t.Fatalf("event %s recorded the key", event.Type)
		}
		recorded = recorded || strings.Contains(string(event.Payload), "credential: keychain")
	}
	if !recorded {
		t.Fatal("no recorded event carries the configuration line as written")
	}
}
