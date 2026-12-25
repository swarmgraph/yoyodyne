package chat

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/capability"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

const configWriteProject = `version: 1
extends: builtin:v1
product:
  id: example
  repository: .

execution:
  check_timeout: "40m"
`

func configWriteBlock(payload string) string {
	return configWriteFence + "\n" + payload + "\n```\n"
}

// fileConfigurationWrites checks a write against a real project file through
// the checked write in internal/config, as the command line's checker does,
// and keeps every write it was asked to check.
type fileConfigurationWrites struct {
	path   string
	asked  []config.RoleWrite
	before []byte
}

func (f *fileConfigurationWrites) CheckRoleWrite(_ context.Context, write config.RoleWrite) ([]byte, error) {
	f.asked = append(f.asked, write)
	content, err := os.ReadFile(f.path)
	if err != nil {
		return nil, err
	}
	return config.WriteRoleKey(f.path, content, write, nil)
}

func configWriteFixture(t *testing.T) *fileConfigurationWrites {
	t.Helper()
	directory := filepath.Join(t.TempDir(), config.DirectoryName)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(directory, config.FileName)
	if err := os.WriteFile(path, []byte(configWriteProject), 0o600); err != nil {
		t.Fatal(err)
	}
	return &fileConfigurationWrites{path: path, before: []byte(configWriteProject)}
}

func configWriteSession(t *testing.T, role domain.AgentRole, writes ConfigurationWrites, replies ...string) (*Session, *fakeBackend, Options) {
	t.Helper()
	results := make([]backendapi.RunResult, 0, len(replies))
	for _, reply := range replies {
		results = append(results, backendapi.RunResult{SessionID: "session-1", FinalText: reply})
	}
	provider := &fakeBackend{results: results}
	options := testOptions(t, provider)
	options.Role = role
	options.Store = newTestStore(t, t.TempDir())
	options.ConfigurationWrites = writes
	return openTestSession(t, options), provider, options
}

func configWriteAudits(t *testing.T, options Options, session *Session) []ToolAudit {
	t.Helper()
	var audits []ToolAudit
	for _, audit := range toolEvents(t, options.Store, session.state.ConversationID) {
		if audit.Tool == capability.ConfigurationWriteRoleKey {
			audits = append(audits, audit)
		}
	}
	return audits
}

// The development manager's write of a key she owns is passed through the
// checked write, handed back to her within the same message, recorded in the
// conversation with what it asked and what the check said, and shown to the
// operator. Nothing is written to the file.
func TestTheDevelopmentManagersConfigurationWriteIsCheckedAndRecorded(t *testing.T) {
	t.Parallel()

	writes := configWriteFixture(t)
	seen, err := config.RoleKeyDigest(writes.before, "execution.check_timeout")
	if err != nil {
		t.Fatal(err)
	}
	session, provider, options := configWriteSession(t, domain.RoleDevelopmentManager, writes,
		"Checks are timing out.\n\n"+configWriteBlock(`{"key":"execution.check_timeout","value":"45m","reason":"checks time out at 40m","item":"yoyodyne-ifd.1","seen":"`+seen+`"}`),
		"It is checked.",
	)
	reply, err := session.Send(context.Background(), "Raise the check time limit.")
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if !strings.Contains(provider.requests[0].SystemPrompt, "yoyodyne-config-write") {
		t.Error("the development manager's contract does not say how to ask for a configuration write")
	}
	if strings.Contains(reply.Text, "yoyodyne-config-write") {
		t.Errorf("the block reached the operator's prose:\n%s", reply.Text)
	}
	if len(writes.asked) != 1 || writes.asked[0].Role != domain.RoleDevelopmentManager || writes.asked[0].Key != "execution.check_timeout" || writes.asked[0].Value != "45m" || writes.asked[0].Seen != seen {
		t.Fatalf("checked %+v, want the development manager's one write", writes.asked)
	}
	if len(reply.ConfigWrites) != 1 || !reply.ConfigWrites[0].Checked {
		t.Fatalf("reply.ConfigWrites = %+v, want it checked", reply.ConfigWrites)
	}
	if len(provider.requests) != 2 {
		t.Fatalf("the message took %d turn(s), want the result handed back in a second", len(provider.requests))
	}
	if next := provider.requests[1].Prompt; !strings.Contains(next, "# Configuration write") || !strings.Contains(next, "Checked: execution.check_timeout") {
		t.Errorf("the result was not handed back within the message:\n%s", next)
	}
	audits := configWriteAudits(t, options, session)
	if len(audits) != 2 || audits[0].ID != string(execution.EventToolRequested) || audits[1].ID != string(execution.EventToolPerformed) {
		t.Fatalf("audits = %+v, want the write requested and performed", audits)
	}
	for name, want := range map[string]any{"key": "execution.check_timeout", "value": `"45m"`, "reason": "checks time out at 40m", "item": "yoyodyne-ifd.1", "seen": seen} {
		if audits[0].Parameters[name] != want {
			t.Errorf("recorded %s = %v, want %v", name, audits[0].Parameters[name], want)
		}
	}
	if !strings.HasPrefix(audits[1].Result, "checked: execution.check_timeout") {
		t.Errorf("recorded result = %q, want it checked", audits[1].Result)
	}
	var screen bytes.Buffer
	session.ReportConfigWrites(&screen, reply)
	if told := screen.String(); !strings.Contains(told, "asked to set execution.check_timeout to \"45m\"") || !strings.Contains(told, "yoyodyne-ifd.1") || !strings.Contains(told, "checks time out at 40m") {
		t.Errorf("the operator is told:\n%s", told)
	}
	if content, err := os.ReadFile(writes.path); err != nil || !bytes.Equal(content, writes.before) {
		t.Fatalf("the configuration file changed: %q, %v", content, err)
	}
}

