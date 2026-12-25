package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// A message to a conversation that resumes a session opens it through the one
// opening every message, delivery and recurring turn goes through, and nothing
// on that path lists the tracker or assembles the product context: the session
// it resumes already holds its picture. The record says the measurement was
// all the turn read.
func TestAMessageToAResumedConversationListsNothingAndAssemblesNoBriefing(t *testing.T) {
	// Not parallel: the PATH the tracker's command is found on is set here, to
	// a bd that records every call made to it. A stand-in claude goes beside
	// it, because preparing the conversation looks the provider's program up
	// and a machine running the checks need not have one; the turn itself is
	// answered by the backend set below, so it is never run.
	bin := t.TempDir()
	calls := filepath.Join(t.TempDir(), "bd-calls")
	script := "#!/bin/sh\necho \"$@\" >> '" + calls + "'\necho '[]'\n"
	if err := os.WriteFile(filepath.Join(bin, "bd"), []byte(script), 0o700); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	claude := "#!/bin/sh\nif [ \"$1\" = auth ]; then echo '{\"loggedIn\":true,\"authMethod\":\"claude.ai\"}'; else echo '2.1.0 (Claude Code)'; fi\n"
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte(claude), 0o700); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	t.Setenv("YOYODYNE_STATE_HOME", t.TempDir())
	configPath := writeConfig(t, `version: 1
product:
  id: yoyodyne
  repository: .
approvals:
  brief: human
  goals: human
  designs: automatic
  integration: human
checks:
  - go test ./...
agents:
  product-manager:
    role: product-manager
    backend: claude-code
    model: opus
  developer:
    role: developer
    backend: claude-code
    model: opus
`)
	var stderr strings.Builder
	prepared, err := prepareChat(context.Background(), domain.RoleProductManager, "", configPath, &stderr)
	if err != nil {
		t.Fatalf("prepareChat() error = %v\nstderr:\n%s", err, stderr.String())
	}
	provider := &capturingBackend{result: backend.RunResult{
		Backend: domain.BackendClaudeCode, SessionID: "session-1", ResolvedModel: "opus", FinalText: "Still noted.",
	}}
	prepared.provider = provider

	// A conversation that has taken a turn and holds a provider session.
	gathered := time.Now().UTC().Add(-time.Hour)
	if err := prepared.store.Save(runstate.Conversation{
		SchemaVersion:     runstate.ConversationSchemaVersion,
		ConversationID:    "chat-" + strings.Repeat("e", 32),
		ProductID:         "yoyodyne",
		RepositoryID:      "yoyodyne",
		Agent:             "product-manager",
		Role:              domain.RoleProductManager,
		Backend:           domain.BackendClaudeCode,
		ProviderSessionID: "session-1",
		ProviderModel:     "opus",
		// Measured and small, so the turn resumes rather than compacts.
		ProviderSessionBytes: 1024,
		Turns:                1,
		StartedAt:            gathered,
		UpdatedAt:            gathered,
		ContextGatheredAt:    gathered,
	}); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	session, err := prepared.open(context.Background(), nil, false, false, &stderr)
	if err != nil {
		t.Fatalf("open() error = %v\nstderr:\n%s", err, stderr.String())
	}
	if !session.Resumed() {
		t.Fatal("the recorded conversation was not resumed")
	}
	reply, err := session.Send(context.Background(), "Anything new?")
	if err != nil {
		t.Fatalf("Send() error = %v\nstderr:\n%s", err, stderr.String())
	}
	recorded, err := os.ReadFile(calls)
	if err != nil && !os.IsNotExist(err) {
		t.Fatalf("ReadFile() error = %v", err)
	}
	for _, line := range strings.Split(string(recorded), "\n") {
		if strings.HasPrefix(line, "list") || strings.Contains(line, " list") {
			t.Fatalf("a message to a resumed conversation listed the tracker: bd %s", line)
		}
	}
	if provider.calls != 1 {
		t.Fatalf("the provider was asked %d time(s), want once", provider.calls)
	}
	// An assembled product context opens with this heading; a resumed turn
	// carries none.
	if strings.Contains(provider.request.Prompt, "# Product context") {
		t.Fatalf("the resumed turn carried an assembled product context:\n%s", provider.request.Prompt)
	}
	if reply.Picture == nil || reply.Picture.Read != "measurement" {
		t.Fatalf("reply.Picture = %#v, want the measurement alone", reply.Picture)
	}
}
