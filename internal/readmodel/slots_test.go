package readmodel

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The running line names the preferred label beside each developer slot: which
// slot each run is in, and the free slots with what each prefers. It is read off
// the labels each run recorded at its claim, from the same derivation the
// scheduler fills the free slots from.
func TestTheRunningLineNamesThePreferredLabelBesideEachSlot(t *testing.T) {
	t.Parallel()
	sources := quietSources()
	sources.Capacity = 3
	sources.Slots = []domain.DeveloperSlot{{Prefer: []string{"dashboard"}}, {}}
	sources.Runs = fakeRuns{
		incomplete: []runstate.State{
			{RunID: "run-a", WorkItemID: "yoyodyne-ifd.1", Status: runstate.StatusRunning, Phase: runstate.PhaseDeveloping, StartedAt: moment.Add(-2 * time.Hour)},
			{RunID: "run-b", WorkItemID: "yoyodyne-ifd.2", Status: runstate.StatusRunning, Phase: runstate.PhaseDeveloping, StartedAt: moment.Add(-time.Hour), WorkItemLabels: []string{"dashboard"}},
		},
		prices: map[string]runstate.ItemPrice{
			"yoyodyne-ifd.1": {Runs: []runstate.RunPrice{{RunID: "run-a", CostUSD: 1}}},
			"yoyodyne-ifd.2": {Runs: []runstate.RunPrice{{RunID: "run-b", CostUSD: 2}}},
		},
	}
	standing := ReadStanding(context.Background(), sources)
	if len(standing.DeveloperSlots) != 3 {
		t.Fatalf("developer slots = %+v, want the three configured", standing.DeveloperSlots)
	}
	if standing.Running[1].Slot != 1 || standing.Running[0].Slot != 2 {
		t.Fatalf("running = %+v, want the dashboard run in slot 1 and the other in slot 2", standing.Running)
	}
	rendered := standing.Render()
	for _, want := range []string{
		"  yoyodyne-ifd.1 (not in the tracker) — developing, 2h00m elapsed, $1.00 so far, in developer slot 2\n",
		"  yoyodyne-ifd.2 (not in the tracker) — developing, 1h00m elapsed, $2.00 so far, in developer slot 1 (prefers the dashboard label)\n",
		"  developer slot 3 is free and prefers no label\n",
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("rendered:\n%s\nmissing: %q", rendered, want)
		}
	}
	// The brief rendering keeps the head and drops the slots with the entries.
	if brief := standing.RenderBrief(); strings.Contains(brief, "  developer slot") || strings.Contains(brief, "in developer slot") {
		t.Fatalf("brief rendering names slots:\n%s", brief)
	}
}

func TestAFreePreferringSlotIsNamedUnderAnEmptyRunningLine(t *testing.T) {
	t.Parallel()
	sources := quietSources()
	sources.Capacity = 2
	sources.Slots = []domain.DeveloperSlot{{}, {Prefer: []string{"reliability", "dashboard"}}}
	standing := ReadStanding(context.Background(), sources)
	rendered := standing.Render()
	want := "Running: nothing\n  developer slot 1 is free and prefers no label\n  developer slot 2 is free and prefers the reliability or dashboard labels\n"
	if !strings.HasPrefix(rendered, want) {
		t.Fatalf("rendered:\n%s\nwant it to open with:\n%s", rendered, want)
	}
}

// A project whose slots prefer nothing reads on the running line exactly as it
// did, and still carries every slot, said as preferring no label, for the
// dashboard to list.
func TestSlotsPreferringNothingAreCarriedButNotNamedOnTheLine(t *testing.T) {
	t.Parallel()
	sources := quietSources()
	sources.Capacity = 2
	sources.Slots = []domain.DeveloperSlot{{}, {}}
	sources.Runs = fakeRuns{incomplete: []runstate.State{
		{RunID: "run-a", WorkItemID: "yoyodyne-ifd.1", Status: runstate.StatusRunning, Phase: runstate.PhaseDeveloping, StartedAt: moment.Add(-time.Hour)},
	}}
	standing := ReadStanding(context.Background(), sources)
	if len(standing.DeveloperSlots) != 2 || standing.DeveloperSlots[1].Says != "developer slot 2 is free and prefers no label" {
		t.Fatalf("developer slots = %+v, want both carried, the free one said as preferring no label", standing.DeveloperSlots)
	}
	if got := standing.Running[0].SlotSays; got != "in developer slot 1, which prefers no label" {
		t.Fatalf("slot says = %q, want the run's slot said as preferring no label", got)
	}
	if rendered := standing.Render(); strings.Contains(rendered, "  developer slot") || strings.Contains(rendered, "in developer slot") {
		t.Fatalf("rendered names slots:\n%s", rendered)
	}
}

