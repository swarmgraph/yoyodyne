package orchestrator

// A run that lands only a note can wait in the merge queue for hours, and the
// item it was for can move on while it waits: the work the note says it waits
// on lands, or somebody releases the item. These tests settle such a run the
// way the queue does when it lands the note, and check the item is parked only
// where it still has something to wait for.

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// queuedNoteFixture is an item whose run landed a note naming its parent as
// what it waits on, with the run ended on its admission to the merge queue and
// the tracker refusing a child waiting on its parent, as bd does.
func queuedNoteFixture(parentStatus string) (*orchestratortest.Tracker, runstate.State) {
	admission := "Approved and admitted to the " + queueAdmissionNoteMarker("main", 898) + "harness's queue), at 6d99fa861dd3."
	tracker := &orchestratortest.Tracker{Item: beads.WorkItem{
		ID: "yoyodyne-piece", Title: "Piece 2", Status: "in_progress",
		Notes: "Parked by the Lead Product Manager in conversation chat-1, after turn 288.\n\nReason: until the parent lands\n\n" + admission,
	}}
	tracker.HoldsItem(beads.WorkItem{ID: "yoyodyne-parent", Title: "Piece 1", Status: parentStatus})
	tracker.BlockerErr = errors.New("cannot add dependency: yoyodyne-piece is already a child of yoyodyne-parent")
	state := runstate.State{
		RunID:            "run-2b015a531f4777eb129381f1954ca03c",
		WorkItemID:       tracker.Item.ID,
		TargetBranch:     "main",
		LandingOutcome:   runstate.LandingEvidence,
		LandingReason:    "this piece builds on the parent, which is still only on a branch",
		LandingBlockedBy: "yoyodyne-parent",
		MergeQueue:       &runstate.MergeQueueAdmissionRecord{EntryID: "mqe-1", Order: 898, TargetBranch: "main"},
	}
	return tracker, state
}

// releaseFromParking is a conversation's release, written as chat writes it.
func releaseFromParking(tracker *orchestratortest.Tracker, turn string) {
	tracker.Item.Parking = ""
	tracker.Item.Notes += "\n\n" + domain.ReleasedFromParkingNote + " by the Lead Product Manager in conversation chat-1, after turn " + turn + ".\n\nReason: its parent landed"
}

// What the note waits on closed while the note waited in the queue, so nothing
// is left to wait for: the item goes back open, unparked, for a fresh run, and
// says why.
func TestALandedNoteWhoseImpedimentIsClosedLeavesTheItemOpenForAFreshRun(t *testing.T) {
	t.Parallel()

	tracker, state := queuedNoteFixture("closed")
	settled, err := settleUndischarged(context.Background(), tracker, state)
	if err != nil {
		t.Fatalf("settleUndischarged() error = %v", err)
	}
	if tracker.Item.Status != "open" || tracker.Item.Parking.Parked() {
		t.Fatalf("item = %q, parked %q; want it open and unparked", tracker.Item.Status, tracker.Item.Parking)
	}
	if len(tracker.Blockers) != 0 {
		t.Errorf("the item was made to wait on closed work: %v", tracker.Blockers)
	}
	if settled.LandingBlockedBy != "" || !strings.Contains(settled.LandingLeftOpen, "yoyodyne-parent, is already closed") {
		t.Errorf("settled = blocked by %q, left open %q; want the closed impediment recorded as why it is open", settled.LandingBlockedBy, settled.LandingLeftOpen)
	}
	if settled.Parks() {
		t.Error("the settled run still reads as parking its item")
	}
	if !strings.Contains(tracker.Notes, "It is not parked, because what its landing named as the work this item waits on, yoyodyne-parent, is already closed") {
		t.Errorf("the item's notes do not say why it was left open: %q", tracker.Notes)
	}
}

