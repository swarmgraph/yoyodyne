package orchestrator

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backlog"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// emptySlotNotes is every account of empty slots a session wrote, in order.
func emptySlotNotes(sessions *recordedSessions) []runstate.EmptySlots {
	var notes []runstate.EmptySlots
	for _, transition := range sessions.recorded() {
		if transition.emptySlots != nil {
			notes = append(notes, *transition.emptySlots)
		}
	}
	return notes
}

func operatorHold(reason string) *runstate.IntakeHold {
	return &runstate.IntakeHold{
		SchemaVersion: runstate.IntakeHoldSchemaVersion,
		ProductID:     "yoyodyne",
		HeldAt:        time.Date(2026, 11, 9, 18, 0, 0, 0, time.UTC),
		HeldBy:        runstate.IntakeHolderOperator,
		Reason:        reason,
	}
}

// A hold on new work leaves every free slot empty, and the session says so
// once, naming who placed the hold, however many polls it waits over it.
func TestAHoldOnNewWorkIsRecordedAsWhyTheSlotsStandEmpty(t *testing.T) {
	t.Parallel()

	harness := newScheduleHarness(readyItems("yoyodyne-one", "yoyodyne-two")...)
	harness.capacity = 2
	harness.held = operatorHold("checking the overnight runs")
	harness.onSleep = func(_ *scheduleHarness, sleeps int) bool { return sleeps < 3 }
	sessions := &recordedSessions{}

	if _, err := (Scheduler{Open: harness.open, Watching: true, Sleep: harness.sleep, Sessions: sessions}).Schedule(context.Background()); err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	notes := emptySlotNotes(sessions)
	if len(notes) != 1 {
		t.Fatalf("empty slot notes = %+v, want one note however many polls the hold stood over", notes)
	}
	note := notes[0]
	if note.Cause != ownership.EmptySlotHold || !strings.Contains(note.Reason, "the operator placed it — checking the overnight runs") {
		t.Fatalf("note = %+v, want the hold named with who placed it and why", note)
	}
	if len(note.Slots) != 2 || note.Slots[0] != 1 || note.Slots[1] != 2 {
		t.Fatalf("note slots = %v, want both free slots named", note.Slots)
	}
	if note.Since.IsZero() || note.Since != note.At {
		t.Fatalf("note = %+v, want since when on the first account", note)
	}
}

// Work that overlaps a run in flight is kept out by a rule, and the account
// names the item kept out and the run it overlaps.
func TestARuleKeepingOverlappingWorkOutIsRecordedWithTheItemItKeptOut(t *testing.T) {
	t.Parallel()

	claimed := beads.WorkItem{ID: "yoyodyne-epic", Title: "The whole of it", Status: "in_progress", Priority: 1}
	child := beads.WorkItem{ID: "yoyodyne-epic.2", Title: "Second half", Status: "open", Priority: 1, Parent: "yoyodyne-epic"}
	harness := newScheduleHarness(claimed, child)
	harness.capacity = 2
	harness.inFlight[claimed.ID] = runstate.State{RunID: "run-" + claimed.ID, WorkItemID: claimed.ID, Status: runstate.StatusRunning}
	harness.onSleep = func(*scheduleHarness, int) bool { return false }
	sessions := &recordedSessions{}

	if _, err := (Scheduler{Open: harness.open, Watching: true, Sleep: harness.sleep, Sessions: sessions}).Schedule(context.Background()); err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	notes := emptySlotNotes(sessions)
	if len(notes) != 1 {
		t.Fatalf("empty slot notes = %+v, want one account of the free slot", notes)
	}
	note := notes[0]
	if note.Cause != ownership.EmptySlotRule || !strings.Contains(note.Reason, child.ID) || !strings.Contains(note.Reason, "run-"+claimed.ID) {
		t.Fatalf("note = %+v, want the rule naming the item it kept out and the run it overlaps", note)
	}
	if note.Ready != 1 || len(note.Passed) != 1 || note.Passed[0].WorkItemID != child.ID || note.Passed[0].Why == "" {
		t.Fatalf("note = %+v, want the item passed over named with why", note)
	}
}

