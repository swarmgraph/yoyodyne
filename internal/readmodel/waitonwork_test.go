package readmodel

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backlog"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// A stoppage the development manager decided to wait on named work for is not
// one awaiting her decision: she has decided, and what moves next is that work
// landing. `yoyo status` counts it apart for as long as the work is unfinished,
// and as awaiting her decision again once it is closed (yoyodyne-ifd.428.84).
func TestAStoppageWaitingOnNamedWorkIsCountedApartFromOnesAwaitingADecision(t *testing.T) {
	t.Parallel()

	stopped := time.Date(2026, 10, 5, 12, 0, 0, 0, time.UTC)
	waiting := heldFor("run-0123456789abcdef0123456789abcdef", "the run stopped", decidedStanding{waitsOn: "yoyodyne-recovery"}, stopped)
	if waiting.WaitsOn != "yoyodyne-recovery" || waiting.Decided || !strings.Contains(waiting.Reason, "wait on yoyodyne-recovery") {
		t.Fatalf("hold = %#v, want it naming the work the wait is on", waiting)
	}
	undecided := heldFor("run-fedcba9876543210fedcba9876543210", "the run stopped", decidedStanding{}, stopped)

	holds := backlog.ReadHolds(map[string]backlog.Hold{"yoyodyne-waited": waiting, "yoyodyne-undecided": undecided})
	queue := backlog.Order([]beads.WorkItem{
		{ID: "yoyodyne-waited", Title: "waited", Status: "blocked"},
		{ID: "yoyodyne-undecided", Title: "undecided", Status: "blocked"},
		{ID: "yoyodyne-recovery", Title: "the recovery", Status: "open"},
	}, []string{"yoyodyne-recovery"}, holds, nil)

	count := func(unfinished map[string]bool) heldWork {
		work := heldWork{unfinished: unfinished}
		for _, entry := range queue.Entries {
			work.count(entry)
		}
		return work
	}
	open := count(map[string]bool{"yoyodyne-recovery": true})
	if open.awaitingWork != 1 || open.awaitingDecision != 1 {
		t.Fatalf("while the work is open: awaiting work %d, decision %d; want 1 and 1", open.awaitingWork, open.awaitingDecision)
	}
	closed := count(map[string]bool{})
	if closed.awaitingWork != 0 || closed.awaitingDecision != 2 {
		t.Fatalf("once the work is closed: awaiting work %d, decision %d; want 0 and 2", closed.awaitingWork, closed.awaitingDecision)
	}

	split := Standing{AwaitingDecision: 1, AwaitingWork: 1}.heldSplit()
	if !strings.Contains(split, "1 awaits the development manager's decision") ||
		!strings.Contains(split, "1 awaits admitted work the development manager decided to wait for") {
		t.Fatalf("heldSplit() = %q, want the two counted apart", split)
	}
}

// trackerOf answers for the work items it holds, and fails for every other.
type trackerOf map[string]beads.WorkItem

func (t trackerOf) Show(_ context.Context, id string) (beads.WorkItem, error) {
	item, found := t[id]
	if !found {
		return beads.WorkItem{}, errors.New("bd show " + id + ": database is locked")
	}
	return item, nil
}

// unansweredTracker is a tracker whose every show was killed at its bound.
type unansweredTracker struct{}

func (unansweredTracker) Show(context.Context, string) (beads.WorkItem, error) {
	return beads.WorkItem{}, fmt.Errorf("bd show: %w", beads.ErrUnanswered)
}