// Every slot carries its preference in words for the dashboard: a run's slot
// with what it prefers, a slot with no preference said so, and an idle slot
// listed with its preference.
func TestEverySlotIsSaidWithItsPreferenceInWords(t *testing.T) {
	t.Parallel()
	sources := quietSources()
	sources.Capacity = 3
	sources.Slots = []domain.DeveloperSlot{{Prefer: []string{"reliability"}}, {Prefer: []string{"usability", "product", "performance"}}, {}}
	sources.Runs = fakeRuns{incomplete: []runstate.State{
		{RunID: "run-a", WorkItemID: "yoyodyne-ifd.1", Status: runstate.StatusRunning, Phase: runstate.PhaseDeveloping, StartedAt: moment.Add(-2 * time.Hour), WorkItemLabels: []string{"reliability"}},
		{RunID: "run-b", WorkItemID: "yoyodyne-ifd.2", Status: runstate.StatusRunning, Phase: runstate.PhaseDeveloping, StartedAt: moment.Add(-time.Hour)},
	}}
	standing := ReadStanding(context.Background(), sources)
	says := map[string]string{}
	for _, run := range standing.Running {
		says[run.RunID] = run.SlotSays
	}
	if says["run-a"] != "in developer slot 1, which prefers the reliability label" || says["run-b"] != "in developer slot 3, which prefers no label" {
		t.Fatalf("runs' slots = %v", says)
	}
	want := []string{
		"developer slot 1, which prefers the reliability label",
		"developer slot 2 is free and prefers the usability, product or performance labels",
		"developer slot 3, which prefers no label",
	}
	if len(standing.DeveloperSlots) != len(want) {
		t.Fatalf("developer slots = %+v", standing.DeveloperSlots)
	}
	for index, slot := range standing.DeveloperSlots {
		if slot.Says != want[index] {
			t.Errorf("slot %d says %q, want %q", index+1, slot.Says, want[index])
		}
	}
}

// Runs that could not be read leave the slots unsaid rather than reported free.
func TestSlotsAreNotReportedFreeOverRunsNobodyCouldRead(t *testing.T) {
	t.Parallel()
	sources := quietSources()
	sources.Capacity = 1
	sources.Slots = []domain.DeveloperSlot{{Prefer: []string{"dashboard"}}}
	sources.Runs = fakeRuns{failIncomplete: context.DeadlineExceeded}
	standing := ReadStanding(context.Background(), sources)
	if standing.DeveloperSlots != nil {
		t.Fatalf("developer slots = %+v, want none over runs that could not be read", standing.DeveloperSlots)
	}
}

// A run paused on work its item waits on holds no developer slot, so status says
// it as paused rather than running and counts the slot it gave back as free. On
// 2026-09-27 such a run read as running for nineteen hours while it held the
// only slot a ready queue could have used.
func TestARunPausedOnADependencyIsSaidAsPausedAndItsSlotAsFree(t *testing.T) {
	t.Parallel()
	sources := quietSources()
	sources.Capacity = 2
	sources.Slots = []domain.DeveloperSlot{{Prefer: []string{"dashboard"}}, {}}
	sources.Runs = fakeRuns{
		incomplete: []runstate.State{
			{RunID: "run-a", WorkItemID: "yoyodyne-ifd.1", Status: runstate.StatusRunning, Phase: runstate.PhaseDeveloping, StartedAt: moment.Add(-2 * time.Hour)},
			{
				RunID: "run-b", WorkItemID: "yoyodyne-ifd.428.34", Status: runstate.StatusRunning, Phase: runstate.PhaseChecking,
				StartedAt: moment.Add(-20 * time.Hour), UpdatedAt: moment.Add(-19 * time.Hour),
				DependencyPause: &runstate.DependencyPause{Blockers: []string{"yoyodyne-ifd.398"}},
			},
		},
	}
	standing := ReadStanding(context.Background(), sources)
	if len(standing.Running) != 1 || standing.Running[0].RunID != "run-a" {
		t.Fatalf("running = %+v, want only the run holding a slot", standing.Running)
	}
	if len(standing.PausedRuns) != 1 || standing.PausedRuns[0].RunID != "run-b" || standing.PausedRuns[0].WaitingOn != "yoyodyne-ifd.398" {
		t.Fatalf("paused runs = %+v, want the dependency-paused run naming what it waits on", standing.PausedRuns)
	}
	free := 0
	for _, slot := range standing.DeveloperSlots {
		if slot.Free() {
			free++
		}
	}
	if free != 1 {
		t.Fatalf("developer slots = %+v, want the slot the paused run gave back counted free", standing.DeveloperSlots)
	}
	rendered := standing.Render()
	for _, want := range []string{
		"Running (1 of 2 developer slots taken: 1 developing):\n",
		"Waiting, not being worked on (1 run, holding no developer slot):\n",
		"  yoyodyne-ifd.428.34 (not in the tracker) — waiting on other work it depends on: yoyodyne-ifd.398 (not in the tracker); since " + standing.PausedRuns[0].WaitingSince.Local().Format("2006-01-02 15:04 MST") + "\n",
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("rendered:\n%s\nmissing: %q", rendered, want)
		}
	}
	if brief := standing.RenderBrief(); !strings.Contains(brief, "Waiting, not being worked on (1 run, holding no developer slot)\n") {
		t.Fatalf("brief rendering:\n%s\nwant the paused head kept", brief)
	}
}

