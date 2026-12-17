package orchestrator

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// maintenanceRuns is the run store as the count reads it: one finished run
// that is outstanding on every pass, whose settlement must not be tried while
// it is put off.
type maintenanceRuns struct {
	ReconcileStore
	run     runstate.State
	adopted int
}

func (m *maintenanceRuns) Outstanding() ([]runstate.State, error) {
	return []runstate.State{m.run}, nil
}

func (m *maintenanceRuns) AdoptRun(context.Context, string) (runstate.State, *runstate.Lease, error) {
	m.adopted++
	return runstate.State{}, nil, runstate.ErrRunHeld
}

func (m *maintenanceRuns) Read(string) (runstate.State, error) { return m.run, nil }

// maintenanceWorktrees stands in for the repository; nothing here reaches it.
type maintenanceWorktrees struct{ ReconcileWorktrees }

type maintenanceTracker struct {
	WorkTracker
	notes []string
}

func (m *maintenanceTracker) RecordOutcome(_ context.Context, id, notes string) (beads.WorkItem, error) {
	m.notes = append(m.notes, id+": "+notes)
	return beads.WorkItem{ID: id}, nil
}

type maintenanceReports struct{ filed []report.Report }

func (m *maintenanceReports) Append(reported report.Report) error {
	m.filed = append(m.filed, reported)
	return nil
}

// A clean-up that fails the same way on three passes in a row is handed to the
// development manager in one warning report, and from the fourth pass is not
// tried at all until a day has passed: the sweep never takes its run's lease.
// A day later it is tried again, another failure the same way files nothing
// new, and a success clears it and tells its item.
func TestACleanUpFailingTheSameWayIsHandedOnAndNotTriedEveryPass(t *testing.T) {
	t.Parallel()
	store, err := runstate.NewMaintenanceTaskStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	runs := &maintenanceRuns{run: runstate.State{RunID: "run-0123abcd", WorkItemID: "yoyodyne-ifd.430.72", Status: runstate.StatusFailed,
		ReconcileFindings: []runstate.ReconcileFinding{{Step: runstate.ReconcileRun, Problem: "move the worktree failed"}}}}
	tracker := &maintenanceTracker{}
	reports := &maintenanceReports{}
	start := time.Date(2026, 12, 2, 20, 0, 0, 0, time.UTC)
	pass := func(at time.Time, problem string, sweep bool) (MaintenanceTaskPass, []Reconciliation) {
		t.Helper()
		reconciler := Reconciler{
			Tracker: tracker, Store: runs, Worktrees: maintenanceWorktrees{}, Clock: fixedClock{at: at},
			MaintenanceTasks: &MaintenanceTasks{Record: store, Reports: reports, Build: "0364141b2c3d", Attribution: report.Attribution{ProductID: "yoyodyne", RepositoryID: "yoyodyne"}},
		}
		reconciler.BeginMaintenanceTasks(context.Background())
		var results []Reconciliation
		if sweep {
			results, err = reconciler.Reconcile(context.Background())
			if err != nil {
				t.Fatal(err)
			}
		}
		if reconciler.putOff(runs.run.RunID, runstate.ReconcileRun) == "" {
			reconciler.noteTry(runs.run.RunID, runs.run.WorkItemID, runstate.ReconcileRun, problem)
		}
		return reconciler.FinishMaintenanceTasks(context.Background()), results
	}
	// The process number differs on every pass; the failure is the same.
	for index, pid := range []string{"61855", "70210", "71002"} {
		result, _ := pass(start.Add(time.Duration(index)*time.Hour), "move the worktree failed: pid "+pid+" holds it", false)
		if result.Problem != "" {
			t.Fatalf("pass %d: %s", index+1, result.Problem)
		}
		if want := index == 2; (len(result.HandedOn) == 1) != want || (len(reports.filed) == 1) != want {
			t.Fatalf("pass %d handed on %v with %d reports, want a hand-off only on the third", index+1, result.HandedOn, len(reports.filed))
		}
	}
	filed := reports.filed[0]
	if filed.For != domain.RoleDevelopmentManager || filed.Severity != report.SeverityWarning || filed.RunID != runs.run.RunID ||
		!strings.Contains(filed.Message, "3 passes in a row") || !strings.Contains(filed.Message, "once a day") {
		t.Fatalf("the hand-off = %+v, want one warning to the development manager naming the run, the count, and the daily try", filed)
	}

	result, results := pass(start.Add(3*time.Hour), "", true)
	if runs.adopted != 0 || len(results) != 1 || results[0].Action != ActionPutOff || !strings.Contains(results[0].Detail, filed.ID) {
		t.Fatalf("the fourth pass adopted the run %d times and settled %+v, want it put off naming the report", runs.adopted, results)
	}
	if len(result.PutOff) != 1 || len(reports.filed) != 1 {
		t.Fatalf("the fourth pass = %+v with %d reports, want it put off and nothing new filed", result, len(reports.filed))
	}

	result, _ = pass(start.Add(2*time.Hour+runstate.MaintenanceTaskRetryEvery), "move the worktree failed: pid 80001 holds it", false)
	if len(result.PutOff) != 0 || len(result.HandedOn) != 0 || len(reports.filed) != 1 || result.Failing != 1 {
		t.Fatalf("the daily try = %+v with %d reports, want it tried and nothing new filed", result, len(reports.filed))
	}

	result, _ = pass(start.Add(3*time.Hour+runstate.MaintenanceTaskRetryEvery), "", false)
	if len(result.Cleared) != 0 {
		t.Fatalf("a clean-up tried within a day of its last try was tried again: %+v", result)
	}
	runs.run.Status = runstate.StatusCancelled
	result, _ = pass(start.Add(4*time.Hour+runstate.MaintenanceTaskRetryEvery), "", false)
	if len(result.Cleared) != 1 || result.Failing != 0 || len(tracker.notes) != 1 || !strings.Contains(tracker.notes[0], "no longer fails") {
		t.Fatalf("the success after the run changed = %+v, notes %v, want it cleared and its item told", result, tracker.notes)
	}
}

