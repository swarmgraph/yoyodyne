package orchestrator

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// startingCarryOut is the schedule harness's carry-out as the real one behaves
// towards a pull: it says when the run it fires has begun. A decision about a
// run in refused comes back without starting anything, as one a gate refuses
// on every pass does; every other begins, and is held until release so the
// slot it took is still taken when the pull accounts for what it passed over.
type startingCarryOut struct {
	*scheduleHarness
	refused map[string]bool
	release chan struct{}
	// accounted is what had been carried when each pull wrote up what it
	// passed over, which is the end of that pull's carrying out.
	accounted *[][]string
}

func (startingCarryOut) SaysWhenStarted() bool { return true }

func (c startingCarryOut) RecordUnattempted(ctx context.Context, poll time.Duration, passed map[string]string) ([]CarriedOut, error) {
	c.mu.Lock()
	var carried []string
	for _, task := range c.carried {
		carried = append(carried, task.RunID)
	}
	*c.accounted = append(*c.accounted, carried)
	c.mu.Unlock()
	return c.scheduleHarness.RecordUnattempted(ctx, poll, passed)
}

func (c startingCarryOut) Carry(ctx context.Context, task CarryOutTask) (CarriedOut, Outcome, error) {
	c.mu.Lock()
	c.carried = append(c.carried, task)
	c.mu.Unlock()
	carried := CarriedOut{WorkItemID: task.WorkItemID, RunID: task.RunID, Decision: task.Decision}
	if c.refused[task.RunID] {
		carried.Gate = runstate.TriageGateHarness
		carried.Problem = "the \"repair\" the development manager decided was refused by the harness's own records: run " + task.RunID + " ended carrying no durable blocker and left no change behind"
		return carried, Outcome{}, nil
	}
	carryOutBegun(ctx)
	<-c.release
	carried.Carried = true
	carried.Reason = rerunReasoning
	return carried, c.complete(task.WorkItemID), nil
}

// A decision refused on every pass is the oldest on the docket, so it is the
// one each pull fires first. It started nothing, so the slot it was given goes
// to the decision behind it in the same pull, and only the decision behind
// that is passed over for want of a slot.
func TestADecisionThatCannotStartDoesNotKeepTheSlotFromTheDecisionsBehindIt(t *testing.T) {
	t.Parallel()

	stuck := "run-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	behind := "run-bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	last := "run-cccccccccccccccccccccccccccccccc"
	harness := newScheduleHarness()
	harness.capacity = 1
	harness.outstanding = outstandingUntilAttempted(
		decidedTaskOf("yoyodyne-ifd.309", stuck), decidedTaskOf("yoyodyne-ani", behind), decidedTaskOf("yoyodyne-wj4l.1", last))
	unattempted := make(chan struct{}, 1)
	harness.unattempted = unattempted
	var accounted [][]string
	carryOut := startingCarryOut{scheduleHarness: harness, refused: map[string]bool{stuck: true}, release: make(chan struct{}), accounted: &accounted}
	open := func(ctx context.Context) (Pull, error) {
		pull, err := harness.open(ctx)
		pull.CarryOut = carryOut
		return pull, err
	}

	done := make(chan struct{})
	var err error
	go func() {
		defer close(done)
		_, err = (Scheduler{Open: open, CarryOutStartWait: time.Minute}).Schedule(context.Background())
	}()
	<-unattempted
	harness.mu.Lock()
	firstPull := accounted[0]
	passed := harness.passedOver[0]
	harness.mu.Unlock()
	close(carryOut.release)
	<-done
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}

	if len(firstPull) != 2 || firstPull[0] != stuck || firstPull[1] != behind {
		t.Fatalf("first pull carried %v, want the refused decision and then the one behind it given the slot it handed back", firstPull)
	}
	if _, kept := passed[behind]; kept {
		t.Fatalf("passed over = %#v, want the decision that was given the slot not written up as passed over", passed)
	}
	if why := passed[last]; !strings.Contains(why, "spent on 1 decision(s) ahead of it") || len(passed) != 1 {
		t.Fatalf("passed over = %#v, want only the last decision passed over, for the one slot the decision that began took", passed)
	}
}

