package mergequeuetests

// The development manager releasing the entry at the head of a merge queue,
// whatever stopped it: recorded as landed outside the queue where its approved
// commit is already on the target, or handed back to its work item, with who
// released it and why on the entry and on the item, and the queue going on.

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/testharness"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

func TestTheDevelopmentManagerReleasesAHeadEntryAlreadyOnTheTargetAsLanded(t *testing.T) {
	t.Parallel()

	f := testharness.NewPromotionFixture(t, testharness.LandLocally)
	behind := f.AdmitAnother(testharness.QueueKey, "behind", "behind.txt", "implemented behind\n")
	// The run was cut from where main stood before its change, as a real run is.
	f.Runs.(*testharness.AdmittedRun).State.BaseCommit = testharness.GitLine(t, f.Repository, "merge-base", "main", f.Entry.ApprovedHead)
	f.MergeOutsideTheQueue()
	target := f.Local("main")

	var refusal orchestrator.MergeQueueEntryRefusal
	if _, err := f.Release(orchestrator.MergeQueueRelease{EntryID: behind.EntryID, Landed: true, Reason: "wrong entry"}); !errors.As(err, &refusal) ||
		!strings.Contains(refusal.Reason, "head of the queue") {
		t.Fatalf("ReleaseHead() of the entry behind the head error = %v, want it refused as not the head", err)
	}
	if _, err := f.Release(orchestrator.MergeQueueRelease{EntryID: f.Entry.EntryID, WorkItemID: "yoyodyne-other", Landed: true, Reason: "wrong item"}); !errors.As(err, &refusal) ||
		!strings.Contains(refusal.Reason, orchestrator.MergeQueueEntryItem(f.Entry)) || !strings.Contains(refusal.Reason, "yoyodyne-other, the item the release named") {
		t.Fatalf("ReleaseHead() naming another item error = %v, want it refused naming the entry's item by what it is", err)
	}
	if _, err := f.Release(orchestrator.MergeQueueRelease{EntryID: f.Entry.EntryID, Landed: true}); err == nil {
		t.Fatal("ReleaseHead() with no reason = nil, want it refused")
	}

	released, err := f.Release(orchestrator.MergeQueueRelease{EntryID: f.Entry.EntryID, WorkItemID: f.Entry.WorkItemID, Landed: true,
		Reason: "a person merged pull request 1727 by hand, so the queue has nothing to build"})
	if err != nil || released.HandedBack == nil {
		t.Fatalf("ReleaseHead() = %#v, %v; want the entry to leave the queue as landed outside it", released, err)
	}
	handback := f.Landing().Handback
	if handback == nil || handback.Continuation != runstate.MergeQueueLandedOutside || handback.HandedBackAt == nil ||
		!strings.Contains(handback.Reason, "released from the head of the queue by "+testharness.ReleasedBy) ||
		!strings.Contains(handback.Reason, "merged pull request 1727 by hand") ||
		handback.ApprovedHead != f.Entry.ApprovedHead || handback.TargetBase != target {
		t.Fatalf("handback = %#v, want it landed outside the queue, naming who released it and why", handback)
	}
	note := f.Tracker.Item.Notes
	if !strings.Contains(note, "outside the merge queue") || !strings.Contains(note, testharness.ReleasedBy) ||
		!strings.Contains(note, "merged pull request 1727 by hand") || !f.Tracker.Closed {
		t.Fatalf("work item notes %q, closed %t; want who released it and why recorded, and the item settled", note, f.Tracker.Closed)
	}
	state, err := f.Run.Load(f.Entry.RunID)
	if err != nil || state.Integration == nil || state.Integration.TargetCommit != target {
		t.Fatalf("run integration = %#v, %v; want the approved commit recorded as integrated", state.Integration, err)
	}
	if f.Local("main") != target {
		t.Fatal("the release moved the target; it must move nothing")
	}

	// The queue goes on to the entry behind it.
	if _, err := f.Release(orchestrator.MergeQueueRelease{EntryID: f.Entry.EntryID, Landed: true, Reason: "again"}); !errors.As(err, &refusal) {
		t.Fatalf("ReleaseHead() a second time error = %v, want it refused", err)
	}
	if pass := f.Pass(testharness.QueueKey); pass.Outcome == runstate.MergeQueuePassStopped {
		t.Fatalf("Pass() after the release = %#v, want the queue to go on past the released entry", pass)
	}
	behindLanding, _, err := f.Queue.Landing(testharness.QueueKey, behind.EntryID)
	if err != nil || behindLanding.Completion == nil || !behindLanding.Completion.Whole() {
		t.Fatalf("the entry behind = %#v, %v; want it landed by the next pass", behindLanding, err)
	}
}

