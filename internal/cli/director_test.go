package cli

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/director"
)

// withDirectorReader puts a reader with the given runner in place of the real
// one for the length of a test.
func withDirectorReader(t *testing.T, run director.Run) {
	t.Helper()
	previous := newDirectorReader
	newDirectorReader = func() (director.Reader, error) {
		return director.Reader{Self: "/bin/yoyo", Run: run}, nil
	}
	t.Cleanup(func() { newDirectorReader = previous })
}

func TestDirectorStatusShowsEachFactoryInWordsAndInJSON(t *testing.T) {
	home := t.TempDir()
	withDirectorReader(t, func(_ context.Context, name string, args []string, _ string, _ time.Duration) ([]byte, error) {
		if args[0] == "project" {
			return []byte(`{"home":` + strconvQuote(home) + `,"projects":[{"id":"calc","configuration":"/repos/calc/config.yaml"}]}`), nil
		}
		return []byte(`{"standing":{"services":{"supervisor_running":false}},"standing_brief":"Running: nothing\nWorking: nothing\nNot startable: nothing\nNeeds a human: nothing\n"}`), nil
	})
	stdout, stderr, code := runCLI(t, "director", "status")
	if code != 0 {
		t.Fatalf("director status = %d, stderr %q", code, stderr)
	}
	for _, want := range []string{director.WatchNotRunning, "calc: Stopped\n", "  because no supervisor is running for it\n", "  Needs a human: nothing\n"} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("director status lacks %q:\n%s", want, stdout)
		}
	}
	stdout, stderr, code = runCLI(t, "director", "status", "--json")
	if code != 0 {
		t.Fatalf("director status --json = %d, stderr %q", code, stderr)
	}
	var report director.Report
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("decode: %v (%q)", err, stdout)
	}
	if len(report.Factories) != 1 || report.Factories[0].State != director.Stopped || !strings.Contains(string(report.Factories[0].Status), `"supervisor_running":false`) {
		t.Fatalf("director status --json = %+v, want calc Stopped with its whole status", report)
	}
}

func TestDirectorStatusFailsWhereTheProjectsCannotBeListed(t *testing.T) {
	withDirectorReader(t, func(context.Context, string, []string, string, time.Duration) ([]byte, error) {
		return []byte(`{"error":"the machine home could not be resolved"}`), nil
	})
	_, stderr, code := runCLI(t, "director", "status")
	if code != 1 || !strings.Contains(stderr, "the machine home could not be resolved") {
		t.Fatalf("director status = %d, %q; want the listing's failure", code, stderr)
	}
}
