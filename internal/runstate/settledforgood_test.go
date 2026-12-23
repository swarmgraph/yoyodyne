package runstate

// The run index stops naming a run for its marked stops once every stop the
// listing would list from its record is settled for good, and keeps naming one
// whose latest decision is a wait, or that the harness took on
// (docs/designs/stopped-runs-decisions.md, section 6).

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// closeByHarness records a closure of the harness's own on the run's latest
// stop, as the docket's Close records one for an entry about that stop.
func closeByHarness(t *testing.T, run *listedRun, decision string, at time.Time) {
	t.Helper()
	stop, _ := run.state.LatestStop()
	if _, written, err := run.runs.RecordHarnessClosure(context.Background(), HarnessStopClosure{
		RunID: run.state.RunID, Attempt: stop.Attempt, StoppedAt: stop.StoppedAt,
		Decision: decision, Reason: "the harness closed it", DecidedBy: "the harness", At: at,
	}); err != nil || !written {
		t.Fatalf("RecordHarnessClosure(%s) = %t, %v; want it recorded", decision, written, err)
	}
	run.state = reload(t, run.runs, run.state.RunID)
}

// readForTheDocket reports whether the listing's own choice of runs from the
// index reads the run.
func readForTheDocket(t *testing.T, run *listedRun) bool {
	t.Helper()
	states, unreadable, err := run.runs.runsForTheDocket()
	if err != nil || len(unreadable) != 0 {
		t.Fatalf("runsForTheDocket() = %d unreadable, %v", len(unreadable), err)
	}
	for _, state := range states {
		if state.RunID == run.state.RunID {
			return true
		}
	}
	return false
}

func entriesOfRun(listed []triage.Entry, runID string) []triage.Entry {
	var found []triage.Entry
	for _, entry := range listed {
		if entry.RunID == runID {
			found = append(found, entry)
		}
	}
	return found
}

// A run whose only marked stop carries a closure by the harness that ends it
// leaves the index field, is not read by the listing, and is listed nowhere;
// a rebuild from the records works it out the same way.
func TestARunSettledForGoodLeavesTheIndex(t *testing.T) {
	t.Parallel()
	for _, decision := range []string{triage.ItemClosedDecision, triage.SettledDecision} {
		t.Run(decision, func(t *testing.T) {
			t.Parallel()
			run, stoppedAt := stoppedListedRun(t)
			if entry, _ := indexEntryOf(t, run.runs, run.state.RunID); !entry.ListedStops || !readForTheDocket(t, run) {
				t.Fatalf("index entry before the closure = %+v, want the run named and read", entry)
			}
			closeByHarness(t, run, decision, stoppedAt.Add(time.Minute))
			if entry, _ := indexEntryOf(t, run.runs, run.state.RunID); entry.ListedStops {
				t.Fatalf("index entry after the %q closure = %+v, want the run no longer named", decision, entry)
			}
			if readForTheDocket(t, run) {
				t.Fatalf("the listing still reads run %s, settled for good", run.state.RunID)
			}
			if listed := entriesOfRun(run.list(t, stoppedAt.Add(time.Hour)), run.state.RunID); len(listed) != 0 {
				t.Fatalf("listed %+v, want nothing for a run settled for good", listed)
			}
			if err := run.runs.RebuildRunIndex(); err != nil {
				t.Fatalf("RebuildRunIndex() error = %v", err)
			}
			if entry, _ := indexEntryOf(t, run.runs, run.state.RunID); entry.ListedStops {
				t.Fatalf("rebuilt index entry = %+v, want the run no longer named", entry)
			}
		})
	}
}

// An index in the format before the narrowing names every run that ever kept a
// marked stop, so it is rebuilt rather than trusted, and the rebuilt one no
// longer names a run settled for good.
func TestAnIndexFromBeforeTheNarrowingIsRebuilt(t *testing.T) {
	t.Parallel()
	run, stoppedAt := stoppedListedRun(t)
	closeByHarness(t, run, triage.ItemClosedDecision, stoppedAt.Add(time.Minute))
	index, _, err := run.runs.readRunIndex()
	if err != nil {
		t.Fatal(err)
	}
	old := index.Runs[run.state.RunID]
	old.ListedStops = true
	index.Runs[run.state.RunID] = old
	index.Version = 16
	encoded, err := json.Marshal(index)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(run.runs.runIndexPath(), encoded, 0o600); err != nil {
		t.Fatal(err)
	}
	if readForTheDocket(t, run) {
		t.Fatalf("the listing read run %s through an index of the earlier format", run.state.RunID)
	}
	if entry, _ := indexEntryOf(t, run.runs, run.state.RunID); entry.ListedStops {
		t.Fatalf("index entry after the rebuild = %+v, want the run no longer named", entry)
	}
}