// The development manager's two decisions reach the sweep: after
// "retry-cleanup" the next pass tries the clean-up within its day's wait, and
// after "stop-cleanup" no pass tries it again, even a day later. A decision
// recorded while a sweep runs is kept by the count that sweep writes.
func TestTheDevelopmentManagersDecisionsDecideWhetherAHandedOnCleanUpIsTried(t *testing.T) {
	t.Parallel()
	store, err := runstate.NewMaintenanceTaskStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 12, 2, 20, 0, 0, 0, time.UTC)
	var handed runstate.MaintenanceTasks
	for range runstate.MaintenanceTaskPassesBeforeHandOff {
		handed.Failed("run-0123abcd", "yoyodyne-ifd.430.72", runstate.ReconcileRun, "move the worktree failed", runstate.MaintenanceTaskSeen{}, start)
	}
	handed.HandOff("run-0123abcd", runstate.ReconcileRun, "report-0123456789", start)
	if err := store.Write(handed); err != nil {
		t.Fatal(err)
	}
	runs := &maintenanceRuns{run: runstate.State{RunID: "run-0123abcd", WorkItemID: "yoyodyne-ifd.430.72", Status: runstate.StatusFailed,
		ReconcileFindings: []runstate.ReconcileFinding{{Step: runstate.ReconcileRun, Problem: "move the worktree failed"}}}}
	reconcilerAt := func(at time.Time) Reconciler {
		return Reconciler{Tracker: &maintenanceTracker{}, Store: runs, Worktrees: maintenanceWorktrees{}, Clock: fixedClock{at: at},
			MaintenanceTasks: &MaintenanceTasks{Record: store, Reports: &maintenanceReports{}}}
	}
	decide := func(decision string, at time.Time) {
		t.Helper()
		if _, err := store.Decide("run-0123abcd", runstate.MaintenanceTaskDecision{Decision: decision, Reason: "decided", DecidedBy: "the development manager", At: at}); err != nil {
			t.Fatal(err)
		}
	}

	// Asked to try again while a sweep is running: that sweep writes its count,
	// and the decision is still there for the next.
	sweeping := reconcilerAt(start.Add(time.Hour))
	sweeping.BeginMaintenanceTasks(context.Background())
	decide(runstate.MaintenanceDecisionRetry, start.Add(time.Hour))
	if pass := sweeping.FinishMaintenanceTasks(context.Background()); len(pass.PutOff) != 1 || pass.Problem != "" {
		t.Fatalf("the sweep running as she decided = %+v, want it put off", pass)
	}
	next := reconcilerAt(start.Add(2 * time.Hour))
	next.BeginMaintenanceTasks(context.Background())
	if detail := next.putOff("run-0123abcd", runstate.ReconcileRun); detail != "" {
		t.Fatalf("the pass after her retry put it off: %s", detail)
	}
	next.noteTry("run-0123abcd", "yoyodyne-ifd.430.72", runstate.ReconcileRun, "move the worktree failed")
	next.FinishMaintenanceTasks(context.Background())
	after := reconcilerAt(start.Add(3 * time.Hour))
	after.BeginMaintenanceTasks(context.Background())
	if after.putOff("run-0123abcd", runstate.ReconcileRun) == "" {
		t.Fatal("a retry was taken again on the pass after the one it asked for")
	}
	after.FinishMaintenanceTasks(context.Background())

	decide(runstate.MaintenanceDecisionStop, start.Add(4*time.Hour))
	stopped := reconcilerAt(start.Add(5 * 24 * time.Hour))
	stopped.BeginMaintenanceTasks(context.Background())
	results, err := stopped.Reconcile(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if runs.adopted != 0 || len(results) != 1 || results[0].Action != ActionPutOff || !strings.Contains(results[0].Detail, "stopped trying it") {
		t.Fatalf("five days after she stopped it the sweep settled %+v and adopted the run %d times, want it never tried", results, runs.adopted)
	}
	if pass := stopped.FinishMaintenanceTasks(context.Background()); len(pass.Stopped) != 1 || len(pass.PutOff) != 0 {
		t.Fatalf("the stopped clean-up's pass = %+v, want it listed as stopped", pass)
	}
}