// A wait on named work ends when that work closes, and nothing has to record
// it ending: the hold asks the tracker as it is read. The yoyodyne-ifd.435.20
// shape is the one tested, a wait whose work closed two weeks before the hold
// was read; a wait whose work cannot be asked about says so rather than that it
// still waits, and a wait on open work reads as it always did.
func TestAWaitOnNamedWorkEndsWhenTheTrackerHoldsItClosed(t *testing.T) {
	t.Parallel()

	const item, waitsOn = "yoyodyne-ifd.435.20", "yoyodyne-ifd.435.20.1"
	stoppedAt := time.Date(2026, 10, 16, 9, 0, 0, 0, time.UTC)
	closedAt := time.Date(2026, 10, 17, 18, 30, 0, 0, time.UTC)
	stopped := preservedRun("run-a55ad7d7", item, stoppedAt)
	record := recordedDecisions{item: {WorkItemID: item, Decisions: []runstate.TriageDecision{
		{Decision: runstate.TriageDecisionWait, RunID: stopped.RunID, DecidedAt: stoppedAt.Add(time.Hour), WaitsOn: waitsOn},
	}}}
	hold := func(t *testing.T, waited WaitedOn) (string, backlog.Holds) {
		t.Helper()
		held, err := HeldForAPerson(context.Background(), fakeStoppages{runs: []runstate.State{stopped}}, record, nil, waited)
		if err != nil {
			t.Fatalf("HeldForAPerson() error = %v", err)
		}
		return heldReason(t, held, item), held
	}
	counted := func(held backlog.Holds) heldWork {
		queue := backlog.Order([]beads.WorkItem{{ID: item, Title: "the loopback sandbox", Status: "blocked"}}, nil, held, nil)
		// The status reading counts a wait as waiting while its work is among the
		// unfinished; the work is passed as unfinished here so the count turns on
		// what the hold says alone.
		work := heldWork{unfinished: map[string]bool{waitsOn: true}}
		for _, entry := range queue.Entries {
			work.count(entry)
		}
		return work
	}

	t.Run("closed", func(t *testing.T) {
		t.Parallel()
		reason, held := hold(t, trackerOf{waitsOn: {ID: waitsOn, Status: "closed", ClosedAt: closedAt}})
		for _, want := range []string{waitsOn + ", the work the development manager was waiting on, closed " + localMoment(closedAt),
			"that wait is over and the stoppage needs her decision", awaitingDecisionClause} {
			if !strings.Contains(reason, want) {
				t.Fatalf("held for %q, want it to say %q", reason, want)
			}
		}
		if strings.Contains(reason, "decided to wait on") {
			t.Fatalf("held for %q, want it no longer saying she decided to wait", reason)
		}
		if held.Decided(item) {
			t.Fatalf("held for %q as the harness's move, want it hers", reason)
		}
		if work := counted(held); work.awaitingDecision != 1 || work.awaitingWork != 0 {
			t.Fatalf("awaiting decision %d, work %d; want the stoppage counted as owing her a decision", work.awaitingDecision, work.awaitingWork)
		}
	})
	t.Run("unreadable", func(t *testing.T) {
		t.Parallel()
		reason, _ := hold(t, trackerOf{})
		for _, want := range []string{"whether " + waitsOn + " is closed could not be read", "database is locked", "cannot say whether that wait still stands"} {
			if !strings.Contains(reason, want) {
				t.Fatalf("held for %q, want it to say %q", reason, want)
			}
		}
		if strings.Contains(reason, "once it is closed the stoppage is back on her docket") {
			t.Fatalf("held for %q, want it not saying the stoppage still waits", reason)
		}
	})
	t.Run("unanswered", func(t *testing.T) {
		t.Parallel()
		reason, _ := hold(t, unansweredTracker{})
		if !strings.Contains(reason, "whether "+waitsOn+" is closed could not be read (the tracker did not answer in time)") {
			t.Fatalf("held for %q, want it saying plainly that the tracker did not answer", reason)
		}
	})
	t.Run("not wired", func(t *testing.T) {
		t.Parallel()
		if reason, _ := hold(t, nil); !strings.Contains(reason, "nothing was wired to read the tracker") {
			t.Fatalf("held for %q, want it saying nothing could ask", reason)
		}
	})
	t.Run("open", func(t *testing.T) {
		t.Parallel()
		reason, held := hold(t, trackerOf{waitsOn: {ID: waitsOn, Status: "in_progress"}})
		if !strings.HasSuffix(reason, "; "+waitStands(waitsOn)) {
			t.Fatalf("held for %q, want it closing on the wait as before", reason)
		}
		if work := counted(held); work.awaitingWork != 1 || work.awaitingDecision != 0 {
			t.Fatalf("awaiting decision %d, work %d; want the stoppage counted as waiting", work.awaitingDecision, work.awaitingWork)
		}
	})
}