// A run whose latest decision is a wait stays named and listed, since the wait
// lapses or ends when its work lands; so does a run the harness took on, whose
// later steps still find it through the listing.
func TestAWaitOrTheHarnessTakingTheRunOnKeepsItNamed(t *testing.T) {
	t.Parallel()
	t.Run("wait", func(t *testing.T) {
		t.Parallel()
		run, stoppedAt := stoppedListedRun(t)
		recordFull(t, run, StopDecisionRecord{
			StopDecisionRequest: StopDecisionRequest{Decision: TriageDecisionWait},
			Reason:              "the fix it needs is in another item",
			WaitsOn:             "yoyodyne-other",
			At:                  stoppedAt.Add(time.Minute),
		})
		if entry, _ := indexEntryOf(t, run.runs, run.state.RunID); !entry.ListedStops || !readForTheDocket(t, run) {
			t.Fatalf("index entry after a wait = %+v, want the run still named and read", entry)
		}
		if listed := entriesOfRun(run.list(t, stoppedAt.Add(time.Hour)), run.state.RunID); len(listed) == 0 {
			t.Fatal("a run whose latest decision is a wait is not listed")
		}
	})
	for _, decision := range []string{triage.ContinuedStallDecision, triage.ContinuedChecksDecision, triage.ResumedDecision} {
		t.Run(decision, func(t *testing.T) {
			t.Parallel()
			run, stoppedAt := stoppedListedRun(t)
			closeByHarness(t, run, decision, stoppedAt.Add(time.Minute))
			if entry, _ := indexEntryOf(t, run.runs, run.state.RunID); !entry.ListedStops || !readForTheDocket(t, run) {
				t.Fatalf("index entry after the %q closure = %+v, want the run still named and read", decision, entry)
			}
		})
	}
}

// A run settled for good is named again by its next stop, and the earlier
// stop's closure settles nothing of the later one.
func TestALaterStopNamesASettledRunAgain(t *testing.T) {
	t.Parallel()
	run, stoppedAt := stoppedListedRun(t)
	closeByHarness(t, run, triage.ItemClosedDecision, stoppedAt.Add(time.Minute))
	run.resume(t)
	run.stop(t, stoppedAt.Add(2*time.Hour), StopChecks)
	if entry, _ := indexEntryOf(t, run.runs, run.state.RunID); !entry.ListedStops || !readForTheDocket(t, run) {
		t.Fatalf("index entry after a later stop = %+v, want the run named again", entry)
	}
}

// Continuing after a stall ends a stop for good only where it is the stop an
// earlier build left on a run the harness had already continued; the same word
// on the stall itself is the harness taking the work on.
func TestTheStallWordEndsOnlyTheStopLeftByAContinuation(t *testing.T) {
	t.Parallel()
	stalledAt := time.Date(2026, 9, 1, 10, 0, 0, 0, time.UTC)
	continuedAt, finishedAt := stalledAt.Add(10*time.Minute), stalledAt.Add(time.Hour)
	stall := RunStop{Attempt: 0, StoppedAt: stalledAt, Reason: StopProviderIdle, Listed: true}
	left := RunStop{Attempt: 0, StoppedAt: finishedAt, Reason: StopProviderIdle, Listed: true}
	state := State{
		Status: StatusSucceeded, StopClass: StopProviderIdle, CompletedAt: &finishedAt, ReviewDecision: ReviewApprove,
		Stops:               []RunStop{stall, left},
		RepairContinuations: []RepairContinuation{{ByHarness: true, Stall: true, ContinuedAt: continuedAt}},
		StopDecisions: []RecordedStopDecision{
			{Stop: StopBinding{StoppedAt: stalledAt}, Decision: triage.ContinuedStallDecision, Harness: true, DecidedAt: continuedAt},
			{Stop: StopBinding{StoppedAt: finishedAt}, Decision: triage.ContinuedStallDecision, Harness: true, DecidedAt: finishedAt.Add(time.Minute)},
		},
	}
	if _, _, found := state.StopLeftByStallContinuation(); !found {
		t.Fatal("the fixture is not a stop left by a stall continuation")
	}
	if !state.stopSettledForGood(left) {
		t.Fatal("the stop left by the continuation, closed by the harness, is not settled for good")
	}
	if state.stopSettledForGood(stall) || !state.keepsUnsettledListedStop() {
		t.Fatal("the stall the harness continued counts as settled for good, but continuing takes the work on")
	}
}