// standingRuns is the run store as the count reads every recorded run: the
// runs it holds are what Recorded and Read answer, as they stand when asked.
type standingRuns struct {
	ReconcileStore
	runs []runstate.State
}

func (s *standingRuns) Recorded() ([]runstate.State, error) { return slices.Clone(s.runs), nil }

func (s *standingRuns) Read(runID string) (runstate.State, error) {
	for _, run := range s.runs {
		if run.RunID == runID {
			return run, nil
		}
	}
	return runstate.State{}, os.ErrNotExist
}

func (s *standingRuns) AdoptRun(_ context.Context, runID string) (runstate.State, *runstate.Lease, error) {
	state, err := s.Read(runID)
	return state, nil, err
}

// closedItems lists the given items as the tracker's closed work.
type closedItems struct{ ids []string }

func (c closedItems) List(_ context.Context, status string) ([]beads.WorkItem, error) {
	var items []beads.WorkItem
	if status == "closed" {
		for _, id := range c.ids {
			items = append(items, beads.WorkItem{ID: id, Status: "closed"})
		}
	}
	return items, nil
}

func (closedItems) Show(_ context.Context, id string) (beads.WorkItem, error) {
	return beads.WorkItem{ID: id, Status: "closed"}, nil
}

// standingPass is one maintenance pass in which no step tries any run: only the
// findings' own maintenance, which visits every run holding one, sees them.
func standingPass(t *testing.T, store *runstate.MaintenanceTaskStore, runs *standingRuns, tracker *maintenanceTracker, reports *maintenanceReports, at time.Time) MaintenanceTaskPass {
	t.Helper()
	reconciler := Reconciler{
		Tracker: tracker, Store: runs, Worktrees: maintenanceWorktrees{}, Clock: fixedClock{at: at},
		ClosedListing:    &ClosedListing{Tracker: closedItems{ids: []string{"yoyodyne-ifd.435.10"}}},
		MaintenanceTasks: &MaintenanceTasks{Record: store, Reports: reports, Build: "0364141b2c3d", Attribution: report.Attribution{ProductID: "yoyodyne", RepositoryID: "yoyodyne"}},
	}
	reconciler.BeginMaintenanceTasks(context.Background())
	if _, err := reconciler.maintainReconcileFindings(context.Background()); err != nil {
		t.Fatal(err)
	}
	pass := reconciler.FinishMaintenanceTasks(context.Background())
	if pass.Problem != "" {
		t.Fatalf("the pass at %s: %s", at, pass.Problem)
	}
	return pass
}