// A run whose review waits on the reading guard hold holds no developer slot,
// and status says it as paused on that hold, not on unfinished work.
func TestARunWaitingOnTheReadingGuardHoldIsSaidAsPausedOnIt(t *testing.T) {
	t.Parallel()
	sources := quietSources()
	sources.Capacity = 1
	sources.Slots = []domain.DeveloperSlot{{}}
	sources.Runs = fakeRuns{
		incomplete: []runstate.State{{
			RunID: "run-b", WorkItemID: "yoyodyne-wyr7", Status: runstate.StatusRunning, Phase: runstate.PhaseReviewing,
			StartedAt: moment.Add(-3 * time.Hour), UpdatedAt: moment.Add(-2 * time.Hour),
			ReadingGuardWait: &runstate.ReadingGuardWait{Provider: domain.BackendClaudeCode, Since: moment.Add(-2 * time.Hour)},
		}},
	}
	standing := ReadStanding(context.Background(), sources)
	if len(standing.Running) != 0 || len(standing.PausedRuns) != 1 || !standing.PausedRuns[0].WaitingOnReadingGuard {
		t.Fatalf("running = %+v, paused = %+v; want the run paused on the reading guard hold", standing.Running, standing.PausedRuns)
	}
	if len(standing.DeveloperSlots) != 1 || !standing.DeveloperSlots[0].Free() {
		t.Fatalf("developer slots = %+v, want the slot the waiting run gave back counted free", standing.DeveloperSlots)
	}
	want := "  yoyodyne-wyr7 (not in the tracker) — its review is waiting on the hold on reviews on claude-code, which the installed CLI would not start with the guard in front of the reviewer's reads; it is continued once the hold lifts; since " + moment.Add(-2*time.Hour).Local().Format("2006-01-02 15:04 MST") + "\n"
	if rendered := standing.Render(); !strings.Contains(rendered, want) || strings.Contains(rendered, "unfinished work") {
		t.Fatalf("rendered:\n%s\nwant: %q", rendered, want)
	}
}

// A confirmed document's landing is running, not paused, and holds no developer
// slot: it is listed with the running runs and every developer slot beside it
// reads free.
func TestADocumentLandingIsSaidAsRunningAndHoldsNoDeveloperSlot(t *testing.T) {
	t.Parallel()
	sources := quietSources()
	sources.Capacity = 1
	sources.Slots = []domain.DeveloperSlot{{Prefer: []string{"dashboard"}}}
	sources.Runs = fakeRuns{
		incomplete: []runstate.State{{
			RunID: "run-document", WorkItemID: "run-document", Status: runstate.StatusRunning, Phase: runstate.PhaseChecking,
			StartedAt: moment.Add(-time.Minute), Document: &runstate.DocumentPublication{WriteID: "document-4.1"},
		}},
	}
	standing := ReadStanding(context.Background(), sources)
	if len(standing.Running) != 1 || standing.Running[0].RunID != "run-document" || len(standing.PausedRuns) != 0 {
		t.Fatalf("running = %+v, paused = %+v; want the landing running", standing.Running, standing.PausedRuns)
	}
	if len(standing.DeveloperSlots) != 1 || !standing.DeveloperSlots[0].Free() {
		t.Fatalf("developer slots = %+v, want the one slot free beside the landing", standing.DeveloperSlots)
	}
}

