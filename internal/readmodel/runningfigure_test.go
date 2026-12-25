package readmodel

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// busyMoment is the moment the operator asked whether six developers were
// running: every developer slot held, one in its checks and two developing, a
// document publication beside them with no phase recorded, and runs parked on
// GitHub's checks with no process behind them, one of whose commits GitHub has
// already decided.
func busyMoment() Sources {
	sources := quietSources()
	sources.Capacity = 3
	sources.Runs = runsWithPresence{
		fakeRuns: fakeRuns{incomplete: []runstate.State{
			{RunID: "run-checks", WorkItemID: "yoyodyne-ifd.428.163", Status: runstate.StatusRunning, Phase: runstate.PhaseChecking, StartedAt: moment.Add(-50 * time.Minute)},
			{RunID: "run-dev-a", WorkItemID: "yoyodyne-ifd.428.181", Status: runstate.StatusRunning, Phase: runstate.PhaseDeveloping, StartedAt: moment.Add(-40 * time.Minute)},
			{RunID: "run-dev-b", WorkItemID: "yoyodyne-ifd.431.13", Status: runstate.StatusRunning, Phase: runstate.PhaseDeveloping, StartedAt: moment.Add(-30 * time.Minute)},
			{RunID: "run-90d46908", Status: runstate.StatusRunning, StartedAt: moment.Add(-5 * time.Minute),
				Document: &runstate.DocumentPublication{Candidate: artifact.ConfirmedDocument{Artifact: artifact.Artifact{ID: "forward-progress", Title: "Forward progress"}}}},
			{RunID: "run-ci-old", WorkItemID: "yoyodyne-ifd.420.1", Status: runstate.StatusRunning, Phase: runstate.PhaseChecking, StartedAt: moment.Add(-5 * time.Hour),
				CIWait: &runstate.CIWait{Commit: "0123456789abcdef", Required: []string{"check"}, PushedAt: moment.Add(-3 * time.Hour)}},
			{RunID: "run-ci-decided", WorkItemID: "yoyodyne-ifd.420.2", Status: runstate.StatusRunning, Phase: runstate.PhaseChecking, StartedAt: moment.Add(-6 * time.Hour),
				CIWait: &runstate.CIWait{Commit: "fedcba9876543210", Required: []string{"check"}, PushedAt: moment.Add(-4 * time.Hour),
					Decided: &runstate.CIWaitDecision{Says: "every required check passed", At: moment.Add(-2 * time.Hour)}}},
		}},
		missing: map[string]string{
			"run-ci-old":     "no process holds it, and nothing has been written to it since 2026-08-29T16:05:00Z",
			"run-ci-decided": "no process holds it, and nothing has been written to it since 2026-08-29T15:05:00Z",
		},
	}
	return sources
}

