package claudecode

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// The architect's turn that reads its clean checkout is launched exactly as a
// reviewer is, with the checkout in place of the worktree
// (docs/decisions/architect-reads-a-clean-checkout.md): the same four tools,
// the same settings, the mode that refuses anything they do not allow, and the
// checkout as the one directory its reads reach.
func TestAnArchitectReadingItsCheckoutIsLaunchedAsTheReviewerIs(t *testing.T) {
	t.Parallel()

	const checkout = "/state/worktrees/yoyodyne/architect-main"
	stream := `{"type":"result","subtype":"success","session_id":"session-1","is_error":false,"result":"read"}` + "\n"
	runner := &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, ExitCode: 0, Stdout: stream}}}
	result, err := (Backend{StateRoot: testState, Runner: runner, Clock: fixedClock{}}).Run(context.Background(), backendapi.RunRequest{
		RunID: testRunID, Role: domain.RoleArchitect, ScratchDirectory: testScratch,
		WorkingDirectory: "/repository", ReadCheckout: checkout, Prompt: "check the design against the code",
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	command := runner.commands[0]
	if command.Dir != checkout {
		t.Fatalf("the architect ran in %q, want its checkout %q and never the operator's repository", command.Dir, checkout)
	}
	settings, err := reviewerSettings(checkout, servicesBeside(testScratch))
	if err != nil {
		t.Fatal(err)
	}
	settings, err = settingsFor(settings, false, checkout)
	if err != nil {
		t.Fatal(err)
	}
	args := command.Args
	for _, pair := range [][2]string{{"--permission-mode", "manual"}, {"--settings", settings}, {"--tools", strings.Join(reviewerTools, ",")}} {
		at := slices.Index(args, pair[0])
		if at < 0 || at+1 >= len(args) || args[at+1] != pair[1] {
			t.Fatalf("args = %#v, want %s %s", args, pair[0], pair[1])
		}
	}
	if slices.Contains(args, "--add-dir") {
		t.Fatalf("args = %#v, want no directory beyond the checkout", args)
	}
	if given := runner.instructions; len(given) == 0 || !strings.Contains(given[len(given)-1].Text, checkoutToolsNote) {
		t.Fatalf("instructions = %#v, want the architect told what its tools are", given)
	}
	for _, want := range []string{"GIT_OPTIONAL_LOCKS=0", "GIT_PAGER=cat"} {
		if !slices.Contains(command.Env, want) {
			t.Fatalf("environment carries no %s: %#v", want, command.Env)
		}
	}
	if result.ToolVisibility.Policy != backendapi.ToolPolicyInspection {
		t.Fatalf("policy = %q, want the reviewer's read-only inspection", result.ToolVisibility.Policy)
	}
}

// A write, a network call, and a read outside the checkout are each refused:
// no tool that writes or reaches the network exists in the session, the
// sandbox refuses the checkout for writing and allows no network, the shell
// runs only Git's reads and none of them with a path outside the checkout, and
// a file tool's read outside the directory the session runs in asks for
// permission, which the mode the session runs in never gives.
func TestAnArchitectReadingItsCheckoutIsRefusedWritesNetworkAndReadsOutsideIt(t *testing.T) {
	t.Parallel()

	const checkout = "/state/worktrees/yoyodyne/architect-main"
	encoded, err := reviewerSettings(checkout, "/state/services")
	if err != nil {
		t.Fatal(err)
	}
	var settings struct {
		Sandbox struct {
			Enabled                  bool           `json:"enabled"`
			FailIfUnavailable        bool           `json:"failIfUnavailable"`
			AllowUnsandboxedCommands bool           `json:"allowUnsandboxedCommands"`
			Network                  map[string]any `json:"network"`
			Filesystem               struct {
				DenyWrite []string `json:"denyWrite"`
				DenyRead  []string `json:"denyRead"`
			} `json:"filesystem"`
		} `json:"sandbox"`
		Permissions struct {
			Allow []string `json:"allow"`
			Deny  []string `json:"deny"`
		} `json:"permissions"`
	}
	if err := json.Unmarshal([]byte(encoded), &settings); err != nil {
		t.Fatal(err)
	}
	sandbox := settings.Sandbox
	if !sandbox.Enabled || !sandbox.FailIfUnavailable || sandbox.AllowUnsandboxedCommands {
		t.Fatalf("sandbox = %+v, want it required and never bypassed", sandbox)
	}

	// Writes.
	if !slices.Contains(sandbox.Filesystem.DenyWrite, checkout) {
		t.Fatalf("denyWrite = %q, want the checkout refused for writing", sandbox.Filesystem.DenyWrite)
	}
	for _, tool := range []string{"Edit", "Write", "MultiEdit", "NotebookEdit"} {
		if slices.Contains(reviewerTools, tool) {
			t.Fatalf("the session is given %s", tool)
		}
	}
	for _, command := range []string{"git checkout main", "git commit -m x", "git log --output=notes", "git log > notes", "touch notes", "rm -rf ."} {
		if bashRuns(settings.Permissions.Allow, settings.Permissions.Deny, command) {
			t.Errorf("the shell would run %q, which writes", command)
		}
	}

	// The network.
	if _, allowed := sandbox.Network["allowedDomains"]; allowed || sandbox.Network["allowAllUnixSockets"] != false {
		t.Fatalf("network = %v, want no domain and no socket allowed", sandbox.Network)
	}
	for _, tool := range []string{"WebFetch", "WebSearch", "Task", "Agent"} {
		if slices.Contains(reviewerTools, tool) {
			t.Fatalf("the session is given %s", tool)
		}
	}
	for _, command := range []string{"curl https://example.com", "git fetch origin", "git push origin main", "git ls-remote https://example.com/x.git", "nc example.com 80"} {
		if bashRuns(settings.Permissions.Allow, settings.Permissions.Deny, command) {
			t.Errorf("the shell would run %q, which reaches the network", command)
		}
	}

	// Reads outside the checkout.
	if !slices.Contains(sandbox.Filesystem.DenyRead, "/state/services") {
		t.Fatalf("denyRead = %q, want the harness's services folder refused", sandbox.Filesystem.DenyRead)
	}
	for _, command := range []string{"git diff /Users/operator/project/secret.txt x", "git show ../../operator/.env", "git diff ~/.ssh/id_rsa x", "git -C /Users/operator/project log", "cat /etc/passwd", "git cat-file --batch-check </etc/passwd"} {
		if bashRuns(settings.Permissions.Allow, settings.Permissions.Deny, command) {
			t.Errorf("the shell would run %q, which reads outside the checkout", command)
		}
	}
	if readOnlySessionMode != "manual" {
		t.Fatalf("read-only session mode = %q, want the one that asks for every read outside the working directory, and so refuses it", readOnlySessionMode)
	}
}

// Only the architect is given a checkout's reads; any other role asking for
// one is refused before anything starts, and an architect turn that names no
// checkout is given no tools at all, as before.
func TestOnlyTheArchitectIsGivenACheckoutsReads(t *testing.T) {
	t.Parallel()

	for _, role := range []domain.AgentRole{domain.RoleProductManager, domain.RoleDevelopmentManager, domain.RoleProgramManager, domain.RoleReviewer, domain.RoleDeveloper} {
		blocked := &fakeRunner{}
		_, err := (Backend{StateRoot: testState, Runner: blocked}).Run(context.Background(), backendapi.RunRequest{
			RunID: testRunID, Role: role, ScratchDirectory: testScratch, WorkingDirectory: "/repository", ReadCheckout: "/state/worktrees/architect-main", Prompt: "read",
		})
		if err == nil || !strings.Contains(err.Error(), "only the architect") {
			t.Fatalf("%s given a checkout: error = %v, want a refusal", role, err)
		}
		if len(blocked.commands) != 0 {
			t.Fatalf("a refused %s run still started %d process(es)", role, len(blocked.commands))
		}
	}
	blocked := &fakeRunner{}
	if _, err := (Backend{StateRoot: testState, Runner: blocked}).Run(context.Background(), backendapi.RunRequest{
		RunID: testRunID, Role: domain.RoleArchitect, ScratchDirectory: testScratch, WorkingDirectory: "/repository", ReadCheckout: "relative/checkout", Prompt: "read",
	}); err == nil || len(blocked.commands) != 0 {
		t.Fatalf("a relative checkout: error = %v after %d process(es), want a refusal before any", err, len(blocked.commands))
	}
	if got := systemPromptFor(backendapi.RunRequest{Role: domain.RoleArchitect, SystemPrompt: "the contract"}, ""); got != "the contract" {
		t.Fatalf("an architect turn reading no checkout is told %q, want the contract alone", got)
	}
}

// Every path the architect reads and every search it makes in its checkout is
// recorded on the call's start, as the provider wrote it; a session reading no
// checkout records no arguments, as before.
func TestAnArchitectsReadsInItsCheckoutAreRecorded(t *testing.T) {
	t.Parallel()

	const checkout = "/state/worktrees/yoyodyne/architect-main"
	stream := strings.Join([]string{
		`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"read-1","name":"Read","input":{"file_path":"` + checkout + `/internal/chat/chat.go"}}]}}`,
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"read-1","is_error":false,"content":"package chat"}]}}`,
		`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"grep-1","name":"Grep","input":{"pattern":"takeTurn","path":"internal/chat","glob":"*.go"}}]}}`,
		`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"bash-1","name":"Bash","input":{"command":"git log --oneline -3"}}]}}`,
		`{"type":"result","subtype":"success","session_id":"session-1","is_error":false,"result":"read"}`,
	}, "\n") + "\n"
	for _, test := range []struct {
		name     string
		checkout string
		want     []string
	}{
		{name: "reading its checkout", checkout: checkout, want: []string{
			"file " + checkout + "/internal/chat/chat.go",
			"search for takeTurn in files *.go in internal/chat",
			"command git log --oneline -3",
		}},
		{name: "reading none"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			runner := &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, ExitCode: 0, Stdout: stream}}}
			var reads []string
			if _, err := (Backend{StateRoot: testState, Runner: runner, Clock: fixedClock{}}).Run(context.Background(), backendapi.RunRequest{
				RunID: testRunID, Role: domain.RoleArchitect, ScratchDirectory: testScratch, WorkingDirectory: "/repository", ReadCheckout: test.checkout, Prompt: "read",
				EventSink: func(event execution.Event) error {
					if event.Type != execution.EventCommandStarted {
						return nil
					}
					var payload map[string]any
					if err := json.Unmarshal(event.Payload, &payload); err != nil {
						return err
					}
					if read, ok := payload[backendapi.ReadTargetKey].(string); ok {
						reads = append(reads, read)
					}
					return nil
				},
			}); err != nil {
				t.Fatalf("Run() error = %v", err)
			}
			if !reflect.DeepEqual(reads, test.want) {
				t.Fatalf("reads recorded = %q, want %q", reads, test.want)
			}
		})
	}
}

// The architect's briefing offers her tools in her checkout only where the
// adapter gives them, and Claude Code says it does.
func TestClaudeCodeSaysItGivesCheckoutReads(t *testing.T) {
	t.Parallel()

	if !backendapi.GivesCheckoutReads(Backend{}) {
		t.Fatal("Claude Code does not say it gives the architect reads of her checkout, so her briefing would tell her she has none")
	}
}
