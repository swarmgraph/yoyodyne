package codex

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// No Codex profile keeps reads inside one directory, so the architect is given
// no reads of its clean checkout here (docs/decisions/architect-reads-a-clean-checkout.md,
// point 6): a turn naming the checkout runs exactly as an architect turn on
// Codex did before, against the repository, and records no reads. Any other
// role naming a checkout is still refused before anything starts.
func TestCodexGivesTheArchitectNoReadsOfItsCheckout(t *testing.T) {
	t.Parallel()

	checkout := t.TempDir()
	canonicalCheckout, err := filepath.EvalSymlinks(checkout)
	if err != nil {
		t.Fatal(err)
	}
	repository := t.TempDir()
	canonicalRepository, err := filepath.EvalSymlinks(repository)
	if err != nil {
		t.Fatal(err)
	}
	runner := &fakeRunner{results: []execution.ProcessResult{{Status: execution.ProcessSucceeded, Stdout: lines(
		`{"id":"1","msg":{"type":"exec_command_begin","call_id":"c1","command":["bash","-lc","git log --oneline -3"]}}`,
		`{"id":"2","msg":{"type":"exec_command_end","call_id":"c1","exit_code":0,"stdout":"abc first"}}`,
		`{"id":"3","msg":{"type":"task_complete","last_agent_message":"read"}}`,
	)}}}
	reads := 0
	if _, err := (Backend{Runner: runner, Clock: fixedClock{}}).Run(context.Background(), backendapi.RunRequest{
		Model: "gpt-6.1-sol", RunID: testRunID, Role: domain.RoleArchitect, ScratchDirectory: testScratch,
		WorkingDirectory: repository, ReadCheckout: checkout, Prompt: "check the design against the code",
		EventSink: func(event execution.Event) error {
			var payload map[string]any
			if err := json.Unmarshal(event.Payload, &payload); err != nil {
				return err
			}
			if _, ok := payload[backendapi.ReadTargetKey]; ok {
				reads++
			}
			return nil
		},
	}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	prompt := runner.prompts[0]
	if !strings.Contains(prompt, canonicalRepository) || strings.Contains(prompt, canonicalCheckout) {
		t.Fatalf("prompt = %q, want the repository %q named and the checkout not", prompt, canonicalRepository)
	}
	if reads != 0 {
		t.Fatalf("%d reads recorded, want none on an adapter that gives no reads of the checkout", reads)
	}

	blocked := &fakeRunner{}
	if _, err := (Backend{Runner: blocked}).Run(context.Background(), backendapi.RunRequest{
		Model: "gpt-6.1-sol", RunID: testRunID, Role: domain.RoleProductManager, ScratchDirectory: testScratch,
		WorkingDirectory: repository, ReadCheckout: checkout, Prompt: "read",
	}); err == nil || !strings.Contains(err.Error(), "only the architect") || len(blocked.commands) != 0 {
		t.Fatalf("product manager given a checkout: error = %v after %d process(es), want a refusal before any", err, len(blocked.commands))
	}
}

// Codex gives no reads of the checkout, so it must not say it does: the
// architect's briefing would offer her tools her turn does not hold.
func TestCodexDoesNotSayItGivesCheckoutReads(t *testing.T) {
	t.Parallel()

	if backendapi.GivesCheckoutReads(Backend{}) {
		t.Fatal("Codex says it gives the architect reads of her checkout, which no Codex profile confines")
	}
}
