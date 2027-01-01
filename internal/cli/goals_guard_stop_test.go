package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

const anyShellCommand = `{"tool_name":"Bash","tool_input":{"command":"ls"}}`

func guardAgainst(t *testing.T, record, call string) (string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := guardShellCommand(nil, record, strings.NewReader(call), &stdout, &stderr); code != 0 {
		t.Fatalf("guard exit code = %d, stderr = %q", code, stderr.String())
	}
	if stdout.Len() == 0 {
		return "", stderr.String()
	}
	var decision hookDecision
	if err := json.Unmarshal(stdout.Bytes(), &decision); err != nil || decision.Output.Decision != "deny" {
		t.Fatalf("guard stdout = %q: %v", stdout.String(), err)
	}
	return decision.Output.Reason, stderr.String()
}

// The next shell command after a stop is refused with the words, and the guard
// leaves the record as it found it: the harness marks it.
func TestTheGuardTellsADeveloperWhatTheHarnessStopped(t *testing.T) {
	t.Parallel()

	stop := execution.ProcessStop{Number: 4, Whose: "developer", Command: "make test", Held: 1412, RunHeld: 1430, Limit: 1333, ToTell: true}
	path := filepath.Join(t.TempDir(), "run.json")
	write := func() []byte {
		encoded, err := json.Marshal(map[string]any{"process_stops": []execution.ProcessStop{stop}})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, encoded, 0o600); err != nil {
			t.Fatal(err)
		}
		return encoded
	}
	before := write()
	if reason, _ := guardAgainst(t, path, anyShellCommand); reason != stop.Refusal() {
		t.Fatalf("refused with %q\nwant %q", reason, stop.Refusal())
	}
	if reason, _ := guardAgainst(t, path, `{"tool_name":"Read","tool_input":{}}`); reason != "" {
		t.Fatalf("a tool that is not a shell was refused: %q", reason)
	}
	if after, err := os.ReadFile(path); err != nil || !bytes.Equal(before, after) {
		t.Fatalf("the guard changed the record: %s, %v", after, err)
	}
	if files, err := os.ReadDir(filepath.Dir(path)); err != nil || len(files) != 1 {
		t.Fatalf("the guard left %v beside the record, %v", files, err)
	}

	stop.ToTell = false
	write()
	if reason, _ := guardAgainst(t, path, anyShellCommand); reason != "" {
		t.Fatalf("the developer was told and the command still refused: %q", reason)
	}
}

// A record the guard cannot read allows the command and says so.
func TestTheGuardAllowsACommandWhereTheRecordCannotBeRead(t *testing.T) {
	t.Parallel()

	reason, said := guardAgainst(t, filepath.Join(t.TempDir(), "missing.json"), anyShellCommand)
	if reason != "" || !strings.Contains(said, "could not read the run's record") {
		t.Fatalf("reason = %q, said %q", reason, said)
	}
}
