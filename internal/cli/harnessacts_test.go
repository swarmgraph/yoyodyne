package cli

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/health"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/sweep"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// The development manager's pass opens with every act the harness took on its
// own since her last completed pass, each with its run, its item by title and
// identifier, the act, the time in local time with the zone named, and why; an
// act before that pass is not listed again, and with none since, none is.
func TestHerPassListsTheHarnesssActsSinceHerLastCompletedPass(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	cfg := config.Config{Product: config.Product{ID: "yoyodyne"}}
	store, err := runstate.NewStore(root, cfg.Product.ID)
	if err != nil {
		t.Fatal(err)
	}
	docket, err := runstate.NewDocketStore(root, cfg.Product.ID)
	if err != nil {
		t.Fatal(err)
	}
	sweeps, err := runstate.NewSweepStore(root, cfg.Product.ID)
	if err != nil {
		t.Fatal(err)
	}
	parts := components{config: cfg, stateRoot: root, store: store, docket: docket}
	now := time.Now().UTC()
	passEnded := now.Add(-2 * time.Hour)
	if err := sweeps.Append(runstate.Sweep{Task: "development-manager", Role: domain.RoleDevelopmentManager, Turns: 1,
		Result: &sweep.Result{Status: sweep.StatusComplete, Summary: "decided the list"}, StartedAt: passEnded.Add(-10 * time.Minute), EndedAt: passEnded}); err != nil {
		t.Fatal(err)
	}

	runID, err := runstate.NewRunID()
	if err != nil {
		t.Fatal(err)
	}
	started := now.Add(-5 * time.Hour)
	stoppedAt := now.Add(-4 * time.Hour)
	run := runstate.State{
		SchemaVersion: runstate.StateSchemaVersion, RunID: runID, ProductID: "yoyodyne", RepositoryID: "yoyodyne",
		WorkItemID: "yoyodyne-task", WorkItemTitle: "Read closed items once", Backend: domain.BackendClaudeCode,
		Status: runstate.StatusRunning, Phase: runstate.PhaseChecking, StartedAt: started, UpdatedAt: started,
	}
	if err := store.Create(run); err != nil {
		t.Fatal(err)
	}
	if got := (productHealth{parts: parts}).harnessActsSince(); len(got) != 0 {
		t.Fatalf("harnessActsSince() with no acts = %#v, want none", got)
	}

	before := now.Add(-3 * time.Hour)
	after := now.Add(-time.Hour)
	run.Status, run.StopClass, run.UpdatedAt, run.CompletedAt = runstate.StatusFailed, runstate.StopUsagePause, stoppedAt, &stoppedAt
	run.RecoveryRequests = []runstate.RecoveryRequest{
		{ID: "harness-hold-1", Digest: "d1", Observation: "health-1", By: domain.RoleDevelopmentManager, SettledAt: &before, Action: runstate.RecoverHold, Outcome: runstate.RecoveryApplied, Reason: "the usage limit has not reset.", RequestedAt: before,
			Harness: &runstate.HarnessActing{Since: before}},
		{ID: "harness-continue-1", Digest: "d2", Observation: "health-2", By: domain.RoleDevelopmentManager, SettledAt: &after, Action: runstate.RecoverContinue, Outcome: runstate.RecoveryApplied, Reason: "the usage limit reset.", RequestedAt: after,
			Harness: &runstate.HarnessActing{Since: before}},
	}
	if err := store.Save(run); err != nil {
		t.Fatal(err)
	}
	// The run ended before her last pass, so it is read through its open stop
	// on her list rather than as a run that ended since.
	if _, err := docket.RecordOnce(triage.Entry{SchemaVersion: triage.SchemaVersion, Key: triage.Key(triage.ClassStoppedRun, runID), Class: triage.ClassStoppedRun, Blocker: "the provider's usage limit",
		ProductID: "yoyodyne", RunID: runID, WorkItemID: run.WorkItemID, RecordedAt: stoppedAt}); err != nil {
		t.Fatal(err)
	}
	acts := (productHealth{parts: parts}).harnessActsSince()
	if len(acts) != 1 || acts[0].Request.ID != "harness-continue-1" {
		t.Fatalf("harnessActsSince() = %#v, want only the continue taken after her last completed pass", acts)
	}
	window := health.HarnessActsSection(acts)
	for _, want := range []string{
		"continue on run " + runID, `"Read closed items once" (yoyodyne-task)`,
		"at " + after.Local().Format("Jan 2 15:04 MST") + ". Why: the usage limit reset.",
	} {
		if !strings.Contains(window, want) {
			t.Errorf("her pass does not say %q:\n%s", want, window)
		}
	}
	if strings.Contains(window, "the usage limit has not reset") {
		t.Errorf("her pass lists an act from before her last completed pass:\n%s", window)
	}
}