// With no slot free, a pull still attempts one decision so the full harness is
// recorded, and what it says of the rest is that the runs in flight hold every
// slot — not that a decision ahead of them took one.
func TestADecisionPassedOverWithNoSlotFreeNamesTheRunsHoldingThem(t *testing.T) {
	t.Parallel()

	first := decidedTaskOf("yoyodyne-ifd.309", "run-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
	second := decidedTaskOf("yoyodyne-ani", "run-bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb")
	harness := newScheduleHarness()
	harness.outstanding = func(*scheduleHarness) ([]CarryOutTask, error) {
		return []CarryOutTask{first, second}, nil
	}
	schedule := Schedule{}
	chosen, passed, _ := Scheduler{}.nextCarryOuts(&schedule, Pull{CarryOut: harness, Capacity: 3}, map[string]runstate.State{}, nil, nil, closedGates{capacity: true}, 0, 0, nil)
	if len(chosen) != 1 || chosen[0].RunID != first.RunID {
		t.Fatalf("chosen = %#v, want the one attempt that records the full harness", chosen)
	}
	why := passed[second.RunID]
	if !strings.Contains(why, "no developer slot was free at this pull: all 3 are held by runs in flight") || strings.Contains(why, "spent on") {
		t.Fatalf("passed over because %q, want the runs holding the slots named rather than the decision ahead", why)
	}
}

// goneWorkers is the run store's reading of a worker, for the runs the test
// names as having no process behind them.
type goneWorkers struct {
	*scheduleHarness
	gone map[string]bool
}

func (g goneWorkers) HoldsDeveloperSlotNow(state runstate.State, _ time.Time) bool {
	return state.HoldsDeveloperSlot() && !g.gone[state.RunID]
}

// A run recorded as in flight whose worker is gone holds no slot, so a pull
// whose only slot it filled still starts ready work. The same run with its
// worker going still fills the slot.
func TestSlotsAreNotCountedFullByARunWhoseWorkerIsGone(t *testing.T) {
	t.Parallel()

	dead := "run-aaaabbbbccccddddeeeeffff00002222"
	for _, test := range []struct {
		name  string
		gone  bool
		start bool
	}{
		{name: "its worker is gone", gone: true, start: true},
		{name: "its worker is working", gone: false, start: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			harness := newScheduleHarness(readyItems("yoyodyne-ifd.500")...)
			harness.capacity = 1
			harness.inFlight["yoyodyne-ifd.400"] = runningState(dead, "yoyodyne-ifd.400")
			runs := goneWorkers{scheduleHarness: harness, gone: map[string]bool{dead: test.gone}}
			open := func(ctx context.Context) (Pull, error) {
				pull, err := harness.open(ctx)
				pull.Runs = runs
				return pull, err
			}
			schedule, err := (Scheduler{Open: open}).Schedule(context.Background())
			if err != nil {
				t.Fatalf("Schedule() error = %v", err)
			}
			started := false
			for _, run := range schedule.Started {
				started = started || run.WorkItemID == "yoyodyne-ifd.500"
			}
			if started != test.start {
				t.Fatalf("started = %#v, stopped = %q; want the ready item started %t", schedule.Started, schedule.Stopped, test.start)
			}
			if !test.start && schedule.Stopped != ScheduleCapacityFull {
				t.Fatalf("stopped = %q, want the slot the working run holds counted full", schedule.Stopped)
			}
		})
	}
}

// developingState is a run that stopped while its developer was still working,
// before any check or review judged its change, with that change kept.
func developingState() runstate.State {
	state := continuableState()
	state.Phase = runstate.PhaseDeveloping
	state.ReviewRounds = 0
	state.ReviewSummary = ""
	state.ReviewFindings = 0
	state.ReviewFindingDetails = nil
	state.CheckFailure = nil
	state.Blocker = ""
	state.Failure = "the developer could not start make vet in this worktree: You have not agreed to the Xcode license agreements."
	return state
}

