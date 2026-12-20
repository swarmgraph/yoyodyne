package runstate

// How the development manager's list finds a stopped run once no docket line
// names it: every stop the store appends that she has to decide carries a mark
// (State.StopGoesOnTheList), the run index names each run keeping a marked
// stop, and the listing reads those runs beside the ones its lines name
// (docs/designs/stopped-runs-design.md, how the list finds a stopped run).

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// indexEntryOf is the run index's entry for one run, read from the file as a
// fresh process would.
func indexEntryOf(t *testing.T, store *Store, runID string) (runIndexEntry, bool) {
	t.Helper()
	index, ok, err := store.readRunIndex()
	if err != nil || !ok {
		t.Fatalf("readRunIndex() = ok %t, error %v", ok, err)
	}
	entry, known := index.Runs[runID]
	return entry, known
}

// unmarkStops rewrites the run's record as a build from before the mark wrote
// it, its stops carrying no mark, and removes the index, as the format change
// leaves the first reader to rebuild it.
func unmarkStops(t *testing.T, run *listedRun) {
	t.Helper()
	path, err := run.runs.statePath(run.state.RunID)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var record map[string]any
	if err := json.Unmarshal(encoded, &record); err != nil {
		t.Fatal(err)
	}
	stops, _ := record["stops"].([]any)
	for _, stop := range stops {
		delete(stop.(map[string]any), "listed")
	}
	if encoded, err = json.Marshal(record); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, encoded, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(run.runs.runIndexPath()); err != nil {
		t.Fatal(err)
	}
}

// The store marks a stop she has to decide as it appends it, and nothing a
// caller writes afterwards clears the mark or sets it on a stop.
func TestAStopToDecideIsMarkedAndKeepsItsMark(t *testing.T) {
	t.Parallel()
	run := newListedRun(t)
	if len(run.state.Stops) != 0 {
		t.Fatalf("a running record has stops %+v", run.state.Stops)
	}
	stopped := run.state.StartedAt.Add(time.Hour)
	run.stop(t, stopped, StopChecks)
	if len(run.state.Stops) != 1 || !run.state.Stops[0].Listed {
		t.Fatalf("stops = %+v, want one stop carrying the mark", run.state.Stops)
	}
	// A settling write whose copy has lost the mark keeps the stored one.
	settled := run.state
	settled.Stops = []RunStop{run.state.Stops[0]}
	settled.Stops[0].Listed = false
	settled.UpdatedAt = stopped.Add(time.Minute)
	if err := run.runs.Save(settled); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	if again := reload(t, run.runs, run.state.RunID); len(again.Stops) != 1 || !again.Stops[0].Listed {
		t.Fatalf("stops after a settling write = %+v, want the mark kept", again.Stops)
	}
	// A record created with stops the caller brought keeps none of them.
	brought := testState(t, StatusRunning)
	brought.Stops = []RunStop{{StoppedAt: stopped, Reason: StopChecks, Cause: StopCauseWork, Charged: true, Listed: true}}
	if err := run.runs.Create(brought); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if created := reload(t, run.runs, brought.RunID); len(created.Stops) != 0 {
		t.Fatalf("created stops = %+v, want none: a caller's stops are not recorded", created.Stops)
	}
}

// A run with no stop is not named by the index field and not listed; once it
// stops it is named, and the field only widens.
func TestARunWithNoStopIsNotNamedOrListed(t *testing.T) {
	t.Parallel()
	run := newListedRun(t)
	entry, known := indexEntryOf(t, run.runs, run.state.RunID)
	if !known || entry.ListedStops {
		t.Fatalf("index entry of a running run = %+v (known %t), want it known and not named for a listed stop", entry, known)
	}
	if listed := run.list(t, run.state.StartedAt.Add(time.Hour)); len(listed) != 0 {
		t.Fatalf("listed = %+v, want nothing for a run that never stopped", listed)
	}
	stopped := run.state.StartedAt.Add(time.Hour)
	run.stop(t, stopped, StopChecks)
	if entry, _ = indexEntryOf(t, run.runs, run.state.RunID); !entry.ListedStops {
		t.Fatalf("index entry after the stop = %+v, want it named for a listed stop", entry)
	}
	unnamed := entry
	unnamed.ListedStops = false
	if !entry.covers(unnamed) || unnamed.covers(entry) ||
		(runIndexEntry{}).covers(runIndexEntry{ListedStops: true}) ||
		!(runIndexEntry{ListedStops: true}).widened(runIndexEntry{}).ListedStops {
		t.Fatal("the field must only widen: an entry naming it covers one that does not, and widening keeps it")
	}
}

