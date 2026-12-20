package orchestrator

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

var rerunFreshRunID = "run-" + strings.Repeat("f", 32)

// retiredByRerun leaves a stopped run exactly as a re-run whose write onto it
// was refused does: its checkout and branch are gone, its own record still
// names both, and the re-run's record says it retired them.
func retiredByRerun(t *testing.T, repository string, store *runstate.Store, stopped runstate.State) {
	t.Helper()
	runPipelineGit(t, repository, "worktree", "remove", "--force", "--force", stopped.WorktreePath)
	runPipelineGit(t, repository, "branch", "-D", stopped.Branch)
	key := "docket-" + stopped.RunID
	if _, err := store.Reruns().Claim(context.Background(), runstate.Rerun{
		DocketKey: key, PriorRunID: stopped.RunID, WorkItemID: stopped.WorkItemID,
		Reason: "the development manager decided a re-run of the stopped work",
	}); err != nil {
		t.Fatalf("Claim() error = %v", err)
	}
	retiredAt := baseTime.Add(time.Hour)
	if _, err := store.Reruns().Settle(context.Background(), key, rerunFreshRunID, runstate.PreservedArtifacts{
		Branch: stopped.Branch, WorktreePath: stopped.WorktreePath, Disposition: runstate.PreservedRetired, RetiredAt: &retiredAt,
	}); err != nil {
		t.Fatalf("Settle() error = %v", err)
	}
}

// A retirement the re-run could not write onto the stopped run is written by
// the next maintenance pass, naming the fresh run as the re-run would have. The
// run is inside the tail of checkouts the sweep keeps, so nothing else would
// ever have told its record the checkout is gone.
func TestTheSweepWritesARerunRetirementTheStoppedRunsRecordNeverTook(t *testing.T) {
	t.Parallel()

	repository, worktreeRoot, store := restartableFixture(t)
	worktrees := newSweepManager(t, repository, worktreeRoot)
	stopped := settledRunWithCheckout(t, worktrees, store, 0)
	tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: stopped.WorkItemID, Title: "Task", Status: "open"}}
	retiredByRerun(t, repository, store, stopped)

	convergence, err := (Reconciler{Tracker: tracker, Worktrees: worktrees, Store: store}).Converge(context.Background())
	if err != nil {
		t.Fatalf("Converge() error = %v", err)
	}
	for _, sweep := range convergence.Worktrees {
		if sweep.RunID == stopped.RunID && sweep.RecordProblem != "" {
			t.Fatalf("worktree sweep = %#v, want the retirement written", sweep)
		}
	}
	recorded := loadRun(t, store, stopped.RunID)
	if !recorded.WorktreeRemoved || !recorded.BranchRemoved || recorded.ArtifactsRetiredBy != rerunFreshRunID {
		t.Fatalf("record = worktree removed %t, branch removed %t, retired by %q; want both removed and retired by %s",
			recorded.WorktreeRemoved, recorded.BranchRemoved, recorded.ArtifactsRetiredBy, rerunFreshRunID)
	}
	if recorded.Artifacts().Preserved() {
		t.Errorf("artifacts = %#v, still read as preserved with both of them gone", recorded.Artifacts())
	}

	// Once written, the run is no longer a candidate, so a pass after it says
	// nothing about it.
	again, err := (Reconciler{Tracker: tracker, Worktrees: worktrees, Store: store}).Converge(context.Background())
	if err != nil {
		t.Fatalf("second Converge() error = %v", err)
	}
	for _, sweep := range again.Worktrees {
		if sweep.RunID == stopped.RunID {
			t.Fatalf("second sweep = %#v, want nothing said about a record already written", sweep)
		}
	}
}

// refusingRunSaves refuses every write onto one run's record, which is the
// failure the retry exists for.
type refusingRunSaves struct {
	*runstate.Store
	runID string
}

var errReadOnlyState = errors.New("the state directory is read-only")

func (s refusingRunSaves) Save(state runstate.State) error {
	if state.RunID == s.runID {
		return errReadOnlyState
	}
	return s.Store.Save(state)
}

func (s refusingRunSaves) Update(ctx context.Context, runID string, update runstate.RunUpdate) (runstate.State, error) {
	if runID == s.runID {
		return runstate.State{}, errReadOnlyState
	}
	return s.Store.Update(ctx, runID, update)
}