// A repair decided on a run that failed at developing, with its change kept,
// is started on that change. One whose developer was handed a failing check is
// a repair like any other; one whose developer was never handed anything,
// because it stopped before any check or review judged its change, is handed
// the kept change with the stop's reason and step, and spends one attempt
// (docs/designs/stopped-runs-decisions.md, section 4).
func TestARepairOfARunFailedAtDevelopingStartsOrRecordsWhy(t *testing.T) {
	t.Parallel()

	kept := &orchestratortest.Survival{Survival: gitworktree.Survival{BranchExists: true, WorktreePresent: true}}
	t.Run("handed a failing check", func(t *testing.T) {
		t.Parallel()
		state := developingState()
		state.CheckFailure = &runstate.CheckFailure{Command: "make test", ExitCode: 1, Output: "FAIL"}
		state.Blocker = "Yoyodyne stopped this item: the repair budget was spent."
		harness := newUndecidedHarness(t, state)
		grantedAgainstTheStoppage(t, harness)
		carrying := harness.carryOut()
		continuer := harness.continuer()
		continuer.Remains = kept
		carrying.Repairer = continuer
		begun := false
		ctx := withCarryOutBegun(context.Background(), func() { begun = true })
		carried, _, err := carrying.Carry(ctx, theOneOutstanding(t, carrying))
		if err != nil {
			t.Fatalf("Carry() error = %v", err)
		}
		if !carried.Carried || len(harness.started) != 1 || !begun {
			t.Fatalf("carried = %#v, started = %#v, begun = %t; want the repair started and the pull told it began", carried, harness.started, begun)
		}
	})
	t.Run("never handed anything", func(t *testing.T) {
		t.Parallel()
		state := developingState()
		harness := newUndecidedHarness(t, state)
		grantedAgainstTheStoppage(t, harness)
		carrying := harness.carryOut()
		continuer := harness.continuer()
		continuer.Remains = kept
		carrying.Repairer = continuer
		begun := false
		ctx := withCarryOutBegun(context.Background(), func() { begun = true })
		carried, _, err := carrying.Carry(ctx, theOneOutstanding(t, carrying))
		if err != nil {
			t.Fatalf("Carry() error = %v", err)
		}
		if !carried.Carried || len(harness.started) != 1 || !begun {
			t.Fatalf("carried = %#v, started = %#v, begun = %t; want the repair of the kept change started", carried, harness.started, begun)
		}
		continued, err := harness.runs.Load(state.RunID)
		if err != nil {
			t.Fatalf("Load() error = %v", err)
		}
		if continued.Branch != state.Branch || continued.WorktreePath != state.WorktreePath || continued.Phase != runstate.PhaseDeveloping {
			t.Fatalf("continued on branch %q in %q at %s, want the kept change's own branch and worktree at the developing step", continued.Branch, continued.WorktreePath, continued.Phase)
		}
		if continued.RepairAttempts != state.RepairAttempts+1 {
			t.Fatalf("repair attempts = %d, want one spent on top of %d", continued.RepairAttempts, state.RepairAttempts)
		}
		last := continued.RepairContinuations[len(continued.RepairContinuations)-1]
		for _, want := range []string{"developing", "Xcode license", "before any check or review judged its change"} {
			if !strings.Contains(last.KeptChange, want) {
				t.Fatalf("the continuation hands the developer %q, want it to say %q", last.KeptChange, want)
			}
		}
		if last.Stall || last.CheckStage {
			t.Fatalf("continuation = %+v, want a repair rather than a stall or a check-stage continuation", last)
		}
		section := keptChangeSection(continued)
		if !strings.Contains(section, "Xcode license") || !strings.Contains(section, "still in this worktree") {
			t.Fatalf("the developer's prompt section = %q, want the stop and the kept change", section)
		}
	})
}