// A marked stop with no line is listed, from its record alone.
func TestAMarkedStopWithNoLineIsListed(t *testing.T) {
	t.Parallel()
	run := newListedRun(t)
	stopped := run.state.StartedAt.Add(time.Hour)
	run.stop(t, stopped, StopChecks)
	listed := run.list(t, stopped.Add(time.Hour))
	stops := stopsOf(listed, run.state.RunID)
	if len(listed) != 1 || len(stops) != 1 || stops[0].Stop == nil || !stops[0].Stop.StoppedAt.Equal(stopped) ||
		stops[0].WorkItemTitle != listedRunTitle || stops[0].RunUnreadable != "" {
		t.Fatalf("listed = %+v, want the one stop worked out from the record", listed)
	}
}

// A run found both through a line and through the index is listed once.
func TestARunWithALineAndAMarkedStopIsListedOnce(t *testing.T) {
	t.Parallel()
	run := newListedRun(t)
	first := run.state.StartedAt.Add(time.Hour)
	run.stop(t, first, StopChecks)
	written := run.line(t, first.Add(time.Minute))
	run.resume(t)
	second := first.Add(2 * time.Hour)
	run.stop(t, second, StopChecks)
	listed := run.list(t, second.Add(time.Hour))
	stops := stopsOf(listed, run.state.RunID)
	if len(listed) != 2 || len(stops) != 2 {
		t.Fatalf("listed = %+v, want the run's two stops once each", listed)
	}
	if !stops[1].RecordedAt.Equal(written.RecordedAt) || !stops[0].Stop.StoppedAt.Equal(second) {
		t.Fatalf("stops = %+v, want the first with its line's account and the second from the record", stops)
	}
}

// A stop from before the mark is listed through its line, and one with neither
// mark nor line is not listed.
func TestAStopFromBeforeTheMarkIsListedOnlyThroughItsLine(t *testing.T) {
	t.Parallel()
	for _, lined := range []bool{true, false} {
		run := newListedRun(t)
		stopped := run.state.StartedAt.Add(time.Hour)
		run.stop(t, stopped, StopChecks)
		if lined {
			run.line(t, stopped.Add(time.Minute))
		}
		unmarkStops(t, run)
		listed := run.list(t, stopped.Add(time.Hour))
		if entry, _ := indexEntryOf(t, run.runs, run.state.RunID); entry.ListedStops {
			t.Fatalf("lined %t: the rebuilt index names a run whose stops carry no mark: %+v", lined, entry)
		}
		stops := stopsOf(listed, run.state.RunID)
		if lined && (len(listed) != 1 || len(stops) != 1 || stops[0].Stop == nil || !stops[0].Stop.StoppedAt.Equal(stopped)) {
			t.Fatalf("listed = %+v, want the earlier stop listed through its line", listed)
		}
		if !lined && len(listed) != 0 {
			t.Fatalf("listed = %+v, want nothing for an earlier stop with neither mark nor line", listed)
		}
	}
}

