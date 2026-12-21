package orchestrator

import (
	"context"
	"errors"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// A stopped run, a run cancelled holding its item, a re-run the development
// manager decided that ended with no blocker, and a run whose stop the harness
// declined to continue, at its checks or after a stall, are each listed from
// the run's record and written to neither log: RecordStoppedRun and the
// docket's build write no line for any of them, and nothing writes a closure.
// A declined continuation stays open on the list, as the development manager's
// (docs/designs/stopped-runs-list.md, retiring the two logs).
func TestStopsOfRunsWithARecordAreListedAndWrittenToNeitherLog(t *testing.T) {
	t.Parallel()

	refusedBy := func(refuse func(context.Context, runstate.State, *runstate.Store, *orchestratortest.Tracker) error) func(*testing.T, *storeDocket, runstate.State) {
		return func(t *testing.T, docket *storeDocket, state runstate.State) {
			t.Helper()
			stored, err := docket.Runs().Load(state.RunID)
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: state.WorkItemID, Title: "Task", Status: "open"}}
			if err := refuse(context.Background(), stored, docket.Runs(), tracker); err == nil {
				t.Fatal("refuse() returned no error, want the refusal")
			}
		}
	}
	declined := errors.New("the worktree is not as the harness left it")
	for name, test := range map[string]struct {
		state  func() runstate.State
		after  func(*testing.T, *storeDocket, runstate.State)
		refuse func(runstate.State) string
	}{
		"a stopped run": {state: stoppedState},
		"a run cancelled holding its item": {state: func() runstate.State {
			state := stoppedState()
			claimed := state.StartedAt
			state.Blocker, state.CheckFailure, state.ReviewFindingDetails, state.ReviewFindings = "", nil, nil, 0
			state.Status, state.StopClass, state.Failure, state.WorkItemClaimedAt = runstate.StatusCancelled, runstate.StopCancelled, "the step was stopped", &claimed
			return state
		}},
		"a re-run she decided that ended with no blocker": {state: func() runstate.State {
			state := stoppedState()
			state.Blocker, state.CheckFailure, state.ReviewFindingDetails, state.ReviewFindings = "", nil, nil, 0
			state.Status, state.StopClass, state.Failure = runstate.StatusTimedOut, runstate.StopProviderBudget, "the developer ran out of time"
			state.Selection = &runstate.Selection{By: runstate.SelectedByDevelopmentManager, Reason: "her re-run", At: state.StartedAt,
				RerunOf: "run-fedcba9876543210fedcba9876543210"}
			return state
		}},
		"a stall the harness declined to continue": {
			state: stoppedState,
			after: refusedBy(func(ctx context.Context, prior runstate.State, runs *runstate.Store, tracker *orchestratortest.Tracker) error {
				_, err := StallContinuer{Runs: runs, Items: tracker}.refuse(ctx, StallContinueResult{}, prior, declined)
				return err
			}),
			refuse: func(state runstate.State) string { return state.StallContinuationRefused },
		},
		"a check stage the harness declined to continue": {
			state: stoppedState,
			after: refusedBy(func(ctx context.Context, prior runstate.State, runs *runstate.Store, tracker *orchestratortest.Tracker) error {
				_, err := CheckStageContinuer{Runs: runs, Items: tracker}.refuse(ctx, CheckStageContinueResult{}, prior, declined)
				return err
			}),
			refuse: func(state runstate.State) string { return state.CheckStageContinuationRefused },
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			docket := newStoreDocket(t)
			state := test.state()
			docketer := docketerOver([]runstate.State{state}, docket)
			if test.after != nil {
				test.after(t, docket, state)
			}
			stored, err := docket.Runs().Load(state.RunID)
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			if test.refuse != nil && test.refuse(stored) == "" {
				t.Fatalf("stored run = %#v, want the refusal written on it", stored)
			}
			if lined, err := docketer.RecordStoppedRun(stored); err != nil || lined {
				t.Fatalf("RecordStoppedRun() = %t, %v; want no line written", lined, err)
			}
			docketer.Runs = recordedRuns{states: []runstate.State{stored}}
			built, err := docketer.Build()
			if err != nil {
				t.Fatalf("Build() error = %v", err)
			}
			if lines, err := docket.Lines(); err != nil || len(lines) != 0 || built.Added != 0 {
				t.Fatalf("lines = %#v, %v, build added %d; want no line written", lines, err, built.Added)
			}
			if closures := docket.Decisions(); len(closures) != 0 {
				t.Fatalf("closures = %#v; want none written", closures)
			}
			if len(built.Entries) != 1 || built.Entries[0].RunID != state.RunID || built.Entries[0].Closed != nil {
				t.Fatalf("build = %#v; want the stop open on the list, worked out from the run's record", built.Entries)
			}
			if built.Entries[0].HarnessContinuesChecks || built.Entries[0].HarnessContinuesStall {
				t.Fatalf("entry = %#v; want it the development manager's", built.Entries[0])
			}
		})
	}
}