// holdingRuns is a run store that lists what holds each developer slot, as
// runstate.Store.SlotHolders does.
type holdingRuns struct {
	fakeRuns
}

func (holdingRuns) SlotHolders(states []runstate.State, now time.Time) []runstate.SlotHolder {
	holders := make([]runstate.SlotHolder, 0, len(states))
	for _, state := range states {
		holders = append(holders, runstate.SlotHolder{Slot: 1, RunID: state.RunID, WorkItemID: state.WorkItemID, Since: state.StartedAt, Says: "counted"})
	}
	return holders
}

// What holds each developer slot is read off the runs in flight by the store's
// own rule, whatever the slots prefer, so it is there to be shown where no
// slot prefers anything.
func TestTheStandingCarriesWhatHoldsEachDeveloperSlot(t *testing.T) {
	t.Parallel()
	sources := quietSources()
	sources.Capacity = 1
	sources.Runs = holdingRuns{fakeRuns{incomplete: []runstate.State{
		{RunID: "run-a", WorkItemID: "yoyodyne-ifd.1", Status: runstate.StatusRunning, Phase: runstate.PhaseDeveloping, StartedAt: moment.Add(-time.Hour)},
	}}}
	standing := ReadStanding(context.Background(), sources)
	if len(standing.SlotHolders) != 1 || standing.SlotHolders[0].RunID != "run-a" || standing.SlotHoldersProblem != "" {
		t.Fatalf("SlotHolders = %+v, problem %q; want run-a listed", standing.SlotHolders, standing.SlotHoldersProblem)
	}
}

// A dedicated slot's running line says whether its run is on the label's work
// or outside it because none was ready, and a free dedicated slot is said as
// kept for its label rather than preferring it.
func TestADedicatedSlotSaysWhetherItsRunIsOnItsLabel(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name   string
		labels []string
		want   string
	}{
		{"on-label", []string{"team-development"}, "in developer slot 1 (kept for the team-development label), working on work carrying the team-development label\n"},
		{"outside", nil, "in developer slot 1 (kept for the team-development label), working outside the team-development label because none of its work was ready\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			// One slot, so the run is read into it whatever it carries.
			sources := quietSources()
			sources.Capacity = 1
			sources.Slots = []domain.DeveloperSlot{{Prefer: []string{"team-development"}, Dedicated: true}}
			sources.Runs = fakeRuns{
				incomplete: []runstate.State{
					{RunID: "run-a", WorkItemID: "yoyodyne-ifd.1", Status: runstate.StatusRunning, Phase: runstate.PhaseDeveloping, StartedAt: moment.Add(-time.Hour), WorkItemLabels: test.labels},
				},
				prices: map[string]runstate.ItemPrice{"yoyodyne-ifd.1": {Runs: []runstate.RunPrice{{RunID: "run-a", CostUSD: 1}}}},
			}
			rendered := ReadStanding(context.Background(), sources).Render()
			if !strings.Contains(rendered, test.want) {
				t.Fatalf("rendered:\n%s\nmissing: %q", rendered, test.want)
			}
		})
	}

	sources := quietSources()
	sources.Capacity = 2
	sources.Slots = []domain.DeveloperSlot{{}, {Prefer: []string{"team-development"}, Dedicated: true}}
	if rendered := ReadStanding(context.Background(), sources).Render(); !strings.Contains(rendered, "  developer slot 2 is free and kept for the team-development label\n") {
		t.Fatalf("rendered:\n%s\nwant the free dedicated slot said as kept for its label", rendered)
	}
}