// The same wait decided about the later run that carried a re-run out keeps
// its own words while the work is open, and ends the same way once the work is
// closed (the yoyodyne-ifd.429.68 shape).
func TestAWaitAboutACarriedOutRerunEndsWhenItsWorkCloses(t *testing.T) {
	t.Parallel()

	const item, waitsOn = "yoyodyne-ifd.429.68", "yoyodyne-ifd.428.41"
	decidedAt := time.Date(2026, 10, 10, 11, 8, 30, 0, time.UTC)
	closedAt := time.Date(2026, 10, 12, 16, 0, 0, 0, time.UTC)
	stopped := preservedRun("run-5d62f75e", item, decidedAt.Add(-time.Hour))
	later := runstate.State{
		RunID:           "run-91d8485f",
		WorkItemID:      item,
		Status:          runstate.StatusFailed,
		StartedAt:       decidedAt.Add(time.Minute),
		UpdatedAt:       decidedAt.Add(3 * time.Minute),
		Branch:          "yoyodyne/" + item + "/91d8485f",
		WorktreePath:    "/state/worktrees/run-91d8485f",
		BranchRemoved:   true,
		WorktreeRemoved: true,
		Failure:         "harness create isolated worktree: bd export failed with status timed_out",
	}
	record := recordedDecisions{item: {WorkItemID: item, Reruns: 1, Decisions: []runstate.TriageDecision{
		{Decision: runstate.TriageDecisionRerun, RunID: stopped.RunID, DecidedAt: decidedAt},
		{Decision: runstate.TriageDecisionWait, RunID: later.RunID, DecidedAt: decidedAt.Add(20 * time.Minute), WaitsOn: waitsOn},
	}}}
	hold := func(t *testing.T, waited WaitedOn) string {
		t.Helper()
		held, err := HeldForAPerson(context.Background(), fakeStoppages{runs: []runstate.State{stopped, later}}, record, nil, waited)
		if err != nil {
			t.Fatalf("HeldForAPerson() error = %v", err)
		}
		if held.Decided(item) {
			t.Fatalf("held as the harness's move, want the re-run read as carried out by %s", later.RunID)
		}
		return heldReason(t, held, item)
	}

	open := hold(t, trackerOf{waitsOn: {ID: waitsOn, Status: "open"}})
	if !strings.HasSuffix(open, "so the harness has nothing left to carry out and she decided to wait on "+waitsOn+
		" about that run, and once it is closed the stoppage is back on her docket for a decision") {
		t.Fatalf("held for %q, want the wait about that run worded as before", open)
	}

	closed := hold(t, trackerOf{waitsOn: {ID: waitsOn, Status: "closed", ClosedAt: closedAt}})
	for _, want := range []string{later.RunID, waitsOn + ", the work the development manager was waiting on, closed " + localMoment(closedAt),
		"that wait is over and the stoppage needs her decision"} {
		if !strings.Contains(closed, want) {
			t.Fatalf("held for %q, want it to say %q", closed, want)
		}
	}
	if strings.Contains(closed, "decided to wait on") {
		t.Fatalf("held for %q, want it no longer saying she decided to wait", closed)
	}
}

// A wait on the held item's own parent, or an item above it, can never end, so
// the hold reads as awaiting the development manager's decision and says why;
// a wait on unrelated open work reads as it always did (yoyodyne-ifd.428.99.27).
func TestAWaitOnTheHeldItemsParentOrAboveReadsAsNeedingADecision(t *testing.T) {
	t.Parallel()

	stopped := time.Date(2026, 11, 18, 11, 0, 0, 0, time.UTC)
	tracker := trackerOf{
		"yoyodyne-ifd.429.146": {ID: "yoyodyne-ifd.429.146", Status: "open", Parent: "yoyodyne-ifd.429"},
		"yoyodyne-ifd.429":     {ID: "yoyodyne-ifd.429", Status: "open"},
		"yoyodyne-ifd.435.14":  {ID: "yoyodyne-ifd.435.14", Status: "open"},
	}
	for _, test := range []struct {
		waitsOn string
		ends    bool
	}{
		{waitsOn: "yoyodyne-ifd.429", ends: true},
		{waitsOn: "yoyodyne-ifd.435.14", ends: false},
	} {
		held := map[string]backlog.Hold{
			"yoyodyne-ifd.429.146": heldFor("run-0123456789abcdef0123456789abcdef", "the run stopped", decidedStanding{waitsOn: test.waitsOn}, stopped),
		}
		endWaits(context.Background(), held, tracker)
		hold := held["yoyodyne-ifd.429.146"]
		if !test.ends {
			if hold.WaitsOn != test.waitsOn || !strings.Contains(hold.Reason, waitStands(test.waitsOn)) {
				t.Fatalf("hold = %#v, want the wait on unrelated work still standing", hold)
			}
			continue
		}
		if hold.WaitsOn != "" || !strings.Contains(hold.Reason, "that wait can never end, because yoyodyne-ifd.429.146 is under yoyodyne-ifd.429") ||
			!strings.Contains(hold.Reason, awaitingDecisionClause) || strings.Contains(hold.Reason, waitStands(test.waitsOn)) {
			t.Fatalf("hold = %#v, want it read as needing her decision, saying why the wait can never end", hold)
		}
	}
}

