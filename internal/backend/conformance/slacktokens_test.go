package conformance

// No agent process holds a Slack token. The two tokens belong to the Slack sink
// alone (internal/execution/environment.go says how every launch's environment
// is built so that it cannot inherit them), and each adapter's own tests show
// that its environment drops them. What no adapter's own tests can say is that
// this holds for every provider this build ships at once, for every launch it
// makes, in everything the launch carries: its environment, its arguments, its
// prompt, and every file the harness wrote for it to read. That is what this
// file says, with the tokens in the harness's own environment and in the files
// in the services folder the sink's launch reads them from, as they are on an
// operator's machine.
//
// A provider added to this build arrives here as a failing test naming it:
// launching a provider takes the stream it answers a turn with, and a provider
// with none is reported rather than skipped.

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	compiled "github.com/mason-bryant/yoyodyne/internal/backend/adapters"
	"github.com/mason-bryant/yoyodyne/internal/backend/claudecode"
	"github.com/mason-bryant/yoyodyne/internal/backend/claudecode/claudecodetest"
	"github.com/mason-bryant/yoyodyne/internal/backend/codex"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/slack"
)

// The token pair as the harness's environment and the sink's token files hold
// them. They are shaped as Slack shapes them, so the general pattern below
// finds them as well as their exact values.
const (
	slackBotToken = "xoxb-zq-bot-token-91c7e2"
	slackAppToken = "xapp-1-zq-app-token-3d5f08"
)

// slackTokenShape is any Slack token, these or another: a bot, user, or app
// token by the prefix Slack gives it.
var slackTokenShape = regexp.MustCompile(`x(?:ox[abposr]|app)-[0-9A-Za-z]`)

// slackTurnStreams is the stream each provider answers a turn with, which is
// what a launch needs to finish. It is keyed by the adapter a descriptor names,
// and a provider this build ships with no entry here is the provider
// TestEveryProviderThisBuildShipsIsCheckedForSlackTokens names.
var slackTurnStreams = map[domain.Backend][]string{
	domain.BackendClaudeCode: {
		`{"type":"system","subtype":"init","session_id":"session-1","model":"claude-test"}`,
		`{"type":"result","subtype":"success","session_id":"session-1","is_error":false,"result":"done","total_cost_usd":0.01}`,
	},
	domain.BackendCodex: {
		`{"type":"thread.started","thread_id":"session-1"}`,
		`{"type":"item.completed","item":{"id":"item_0","type":"agent_message","text":"done"}}`,
		`{"type":"turn.completed","usage":{"input_tokens":1,"output_tokens":1}}`,
	},
}

// uncheckedForSlackTokens is every provider this build ships that the Slack
// token test cannot launch.
func uncheckedForSlackTokens() []domain.Backend {
	var missing []domain.Backend
	for _, id := range backend.RunnableAdapters() {
		descriptor, _ := backend.BuiltInDescriptor(id)
		if _, covered := slackTurnStreams[descriptor.Adapter]; !covered {
			missing = append(missing, id)
		}
	}
	return missing
}

// TestEveryProviderThisBuildShipsIsCheckedForSlackTokens is the check on a new
// provider: one this build ships and the Slack token test cannot launch is one
// nobody has shown keeps the sink's tokens from the agents it starts.
func TestEveryProviderThisBuildShipsIsCheckedForSlackTokens(t *testing.T) {
	t.Parallel()

	if missing := uncheckedForSlackTokens(); len(missing) > 0 {
		t.Fatalf("these providers ship with no test that the agents they start hold no Slack token: %v\n"+
			"Add the stream each answers a turn with to slackTurnStreams, so "+
			"TestNoAgentProcessOnAnyProviderHoldsASlackToken launches it.", missing)
	}
}

