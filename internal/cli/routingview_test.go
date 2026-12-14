package cli

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// `yoyo status <item>` prints each run's routing in the run store's lines, and
// --json carries the same view: a run recorded before routing says its routing
// is unknown, whatever the configuration now says. A listing of every run
// carries none, because it would read every event log again.
func TestStatusOfAnItemSaysEachRunsRouting(t *testing.T) {
	// Not parallel: the state root the command addresses is set here.
	stateRoot := t.TempDir()
	t.Setenv("YOYODYNE_STATE_HOME", stateRoot)
	configPath := writeConfig(t, validConfig)
	store, err := runstate.NewStore(stateRoot, "yoyodyne")
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	legacy := recordedRun(t, store, runstate.StatusSucceeded, "yoyodyne-routed", time.Date(2026, 8, 22, 8, 0, 0, 0, time.UTC))
	saveRun(t, store, legacy)

	stdout, stderr, code := runCLI(t, "status", "yoyodyne-routed", "--config", configPath)
	if code != 0 {
		t.Fatalf("status code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "routing: this run recorded no routing, so which developer slot and which endpoints served it are not known") {
		t.Fatalf("stdout = %q, want the run's routing said as unknown", stdout)
	}

	stdout, stderr, code = runCLI(t, "status", "yoyodyne-routed", "--config", configPath, "--json")
	if code != 0 {
		t.Fatalf("status --json code = %d, stderr = %q", code, stderr)
	}
	var output struct {
		Runs []struct {
			Routing *runstate.RoutingView `json:"routing"`
		} `json:"runs"`
	}
	if err := json.Unmarshal([]byte(stdout), &output); err != nil {
		t.Fatalf("Unmarshal(%q) error = %v", stdout, err)
	}
	if len(output.Runs) != 1 || output.Runs[0].Routing == nil || output.Runs[0].Routing.Recorded || output.Runs[0].Routing.Developer != nil {
		t.Fatalf("runs = %+v, want the routing carried as unknown", output.Runs)
	}

	stdout, _, code = runCLI(t, "status", "--config", configPath)
	if code != 0 || strings.Contains(stdout, "routing:") {
		t.Fatalf("status of every run printed routing (code %d): %q", code, stdout)
	}
}