// A decision waiting for its item to be unparked still holds the item, so the
// item is not pulled fresh beside the decision once it is released, and the hold
// says the decision waits for the unparking rather than on the harness.
func TestADecisionWaitingOnTheUnparkingHoldsTheItemAndSaysSo(t *testing.T) {
	t.Parallel()

	stopped := time.Date(2026, 11, 15, 21, 0, 0, 0, time.UTC)
	hold := heldFor("run-0123456789abcdef0123456789abcdef", "the run stopped", decidedStanding{carryOut: false, parked: true, rerun: true}, stopped)
	if !hold.Decided || !strings.Contains(hold.Reason, "waits for the item to be unparked") {
		t.Fatalf("hold = %#v, want a decided hold saying it waits for the unparking", hold)
	}
	if strings.Contains(hold.Reason, "what is outstanding is the harness carrying that decision out") {
		t.Fatalf("hold = %#v, want it not read as owed by the harness", hold)
	}
}

// A re-run waiting for its parked item to be unparked is counted as parked work,
// never as a decision the harness owes: the backlog, the held-work count, the
// wait groups and the status line all say so. Once the item is unparked, the same
// hold is the harness's to carry out again, and is counted that way.
func TestARerunWaitingOnAParkedItemIsNotCountedAsOwedByTheHarness(t *testing.T) {
	t.Parallel()

	stopped := time.Date(2026, 11, 15, 21, 0, 0, 0, time.UTC)
	hold := heldFor("run-0123456789abcdef0123456789abcdef", "the run stopped", decidedStanding{parked: true, rerun: true}, stopped)
	if !hold.Decided || !hold.WaitsOnParking {
		t.Fatalf("hold = %#v, want a decided hold that waits on the parking", hold)
	}
	holds := backlog.ReadHolds(map[string]backlog.Hold{"yoyodyne-slack": hold})
	parked := beads.WorkItem{ID: "yoyodyne-slack", Title: "Slack calls", Status: "open", Parking: "held until the Slack route is decided"}

	queue := backlog.Order([]beads.WorkItem{parked}, nil, holds, nil)
	entry := queue.Entries[0]
	if entry.Ready || entry.AwaitingCarryOut || !entry.AwaitingUnparking {
		t.Fatalf("entry = %#v, want it held, waiting on the unparking, and not awaiting the harness's carry-out", entry)
	}
	if queue.AwaitingCarryOut() != 0 || queue.Parked() != 1 {
		t.Fatalf("awaiting carry-out %d, parked %d; want 0 and 1", queue.AwaitingCarryOut(), queue.Parked())
	}
	work := heldWork{}
	work.count(entry)
	if work.awaitingCarryOut != 0 || work.awaitingDecision != 0 {
		t.Fatalf("held work counted carry-out %d, decision %d; want neither", work.awaitingCarryOut, work.awaitingDecision)
	}
	groups := newWaitGroups(Stall{}, switches{})
	if group := groups.shape(entry, entry.HoldKind()); group.Kind != backlog.HeldParked || group.Awaiting == HeldAwaitingCarryOut || group.Mover == MoverHarness {
		t.Fatalf("group = %#v, want it grouped as parked work, not as awaiting the harness's carry-out", group)
	}
	split := Standing{AwaitingCarryOut: work.awaitingCarryOut, AwaitingDecision: work.awaitingDecision}.heldSplit()
	if strings.Contains(split, "the harness carrying out a decision already recorded") {
		t.Fatalf("heldSplit() = %q, want nothing said as owed by the harness", split)
	}

	parked.Parking = ""
	released := backlog.Order([]beads.WorkItem{parked}, nil, holds, nil).Entries[0]
	if !released.AwaitingCarryOut || released.AwaitingUnparking {
		t.Fatalf("entry = %#v, want the decision the harness's to carry out once the item is unparked", released)
	}
}

