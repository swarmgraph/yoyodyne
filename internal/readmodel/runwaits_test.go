package readmodel

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// Every kind of work a live process does is being worked on, and every kind of
// wait a run's record keeps is waiting, said in words with since when where the
// record says. The split is made once, in the reading, and both lists together
// hold every run in flight exactly once.
func TestEachRunInFlightIsEitherBeingWorkedOnOrWaitingOnWhatItsRecordSays(t *testing.T) {
	t.Parallel()
	since := moment.Add(-3 * time.Hour)
	local := since.Local().Format("2006-01-02 15:04 MST")
	running := func(id string, phase runstate.Phase) runstate.State {
		return runstate.State{RunID: "run-" + id, WorkItemID: "yoyodyne-" + id, Status: runstate.StatusRunning, Phase: phase, StartedAt: moment.Add(-4 * time.Hour), UpdatedAt: since}
	}
	cases := []struct {
		name  string
		state runstate.State
		// waiting is what the wait must say, and empty for a run being worked on.
		waiting []string
	}{
		{name: "a developer writing", state: running("dev", runstate.PhaseDeveloping)},
		{name: "checks running here", state: running("chk", runstate.PhaseChecking)},
		{name: "a review being made", state: running("rev", runstate.PhaseReviewing)},
		{name: "a run still starting", state: running("start", "")},
		{name: "GitHub's checks", state: func() runstate.State {
			state := running("ci", runstate.PhaseChecking)
			state.CIWait = &runstate.CIWait{Commit: "0123456789abcdef", Branch: "b", PushedAt: since, Required: []string{"test"}}
			return state
		}(), waiting: []string{"waiting on GitHub's checks (test) on commit 0123456789ab; since " + local}},
		{name: "other work", state: func() runstate.State {
			state := running("dep", runstate.PhaseDeveloping)
			state.DependencyPause = &runstate.DependencyPause{Blockers: []string{"yoyodyne-blocker"}}
			return state
		}(), waiting: []string{"waiting on other work it depends on: yoyodyne-blocker (not in the tracker); since " + local}},
		{name: "the operator's choice of epics", state: func() runstate.State {
			state := running("epic", runstate.PhaseDeveloping)
			state.EpicWait = &runstate.EpicWait{Since: since}
			return state
		}(), waiting: []string{"waiting on its item being in an epic the operator named, or epic mode being turned off; since " + local}},
		{name: "a hold on the reviewer's provider", state: func() runstate.State {
			state := running("guard", runstate.PhaseReviewing)
			state.ReadingGuardWait = &runstate.ReadingGuardWait{Provider: domain.BackendClaudeCode, Since: since}
			return state
		}(), waiting: []string{"its review is waiting on the hold on reviews on claude-code", "; since " + local}},
		{name: "GitHub being reachable", state: func() runstate.State {
			state := running("forge", runstate.PhaseIntegrating)
			state.ForgeWait = &runstate.ForgeWait{Step: "landing its change", Since: since, Tries: 2, NextTryAt: moment.Add(time.Minute)}
			return state
		}(), waiting: []string{"approved and waiting for GitHub to be reachable again: GitHub could not be reached while landing its change, 2 tries since "}},
		{name: "the shared remote", state: func() runstate.State {
			state := running("remote", runstate.PhaseReviewing)
			state.SpendWait = &runstate.SpendWait{Since: since, Tries: 3}
			return state
		}(), waiting: []string{"waiting on the shared remote: the shared remote has not taken this run's review round"}},
		{name: "another try at an install step", state: func() runstate.State {
			state := running("install", runstate.PhaseDeveloping)
			state.InstallWait = &runstate.InstallWait{Name: "npm packages", Retry: 1, NextAt: moment.Add(5 * time.Minute)}
			return state
		}(), waiting: []string{"waiting to try an install step again: the install step \"npm packages\"", "; its record does not say since when"}},
		{name: "a place among the heavy checks", state: func() runstate.State {
			state := running("permit", runstate.PhaseChecking)
			state.CheckStage = &runstate.CheckStage{PermitWait: &runstate.HeavyCheckWait{Check: "make race", Since: &since}}
			return state
		}(), waiting: []string{"waiting on a free place among this machine's heavy checks to run make race; since " + local}},
		{name: "no process and no recorded wait", state: running("dead", runstate.PhaseChecking),
			waiting: []string{"no process is working on it: no process holds it; recorded as checking"}},
	}
	var states []runstate.State
	for _, each := range cases {
		states = append(states, each.state)
	}
	sources := quietSources()
	sources.Runs = runsWithPresence{fakeRuns: fakeRuns{incomplete: states}, missing: map[string]string{"run-dead": "no process holds it"}}
	standing := ReadStanding(context.Background(), sources)
	if standing.RunningProblem != "" {
		t.Fatalf("running problem: %s", standing.RunningProblem)
	}
	working, waiting := map[string]bool{}, map[string]string{}
	for _, run := range standing.BeingWorkedOn() {
		working[run.RunID] = true
	}
	for _, run := range standing.WaitingRuns() {
		if working[run.RunID] {
			t.Errorf("run %s is both being worked on and waiting", run.RunID)
		}
		if _, twice := waiting[run.RunID]; twice {
			t.Errorf("run %s is listed as waiting twice", run.RunID)
		}
		waiting[run.RunID] = run.Waiting
	}
	if got := len(working) + len(waiting); got != len(cases) {
		t.Errorf("%d runs placed, want every one of the %d in flight", got, len(cases))
	}
	rendered := standing.Render()
	for _, each := range cases {
		id := each.state.RunID
		if len(each.waiting) == 0 {
			if !working[id] {
				t.Errorf("%s: want the run being worked on, it waits on %q", each.name, waiting[id])
			}
			continue
		}
		said, found := waiting[id]
		if !found {
			t.Errorf("%s: want the run waiting, it is listed as being worked on", each.name)
			continue
		}
		for _, want := range each.waiting {
			if !strings.Contains(said, want) {
				t.Errorf("%s: waiting = %q, want it to say %q", each.name, said, want)
			}
		}
		// yoyo status says it in the same words, on the waiting line.
		if !strings.Contains(rendered, "(not in the tracker) — "+said+"\n") {
			t.Errorf("%s: the status does not say %q:\n%s", each.name, said, rendered)
		}
	}
	encoded, err := json.Marshal(standing)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"waiting":"waiting on GitHub's checks (test)`) {
		t.Errorf("the standing's JSON carries no wait for the dashboard:\n%s", encoded)
	}
}

