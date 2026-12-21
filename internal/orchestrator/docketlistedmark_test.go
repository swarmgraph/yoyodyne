package orchestrator

import (
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// For each kind of stop, the mark the store sets as it records the stop decides
// whether the list shows it, and RecordStoppedRun writes no line for any of
// them: one rule decides which stops are listed (runstate's StopGoesOnTheList;
// docs/designs/stopped-runs-list.md, how the list finds a stopped run, point 1),
// and the list works each out from the run's record.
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
		// It took its item first: one that died before taking it is marked but
		// gets no stopped-run line
		// (TestRecordStoppedRunWritesNoLineForAnEscalationOrAStartFailure).
		"a run that died, nothing kept": {end: func(s *runstate.State) {
			unblocked(s)
			claimed := s.StartedAt
			s.StopClass, s.Failure, s.WorkItemClaimedAt = runstate.StopHarness, "the developer's process exited", &claimed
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
			docket, err := runstate.NewDocketStore(stateRootOf(runs.Root()), "yoyodyne")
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
			if err != nil || docketed {
				t.Fatalf("RecordStoppedRun() = %t, %v; want no line written", docketed, err)
			}
			entries, err := docket.List()
			if err != nil {
				t.Fatalf("List() error = %v", err)
			}
			listed := len(entries) > 0 && entries[0].RunID == state.RunID
			if stop.Listed != test.want || listed != test.want {
				t.Fatalf("store marked the stop %t and the list shows it %t; want both %t", stop.Listed, listed, test.want)
			}
		})
	}
}

// An escalation, raised by a developer or a reviewer, and a run that died
// before it took its item are marked by the store, and RecordStoppedRun writes
// no stopped-run line for any of them: each is listed from its record as its
// own kind (runstate's StopListedAsStoppedRun; docs/designs/stopped-runs-design.md,
// finding escalations, start failures and publications without their lines,
// point 1).
func TestRecordStoppedRunWritesNoLineForAnEscalationOrAStartFailure(t *testing.T) {
	t.Parallel()

	for name, end := range map[string]func(*runstate.State){
		"an escalation raised by a developer": func(s *runstate.State) {
			s.Status, s.StopClass = runstate.StatusSucceeded, runstate.StopEscalated
			s.LandingOutcome, s.LandingReason = runstate.LandingEscalate, "the criteria contradict the design"
		},
		"an escalation raised by a reviewer, carrying a blocker": func(s *runstate.State) {
			s.Status, s.StopClass = runstate.StatusSucceeded, runstate.StopEscalated
			s.ReviewDecision, s.ReviewSummary = runstate.ReviewEscalate, "the criteria contradict the design"
		},
		"a run that died before it took its item": func(s *runstate.State) {
			s.Blocker, s.CheckFailure, s.ReviewFindingDetails, s.ReviewFindings, s.ReviewSummary = "", nil, nil, 0, ""
			s.Status, s.StopClass, s.Failure = runstate.StatusFailed, runstate.StopHarness, "claim the work item: the tracker refused the claim"
			s.WorkItemClaimedAt, s.Branch, s.WorktreePath, s.BaseCommit = nil, "", "", ""
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			runs, err := runstate.NewStore(t.TempDir(), "yoyodyne")
			if err != nil {
				t.Fatalf("NewStore() error = %v", err)
			}
			docket, err := runstate.NewDocketStore(stateRootOf(runs.Root()), "yoyodyne")
			if err != nil {
				t.Fatalf("NewDocketStore() error = %v", err)
			}
			state := stoppedState()
			end(&state)
			if err := runs.Create(state); err != nil {
				t.Fatalf("Create() error = %v", err)
			}
			stored, err := runs.Load(state.RunID)
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			if stop, stopped := stored.LatestStop(); !stopped || !stop.Listed {
				t.Fatalf("stops = %+v, want the stop marked", stored.Stops)
			}
			docketed, err := docketerOverStore(docket, runs, rearmConfig()).RecordStoppedRun(stored)
			if err != nil || docketed {
				t.Fatalf("RecordStoppedRun() = %t, %v; want no line written", docketed, err)
			}
			if lines, err := docket.Lines(); err != nil || len(lines) != 0 {
				t.Fatalf("Lines() = %+v, %v; want none", lines, err)
			}
		})
	}
}