// A refusal from the checked write — a value that moved since she saw it, and
// a key that stays the operator's — is handed back to her in the same message
// saying why, and recorded with that reason.
func TestARefusedConfigurationWriteIsHandedBackSayingWhy(t *testing.T) {
	t.Parallel()

	for _, refusal := range []struct {
		name, block, says string
	}{
		{"moved", `{"key":"execution.check_timeout","value":"45m","reason":"slow checks","item":"yoyodyne-ifd.1","seen":""}`, "has moved since the role saw it"},
		{"not hers", `{"key":"install","value":[],"reason":"no installs","item":"yoyodyne-ifd.1","seen":"sha256:0"}`, "stays the operator's to set"},
	} {
		t.Run(refusal.name, func(t *testing.T) {
			t.Parallel()

			writes := configWriteFixture(t)
			session, provider, options := configWriteSession(t, domain.RoleDevelopmentManager, writes,
				configWriteBlock(refusal.block),
				"Understood.",
			)
			reply, err := session.Send(context.Background(), "Change it.")
			if err != nil {
				t.Fatalf("Send() error = %v", err)
			}
			if len(reply.ConfigWrites) != 1 || reply.ConfigWrites[0].Checked || !strings.Contains(reply.ConfigWrites[0].Failure, refusal.says) {
				t.Fatalf("reply.ConfigWrites = %+v, want the checked write's refusal", reply.ConfigWrites)
			}
			if len(provider.requests) != 2 {
				t.Fatalf("the message took %d turn(s), want the refusal handed back in a second", len(provider.requests))
			}
			if next := provider.requests[1].Prompt; !strings.Contains(next, "Refused, and nothing was written") || !strings.Contains(next, refusal.says) {
				t.Errorf("the refusal was not handed back saying why:\n%s", next)
			}
			audits := configWriteAudits(t, options, session)
			if len(audits) != 2 || audits[1].ID != string(execution.EventToolRefused) || !strings.Contains(audits[1].Result, refusal.says) {
				t.Fatalf("audits = %+v, want the refusal recorded with its reason", audits)
			}
			var screen bytes.Buffer
			session.ReportConfigWrites(&screen, reply)
			if !strings.Contains(screen.String(), "it was refused") {
				t.Errorf("the operator is told:\n%s", screen.String())
			}
		})
	}
}

// Any other role asking is refused before the checked write is reached, and
// is not offered the block.
func TestOnlyTheDevelopmentManagerMayAskForAConfigurationWrite(t *testing.T) {
	t.Parallel()

	for _, role := range []domain.AgentRole{domain.RoleArchitect, domain.RoleProductManager, domain.RoleProgramManager} {
		t.Run(string(role), func(t *testing.T) {
			t.Parallel()

			writes := configWriteFixture(t)
			seen, err := config.RoleKeyDigest(writes.before, "execution.check_timeout")
			if err != nil {
				t.Fatal(err)
			}
			session, provider, _ := configWriteSession(t, role, writes,
				configWriteBlock(`{"key":"execution.check_timeout","value":"45m","reason":"slow","item":"yoyodyne-ifd.1","seen":"`+seen+`"}`),
				"Understood.",
			)
			reply, _ := session.Send(context.Background(), "Change it.")
			if len(writes.asked) != 0 {
				t.Fatalf("the %s's block reached the checked write: %+v", role, writes.asked)
			}
			for _, outcome := range reply.ConfigWrites {
				if outcome.Checked {
					t.Fatalf("reply.ConfigWrites = %+v, want nothing checked", reply.ConfigWrites)
				}
			}
			if strings.Contains(provider.requests[0].SystemPrompt, "yoyodyne-config-write") {
				t.Errorf("the %s's contract offers the configuration write block", role)
			}
		})
	}
}

// A scheduled pass of the development manager is checked and recorded the same
// way, so the operator is told from the same record: the record, not the way
// she was spoken to, is what internal/notify reads.
func TestAConfigurationWriteFromAScheduledPassIsRecordedForTheOperator(t *testing.T) {
	t.Parallel()

	writes := configWriteFixture(t)
	seen, err := config.RoleKeyDigest(writes.before, "execution.check_timeout")
	if err != nil {
		t.Fatal(err)
	}
	session, _, options := configWriteSession(t, domain.RoleDevelopmentManager, writes,
		configWriteBlock(`{"key":"execution.check_timeout","value":"45m","reason":"checks time out at 40m","item":"yoyodyne-ifd.1","seen":"`+seen+`"}`),
		"Done.",
	)
	session.ForPass("development-manager-sweep")
	reply, err := session.Send(context.Background(), "Your scheduled pass.")
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if len(reply.ConfigWrites) != 1 || !reply.ConfigWrites[0].Checked {
		t.Fatalf("reply.ConfigWrites = %+v, want it checked", reply.ConfigWrites)
	}
	audits := configWriteAudits(t, options, session)
	if len(audits) != 2 || audits[1].ID != string(execution.EventToolPerformed) || audits[1].Pass != "development-manager-sweep" || audits[0].Parameters["key"] != "execution.check_timeout" {
		t.Fatalf("audits = %+v, want the pass's write recorded with its key", audits)
	}
}
