package cli

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The weekly cost figures `yoyo status` reads through the run index are the
// figures read from every record: a change landed this week and one landed
// months ago, and a run still going, which the index holds no end for. The run
// landed months ago is not even read. (A finished run with no recorded end,
// which the index also reads whatever the window, cannot be written by this
// build, so it is not made here.)
func TestTheWeeklyFiguresReadThroughTheRunIndexAreTheFiguresFromEveryRecord(t *testing.T) {
	root := t.TempDir()
	store, err := runstate.NewStore(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	landed := func(id string, ended time.Time) runstate.State {
		started := ended.Add(-time.Hour)
		return runstate.State{
			SchemaVersion: runstate.StateSchemaVersion, RunID: id, ProductID: "yoyodyne", RepositoryID: "yoyodyne",
			WorkItemID: "yoyodyne-" + id[len(id)-4:], Backend: domain.BackendClaudeCode,
			Status: runstate.StatusSucceeded, Phase: runstate.PhaseComplete,
			StartedAt: started, UpdatedAt: ended, CompletedAt: &ended,
			WorktreePath: "/state/worktrees/" + id, Branch: "yoyodyne/" + id, BaseCommit: strings.Repeat("a", 40),
			WorktreeRemoved: true, BranchRemoved: true,
			ProviderSessionID: "session-1", ProviderModel: "opus", ProviderResolvedModel: "claude-opus-5",
			ReviewSessionID: "session-2", ReviewModel: "opus", ReviewResolvedModel: "claude-opus-5",
			ReviewDecision: runstate.ReviewApprove,
			Integration: &runstate.Integration{
				TargetBranch: "main", SourceCommit: strings.Repeat("b", 40), TargetCommit: strings.Repeat("b", 40),
				PreviousTargetCommit: strings.Repeat("a", 40),
			},
		}
	}
	thisWeek := landed("run-0123456789abcdef0123456789ab0001", now.Add(-time.Hour))
	monthsAgo := landed("run-0123456789abcdef0123456789ab0002", now.AddDate(0, -3, 0))
	running := landed("run-0123456789abcdef0123456789ab0003", now.AddDate(0, -3, 0))
	running.Status, running.Phase, running.CompletedAt, running.Integration = runstate.StatusRunning, runstate.PhaseDeveloping, nil, nil
	running.ReviewDecision, running.ReviewSessionID, running.ReviewModel, running.ReviewResolvedModel = "", "", "", ""
	running.WorktreeRemoved, running.BranchRemoved = false, false
	for _, state := range []runstate.State{thisWeek, monthsAgo, running} {
		if err := store.Create(state); err != nil {
			t.Fatalf("Create(%s) error = %v", state.RunID, err)
		}
	}

	chosen, err := weeklyCostRuns(store, now)
	if err != nil {
		t.Fatalf("weeklyCostRuns() error = %v", err)
	}
	read := map[string]bool{}
	for _, state := range chosen {
		read[state.RunID] = true
	}
	if read[monthsAgo.RunID] || !read[thisWeek.RunID] || !read[running.RunID] {
		t.Fatalf("the weekly figures read %v, want every run but the one that ended months ago", read)
	}
	every, err := store.Recorded()
	if err != nil {
		t.Fatalf("Recorded() error = %v", err)
	}
	spends, err := runstate.NewSpendStore(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	figures := func(runs []runstate.State) string {
		t.Helper()
		reading := readmodel.ReadWeeklyCost(context.Background(), readmodel.WeeklyCostSources{
			Spend: spends, Runs: runs, RunsRead: true, TrackerProblem: "not read here", Now: func() time.Time { return now },
		})
		if reading.Problem != "" {
			t.Fatalf("ReadWeeklyCost() problem = %s", reading.Problem)
		}
		encoded, _ := json.Marshal(reading)
		return string(encoded)
	}
	if got, want := figures(chosen), figures(every); got != want {
		t.Fatalf("the weekly figures through the run index are\n%s\nwant the figures from every record\n%s", got, want)
	}
	if !strings.Contains(figures(chosen), `"landed":1`) {
		t.Fatalf("the current week counts no change landed: %s", figures(chosen))
	}
}