// A decision waiting for the named epics holds its item and is counted apart
// from the decisions the harness carries out at its next pull, with the harness
// still the one that moves.
func TestADecisionWaitingOnTheNamedEpicsIsCountedApart(t *testing.T) {
	t.Parallel()

	stopped := time.Date(2026, 11, 24, 9, 0, 0, 0, time.UTC)
	run := preservedRun("run-008b0e25", "yoyodyne-outside", stopped)
	run.Blocker = "a check failed"
	counters := runstate.TriageCounters{WorkItemID: run.WorkItemID, Reruns: 1,
		Decisions: []runstate.TriageDecision{{Decision: runstate.TriageDecisionRerun, RunID: run.RunID, DecidedAt: stopped.Add(time.Minute)}},
		CarryOuts: []runstate.TriageCarryOut{{Decision: runstate.TriageDecisionRerun, RunID: run.RunID, Gate: runstate.TriageGateNamedEpics, Unattempted: true, RefusedAt: stopped.Add(time.Hour)}}}
	recorded := func(string) (runstate.TriageCounters, string) { return counters, "" }
	gone := func(runstate.State) triage.Found { return triage.Found{} }
	for name, look := range map[string]Look{"change kept": asRecorded, "nothing left": gone} {
		hold := heldReasons([]runstate.State{run}, nil, recorded, nil, look)[run.WorkItemID]
		if !hold.Decided || !hold.WaitsOnNamedEpics || !strings.Contains(hold.Reason, awaitingNamedEpicsClause) {
			t.Fatalf("%s: hold = %#v, want it waiting on the named epics", name, hold)
		}
		item := beads.WorkItem{ID: run.WorkItemID, Title: "outside", Status: "open"}
		entry := backlog.Order([]beads.WorkItem{item}, nil, backlog.ReadHolds(map[string]backlog.Hold{item.ID: hold}), nil).Entries[0]
		work := heldWork{}
		work.count(entry)
		if entry.Ready || work.awaitingNamedEpics != 1 || work.awaitingCarryOut != 0 || work.awaitingDecision != 0 {
			t.Fatalf("%s: entry = %#v, counted %#v", name, entry, work)
		}
		groups := newWaitGroups(Stall{}, switches{})
		if group := groups.shape(entry, entry.HoldKind()); group.Awaiting != HeldAwaitingNamedEpics || group.Mover != MoverHarness {
			t.Fatalf("%s: group = %#v, want a group of its own with the harness moving next", name, group)
		}
		if split := (Standing{AwaitingNamedEpics: 1}).heldSplit(); !strings.Contains(split, "1 awaits the epics the operator named") || strings.Contains(split, "not carried out") {
			t.Fatalf("heldSplit() = %q", split)
		}
	}
}

