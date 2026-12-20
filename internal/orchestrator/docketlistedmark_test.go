package orchestrator

import (
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// For each kind of stop, the mark the store sets as it records the stop and
// RecordStoppedRun's answer about writing the stop's line agree, where the
// repository look and the record agree that the change is kept: one rule
// decides both (runstate's StopGoesOnTheList; docs/designs/stopped-runs-design.md,
// how the list finds a stopped run, point 1). No repository is wired here, so
// the look reads the record, as the two agree.
func TestTheStoreAndTheDocketAgreeWhichStopsAreListed(t *testing.T) {
	t.Parallel()

	unblocked := func(state *runstate.State) {
		state.Blocker = ""
		state.CheckFailure, state.ReviewFindingDetails, state.ReviewFindings, state.ReviewSummary = nil, nil, 0, ""
	}
	nothingKept := func(state *runstate.State) {
		state.Branch, state.WorktreePath, state.BaseCommit = "", "", ""
	}
	for name, test := range map[string]struct {
		end  func(*runstate.State)
		want bool
	}{
		"a stop carrying a blocker": {end: func(*runstate.State) {}, want: true},
		"a run that died, kept": {end: func(s *runstate.State) {
			unblocked(s)
			s.StopClass, s.Failure = runstate.StopHarness, "the developer's process exited"
		}, want: true},
		"a run that died, nothing kept": {end: func(s *runstate.State) {
			unblocked(s)
			s.StopClass, s.Failure = runstate.StopHarness, "the developer's process exited"
			nothingKept(s)
		}},
		"cancelled holding its item, kept": {end: func(s *runstate.State) {
			unblocked(s)
			claimed := s.StartedAt
			s.Status, s.StopClass, s.Failure, s.WorkItemClaimedAt = runstate.StatusCancelled, runstate.StopCancelled, "the step was stopped", &claimed
		}, want: true},
		"cancelled holding its item, nothing kept": {end: func(s *runstate.State) {
			unblocked(s)
			claimed := s.StartedAt
			s.Status, s.StopClass, s.Failure, s.WorkItemClaimedAt = runstate.StatusCancelled, runstate.StopCancelled, "the step was stopped", &claimed
			nothingKept(s)
		}},
		"a time limit with nothing kept and no blocker": {end: func(s *runstate.State) {
			unblocked(s)
			s.Status, s.StopClass = runstate.StatusTimedOut, runstate.StopProviderBudget
			nothingKept(s)
		}},
		"a time limit, kept, with no blocker": {end: func(s *runstate.State) {
			unblocked(s)
			s.Status, s.StopClass = runstate.StatusTimedOut, runstate.StopProviderBudget
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			runs, err := runstate.NewStore(t.TempDir(), "yoyodyne")
			if err != nil {
				t.Fatalf("NewStore() error = %v", err)
			}
			docket, err := runstate.NewDocketStore(t.TempDir(), "yoyodyne")
			if err != nil {
				t.Fatalf("NewDocketStore() error = %v", err)
			}
			state := stoppedState()
			test.end(&state)
			if err := runs.Create(state); err != nil {
				t.Fatalf("Create() error = %v", err)
			}
			stored, err := runs.Load(state.RunID)
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			stop, stopped := stored.LatestStop()
			if !stopped {
				t.Fatalf("stored record = %#v, want the stop the store recorded", stored)
			}
			docketed, err := docketerOverStore(docket, runs, rearmConfig()).RecordStoppedRun(stored)
			if err != nil {
				t.Fatalf("RecordStoppedRun() error = %v", err)
			}
			if stop.Listed != test.want || docketed != test.want {
				t.Fatalf("store marked the stop %t and RecordStoppedRun docketed it %t; want both %t", stop.Listed, docketed, test.want)
			}
		})
	}
}
