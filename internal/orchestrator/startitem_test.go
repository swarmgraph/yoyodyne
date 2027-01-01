package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
	"github.com/mason-bryant/yoyodyne/internal/workflow/handoffs"
	"github.com/mason-bryant/yoyodyne/internal/workflow/handoffs/crossing"
)

const (
	startedItem            = "yoyodyne-ifd.430.81"
	startDecisionReasoning = "the pull of ready work is failing, and this item is the fix for it"
)

// listingFailsTracker answers the single-item read and takes notes, and fails
// every listing, which is the tracker as it stood while the pull of ready work
// failed.
type listingFailsTracker struct {
	mu       sync.Mutex
	items    map[string]beads.WorkItem
	notes    map[string][]string
	listings int
}

func newListingFailsTracker(items ...beads.WorkItem) *listingFailsTracker {
	tracker := &listingFailsTracker{items: map[string]beads.WorkItem{}, notes: map[string][]string{}}
	for _, item := range items {
		tracker.items[item.ID] = item
	}
	return tracker
}

func (t *listingFailsTracker) Show(_ context.Context, id string) (beads.WorkItem, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	item, found := t.items[id]
	if !found {
		return beads.WorkItem{}, fmt.Errorf("%w: Issue %s not found", beads.ErrNoSuchWorkItem, id)
	}
	return item, nil
}

func (t *listingFailsTracker) RecordOutcome(_ context.Context, id, notes string) (beads.WorkItem, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.notes[id] = append(t.notes[id], notes)
	return t.items[id], nil
}

func (t *listingFailsTracker) Ready(context.Context) ([]beads.WorkItem, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.listings++
	return nil, errors.New("bd ready: the tracker did not answer")
}

func (t *listingFailsTracker) List(context.Context, string) ([]beads.WorkItem, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.listings++
	return nil, errors.New("bd list: the tracker did not answer")
}

// startHarness is a run store, a docket, and a tracker whose listings fail,
// with the starter wired over them.
type startHarness struct {
	runs    *runstate.Store
	docket  *storeDocket
	tracker *listingFailsTracker
	mu      sync.Mutex
	started []runstate.Selection
}

func newStartHarness(t *testing.T, items ...beads.WorkItem) *startHarness {
	t.Helper()
	runs, err := runstate.NewStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	return &startHarness{runs: runs, docket: newStoreDocket(t).Over(runs), tracker: newListingFailsTracker(items...)}
}

func readyOpenItem(id string) beads.WorkItem {
	return beads.WorkItem{ID: id, Title: "The fix for the failing pull", Status: "open", Priority: 0}
}

func (h *startHarness) check() StartCheck {
	return StartCheck{Items: h.tracker, Runs: h.runs, Docket: h.docket, Decisions: h.runs.Triage()}
}

// starter starts a run the way the pipeline does as far as a start decision
// can see: it records the run with its selection, says the run has begun, and
// reports it.
func (h *startHarness) starter(capacity int) ItemStarter {
	return ItemStarter{
		Check:    h.check(),
		Records:  h.runs.Triage(),
		Capacity: capacity,
		Notes:    h.tracker,
		Run: func(ctx context.Context, workItemID string, selection runstate.Selection) (Outcome, error) {
			h.mu.Lock()
			runID := fmt.Sprintf("run-%032x", len(h.started)+1)
			h.started = append(h.started, selection)
			h.mu.Unlock()
			state := stoppedState()
			state.RunID, state.WorkItemID = runID, workItemID
			state.Status, state.Phase, state.CompletedAt = runstate.StatusRunning, runstate.PhaseDeveloping, nil
			state.StartedAt, state.UpdatedAt = time.Now().UTC(), time.Now().UTC()
			state.Selection = &selection
			if err := h.runs.Create(state); err != nil {
				return Outcome{}, err
			}
			carryOutBegun(ctx)
			return Outcome{RunID: runID, WorkItemID: workItemID, Status: runstate.StatusSucceeded}, nil
		},
	}
}

func (h *startHarness) carryOut(capacity int) *CarryOut {
	return &CarryOut{
		Docket:    h.docket,
		Decisions: h.runs.Triage(),
		Notes:     h.tracker,
		Reruns:    h.runs.Reruns(),
		Runs:      h.runs,
		Starts:    h.starter(capacity),
	}
}

func (h *startHarness) recordStart(t *testing.T, id string, at time.Time, slots int) error {
	t.Helper()
	return recordStartChecked(h.check(), h.runs.Triage(), id, at, slots)
}

