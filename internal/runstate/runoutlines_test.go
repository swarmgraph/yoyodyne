package runstate

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

// The outlines say from the index alone which runs landed and when, the most
// recently started run first, and name a record that will not read.
func TestTheRunOutlinesSayWhatLandedWithoutReadingARecord(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	merged := createRun(t, store, "yoyodyne-merged", StatusSucceeded)
	stopped := createRun(t, store, "yoyodyne-stopped", StatusFailed)
	merged.PullRequest = &PullRequest{Merged: true, Number: 7}
	if err := store.writeIndexed(merged, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	// With the ended records' contents gone, only the index can answer.
	for _, run := range []State{merged, stopped} {
		path, err := store.statePath(run.RunID)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	outlined := func() map[string]RunOutline {
		t.Helper()
		outlines, err := store.RunOutlines()
		if err != nil || len(outlines) != 2 {
			t.Fatalf("RunOutlines() = %+v, %v; want both runs", outlines, err)
		}
		if startedBefore(&State{RunID: outlines[0].RunID, StartedAt: outlines[0].StartedAt}, &State{RunID: outlines[1].RunID, StartedAt: outlines[1].StartedAt}) {
			t.Errorf("RunOutlines() = %+v, want the most recently started first", outlines)
		}
		byRun := map[string]RunOutline{}
		for _, outline := range outlines {
			byRun[outline.RunID] = outline
		}
		return byRun
	}
	found := outlined()
	if landed := found[merged.RunID]; !landed.Landed || !landed.LandedAt.Equal(*merged.CompletedAt) || landed.WorkItemID != "yoyodyne-merged" {
		t.Errorf("the merged run's outline = %+v", landed)
	}
	if left := found[stopped.RunID]; left.Landed || left.Unreadable != "" {
		t.Errorf("the stopped run's outline = %+v", left)
	}

	if err := store.RebuildRunIndex(); err != nil {
		t.Fatal(err)
	}
	if left := outlined()[stopped.RunID]; left.Unreadable == "" {
		t.Errorf("a record that will not read is outlined as %+v, want the reason", left)
	}
}

// An index written before it held landings is rebuilt, so what landed before
// then is not shown as never merged.
func TestAnIndexBeforeLandingsIsRebuiltFromTheRecords(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	run := createRun(t, store, "yoyodyne-merged", StatusSucceeded)
	encoded, err := json.Marshal(map[string]any{"version": runIndexVersion - 1, "runs": map[string]any{run.RunID: map[string]any{"item": "yoyodyne-earlier", "status": run.Status}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store.runIndexPath(), encoded, 0o600); err != nil {
		t.Fatal(err)
	}
	if outlines, err := store.RunOutlines(); err != nil || len(outlines) != 1 || outlines[0].WorkItemID != "yoyodyne-merged" {
		t.Fatalf("RunOutlines() = %+v, %v; want the index rebuilt from the record", outlines, err)
	}
}

func TestARecordedLandingGivesItsTimeOnlyWhereTheRecordDoes(t *testing.T) {
	t.Parallel()

	ended, byHand := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC), time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	for name, test := range map[string]struct {
		run    State
		at     time.Time
		landed bool
	}{
		"a person merged it":          {State{PersonMerge: &PersonMerge{MergedAt: &byHand}, CompletedAt: &ended}, byHand, true},
		"its pull request merged":     {State{PullRequest: &PullRequest{Merged: true}, CompletedAt: &ended}, ended, true},
		"it merged after the run":     {State{PullRequest: &PullRequest{Merged: true, QueuedAt: &ended}, CompletedAt: &ended}, time.Time{}, true},
		"it integrated directly":      {State{Status: StatusSucceeded, Integration: &Integration{TargetBranch: "main"}, CompletedAt: &ended}, ended, true},
		"it is waiting for its merge": {State{Status: StatusSucceeded, PullRequest: &PullRequest{}, CompletedAt: &ended}, time.Time{}, false},
	} {
		if at, landed := test.run.RecordedLanding(); landed != test.landed || !at.Equal(test.at) {
			t.Errorf("%s: %s, %v; want %s, %v", name, at, landed, test.at, test.landed)
		}
	}
}