// TestNoAgentProcessOnAnyProviderHoldsASlackToken launches every role, fresh
// and resumed, the developer also held read-only and given sub-agents where
// its provider offers them, and the message reader where its provider can
// start one, on every provider this build ships. The sink's tokens are in the
// harness's own environment and in the sink's token files in the services
// folder, and each command the adapter makes is read as the provider would
// receive it.
//
// It sets the harness's environment, so it does not run beside other tests.
func TestNoAgentProcessOnAnyProviderHoldsASlackToken(t *testing.T) {
	t.Setenv(slack.BotTokenVariable, slackBotToken)
	t.Setenv(slack.AppTokenVariable, slackAppToken)
	// A token under a name nothing reads is still one the harness holds.
	t.Setenv("ZQ_OPERATOR_SLACK_TOKEN", slackBotToken)
	m := newSlackMachine(t)

	for _, id := range backend.RunnableAdapters() {
		descriptor, _ := backend.BuiltInDescriptor(id)
		stream, covered := slackTurnStreams[descriptor.Adapter]
		if !covered {
			t.Errorf("%s cannot be launched here; TestEveryProviderThisBuildShipsIsCheckedForSlackTokens names what it owes", id)
			continue
		}
		type launchOf struct {
			name    string
			request backend.RunRequest
		}
		var requests []launchOf
		for _, each := range launches(descriptor) {
			request := backend.RunRequest{
				RunID:            conformanceRunID,
				Role:             each.role,
				ScratchDirectory: testScratch,
				Posture:          each.posture,
				Model:            modelFor(descriptor),
				WorkingDirectory: m.worktree,
				RepositoryRoot:   m.repository,
				Prompt:           "do the work",
				SessionID:        each.session,
				AccountConfigDir: m.accountHome[descriptor.Adapter],
			}
			if each.subagents {
				request.Subagents = &backend.SubagentRequest{Model: "sonnet"}
			}
			requests = append(requests, launchOf{name: each.String(), request: request})
		}
		if descriptor.MessageReader {
			requests = append(requests, launchOf{name: "message reader", request: backend.RunRequest{
				RunID:            "intake-0123456789-1",
				MessageReader:    true,
				Model:            modelFor(descriptor),
				WorkingDirectory: t.TempDir(),
				Prompt:           "the rules and one message",
				SystemPrompt:     "the reader's own instructions",
				AccountConfigDir: m.accountHome[descriptor.Adapter],
			}})
		}
		for _, each := range requests {
			t.Run(string(id)+"/"+each.name, func(t *testing.T) {
				runner := &slackTokenRunner{machine: m, stream: stream}
				provider := slackProvider(t, descriptor, runner, m.home)
				if _, err := provider.Run(context.Background(), each.request); err != nil {
					t.Fatalf("Run() error = %v", err)
				}
				if runner.turns == 0 {
					t.Fatal("the adapter made no turn, so nothing here was asked")
				}
				for _, problem := range runner.problems {
					t.Error(problem)
				}
			})
		}
	}
}

// slackProvider is the adapter a descriptor names, launching from the given
// state directory as the harness's own launches do.
func slackProvider(t *testing.T, descriptor backend.Descriptor, runner execution.ProcessRunner, stateRoot string) backend.Backend {
	t.Helper()
	provider, built := compiled.For(descriptor, descriptor.ID, runner, "", sampleExecutable)
	if !built {
		t.Fatalf("this build cannot construct the %s adapter", descriptor.ID)
	}
	switch adapter := provider.(type) {
	case claudecode.Backend:
		adapter.StateRoot = stateRoot
		return adapter
	case codex.Backend:
		adapter.StateRoot = stateRoot
		return adapter
	}
	return provider
}

