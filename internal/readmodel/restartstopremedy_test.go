package readmodel

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// Two runs stopped for a restart with no process behind them, read with the
// tracker: one whose item reads blocked by its own blocker from before the
// restart, which the take-up claims again, and one whose item somebody else
// blocked, which the take-up refuses. Status names `yoyo run` for the first
// and no `yoyo run` step for the second.
func TestStatusNamesOnlyAStepTheHarnessAcceptsForARunStoppedForARestart(t *testing.T) {
	t.Parallel()
	stoppedAt := moment.Add(-3 * time.Hour)
	stopped := func(runID, item, blocker string) runstate.State {
		return runstate.State{RunID: runID, WorkItemID: item, Status: runstate.StatusRunning, Phase: runstate.PhaseReviewing,
			StartedAt: moment.Add(-5 * time.Hour), UpdatedAt: stoppedAt, Blocker: blocker,
			RedeployStop: &runstate.RedeployStop{At: stoppedAt, Phase: runstate.PhaseReviewing, BoundSeconds: 900, SessionID: "watch-before"}}
	}
	sources := quietSources()
	sources.Runs = runsWithPresence{
		fakeRuns: fakeRuns{incomplete: []runstate.State{
			stopped("run-own", "yoyodyne-5wdx4", "The merge queue is switched on (execution.merge_queue), and this approved change is held rather than admitted to the queue for main."),
			stopped("run-other", "yoyodyne-other", ""),
		}, prices: map[string]runstate.ItemPrice{}},
		missing: map[string]string{
			"run-own":   "no process holds it, and nothing has been written to it since the restart",
			"run-other": "no process holds it, and nothing has been written to it since the restart",
		},
	}
	sources.Tracker = statusTracker{fakeTracker{byStatus: map[string][]beads.WorkItem{
		"blocked": {{ID: "yoyodyne-5wdx4", Title: "Link the director guide"}, {ID: "yoyodyne-other", Title: "Other work"}},
	}}}

	standing := ReadStanding(context.Background(), sources)
	remedies := map[string]string{}
	for _, run := range append(append([]RunningRun(nil), standing.Running...), standing.PausedRuns...) {
		remedies[run.RunID] = run.NoProcessRemedy
	}
	own := remedies["run-own"]
	for _, want := range []string{"claims the item again", "`yoyo run yoyodyne-5wdx4`"} {
		if !strings.Contains(own, want) {
			t.Fatalf("remedy for the run over its own blocker = %q, want it to say %q", own, want)
		}
	}
	other := remedies["run-other"]
	if other == "" || strings.Contains(other, "`yoyo run yoyodyne-other`") && !strings.Contains(other, "nor `yoyo run` continues") {
		t.Fatalf("remedy for the run whose item somebody else blocked = %q, want no `yoyo run` step, which the take-up refuses", other)
	}
	if !strings.Contains(other, "reads blocked, and not by this run's own blocker") {
		t.Fatalf("remedy for the run whose item somebody else blocked = %q, want it to say why it is not taken up", other)
	}
	if rendered := standing.Render(); !strings.Contains(rendered, "claims the item again") || !strings.Contains(rendered, "not by this run's own blocker") {
		t.Fatalf("rendered:\n%s\nwant both remedies on the status", rendered)
	}
}
