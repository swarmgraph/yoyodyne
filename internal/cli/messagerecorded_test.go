package cli

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// slowTracker puts a bd ahead of any other on the path that says it was asked
// and answers, with no items, only once it is let, or after thirty seconds.
func slowTracker(t *testing.T) (asked func() bool, answer func()) {
	t.Helper()
	directory := t.TempDir()
	script := `#!/bin/sh
: >"` + directory + `/asked"
tries=0
while [ ! -e "` + directory + `/answer" ] && [ "$tries" -lt 600 ]; do
	sleep 0.05
	tries=$((tries + 1))
done
echo "[]"
`
	if err := os.WriteFile(filepath.Join(directory, "bd"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", directory+string(os.PathListSeparator)+os.Getenv("PATH"))
	asked = func() bool { _, err := os.Stat(filepath.Join(directory, "asked")); return err == nil }
	answer = func() {
		if err := os.WriteFile(filepath.Join(directory, "answer"), nil, 0o600); err != nil {
			t.Error(err)
		}
	}
	return asked, answer
}

// A message a person sends is in the conversation's record before the first
// tracker reading of its turn has answered, wherever it is sent from: the
// command line, the dashboard, or Slack. Each goes through the path that
// surface sends it by, over a tracker that does not answer until the message
// has been looked for.
func TestAPersonsMessageIsRecordedBeforeTheTrackerAnswersFromEverySurface(t *testing.T) {
	const said = "what should we do about the resolver?"
	surfaces := map[string]func(*testing.T, preparedChat) func() bool{
		"yoyo chat": func(t *testing.T, prepared preparedChat) func() bool {
			return func() bool {
				return converseWith(context.Background(), prepared, conversationRequest{message: said}, strings.NewReader(""), t.Output(), t.Output()) == 0
			}
		},
		"the dashboard": func(t *testing.T, prepared preparedChat) func() bool {
			ended := make(chan int, 1)
			actor := newDashboardActor(context.Background(), filepath.Join(t.TempDir(), "none.yaml"), io.Discard)
			actor.converse = func(ctx context.Context, _ domain.AgentRole, request conversationRequest, stdin io.Reader, stdout, stderr io.Writer) int {
				code := converseWith(ctx, prepared, request, stdin, stdout, stderr)
				ended <- code
				return code
			}
			return func() bool {
				_, err := actor.AskAboutPassage(context.Background(), readmodel.PassageAsk{Document: "docs/product/brief.md", Address: "p1", Text: "The product.", Question: said})
				return err == nil && <-ended == 0
			}
		},
		"Slack": func(t *testing.T, prepared preparedChat) func() bool {
			return func() bool {
				hold, err := prepared.claim(context.Background(), false, io.Discard)
				if err != nil {
					return false
				}
				defer hold.Release()
				session, err := prepared.open(context.Background(), hold, false, false, io.Discard)
				if err != nil {
					return false
				}
				_, err = sayToConversation(context.Background(), session, said, discardLog)
				return err == nil
			}
		},
	}
	for surface, sending := range surfaces {
		t.Run(surface, func(t *testing.T) {
			asked, answer := slowTracker(t)
			t.Setenv("YOYODYNE_STATE_HOME", t.TempDir())
			parts, err := buildComponents(writeProjectConfig(t, strings.Replace(portableConfig, "id: example", "id: yoyodyne", 1)))
			if err != nil {
				t.Fatalf("buildComponents() error = %v", err)
			}
			if err := os.MkdirAll(filepath.Join(parts.repository, ".beads"), 0o700); err != nil {
				t.Fatal(err)
			}
			prepared := testPreparedChat(t, parts.stateRoot, &capturingBackend{result: backend.RunResult{
				Backend: domain.BackendClaudeCode, SessionID: "session-1", FinalText: "Fix it.",
			}})
			prepared.parts = parts
			prepared.name, prepared.agent, err = conversationAgent(parts.config, domain.RoleProductManager, "")
			if err != nil {
				t.Fatal(err)
			}
			if prepared.account, err = conversationAccount(parts.config, parts.stateRoot, prepared.name); err != nil {
				t.Fatal(err)
			}
			prepared.identity = runstate.ConversationIdentity{Agent: prepared.name, Role: domain.RoleProductManager}
			send := sending(t, prepared)
			sent := make(chan bool, 1)
			go func() { sent <- send() }()
			for deadline := time.Now().Add(30 * time.Second); !asked(); time.Sleep(5 * time.Millisecond) {
				if len(sent) > 0 || time.Now().After(deadline) {
					answer()
					t.Fatal("the message's turn never read the tracker")
				}
			}
			recorded := messagesRecorded(t, prepared)
			answer()
			if len(recorded) != 1 || !strings.Contains(recorded[0], said) {
				t.Errorf("messages in the record while the tracker has not answered = %q, want the one sent", recorded)
			}
			if !<-sent {
				t.Error("the message was not answered once the tracker was")
			}
			if after := messagesRecorded(t, prepared); len(after) != 1 {
				t.Errorf("messages in the record after the answer = %q, want the one sent, once", after)
			}
		})
	}
}

func messagesRecorded(t *testing.T, prepared preparedChat) []string {
	t.Helper()
	conversation, err := prepared.store.Read(prepared.identity)
	if err != nil {
		return nil
	}
	events, err := prepared.store.LoadEvents(conversation.ConversationID)
	if err != nil {
		t.Fatal(err)
	}
	var said []string
	for _, event := range events {
		if event.Type == execution.EventOperatorMessage {
			said = append(said, string(event.Payload))
		}
	}
	return said
}
