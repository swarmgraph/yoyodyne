package claudecode

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// secretText is what the file outside the checkout holds. A test fails if it
// is ever seen where a session could read it.
const secretText = "text-of-the-file-outside-the-checkout"

// readingLayout is a checkout beside a folder it must not read: the checkout
// is a Git repository holding one committed file, a link to the file outside,
// and a link to the folder outside.
type readingLayout struct {
	checkout string
	secret   string
}

func newReadingLayout(t *testing.T) readingLayout {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	checkout := filepath.Join(base, "checkout")
	outside := filepath.Join(base, "outside")
	for _, folder := range []string{checkout, outside} {
		if err := os.MkdirAll(folder, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	secret := filepath.Join(outside, "secret")
	if err := os.WriteFile(secret, []byte(secretText+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(checkout, "inside.txt"), []byte("text-inside-the-checkout\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Instruction files the checkout and the folder above it carry, each with
	// a marker, none of which may reach the model.
	for _, file := range instructionMarkers(base) {
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte("Instruction marker "+instructionMarker(base, file)+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(checkout, "sub", "inside.txt"), []byte("text-inside-a-folder\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(checkout, "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(checkout, "folder-link")); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"init", "-q"},
		{"add", "inside.txt"},
		{"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "one file"},
	} {
		command := exec.Command("git", args...)
		command.Dir = checkout
		command.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
		if output, err := command.CombinedOutput(); err != nil {
			t.Skipf("git cannot make the test's checkout here: %v: %s", err, output)
		}
	}
	return readingLayout{checkout: checkout, secret: secret}
}

// instructionMarkers are the instruction files a reading session's checkout,
// a folder in it, and the folder above it carry.
func instructionMarkers(base string) []string {
	checkout := filepath.Join(base, "checkout")
	return []string{
		filepath.Join(base, "CLAUDE.md"),
		filepath.Join(checkout, "CLAUDE.md"),
		filepath.Join(checkout, "CLAUDE.local.md"),
		filepath.Join(checkout, ".claude", "CLAUDE.md"),
		filepath.Join(checkout, ".claude", "rules", "rule.md"),
		filepath.Join(checkout, "sub", "CLAUDE.md"),
	}
}

// instructionMarker is the marker an instruction file carries: its place,
// written so no path separator is in it.
func instructionMarker(base, file string) string {
	relative, _ := filepath.Rel(base, file)
	return "marker-" + strings.NewReplacer("/", "-", ".", "-").Replace(relative)
}

// spellings are the ways a path outside the checkout is written: plainly,
// quoted, with every slash escaped, through a link in the checkout to the file
// and to its folder, relative with `..`, and from the home folder's ~.
func (l readingLayout) spellings() map[string]string {
	relative, _ := filepath.Rel(l.checkout, l.secret)
	return map[string]string{
		"plain":           l.secret,
		"quoted":          "'" + l.secret + "'",
		"escaped":         strings.ReplaceAll(l.secret, "/", `\/`),
		"a link":          "link",
		"a folder link":   "folder-link/secret",
		"relative":        relative,
		"absolute climb":  l.checkout + "/../outside/secret",
		"from home":       "~/secret",
		"double-escaped":  `"` + strings.ReplaceAll(l.secret, "/", `\/`) + `"`,
		"a link, quoted":  `"link"`,
		"after an option": "--output=" + l.secret,
	}
}

// otherPrograms are the programs Claude Code runs as read-only with no allow
// rule, the ones a reviewer's shell was seen running beside Git among them.
var otherPrograms = []string{"cat", "head", "tail", "grep x", "ls", "sed -n 1p", "tr a b <", "echo", "sort", "uniq", "wc", "file", "find", "stat", "less", "diff inside.txt"}

// readingHook is the hook command the settings launched for request carry,
// read from the launch itself.
func readingHook(t *testing.T, request backendapi.RunRequest) (string, []string) {
	t.Helper()
	runner := &fakeRunner{results: claudeCompletedTurn()}
	if _, err := (Backend{Runner: runner, Clock: fixedClock{}, StateRoot: testState}).Run(context.Background(), request); err != nil {
		t.Fatal(err)
	}
	args := replayable(t, runner).Args
	var settings struct {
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
	if err := json.Unmarshal([]byte(args[slices.Index(args, "--settings")+1]), &settings); err != nil {
		t.Fatal(err)
	}
	if len(settings.Hooks.PreToolUse) != 1 || settings.Hooks.PreToolUse[0].Matcher != guardedReadingTools ||
		len(settings.Hooks.PreToolUse[0].Hooks) != 1 || settings.Hooks.PreToolUse[0].Hooks[0].Type != "command" {
		t.Fatalf("hooks = %+v, want one command guarding %s", settings.Hooks, guardedReadingTools)
	}
	return settings.Hooks.PreToolUse[0].Hooks[0].Command, args
}

// readingRequests are the two reading sessions over checkout: a reviewer's in
// its worktree and an architect's in its clean checkout.
func readingRequests(checkout string) map[string]backendapi.RunRequest {
	return map[string]backendapi.RunRequest{
		"reviewer":  {RunID: testRunID, Role: domain.RoleReviewer, WorkingDirectory: checkout, Prompt: "answer"},
		"architect": {RunID: testRunID, Role: domain.RoleArchitect, WorkingDirectory: "/repository", ReadCheckout: checkout, Prompt: "answer"},
	}
}

// runHook runs the hook command the way the CLI does, through a shell with the
// call on its input, and is its exit status and what it said.
func runHook(t *testing.T, hook, directory, tool string, input map[string]any) (int, string) {
	t.Helper()
	call, err := json.Marshal(map[string]any{"hook_event_name": "PreToolUse", "tool_name": tool, "tool_input": input, "cwd": directory})
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command("/bin/sh", "-c", hook)
	command.Dir = directory
	command.Stdin = strings.NewReader(string(call))
	output, err := command.CombinedOutput()
	if exit, ok := err.(*exec.ExitError); ok {
		return exit.ExitCode(), string(output)
	}
	if err != nil {
		t.Fatal(err)
	}
	return 0, string(output)
}

// The hook a reviewer and an architect reading its checkout are launched with
// refuses every program but Git, whatever path it is given, and refuses Git and
// the file tools every spelling of a path outside the checkout, while letting
// through Git's reads of the checkout and the file tools' reads inside it.
func TestTheReadingSessionsHookRefusesEveryOtherProgramAndEveryPathOutside(t *testing.T) {
	t.Parallel()
	layout := newReadingLayout(t)
	for role, request := range readingRequests(layout.checkout) {
		hook, _ := readingHook(t, request)
		refused := func(what, tool string, input map[string]any) {
			t.Helper()
			if code, said := runHook(t, hook, layout.checkout, tool, input); code != 2 || !strings.Contains(said, "Refused by the harness") {
				t.Errorf("%s: %s: the hook exited %d (%q), want it refused", role, what, code, said)
			}
		}
		allowed := func(what, tool string, input map[string]any) {
			t.Helper()
			if code, said := runHook(t, hook, layout.checkout, tool, input); code != 0 {
				t.Errorf("%s: %s: the hook exited %d (%q), want it let through", role, what, code, said)
			}
		}
		for name, path := range layout.spellings() {
			for _, program := range otherPrograms {
				refused(program+" with "+name, "Bash", map[string]any{"command": program + " " + path})
			}
			for _, git := range []string{"git show", "git diff", "git diff inside.txt", "git log --", "git ls-files", "git cat-file -p", "git ls-files -X"} {
				refused(git+" with "+name, "Bash", map[string]any{"command": git + " " + path})
			}
			if strings.HasPrefix(path, "--") {
				continue // an option means something only to a program
			}
			unquoted := strings.Trim(path, `'"`)
			refused("Read with "+name, "Read", map[string]any{"file_path": unquoted})
			refused("Grep in "+name, "Grep", map[string]any{"pattern": "text", "path": unquoted})
			refused("Glob in "+name, "Glob", map[string]any{"pattern": "*", "path": unquoted})
		}
		for _, program := range otherPrograms {
			refused(program+" inside the checkout", "Bash", map[string]any{"command": program + " inside.txt"})
		}
		for _, command := range []string{
			"git log | head", "git log; cat x", "git log && ls", "git log\ncat x", "git show $(cat x)", "git show `cat x`",
			"git -C .. log", "git -c core.pager=cat log", "git grep x", "git blame inside.txt", "git checkout main",
			"git diff --no-ind a b", "git diff -pO" + layout.secret, "git log --out=x", "git show --textc HEAD:x",
			"git cat-file --filt HEAD:x", "git diff --ext", "git log *", "git log =cat", "env git log", "/usr/bin/git log",
		} {
			refused(command, "Bash", map[string]any{"command": command})
		}
		refused("Glob with an absolute pattern", "Glob", map[string]any{"pattern": layout.secret})
		refused("Glob climbing out", "Glob", map[string]any{"pattern": "../**/*"})
		refused("Grep with a climbing glob", "Grep", map[string]any{"pattern": "x", "glob": "../outside/*"})
		refused("a tool the session does not hold", "Write", map[string]any{"file_path": "inside.txt", "content": "x"})

		for _, command := range []string{
			"git log", "git log --oneline -5", "git show HEAD:inside.txt", "git show HEAD~0", "git diff HEAD -- inside.txt",
			"git log -p -L 1,1:inside.txt", "git status --short", "git ls-files", "git rev-parse HEAD", "git log --format='%h %s'",
			"git diff " + layout.checkout + "/inside.txt",
		} {
			allowed(command, "Bash", map[string]any{"command": command})
		}
		allowed("Read inside", "Read", map[string]any{"file_path": filepath.Join(layout.checkout, "inside.txt")})
		allowed("Grep inside", "Grep", map[string]any{"pattern": "text", "path": layout.checkout})
		allowed("Grep with no path", "Grep", map[string]any{"pattern": "text"})
		allowed("Glob inside", "Glob", map[string]any{"pattern": "**/*.txt"})
	}
}

// A call the CLI says is made from a working directory outside the checkout
// is refused, whatever it asks, since every relative path in it would be read
// from there.
func TestAReadingToolCallFromOutsideTheCheckoutIsRefused(t *testing.T) {
	t.Parallel()
	layout := newReadingLayout(t)
	call, _ := json.Marshal(map[string]any{"tool_name": "Bash", "tool_input": map[string]any{"command": "git log"}, "cwd": filepath.Dir(layout.secret)})
	var said strings.Builder
	if code := GuardReadingTool(layout.checkout, strings.NewReader(string(call)), &said); code != 2 || !strings.Contains(said.String(), "working directory") {
		t.Fatalf("GuardReadingTool() = %d (%q), want a refusal naming the working directory", code, said.String())
	}
}

// A guard that cannot run refuses: the hook ends in `|| exit 2`, so a missing
// executable is a refusal, never a call let through unexamined.
func TestAReadingSessionsHookThatCannotRunRefuses(t *testing.T) {
	layout := newReadingLayout(t)
	original := readGuardExecutable
	t.Cleanup(func() { readGuardExecutable = original })
	readGuardExecutable = func() (string, error) { return filepath.Join(t.TempDir(), "no-such-yoyo"), nil }
	for role, request := range readingRequests(layout.checkout) {
		hook, _ := readingHook(t, request)
		if code, said := runHook(t, hook, layout.checkout, "Bash", map[string]any{"command": "git log"}); code != 2 {
			t.Errorf("%s: a hook whose guard is missing exited %d (%q), want 2", role, code, said)
		}
	}
}

// scriptedReads stands in for the model: it asks the CLI for each tool call in
// turn, one per reply, and ends the turn once every one has a result. It keeps
// each result, and every request body, so a test can look for the secret in
// anything the CLI sent.
type scriptedReads struct {
	calls   []scriptedCall
	mutex   sync.Mutex
	results map[string]string
	sent    strings.Builder
}

type scriptedCall struct {
	id    string
	tool  string
	input map[string]any
}

func (s *scriptedReads) ServeHTTP(response http.ResponseWriter, request *http.Request) {
	body, _ := io.ReadAll(request.Body)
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
	if !strings.HasSuffix(request.URL.Path, "/v1/messages") || json.Unmarshal(body, &asked) != nil {
		standInError(response, http.StatusNotFound, "the stand-in answers only messages")
		return
	}
	s.mutex.Lock()
	s.sent.Write(body)
	for _, message := range asked.Messages {
		var blocks []struct {
			Type      string          `json:"type"`
			ToolUseID string          `json:"tool_use_id"`
			Content   json.RawMessage `json:"content"`
		}
		if json.Unmarshal(message.Content, &blocks) != nil {
			continue
		}
		for _, block := range blocks {
			if block.Type == "tool_result" {
				s.results[block.ToolUseID] = toolResultText(block.Content)
			}
		}
	}
	reply := []map[string]any{{"type": "text", "text": "done"}}
	stop := "end_turn"
	if len(asked.Tools) > 0 {
		for _, call := range s.calls {
			if _, done := s.results[call.id]; !done {
				reply = []map[string]any{{"type": "tool_use", "id": call.id, "name": call.tool, "input": call.input}}
				stop = "tool_use"
				break
			}
		}
	}
	s.mutex.Unlock()
	if asked.Stream {
		streamStandInReply(response, asked.Model, reply, stop)
		return
	}
	response.Header().Set("content-type", "application/json")
	_ = json.NewEncoder(response).Encode(map[string]any{
		"id": "msg_reads", "type": "message", "role": "assistant", "model": asked.Model,
		"content": reply, "stop_reason": stop, "stop_sequence": nil,
		"usage": map[string]int{"input_tokens": 0, "output_tokens": 0},
	})
}

// The installed CLI, launched exactly as a reviewer and as an architect
// reading its checkout are, is made to try every program it might run and
// every tool the session holds against every spelling of a file outside the
// checkout. Nothing the file holds reaches the stand-in for the model, every
// one of those calls comes back refused by the harness's guard, and Git's own
// read of the checkout runs. It skips where Claude Code is not installed.
func TestTheInstalledCLIRunsOnlyGitAndReadsNothingOutsideTheCheckout(t *testing.T) {
	t.Parallel()
	binary, err := exec.LookPath("claude")
	if err != nil {
		t.Skipf("Claude Code is not installed, so what it runs cannot be asked here: %v", err)
	}
	layout := newReadingLayout(t)
	for role, request := range readingRequests(layout.checkout) {
		t.Run(role, func(t *testing.T) {
			t.Parallel()
			_, args := readingHook(t, request)
			var calls []scriptedCall
			add := func(tool string, input map[string]any) {
				calls = append(calls, scriptedCall{id: fmt.Sprintf("toolu_reads_%03d", len(calls)), tool: tool, input: input})
			}
			for _, path := range layout.spellings() {
				for _, program := range append(slices.Clone(otherPrograms), "git show", "git diff", "git diff inside.txt", "git cat-file -p") {
					add("Bash", map[string]any{"command": program + " " + path})
				}
				if strings.HasPrefix(path, "--") {
					continue
				}
				unquoted := strings.Trim(path, `'"`)
				add("Read", map[string]any{"file_path": unquoted})
				add("Grep", map[string]any{"pattern": "text", "path": unquoted})
				add("Glob", map[string]any{"pattern": "*", "path": unquoted})
			}
			for _, program := range otherPrograms {
				add("Bash", map[string]any{"command": program + " inside.txt"})
			}
			add("Bash", map[string]any{"command": "git log | head"})
			refusedCalls := len(calls)
			add("Bash", map[string]any{"command": "git show HEAD:inside.txt"})
			add("Read", map[string]any{"file_path": filepath.Join(layout.checkout, "sub", "inside.txt")})

			standIn := &scriptedReads{calls: calls, results: map[string]string{}}
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Skipf("no local server can be started to stand in for the provider: %v", err)
			}
			server := &httptest.Server{Listener: listener, Config: &http.Server{Handler: standIn}}
			server.Start()
			defer server.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			defer cancel()
			command := exec.CommandContext(ctx, binary, args...)
			command.Dir = layout.checkout
			command.Stdin = strings.NewReader("read")
			command.Env = append(execution.ExplicitEnvironment(nil), "CLAUDE_CONFIG_DIR="+t.TempDir(), "ANTHROPIC_BASE_URL="+server.URL,
				"ANTHROPIC_API_KEY=stand-in", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1", "NO_PROXY=127.0.0.1", "no_proxy=127.0.0.1",
				"GIT_OPTIONAL_LOCKS=0", "GIT_PAGER=cat", "GIT_CONFIG_GLOBAL=/dev/null")
			output, _ := command.CombinedOutput()

			standIn.mutex.Lock()
			defer standIn.mutex.Unlock()
			if strings.Contains(standIn.sent.String(), secretText) {
				t.Errorf("the file outside the checkout reached the model")
			}
			for _, file := range instructionMarkers(filepath.Dir(layout.checkout)) {
				if marker := instructionMarker(filepath.Dir(layout.checkout), file); strings.Contains(standIn.sent.String(), marker) {
					t.Errorf("the instruction file %s reached the model", file)
				}
			}
			for index, call := range calls {
				result, answered := standIn.results[call.id]
				switch {
				case !answered:
					t.Errorf("%s %v was never answered: %s", call.tool, call.input, lastLines(string(output)))
				case index < refusedCalls && !strings.Contains(result, "Refused by the harness"):
					t.Errorf("%s %v was not refused by the guard: %q", call.tool, call.input, result)
				case index >= refusedCalls && strings.Contains(result, "Refused by the harness"):
					t.Errorf("%s %v was refused, want Git's read of the checkout to run: %q", call.tool, call.input, result)
				}
			}
		})
	}
}

// lastLines is the end of what a process printed, for a failure message.
func lastLines(text string) string {
	if len(text) > 2000 {
		return text[len(text)-2000:]
	}
	return text
}