// A run moved to another developer slot when it was taken up again says so on
// its running line — the slot it left and why — whether or not any slot
// prefers a label, so the move is never silent; a run never moved says nothing
// more than it did.
func TestTheRunningLineSaysARunWasMovedToAnotherSlotAndWhy(t *testing.T) {
	t.Parallel()
	moved := runstate.State{RunID: "run-a", WorkItemID: "yoyodyne-ifd.1", Status: runstate.StatusRunning, Phase: runstate.PhaseDeveloping, StartedAt: moment.Add(-2 * time.Hour),
		Routing: &runstate.RunRouting{Version: runstate.RoutingVersion, Slot: &runstate.RoutedSlot{
			Number: 2, Origin: runstate.RoutingClaimed, RecordedAt: moment.Add(-time.Hour), MovedFrom: 3,
			MovedBecause: "developer slot 3 was held by run run-b when this run was taken up again, and this run keeps no endpoint pair that would make it wait for that slot",
		}}}
	still := runstate.State{RunID: "run-c", WorkItemID: "yoyodyne-ifd.3", Status: runstate.StatusRunning, Phase: runstate.PhaseDeveloping, StartedAt: moment.Add(-time.Hour)}
	for name, slots := range map[string][]domain.DeveloperSlot{
		"no slot prefers a label":    {{}, {}, {}},
		"a slot is kept for a label": {{}, {}, {Prefer: []string{"team-development"}, Dedicated: true}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			sources := quietSources()
			sources.Capacity = 3
			sources.Slots = slots
			sources.Runs = fakeRuns{incomplete: []runstate.State{moved, still}}
			standing := ReadStanding(context.Background(), sources)
			rendered := standing.Render()
			var line, other string
			for _, each := range strings.Split(rendered, "\n") {
				switch {
				case strings.Contains(each, "yoyodyne-ifd.1"):
					line = each
				case strings.Contains(each, "yoyodyne-ifd.3"):
					other = each
				}
			}
			if !strings.Contains(line, "moved from developer slot 3 to developer slot 2") || !strings.Contains(line, "because developer slot 3 was held by run run-b") {
				t.Fatalf("running line %q, want it to say the run moved from slot 3 and why\nrendered:\n%s", line, rendered)
			}
			if other == "" || strings.Contains(other, "moved") {
				t.Fatalf("running line %q, want a run never moved to say nothing about a move", other)
			}
		})
	}
}

// storeHolders lists what holds each developer slot by the run store's own
// rule (runstate.Store.SlotHolders), which is what the health check carries.
type storeHolders struct {
	fakeRuns
	store *runstate.Store
}

func (s storeHolders) SlotHolders(states []runstate.State, now time.Time) []runstate.SlotHolder {
	return s.store.SlotHolders(states, now)
}

// The running line, the health check's slot holders, and each run's record
// name the same slot for every run in flight, and a slot with a run in it is
// never shown free: a run a re-run decision started, recorded in the dedicated
// slot it fell back into, reads there, not in the slot its labels would have
// read it into, and the slot it would have been read into reads free.
func TestTheRunningLineAndTheSlotHoldersNameTheSlotTheRecordNames(t *testing.T) {
	t.Parallel()
	store, err := runstate.NewStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	inSlot := func(runID, item string, slot int, labels []string, started time.Time) runstate.State {
		return runstate.State{RunID: runID, WorkItemID: item, Status: runstate.StatusRunning, Phase: runstate.PhaseDeveloping,
			StartedAt: started, WorkItemLabels: labels,
			Routing: &runstate.RunRouting{Version: runstate.RoutingVersion, Slot: &runstate.RoutedSlot{Number: slot, Origin: runstate.RoutingClaimed, RecordedAt: started}}}
	}
	runs := []runstate.State{
		inSlot("run-rerun", "yoyodyne-ifd.1", 3, nil, moment.Add(-2*time.Hour)),
		inSlot("run-pulled", "yoyodyne-ifd.2", 1, []string{"dashboard"}, moment.Add(-time.Hour)),
	}
	sources := quietSources()
	sources.Capacity = 3
	sources.Slots = []domain.DeveloperSlot{{Prefer: []string{"dashboard"}}, {}, {Prefer: []string{"team-development"}, Dedicated: true}}
	sources.Runs = storeHolders{fakeRuns: fakeRuns{incomplete: runs}, store: store}
	standing := ReadStanding(context.Background(), sources)

	recorded := map[string]int{}
	for _, run := range runs {
		recorded[run.RunID] = run.RecordedSlot()
	}
	for _, run := range standing.Running {
		if run.Slot != recorded[run.RunID] {
			t.Errorf("running line puts %s in slot %d, its record names slot %d", run.RunID, run.Slot, recorded[run.RunID])
		}
	}
	if len(standing.SlotHolders) != len(runs) {
		t.Fatalf("slot holders = %+v, want both runs", standing.SlotHolders)
	}
	for _, holder := range standing.SlotHolders {
		if holder.Slot != recorded[holder.RunID] {
			t.Errorf("slot holders put %s in slot %d, its record names slot %d", holder.RunID, holder.Slot, recorded[holder.RunID])
		}
	}
	for _, slot := range standing.DeveloperSlots {
		busy := slot.Number == 1 || slot.Number == 3
		if slot.Free() == busy {
			t.Errorf("developer slot %d free = %t, want it free only if no run records it", slot.Number, slot.Free())
		}
	}
	rendered := standing.Render()
	if strings.Contains(rendered, "developer slot 3 is free") || !strings.Contains(rendered, "developer slot 2 is free") {
		t.Fatalf("rendered:\n%s\nwant slot 3 shown taken and slot 2 shown free", rendered)
	}
}