// A ready item the tree does not serve is passed over for something about the
// item, so the slot stands empty for want of an eligible item, and the
// account says why the first one was passed over.
func TestNoEligibleItemIsRecordedWithWhyTheReadyItemsWerePassedOver(t *testing.T) {
	t.Parallel()

	accounts := walkAccount([]int{3}, queueOf("yoyodyne-a", "yoyodyne-b"), []readmodel.PassedOverItem{
		{ID: "yoyodyne-a", Class: runstate.PassedOverPrerequisiteUnmet},
		{ID: "yoyodyne-b", Class: runstate.PassedOverPrerequisiteUnmet},
	}, map[string]string{"yoyodyne-a": "it asks for internal/missing.go, which the tree does not have"}, "", "", nil)
	if accounts == nil || accounts.Cause != ownership.EmptySlotNothingEligible {
		t.Fatalf("account = %+v, want no eligible item", accounts)
	}
	if accounts.Ready != 2 || len(accounts.Passed) != 2 || !strings.Contains(accounts.Reason, "internal/missing.go") {
		t.Fatalf("account = %+v, want both items passed over and the first's reason said", accounts)
	}
	if len(accounts.Slots) != 1 || accounts.Slots[0] != 3 {
		t.Fatalf("account slots = %v, want slot 3", accounts.Slots)
	}
	// Work no slot could take is no reason at all: the slot is not left empty
	// while ready work waits.
	if account := walkAccount([]int{3}, backlog.Queue{Entries: []backlog.Entry{{ID: "yoyodyne-parked"}}}, []readmodel.PassedOverItem{
		{ID: "yoyodyne-parked", Class: runstate.PassedOverParked},
	}, nil, "", "", nil); account == nil || !account.Cleared || account.Ended != runstate.EmptySlotsNoReadyWork {
		t.Fatalf("account = %+v, want it ended as no ready work over a queue with none", account)
	}
	// Ready work already in flight is not waiting.
	if account := walkAccount([]int{3}, queueOf("yoyodyne-going"), []readmodel.PassedOverItem{
		{ID: "yoyodyne-going", Class: runstate.PassedOverAlreadyInFlight},
	}, nil, "", "", nil); account == nil || !account.Cleared || account.Ended != runstate.EmptySlotsNoReadyWork {
		t.Fatalf("account = %+v, want it ended as no ready work where the only ready item is in flight", account)
	}
	// Every free slot filled is said as that.
	if account := walkAccount(nil, queueOf("yoyodyne-x"), nil, nil, "", "", nil); account == nil || !account.Cleared || account.Ended != runstate.EmptySlotsFilled {
		t.Fatalf("account = %+v, want it ended as every free slot filled", account)
	}
}

// A slot still counted as taken for a start of this session that has no run
// on record is named with the item it is counted for, once the start has had
// the time a dispatch takes to reserve its run.
func TestASlotStillCountedForAFinishedStartIsRecordedWithWhatItIsCountedFor(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 9, 20, 17, 0, 0, time.UTC)
	occupied := map[string]runstate.State{
		"yoyodyne-done":    {WorkItemID: "yoyodyne-done"},
		"yoyodyne-running": {WorkItemID: "yoyodyne-running", RunID: "run-1", Status: runstate.StatusRunning},
	}
	mine := map[string]int{"yoyodyne-done": 0, "yoyodyne-running": 1}
	started := []Started{{WorkItemID: "yoyodyne-done", Slot: 2, began: now.Add(-30 * time.Minute)}, {WorkItemID: "yoyodyne-running", Slot: 1, began: now.Add(-time.Hour)}}

	account := countedAccount(occupied, nil, mine, started, now)
	if account == nil || account.Cause != ownership.EmptySlotStillCounted {
		t.Fatalf("account = %+v, want the slot still counted", account)
	}
	if len(account.CountedFor) != 1 || account.CountedFor[0] != "yoyodyne-done" {
		t.Fatalf("account = %+v, want the item the slot is counted for carried for the surfaces to name", account)
	}
	if !strings.Contains(account.Reason, "yoyodyne-done") || len(account.Slots) != 1 || account.Slots[0] != 2 {
		t.Fatalf("account = %+v, want slot 2 named as counted for yoyodyne-done", account)
	}
	// The slot is held for a run that is starting, so it is said as held for
	// it, never as left empty.
	says := account.Says()
	for _, want := range []string{"developer slot 2 held rather than filled", "the slot is held for yoyodyne-done", "whose run is still starting"} {
		if !strings.Contains(says, want) {
			t.Errorf("says %q, want it to say %q", says, want)
		}
	}
	if strings.Contains(says, "left empty") {
		t.Errorf("says %q, want a slot held for a start not said as left empty", says)
	}
	started[0].began = now.Add(-30 * time.Second)
	if account := countedAccount(occupied, nil, mine, started, now); account != nil {
		t.Fatalf("account = %+v, want a start still reserving its run left alone", account)
	}
}