// A retirement that still cannot be written is tried on every pass, said as a
// checkout retired but not recorded, and counted: on the third pass failing
// the same way it is handed to the development manager, whose decision it then
// is. Nobody is asked to correct the record by hand.
func TestARerunRetirementThatStillCannotBeWrittenIsHandedToTheDevelopmentManager(t *testing.T) {
	t.Parallel()

	repository, worktreeRoot, store := restartableFixture(t)
	worktrees := newSweepManager(t, repository, worktreeRoot)
	stopped := settledRunWithCheckout(t, worktrees, store, 0)
	tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: stopped.WorkItemID, Title: "Task", Status: "open"}}
	retiredByRerun(t, repository, store, stopped)
	tasks, err := runstate.NewMaintenanceTaskStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	reports := &maintenanceReports{}
	refusing := refusingRunSaves{Store: store, runID: stopped.RunID}

	for index := 0; index < runstate.MaintenanceTaskPassesBeforeHandOff; index++ {
		reconciler := Reconciler{
			Tracker: tracker, Worktrees: worktrees, Store: refusing,
			Clock: fixedClock{at: baseTime.Add(time.Duration(index+2) * time.Hour)},
			MaintenanceTasks: &MaintenanceTasks{Record: tasks, Reports: reports, Build: "0364141b2c3d",
				Attribution: report.Attribution{ProductID: "yoyodyne", RepositoryID: "yoyodyne"}},
		}
		reconciler.BeginMaintenanceTasks(context.Background())
		convergence, err := reconciler.Converge(context.Background())
		if err != nil {
			t.Fatalf("pass %d: Converge() error = %v", index+1, err)
		}
		var retried *WorktreeSweep
		for position := range convergence.Worktrees {
			if convergence.Worktrees[position].RunID == stopped.RunID {
				retried = &convergence.Worktrees[position]
			}
		}
		if retried == nil || !strings.Contains(retried.RecordProblem, rerunFreshRunID) || !strings.Contains(retried.RecordProblem, "next maintenance pass") {
			t.Fatalf("pass %d: worktree sweeps = %#v, want the refused write said, naming the fresh run and the next try", index+1, convergence.Worktrees)
		}
		for _, branch := range convergence.Branches {
			if branch.RunID == stopped.RunID {
				t.Fatalf("pass %d: branch sweep = %#v, want the run left to the retry this pass", index+1, branch)
			}
		}
		pass := reconciler.FinishMaintenanceTasks(context.Background())
		if pass.Problem != "" {
			t.Fatalf("pass %d: %s", index+1, pass.Problem)
		}
		if want := index == runstate.MaintenanceTaskPassesBeforeHandOff-1; (len(pass.HandedOn) == 1) != want || (len(reports.filed) == 1) != want {
			t.Fatalf("pass %d handed on %v with %d reports, want a hand-off only on pass %d", index+1, pass.HandedOn, len(reports.filed), runstate.MaintenanceTaskPassesBeforeHandOff)
		}
	}
	filed := reports.filed[0]
	if filed.For != domain.RoleDevelopmentManager || filed.RunID != stopped.RunID {
		t.Fatalf("the hand-off = %+v, want it the development manager's, naming the stopped run", filed)
	}
	if recorded := loadRun(t, store, stopped.RunID); recorded.WorktreeRemoved || recorded.ArtifactsRetiredBy != "" {
		t.Fatalf("record = %#v, want it unwritten while every write is refused", recorded)
	}
}

// Only a re-run that attempted a retirement is retried, and only for what it
// did not report surviving.
func TestOnlyWhatARerunRetiredIsRetried(t *testing.T) {
	t.Parallel()

	stopped := runstate.State{RunID: "run-" + strings.Repeat("a", 32), Status: runstate.StatusFailed,
		WorktreePath: "/worktrees/stopped", Branch: "yoyodyne/stopped"}
	rerun := func(preserved runstate.PreservedArtifacts) runstate.Rerun {
		return runstate.Rerun{PriorRunID: stopped.RunID, RunID: rerunFreshRunID, Preserved: preserved}
	}
	retiredAt := baseTime
	for _, test := range []struct {
		name             string
		rerun            runstate.Rerun
		worktree, branch bool
	}{
		{"a retirement that removed everything", rerun(runstate.PreservedArtifacts{Branch: stopped.Branch, WorktreePath: stopped.WorktreePath, Disposition: runstate.PreservedRetired, RetiredAt: &retiredAt}), true, true},
		{"a retirement that kept the branch", rerun(runstate.PreservedArtifacts{Branch: stopped.Branch, Disposition: runstate.PreservedKept, Problem: "the branch holds work nothing promoted"}), true, false},
		{"a fresh run that has not landed", rerun(runstate.PreservedArtifacts{Branch: stopped.Branch, WorktreePath: stopped.WorktreePath, Disposition: runstate.PreservedKept}), false, false},
		{"artifacts gone before the re-run", rerun(runstate.PreservedArtifacts{Disposition: runstate.PreservedGone}), false, false},
		{"a claim with no fresh run", runstate.Rerun{PriorRunID: stopped.RunID, Preserved: runstate.PreservedArtifacts{Disposition: runstate.PreservedRetired, RetiredAt: &retiredAt}}, false, false},
	} {
		worktree, branch := unrecordedRerunRetirement(stopped, test.rerun)
		if worktree != test.worktree || branch != test.branch {
			t.Errorf("%s: worktree %t, branch %t; want %t, %t", test.name, worktree, branch, test.worktree, test.branch)
		}
	}
	written := stopped
	written.WorktreeRemoved, written.BranchRemoved, written.ArtifactsRetiredBy = true, true, rerunFreshRunID
	if worktree, branch := unrecordedRerunRetirement(written, rerun(runstate.PreservedArtifacts{Disposition: runstate.PreservedRetired, RetiredAt: &retiredAt})); worktree || branch {
		t.Errorf("a record already written was retried: worktree %t, branch %t", worktree, branch)
	}
}