// A stalled run whose decided re-run waits on the parking is held for that
// wait, and not as a run the harness continues by itself.
func TestAStalledRunWhoseRerunWaitsOnTheParkingIsHeldForTheUnparking(t *testing.T) {
	t.Parallel()

	stopped := time.Date(2026, 11, 15, 21, 0, 0, 0, time.UTC)
	stall := preservedRun("run-008b0e25", "yoyodyne-stalled", stopped)
	stall.Phase = runstate.PhaseDeveloping
	stall.BaseCommit, stall.TargetBranch, stall.ProviderSessionID = "c", "main", "session"
	stall.Environmental = &runstate.EnvironmentalRefusal{
		Cause: runstate.CauseProcessVanished, ProviderStop: runstate.ProviderStopStalled, RecordedAt: stopped, Settled: true,
	}
	if !stall.HarnessContinuesStall() {
		t.Fatal("the run is not one the harness would continue, so this shows nothing")
	}
	waiting := func(string) (runstate.TriageCounters, string) {
		return runstate.TriageCounters{WorkItemID: stall.WorkItemID, Reruns: 1,
			Decisions: []runstate.TriageDecision{{Decision: runstate.TriageDecisionRerun, RunID: stall.RunID, DecidedAt: stopped.Add(time.Minute)}},
			CarryOuts: []runstate.TriageCarryOut{{Decision: runstate.TriageDecisionRerun, RunID: stall.RunID, Gate: runstate.TriageGateParked, Waiting: true, Attempts: 1, RefusedAt: stopped.Add(time.Hour)}}}, ""
	}
	hold := heldReasons([]runstate.State{stall}, nil, waiting, nil, asRecorded)[stall.WorkItemID]
	if !hold.WaitsOnParking || !strings.Contains(hold.Reason, awaitingUnparkingClause) || strings.Contains(hold.Reason, harnessContinuesStallClause) {
		t.Fatalf("hold = %#v, want it waiting on the unparking", hold)
	}
}

// A run the harness would continue by itself after its AI session went silent
// is not continued while a decision to wait stands about that stop, so the hold
// says what the wait is on. A decided repair not yet carried out is still the
// harness's to act on.
func TestAStalledRunUnderAWaitIsHeldForWhatTheWaitNames(t *testing.T) {
	t.Parallel()

	stopped := time.Date(2026, 10, 31, 9, 0, 0, 0, time.UTC)
	decidedAt := stopped.Add(time.Hour)
	stall := preservedRun("run-61d9ee30", "yoyodyne-ifd.434.14", stopped)
	stall.Phase = runstate.PhaseDeveloping
	stall.BaseCommit, stall.TargetBranch, stall.ProviderSessionID = "c", "main", "session"
	stall.Environmental = &runstate.EnvironmentalRefusal{
		Cause: runstate.CauseProcessVanished, ProviderStop: runstate.ProviderStopStalled, RecordedAt: stopped, Settled: true,
	}
	if !stall.HarnessContinuesStall() {
		t.Fatal("the run is not one the harness would continue, so this shows nothing")
	}
	hold := func(run runstate.State, counters runstate.TriageCounters) backlog.Hold {
		counters.WorkItemID = run.WorkItemID
		return heldReasons([]runstate.State{run}, nil, decisions(map[string]runstate.TriageCounters{run.WorkItemID: counters}), nil, asRecorded)[run.WorkItemID]
	}

	const waitsOn = "yoyodyne-ifd.428.126.2.3"
	onWork := hold(stall, runstate.TriageCounters{Decisions: []runstate.TriageDecision{
		{Decision: runstate.TriageDecisionWait, RunID: stall.RunID, DecidedAt: decidedAt, WaitsOn: waitsOn},
	}})
	if onWork.Decided || onWork.WaitsOn != waitsOn || !strings.Contains(onWork.Reason, waitStands(waitsOn)) || strings.Contains(onWork.Reason, harnessContinuesStallClause) {
		t.Errorf("under a wait on work the hold is %#v, want it waiting on %s", onWork, waitsOn)
	}

	until := time.Now().AddDate(1, 0, 0)
	timed := withDecisionOnRecord(stall, runstate.TriageDecisionWait, decidedAt)
	timed.StopDecisions[0].RevisitAfter = until
	onTime := hold(timed, runstate.TriageCounters{})
	if onTime.Decided || !onTime.WaitsUntil.Equal(until) || !strings.Contains(onTime.Reason, waitsUntilSays(decidedAt, until)) || strings.Contains(onTime.Reason, harnessContinuesStallClause) {
		t.Errorf("under a wait until a time the hold is %#v, want it waiting until %s", onTime, until)
	}

	timed.StopDecisions[0].RevisitAfter = decidedAt.Add(time.Hour)
	if lapsed := hold(timed, runstate.TriageCounters{}); lapsed.Decided || !strings.Contains(lapsed.Reason, awaitingDecisionClause) {
		t.Errorf("once the time has passed the hold is %#v, want her decision owed", lapsed)
	}

	repair := hold(stall, runstate.TriageCounters{RepairGrants: 1, CommittedRounds: 2, Decisions: []runstate.TriageDecision{
		{Decision: runstate.TriageDecisionRepair, RunID: stall.RunID, DecidedAt: decidedAt},
	}})
	if !repair.Decided || !strings.Contains(repair.Reason, awaitingCarryOutClause) {
		t.Errorf("under a decided repair the hold is %#v, want it the harness's to carry out", repair)
	}

	if undecided := hold(stall, runstate.TriageCounters{}); !undecided.Decided || !strings.Contains(undecided.Reason, harnessContinuesStallClause) {
		t.Errorf("with nothing decided the hold is %#v, want the harness continuing it at the next free slot", undecided)
	}
}