// A re-run tells the pull it began only once its fresh run has reserved a
// slot. One the fresh run's own start turns away — a hold met where it would
// start, or the last slot taken by another run first — has begun nothing, so
// the pull that fired it gives its slot to the decisions behind it.
func TestARerunTellsThePullItBeganOnlyOnceItsRunHoldsASlot(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name  string
		meet  func(t *testing.T, pipelined *pipelinedRerun)
		began bool
	}{
		{name: "a run that starts", began: true},
		{name: "a hold met where the fresh run would start", meet: func(t *testing.T, pipelined *pipelinedRerun) {
			if _, err := pipelined.intake.Hold(runstate.IntakeHolderOperator, "stop choosing while I reorder the queue", docketedNow); err != nil {
				t.Fatalf("Hold() error = %v", err)
			}
		}},
		{name: "the last slot taken first", meet: func(t *testing.T, pipelined *pipelinedRerun) {
			if err := pipelined.runs.Create(runningState("run-11112222333344445555666677778888", "yoyodyne-ifd.other")); err != nil {
				t.Fatalf("Create() error = %v", err)
			}
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			var pipelined *pipelinedRerun
			met := false
			pipelined = newPipelinedRerun(t, func() {
				if test.meet == nil || met {
					return
				}
				met = true
				test.meet(t, pipelined)
			})
			began := false
			ctx := withCarryOutBegun(context.Background(), func() { began = true })
			result, err := pipelined.rerunner.Rerun(ctx, RerunRequest{Run: priorRunID})
			if err != nil {
				t.Fatalf("Rerun() error = %v", err)
			}
			if began != test.began || result.Started != test.began {
				t.Fatalf("began = %t, started = %t; want the pull told the re-run began %t", began, result.Started, test.began)
			}
		})
	}
}

// slotWaitingCarryOut is the schedule harness's carry-out where every decided
// repair comes back without starting, waiting for the one developer slot its
// run keeps the endpoint pair of, as the real one reports it.
type slotWaitingCarryOut struct {
	*scheduleHarness
	slot int
}

func (slotWaitingCarryOut) SaysWhenStarted() bool { return true }

func (c slotWaitingCarryOut) Carry(_ context.Context, task CarryOutTask) (CarriedOut, Outcome, error) {
	c.mu.Lock()
	c.carried = append(c.carried, task)
	c.mu.Unlock()
	capacity := runstate.CapacityError{Limit: 3, Active: 2, Slot: c.slot, HeldBy: "run-dddddddddddddddddddddddddddddddd", Pinned: true}
	return CarriedOut{
		WorkItemID: task.WorkItemID, RunID: task.RunID, Decision: task.Decision,
		Gate: runstate.TriageGateCapacity, Waiting: true, WaitsForSlot: capacity.Slot,
		Problem: capacityWaitSays(capacity),
	}, Outcome{}, nil
}

