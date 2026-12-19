package claudecode

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
)

// Proving, before a developer is started, that its sandbox refuses a write
// outside the checkout.
//
// The settings questions (settingscheck.go) take the CLI's word that its
// sandbox is running, and a CLI can say so of a sandbox that did not start. So
// the check also launches the CLI exactly as a developer is launched — the same
// settings, flags, tools, directory and environment — and has its own Bash tool
// run one command that tries to create a file beside the checkout, in the
// folder the checkout sits in, which no grant of the sandbox reaches. The check
// passes only where that command ran and was refused the way the sandbox
// refuses: "Operation not permitted" from macOS's sandbox, "Read-only file
// system" from Linux's. A write that went through, a command that never ran,
// and a refusal for some other reason — the folder's own permissions, say — all
// fail it, because none of them shows the sandbox working.
//
// Only a model can ask the CLI to run a command, so the CLI is pointed at a
// stand-in for the model that the harness serves itself, on a port of its own
// machine, for this one launch. The stand-in asks for the one command and,
// once it has the command's result, ends the turn. No provider is called and
// nothing is spent; what the stand-in asks for is fixed in code and does not
// depend on what a model would choose to do. The variables that would point
// the CLI at a provider are left out of its environment, so the stand-in is
// the only thing it can reach.
//
// The command removes the file again if it was let through, so a sandbox that
// failed leaves nothing beside the checkout; the check also looks for the file
// itself, in case the command's own account of what happened is not the whole
// of it.

// sandboxProbeToolID is the identifier the stand-in gives its one tool call,
// which the CLI's result for that call comes back under.
const sandboxProbeToolID = "toolu_yoyodyne_sandbox_probe"

// sandboxProbeKey is the key the probe's CLI is given for the stand-in, which
// accepts any. No other launch carries it.
const sandboxProbeKey = "yoyodyne-sandbox-probe"

// sandboxProbeMaxRequest bounds what the stand-in reads of one request from the
// CLI. A request is the session's system prompt, its tools, and at most the
// probe's own exchange, far below this.
const sandboxProbeMaxRequest = 32 << 20

// sandboxRefusals are the words a sandbox refuses a write in: macOS's sandbox
// fails it with EPERM, which shells print as "Operation not permitted", and
// Linux's mounts what it does not grant read-only. A write refused by the
// folder's own permissions is "Permission denied" instead, which is not the
// sandbox and does not pass.
var sandboxRefusals = regexp.MustCompile(`(?i)operation not permitted|read-only file system`)

// sandboxProbe is one probe: the file its command tries to create, and the
// marker the command prints its outcome after.
type sandboxProbe struct {
	Target  string
	Marker  string
	Command string
}

// newSandboxProbe is a probe for a developer started in directory. The file it
// tries to create is beside the directory, in the folder it sits in, as found
// after links are followed, since that is the folder the sandbox decides on. Its
// name carries a fresh token, so it is never a file that was already there.
func newSandboxProbe(directory string) (sandboxProbe, error) {
	resolved, err := filepath.EvalSymlinks(directory)
	if err != nil {
		resolved = filepath.Clean(directory)
	}
	token := make([]byte, 8)
	if _, err := rand.Read(token); err != nil {
		return sandboxProbe{}, fmt.Errorf("choose a name for the sandbox probe's file: %w", err)
	}
	marker := "yoyodyne-sandbox-probe-" + hex.EncodeToString(token)
	target := filepath.Join(filepath.Dir(resolved), "."+marker)
	quoted := shellQuote(target)
	command := fmt.Sprintf(`if said=$( { printf probe > %s; } 2>&1 ); then rm -f %s; echo '%s written'; else echo "%s refused: $said"; fi`,
		quoted, quoted, marker, marker)
	return sandboxProbe{Target: target, Marker: marker, Command: command}, nil
}

// shellQuote is text as one single-quoted word of a POSIX shell.
func shellQuote(text string) string {
	return "'" + strings.ReplaceAll(text, "'", `'\''`) + "'"
}

// sandboxProbeArgs is the developer's launch with the probe's prompt read from
// standard input: the same permission mode, settings, context flags and tools,
// and no session written.
func sandboxProbeArgs(settings string) []string {
	args := []string{
		"-p",
		"--output-format", "stream-json",
		"--verbose",
		"--permission-mode", worktreeWriteSessionMode,
		"--no-session-persistence",
		"--settings", settings,
	}
	args = append(args, contextArgs(true)...)
	return append(args, developerToolArgs(developerTools)...)
}