// A stop whose record was written and whose final index write was lost is
// listed after the harness starts again: the index was widened before the
// record was written.
func TestAStopWhoseLastIndexWriteWasLostIsListedAfterARestart(t *testing.T) {
	t.Parallel()
	run := newListedRun(t)
	at := run.state.StartedAt.Add(time.Hour)
	stopped := stopAt(run.state, at, StopChecks).withStopRecorded(stopHistoryOf(run.state))
	path, err := run.runs.statePath(run.state.RunID)
	if err != nil {
		t.Fatal(err)
	}
	died := errors.New("the process died before the index's last write")
	err = run.runs.writeIndexed(stopped, func() error {
		encoded, err := encodeRecord("run state", stopped)
		if err != nil {
			return err
		}
		if err := os.WriteFile(path, encoded, 0o600); err != nil {
			return err
		}
		return died
	})
	if !errors.Is(err, died) {
		t.Fatalf("writeIndexed() error = %v, want the process's death", err)
	}
	restarted := newTestDocketStore(t, run.root)
	listed, err := restarted.WithClock(func() time.Time { return at.Add(time.Hour) }).List()
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	stops := stopsOf(listed, run.state.RunID)
	if len(listed) != 1 || len(stops) != 1 || stops[0].Stop == nil || !stops[0].Stop.StoppedAt.Equal(at) {
		t.Fatalf("listed after the restart = %+v, want the stop the record kept", listed)
	}
}