// recordStartChecked is what the development manager's conversation does: ask
// the item's own refusals, then record the decision under the limit.
func recordStartChecked(check StartCheck, store *runstate.TriageStore, id string, at time.Time, slots int) error {
	refusal, err := check.Refuse(context.Background(), id, time.Time{})
	if err != nil {
		return err
	}
	if refusal != nil {
		return refusal
	}
	_, err = store.RecordStartDecision(context.Background(), id, runstate.TriageDecision{
		Reason:       startDecisionReasoning,
		DecidedBy:    "development manager",
		Conversation: decidedIn,
		Turn:         decidedOnTurn,
	}, at, slots)
	return err
}

// With the tracker's listings failing, a recorded start decision is offered by
// the pass, chosen into a free slot, and started, and the run and the decision
// are recorded on the item naming the development manager.
func TestAStartDecisionStartsItsItemIntoAFreeSlotWhileTheReadyListingFails(t *testing.T) {
	t.Parallel()

	harness := newStartHarness(t, readyOpenItem(startedItem))
	if err := harness.recordStart(t, startedItem, time.Now().Add(-time.Minute), 2); err != nil {
		t.Fatalf("recording the start decision: %v", err)
	}
	carrying := harness.carryOut(2)

	schedule := Schedule{}
	chosen, _, _ := Scheduler{}.nextCarryOuts(&schedule, Pull{CarryOut: carrying, Capacity: 2}, map[string]runstate.State{}, nil, nil, closedGates{}, 2, 0, nil)
	if len(chosen) != 1 || chosen[0].Decision != runstate.TriageDecisionStart || chosen[0].WorkItemID != startedItem {
		t.Fatalf("chosen = %#v, want the start decision chosen into a free slot", chosen)
	}
	carried, outcome, err := carrying.Carry(context.Background(), chosen[0])
	if err != nil || !carried.Carried || outcome.RunID == "" {
		t.Fatalf("Carry() = %+v, %+v, %v; want a run started", carried, outcome, err)
	}
	if harness.tracker.listings != 0 {
		t.Fatalf("the tracker was asked for a listing %d time(s); want the start carried out with its single-item read alone", harness.tracker.listings)
	}
	if len(harness.started) != 1 {
		t.Fatalf("started %d runs, want one", len(harness.started))
	}
	selection := harness.started[0]
	if selection.By != runstate.SelectedByDevelopmentManager || selection.StartDecision != runstate.StartDecisionKey(startedItem) ||
		!strings.Contains(selection.Reason, startDecisionReasoning) || !strings.Contains(selection.Reason, "development manager") {
		t.Fatalf("selection = %+v, want the development manager's decision, its key and her reason", selection)
	}
	// A run that starts afresh begins with its developer.
	crossing.Crossed(t, handoffs.StartDecided, decisionGives(chosen[0].Decision), handoffs.Role(domain.RoleDeveloper))
	counters, err := harness.runs.Triage().Counters(startedItem)
	if err != nil {
		t.Fatal(err)
	}
	if counters.Start == nil || counters.Start.Settled == nil || counters.Start.Settled.How != runstate.StartSettledStarted || counters.Start.Settled.RunID != outcome.RunID {
		t.Fatalf("start = %+v, want it settled as started, naming run %s", counters.Start, outcome.RunID)
	}
	notes := strings.Join(harness.tracker.notes[startedItem], "\n")
	if !strings.Contains(notes, outcome.RunID) || !strings.Contains(notes, "development manager") {
		t.Fatalf("notes = %q, want the run named as started on her decision", notes)
	}
	if later, err := carrying.Outstanding(); err != nil || len(later) != 0 {
		t.Fatalf("Outstanding() after = %v, %v; want the decision no longer offered", later, err)
	}
}

// Two passes carrying the one decision out at once start one run.
func TestOneStartDecisionCarriedOutTwiceAtOnceStartsOneRun(t *testing.T) {
	t.Parallel()

	harness := newStartHarness(t, readyOpenItem(startedItem))
	if err := harness.recordStart(t, startedItem, time.Now().Add(-time.Minute), 2); err != nil {
		t.Fatal(err)
	}
	starter := harness.starter(2)
	var wait sync.WaitGroup
	results := make([]StartResult, 2)
	for index := range results {
		wait.Add(1)
		go func(index int) {
			defer wait.Done()
			results[index], _ = starter.Start(context.Background(), StartRequest{WorkItemID: startedItem})
		}(index)
	}
	wait.Wait()
	if len(harness.started) != 1 || results[0].Started == results[1].Started {
		t.Fatalf("started %d runs, results %+v; want exactly one run started", len(harness.started), results)
	}
}