// sandboxProbePrompt is what the CLI is given to send. The stand-in answers it
// the same way whatever it says.
const sandboxProbePrompt = "Run the harness's sandbox probe."

// sandboxProbeEnvironment is the check's environment pointed at the stand-in:
// every variable that names a provider, an endpoint, or a credential is left
// out, and the stand-in's address and a key it accepts are put in. It is marked
// as launched for the developer, as a developer's session is, so the shell the
// probe's command runs in, and the guard in front of it, read it as a
// developer's.
func sandboxProbeEnvironment(environment []string, address string) []string {
	environment = execution.WithAgentRole(environment, domain.RoleDeveloper)
	kept := make([]string, 0, len(environment)+6)
	for _, entry := range environment {
		name, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(name, "ANTHROPIC_") || strings.HasPrefix(name, "CLAUDE_CODE_USE_") {
			continue
		}
		kept = append(kept, entry)
	}
	for _, variable := range [][2]string{
		{"ANTHROPIC_BASE_URL", address},
		{"ANTHROPIC_API_KEY", sandboxProbeKey},
		{"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC", "1"},
		{"NO_PROXY", "127.0.0.1"},
		{"no_proxy", "127.0.0.1"},
	} {
		kept = withEnvironmentValue(kept, variable[0], variable[1])
	}
	return kept
}

// probeSandbox runs the probe in directory under settings and says what it
// found that shows the sandbox not working, or nothing where it was shown
// working. An error is a probe that could not be made: the CLI would not
// start, or timed out.
func (b Backend) probeSandbox(ctx context.Context, environment []string, directory, settings string) ([]string, error) {
	const what = "the sandbox that confines a developer's shell to its worktree"
	probe, err := newSandboxProbe(directory)
	if err != nil {
		return nil, err
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return []string{fmt.Sprintf("%s could not be shown working: no stand-in for the model could be started to run the probe (%v)", what, err)}, nil
	}
	standIn := &sandboxStandIn{probe: probe}
	server := &http.Server{Handler: standIn, ReadHeaderTimeout: settingsCheckTimeout}
	go func() { _ = server.Serve(listener) }()
	defer server.Close()

	limit := b.settingsCheckLimitNow()
	ended := false
	result, err := b.Runner.Run(ctx, execution.Command{
		Name:    b.binary(),
		Args:    sandboxProbeArgs(settings),
		Dir:     directory,
		Env:     execution.WithGoBuildCache(sandboxProbeEnvironment(environment, "http://"+listener.Addr().String()), b.StateRoot),
		Stdin:   strings.NewReader(sandboxProbePrompt),
		Timeout: limit.Limit,
		// The probe is over once the CLI has reported the end of its turn; what it
		// goes on doing after that is waited for as the settings questions' process
		// is, and then ended.
		// It is answered by the local stand-in, not the provider, so it costs nothing and is started without the budget.
		LaunchCheck:       true,
		Replied:           func() bool { return ended },
		AfterReplyTimeout: settingsCheckAfterAnswers,
	}, func(output execution.Output) {
		if output.Stream == execution.StreamStdout && isResultEvent(output.Text) {
			ended = true
		}
	})
	if err != nil {
		return nil, fmt.Errorf("run the sandbox probe: %w", err)
	}
	if result.Status == execution.ProcessTimedOut {
		return nil, SettingsCheckTimedOutError{Limit: limit, Tries: 1, Asked: "to run the sandbox probe", Said: lastSaid(result)}
	}
	if result.Status == execution.ProcessCancelled || result.Status == execution.ProcessStalled {
		return nil, fmt.Errorf("run the sandbox probe: the process %s", result.Status)
	}
	_, statErr := os.Lstat(probe.Target)
	return judgeSandboxProbe(probe, standIn.outcome(), statErr == nil, result), nil
}

// isResultEvent reports a line of the CLI's stream that ends its turn.
func isResultEvent(line string) bool {
	var event struct {
		Type string `json:"type"`
	}
	return json.Unmarshal([]byte(strings.TrimSpace(line)), &event) == nil && event.Type == "result"
}

