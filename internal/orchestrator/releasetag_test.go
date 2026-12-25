package orchestrator

// A release item's run lands the release's notes, and its tag is cut after
// them, so the run that lands the notes must not close the item: the v0.6.0 and
// v0.7.0 items both closed that way with no tag ever pushed. The run is driven
// through the whole pipeline with a developer that claims nothing, which is the
// default that closed both.

import (
	"context"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/releasecut"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func decidedRelease() beads.WorkItem {
	return beads.WorkItem{
		ID: "yoyodyne-rel", Title: "Cut v0.7.0: the release since v0.6.0", Status: "open",
		Origin: domain.WorkItemOrigin{Asker: domain.AskerSweep, AdmittedBy: domain.RoleProductManager},
	}
}

func TestAReleaseItemStaysOpenForItsTagWhenItsNotesLand(t *testing.T) {
	t.Parallel()

	tracker := &orchestratortest.Tracker{Item: decidedRelease()}
	provider := orchestratortest.RoleBackend(writeFeature, approveVerdict)
	pipeline, store := newAutomaticPipeline(t, pipelineRepository(t), tracker, provider, []string{"exit 0"})

	outcome, err := pipeline.Run(context.Background(), tracker.Item.ID)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if outcome.Status != runstate.StatusSucceeded || outcome.Integration == nil {
		t.Fatalf("outcome = %#v, want the notes integrated", outcome)
	}
	if outcome.WorkItemClosed || tracker.Closed || tracker.Item.Status == "closed" {
		t.Fatalf("the release item closed when its notes landed; calls = %v", tracker.Calls)
	}
	if want := releasecut.TagOwedParking("v0.7.0", outcome.RunID); tracker.Item.Parking != want {
		t.Fatalf("parking = %q, want %q", tracker.Item.Parking, want)
	}
	if version, owed := releasecut.OwesTag(tracker.Item); !owed || version != "v0.7.0" {
		t.Errorf("the release step would not read the item as owing v0.7.0: %q, %v", version, owed)
	}
	if !strings.Contains(tracker.ReopenReason, "notes") || !strings.Contains(tracker.ReopenReason, "the v0.7.0 tag is still owed") {
		t.Errorf("reason = %q, want it to say the notes landed and the tag is owed", tracker.ReopenReason)
	}
	if !outcome.OwesReleaseTag() || outcome.Discharges() ||
		!strings.Contains(outcome.UndischargedDisposition(), "until the v0.7.0 tag is on the remote") {
		t.Errorf("outcome: owes = %t, discharges = %t, disposition = %q", outcome.OwesReleaseTag(), outcome.Discharges(), outcome.UndischargedDisposition())
	}
	state, err := store.Load(outcome.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if state.ReleaseTagOwed != "v0.7.0" || state.Discharges() || !state.Parks() || !state.OwesReleaseTag() {
		t.Errorf("record: owed = %q, discharges = %t, parks = %t", state.ReleaseTagOwed, state.Discharges(), state.Parks())
	}
}

// Only a release the Lead Product Manager decided is held: an item titled the
// same that she did not admit, or one that is not a release, closes as before.
func TestOnlyADecidedReleaseOwesATag(t *testing.T) {
	t.Parallel()

	for _, item := range []beads.WorkItem{
		{ID: "yoyodyne-task", Title: "Task", Status: "open"},
		{ID: "yoyodyne-rel", Title: "Cut v0.7.0: the release since v0.6.0", Status: "open"},
	} {
		run := &activeRun{item: item}
		run.claimLanding(context.Background(), "the work is done")
		if run.state.ReleaseTagOwed != "" || !run.state.Discharges() {
			t.Errorf("%s: owed = %q, discharges = %t; want it closed as before", item.Title, run.state.ReleaseTagOwed, run.state.Discharges())
		}
	}
	run := &activeRun{item: decidedRelease()}
	run.claimLanding(context.Background(), "the notes are written")
	if run.state.ReleaseTagOwed != "v0.7.0" || run.state.Discharges() {
		t.Errorf("a decided release: owed = %q, discharges = %t", run.state.ReleaseTagOwed, run.state.Discharges())
	}
	if !strings.Contains(describeLanding(run.state), "stays open after the change lands until the v0.7.0 tag is on the remote") {
		t.Errorf("the reviewer is not told the release stays open: %q", describeLanding(run.state))
	}
}

// A release whose notes landed is parked in the form the release step cuts
// whatever its developer or reviewer called the landing: the v0.9.0 release sat
// parked in the ordinary evidence form, which the release step passed over, and
// waited on a tag nothing was going to cut. A raise, a raise for design, and a
// claim that could not be read are still answered for in their own way.
func TestAReleaseWhoseNotesLandedOwesItsTagHoweverTheLandingWasReported(t *testing.T) {
	t.Parallel()

	run := &activeRun{item: decidedRelease()}
	run.claimLanding(context.Background(), "the notes are written")
	finished := run.state
	finished.RunID = "run-0123456789abcdef0123456789abcdef"

	developerEvidence := finished
	developerEvidence.LandingOutcome, developerEvidence.LandingReason = runstate.LandingEvidence, "the tag is cut by the release step, not by this run"
	reviewerEvidence := finished
	reviewerEvidence.ReviewApproves, reviewerEvidence.ReviewSummary = runstate.ApprovesEvidence, "the notes are right; the tag is still to come"
	waiting := developerEvidence
	waiting.LandingBlockedBy = "yoyodyne-other"

	for name, state := range map[string]runstate.State{
		"reported as finished": finished, "reported as evidence": developerEvidence,
		"approved as evidence": reviewerEvidence, "evidence waiting on another item": waiting,
	} {
		if !state.OwesReleaseTag() || state.Discharges() || !state.Parks() || state.LandsEvidence() {
			t.Errorf("%s: owes = %t, discharges = %t, parks = %t, evidence = %t", name, state.OwesReleaseTag(), state.Discharges(), state.Parks(), state.LandsEvidence())
		}
		parking := undischargedParking(state)
		if want := releasecut.TagOwedParking("v0.7.0", "run-0123456789abcdef0123456789abcdef"); parking != want {
			t.Errorf("%s: parking = %q, want %q", name, parking, want)
		}
		item := decidedRelease()
		item.Parking = parking
		if version, owed := releasecut.OwesTag(item); !owed || version != "v0.7.0" {
			t.Errorf("%s: the release step would not read the item as owing v0.7.0", name)
		}
		if !strings.Contains(undischargedLandingReason(state), "the v0.7.0 tag is still owed") {
			t.Errorf("%s: reason = %q, want it to say the tag is owed", name, undischargedLandingReason(state))
		}
	}

	tracker := &orchestratortest.Tracker{Item: decidedRelease()}
	settled, _, err := arrangeUndischarged(context.Background(), tracker, waiting)
	if err != nil {
		t.Fatalf("arrangeUndischarged() error = %v", err)
	}
	if !settled.Parks() || len(tracker.Blockers) != 0 {
		t.Errorf("a release owed its tag was made to wait on what its landing named; blockers = %v", tracker.Blockers)
	}

	escalated := finished
	escalated.LandingOutcome = runstate.LandingEscalate
	design := finished
	design.LandingOutcome = runstate.LandingNeedsDesign
	unreadable := finished
	unreadable.LandingProblem = "no block could be read"
	for name, state := range map[string]runstate.State{"escalated": escalated, "raised for design": design, "unreadable": unreadable} {
		if state.OwesReleaseTag() || undischargedParking(state) == releasecut.TagOwedParking("v0.7.0", "run-0123456789abcdef0123456789abcdef") {
			t.Errorf("%s: reads as a release owing its tag", name)
		}
	}
}

// The ordinary parking an evidence landing writes, in the developer's form and
// the reviewer's, is the one the release step reads back for a release parked
// that way before its run could be told the tag was owed.
func TestTheOrdinaryEvidenceParkingsAreReadBackAsARunsEvidence(t *testing.T) {
	t.Parallel()

	state := runstate.State{RunID: "run-0123456789abcdef0123456789abcdef", WorkItemID: "yoyodyne-task", LandingOutcome: runstate.LandingEvidence, LandingReason: "not doable yet"}
	reviewer := runstate.State{RunID: "run-0123456789abcdef0123456789abcdef", WorkItemID: "yoyodyne-task", ReviewApproves: runstate.ApprovesEvidence, ReviewSummary: "a diagnosis"}
	for name, parking := range map[string]domain.WorkItemParking{"developer": undischargedParking(state), "reviewer": undischargedParking(reviewer)} {
		if runID, ok := runstate.EvidenceParkingRun(parking.Reason()); !ok || runID != "run-0123456789abcdef0123456789abcdef" {
			t.Errorf("%s parking %q is not read back as the run's evidence", name, parking)
		}
	}
}