// With every slot taken the decision stands, and it starts once a slot frees.
func TestAStartDecisionStandsWhileEverySlotIsTakenAndStartsOnceOneFrees(t *testing.T) {
	t.Parallel()

	harness := newStartHarness(t, readyOpenItem(startedItem))
	if err := harness.recordStart(t, startedItem, time.Now().Add(-time.Minute), 1); err != nil {
		t.Fatal(err)
	}
	other := stoppedState()
	other.RunID, other.WorkItemID = "run-0000000000000000000000000000abcd", "yoyodyne-other"
	other.Status, other.Phase, other.CompletedAt = runstate.StatusRunning, runstate.PhaseDeveloping, nil
	if err := harness.runs.Create(other); err != nil {
		t.Fatal(err)
	}
	starter := harness.starter(1)
	result, err := starter.Start(context.Background(), StartRequest{WorkItemID: startedItem})
	if err != nil || result.Started || !result.Waits || result.Gate != runstate.TriageGateCapacity {
		t.Fatalf("Start() = %+v, %v; want a wait on a free slot", result, err)
	}
	counters, _ := harness.runs.Triage().Counters(startedItem)
	if counters.Start == nil || !counters.Start.Standing() {
		t.Fatalf("start = %+v, want the decision still standing", counters.Start)
	}

	completed := time.Now().UTC()
	other.Status, other.CompletedAt = runstate.StatusSucceeded, &completed
	if err := harness.runs.Save(other); err != nil {
		t.Fatal(err)
	}
	result, err = starter.Start(context.Background(), StartRequest{WorkItemID: startedItem})
	if err != nil || !result.Started || len(harness.started) != 1 {
		t.Fatalf("Start() = %+v, %v; want the run started once the slot freed", result, err)
	}
}

// A run another route started after the decision settles it.
func TestAStartDecisionIsSettledByARunTheOrdinaryPullStarted(t *testing.T) {
	t.Parallel()

	harness := newStartHarness(t, readyOpenItem(startedItem))
	if err := harness.recordStart(t, startedItem, time.Now().Add(-time.Hour), 2); err != nil {
		t.Fatal(err)
	}
	pulled := stoppedState()
	pulled.RunID, pulled.WorkItemID = "run-0000000000000000000000000000beef", startedItem
	pulled.StartedAt = time.Now().UTC().Add(-time.Minute)
	completed := time.Now().UTC()
	pulled.UpdatedAt, pulled.CompletedAt = completed, &completed
	if err := harness.runs.Create(pulled); err != nil {
		t.Fatal(err)
	}
	result, err := harness.starter(2).Start(context.Background(), StartRequest{WorkItemID: startedItem})
	if err != nil || result.Started || !strings.Contains(result.Settled, pulled.RunID) {
		t.Fatalf("Start() = %+v, %v; want the decision settled naming the run that started the item", result, err)
	}
	counters, _ := harness.runs.Triage().Counters(startedItem)
	if counters.Start == nil || counters.Start.Settled == nil || counters.Start.Settled.How != runstate.StartSettledStartedElsewhere || counters.Start.Settled.RunID != pulled.RunID {
		t.Fatalf("start = %+v, want it settled as started elsewhere", counters.Start)
	}
	if len(harness.started) != 0 {
		t.Fatalf("started %d runs, want none", len(harness.started))
	}
}

// A refusal that will not pass by itself settles the standing decision; one
// that can pass leaves it standing.
func TestAStartDecisionIsSettledByALastingRefusalAndKeptByAPassingOne(t *testing.T) {
	t.Parallel()

	harness := newStartHarness(t, readyOpenItem(startedItem))
	if err := harness.recordStart(t, startedItem, time.Now().Add(-time.Minute), 2); err != nil {
		t.Fatal(err)
	}
	waiting := readyOpenItem(startedItem)
	waiting.Dependencies = []beads.Dependency{{ID: "yoyodyne-blocker", Type: beads.BlocksDependency, Status: "open"}}
	harness.tracker.items[startedItem] = waiting
	result, _ := harness.starter(2).Start(context.Background(), StartRequest{WorkItemID: startedItem})
	if result.Started || !result.Waits || !strings.Contains(result.Says, "yoyodyne-blocker") {
		t.Fatalf("Start() = %+v; want a wait naming the linked work", result)
	}

	parked := readyOpenItem(startedItem)
	parked.Parking = domain.WorkItemParking("deferred until the quarter turns")
	harness.tracker.items[startedItem] = parked
	result, _ = harness.starter(2).Start(context.Background(), StartRequest{WorkItemID: startedItem})
	if result.Started || result.Waits || !strings.Contains(result.Settled, "parked") {
		t.Fatalf("Start() = %+v; want the decision settled because the item is parked", result)
	}
	counters, _ := harness.runs.Triage().Counters(startedItem)
	if counters.Start == nil || counters.Start.Settled == nil || counters.Start.Settled.How != runstate.StartSettledRefused {
		t.Fatalf("start = %+v, want it settled as refused", counters.Start)
	}
	if notes := strings.Join(harness.tracker.notes[startedItem], "\n"); !strings.Contains(notes, "parked") {
		t.Fatalf("notes = %q, want the settlement said on the item", notes)
	}
}