// A run that holds no developer slot and whose record names no wait says that
// the reason is not recorded, rather than guessing one.
func TestAWaitWhoseReasonIsNotRecordedSaysSo(t *testing.T) {
	t.Parallel()
	wait := waitOf(runstate.State{Status: runstate.StatusRunning}, RunningRun{}, true, "")
	if wait == nil {
		t.Fatal("want a run holding no slot to wait")
	}
	if said := wait.says(nil); said != "no process is working on it and it holds no developer slot, and its record does not say what it waits on" {
		t.Fatalf("said %q", said)
	}
}

// The mix of November 24, 2026: one run in its checks and five waiting for
// GitHub's checks. Only the one is said as running, in the list and in the
// count beside it, and the five are on the waiting line, each with its wait.
func TestOneRunInItsChecksAndFiveWaitingForGitHubAreSaidApart(t *testing.T) {
	t.Parallel()
	states := []runstate.State{{RunID: "run-checks", WorkItemID: "yoyodyne-ifd.432.1", Status: runstate.StatusRunning, Phase: runstate.PhaseChecking, StartedAt: moment.Add(-time.Hour)}}
	for index := range 5 {
		pushed := moment.Add(-12 * time.Hour)
		states = append(states, runstate.State{
			RunID: fmt.Sprintf("run-ci-%d", index), WorkItemID: fmt.Sprintf("yoyodyne-ifd.429.%d", index), Status: runstate.StatusRunning,
			Phase: runstate.PhaseChecking, StartedAt: moment.Add(-13 * time.Hour), UpdatedAt: pushed,
			CIWait: &runstate.CIWait{Commit: fmt.Sprintf("%040d", index), Branch: "b", PushedAt: pushed, Required: []string{"test", "race"}},
		})
	}
	sources := quietSources()
	sources.Capacity = 3
	sources.Slots = []domain.DeveloperSlot{{}, {}, {}}
	sources.Runs = fakeRuns{incomplete: states}
	standing := ReadStanding(context.Background(), sources)
	if working := standing.BeingWorkedOn(); len(working) != 1 || working[0].RunID != "run-checks" {
		t.Fatalf("being worked on = %+v, want only the run in its checks", working)
	}
	waiting := standing.WaitingRuns()
	if len(waiting) != 5 {
		t.Fatalf("waiting = %+v, want the five waiting for GitHub's checks", waiting)
	}
	for _, run := range waiting {
		if !strings.HasPrefix(run.Waiting, "waiting on GitHub's checks (test, race) on commit ") || !strings.Contains(run.Waiting, "; since "+moment.Add(-12*time.Hour).Local().Format("2006-01-02 15:04 MST")) {
			t.Errorf("run %s waits on %q, want GitHub's checks since the push", run.RunID, run.Waiting)
		}
	}
	rendered := standing.Render()
	runningLine := rendered[:strings.Index(rendered, "Waiting, not being worked on")]
	if !strings.Contains(runningLine, "Running (1 of 3 developer slots taken: 1 in its checks):\n") {
		t.Errorf("running line:\n%s\nwant one run counted, in its checks", runningLine)
	}
	if strings.Count(runningLine, "yoyodyne-ifd.429.") != 0 {
		t.Errorf("a run waiting for GitHub is on the running line:\n%s", runningLine)
	}
	if !strings.Contains(rendered, "Waiting, not being worked on (5 runs, holding no developer slot):\n") {
		t.Errorf("rendered:\n%s\nwant the five on the waiting line", rendered)
	}
}

