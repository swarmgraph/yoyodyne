package codex

import (
	"context"
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// On Codex the architect's turn reading its clean checkout runs under the
// reviewer's read-only profile, which writes nothing and has its network
// switched off, and is pointed at the checkout rather than the operator's
// repository. Each command it runs is recorded as what it read.
func TestAnArchitectReadingItsCheckoutOnCodexInspectsTheCheckout(t *testing.T) {
	t.Parallel()

	checkout := t.TempDir()
	canonical, err := filepath.EvalSymlinks(checkout)
	if err != nil {
		t.Fatal(err)
	}
	repository := t.TempDir()
	runner := &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, Stdout: lines(
		`{"id":"1","msg":{"type":"exec_command_begin","call_id":"c1","command":["bash","-lc","git log --oneline -3"]}}`,
		`{"id":"2","msg":{"type":"exec_command_end","call_id":"c1","exit_code":0,"stdout":"abc first"}}`,
		`{"type":"item.started","item":{"id":"i1","type":"command_execution","command":"rg takeTurn internal/chat","status":"in_progress"}}`,
		`{"id":"3","msg":{"type":"task_complete","last_agent_message":"read"}}`,
	)}}}
	var reads []string
	result, err := (Backend{Runner: runner, Clock: fixedClock{}}).Run(context.Background(), backendapi.RunRequest{
		Model: "gpt-6.1-sol", RunID: testRunID, Role: domain.RoleArchitect, ScratchDirectory: testScratch,
		WorkingDirectory: repository, ReadCheckout: checkout, Prompt: "check the design against the code",
		EventSink: func(event execution.Event) error {
			var payload map[string]any
			if err := json.Unmarshal(event.Payload, &payload); err != nil {
				return err
			}
			if read, ok := payload[backendapi.ReadTargetKey].(string); ok && event.Type == execution.EventCommandStarted {
				reads = append(reads, read)
			}
			return nil
		},
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	args := runner.commands[0].Args
	if got := profileArgument(t, args); got != profileReadOnly {
		t.Fatalf("profile = %q, want the read-only one", got)
	}
	joined := strings.Join(args, "\n")
	for _, want := range []string{".network.enabled=false", `web_search="disabled"`, `approval_policy="never"`} {
		if !strings.Contains(joined, want) {
			t.Fatalf("args %q lack %q", args, want)
		}
	}
	for path, access := range profileFilesystem(t, args) {
		if access == "write" {
			t.Fatalf("the profile writes %q", path)
		}
	}
	prompt := runner.prompts[0]
	if !strings.Contains(prompt, canonical) || strings.Contains(prompt, repository) {
		t.Fatalf("prompt = %q, want it to name the checkout %q and not the repository", prompt, canonical)
	}
	if want := []string{"command bash -lc git log --oneline -3", "command rg takeTurn internal/chat"}; !reflect.DeepEqual(reads, want) {
		t.Fatalf("reads recorded = %q, want %q", reads, want)
	}
	if result.ToolVisibility.Policy != backendapi.ToolPolicyInspection {
		t.Fatalf("policy = %q, want read-only inspection", result.ToolVisibility.Policy)
	}

	blocked := &fakeRunner{}
	if _, err := (Backend{Runner: blocked}).Run(context.Background(), backendapi.RunRequest{
		Model: "gpt-6.1-sol", RunID: testRunID, Role: domain.RoleProductManager, ScratchDirectory: testScratch,
		WorkingDirectory: repository, ReadCheckout: checkout, Prompt: "read",
	}); err == nil || !strings.Contains(err.Error(), "only the architect") || len(blocked.commands) != 0 {
		t.Fatalf("product manager given a checkout: error = %v after %d process(es), want a refusal before any", err, len(blocked.commands))
	}
}