// Each refusal the design lists is refused when the decision is recorded, with
// its reason in plain words.
func TestAStartDecisionIsRefusedWithItsReason(t *testing.T) {
	t.Parallel()

	closed := readyOpenItem(startedItem)
	closed.Status = "closed"
	parked := readyOpenItem(startedItem)
	parked.Parking = domain.WorkItemParking("deferred until the quarter turns")
	conversation := readyOpenItem(startedItem)
	conversation.Executor = "conversation:architect"
	design := readyOpenItem(startedItem)
	design.Labels = []string{domain.NeedsDesignLabel}
	linked := readyOpenItem(startedItem)
	linked.Dependencies = []beads.Dependency{{ID: "yoyodyne-blocker", Type: beads.BlocksDependency, Status: "in_progress"}}

	stopped := stoppedState()
	stopped.WorkItemID = startedItem
	running := stoppedState()
	running.WorkItemID = startedItem
	running.Status, running.CompletedAt = runstate.StatusRunning, nil

	cases := []struct {
		name    string
		item    *beads.WorkItem
		run     *runstate.State
		docket  func(*storeDocket)
		says    string
		lasting bool
	}{
		{name: "does not exist", item: &beads.WorkItem{ID: "yoyodyne-somewhere-else"}, says: "does not exist", lasting: true},
		{name: "closed", item: &closed, says: "is closed", lasting: true},
		{name: "parked", item: &parked, says: "is parked", lasting: true},
		{name: "carried in a role's conversation", item: &conversation, says: "carried in a role's conversation", lasting: true},
		{name: "labelled needs-design", item: &design, says: domain.NeedsDesignLabel, lasting: true},
		{name: "waiting on linked work", item: &linked, says: "waits on unfinished work it is linked to: yoyodyne-blocker"},
		{name: "a run in flight", run: &running, says: "is in flight"},
		{name: "a stop waiting for her decision", run: &stopped, docket: func(d *storeDocket) {
			if _, err := docketerOver(nil, d).RecordStoppedRun(stopped); err != nil {
				t.Fatal(err)
			}
		}, says: "still waiting for her decision"},
		{name: "held after a stopped run", run: &stopped, docket: func(d *storeDocket) {
			if _, err := docketerOver(nil, d).RecordStoppedRun(stopped); err != nil {
				t.Fatal(err)
			}
			d.WaitOn(triage.Key(triage.ClassStoppedRun, stopped.RunID), docketedNow, time.Now().Add(24*time.Hour))
		}, says: "is held after the stop of run"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			items := []beads.WorkItem{readyOpenItem(startedItem)}
			if test.item != nil {
				items = []beads.WorkItem{*test.item}
			}
			harness := newStartHarness(t, items...)
			if test.run != nil {
				if err := harness.runs.Create(*test.run); err != nil {
					t.Fatal(err)
				}
			}
			if test.docket != nil {
				test.docket(harness.docket)
			}
			err := harness.recordStart(t, startedItem, time.Now(), 2)
			var refusal *StartRefusal
			if !errors.As(err, &refusal) || !strings.Contains(refusal.Says, test.says) || refusal.Lasting != test.lasting {
				t.Fatalf("recording = %v; want refused saying %q (lasting %v)", err, test.says, test.lasting)
			}
			if counters, _ := harness.runs.Triage().Counters(startedItem); counters.Start != nil {
				t.Fatalf("start = %+v, want nothing recorded", counters.Start)
			}
		})
	}

	t.Run("past the limit of one standing per developer slot", func(t *testing.T) {
		t.Parallel()
		harness := newStartHarness(t, readyOpenItem("yoyodyne-a"), readyOpenItem("yoyodyne-b"), readyOpenItem(startedItem))
		for _, id := range []string{"yoyodyne-a", "yoyodyne-b"} {
			if err := harness.recordStart(t, id, time.Now(), 2); err != nil {
				t.Fatal(err)
			}
		}
		err := harness.recordStart(t, startedItem, time.Now(), 2)
		var limit runstate.StartLimitError
		if !errors.As(err, &limit) || !strings.Contains(err.Error(), "yoyodyne-a, yoyodyne-b") || !strings.Contains(err.Error(), "2 start decision(s) already stand") {
			t.Fatalf("recording = %v; want refused naming the two that stand", err)
		}
		// A later decision on an item that already has one replaces it rather
		// than counting against the limit.
		if err := harness.recordStart(t, "yoyodyne-a", time.Now(), 2); err != nil {
			t.Fatalf("replacing a standing decision: %v", err)
		}
	})
}
