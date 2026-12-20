package orchestrator

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// A run that stopped, was repaired, and stopped again has its second stop
// listed from its record alone, with no line on the docket for it. The docket
// the development manager reads still shows the item's real budget on that
// entry: what triage has spent on the item and the limits it is spent against,
// read from the item's triage record, not zeros.
func TestASecondStopListedFromItsRecordCarriesTheItemsBudget(t *testing.T) {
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
	running := stoppedState()
	running.Status, running.CompletedAt, running.Blocker, running.CheckFailure = runstate.StatusRunning, nil, "", nil
	running.UpdatedAt = running.StartedAt
	if err := runs.Create(running); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	stop := func(at time.Time) runstate.State {
		t.Helper()
		state, err := runs.Load(running.RunID)
		if err != nil {
			t.Fatalf("Load() error = %v", err)
		}
		state.Status, state.StopClass = runstate.StatusFailed, runstate.StopChecks
		state.UpdatedAt, state.CompletedAt = at, &at
		state.Blocker = "Yoyodyne stopped this item: the checks failed"
		if err := runs.Save(state); err != nil {
			t.Fatalf("Save() error = %v", err)
		}
		saved, err := runs.Load(running.RunID)
		if err != nil {
			t.Fatalf("Load() error = %v", err)
		}
		return saved
	}
	recorded := &recordedDecisions{counters: map[string]runstate.TriageCounters{
		docketedItem: {RepairGrants: 1, Reruns: 1, ReviewRounds: 3},
	}}
	docketer := func(at time.Time) Docketer {
		return Docketer{Docket: docket, Runs: runs, Decisions: recorded, Reruns: recorded,
			Caps: docketedCaps, Triage: docketedTriage, Clock: docketClockAt{at: at}}
	}

	first := running.StartedAt.Add(10 * time.Minute)
	stopped := stop(first)
	if created, err := docketer(first.Add(time.Minute)).RecordStoppedRun(stopped); err != nil || !created {
		t.Fatalf("RecordStoppedRun() = %t, %v, want the first stop docketed", created, err)
	}
	repair := triage.Closure{SchemaVersion: triage.ClosureSchemaVersion, Key: triage.Key(triage.ClassStoppedRun, running.RunID),
		ProductID: "yoyodyne", RunID: running.RunID, WorkItemID: docketedItem, Decision: runstate.TriageDecisionRepair,
		Reason: "one more go at the failing check", DecidedBy: "the development manager in conversation chat-1", ClosedAt: first.Add(2 * time.Minute)}
	if _, err := docket.Decide(repair); err != nil {
		t.Fatalf("Decide() error = %v", err)
	}
	resumed := stopped
	resumed.Status, resumed.StopClass, resumed.CompletedAt, resumed.Blocker = runstate.StatusRunning, "", nil, ""
	if err := runs.ReserveLive(context.Background(), resumed, 4); err != nil {
		t.Fatalf("ReserveLive() error = %v", err)
	}
	second := first.Add(30 * time.Minute)
	stop(second)

	built, err := docketer(second.Add(time.Hour)).Build()
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	var latest *triage.Entry
	for index := range built.Entries {
		if entry := &built.Entries[index]; entry.Stop != nil && entry.Stop.StoppedAt.Equal(second) {
			latest = entry
		}
	}
	if latest == nil {
		t.Fatalf("entries = %+v, want the second stop listed", built.Entries)
	}
	counters := latest.Counters
	if latest.CountersProblem != "" || counters.RepairGrants != 1 || counters.Reruns != 1 || counters.ReviewRounds != 3 ||
		counters.RepairGrantsCap != docketedCaps.RepairGrants || counters.RerunsCap != docketedCaps.Reruns {
		t.Fatalf("second stop's counters = %+v, problem %q, want the item's own figures against its limits", counters, latest.CountersProblem)
	}
	want := fmt.Sprintf("1 of %d repair grant(s)", docketedCaps.RepairGrants)
	if rendered := latest.Render(); !strings.Contains(rendered, want) {
		t.Fatalf("the entry does not say %q:\n%s", want, rendered)
	}
}
