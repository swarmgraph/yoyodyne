package orchestrator

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// continuedStallRun writes, through the run store, a run that stalled, was put
// on the docket, and was continued by the harness as builds before the stop
// reason was cleared continued one: the continued run still names the stall's
// reason. It returns the run as it stands after the continuation.
func continuedStallRun(t *testing.T, runs *runstate.Store, docketer Docketer, runID, workItemID string, stalledAt time.Time) runstate.State {
	t.Helper()
	running := stoppedState()
	running.RunID = runID
	running.WorkItemID = workItemID
	running.Status = runstate.StatusRunning
	running.Phase = runstate.PhaseDeveloping
	running.StartedAt = stalledAt.Add(-time.Hour)
	running.UpdatedAt = running.StartedAt
	running.CompletedAt = nil
	running.Blocker = ""
	running.CheckFailure = nil
	running.ReviewSummary = ""
	running.ReviewFindings = 0
	running.ReviewFindingDetails = nil
	running.ReviewRounds = 0
	running.RepairAttempts = 0
	running.ProviderSessionID = "developer-session-1"
	if err := runs.Create(running); err != nil {
		t.Fatalf("Create(%s) error = %v", runID, err)
	}
	stalled := running
	stalled.Status = runstate.StatusFailed
	stalled.StopClass = runstate.StopProviderIdle
	stalled.Failure = "reconciled after an interrupted run: the AI session produced no output for longer than the harness allows"
	stalled.Blocker = "The AI session produced no output for longer than the harness allows."
	stalled.UpdatedAt = stalledAt
	stalled.CompletedAt = &stalledAt
	if err := runs.Save(stalled); err != nil {
		t.Fatalf("Save(stalled %s) error = %v", runID, err)
	}
	// The stall is listed from the run's record; no line is written for it.
	if took, err := docketer.RecordStoppedRun(stalled); err != nil || took {
		t.Fatalf("RecordStoppedRun(%s) = %t, %v; want no line written", runID, took, err)
	}
	continuedAt := stalledAt.Add(10 * time.Minute)
	entries, err := docketer.Docket.List()
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	var stallEntry triage.Entry
	for _, entry := range entries {
		if entry.RunID == runID && entry.Class == triage.ClassStoppedRun {
			stallEntry = entry
		}
	}
	if _, err := docketer.Docket.Close(triage.Closure{
		SchemaVersion: triage.ClosureSchemaVersion,
		Key:           stallEntry.Key,
		ProductID:     stallEntry.ProductID,
		RunID:         runID,
		WorkItemID:    workItemID,
		Decision:      triage.ContinuedStallDecision,
		Reason:        "the harness continued the run after its stall",
		DecidedBy:     "the harness, continuing a run whose AI session it stopped for going silent",
		ClosedAt:      continuedAt,
	}); err != nil {
		t.Fatalf("Close(stall of %s) error = %v", runID, err)
	}
	// The harness's closure is written on the run's own record, so the record is
	// read again before it is saved.
	stalled = reloadRun(t, runs, runID)
	if decided, found := stalled.StopDecisionOf(stalled.Stops[len(stalled.Stops)-1]); !found || !decided.Harness || decided.Decision != triage.ContinuedStallDecision {
		t.Fatalf("stall of %s decisions = %+v, want the harness's closure on its record", runID, stalled.StopDecisions)
	}
	// An older build's continuation: the failure and blocker go, the reason stays.
	continued := stalled
	continued.RepairContinuations = []runstate.RepairContinuation{{
		Reason: "Continued after a stall", ContinuedAt: continuedAt, SupersededBlocker: stalled.Blocker, Stall: true, ByHarness: true,
	}}
	continued.Status = runstate.StatusRunning
	continued.Failure = ""
	continued.Blocker = ""
	continued.CompletedAt = nil
	continued.UpdatedAt = continuedAt
	if err := runs.ReserveLive(context.Background(), continued, 4); err != nil {
		t.Fatalf("ReserveLive(continued %s) error = %v", runID, err)
	}
	return reloadRun(t, runs, runID)
}

func reloadRun(t *testing.T, runs *runstate.Store, runID string) runstate.State {
	t.Helper()
	state, err := runs.Read(runID)
	if err != nil {
		t.Fatalf("Read(%s) error = %v", runID, err)
	}
	return state
}

// openStopsOf is the stopped-run entries of one run the docket lists with no
// decision holding over them.
func openStopsOf(t *testing.T, docket Docket, runID string, now time.Time) []triage.Entry {
	t.Helper()
	entries, err := docket.List()
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	var open []triage.Entry
	for _, entry := range entries {
		if entry.RunID == runID && entry.Class == triage.ClassStoppedRun && (entry.Closed == nil || !entry.Closed.Holds(now)) {
			open = append(open, entry)
		}
	}
	return open
}