// A release recorded after the run ended was made by somebody who knew what the
// run found, so landing the note does not park the item again, even where what
// the note waits on is still open.
func TestALandedNoteDoesNotUndoAReleaseRecordedAfterItsRunEnded(t *testing.T) {
	t.Parallel()

	tracker, state := queuedNoteFixture("open")
	releaseFromParking(tracker, "321")
	settled, err := settleUndischarged(context.Background(), tracker, state)
	if err != nil {
		t.Fatalf("settleUndischarged() error = %v", err)
	}
	if tracker.Item.Status != "open" || tracker.Item.Parking.Parked() {
		t.Fatalf("item = %q, parked %q; want the release to stand", tracker.Item.Status, tracker.Item.Parking)
	}
	want := "the release recorded after this run ended (\"Released from parking by the Lead Product Manager in conversation chat-1, after turn 321\") still stands"
	if !strings.Contains(settled.LandingLeftOpen, want) || !strings.Contains(tracker.Notes, want) {
		t.Errorf("left open %q, notes %q; want both to name the release", settled.LandingLeftOpen, tracker.Notes)
	}
	// Why it does not wait on the parent is still said beside it.
	if !strings.Contains(tracker.Notes, "It was not left waiting because") {
		t.Errorf("the notes lost why the item does not wait on the parent: %q", tracker.Notes)
	}
}

// A release made while the run was still working came before what the run
// found, so the run's note parks the item as it always did; and with no release
// at all, an item whose impediment is still open is parked as before.
func TestALandedNoteWhoseImpedimentIsStillOpenParksTheItem(t *testing.T) {
	t.Parallel()

	for name, arrange := range map[string]func(*orchestratortest.Tracker){
		"no release": func(*orchestratortest.Tracker) {},
		"a release before the run ended": func(tracker *orchestratortest.Tracker) {
			tracker.Item.Notes = strings.Replace(tracker.Item.Notes, "Approved and admitted",
				domain.ReleasedFromParkingNote+" by the Lead Product Manager in conversation chat-1, after turn 290.\n\nApproved and admitted", 1)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			tracker, state := queuedNoteFixture("open")
			arrange(tracker)
			settled, err := settleUndischarged(context.Background(), tracker, state)
			if err != nil {
				t.Fatalf("settleUndischarged() error = %v", err)
			}
			if tracker.Item.Status != "open" || !tracker.Item.Parking.Parked() {
				t.Fatalf("item = %q, parked %q; want it parked", tracker.Item.Status, tracker.Item.Parking)
			}
			if settled.LandingLeftOpen != "" || !settled.Parks() {
				t.Errorf("settled left open %q, parks %t; want the parking", settled.LandingLeftOpen, settled.Parks())
			}
			if !strings.Contains(tracker.Item.Parking.Reason(), "would not make this item wait") {
				t.Errorf("parking = %q, want the refused dependency named", tracker.Item.Parking)
			}
		})
	}
}

// What every surface says follows the record: the outcome's disposition and the
// note line written from it both say the item was left open, not parked.
func TestAnItemLeftOpenForAFreshRunIsDescribedSo(t *testing.T) {
	t.Parallel()

	outcome := Outcome{Landing: "evidence", LandingReason: "waits on the parent", LandingLeftOpen: impedimentClosedLeftOpen("yoyodyne-parent")}
	if got := outcome.UndischargedDisposition(); !strings.HasPrefix(got, "stays open and is not parked, because") {
		t.Errorf("UndischargedDisposition() = %q", got)
	}
	if got := renderLandingNote(outcome); !strings.Contains(got, "(left open rather than parked: ") {
		t.Errorf("renderLandingNote() = %q", got)
	}
	state := runstate.State{LandingOutcome: runstate.LandingEvidence, LandingReason: "waits on the parent", LandingLeftOpen: impedimentClosedLeftOpen("yoyodyne-parent")}
	if got := describeLanding(state); strings.Contains(got, "parked with that account") || !strings.Contains(got, "left open rather than parked") {
		t.Errorf("describeLanding() = %q", got)
	}
}