// A run waiting in a developer slot it still holds, here one waiting on the
// shared remote, is counted where the head counts the slots taken, so the
// breakdown beside the count says what holds that slot: every slot counted
// taken is accounted for, and only the runs being worked on are said by stage.
func TestASlotHeldByAWaitingRunIsAccountedForBesideTheSlotCount(t *testing.T) {
	t.Parallel()
	sources := quietSources()
	sources.Capacity = 3
	sources.Slots = []domain.DeveloperSlot{{}, {}, {}}
	sources.Runs = fakeRuns{incomplete: []runstate.State{
		{RunID: "run-checks", WorkItemID: "yoyodyne-ifd.432.1", Status: runstate.StatusRunning, Phase: runstate.PhaseChecking, StartedAt: moment.Add(-time.Hour)},
		{RunID: "run-remote", WorkItemID: "yoyodyne-ifd.432.2", Status: runstate.StatusRunning, Phase: runstate.PhaseReviewing, StartedAt: moment.Add(-2 * time.Hour),
			SpendWait: &runstate.SpendWait{Since: moment.Add(-20 * time.Minute), Tries: 4}},
	}}
	standing := ReadStanding(context.Background(), sources)
	want := "2 of 3 developer slots taken: 1 in its checks, 1 held by a run in Waiting"
	if standing.RunningSays != want {
		t.Fatalf("running figure = %q, want %q", standing.RunningSays, want)
	}
	rendered := standing.Render()
	if !strings.Contains(rendered, "Running ("+want+"):\n") || !strings.Contains(rendered, "Waiting, not being worked on (1 run):\n  yoyodyne-ifd.432.2 (not in the tracker) — waiting on the shared remote") {
		t.Fatalf("rendered:\n%s\nwant the slot the waiting run holds accounted for, and the run on the waiting line", rendered)
	}
}

// A run waiting for a place among the heavy checks while new work is held for
// low disk space is said to be held by that hold, which gives no place while
// it stands, and is said as an ordinary wait once it does not.
func TestARunWaitingForAPlaceIsSaidToBeHeldByTheDiskHold(t *testing.T) {
	since := time.Date(2026, 12, 25, 18, 0, 0, 0, time.UTC)
	state := runstate.State{Status: runstate.StatusRunning, Phase: runstate.PhaseChecking,
		CheckStage: &runstate.CheckStage{PermitWait: &runstate.HeavyCheckWait{Check: "make race", Since: &since}}}
	held := waitOf(state, RunningRun{}, false, "follow-up followup-1, the development manager's")
	if held == nil || !strings.Contains(held.what, "held by the hold on new work for low disk space") || !strings.Contains(held.what, "followup-1") {
		t.Fatalf("wait = %+v, want it said to be held by the hold for low disk space", held)
	}
	plain := waitOf(state, RunningRun{}, false, "")
	if plain == nil || strings.Contains(plain.what, "low disk space") || !strings.Contains(plain.what, "make race") {
		t.Fatalf("wait = %+v, want the ordinary wait for a place", plain)
	}
}