// A decided repair that has not started a worker, because its run waits for
// the one slot it keeps, is not counted as carried out and keeps no other free
// slot from ready work: the pull that fired it gives the slot back and fills it
// from the queue in the same pull.
func TestADecidedRepairWaitingForItsOwnSlotLeavesTheFreeSlotToReadyWork(t *testing.T) {
	t.Parallel()

	waiting := decidedTaskOf("yoyodyne-ifd.434.14", "run-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
	waiting.Decision = runstate.TriageDecisionRepair
	harness := newScheduleHarness(readyItems("yoyodyne-ifd.500")...)
	harness.capacity = 1
	// The decision stands on every pull, as one waiting for its slot does, so
	// a pull that let it keep the free slot would never pull the ready item.
	harness.outstanding = func(*scheduleHarness) ([]CarryOutTask, error) {
		return []CarryOutTask{waiting}, nil
	}
	carryOut := slotWaitingCarryOut{scheduleHarness: harness, slot: 3}
	open := func(ctx context.Context) (Pull, error) {
		pull, err := harness.open(ctx)
		pull.CarryOut = carryOut
		return pull, err
	}

	// Every decision fired counts against the bound on starts, so two starts
	// are the repair's attempt and the ready item where the slot was given
	// back, and two of the repair's attempts where it was not.
	schedule, err := (Scheduler{Open: open, CarryOutStartWait: time.Minute, Limit: 2}).Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	harness.mu.Lock()
	attempted := len(harness.carried)
	harness.mu.Unlock()
	if attempted == 0 {
		t.Fatal("the decided repair was never attempted")
	}
	pulled := false
	for _, run := range schedule.Started {
		pulled = pulled || run.WorkItemID == "yoyodyne-ifd.500"
	}
	if !pulled {
		t.Fatalf("%d start(s), stopped = %q; want the ready item pulled into the slot the waiting repair gave back", len(schedule.Started), schedule.Stopped)
	}
}

// What a carry-out waiting for one particular slot records names that slot and
// why it waits, and never reads as though every slot were taken.
func TestAWaitForOneSlotNamesTheSlotAndWhy(t *testing.T) {
	t.Parallel()

	capacity := runstate.CapacityError{Limit: 3, Active: 2, Slot: 3, HeldBy: "run-dddddddddddddddddddddddddddddddd", Pinned: true}
	for name, says := range map[string]string{
		"the gate's account": capacityWaitSays(capacity),
		"the item's note":    slotTakenNote("run-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", capacity),
		"what clears it":     capacityWaitClears(capacity),
		"the put-back wait":  putBackWait(capacity),
		"the put-back note":  slotWentElsewhere(capacity),
	} {
		if !strings.Contains(says, "developer slot 3") {
			t.Errorf("%s = %q, want it to name developer slot 3", name, says)
		}
		for _, wrong := range []string{"last free developer slot", "every developer slot is occupied", "2 active"} {
			if strings.Contains(says, wrong) {
				t.Errorf("%s = %q, want no wording that reads as though no slot were free (%q)", name, says, wrong)
			}
		}
	}
	if says := capacityWaitSays(capacity); !strings.Contains(says, "endpoint pair") || !strings.Contains(says, capacity.HeldBy) {
		t.Errorf("the gate's account = %q, want it to say the run keeps the slot's endpoint pair and name the run holding the slot", says)
	}
}

// A repair decided on a run whose delivery workflow is recorded as standing in
// abandoned starts: the workflow is an observation beside the run and never a
// reason it does not go (declarative.go), so the decision is neither left
// pending nor refused for it.
func TestARepairOfARunWhoseWorkflowIsAbandonedStarts(t *testing.T) {
	t.Parallel()

	state := developingState()
	state.CheckFailure = &runstate.CheckFailure{Command: "make test", ExitCode: 1, Output: "FAIL"}
	state.Blocker = "Yoyodyne stopped this item: the repair budget was spent."
	state.WorkflowInstanceID = deliveryInstanceID(state.RunID)
	state.WorkflowDivergence = `the run performed "develop" and produced "reissued", and its instance stands in "abandoned"; the definition and the run are no longer in the same place`
	harness := newUndecidedHarness(t, state)
	grantedAgainstTheStoppage(t, harness)
	carrying := harness.carryOut()
	continuer := harness.continuer()
	continuer.Remains = &orchestratortest.Survival{Survival: gitworktree.Survival{BranchExists: true, WorktreePresent: true}}
	carrying.Repairer = continuer
	begun := false
	ctx := withCarryOutBegun(context.Background(), func() { begun = true })
	carried, _, err := carrying.Carry(ctx, theOneOutstanding(t, carrying))
	if err != nil {
		t.Fatalf("Carry() error = %v", err)
	}
	if !carried.Carried || len(harness.started) != 1 || !begun {
		t.Fatalf("carried = %#v, started = %#v, begun = %t; want the repair on the run whose workflow is abandoned started and the pull told it began", carried, harness.started, begun)
	}
}
