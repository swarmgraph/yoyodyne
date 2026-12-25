package notify

import (
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/capability"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// configWriteRecorded is the outcome a conversation records for a
// configuration write, in the shape internal/chat writes it.
func configWriteRecorded(t *testing.T, eventType execution.EventType, tool capability.Capability, result string) []execution.Event {
	t.Helper()
	return []execution.Event{recorded(t, 1, eventType, execution.ToolAudit{
		ID:   "t1.2",
		Tool: tool,
		Role: domain.RoleDevelopmentManager,
		Parameters: map[string]any{
			"key":    "execution.check_timeout",
			"value":  `"45m"`,
			"reason": "checks time out at forty minutes on this machine",
			"item":   "yoyodyne-ifd.143",
			"seen":   "sha256:0",
		},
		Result: result,
	})}
}

// The operator is told what the development manager asked to set, the value,
// the item, the reason, and that the check accepted it, from the
// conversation's own record, whichever way she was spoken to.
func TestACheckedConfigurationWriteIsToldToTheOperator(t *testing.T) {
	conversation := conversationWith(domain.RoleDevelopmentManager)
	events := configWriteRecorded(t, execution.EventToolPerformed, capability.ConfigurationWriteRoleKey, `checked: execution.check_timeout may be set to "45m"`)

	notification, message := said(t, conversation, events, 0)
	if notification.Event.Kind != KindConfigWrite {
		t.Fatalf("a configuration write is reported as %s", notification.Event.Kind)
	}
	if notification.Topic.Key() != "work-item:yoyodyne-ifd.143" {
		t.Fatalf("addressed to %q", notification.Topic.Key())
	}
	if message.Reach != ReachChannel {
		t.Fatalf("a configuration write reaches %q, want the channel", message.Reach)
	}
	for _, want := range []string{"execution.check_timeout", `"45m"`, "the check accepted it", "checks time out at forty minutes"} {
		if !strings.Contains(message.Body, want) {
			t.Fatalf("the message is missing %q:\n%s", want, message.Body)
		}
	}
}

// A refusal is told with the reason the checked write gave.
func TestARefusedConfigurationWriteIsToldWithItsReason(t *testing.T) {
	conversation := conversationWith(domain.RoleDevelopmentManager)
	events := configWriteRecorded(t, execution.EventToolRefused, capability.ConfigurationWriteRoleKey, "refused: execution.check_timeout has moved since the role saw it")

	_, message := said(t, conversation, events, 0)
	if !strings.Contains(message.Body, "it was refused, so nothing was written: execution.check_timeout has moved since the role saw it") {
		t.Fatalf("the refusal is not told with its reason:\n%s", message.Body)
	}
}

// Every other tool call a conversation records says nothing.
func TestOtherToolCallsSayNothing(t *testing.T) {
	conversation := conversationWith(domain.RoleDevelopmentManager)
	events := configWriteRecorded(t, execution.EventToolPerformed, capability.RepositoryRead, "")

	notification, err := FromConversation(conversation, events, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !notification.Silent() {
		t.Fatalf("a repository read was said: %+v", notification)
	}
}
