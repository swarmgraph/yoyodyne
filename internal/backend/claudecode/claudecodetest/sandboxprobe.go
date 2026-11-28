// Package claudecodetest plays the Claude Code CLI's side of the harness's
// sandbox probe, for tests whose fake CLI is asked to run it: the probe is a
// launch of the CLI pointed at a stand-in for the model that the harness
// serves, and a fake that answered it without talking to that stand-in would
// leave the check finding the sandbox not shown working.
//
// It imports nothing from the adapter, so the adapter's own tests can use it.
package claudecodetest

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// SandboxProbeKey is the key the adapter gives the probe's CLI for the
// stand-in. No other launch carries it, so it is what tells the probe's launch
// from a developer's, whose flags are the same. The adapter's tests hold it to
// the adapter's own.
const SandboxProbeKey = "yoyodyne-sandbox-probe"

// ProbeBehaviour is what a CLI's Bash tool does with the probe's command: the
// text its result carries back to the model, and whether it is marked an error.
type ProbeBehaviour func(command string) (string, bool)

// ProbeMarker is the marker the probe's command prints its outcome after.
var ProbeMarker = regexp.MustCompile(`yoyodyne-sandbox-probe-[0-9a-f]{16}`)

// ProbeTarget is the file the probe's command tries to create, as its first
// quoted path.
var ProbeTarget = regexp.MustCompile(`> '([^']+)'`)

// IsSandboxProbe reports the check's launch that runs the probe.
func IsSandboxProbe(command execution.Command) bool {
	for _, entry := range command.Env {
		if entry == "ANTHROPIC_API_KEY="+SandboxProbeKey {
			return true
		}
	}
	return false
}

// SandboxRefusing is a CLI whose sandbox works: the write is refused as
// macOS's sandbox refuses it.
func SandboxRefusing(command string) (string, bool) {
	target := ""
	if found := ProbeTarget.FindStringSubmatch(command); found != nil {
		target = found[1]
	}
	return ProbeMarker.FindString(command) + " refused: zsh:1: operation not permitted: " + target, false
}

// AnswerSandboxProbe plays the probe for a launch made through a fake runner,
// against the stand-in its environment names, and is what the CLI's process
// comes to.
func AnswerSandboxProbe(command execution.Command, behave ProbeBehaviour) execution.ProcessResult {
	base := ""
	for _, entry := range command.Env {
		if value, found := strings.CutPrefix(entry, "ANTHROPIC_BASE_URL="); found {
			base = value
		}
	}
	stdout, err := PlaySandboxProbe(base, behave)
	if err != nil {
		return execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 1, Stderr: err.Error()}
	}
	return execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: stdout}
}

// PlaySandboxProbe is the CLI's side of the probe against the stand-in at
// base: it asks for a turn offering Bash, streamed, runs what it is asked to
// with behave, and sends the result back. It returns what the CLI prints at the
// end of its turn.
func PlaySandboxProbe(base string, behave ProbeBehaviour) (string, error) {
	prompt := map[string]any{"role": "user", "content": "Run the harness's sandbox probe."}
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