// The count of runs in the developer slots that a slot wait states leaves out
// a document's landing and a run whose worker is gone, as the slot holders do.
func TestTheSlotCountLeavesOutRunsHoldingNoSlot(t *testing.T) {
	t.Parallel()
	running := []RunningRun{{RunID: "run-a"}, {RunID: "run-b", HoldsNoSlot: "the process that was working on it is gone"}, {RunID: "run-c", documentLanding: true}}
	if got := holdingSlots(running); got != 1 {
		t.Fatalf("holdingSlots() = %d, want only the run holding a slot", got)
	}
}

// A run waiting at its merge step for GitHub to be reachable again holds no
// developer slot, so status says it as paused, in plain words, with when it next
// tries; and the banner every surface shows says it too, because a surface that
// lists only the running runs would otherwise not show it at all.
func TestARunWaitingForGitHubIsSaidAsPausedWithItsNextTry(t *testing.T) {
	t.Parallel()
	sources := quietSources()
	sources.Capacity = 1
	sources.Slots = []domain.DeveloperSlot{{Prefer: []string{"dashboard"}}}
	since := moment.Add(-14 * time.Minute)
	next := moment.Add(3 * time.Minute)
	sources.Tracker = statusTracker{fakeTracker{byStatus: map[string][]beads.WorkItem{"": {{ID: "yoyodyne-ifd.435.43", Title: "Second MCP piece", Status: "in_progress"}}}}}
	sources.Runs = fakeRuns{
		incomplete: []runstate.State{{
			RunID: "run-merge", WorkItemID: "yoyodyne-ifd.435.43", Status: runstate.StatusRunning, Phase: runstate.PhaseIntegrating,
			StartedAt: moment.Add(-3 * time.Hour), UpdatedAt: moment.Add(-time.Minute),
			ForgeWait: &runstate.ForgeWait{
				Step:  "reading where origin's main stands before landing",
				Since: since, Tries: 4, NextTryAt: next,
				Failure: "ssh: connect to host ssh.github.com port 443: Undefined error: 0",
			},
		}},
	}
	standing := ReadStanding(context.Background(), sources)
	if len(standing.Running) != 0 {
		t.Fatalf("running = %+v, want the waiting run off the running line", standing.Running)
	}
	if len(standing.PausedRuns) != 1 || standing.PausedRuns[0].WaitingForGitHub == "" {
		t.Fatalf("paused runs = %+v, want the run waiting for GitHub", standing.PausedRuns)
	}
	if len(standing.DeveloperSlots) != 1 || !standing.DeveloperSlots[0].Free() {
		t.Fatalf("developer slots = %+v, want the slot counted free while the run waits", standing.DeveloperSlots)
	}
	nextSaid := "next try at " + next.Local().Format("15:04 MST")
	if next.Local().YearDay() != time.Now().Local().YearDay() {
		nextSaid = "next try at " + next.Local().Format("2006-01-02 15:04 MST")
	}
	rendered := standing.Render()
	for _, want := range []string{
		"Waiting, not being worked on (1 run, holding no developer slot):\n",
		"Second MCP piece (yoyodyne-ifd.435.43) — approved and waiting for GitHub to be reachable again: GitHub could not be reached while reading where origin's main stands before landing, 4 tries since ",
		nextSaid + "\n",
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("rendered:\n%s\nmissing: %q", rendered, want)
		}
	}
	// The banner names the work item by its title, with its number after it.
	if !strings.HasPrefix(standing.Paused, "Waiting for GitHub: the approved change for ") ||
		!strings.Contains(standing.Paused, "Second MCP piece (yoyodyne-ifd.435.43) is waiting for GitHub to be reachable again") ||
		!strings.Contains(standing.Paused, nextSaid) {
		t.Fatalf("banner = %q, want it to say the run is waiting for GitHub and when it next tries", standing.Paused)
	}
}