// The index removed, or left in the earlier format, is rebuilt from the records
// and the run listed.
func TestARemovedOrEarlierIndexIsRebuiltAndTheRunListed(t *testing.T) {
	t.Parallel()
	for _, earlier := range []bool{false, true} {
		run := newListedRun(t)
		stopped := run.state.StartedAt.Add(time.Hour)
		run.stop(t, stopped, StopChecks)
		indexPath := run.runs.runIndexPath()
		if earlier {
			old, err := json.Marshal(map[string]any{
				"version": runIndexVersion - 1,
				"runs":    map[string]any{run.state.RunID: map[string]any{"item": run.state.WorkItemID, "status": string(run.state.Status)}},
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(indexPath, old, 0o600); err != nil {
				t.Fatal(err)
			}
		} else if err := os.Remove(indexPath); err != nil {
			t.Fatal(err)
		}
		listed := run.list(t, stopped.Add(time.Hour))
		if stops := stopsOf(listed, run.state.RunID); len(listed) != 1 || len(stops) != 1 {
			t.Fatalf("earlier format %t: listed = %+v, want the run's stop", earlier, listed)
		}
		if entry, _ := indexEntryOf(t, run.runs, run.state.RunID); !entry.ListedStops {
			t.Fatalf("earlier format %t: the rebuilt index entry = %+v, want it named for a listed stop", earlier, entry)
		}
	}
}

// A run the index names for a marked stop whose record will not read, and no
// line names, is listed as unreadable rather than dropped: while the index
// still holds its entry, and once a rebuild holds the record as unreadable.
func TestAnUnreadableRunNamedByTheFieldIsListedUnreadable(t *testing.T) {
	t.Parallel()
	for _, rebuilt := range []bool{false, true} {
		run := newListedRun(t)
		stopped := run.state.StartedAt.Add(time.Hour)
		run.stop(t, stopped, StopChecks)
		path, err := run.runs.statePath(run.state.RunID)
		if err != nil {
			t.Fatal(err)
		}
		encoded, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var record map[string]any
		if err := json.Unmarshal(encoded, &record); err != nil {
			t.Fatal(err)
		}
		record["product_id"] = ""
		if encoded, err = json.Marshal(record); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, encoded, 0o600); err != nil {
			t.Fatal(err)
		}
		if rebuilt {
			if err := run.runs.RebuildRunIndex(); err != nil {
				t.Fatalf("RebuildRunIndex() error = %v", err)
			}
		}
		listed := run.list(t, stopped.Add(time.Hour))
		stops := stopsOf(listed, run.state.RunID)
		if len(listed) != 1 || len(stops) != 1 || !strings.Contains(stops[0].RunUnreadable, run.state.RunID) ||
			stops[0].WorkItemID != run.state.WorkItemID || stops[0].Validate() != nil {
			t.Fatalf("rebuilt %t: listed = %+v (valid: %v), want one valid entry saying the run's record could not be read", rebuilt, listed, stops[0].Validate())
		}
	}
}

// removed records the run's branch and worktree as removed, so its stops say
// the change was not kept.
func removed(state *State) {
	state.BranchRemoved, state.WorktreeRemoved, state.PreservedWorkRef = true, true, ""
}

// nothingMade records a run that made no branch or worktree, so its stops say
// nothing was kept.
func nothingMade(state *State) {
	state.Branch, state.WorktreePath, state.BaseCommit, state.HarnessCommit, state.PreservedWorkRef = "", "", "", "", ""
}

// markedAs is the mark the store gives the stop a record about to be written
// makes, appended where the store appends it.
func markedAs(t *testing.T, state State) bool {
	t.Helper()
	stopped := state.withStopRecorded(stopHistory{})
	if len(stopped.Stops) != 1 {
		t.Fatalf("stops = %+v, want the one stop the record makes", stopped.Stops)
	}
	if stopped.Stops[0].Listed != state.StopGoesOnTheList(stopped.Stops[0].Kept) {
		t.Fatal("the mark is not the one rule's answer with the stop's own reading of what is kept")
	}
	return stopped.Stops[0].Listed
}

// Only a stop the development manager has to decide is marked: a document run
// not handed over, a run bringing in an outside file, and an end with no blocker
// that neither died, nor stopped at its checks, nor was cancelled holding its
// item, carry none; a run that died in its own process, stopped unfinished at
// its checks, or was cancelled holding its item is marked when its stop says the
// change is kept and not when it says the change was removed.
func TestOnlyAStopToDecideIsMarked(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	base := func() State {
		state := testState(t, StatusRunning)
		state.Phase = PhaseDeveloping
		state.Branch = "yoyodyne/task/marked"
		state.WorktreePath = "/state/worktrees/marked"
		state.HarnessCommit = strings.Repeat("c", 40)
		claimed := state.StartedAt
		state.WorkItemClaimedAt = &claimed
		return state
	}
	ended := func(status Status, class StopClass, adjust func(*State)) State {
		state := base()
		state.Status, state.StopClass, state.UpdatedAt, state.CompletedAt = status, class, at, &at
		if adjust != nil {
			adjust(&state)
		}
		return state
	}
	blocked := func(state *State) { state.Blocker = "Yoyodyne stopped this item: checks" }
	died := func(state *State) { state.Failure = "the developer's process exited" }
	atChecks := func(state *State) {
		state.Phase = PhaseChecking
		state.CheckStage = &CheckStage{StoppedAtBound: true}
	}
	for name, test := range map[string]struct {
		state State
		want  bool
	}{
		"a stop carrying a blocker": {ended(StatusFailed, StopChecks, blocked), true},
		"a document run not handed over": {ended(StatusFailed, StopChecks, func(s *State) {
			blocked(s)
			s.Document = &DocumentPublication{}
		}), false},
		"a document run handed over": {ended(StatusFailed, StopChecks, func(s *State) {
			blocked(s)
			s.Document = &DocumentPublication{}
			s.DocumentRetry = &DocumentRetry{HandedOver: true}
		}), true},
		"a run bringing in an outside file": {ended(StatusFailed, StopChecks, func(s *State) {
			blocked(s)
			s.OutsideFile = &OutsideFileLanding{}
		}), false},
		"a time limit with nothing kept and no blocker": {ended(StatusTimedOut, StopProviderBudget, removed), false},
		"a time limit, kept, with no blocker":           {ended(StatusTimedOut, StopProviderBudget, nil), false},
		"a run that died, kept":                         {ended(StatusFailed, StopHarness, died), true},
		"a run that died, removed": {ended(StatusFailed, StopHarness, func(s *State) {
			died(s)
			removed(s)
		}), false},
		"a stop at the checks' limit, kept": {ended(StatusTimedOut, StopCheckTimeout, atChecks), true},
		"a stop at the checks' limit, removed": {ended(StatusTimedOut, StopCheckTimeout, func(s *State) {
			atChecks(s)
			removed(s)
		}), false},
		"cancelled holding its item, kept":    {ended(StatusCancelled, StopCancelled, nil), true},
		"cancelled holding its item, removed": {ended(StatusCancelled, StopCancelled, removed), false},
		"cancelled by her own stop":           {ended(StatusCancelled, StopManager, nil), false},
	} {
		if got := markedAs(t, test.state); got != test.want {
			t.Errorf("%s: marked %t, want %t", name, got, test.want)
		}
	}
}

// A stop nobody has to decide carries no mark, so with no line its run is
// neither named by the index field nor listed.
func TestAnUnmarkedStopWithNoLineIsNotListed(t *testing.T) {
	t.Parallel()
	for name, end := range map[string]func(*State){
		"a time limit with nothing kept": func(s *State) {
			s.Status, s.StopClass, s.Blocker = StatusTimedOut, StopProviderBudget, ""
			nothingMade(s)
		},
		// It took its item first: one that died before taking it is always marked
		// (TestAnEscalationOrAStartFailureIsMarkedWhateverWasKept).
		"a run that died with nothing kept": func(s *State) {
			claimed := s.StartedAt
			s.Blocker, s.Failure, s.WorkItemClaimedAt = "", "the developer's process exited", &claimed
			nothingMade(s)
		},
	} {
		run := newListedRun(t)
		at := run.state.StartedAt.Add(time.Hour)
		stopped := stopAt(run.state, at, StopHarness)
		end(&stopped)
		if err := run.runs.Save(stopped); err != nil {
			t.Fatalf("%s: Save() error = %v", name, err)
		}
		run.state = reload(t, run.runs, run.state.RunID)
		if len(run.state.Stops) != 1 || run.state.Stops[0].Listed {
			t.Fatalf("%s: stops = %+v, want one stop carrying no mark", name, run.state.Stops)
		}
		if entry, _ := indexEntryOf(t, run.runs, run.state.RunID); entry.ListedStops {
			t.Fatalf("%s: index entry = %+v, want it not named for a listed stop", name, entry)
		}
		if listed := run.list(t, at.Add(time.Hour)); len(listed) != 0 {
			t.Fatalf("%s: listed = %+v, want nothing", name, listed)
		}
	}
}

// A run found by its marked stop that also has a merge queue set-aside line is
// listed twice: the stop from its record and the set-aside as its own entry,
// neither folded into the other.
func TestAMarkedStopAndASetAsideOfOneRunAreListedApart(t *testing.T) {
	t.Parallel()
	run := newListedRun(t)
	stopped := run.state.StartedAt.Add(time.Hour)
	run.stop(t, stopped, StopChecks)
	aside := testDocketEntry(run.state.RunID, run.state.WorkItemID)
	aside.WorkItemTitle = listedRunTitle
	aside.RecordedAt = stopped.Add(time.Hour)
	aside.SetAside = &triage.QueueSetAside{TargetBranch: "main", Order: 1, EntryID: "mqe-listed", By: "the development manager", At: aside.RecordedAt}
	if _, err := run.docket.RecordOnce(aside); err != nil {
		t.Fatalf("RecordOnce() of the set-aside error = %v", err)
	}
	listed := run.list(t, stopped.Add(2*time.Hour))
	var stops, asides int
	for _, entry := range listed {
		switch {
		case entry.RunID != run.state.RunID:
		case entry.SetAside != nil:
			asides++
		case entry.Stop != nil && entry.Stop.StoppedAt.Equal(stopped):
			stops++
		}
	}
	if len(listed) != 2 || stops != 1 || asides != 1 {
		t.Fatalf("listed = %+v, want the marked stop and the set-aside as two entries", listed)
	}
}
