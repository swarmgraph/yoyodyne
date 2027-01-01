package readmodel

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// A developer whose session has written its final reply and is still running
// on work it backgrounded is said as that, in place of "developing": the turn
// is over, and nothing about it is the provider's. Once the wait has ended the
// line says what the run is doing now.
func TestARunWaitingOutBackgroundWorkAfterItsReplySaysSoOnTheRunningLine(t *testing.T) {
	t.Parallel()
	sources := quietSources()
	sources.Runs = fakeRuns{
		incomplete: []runstate.State{{
			RunID:      "run-a",
			WorkItemID: "yoyodyne-ifd.435.6",
			Status:     runstate.StatusRunning,
			Phase:      runstate.PhaseDeveloping,
			StartedAt:  moment.Add(-time.Hour),
			AfterReply: &execution.AfterReply{
				RepliedAt:    moment.Add(-2 * time.Minute),
				BoundSeconds: int64((5 * time.Minute) / time.Second),
			},
		}},
		prices: map[string]runstate.ItemPrice{
			"yoyodyne-ifd.435.6": {Runs: []runstate.RunPrice{{RunID: "run-a", CostUSD: 4.00}}},
		},
	}
	standing := ReadStanding(context.Background(), sources)
	if len(standing.Running) != 1 || standing.Running[0].AfterReply != "reply written, waiting for background processes: 2m of 5m" {
		t.Fatalf("running = %+v, want the wait after the reply said as it stands", standing.Running)
	}
	rendered := standing.Render()
	want := "  yoyodyne-ifd.435.6 (not in the tracker) — reply written, waiting for background processes: 2m of 5m, 1h00m elapsed, $4.00 so far\n"
	if !strings.Contains(rendered, want) {
		t.Fatalf("rendered:\n%s\nmissing: %q", rendered, want)
	}

	sources.Runs.(fakeRuns).incomplete[0].AfterReply.Outcome = execution.AfterReplyEnded
	standing = ReadStanding(context.Background(), sources)
	if standing.Running[0].AfterReply != "" {
		t.Fatalf("running = %+v, want nothing said of a wait that has ended", standing.Running)
	}
}

// The latest command the harness stopped for holding too many processes is one
// line under the run on status, with whether its developer was told.
func TestARunsLatestStopIsOneLineUnderItOnStatus(t *testing.T) {
	t.Parallel()
	stops := runstate.WithProcessStop(nil, execution.ProcessStop{At: moment.Add(-time.Hour), Whose: "developer", Command: "go vet", Held: 1400, Limit: 1333})
	stops = runstate.WithProcessStop(stops, execution.ProcessStop{At: moment.Add(-time.Minute), Whose: "developer", Command: "make test", Held: 1412, Limit: 1333})
	sources := quietSources()
	sources.Runs = fakeRuns{
		incomplete: []runstate.State{{RunID: "run-a", WorkItemID: "yoyodyne-bvf17", Status: runstate.StatusRunning, Phase: runstate.PhaseDeveloping, StartedAt: moment.Add(-2 * time.Hour), ProcessStops: stops}},
		prices:     map[string]runstate.ItemPrice{"yoyodyne-bvf17": {Runs: []runstate.RunPrice{{RunID: "run-a", CostUSD: 4}}}},
	}
	rendered := ReadStanding(context.Background(), sources).Render()
	want := "    the harness stopped make test, started by the developer's session, at " + runstate.LocalStamp(moment.Add(-time.Minute)) + ": it held 1,412 processes and one run may hold 1,333; the developer has not been told yet\n"
	if !strings.Contains(rendered, want) || strings.Contains(rendered, "go vet") {
		t.Fatalf("rendered:\n%s\nmissing: %q", rendered, want)
	}
}