// A refusal on an ended run of a closed item that no step of the sweep tries
// any more is counted as it stands: the third pass hands it to the development
// manager in one report naming the run, the item, and the refusal, later passes
// within the day do not count it again, and her "stop-cleanup" is recorded
// saying what it leaves in place, after which no pass counts it. The same
// refusal on an open item's run is never counted, since its item's own
// settlement is still to come.
func TestARefusalNoStepTriesOnAClosedItemIsHandedOnAndStoppedByDecision(t *testing.T) {
	t.Parallel()
	store, err := runstate.NewMaintenanceTaskStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	refusal := "read yoyodyne-ifd.435.10 to learn whether its escalation has ended: bd show failed with status timed_out and exit code -1: "
	runs := &standingRuns{runs: []runstate.State{
		{RunID: "run-07feebbec78b3ecfad49142cfcfc4853", WorkItemID: "yoyodyne-ifd.435.10", Status: runstate.StatusFailed,
			ReconcileFindings: []runstate.ReconcileFinding{{Step: runstate.ReconcileEscalation, Problem: refusal}}},
		{RunID: "run-0123abcd", WorkItemID: "yoyodyne-ifd.430.99", Status: runstate.StatusFailed,
			ReconcileFindings: []runstate.ReconcileFinding{{Step: runstate.ReconcileRun, Problem: "move the worktree failed"}}},
	}}
	tracker, reports := &maintenanceTracker{}, &maintenanceReports{}
	start := time.Date(2026, 12, 16, 20, 0, 0, 0, time.UTC)
	for index := range runstate.MaintenanceTaskPassesBeforeHandOff {
		pass := standingPass(t, store, runs, tracker, reports, start.Add(time.Duration(index)*time.Hour))
		if want := index == runstate.MaintenanceTaskPassesBeforeHandOff-1; (len(pass.HandedOn) == 1) != want || (len(reports.filed) == 1) != want {
			t.Fatalf("pass %d handed on %v with %d reports, want a hand-off only on the third", index+1, pass.HandedOn, len(reports.filed))
		}
		if pass.Failing != 1 {
			t.Fatalf("pass %d counts %d failing cleanups, want only the closed item's", index+1, pass.Failing)
		}
	}
	filed := reports.filed[0]
	if filed.For != domain.RoleDevelopmentManager || filed.RunID != "run-07feebbec78b3ecfad49142cfcfc4853" || filed.WorkItemID != "yoyodyne-ifd.435.10" ||
		!strings.Contains(filed.Message, "bd show failed with status timed_out") || !strings.Contains(filed.Message, "no step of the maintenance pass tries this again") {
		t.Fatalf("the hand-off = %+v, want one report to the development manager naming the run, the item, and the refusal as it stands", filed)
	}

	later := standingPass(t, store, runs, tracker, reports, start.Add(4*time.Hour))
	record, err := store.Read()
	if err != nil {
		t.Fatal(err)
	}
	if len(later.PutOff) != 1 || len(record.Tasks) != 1 || record.Tasks[0].Passes != runstate.MaintenanceTaskPassesBeforeHandOff || len(reports.filed) != 1 {
		t.Fatalf("the pass after the hand-off = %+v with %+v, want it put off and not counted again", later, record.Tasks)
	}

	decided, err := store.Decide("run-07feebbec78b3ecfad49142cfcfc4853", runstate.MaintenanceTaskDecision{
		Decision: runstate.MaintenanceDecisionStop, Reason: "the item closed long ago; nothing is owed", DecidedBy: "the development manager", At: start.Add(5 * time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	if len(decided) != 1 || decided[0].Decision == nil ||
		!strings.Contains(decided[0].Decision.LeftInPlace, "the item is not told that the escalation of its run ended") ||
		!strings.Contains(decided[0].Decision.LeftInPlace, "bd show failed") {
		t.Fatalf("the stop = %+v, want it to say what it leaves in place", decided)
	}
	if says := decided[0].Says(); !strings.Contains(says, "left in place:") {
		t.Fatalf("a stopped clean-up says %q, want what it left in place", says)
	}
	stopped := standingPass(t, store, runs, tracker, reports, start.Add(5*24*time.Hour))
	if record, _ = store.Read(); len(stopped.Stopped) != 1 || record.Tasks[0].Passes != runstate.MaintenanceTaskPassesBeforeHandOff || len(reports.filed) != 1 {
		t.Fatalf("five days after the stop the pass = %+v with %+v, want it stopped and never counted again", stopped, record.Tasks)
	}
}

// A refusal counted as it stands that later settles — its run's record no
// longer holding it — is cleared, and where it had been handed on its item is
// told it no longer fails.
func TestARefusalCountedAsItStandsClearsOnceItsSettlementSucceeds(t *testing.T) {
	t.Parallel()
	store, err := runstate.NewMaintenanceTaskStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	runs := &standingRuns{runs: []runstate.State{{RunID: "run-07feebbec78b3ecfad49142cfcfc4853", WorkItemID: "yoyodyne-ifd.435.10", Status: runstate.StatusFailed,
		ReconcileFindings: []runstate.ReconcileFinding{{Step: runstate.ReconcileRun, Problem: "move the worktree failed with exit code -1"}}}}}
	tracker, reports := &maintenanceTracker{}, &maintenanceReports{}
	start := time.Date(2026, 12, 16, 20, 0, 0, 0, time.UTC)
	for index := range runstate.MaintenanceTaskPassesBeforeHandOff {
		standingPass(t, store, runs, tracker, reports, start.Add(time.Duration(index)*time.Hour))
	}
	if len(reports.filed) != 1 {
		t.Fatalf("%d reports filed, want the hand-off", len(reports.filed))
	}
	runs.runs[0].ReconcileFindings = nil
	pass := standingPass(t, store, runs, tracker, reports, start.Add(4*time.Hour))
	if len(pass.Cleared) != 1 || pass.Failing != 0 || len(tracker.notes) != 1 || !strings.Contains(tracker.notes[0], "no longer fails") {
		t.Fatalf("the pass after it settled = %+v, notes %v, want it cleared and its item told", pass, tracker.notes)
	}
}
