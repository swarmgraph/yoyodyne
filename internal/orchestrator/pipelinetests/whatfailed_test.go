package pipelinetests

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/testharness"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// A check that keeps failing stops the run, and the stop read back from the
// run record names what failed in its four parts: the cause, the step, the
// failing check, and the item. Two runs failing the same check with different
// output are the same failure.
func TestAFailingCheckStopsTheRunWithWhatFailedInFourParts(t *testing.T) {
	t.Parallel()

	command := `echo "the suite is still red at $(date +%s%N) in $PWD" >&2; exit 3`
	stopOfARun := func() (runstate.RunStop, string) {
		t.Helper()
		repository := testharness.PipelineRepository(t)
		tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Task", Status: "open"}}
		provider := orchestratortest.RoleBackend(func(request backend.RunRequest) error {
			return os.WriteFile(filepath.Join(request.WorkingDirectory, "feature.txt"), []byte("implemented\n"), 0o600)
		}, testharness.ApproveVerdict)
		pipeline, store := testharness.NewAutomaticPipeline(t, repository, tracker, provider, []string{command})
		outcome, err := pipeline.Run(context.Background(), tracker.Item.ID)
		if err == nil {
			t.Fatal("Run() error = nil, want the run stopped on its failing check")
		}
		state, err := store.Load(outcome.RunID)
		if err != nil {
			t.Fatalf("Load() error = %v", err)
		}
		stop, ok := state.CurrentStop()
		if !ok {
			t.Fatalf("stops = %#v, want the run stopped", state.Stops)
		}
		return stop, string(state.Phase)
	}

	first, phase := stopOfARun()
	failed := first.WhatFailed
	if failed == nil {
		t.Fatalf("stop = %#v, written without what failed", first)
	}
	if failed.Cause != runstate.StopRepairBudget || string(failed.Step) != phase || failed.Step == "" ||
		failed.Kind != runstate.FailedCheck || failed.Check != command || failed.Item != "yoyodyne-task" {
		t.Fatalf("what failed = %#v, want the repair budget spent at %q on the check %q for yoyodyne-task", failed, phase, command)
	}
	if !strings.Contains(first.Evidence.CheckOutput, "still red") {
		t.Fatalf("evidence = %#v, want the check's output kept beside what failed", first.Evidence)
	}

	second, _ := stopOfARun()
	if first.Evidence.CheckOutput == second.Evidence.CheckOutput {
		t.Fatal("the two runs' checks printed the same output, want different output for this test")
	}
	if !runstate.SameFailure(first, second) {
		t.Fatalf("SameFailure() = false for %#v and %#v, want the same failure", first.WhatFailed, second.WhatFailed)
	}
}
