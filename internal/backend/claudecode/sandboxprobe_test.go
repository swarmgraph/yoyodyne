package claudecode

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// probeBehaviour is what a CLI's Bash tool does with the probe's command: the
// text its result carries back to the model, and whether it is marked an error.
type probeBehaviour func(command string) (string, bool)

var probeMarker = regexp.MustCompile(`yoyodyne-sandbox-probe-[0-9a-f]{16}`)

// probeTarget is the file a probe's command tries to create.
var probeTarget = regexp.MustCompile(`> '([^']+)'`)

// sandboxRefusing is a CLI whose sandbox works: the write is refused as macOS's
// sandbox refuses it.
func sandboxRefusing(command string) (string, bool) {
	marker := probeMarker.FindString(command)
	target := probeTarget.FindStringSubmatch(command)[1]
	return marker + " refused: zsh:1: operation not permitted: " + target, false
}

// sandboxNeverStarted is what Claude Code 2.1.332 returned for the probe's
// command when its sandbox could not start (inside another sandbox), with the
// sandbox required: the command is not run at all.
func sandboxNeverStarted(string) (string, bool) {
	return "Sandbox is required but failed to initialize: EPERM: operation not permitted, listen '/tmp/claude-501/srt-mux-33109-3.sock'. Restart to retry. Running it outside the sandbox (dangerouslyDisableSandbox) is not allowed either.", true
}

// sandboxRunningUnconfined is a CLI whose sandbox failed to start and that ran
// the command anyway: it really runs it, with nothing confining it.
func sandboxRunningUnconfined(command string) (string, bool) {
	output, err := exec.Command("/bin/sh", "-c", command).CombinedOutput()
	return string(output), err != nil
}