// The running figure counts developers out of the developer slots and never
// more than there are, names the document publication apart with its own count
// and line, says the run in its checks as in its checks and the publication
// with no phase as starting, and says a run parked on GitHub's checks as a wait
// with no developer working rather than as a run with no process behind it.
func TestTheRunningFigureCountsDevelopersOutOfTheSlotsAndPublicationsApart(t *testing.T) {
	t.Parallel()
	standing := ReadStanding(context.Background(), busyMoment())

	const figure = "3 of 3 developer slots taken: 2 developing, 1 in its checks; 1 document publication"
	if standing.RunningSays != figure {
		t.Fatalf("running says %q, want %q", standing.RunningSays, figure)
	}
	if len(standing.Running) != 4 || len(standing.PausedRuns) != 2 {
		t.Fatalf("running = %d, paused = %d; want the three developers and the publication running and the two waits paused", len(standing.Running), len(standing.PausedRuns))
	}
	for _, run := range standing.Running {
		switch run.RunID {
		case "run-90d46908":
			if !run.DocumentPublication || run.Publishes != "document forward-progress (Forward progress)" || run.Stage != StageStarting || run.Slot != 0 {
				t.Fatalf("publication = %+v, want it named as a document publication, starting, in no slot", run)
			}
		case "run-checks":
			if run.Stage != StageChecking {
				t.Fatalf("the run in its checks is at stage %q, want %q", run.Stage, StageChecking)
			}
		default:
			if run.DocumentPublication || run.Slot == 0 {
				t.Fatalf("developer run = %+v, want it in a slot and not a publication", run)
			}
		}
	}
	for _, run := range standing.PausedRuns {
		if run.NoProcess != "" || !run.WaitingForCI {
			t.Fatalf("paused run = %+v, want it a wait on GitHub with no 'no process' finding", run)
		}
	}

	rendered := standing.Render()
	for _, want := range []string{
		"Running (" + figure + "):\n",
		"  yoyodyne-ifd.428.163 (not in the tracker) — in its checks, 50m elapsed",
		"  yoyodyne-ifd.428.181 (not in the tracker) — developing, 40m elapsed",
		"Publishing documents (1 document publication, holding no developer slot):\n",
		"  document forward-progress (Forward progress) — starting, no phase recorded yet, 5m elapsed",
		"  yoyodyne-ifd.420.1 (not in the tracker) — waiting on GitHub's checks, no developer working: the forge's checks (check) on commit 0123456789ab, waited 3h00m\n",
		"    problem: GitHub has decided (every required check passed",
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("rendered:\n%s\nmissing: %q", rendered, want)
		}
	}
	running := rendered[:strings.Index(rendered, "Publishing documents")]
	if strings.Contains(running, "forward-progress") {
		t.Errorf("the publication is listed among the developer runs:\n%s", rendered)
	}
	if strings.Contains(rendered, "no process can be found") || strings.Contains(rendered, "yoyodyne-ifd.420.1 (not in the tracker) — developing") {
		t.Errorf("a wait on GitHub is drawn as a dead or developing run:\n%s", rendered)
	}
	if strings.Contains(rendered, "yoyodyne-ifd.420.1 (not in the tracker) — waiting on GitHub's checks, no developer working: the forge's checks (check) on commit 0123456789ab, waited 3h00m\n    problem") {
		t.Errorf("an undecided wait is said as a problem:\n%s", rendered)
	}

	brief := standing.RenderBrief()
	for _, want := range []string{"Running (" + figure + ")\n", "Publishing documents (1 document publication, holding no developer slot)\n"} {
		if !strings.Contains(brief, want) {
			t.Errorf("brief:\n%s\nmissing: %q", brief, want)
		}
	}

	encoded, err := json.Marshal(standing)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"running_says":"` + figure + `"`, `"document_publication":true`, `"stage":"checking"`, `"stage":"starting"`} {
		if !strings.Contains(string(encoded), want) {
			t.Errorf("the standing's JSON carries no %s", want)
		}
	}
}

// A run parked on nothing still says no process can be found behind it: only a
// wait it is parked on takes that finding away.
func TestARunWithNoProcessAndNoWaitIsStillSaidToHaveNone(t *testing.T) {
	t.Parallel()
	sources := quietSources()
	sources.Runs = runsWithPresence{
		fakeRuns: fakeRuns{incomplete: []runstate.State{
			{RunID: "run-a", WorkItemID: "yoyodyne-ifd.1", Status: runstate.StatusRunning, StartedAt: moment.Add(-time.Hour)},
		}},
		missing: map[string]string{"run-a": "no process holds it"},
	}
	standing := ReadStanding(context.Background(), sources)
	if len(standing.Running) != 1 || standing.Running[0].NoProcess == "" {
		t.Fatalf("running = %+v, want the run said to have no process", standing.Running)
	}
	if rendered := standing.Render(); !strings.Contains(rendered, "recorded as not yet started") {
		t.Fatalf("rendered:\n%s\nwant the run with no phase said as not yet started", rendered)
	}
}

// Every developer slot is taken by runs being worked on, and three approved
// changes wait in the merge queue. The running line says the three apart from
// the slots, as holding none, so a full machine is not read as the queue; with
// nothing running it still says them.
func TestTheRunningLineSaysTheApprovedChangesInTheMergeQueueApartFromTheSlots(t *testing.T) {
	t.Parallel()
	standing := ReadStanding(context.Background(), busyMoment())
	standing.MergeQueues = []MergeQueueStanding{{TargetBranch: "main", Open: 2}, {TargetBranch: "release", Open: 1}}

	const figure = "3 of 3 developer slots taken: 2 developing, 1 in its checks; 1 document publication; 3 approved changes waiting in the merge queue, holding no developer slot"
	if said := standing.RunningFigure(); said != figure {
		t.Fatalf("running figure = %q, want %q", said, figure)
	}
	if rendered := standing.Render(); !strings.Contains(rendered, "Running ("+figure+"):\n") {
		t.Fatalf("rendered:\n%s\nwant the running line to say the queued changes", rendered)
	}

	quiet := Standing{MergeQueues: []MergeQueueStanding{{TargetBranch: "main", Open: 1}}}
	if rendered := quiet.Render(); !strings.Contains(rendered, "Running: nothing; 1 approved change waiting in the merge queue, holding no developer slot\n") {
		t.Fatalf("rendered:\n%s\nwant the idle running line to say the queued change", rendered)
	}
	if said := (Standing{}).RunningFigure(); strings.Contains(said, "merge queue") {
		t.Fatalf("running figure with no queue = %q, want nothing said of a queue", said)
	}
}
