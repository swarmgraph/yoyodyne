package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// The checker reads the configuration file as it stands, returns what it would
// hold with the key set, and leaves the file as it was; a key that is not the
// role's is refused.
func TestConfigurationWriteCheckerChecksAgainstTheFileAndWritesNothing(t *testing.T) {
	t.Parallel()

	const project = "version: 1\nextends: builtin:v1\nproduct:\n  id: example\n  repository: .\n\nexecution:\n  check_timeout: \"40m\"\n"
	directory := filepath.Join(t.TempDir(), config.DirectoryName)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(directory, config.FileName)
	if err := os.WriteFile(path, []byte(project), 0o600); err != nil {
		t.Fatal(err)
	}
	seen, err := config.RoleKeyDigest([]byte(project), "execution.check_timeout")
	if err != nil {
		t.Fatal(err)
	}
	checker := configurationWriteChecker{path: path}

	written, err := checker.CheckRoleWrite(context.Background(), config.RoleWrite{Role: domain.RoleDevelopmentManager, Key: "execution.check_timeout", Value: "45m", Seen: seen})
	if err != nil {
		t.Fatalf("CheckRoleWrite() error = %v", err)
	}
	if !strings.Contains(string(written), "check_timeout: 45m") {
		t.Errorf("written = %q, want the key set", written)
	}
	if content, err := os.ReadFile(path); err != nil || !bytes.Equal(content, []byte(project)) {
		t.Fatalf("the file changed: %q, %v", content, err)
	}

	if _, err := checker.CheckRoleWrite(context.Background(), config.RoleWrite{Role: domain.RoleArchitect, Key: "execution.check_timeout", Value: "45m", Seen: seen}); err == nil || !strings.Contains(err.Error(), "the development manager decides") {
		t.Fatalf("the architect's write error = %v, want it refused", err)
	}
	if _, err := (configurationWriteChecker{}).CheckRoleWrite(context.Background(), config.RoleWrite{Key: "execution.check_timeout"}); err == nil {
		t.Fatal("a checker with no file checked a write")
	}
}

// A message sent from the command line says what the role asked to change in
// the configuration, in the text it prints and in its --json document, and a
// turn that failed afterwards still says it.
func TestTheCommandLineSaysWhatConfigurationWriteWasAskedFor(t *testing.T) {
	t.Parallel()

	reply := chat.Reply{Text: "Raised it.", ConfigWrites: []chat.ConfigWriteOutcome{{
		Ask:     chat.ConfigWriteAsk{Key: "execution.check_timeout", Value: "45m", Reason: "checks time out", Item: "yoyodyne-ifd.1"},
		Checked: true,
	}, {
		Ask:     chat.ConfigWriteAsk{Key: "install", Value: []any{}, Reason: "no installs", Item: "yoyodyne-ifd.1"},
		Failure: "install is refused for a role's write: the value stays the operator's to set",
	}}}

	var text, stderr bytes.Buffer
	if code := reportChatFailure(&text, &stderr, false, domain.RoleDevelopmentManager, &reply, errors.New("the turn failed afterwards")); code != 1 {
		t.Fatalf("reportChatFailure() = %d", code)
	}
	for _, want := range []string{"asked to set execution.check_timeout to \"45m\"", "The checked write accepted it", "asked to set install to [] in the project's configuration, and it was refused: install is refused"} {
		if !strings.Contains(text.String(), want) {
			t.Errorf("the text output is missing %q:\n%s", want, text.String())
		}
	}

	var document bytes.Buffer
	stderr.Reset()
	reportChatFailure(&document, &stderr, true, domain.RoleDevelopmentManager, &reply, errors.New("the turn failed afterwards"))
	var decoded struct {
		ConfigWrites []chat.ConfigWriteOutcome `json:"config_writes"`
	}
	if err := json.Unmarshal(document.Bytes(), &decoded); err != nil {
		t.Fatalf("decode the --json output: %v\n%s", err, document.String())
	}
	if len(decoded.ConfigWrites) != 2 || !decoded.ConfigWrites[0].Checked || decoded.ConfigWrites[1].Failure == "" {
		t.Fatalf("the --json output carries %+v", decoded.ConfigWrites)
	}
}