func TestReleasingAsLandedLeavesAClosedItemClosedAndOffersNoRepair(t *testing.T) {
	t.Parallel()

	f := testharness.NewPromotionFixture(t, testharness.LandLocally)
	repair := &testharness.RecordingRepair{}
	f.Promoter.Repair = repair
	f.MergeOutsideTheQueue()
	// A person closed the item when they merged its pull request by hand.
	f.Tracker.Item.Status = "closed"

	if _, err := f.Release(orchestrator.MergeQueueRelease{EntryID: f.Entry.EntryID, Landed: true,
		Reason: "merged by hand as pull request 1727"}); err != nil {
		t.Fatalf("ReleaseHead() error = %v", err)
	}
	if f.Tracker.Item.Status != "closed" || f.Tracker.Blocked {
		t.Fatalf("item status %q, blocked %t; want it left closed", f.Tracker.Item.Status, f.Tracker.Blocked)
	}
	if !strings.Contains(f.Tracker.Item.Notes, testharness.ReleasedBy) || !strings.Contains(f.Tracker.Item.Notes, "merged by hand as pull request 1727") {
		t.Fatalf("work item notes %q, want who released it and why recorded on the closed item", f.Tracker.Item.Notes)
	}
	if repair.Count() != 0 {
		t.Fatalf("repair given %#v, want no repair offered for a change that landed", repair.Given)
	}
}

func TestMergeQueueEntryItemNamesTheItemByWhatItIs(t *testing.T) {
	t.Parallel()

	titled := runstate.MergeQueueEntry{WorkItemID: "yoyodyne-task", WorkItemTitle: "Release the queue head"}
	if got := orchestrator.MergeQueueEntryItem(titled); got != `"Release the queue head" (yoyodyne-task)` {
		t.Errorf("MergeQueueEntryItem() = %q, want the title with the identifier after it", got)
	}
	if got := orchestrator.MergeQueueEntryItem(runstate.MergeQueueEntry{WorkItemID: "yoyodyne-task"}); got != "work item yoyodyne-task" {
		t.Errorf("MergeQueueEntryItem() with no title = %q, want it said to be a work item", got)
	}
}

func TestTheHeadReleasedIsTheEntryTheQueueWorksPastOneWaitingOnTheTarget(t *testing.T) {
	t.Parallel()

	// The target fails a check, and the change that fixes it is queued behind
	// an entry whose candidate fails the same check: the queue passes over that
	// entry while it waits for the target, so the fix is the head.
	f := testharness.NewPromotionFixture(t, testharness.LandLocally)
	f.Worker.Pipeline.Config.Checks = []string{"test -f fixed.txt"}
	fix := f.AdmitAnother(testharness.QueueKey, "fix", "fixed.txt", "fixed\n")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if verification, err := f.Worker.Work(ctx, testharness.QueueKey); err != nil || verification.Verified {
		t.Fatalf("Work() = %#v, %v; want the first entry's candidate failing", verification, err)
	}
	if generations := f.Generations(); len(generations) != 1 || !generations[0].WaitsOnTarget() {
		t.Fatalf("generations = %#v, want the first entry waiting on its target", generations)
	}

	var refusal orchestrator.MergeQueueEntryRefusal
	if _, err := f.Release(orchestrator.MergeQueueRelease{EntryID: f.Entry.EntryID, Reason: "the wrong one"}); !errors.As(err, &refusal) ||
		!strings.Contains(refusal.Reason, fix.EntryID) {
		t.Fatalf("ReleaseHead() of the waiting entry error = %v, want it refused naming the fix as the head", err)
	}
	released, err := f.Release(orchestrator.MergeQueueRelease{EntryID: fix.EntryID, WorkItemID: fix.WorkItemID,
		Reason: "the fix keeps stopping at its push and has to be handed back"})
	if err != nil || released.HandedBack == nil || released.HandedBack.Continuation != runstate.MergeQueueReleased {
		t.Fatalf("ReleaseHead() of the fix = %#v, %v; want it released as the head", released, err)
	}
	if landing := f.Landing(); landing.Handback != nil || landing.Completion != nil {
		t.Fatalf("the waiting entry's landing = %#v, want it left waiting", landing)
	}
}

func TestReleasingAsLandedIsRefusedWhereTheTargetDoesNotHoldTheChange(t *testing.T) {
	t.Parallel()

	f := testharness.NewPromotionFixture(t, testharness.LandLocally)
	var refusal orchestrator.MergeQueueEntryRefusal
	_, err := f.Release(orchestrator.MergeQueueRelease{EntryID: f.Entry.EntryID, Landed: true, Reason: "I think it merged"})
	if !errors.As(err, &refusal) || !strings.Contains(refusal.Reason, "hand it back instead") {
		t.Fatalf("ReleaseHead() as landed error = %v, want it refused because main does not hold the change", err)
	}
	if landing := f.Landing(); landing.Completion != nil || landing.Handback != nil {
		t.Fatalf("landing = %#v, want nothing recorded", landing)
	}
}

