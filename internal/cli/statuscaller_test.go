package cli

import (
	"sync"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/director"
)

// heardCalls is a process's log of tracker calls, as a test reads it: who each
// call was for.
type heardCalls struct {
	mu    sync.Mutex
	heard []string
}

func (h *heardCalls) LogCall(call beads.LoggedCall) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.heard = append(h.heard, call.For)
}

func (h *heardCalls) callers() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.heard...)
}

// statusCallers runs `yoyo status --json` and answers who each tracker call it
// made was recorded as being for.
func statusCallers(t *testing.T) []string {
	t.Helper()
	// A state root of its own, so the reading is not answered from one a
	// reading before it shared (internal/readmodel, sharedlisting.go).
	t.Setenv("YOYODYNE_STATE_HOME", t.TempDir())
	heard := &heardCalls{}
	beads.LogCallsTo(heard)
	t.Cleanup(func() { beads.LogCallsTo(nil) })
	configPath := writeConfig(t, validConfig)
	runCLI(t, "status", "--json", "--config", configPath)
	return heard.callers()
}

// A status reading the director makes names the director's words in the
// factory's tracker call record, and one with nothing set says no caller was
// named (docs/designs/director.md, section 2).
func TestStatusNamesItsTrackerCallsForWhoRanIt(t *testing.T) {
	// Not parallel: the process's log of tracker calls and the environment
	// are set here.
	for _, test := range []struct {
		set, want string
	}{
		{director.WatchCaller, director.WatchCaller},
		{"yoyo director status", "yoyo director status"},
		{"", statusNoCaller},
		{"   ", statusNoCaller},
	} {
		t.Run(test.set, func(t *testing.T) {
			t.Setenv(director.OnBehalfOfVariable, test.set)
			callers := statusCallers(t)
			if len(callers) == 0 {
				t.Fatalf("with %q set, yoyo status made no tracker call the test could hear", test.set)
			}
			for _, who := range callers {
				if who != test.want {
					t.Errorf("with %q set, a tracker call was recorded for %q, want %q (all: %q)", test.set, who, test.want, callers)
				}
			}
		})
	}
}