// A wait nobody named a reason for is recorded as not known, never as nothing,
// and a wait with every slot taken says so, naming what holds them.
func TestAnEmptySlotNobodyNamedIsRecordedAsNotKnown(t *testing.T) {
	t.Parallel()

	slots := newSlotAccount()
	slots.counted(1, []int{2}, nil, nil)
	account := slots.orElse(runstate.WatchIdle, "something nobody classified", false)
	if account == nil || account.Cause != ownership.EmptySlotNotKnown || strings.TrimSpace(account.Reason) == "" {
		t.Fatalf("account = %+v, want a reason recorded as not known", account)
	}
	if !strings.Contains(runstate.EmptySlots{Cause: account.Cause, Reason: account.Reason}.Says(), "could not name") {
		t.Fatalf("says = %q, want the reason said as not known", account.Says())
	}
	full := newSlotAccount()
	full.counted(0, nil, map[string]runstate.State{
		"yoyodyne-ifd.428.99.27": {WorkItemID: "yoyodyne-ifd.428.99.27", RunID: "run-6768ca4fa272988b78495592bf66c31e"},
		"yoyodyne-ifd.309":       {WorkItemID: "yoyodyne-ifd.309"},
	}, nil)
	account = full.orElse(runstate.WatchIdle, "", false)
	if account == nil || !account.Cleared || account.Ended != runstate.EmptySlotsEveryTaken || account.Taken != 2 {
		t.Fatalf("account = %+v, want every slot said as taken where none is free", account)
	}
	says := account.Says()
	for _, want := range []string{"every developer slot is counted taken", "yoyodyne-ifd.309 (started by this session, with no run on record yet)", "yoyodyne-ifd.428.99.27 (run run-6768ca4fa272988b78495592bf66c31e)"} {
		if !strings.Contains(says, want) {
			t.Errorf("says %q, want it to name %q", says, want)
		}
	}
	if account := walkAccount([]int{1}, queueOf("yoyodyne-x"), nil, nil, "", "", nil); account == nil || account.Cause != ownership.EmptySlotNotKnown {
		t.Fatalf("account = %+v, want ready work the walk never reached recorded as not known", account)
	}
}

// A pull that started the only ready item into one slot and left another
// empty has left no ready work waiting: the queue it read still lists the item
// it just took, and counting it said the second slot stood empty beside ready
// work for a reason the scheduler could not name.
func TestAnItemThisPullStartedIsNotReadyWorkLeftWaiting(t *testing.T) {
	t.Parallel()

	started := map[string]bool{"yoyodyne-e4k1": true}
	if account := walkAccount([]int{2}, queueOf("yoyodyne-e4k1"), nil, nil, "", "", started); account == nil || !account.Cleared || account.Ended != runstate.EmptySlotsNoReadyWork {
		t.Fatalf("account = %+v, want it ended as no ready work where the only ready item was just started", account)
	}
	// Another ready item beside it is still ready work waiting.
	account := walkAccount([]int{2}, queueOf("yoyodyne-e4k1", "yoyodyne-other"), nil, nil, "", "", started)
	if account == nil || account.Cleared || account.Ready != 1 {
		t.Fatalf("account = %+v, want the one item not started counted as waiting", account)
	}
}