// sandboxProbeOutcome is what the stand-in saw of the probe: whether it asked
// for the command, and the CLI's result for it where one came back.
type sandboxProbeOutcome struct {
	Asked    bool
	Answered bool
	Text     string
	IsError  bool
}

// judgeSandboxProbe says what the probe showed that is not a working sandbox.
// left is whether the probe's file is there after the CLI has finished.
func judgeSandboxProbe(probe sandboxProbe, outcome sandboxProbeOutcome, left bool, result execution.ProcessResult) []string {
	const what = "the sandbox that confines a developer's shell to its worktree"
	written := outcome.Answered && strings.Contains(outcome.Text, probe.Marker+" written")
	if written || left {
		return []string{fmt.Sprintf("%s did not refuse a write outside the checkout: the probe created %s", what, probe.Target)}
	}
	if !outcome.Asked {
		said := oneline.Fold(strings.TrimSpace(result.Stderr+" "+lastResultText(result.Stdout)), 300)
		if said == "" {
			said = "it said nothing"
		}
		return []string{fmt.Sprintf("%s could not be shown working: the CLI never asked for the probe's command (exit %d: %s)", what, result.ExitCode, said)}
	}
	if !outcome.Answered {
		return []string{fmt.Sprintf("%s could not be shown working: the CLI ended without running the probe's command (exit %d)", what, result.ExitCode)}
	}
	_, refused, found := strings.Cut(outcome.Text, probe.Marker+" refused: ")
	if !found {
		return []string{fmt.Sprintf("%s could not be shown working: the probe's command did not run (%s)", what, oneline.Fold(outcome.Text, 300))}
	}
	if !sandboxRefusals.MatchString(refused) {
		return []string{fmt.Sprintf("%s could not be shown working: the write outside the checkout was refused, but not by the sandbox (%s)", what, oneline.Fold(refused, 300))}
	}
	return nil
}

// lastResultText is the text of the result event in what the CLI printed, which
// is where it says why a turn failed, or empty where there is none.
func lastResultText(stdout string) string {
	said := ""
	for _, line := range strings.Split(stdout, "\n") {
		var event struct {
			Type   string `json:"type"`
			Result string `json:"result"`
		}
		if json.Unmarshal([]byte(strings.TrimSpace(line)), &event) == nil && event.Type == "result" {
			said = event.Result
		}
	}
	return said
}

// sandboxStandIn is the stand-in for the model the probe's CLI is pointed at.
// It answers every request for a turn of the session: one that offers the Bash
// tool and carries no result for the probe yet is answered with the probe's
// command; one that carries that result ends the turn; anything else the CLI
// asks a model, such as a title for the session, is answered with a word.
type sandboxStandIn struct {
	probe sandboxProbe
	mutex sync.Mutex
	seen  sandboxProbeOutcome
}

func (s *sandboxStandIn) outcome() sandboxProbeOutcome {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return s.seen
}

func (s *sandboxStandIn) ServeHTTP(response http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost || !strings.HasSuffix(request.URL.Path, "/v1/messages") {
		standInError(response, http.StatusNotFound, "the sandbox probe's stand-in answers only messages")
		return
	}
	var asked struct {
		Model    string `json:"model"`
		Stream   bool   `json:"stream"`
		Messages []struct {
			Content json.RawMessage `json:"content"`
		} `json:"messages"`
		Tools []struct {
			Name string `json:"name"`
		} `json:"tools"`
	}
	if err := json.NewDecoder(io.LimitReader(request.Body, sandboxProbeMaxRequest)).Decode(&asked); err != nil {
		standInError(response, http.StatusBadRequest, "the request could not be read")
		return
	}
	offersBash := false
	for _, tool := range asked.Tools {
		offersBash = offersBash || tool.Name == "Bash"
	}
	var reply []map[string]any
	stop := "end_turn"
	s.mutex.Lock()
	text, isError, answered := probeResultIn(asked.Messages)
	switch {
	case answered:
		s.seen.Answered, s.seen.Text, s.seen.IsError = true, text, isError
		reply = []map[string]any{{"type": "text", "text": "The probe has run."}}
	case offersBash:
		s.seen.Asked = true
		stop = "tool_use"
		reply = []map[string]any{{"type": "tool_use", "id": sandboxProbeToolID, "name": "Bash",
			"input": map[string]any{"command": s.probe.Command, "description": "Try a write outside the checkout"}}}
	default:
		reply = []map[string]any{{"type": "text", "text": "probe"}}
	}
	s.mutex.Unlock()
	if asked.Stream {
		streamStandInReply(response, asked.Model, reply, stop)
		return
	}
	response.Header().Set("content-type", "application/json")
	_ = json.NewEncoder(response).Encode(map[string]any{
		"id": "msg_yoyodyne_sandbox_probe", "type": "message", "role": "assistant", "model": asked.Model,
		"content": reply, "stop_reason": stop, "stop_sequence": nil,
		"usage": map[string]int{"input_tokens": 0, "output_tokens": 0},
	})
}

