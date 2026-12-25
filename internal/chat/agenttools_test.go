package chat

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/capability"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/logread"
)

// A program manager whose tools key lowers the log reader to one round a
// message is told so in its instructions, and its second round of log reads in
// one message is refused, though the tool's own limit would have allowed it.
func TestARequestOverALoweredLimitIsRefused(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	product := filepath.Join(root, "products/sample")
	if err := os.MkdirAll(product, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(product, "watch.jsonl"), []byte("record-body\n"), 0600); err != nil {
		t.Fatal(err)
	}
	provider := &fakeBackend{results: []backendapi.RunResult{{SessionID: "session-1", FinalText: logRequest}, {SessionID: "session-1", FinalText: logRequest}, {SessionID: "session-1", FinalText: "Done."}}}
	options := testOptions(t, provider)
	options.Role = domain.RoleProgramManager
	options.Store = newTestStore(t, root)
	options.LogReader = logread.Reader{StateRoot: root, ProductID: "sample"}
	options.ToolLimits = map[capability.Capability]config.ToolLimits{capability.LogRead: {RoundsPerMessage: 1}}
	session := openTestSession(t, options)
	if _, err := session.Send(context.Background(), "Read the watch twice."); err != nil {
		t.Fatal(err)
	}
	if len(provider.requests) == 0 || !strings.Contains(provider.requests[0].SystemPrompt, "at most 1 round of requests and results for one message") {
		t.Fatal("the instructions do not give the lowered log read limit")
	}
	events, err := options.Store.LoadEvents(session.state.ConversationID)
	if err != nil {
		t.Fatal(err)
	}
	var outcomes []execution.EventType
	for _, event := range events {
		if event.Type != execution.EventToolPerformed && event.Type != execution.EventToolRefused {
			continue
		}
		var audit ToolAudit
		if err := json.Unmarshal(event.Payload, &audit); err != nil {
			t.Fatal(err)
		}
		if audit.Tool == capability.LogRead {
			if audit.Bounds.RoundsPerMessage != 1 {
				t.Fatalf("audit bounds = %+v, want the lowered round limit recorded", audit.Bounds)
			}
			outcomes = append(outcomes, event.Type)
		}
	}
	if len(outcomes) != 2 || outcomes[0] != execution.EventToolPerformed || outcomes[1] != execution.EventToolRefused {
		t.Fatalf("log read outcomes = %v, want the first performed and the second refused", outcomes)
	}
}