// The session writes an account only when its reason changes, keeps since when
// over the same reason, and ends it with one cleared note.
func TestTheSessionRecordsAnEmptySlotAgainOnlyWhenTheReasonChanges(t *testing.T) {
	t.Parallel()

	clock := time.Date(2026, 11, 9, 18, 17, 0, 0, time.UTC)
	sessions := &recordedSessions{}
	session := &watchSession{to: sessions, now: func() time.Time { return clock }, schedule: &Schedule{}}
	rule := &runstate.EmptySlots{Cause: ownership.EmptySlotRule, Reason: "a rule keeps yoyodyne-a out", Slots: []int{3}, Ready: 1}

	session.emptySlots(rule)
	clock = clock.Add(time.Minute)
	session.emptySlots(rule)
	clock = clock.Add(time.Minute)
	moved := *rule
	moved.Slots = []int{2, 3}
	session.emptySlots(&moved)
	clock = clock.Add(time.Minute)
	session.emptySlots(nil)
	session.emptySlots(nil)

	notes := emptySlotNotes(sessions)
	if len(notes) != 3 {
		t.Fatalf("notes = %+v, want the first account, the account over another slot, and one clearing", notes)
	}
	if !notes[1].Since.Equal(notes[0].Since) || notes[1].At.Equal(notes[0].At) {
		t.Fatalf("notes = %+v, want the same reason to keep since when", notes)
	}
	if !notes[2].Cleared {
		t.Fatalf("last note = %+v, want the account cleared", notes[2])
	}
}

// queueOf is a queue of ready entries.
func queueOf(ids ...string) backlog.Queue {
	queue := backlog.Queue{}
	for _, id := range ids {
		queue.Entries = append(queue.Entries, backlog.Entry{ID: id, Ready: true})
	}
	return queue
}

// A pull that fills one free slot and leaves another empty, because the next
// ready item overlaps a run in flight, says why about the slot it left: a rule
// keeping that item out, over that slot alone.
func TestAPullThatFillsOneSlotSaysWhyItLeftTheOther(t *testing.T) {
	t.Parallel()

	claimed := beads.WorkItem{ID: "yoyodyne-epic", Title: "The whole of it", Status: "in_progress", Priority: 1}
	child := beads.WorkItem{ID: "yoyodyne-epic.2", Title: "Second half", Status: "open", Priority: 0, Parent: "yoyodyne-epic"}
	other := beads.WorkItem{ID: "yoyodyne-other", Title: "Something else", Status: "open", Priority: 1}
	harness := newScheduleHarness(claimed, child, other)
	harness.capacity = 3
	harness.inFlight[claimed.ID] = runstate.State{RunID: "run-" + claimed.ID, WorkItemID: claimed.ID, Status: runstate.StatusRunning}
	harness.onSleep = func(*scheduleHarness, int) bool { return false }
	sessions := &recordedSessions{}

	if _, err := (Scheduler{Open: harness.open, Watching: true, Sleep: harness.sleep, Sessions: sessions}).Schedule(context.Background()); err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if pulled := harness.pullOrder(); len(pulled) == 0 || pulled[0] != other.ID {
		t.Fatalf("pulled = %v, want the item that overlaps nothing started", pulled)
	}
	// The note is written by the pull that filled the other slot, before that
	// pull's own line, rather than left to whatever pull comes next.
	var note *runstate.EmptySlots
	for _, transition := range sessions.recorded() {
		if transition.emptySlots != nil {
			note = transition.emptySlots
			break
		}
		if strings.HasPrefix(transition.reason, "filled ") {
			t.Fatalf("the filling pull wrote %q before any account of the slot it left empty", transition.reason)
		}
	}
	if note == nil {
		t.Fatal("no empty slot note was written for the slot the pull left empty")
	}
	if note.Cause != ownership.EmptySlotRule || !strings.Contains(note.Reason, child.ID) || !strings.Contains(note.Reason, "run-"+claimed.ID) {
		t.Fatalf("note = %+v, want a rule naming the item it kept out and the run it overlaps", note)
	}
	if len(note.Slots) != 1 {
		t.Fatalf("note slots = %v, want only the slot the pull left empty", note.Slots)
	}
}