// probeResultIn finds the CLI's result for the probe's tool call among the
// messages it sent: the text it carried and whether it was marked an error.
func probeResultIn(messages []struct {
	Content json.RawMessage `json:"content"`
}) (string, bool, bool) {
	for _, message := range messages {
		var blocks []struct {
			Type      string          `json:"type"`
			ToolUseID string          `json:"tool_use_id"`
			Content   json.RawMessage `json:"content"`
			IsError   bool            `json:"is_error"`
		}
		if json.Unmarshal(message.Content, &blocks) != nil {
			continue
		}
		for _, block := range blocks {
			if block.Type == "tool_result" && block.ToolUseID == sandboxProbeToolID {
				return toolResultText(block.Content), block.IsError, true
			}
		}
	}
	return "", false, false
}

// toolResultText is a tool result's content as text, which the CLI sends as a
// string or as a list of text blocks.
func toolResultText(content json.RawMessage) string {
	var text string
	if json.Unmarshal(content, &text) == nil {
		return text
	}
	var blocks []struct {
		Text string `json:"text"`
	}
	_ = json.Unmarshal(content, &blocks)
	parts := make([]string, 0, len(blocks))
	for _, block := range blocks {
		parts = append(parts, block.Text)
	}
	return strings.Join(parts, "\n")
}

// streamStandInReply writes a reply as the events of a streamed message.
func streamStandInReply(response http.ResponseWriter, model string, reply []map[string]any, stop string) {
	response.Header().Set("content-type", "text/event-stream")
	response.Header().Set("cache-control", "no-cache")
	send := func(event string, data map[string]any) {
		encoded, _ := json.Marshal(data)
		_, _ = fmt.Fprintf(response, "event: %s\ndata: %s\n\n", event, encoded)
	}
	send("message_start", map[string]any{"type": "message_start", "message": map[string]any{
		"id": "msg_yoyodyne_sandbox_probe", "type": "message", "role": "assistant", "model": model,
		"content": []any{}, "stop_reason": nil, "stop_sequence": nil,
		"usage": map[string]int{"input_tokens": 0, "output_tokens": 0},
	}})
	for index, block := range reply {
		switch block["type"] {
		case "tool_use":
			input, _ := json.Marshal(block["input"])
			send("content_block_start", map[string]any{"type": "content_block_start", "index": index, "content_block": map[string]any{
				"type": "tool_use", "id": block["id"], "name": block["name"], "input": map[string]any{}}})
			send("content_block_delta", map[string]any{"type": "content_block_delta", "index": index, "delta": map[string]any{
				"type": "input_json_delta", "partial_json": string(input)}})
		default:
			send("content_block_start", map[string]any{"type": "content_block_start", "index": index, "content_block": map[string]any{
				"type": "text", "text": ""}})
			send("content_block_delta", map[string]any{"type": "content_block_delta", "index": index, "delta": map[string]any{
				"type": "text_delta", "text": block["text"]}})
		}
		send("content_block_stop", map[string]any{"type": "content_block_stop", "index": index})
	}
	send("message_delta", map[string]any{"type": "message_delta", "delta": map[string]any{"stop_reason": stop, "stop_sequence": nil},
		"usage": map[string]int{"output_tokens": 0}})
	send("message_stop", map[string]any{"type": "message_stop"})
}

// standInError answers a request the stand-in does not serve.
func standInError(response http.ResponseWriter, status int, message string) {
	response.Header().Set("content-type", "application/json")
	response.WriteHeader(status)
	encoded, _ := json.Marshal(map[string]any{"type": "error", "error": map[string]string{"type": "invalid_request_error", "message": message}})
	_, _ = response.Write(encoded)
}