// A run the harness continued after a stall, which then landed, kept the
// stall's reason under an older build and so was recorded as stopped again at
// the moment it landed, and that stop is listed open. Building the docket
// settles it as answered by the continuation, saying why; a run whose latest
// stop is a genuine second stall is left open; and building again changes
// nothing.
func TestAStopLeftByAStallTheHarnessContinuedIsSettledOnce(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	runs, err := runstate.NewStore(root, "yoyodyne")
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	docket, err := runstate.NewDocketStore(root, "yoyodyne")
	if err != nil {
		t.Fatalf("NewDocketStore() error = %v", err)
	}
	const (
		landedRun   = "run-a1111111111111111111111111111111"
		landedItem  = "yoyodyne-ifd.701"
		stalledRun  = "run-b1111111111111111111111111111111"
		stalledItem = "yoyodyne-ifd.702"
	)
	stalledAt := docketedNow.Add(-6 * time.Hour)
	finishedAt := docketedNow.Add(-2 * time.Hour)
	docketer := Docketer{Docket: docket, Runs: recordedRuns{}, Decisions: &recordedDecisions{}, Clock: docketClockAt{at: stalledAt}}

	// The continued run lands, still naming the stall's reason.
	landed := continuedStallRun(t, runs, docketer, landedRun, landedItem, stalledAt)
	landed.Status = runstate.StatusSucceeded
	landed.Phase = runstate.PhaseComplete
	landed.ReviewDecision = runstate.ReviewApprove
	landed.ReviewSessionID = "review-session-1"
	landed.ProviderModel = "developer-model"
	landed.ReviewModel = "reviewer-model"
	landed.WorktreeRemoved = true
	landed.BranchRemoved = true
	landed.Integration = &runstate.Integration{
		TargetBranch:         "main",
		SourceCommit:         strings.Repeat("c", 40),
		TargetCommit:         strings.Repeat("c", 40),
		PreviousTargetCommit: strings.Repeat("a", 40),
	}
	landed.UpdatedAt = finishedAt
	landed.CompletedAt = &finishedAt
	if err := runs.Save(landed); err != nil {
		t.Fatalf("Save(landed) error = %v", err)
	}
	landed = reloadRun(t, runs, landedRun)
	if stop, _, left := landed.StopLeftByStallContinuation(); !left || !stop.StoppedAt.Equal(finishedAt) || stop.Reason != runstate.StopProviderIdle {
		t.Fatalf("landed run stops = %+v, want its landing recorded as a stop under the stall's reason", landed.Stops)
	}

	// The other continued run stalls a second time: a genuine stop.
	second := continuedStallRun(t, runs, docketer, stalledRun, stalledItem, stalledAt)
	second.Status = runstate.StatusFailed
	second.Blocker = "The AI session produced no output again after the harness continued it."
	second.Failure = second.Blocker
	second.UpdatedAt = finishedAt
	second.CompletedAt = &finishedAt
	if err := runs.Save(second); err != nil {
		t.Fatalf("Save(second stall) error = %v", err)
	}
	second = reloadRun(t, runs, stalledRun)
	if _, _, left := second.StopLeftByStallContinuation(); left {
		t.Fatalf("second stall stops = %+v, want a genuine stop", second.Stops)
	}

	if open := openStopsOf(t, docket, landedRun, docketedNow); len(open) != 1 || !open[0].Stop.StoppedAt.Equal(finishedAt) {
		t.Fatalf("open entries of the landed run = %+v, want its landing listed open as a stop", open)
	}
	if open := openStopsOf(t, docket, stalledRun, docketedNow); len(open) != 1 {
		t.Fatalf("open entries of the twice-stalled run = %+v, want its second stall open", open)
	}

	recorded := []runstate.State{landed, second}
	closed, err := docketer.settleStopsLeftByStallContinuation(recorded, docketedNow)
	if err != nil || closed != 1 {
		t.Fatalf("settle = %d, %v; want the landed run's false stop closed", closed, err)
	}
	if open := openStopsOf(t, docket, landedRun, docketedNow); len(open) != 0 {
		t.Fatalf("open entries of the landed run after settling = %+v, want none", open)
	}
	entries, err := docket.List()
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	settled := false
	for _, entry := range entries {
		if entry.RunID != landedRun || entry.Stop == nil || !entry.Stop.StoppedAt.Equal(finishedAt) {
			continue
		}
		settled = entry.Closed != nil && entry.Closed.Decision == triage.ContinuedStallDecision &&
			strings.Contains(entry.Closed.Reason, "did not stop") && strings.Contains(entry.Closed.Reason, "landed on main") &&
			strings.Contains(entry.Closed.Reason, string(runstate.StopProviderIdle))
		if !settled {
			t.Fatalf("landed run's false stop = %+v, want it closed as answered by the continuation, saying why", entry.Closed)
		}
	}
	if !settled {
		t.Fatal("the landed run's false stop is no longer listed; want it listed closed")
	}
	if open := openStopsOf(t, docket, stalledRun, docketedNow); len(open) != 1 {
		t.Fatalf("open entries of the twice-stalled run after settling = %+v, want its second stall still open", open)
	}

	// The settling closure is on the landed run's own record, and nothing is
	// written to the decision log.
	if _, err := os.Stat(docket.ClosurePath()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the decision log = %v, want none written: every closure here is the harness's own on a run record", err)
	}
	before := reloadRun(t, runs, landedRun).StopDecisions
	again, err := docketer.settleStopsLeftByStallContinuation(recorded, docketedNow.Add(time.Hour))
	if err != nil || again != 0 {
		t.Fatalf("second settle = %d, %v; want nothing changed", again, err)
	}
	if after := reloadRun(t, runs, landedRun).StopDecisions; len(after) != len(before) {
		t.Fatalf("the landed run's decisions changed on the second settle:\n%+v\nthen\n%+v", before, after)
	}
}