// While epic mode is on, ready work outside the named epics is not work a slot
// could take, so slots empty over only that work are not empty while ready work
// waits; a member of a named epic ready beside it still is.
func TestWorkOutsideTheNamedEpicsIsNotReadyWorkAnEmptySlotWaitsOn(t *testing.T) {
	t.Parallel()

	outside := []readmodel.PassedOverItem{
		{ID: "yoyodyne-outside-a", Class: runstate.PassedOverOutsideNamedEpics},
		{ID: "yoyodyne-outside-b", Class: runstate.PassedOverOutsideNamedEpics},
	}
	if account := walkAccount([]int{2, 4}, queueOf("yoyodyne-outside-a", "yoyodyne-outside-b"), outside, nil, "", "", nil); account == nil || !account.Cleared || account.Ended != runstate.EmptySlotsNoReadyWork {
		t.Fatalf("account = %+v, want it ended as no ready work a slot could take where every ready item is outside the named epics", account)
	}
	member := readmodel.PassedOverItem{ID: "yoyodyne-member", Class: runstate.PassedOverSequencedBehindWork, Reason: "it overlaps run-x"}
	account := walkAccount([]int{2, 4}, queueOf("yoyodyne-outside-a", "yoyodyne-member", "yoyodyne-outside-b"),
		[]readmodel.PassedOverItem{outside[0], member, outside[1]}, nil, "", "", nil)
	if account == nil || account.Cleared || account.Cause != ownership.EmptySlotRule || account.Ready != 1 {
		t.Fatalf("account = %+v, want the slots empty with the one member ready counted", account)
	}
	if len(account.Passed) != 1 || account.Passed[0].WorkItemID != member.ID || !strings.Contains(account.Reason, member.ID) {
		t.Fatalf("account = %+v, want only the member named as passed over", account)
	}
}

// A run being taken up again whose dispatch has not yet taken its slot back is
// counted against that slot, and the record of every slot taken says the slot
// is kept for it rather than calling it occupied by work in flight.
func TestASlotKeptForARunBeingTakenUpIsSaidAsKeptForIt(t *testing.T) {
	t.Parallel()

	taken := map[string]runstate.State{
		"yoyodyne-again":   {WorkItemID: "yoyodyne-again", RunID: "run-again"},
		"yoyodyne-working": {WorkItemID: "yoyodyne-working", RunID: "run-working"},
	}
	account := everyTaken(taken, map[string]bool{"yoyodyne-again": true})
	says := account.Says()
	for _, want := range []string{"yoyodyne-again (run run-again, being taken up again, so its slot is kept for it)", "yoyodyne-working (run run-working)"} {
		if !strings.Contains(says, want) {
			t.Errorf("says %q, want it to say %q", says, want)
		}
	}
	if strings.Contains(says, "yoyodyne-working (run run-working, being taken up") {
		t.Errorf("says %q, want only the run being taken up said so", says)
	}
}

// A pull that started work and kept a slot back before its walk did not fill
// every free slot, and its record says why it left the rest rather than that
// it filled them all.
func TestAPullThatFillsFewerSlotsThanItCountedFreeDoesNotSayItFilledThemAll(t *testing.T) {
	t.Parallel()

	if account := fewerFilled(slotsFilled(), 0, 0, 349); account == nil || account.Ended != runstate.EmptySlotsFilled {
		t.Fatalf("account = %+v, want a pull that filled every slot it counted free said so", account)
	}
	returned := fewerFilled(slotsFilled(), 1, 1, 348)
	if returned == nil || returned.Cleared || returned.Cause != ownership.EmptySlotRule || returned.FreeSlots != 1 || returned.Ready != 348 {
		t.Fatalf("account = %+v, want the slot left for a handed-back change said as that rule", returned)
	}
	if !strings.Contains(returned.Says(), "left for a change the merge queue handed back") {
		t.Fatalf("says %q", returned.Says())
	}
	unnamed := fewerFilled(slotsFilled(), 1, 0, 348)
	if unnamed == nil || unnamed.Cleared || unnamed.Cause != ownership.EmptySlotNotKnown || !strings.Contains(unnamed.Says(), "1 developer slot left empty with 348 ready items waiting") {
		t.Fatalf("account = %+v, want the slot left said as not known", unnamed)
	}
	if account := fewerFilled(slotsFilled(), 1, 0, 0); account == nil || account.Ended != runstate.EmptySlotsNoReadyWork {
		t.Fatalf("account = %+v, want no ready work said where none was left", account)
	}
	rule := &runstate.EmptySlots{Cause: ownership.EmptySlotRule, Reason: "a rule", Slots: []int{2}}
	if account := fewerFilled(rule, 1, 0, 3); account != rule {
		t.Fatalf("account = %+v, want an account that already names a reason kept", account)
	}
}