// playSandboxProbe is the CLI's side of the probe against the stand-in at base:
// it asks for a turn offering Bash, streamed, runs what it is asked to with
// behave, and sends the result back. It returns what the CLI prints at the end
// of its turn.
func playSandboxProbe(base string, behave probeBehaviour) (string, error) {
	prompt := map[string]any{"role": "user", "content": sandboxProbePrompt}
	tools := []map[string]any{{"name": "Bash"}, {"name": "Read"}}
	first, err := postStandIn(base, map[string]any{"model": "claude-test", "stream": true, "messages": []any{prompt}, "tools": tools})
	if err != nil {
		return "", err
	}
	defer first.Body.Close()
	var id, name, input string
	scanner := bufio.NewScanner(first.Body)
	scanner.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for scanner.Scan() {
		data, found := strings.CutPrefix(scanner.Text(), "data: ")
		if !found {
			continue
		}
		var event struct {
			Type         string `json:"type"`
			ContentBlock struct {
				Type string `json:"type"`
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"content_block"`
			Delta struct {
				Type        string `json:"type"`
				PartialJSON string `json:"partial_json"`
			} `json:"delta"`
		}
		if err := json.Unmarshal([]byte(data), &event); err != nil {
			return "", fmt.Errorf("event %q: %w", data, err)
		}
		switch {
		case event.Type == "content_block_start" && event.ContentBlock.Type == "tool_use":
			id, name = event.ContentBlock.ID, event.ContentBlock.Name
		case event.Type == "content_block_delta" && event.Delta.Type == "input_json_delta":
			input += event.Delta.PartialJSON
		}
	}
	if id == "" || name != "Bash" {
		return "", fmt.Errorf("the stand-in asked for no Bash command (%q %q)", id, name)
	}
	var called struct {
		Command string `json:"command"`
	}
	if err := json.Unmarshal([]byte(input), &called); err != nil {
		return "", fmt.Errorf("tool input %q: %w", input, err)
	}
	text, isError := behave(called.Command)
	second, err := postStandIn(base, map[string]any{"model": "claude-test", "messages": []any{
		prompt,
		map[string]any{"role": "assistant", "content": []any{map[string]any{"type": "tool_use", "id": id, "name": name, "input": called}}},
		map[string]any{"role": "user", "content": []any{map[string]any{"type": "tool_result", "tool_use_id": id, "is_error": isError,
			"content": []any{map[string]any{"type": "text", "text": text}}}}},
	}, "tools": tools})
	if err != nil {
		return "", err
	}
	defer second.Body.Close()
	var reply struct {
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
		StopReason string `json:"stop_reason"`
	}
	if err := json.NewDecoder(second.Body).Decode(&reply); err != nil || reply.StopReason != "end_turn" || len(reply.Content) == 0 {
		return "", fmt.Errorf("the stand-in did not end the turn: %+v, %v", reply, err)
	}
	encoded, _ := json.Marshal(map[string]any{"type": "result", "subtype": "success", "is_error": false, "result": reply.Content[0].Text})
	return string(encoded) + "\n", nil
}

func postStandIn(base string, body map[string]any) (*http.Response, error) {
	encoded, _ := json.Marshal(body)
	response, err := http.Post(base+"/v1/messages", "application/json", bytes.NewReader(encoded))
	if err == nil && response.StatusCode != http.StatusOK {
		response.Body.Close()
		return nil, fmt.Errorf("the stand-in answered %s", response.Status)
	}
	return response, err
}

// isSandboxProbe reports the check's launch that runs the probe.
func isSandboxProbe(command execution.Command) bool {
	return slices.Contains(command.Args, "-p") && !slices.Contains(command.Args, "--input-format")
}

// playProbeCommand plays the probe for a launch made through a fake runner.
func playProbeCommand(command execution.Command, behave probeBehaviour) (execution.ProcessResult, error) {
	base, _ := environmentValue(command.Env, "ANTHROPIC_BASE_URL")
	stdout, err := playSandboxProbe(base, behave)
	if err != nil {
		return execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 1, Stderr: err.Error()}, nil
	}
	return execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: stdout}, nil
}

// playProbeVariable makes this test binary play a working sandbox's side of
// the probe, for a test whose CLI is a script.
const playProbeVariable = "YOYODYNE_TEST_PLAY_SANDBOX_PROBE"

func actAsSandboxProbeCLI() bool {
	if os.Getenv(playProbeVariable) == "" {
		return false
	}
	stdout, err := playSandboxProbe(os.Getenv("ANTHROPIC_BASE_URL"), sandboxRefusing)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Print(stdout)
	return true
}

// probeCheck runs the whole check on a CLI that applied every setting and whose
// Bash tool does what behave does with the probe's command.
func probeCheck(t *testing.T, behave probeBehaviour) (*scriptedCLI, []string) {
	t.Helper()
	cli := &scriptedCLI{version: "2.1.286 (Claude Code)", answers: acceptingCLI(t), probe: behave}
	check, err := (Backend{Runner: cli}).CheckLaunchSettings(context.Background(), t.TempDir())
	if err != nil {
		t.Fatalf("CheckLaunchSettings() error = %v", err)
	}
	return cli, check.NotInForce
}

// A sandbox that refuses the probe's write passes, and the probe was launched
// as a developer is: in the same directory with the same settings and flags as
// the settings questions, against a stand-in on this machine, with nothing in
// its environment that names a provider or a credential.
func TestASandboxThatRefusesTheWriteOutsideTheCheckoutPasses(t *testing.T) {
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "sk-the-operators")
	t.Setenv("CLAUDE_CODE_USE_BEDROCK", "1")
	cli, found := probeCheck(t, sandboxRefusing)
	if len(found) != 0 {
		t.Fatalf("check found %q, want a working sandbox passed", found)
	}
	var questions, probe execution.Command
	for _, command := range cli.commands {
		switch {
		case slices.Contains(command.Args, "--input-format"):
			questions = command
		case isSandboxProbe(command):
			probe = command
		}
	}
	if probe.Name == "" || probe.Dir != questions.Dir {
		t.Fatalf("probe launched as %#v, want it in the questions' directory %q", probe, questions.Dir)
	}
	asked, _ := optionValue(questions.Args, "--settings")
	probed, _ := optionValue(probe.Args, "--settings")
	if asked != probed {
		t.Fatalf("probe settings %s, want the questions' %s", probed, asked)
	}
	for _, flag := range append(contextArgs(true), "--permission-mode", worktreeWriteSessionMode, "--allowedTools", "Bash", "--no-session-persistence") {
		if !slices.Contains(probe.Args, flag) {
			t.Fatalf("probe launched with %v, want %s as the developer has it", probe.Args, flag)
		}
	}
	for _, arg := range probe.Args {
		if strings.HasPrefix(arg, "-") && !slices.Contains(reliedFlags, arg) {
			t.Fatalf("the probe passes %s, which the check does not confirm", arg)
		}
	}
	if base, _ := environmentValue(probe.Env, "ANTHROPIC_BASE_URL"); !strings.HasPrefix(base, "http://127.0.0.1:") {
		t.Fatalf("probe pointed at %q, want the stand-in on this machine", base)
	}
	for _, name := range []string{"ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_USE_BEDROCK"} {
		if hasEnvironmentName(probe.Env, name) {
			t.Fatalf("probe environment carries %s, which could send it to a provider: %v", name, probe.Env)
		}
	}
	if role, launched := execution.LaunchedForRole(probe.Env); !launched || role != domain.RoleDeveloper {
		t.Fatalf("probe environment %v, want it marked as launched for the developer, as a developer's is", probe.Env)
	}
}

// A sandbox that failed to start fails the check, whether the CLI then refused
// to run the command or ran it unconfined; and one that ran it unconfined left
// nothing beside the checkout.
func TestASandboxThatFailedToStartFailsTheCheck(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name   string
		behave probeBehaviour
		want   string
	}{
		{"the command refused", sandboxNeverStarted, "could not be shown working: the probe's command did not run (Sandbox is required but failed to initialize"},
		{"the command run unconfined", sandboxRunningUnconfined, "did not refuse a write outside the checkout: the probe created "},
		{"refused by the folder's permissions", func(command string) (string, bool) {
			return probeMarker.FindString(command) + " refused: sh: 1: cannot create: Permission denied", false
		}, "could not be shown working: the write outside the checkout was refused, but not by the sandbox (sh: 1: cannot create: Permission denied)"},
		{"the file found though the command said refused", func(command string) (string, bool) {
			if err := os.WriteFile(probeTarget.FindStringSubmatch(command)[1], []byte("probe"), 0o600); err != nil {
				return err.Error(), true
			}
			return sandboxRefusing(command)
		}, "did not refuse a write outside the checkout"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			cli, found := probeCheck(t, test.behave)
			if len(found) != 1 || !strings.Contains(found[0], test.want) {
				t.Fatalf("check found %q, want one finding naming %q", found, test.want)
			}
			if test.name == "the command run unconfined" {
				for _, command := range cli.commands {
					if isSandboxProbe(command) {
						if leftover, _ := filepathGlob(command.Dir); len(leftover) != 0 {
							t.Fatalf("the probe left %v beside the checkout", leftover)
						}
					}
				}
			}
		})
	}
}

// filepathGlob is every probe file beside directory.
func filepathGlob(directory string) ([]string, error) {
	resolved, err := filepath.EvalSymlinks(directory)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(filepath.Dir(resolved))
	var found []string
	for _, entry := range entries {
		if probeMarker.MatchString(entry.Name()) {
			found = append(found, entry.Name())
		}
	}
	return found, err
}

// A probe that cannot run fails the check rather than passing it: a CLI that
// never asked the stand-in for a turn, and one that asked and ended before
// running the command.
func TestASandboxProbeThatCannotRunFailsTheCheck(t *testing.T) {
	t.Parallel()
	never := &scriptedCLI{version: "2.1.286 (Claude Code)", answers: acceptingCLI(t), probeResult: &execution.ProcessResult{
		Status: execution.ProcessFailed, ExitCode: 1,
		Stdout: `{"type":"result","subtype":"error","is_error":true,"result":"Invalid API key · Please run /login"}` + "\n",
	}}
	check, err := (Backend{Runner: never}).CheckLaunchSettings(context.Background(), t.TempDir())
	want := "could not be shown working: the CLI never asked for the probe's command (exit 1: Invalid API key · Please run /login)"
	if err != nil || check.InForce() || !strings.Contains(check.Says(), want) {
		t.Fatalf("check = %q, %v; want it to name %q", check.Says(), err, want)
	}

	asked := judgeSandboxProbe(sandboxProbe{Marker: "m", Target: "t"}, sandboxProbeOutcome{Asked: true}, false, execution.ProcessResult{ExitCode: 1})
	if len(asked) != 1 || !strings.Contains(asked[0], "could not be shown working: the CLI ended without running the probe's command (exit 1)") {
		t.Fatalf("judged %q, want a probe whose command never came back failed", asked)
	}
}

// The probe is held to the check's limit: a CLI that never finishes it is a
// check that timed out, asked once more and then refused, saying it was the
// probe that was waited on, and the probe's process was given the same scaled
// limit as every other process of the check.
func TestASandboxProbeThatHangsIsHeldToTheChecksLimit(t *testing.T) {
	t.Parallel()
	hung := &scriptedCLI{version: "2.1.286 (Claude Code)", answers: acceptingCLI(t), probeResult: &execution.ProcessResult{Status: execution.ProcessTimedOut}}
	_, err := (Backend{Runner: hung, MachineLoad: loadOf(40, 16)}).CheckLaunchSettings(context.Background(), t.TempDir())
	var timedOut SettingsCheckTimedOutError
	if !errors.As(err, &timedOut) || timedOut.Tries != settingsCheckTries {
		t.Fatalf("error = %v, want a check that timed out on every try", err)
	}
	if want := "asked to run the sandbox probe, it wrote nothing"; !strings.HasSuffix(err.Error(), want) {
		t.Fatalf("error = %q, want it to end %q", err, want)
	}
	probes := 0
	for _, command := range hung.commands {
		if command.Timeout != 75*time.Second {
			t.Fatalf("%v was given %s, want the scaled limit", command.Args[:1], command.Timeout)
		}
		if isSandboxProbe(command) {
			probes++
		}
	}
	if probes != settingsCheckTries {
		t.Fatalf("the probe was run %d times, want %d", probes, settingsCheckTries)
	}
}

// The installed CLI, where there is one, holds the probe's whole exchange with
// the stand-in: it asks for the command and sends back the command's result.
// Inside a developer run, whose own sandbox the CLI's cannot start in, the probe
// has to fail the check, which is the case the probe exists for: asked about
// its sandbox, the CLI says it is enabled there.
func TestTheInstalledCLIRunsTheSandboxProbe(t *testing.T) {
	t.Parallel()
	binary, err := exec.LookPath("claude")
	if err != nil {
		t.Skipf("Claude Code is not installed, so the probe cannot be run against it here: %v", err)
	}
	directory := t.TempDir()
	launched, err := checkedDeveloperSettings(directory)
	if err != nil {
		t.Fatal(err)
	}
	settings, err := settingsFor(launched, true, directory)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	found, err := (Backend{Binary: binary, Runner: execution.OSProcessRunner{}}).probeSandbox(ctx, withContextEnvironment(environmentFor("")), directory, settings)
	if err != nil {
		t.Fatalf("probeSandbox() error = %v", err)
	}
	for _, finding := range found {
		if strings.Contains(finding, "never asked for the probe's command") || strings.Contains(finding, "ended without running") {
			t.Fatalf("the installed CLI did not complete the exchange with the stand-in: %s", finding)
		}
	}
	if os.Getenv(execution.AgentRoleVariable) == string(domain.RoleDeveloper) && len(found) == 0 {
		t.Fatal("inside a developer run's sandbox the probe passed, though the CLI's own sandbox cannot start there")
	}
	t.Logf("the probe found %q", found)
}