// The check above can fail. Each command here carries a token one way an
// adapter could hand one over, and each is found.
func TestTheSlackTokenCheckFindsEachWayAnAgentCouldHoldAToken(t *testing.T) {
	m := newSlackMachine(t)
	written := filepath.Join(t.TempDir(), "harness-settings", "settings.json")
	writeFile(t, written, `{"env":{"TOKEN":"`+slackAppToken+`"}}`, 0o600)
	inFolder := filepath.Join(t.TempDir(), "provider-home")
	writeFile(t, filepath.Join(inFolder, "nested", "config.toml"), "token = \"xoxp-someone-elses\"\n", 0o600)
	// Where earlier guides kept the pair: under the home, and no longer exempt.
	inHome := filepath.Join(m.home, ".config", "yoyo", "slacktokens", "slack.env")
	writeFile(t, inHome, slackBotToken+"\n", 0o600)
	t.Cleanup(func() { _ = os.RemoveAll(filepath.Dir(inHome)) })

	clean := execution.Command{Dir: m.worktree, Args: []string{"-p"}, Env: []string{"PATH=/usr/bin:/bin", "HOME=" + m.home}}
	if problems := withoutHomeFile(m.slackProblems(clean, "do the work"), inHome); len(problems) != 0 {
		t.Fatalf("a command carrying no token was reported: %v", problems)
	}
	for name, command := range map[string]struct {
		command execution.Command
		stdin   string
		want    string
	}{
		"a token's name in the environment": {
			command: execution.Command{Dir: m.worktree, Env: []string{"SLACK_BOT_TOKEN="}},
			want:    "the environment carries SLACK_BOT_TOKEN",
		},
		"a token's value under another name": {
			command: execution.Command{Dir: m.worktree, Env: []string{"ANTHROPIC_CUSTOM_HEADERS=Authorization: Bearer " + slackBotToken}},
			want:    "the sink's token",
		},
		"a token in an argument": {
			command: execution.Command{Dir: m.worktree, Args: []string{"--settings", `{"env":{"T":"` + slackAppToken + `"}}`}},
			want:    "argument 1",
		},
		"a token in the prompt": {
			command: execution.Command{Dir: m.worktree},
			stdin:   "the token is " + slackBotToken,
			want:    "the prompt",
		},
		"a file an argument names": {
			command: execution.Command{Dir: m.worktree, Args: []string{"--settings=" + written}},
			want:    "the file " + written,
		},
		"a file in a folder the environment names": {
			command: execution.Command{Dir: m.worktree, Env: []string{"CODEX_HOME=" + inFolder}},
			want:    "shaped as a Slack token",
		},
		"a file written under the home": {
			command: execution.Command{Dir: m.worktree},
			want:    "the file " + inHome,
		},
	} {
		problems := m.slackProblems(command.command, command.stdin)
		matched := false
		for _, problem := range problems {
			matched = matched || strings.Contains(problem, command.want)
		}
		if !matched {
			t.Errorf("%s: the check reported %v, want a problem naming %q", name, problems, command.want)
		}
	}
}

// withoutHomeFile drops what the check said about one file, for the case that
// is about something else.
func withoutHomeFile(problems []string, file string) []string {
	var kept []string
	for _, problem := range problems {
		if !strings.Contains(problem, file) {
			kept = append(kept, problem)
		}
	}
	return kept
}

// slackMachine is one machine holding the sink's tokens the way an operator's
// does, and the folders an agent's launch is made from.
type slackMachine struct {
	// home is the user home TestMain made, which is also the state directory
	// the scratch folder and every launch's harness-owned folders are under.
	home string
	// tokenFiles are the two files the sink reads, in the services folder.
	tokenFiles  map[string]bool
	worktree    string
	repository  string
	accountHome map[domain.Backend]string
}

func newSlackMachine(t *testing.T) *slackMachine {
	t.Helper()
	m := &slackMachine{home: filepath.Clean(os.Getenv("HOME")), accountHome: map[domain.Backend]string{}}
	if m.home == "." || m.home == string(filepath.Separator) {
		t.Fatal("these tests run with no HOME of their own, so there is no state directory to launch from")
	}
	secrets, err := runstate.NewHarnessSecrets(m.home)
	if err != nil {
		t.Fatal(err)
	}
	m.tokenFiles = map[string]bool{}
	for name, token := range map[string]string{slack.BotSecret("slacktokens"): slackBotToken, slack.AppSecret("slacktokens"): slackAppToken} {
		if err := secrets.Write(name, token); err != nil {
			t.Fatal(err)
		}
		m.tokenFiles[secrets.Path(name)] = true
	}

	m.repository = filepath.Join(t.TempDir(), "repository")
	administrative := filepath.Join(m.repository, ".git", "worktrees", "one")
	m.worktree = filepath.Join(t.TempDir(), "worktree")
	writeFile(t, filepath.Join(m.worktree, ".git"), "gitdir: "+administrative+"\n", 0o644)
	writeFile(t, filepath.Join(administrative, "commondir"), "../..\n", 0o644)
	for _, id := range backend.RunnableAdapters() {
		descriptor, _ := backend.BuiltInDescriptor(id)
		home := filepath.Join(t.TempDir(), string(descriptor.Adapter)+"-account")
		if err := os.MkdirAll(home, 0o700); err != nil {
			t.Fatal(err)
		}
		m.accountHome[descriptor.Adapter] = home
	}
	return m
}

// slackTokenRunner stands in for the provider's executable. Every command an
// adapter makes, the configuration listing and the guard check included, is
// read at the moment it is made, while the files the harness wrote for it are
// still there.
type slackTokenRunner struct {
	machine *slackMachine
	stream  []string
	turns   int
	// problems is everything a command carried that it must not.
	problems []string
}

