package orchestrator

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// Every check of a passing stage keeps its closing lines on the run's record,
// beside how it ended, so a reader of the record can see what it ran — such as
// the dashboard browser tests' count of tests on each sample — rather than only
// that it passed. A check that could not run keeps the line saying why, and a
// long output keeps only its last lines.
func TestPassingChecksKeepTheirClosingOutputOnTheRunRecord(t *testing.T) {
	t.Parallel()

	repository := pipelineRepository(t)
	tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Task", Status: "open"}}
	provider := orchestratortest.RoleBackend(func(request backend.RunRequest) error {
		return os.WriteFile(filepath.Join(request.WorkingDirectory, "feature.txt"), []byte("implemented\n"), 0o600)
	}, approveVerdict)
	browser := `echo 'Running 2 tests using 1 worker'; ` +
		`echo 'dashboard browser tests: 2 tests ran: 2 passed, 0 marked as expected to fail and still failing, 0 failed'; ` +
		`echo '  on the long sample: 1 test ran: 1 passed, 0 marked as expected to fail and still failing, 0 failed'; ` +
		`echo 'a warning on the other stream' >&2`
	long := `i=0; while [ $i -lt 400 ]; do echo "line $i of a long passing check"; i=$((i+1)); done; echo 'the last line'`
	unrunnable := `echo "` + checks.CouldNotRunPrefix + ` node is not on the PATH" >&2; exit 2`
	pipeline, store := newAutomaticPipeline(t, repository, tracker, provider, []string{browser, unrunnable, long})

	outcome, err := pipeline.Run(context.Background(), tracker.Item.ID)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if outcome.Integration == nil || !tracker.Closed {
		t.Fatalf("the change did not land: %#v, closed = %t", outcome.Integration, tracker.Closed)
	}
	state, err := store.Load(outcome.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if state.ChecksPassed == nil || len(state.ChecksPassed.Ran) != 3 {
		t.Fatalf("checks passed = %#v, want the three checks of the stage", state.ChecksPassed)
	}
	first, refused, second := state.ChecksPassed.Ran[0], state.ChecksPassed.Ran[1], state.ChecksPassed.Ran[2]
	if first.Command != browser || refused.Command != unrunnable || second.Command != long {
		t.Fatalf("checks are %q, %q and %q, want the stage's checks in the order they ran", first.Command, refused.Command, second.Command)
	}
	for _, line := range []string{"dashboard browser tests: 2 tests ran: 2 passed", "on the long sample: 1 test ran: 1 passed"} {
		if !strings.Contains(first.Stdout, line) {
			t.Fatalf("the browser check's kept output does not say %q:\n%s", line, first.Stdout)
		}
	}
	if !strings.Contains(first.Stderr, "a warning on the other stream") {
		t.Fatalf("the browser check's kept error output = %q, want its closing line", first.Stderr)
	}
	if len(second.Stdout) > runstate.MaxRecordedCheckOutputBytes || !strings.HasSuffix(strings.TrimSpace(second.Stdout), "the last line") || strings.Contains(second.Stdout, "line 0 of") {
		t.Fatalf("the long check kept %d bytes ending %q, want only its last lines within %d bytes", len(second.Stdout), lastLines(second.Stdout, 1), runstate.MaxRecordedCheckOutputBytes)
	}
	if !strings.Contains(refused.Stderr, "node is not on the PATH") {
		t.Fatalf("the check that could not run kept %q, want the line saying why", refused.Stderr)
	}
}