// The harness resumes no approved change beside a decision to wait about its
// stop, so the hold says what the wait is on whichever way the promotion was
// stopped, and says the harness resumes it only where nothing is decided.
func TestAnApprovedChangeStoppedBeforeLandingUnderAWaitIsHeldForWhatTheWaitNames(t *testing.T) {
	t.Parallel()

	const waitsOn = "yoyodyne-slotfix"
	stopped := time.Date(2026, 10, 31, 9, 0, 0, 0, time.UTC)
	decidedAt := stopped.Add(time.Hour)
	until := time.Now().AddDate(1, 0, 0)
	for name, stop := range map[string]runstate.IntegrationStop{
		"a service did not answer":     {Cause: runstate.CauseTransportFailure},
		"the merge queue let it go":    {Cause: runstate.CauseMergeQueueReleased},
		"the harness stopped retrying": {Cause: runstate.CauseMergeQueueReleased, HarnessRefused: "its checkout is not as the harness left it"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			run := preservedRun("run-6c1b7c91", "yoyodyne-approved", stopped)
			run.ReviewDecision, run.ReviewSessionID, run.Phase = runstate.ReviewApprove, "review", runstate.PhaseIntegrating
			stop.Phase, stop.RecordedAt = runstate.PhaseIntegrating, stopped
			run.IntegrationStop = &stop
			hold := func(run runstate.State, counters runstate.TriageCounters) backlog.Hold {
				counters.WorkItemID = run.WorkItemID
				return heldReasons([]runstate.State{run}, nil, decisions(map[string]runstate.TriageCounters{run.WorkItemID: counters}), nil, asRecorded)[run.WorkItemID]
			}
			resumes := func(hold backlog.Hold) bool {
				return strings.Contains(hold.Reason, "resumes") || strings.Contains(hold.Reason, "triage resume")
			}

			onWork := hold(run, runstate.TriageCounters{Decisions: []runstate.TriageDecision{
				{Decision: runstate.TriageDecisionWait, RunID: run.RunID, DecidedAt: decidedAt, WaitsOn: waitsOn},
			}})
			if onWork.Decided || onWork.WaitsOn != waitsOn || !strings.Contains(onWork.Reason, waitStands(waitsOn)) || resumes(onWork) {
				t.Errorf("under a wait on work the hold is %#v, want it waiting on %s", onWork, waitsOn)
			}

			timed := withDecisionOnRecord(run, runstate.TriageDecisionWait, decidedAt)
			timed.StopDecisions[0].RevisitAfter = until
			onTime := hold(timed, runstate.TriageCounters{})
			if onTime.Decided || !onTime.WaitsUntil.Equal(until) || !strings.Contains(onTime.Reason, waitsUntilSays(decidedAt, until)) || resumes(onTime) {
				t.Errorf("under a wait until a time the hold is %#v, want it waiting until %s", onTime, until)
			}
			timed.StopDecisions[0].RevisitAfter = decidedAt.Add(time.Hour)
			if lapsed := hold(timed, runstate.TriageCounters{}); lapsed.Decided || !strings.Contains(lapsed.Reason, awaitingDecisionClause) || resumes(lapsed) {
				t.Errorf("once the time has passed the hold is %#v, want her decision owed", lapsed)
			}

			if undecided := hold(run, runstate.TriageCounters{}); !undecided.Decided || !resumes(undecided) {
				t.Errorf("with nothing decided the hold is %#v, want the change resumed", undecided)
			}
		})
	}
}