func (r *slackTokenRunner) Run(_ context.Context, command execution.Command, observer execution.OutputObserver) (execution.ProcessResult, error) {
	stdin := ""
	if command.Stdin != nil {
		read, _ := io.ReadAll(command.Stdin)
		stdin = string(read)
	}
	r.problems = append(r.problems, r.machine.slackProblems(command, stdin)...)
	if len(command.Args) >= 2 && command.Args[0] == "mcp" && command.Args[1] == "list" {
		observer(execution.Output{Stream: execution.StreamStdout, Text: "[]"})
		return execution.ProcessResult{Status: execution.ProcessSucceeded}, nil
	}
	if claudecodetest.IsReadingGuardCheck(command) {
		return claudecodetest.AnswerReadingGuardCheck(command, false), nil
	}
	r.turns++
	for _, line := range r.stream {
		observer(execution.Output{Stream: execution.StreamStdout, Text: line})
	}
	return execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: strings.Join(r.stream, "\n") + "\n"}, nil
}

// slackProblems is every place one command carries a Slack token: a Slack
// variable in its environment, and a token in its environment, its arguments,
// its prompt, or any file in a folder it is started in, is pointed at, or
// that the harness keeps for it.
func (m *slackMachine) slackProblems(command execution.Command, stdin string) []string {
	var found []string
	look := func(where, text string) {
		for _, token := range []string{slackBotToken, slackAppToken} {
			if strings.Contains(text, token) {
				found = append(found, fmt.Sprintf("%s carries the sink's token %q", where, token))
				return
			}
		}
		if match := slackTokenShape.FindString(text); match != "" {
			found = append(found, fmt.Sprintf("%s carries something shaped as a Slack token (%q)", where, match))
		}
	}
	for _, entry := range command.Env {
		name, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(name, "SLACK_") {
			found = append(found, fmt.Sprintf("the environment carries %s", name))
		}
		look("the environment's "+name, entry)
	}
	for index, arg := range command.Args {
		look(fmt.Sprintf("argument %d", index), arg)
	}
	look("the prompt", stdin)

	// The files the session can be handed: everything under the folders the
	// harness keeps for it, and every path its arguments and environment name.
	places := []string{command.Dir, m.home, m.worktree, m.repository}
	for _, home := range m.accountHome {
		places = append(places, home)
	}
	for _, value := range append(append([]string{}, command.Args...), command.Env...) {
		if _, after, cut := strings.Cut(value, "="); cut {
			value = after
		}
		for _, part := range strings.Split(value, string(os.PathListSeparator)) {
			if filepath.IsAbs(part) {
				places = append(places, filepath.Clean(part))
			}
		}
	}
	read := map[string]bool{}
	for _, place := range places {
		m.readFiles(place, read, look)
	}
	return found
}

// readFiles reads one file, or every file under one folder, for a token. The
// sink's two token files are the only ones allowed to hold them: they are in the
// services folder, which every session is refused.
func (m *slackMachine) readFiles(place string, read map[string]bool, look func(string, string)) {
	info, err := os.Stat(place)
	if err != nil {
		return
	}
	check := func(path string) {
		if read[path] || m.tokenFiles[path] {
			return
		}
		read[path] = true
		if content, err := os.ReadFile(path); err == nil {
			look("the file "+path, string(content))
		}
	}
	if !info.IsDir() {
		check(place)
		return
	}
	if !m.walkable(place) {
		return
	}
	_ = filepath.WalkDir(place, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && entry.Type().IsRegular() {
			check(path)
		}
		return nil
	})
}

// walkable is a folder made for these tests or by a launch they asked for: the
// home and anything under it, or a folder inside the temporary folder that
// holds no home. A folder outside those, such as /usr/bin on a command's
// PATH, or the temporary folder every program on the machine shares, is not
// walked.
func (m *slackMachine) walkable(folder string) bool {
	separator := string(filepath.Separator)
	if folder == m.home || strings.HasPrefix(folder, m.home+separator) {
		return true
	}
	if strings.HasPrefix(m.home, folder+separator) {
		return false
	}
	for _, root := range []string{os.TempDir(), os.Getenv("TMPDIR")} {
		root = filepath.Clean(root)
		if root != "." && root != separator && strings.HasPrefix(folder, root+separator) {
			return true
		}
	}
	return false
}