func TestTheDevelopmentManagerHandsBackAHeadEntryStoppedOnARefusedPush(t *testing.T) {
	t.Parallel()

	f, lander := testharness.PushingFixture(t)
	f.Promoter.Repair = orchestrator.MergeQueueRunHandback{Store: f.Run, Tracker: f.Tracker}
	f.Verify()
	// The queue stops at its push, and the record says the remote refused it,
	// with no hand-back written: the stop the release has to get past.
	f.Lander.Stop[runstate.MergeQueuePushCandidate] = "before"
	if _, err := f.Promote(); !errors.Is(err, testharness.ErrStopped) {
		t.Fatalf("Promote() error = %v, want the stop", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	worker, held, err := f.Landings.LeaseWorker(ctx, testharness.QueueKey)
	if err != nil || !held {
		t.Fatalf("LeaseWorker() = %t, %v", held, err)
	}
	landing := f.Landing()
	attempt := &landing.Attempts[len(landing.Attempts)-1]
	attempt.Mutations[len(attempt.Mutations)-1].Settled = &runstate.MergeQueueSettlement{
		Result: runstate.MergeQueueMutationNotMade, At: time.Now().UTC(),
		Detail: "remote rejected the push: ! [remote rejected] (protected branch hook declined)",
	}
	if err := f.Landings.RecordLanding(worker, testharness.QueueKey, landing); err != nil {
		t.Fatal(err)
	}
	_ = worker.Release()
	pushes := lander.Count()

	released, err := f.Release(orchestrator.MergeQueueRelease{EntryID: f.Entry.EntryID, WorkItemID: f.Entry.WorkItemID,
		Reason: "the remote keeps refusing the candidate branch, and the fix for that is queued behind this entry"})
	if err != nil || released.HandedBack == nil {
		t.Fatalf("ReleaseHead() = %#v, %v; want the entry handed back", released, err)
	}
	handback := f.Landing().Handback
	if handback.Continuation != runstate.MergeQueueReleased || !strings.Contains(handback.Reason, "released from the head of the queue by "+testharness.ReleasedBy) ||
		!strings.Contains(handback.Reason, "fix for that is queued behind this entry") {
		t.Fatalf("handback = %#v, want it to say who released it and why", handback)
	}
	if !f.Tracker.Blocked || !strings.Contains(f.Tracker.BlockReason, testharness.ReleasedBy) || !strings.Contains(f.Tracker.BlockReason, "fix for that is queued behind this entry") {
		t.Fatalf("work item blocked %t with %q, want it blocked saying who released it and why", f.Tracker.Blocked, f.Tracker.BlockReason)
	}
	if lander.Count() != pushes {
		t.Fatal("the release pushed the candidate; it must push nothing")
	}
	if next, err := f.Promote(); err != nil || next.Entry.EntryID != "" {
		t.Fatalf("Promote() after the release = %#v, %v; want nothing left at the head", next, err)
	}
}

// setAsideFixture is a head entry whose run ended succeeded with its checks
// passed and its change admitted, a second entry behind it, and a hand-back
// that puts set-aside runs on a real docket. The run store refuses a record
// that breaks a rule of the run's record, as the real store does.
func setAsideFixture(t *testing.T) (*testharness.PromotionFixture, testharness.ValidatingRun, runstate.MergeQueueEntry, *runstate.DocketStore) {
	t.Helper()
	f, runs, _ := testharness.ReleasedRunHandback(t)
	behind := f.AdmitAnother(testharness.QueueKey, "behind", "behind.txt", "implemented behind\n")
	store := f.Run.AdmittedRun.StateStore.(*runstate.Store)
	docket, err := runstate.NewDocketStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	docketer := &orchestrator.Docketer{Docket: docket, Runs: testharness.LatestRun{Run: f.Run}, Decisions: store.Triage(), Reruns: store.Reruns()}
	f.Promoter.Repair = orchestrator.MergeQueueRunHandback{Store: runs, Tracker: f.Tracker, Docket: docketer}
	// The entry behind passes its checks on a target without the head's change,
	// so it lands once the queue goes past the head.
	f.Worker.Pipeline.Config.Checks = []string{"test -f behind.txt"}
	return f, runs, behind, docket
}

func TestTheDevelopmentManagerSetsAsideTheHeadEntryWritingNothingToItsRun(t *testing.T) {
	t.Parallel()

	f, _, behind, docket := setAsideFixture(t)
	before := f.Run.LatestSaved()
	reason := "its run's record refuses every hand-back, and the entries behind it have waited since 01:36"

	released, err := f.Release(orchestrator.MergeQueueRelease{EntryID: f.Entry.EntryID, WorkItemID: f.Entry.WorkItemID, SetAside: true, Reason: reason})
	if err != nil || released.HandedBack == nil || !released.HandedBack.DecidedSetAside() {
		t.Fatalf("ReleaseHead() set aside = %#v, %v; want the entry set aside", released, err)
	}
	handback := f.Landing().Handback
	if handback == nil || handback.SetAsideBy != testharness.ReleasedBy || handback.SetAside != reason || handback.DocketedAt == nil ||
		handback.HandedBackAt != nil || handback.ApprovedHead != f.Entry.ApprovedHead || handback.Continuation != runstate.MergeQueueReleased {
		t.Fatalf("handback = %#v, want it set aside by %q with the reason, put on the list, and not given to the run", handback, testharness.ReleasedBy)
	}

	// Nothing was written to the run: it keeps its approval and its checks.
	if f.Run.SaveCount() != 0 {
		t.Fatalf("the run was saved %d times; a set-aside writes nothing to it", f.Run.SaveCount())
	}
	after := f.Run.LatestSaved()
	if after.Status != runstate.StatusSucceeded || after.ChecksPassed == nil || after.MergeQueue == nil ||
		after.MergeQueue.ApprovedHead != before.MergeQueue.ApprovedHead || after.Blocker != "" {
		t.Fatalf("run = %#v, want it exactly as it was, approved commit and checks kept", after)
	}

	// The run is on the development manager's list of stopped runs, naming the
	// approved commit it keeps, who set it aside, and why.
	entries, err := docket.List()
	if err != nil || len(entries) != 1 {
		t.Fatalf("docket = %#v, %v; want the run docketed once", entries, err)
	}
	listed := entries[0]
	if listed.Class != triage.ClassStoppedRun || listed.RunID != f.Entry.RunID || listed.WorkItemID != f.Entry.WorkItemID ||
		!strings.Contains(listed.Failure, f.Entry.ApprovedHead) || !strings.Contains(listed.Failure, testharness.ReleasedBy) || !strings.Contains(listed.Failure, reason) {
		t.Fatalf("docket entry = %#v, want the stopped run naming its approved commit, who set it aside, and why", listed)
	}
	// It is marked as the set-aside of this queue entry and carries no stop, so
	// the listing never takes it for one of the run's stops.
	if listed.SetAside == nil || listed.SetAside.EntryID != f.Entry.EntryID || listed.SetAside.By != testharness.ReleasedBy || listed.Stop != nil ||
		listed.Key != triage.Key(triage.ClassStoppedRun, f.Entry.RunID) {
		t.Fatalf("docket entry = %#v, want it keyed on the run and marked as the set-aside of entry %s", listed, f.Entry.EntryID)
	}
	if note := f.Tracker.Item.Notes; !strings.Contains(note, testharness.ReleasedBy) || !strings.Contains(note, reason) || f.Tracker.Blocked {
		t.Fatalf("work item notes %q, blocked %t; want a note saying who set it aside and why", note, f.Tracker.Blocked)
	}

	// The queue goes on to the entry behind it at its next pass.
	if pass := f.Pass(testharness.QueueKey); pass.Outcome == runstate.MergeQueuePassStopped {
		t.Fatalf("Pass() after the set-aside = %#v, want the queue to go on", pass)
	}
	behindLanding, _, err := f.Queue.Landing(testharness.QueueKey, behind.EntryID)
	if err != nil || behindLanding.Completion == nil || !behindLanding.Completion.Whole() {
		t.Fatalf("the entry behind = %#v, %v; want it landed by the next pass", behindLanding, err)
	}
	if f.Run.SaveCount() != 0 {
		t.Fatal("a pass after the set-aside wrote to the set-aside run")
	}
	if again, err := docket.List(); err != nil || len(again) != 1 {
		t.Fatalf("docket after the pass = %#v, %v; want the run listed once", again, err)
	}
}

func TestASetAsideIsRefusedForAnEntryTheQueueIsNotStoppedOnOrDoesNotHave(t *testing.T) {
	t.Parallel()

	f, _, behind, docket := setAsideFixture(t)
	var refusal orchestrator.MergeQueueEntryRefusal
	if _, err := f.Release(orchestrator.MergeQueueRelease{EntryID: behind.EntryID, SetAside: true, Reason: "the wrong one"}); !errors.As(err, &refusal) ||
		!strings.Contains(refusal.Reason, "only the head holds the queue back") || !strings.Contains(refusal.Reason, f.Entry.EntryID) {
		t.Fatalf("ReleaseHead() set aside of the entry behind the head error = %v, want it refused naming the head", err)
	}
	if _, err := f.Release(orchestrator.MergeQueueRelease{EntryID: "mqe-nothing", SetAside: true, Reason: "no such entry"}); err == nil ||
		!strings.Contains(err.Error(), "admits no entry mqe-nothing") {
		t.Fatalf("ReleaseHead() set aside of an entry the queue does not have error = %v, want it refused saying so", err)
	}
	if _, err := f.Release(orchestrator.MergeQueueRelease{EntryID: f.Entry.EntryID, SetAside: true, Landed: true, Reason: "both"}); err == nil {
		t.Fatal("ReleaseHead() set aside and landed = nil, want it refused")
	}
	if _, err := f.Release(orchestrator.MergeQueueRelease{EntryID: f.Entry.EntryID, SetAside: true}); err == nil {
		t.Fatal("ReleaseHead() set aside with no reason = nil, want it refused")
	}
	// A change the target already carries is recorded as landed, not set aside.
	f.MergeOutsideTheQueue()
	if _, err := f.Release(orchestrator.MergeQueueRelease{EntryID: f.Entry.EntryID, SetAside: true, Reason: "merged by hand"}); !errors.As(err, &refusal) ||
		!strings.Contains(refusal.Reason, "record it as landed instead") {
		t.Fatalf("ReleaseHead() set aside of a landed change error = %v, want it refused pointing at landed", err)
	}
	for _, id := range []string{f.Entry.EntryID, behind.EntryID} {
		if landing, _, err := f.Queue.Landing(testharness.QueueKey, id); err != nil || landing.Handback != nil {
			t.Fatalf("landing of %s = %#v, %v; want nothing recorded by a refused set-aside", id, landing, err)
		}
	}
	if entries, err := docket.List(); err != nil || len(entries) != 0 {
		t.Fatalf("docket = %#v, %v; want nothing listed by a refused set-aside", entries, err)
	}
}

func TestASetAsideWhoseListCannotBeWrittenIsFinishedByALaterPass(t *testing.T) {
	t.Parallel()

	f, runs, behind, docket := setAsideFixture(t)
	repair := f.Promoter.Repair.(orchestrator.MergeQueueRunHandback)
	// The tracker cannot be reached when the set-aside is recorded.
	f.Promoter.Repair = orchestrator.MergeQueueRunHandback{Store: runs, Tracker: unreachableTracker{f.Tracker}, Docket: repair.Docket}
	released, err := f.Release(orchestrator.MergeQueueRelease{EntryID: f.Entry.EntryID, SetAside: true, Reason: "cannot be handed back"})
	if err != nil || released.HandedBack == nil || released.HandedBack.DocketedAt != nil {
		t.Fatalf("ReleaseHead() set aside = %#v, %v; want it recorded with the list still to write", released, err)
	}
	f.Promoter.Repair = repair
	f.Pass(testharness.QueueKey)
	if handback := f.Landing().Handback; handback == nil || handback.DocketedAt == nil {
		t.Fatalf("handback after the pass = %#v, want the list written by the pass", handback)
	}
	if entries, err := docket.List(); err != nil || len(entries) != 1 {
		t.Fatalf("docket = %#v, %v; want the run listed once", entries, err)
	}
	if f.Run.SaveCount() != 0 {
		t.Fatal("finishing the set-aside wrote to its run")
	}
	if landing, _, err := f.Queue.Landing(testharness.QueueKey, behind.EntryID); err != nil || landing.Completion == nil {
		t.Fatalf("the entry behind = %#v, %v; want it landed", landing, err)
	}
}

// unreachableTracker is the fixture's tracker failing every read of an item,
// as a tracker that cannot be reached does.
type unreachableTracker struct{ *orchestratortest.Tracker }

func (unreachableTracker) Show(context.Context, string) (beads.WorkItem, error) {
	return beads.WorkItem{}, errors.New("the tracker could not be reached")
}

// A piece stopped after its change was set aside keeps the change out of the queue,
// by the decision every run asks, until it is let in again.
func TestASetAsideChangeOfAStoppedPieceGoesBackOnlyOnceItIsLetInAgain(t *testing.T) {
	t.Parallel()

	f, _, _, _ := setAsideFixture(t)
	f.Run.AdmittedRun.State.ProviderSessionID = "developer-session"
	root, at, item := t.TempDir(), time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC), f.Entry.WorkItemID
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	operator, err := epicscope.ForOperator(root, "yoyodyne")
	must(err)
	_, err = operator.Start(epicscope.Naming{Epic: "yoyodyne-ep", From: "terminal", Members: []string{"yoyodyne-ep.1"}}, at)
	must(err)
	progress, err := epicprogress.Open(root, "yoyodyne")
	must(err)
	decide := func(in bool, why string) {
		t.Helper()
		piece := beads.WorkItem{ID: item, Title: f.Entry.WorkItemTitle, Status: "in_progress", CreatedAt: at.Add(time.Minute)}
		_, err := progress.DecidePiece(epicprogress.Decision{Item: piece, Role: domain.RoleProductManager, In: in, Why: why, Session: "conversation chat-9, turn 4",
			SplitFrom: func(string) (string, bool) { return "yoyodyne-ep.1", true }, Items: func() ([]beads.WorkItem, error) { return []beads.WorkItem{piece}, nil },
			Landed: func() (string, error) { return "", nil }})
		must(err)
	}
	unread := false
	f.Promoter.Pipeline.MayStart = func(start maystart.Start) maystart.Decision {
		if unread {
			return maystart.Decision{Answer: maystart.CouldNotTell, Why: "the record of the named epics cannot be read"}
		}
		return maystart.Decide(root, "yoyodyne", start)
	}
	decide(true, "the member asks for it")
	if _, err := f.Release(orchestrator.MergeQueueRelease{EntryID: f.Entry.EntryID, SetAside: true, Reason: "cannot be handed back"}); err != nil {
		t.Fatal(err)
	}
	entries, err := f.Queue.Entries(testharness.QueueKey)
	must(err)
	refused := func(says ...string) {
		t.Helper()
		var refusal orchestrator.MergeQueueEntryRefusal
		_, err := f.Readmit(orchestrator.MergeQueueReadmission{EntryID: f.Entry.EntryID, Reason: "mended"})
		if !errors.As(err, &refusal) {
			t.Fatalf("ReadmitSetAside() error = %v, want it refused", err)
		}
		for _, say := range append(says, item, "Nothing was admitted and its change is kept") {
			if !strings.Contains(refusal.Reason, say) {
				t.Errorf("the refusal does not say %q: %s", say, refusal.Reason)
			}
		}
		if after, err := f.Queue.Entries(testharness.QueueKey); err != nil || len(after) != len(entries) {
			t.Errorf("%d entries, %v; want the queue unchanged at %d", len(after), err, len(entries))
		}
	}
	decide(false, "the epic is delivered without it")
	refused(f.Entry.WorkItemTitle, "decided out by the Lead Product Manager in conversation chat-9, turn 4", "the epic is delivered without it")
	unread = true
	refused("cannot be read")
	unread = false
	decide(true, "the epic needs it after all")
	done, err := f.Readmit(orchestrator.MergeQueueReadmission{EntryID: f.Entry.EntryID, Reason: "mended"})
	if err != nil || done.Entry.Supersedes != f.Entry.EntryID || done.Entry.ApprovedHead != f.Entry.ApprovedHead {
		t.Fatalf("ReadmitSetAside() once it was let in again = %#v, %v; want the same change admitted", done, err)
	}
}

// After a set-aside, her "readmit" answer puts the same approved commit back in
// the queue behind what waits, the run leaves her list, and the queue lands it
// without anything redone.
func TestASetAsideChangeIsPutBackInTheQueueAtTheSameApprovedCommit(t *testing.T) {
	t.Parallel()

	f, _, behind, docket := setAsideFixture(t)
	// The run as a developer run that was reviewed leaves it, so the queue's own
	// reviewer can be shown independent of its author.
	f.Run.AdmittedRun.State.ProviderSessionID = "developer-session"
	var refusal orchestrator.MergeQueueEntryRefusal
	if _, err := f.Readmit(orchestrator.MergeQueueReadmission{EntryID: f.Entry.EntryID, Reason: "too early"}); !errors.As(err, &refusal) ||
		!strings.Contains(refusal.Reason, "was not set aside") {
		t.Fatalf("ReadmitSetAside() of an entry not set aside error = %v, want it refused", err)
	}
	if _, err := f.Release(orchestrator.MergeQueueRelease{EntryID: f.Entry.EntryID, SetAside: true, Reason: "cannot be handed back"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Readmit(orchestrator.MergeQueueReadmission{EntryID: "mqe-nothing", Reason: "no such entry"}); err == nil ||
		!strings.Contains(err.Error(), "admits no entry mqe-nothing") {
		t.Fatalf("ReadmitSetAside() of an entry the queue does not have error = %v, want it refused", err)
	}
	if _, err := f.Readmit(orchestrator.MergeQueueReadmission{EntryID: behind.EntryID, Reason: "the wrong one"}); !errors.As(err, &refusal) {
		t.Fatalf("ReadmitSetAside() of an entry not set aside error = %v, want it refused", err)
	}
	if _, err := f.Readmit(orchestrator.MergeQueueReadmission{EntryID: f.Entry.EntryID}); err == nil {
		t.Fatal("ReadmitSetAside() with no reason = nil, want it refused")
	}

	reason := "the run's record is mended, so the same approved change can land"
	done, err := f.Readmit(orchestrator.MergeQueueReadmission{EntryID: f.Entry.EntryID, WorkItemID: f.Entry.WorkItemID, Reason: reason})
	if err != nil || done.Entry.Supersedes != f.Entry.EntryID || done.Entry.ApprovedHead != f.Entry.ApprovedHead ||
		done.Entry.RunID != f.Entry.RunID || done.Entry.Order <= behind.Order {
		t.Fatalf("ReadmitSetAside() = %#v, %v; want the same approved commit of the same run admitted behind what waits", done, err)
	}
	if note := f.Tracker.Item.Notes; !strings.Contains(note, testharness.ReleasedBy) || !strings.Contains(note, reason) || !strings.Contains(note, f.Entry.ApprovedHead) {
		t.Fatalf("work item notes %q, want who put it back, why, and the same commit", note)
	}
	all, err := docket.Closures()
	closures := all[triage.Key(triage.ClassStoppedRun, f.Entry.RunID)]
	if err != nil || len(closures) != 1 || closures[0].RunID != f.Entry.RunID || closures[0].Decision != "readmit" || closures[0].DecidedBy != testharness.ReleasedBy {
		t.Fatalf("docket closures = %#v, %v; want the run's entry on her list settled by her decision", closures, err)
	}
	// Asking again names the entry that holds it rather than admitting it twice.
	again, err := f.Readmit(orchestrator.MergeQueueReadmission{EntryID: f.Entry.EntryID, Reason: "again"})
	if err != nil || again.Entry.EntryID != done.Entry.EntryID {
		t.Fatalf("ReadmitSetAside() again = %#v, %v; want the same entry reported", again, err)
	}
	if entries, err := f.Queue.Entries(testharness.QueueKey); err != nil || len(entries) != 3 {
		t.Fatalf("entries = %#v, %v; want one entry added", entries, err)
	}

	// The queue lands the entry behind, then the readmitted change.
	f.Pass(testharness.QueueKey)
	landing, _, err := f.Queue.Landing(testharness.QueueKey, done.Entry.EntryID)
	if err != nil || landing.Completion == nil || !landing.Completion.Whole() {
		t.Fatalf("the readmitted entry = %#v, %v; want it landed", landing, err)
	}
	if !strings.Contains(testharness.GitLine(t, f.Repository, "log", "--format=%P", "-1", "main"), f.Entry.ApprovedHead) {
		t.Fatal("main does not carry the same approved commit the run kept")
	}
}

func TestAChangeWhoseTargetAlreadyCarriesItIsNotPutBack(t *testing.T) {
	t.Parallel()

	f, _, _, _ := setAsideFixture(t)
	if _, err := f.Release(orchestrator.MergeQueueRelease{EntryID: f.Entry.EntryID, SetAside: true, Reason: "cannot be handed back"}); err != nil {
		t.Fatal(err)
	}
	f.MergeOutsideTheQueue()
	var refusal orchestrator.MergeQueueEntryRefusal
	if _, err := f.Readmit(orchestrator.MergeQueueReadmission{EntryID: f.Entry.EntryID, Reason: "put it back"}); !errors.As(err, &refusal) ||
		!strings.Contains(refusal.Reason, "nothing to land") {
		t.Fatalf("ReadmitSetAside() of a change main carries error = %v, want it refused", err)
	}
	if entries, err := f.Queue.Entries(testharness.QueueKey); err != nil || len(entries) != 2 {
		t.Fatalf("entries = %#v, %v; want nothing admitted", entries, err)
	}
}

// Asking again to put back a change whose later entry has landed is refused:
// nothing is said to be queued, the run's record keeps naming the entry that
// landed, and her list is not written again.
func TestAReadmissionAskedAgainAfterItsEntryLandedIsRefused(t *testing.T) {
	t.Parallel()

	f, _, _, docket := setAsideFixture(t)
	f.Run.AdmittedRun.State.ProviderSessionID = "developer-session"
	if _, err := f.Release(orchestrator.MergeQueueRelease{EntryID: f.Entry.EntryID, SetAside: true, Reason: "cannot be handed back"}); err != nil {
		t.Fatal(err)
	}
	done, err := f.Readmit(orchestrator.MergeQueueReadmission{EntryID: f.Entry.EntryID, Reason: "mended"})
	if err != nil {
		t.Fatal(err)
	}
	f.Pass(testharness.QueueKey)
	if landing := f.LandingOf(done.Entry); landing.Completion == nil {
		t.Fatalf("the readmitted entry = %#v, want it landed", landing)
	}
	before := f.Run.LatestSaved()
	closures, err := docket.Closures()
	if err != nil {
		t.Fatal(err)
	}
	var refusal orchestrator.MergeQueueEntryRefusal
	if _, err := f.Readmit(orchestrator.MergeQueueReadmission{EntryID: f.Entry.EntryID, Reason: "again"}); !errors.As(err, &refusal) ||
		!strings.Contains(refusal.Reason, "has landed") || !strings.Contains(refusal.Reason, done.Entry.EntryID) {
		t.Fatalf("ReadmitSetAside() after the readmitted entry landed error = %v, want it refused naming the entry that landed", err)
	}
	if after := f.Run.LatestSaved(); after.MergeQueue == nil || after.MergeQueue.EntryID != before.MergeQueue.EntryID {
		t.Fatalf("run's entry = %#v, want it left naming %s", after.MergeQueue, before.MergeQueue.EntryID)
	}
	again, err := docket.Closures()
	key := triage.Key(triage.ClassStoppedRun, f.Entry.RunID)
	if err != nil || len(again[key]) != len(closures[key]) {
		t.Fatalf("docket closures = %#v, %v; want none added by a refused readmission", again[key], err)
	}
}

// Where the change put back was set aside again, asking about the first entry
// is refused naming the second, so the run stays on her list and its record
// keeps naming the second; putting the second back works, and asking about the
// first then reports the entry that truly holds the change.
func TestAReadmissionAskedAgainAfterItsEntryWasSetAsideNamesThatEntry(t *testing.T) {
	t.Parallel()

	f, _, _, docket := setAsideFixture(t)
	f.Run.AdmittedRun.State.ProviderSessionID = "developer-session"
	if _, err := f.Release(orchestrator.MergeQueueRelease{EntryID: f.Entry.EntryID, SetAside: true, Reason: "cannot be handed back"}); err != nil {
		t.Fatal(err)
	}
	f.Pass(testharness.QueueKey) // the entry behind lands, so the readmitted entry is the head
	second, err := f.Readmit(orchestrator.MergeQueueReadmission{EntryID: f.Entry.EntryID, Reason: "mended"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Release(orchestrator.MergeQueueRelease{EntryID: second.Entry.EntryID, SetAside: true, Reason: "stuck again"}); err != nil {
		t.Fatal(err)
	}
	listed, err := docket.List()
	if err != nil {
		t.Fatal(err)
	}
	closures, err := docket.Closures()
	if err != nil {
		t.Fatal(err)
	}
	key := triage.Key(triage.ClassStoppedRun, f.Entry.RunID)

	var refusal orchestrator.MergeQueueEntryRefusal
	if _, err := f.Readmit(orchestrator.MergeQueueReadmission{EntryID: f.Entry.EntryID, Reason: "again"}); !errors.As(err, &refusal) ||
		!strings.Contains(refusal.Reason, "set aside too") || !strings.Contains(refusal.Reason, second.Entry.EntryID) {
		t.Fatalf("ReadmitSetAside() of the first entry error = %v, want it refused naming %s", err, second.Entry.EntryID)
	}
	if run := f.Run.LatestSaved(); run.MergeQueue == nil || run.MergeQueue.EntryID != second.Entry.EntryID {
		t.Fatalf("run's entry = %#v, want it still naming %s", run.MergeQueue, second.Entry.EntryID)
	}
	if again, err := docket.Closures(); err != nil || len(again[key]) != len(closures[key]) {
		t.Fatalf("docket closures = %#v, %v; want the run left on her list", again[key], err)
	}
	if still, err := docket.List(); err != nil || len(still) != len(listed) {
		t.Fatalf("docket = %#v, %v; want it as it was", still, err)
	}

	third, err := f.Readmit(orchestrator.MergeQueueReadmission{EntryID: second.Entry.EntryID, Reason: "mended again"})
	if err != nil || third.Entry.Supersedes != second.Entry.EntryID || third.Entry.ApprovedHead != f.Entry.ApprovedHead {
		t.Fatalf("ReadmitSetAside() of the second entry = %#v, %v; want the same change put back again", third, err)
	}
	reported, err := f.Readmit(orchestrator.MergeQueueReadmission{EntryID: f.Entry.EntryID, Reason: "where is it"})
	if err != nil || reported.Entry.EntryID != third.Entry.EntryID {
		t.Fatalf("ReadmitSetAside() of the first entry = %#v, %v; want it to report %s", reported, err, third.Entry.EntryID)
	}
	if run := f.Run.LatestSaved(); run.MergeQueue == nil || run.MergeQueue.EntryID != third.Entry.EntryID {
		t.Fatalf("run's entry = %#v, want it naming %s", run.MergeQueue, third.Entry.EntryID)
	}
}
