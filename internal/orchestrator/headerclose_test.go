package orchestrator

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// headerWeek is the week the header landings below were made in.
var headerWeek = time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)

// headerLandingFor is the weekly header landing of headerWeek.
func headerLandingFor() runstate.HeaderLanding {
	return runstate.HeaderLanding{
		Week:         headerWeek,
		TargetCommit: strings.Repeat("b", 40),
		Moves:        []runstate.HeaderMove{{DocumentID: "brief", Path: "docs/product/brief.md", From: strings.Repeat("c", 40), To: strings.Repeat("d", 40)}},
	}
}

// asHeaderLanding makes a recorded run a weekly header landing: recorded
// under its own run identifier, the one its week names, with the moves it was
// made for.
func asHeaderLanding(state runstate.State) runstate.State {
	landing := headerLandingFor()
	state.RunID = landing.RunID()
	state.WorkItemID = state.RunID
	state.WorkItemTitle = "Weekly header landing"
	state.Headers = &landing
	return state
}

// The tidy-up's half of closing a header landing's pull request: a header
// landing that ended without landing, and that nobody has retired yet, has its
// pull request closed at the next sweep with a comment saying why, its branch
// deleted and its checkout removed, and the close recorded on the run. Nothing
// is looked up or noted in the tracker, which holds no item under the run's
// name, and the next sweep has nothing more to do.
func TestConvergeClosesTheRequestOfAHeaderLandingThatEnded(t *testing.T) {
	t.Parallel()

	fixture := newQueuedFixture(t)
	runID := headerLandingFor().RunID()
	landing := asHeaderLanding(fixture.publishedRun(t, runID, runID, 5711, "headers.txt"))
	landing.Failure = "integration refused: the checks it passed are no longer the ones the landing runs"
	if err := fixture.store.Save(landing); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	convergence := fixture.convergeWithClosed(t, closedWork{})
	result := onlyClosedItem(t, convergence)
	if !result.Closed || result.Failure != "" || !result.BranchDeleted || result.ItemProblem != "" {
		t.Fatalf("result = %#v, want #5711 closed, its branch deleted, and no item to tell", result)
	}
	for _, said := range []string{"week of December 21, 2026", "never run again within its week", "stays as it was"} {
		if !strings.Contains(result.Why, said) {
			t.Errorf("why = %q, want it to say %q", result.Why, said)
		}
	}
	closed := fixture.forge.ClosedRequests()
	if len(closed) != 1 || closed[0].Number != 5711 {
		t.Fatalf("closed = %#v, want only #5711", closed)
	}
	for _, said := range []string{"without merging", "Weekly header landing for the week of December 21, 2026", "no work item", runID, "integration refused", "being deleted"} {
		if !strings.Contains(closed[0].Comment, said) {
			t.Errorf("comment does not say %q:\n%s", said, closed[0].Comment)
		}
	}
	if commit := publishedCommit(t, fixture.remote, landing.PullRequest.Branch); commit != "" {
		t.Errorf("remote branch still at %s", commit)
	}
	if _, err := os.Stat(landing.WorktreePath); !os.IsNotExist(err) {
		t.Errorf("checkout %s still there: %v", landing.WorktreePath, err)
	}
	recorded, err := fixture.store.Load(runID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if recorded.PullRequest.State != "CLOSED" || !strings.Contains(recorded.PullRequest.Superseded, "weekly header landing") || !recorded.WorktreeRemoved {
		t.Errorf("record = %#v, want the close and the checkout's removal written on the run", recorded.PullRequest)
	}
	if notes := fixture.tracker.Record().Notes; notes != "" {
		t.Errorf("item notes = %q, want nothing written to the tracker", notes)
	}
	again := fixture.convergeWithClosed(t, closedWork{})
	if len(again.ClosedItems) != 0 || len(fixture.forge.ClosedRequests()) != 1 {
		t.Errorf("second pass = %#v, closed = %d, want nothing more", again.ClosedItems, len(fixture.forge.ClosedRequests()))
	}
}

// Which header landings the tidy-up closes: one that ended, whether retired or
// not, and never one still going or one that succeeded, which has landed its
// moves or is waiting for their merge. A header landing never names a work
// item for the sweep to read.
func TestOnlyAHeaderLandingThatEndedHasItsRequestClosed(t *testing.T) {
	t.Parallel()

	ended := asHeaderLanding(earlierRun(5711))
	if item := publicationItem(ended); item != "" {
		t.Errorf("publicationItem() = %q, want none for a header landing", item)
	}
	if decision := decideClosedItemPublication(ended, nil, nil, ""); decision.action != closeRequest || !decision.release {
		t.Errorf("ended landing: decision = %#v, want the request closed and its branch let go", decision)
	}

	retired := ended
	retired.Status = runstate.StatusCancelled
	retired.DocumentDecision = &runstate.DocumentDecision{Decision: runstate.DocumentDecisionRetire, DecidedBy: "the development manager", Reason: "the checks changed"}
	decision := decideClosedItemPublication(retired, nil, nil, "")
	if decision.action != closeRequest || !strings.Contains(decision.why, "retired by the development manager (the checks changed)") {
		t.Errorf("retired landing: decision = %#v, want it closed naming the retirement", decision)
	}

	succeeded := ended
	succeeded.Status = runstate.StatusSucceeded
	if decision := decideClosedItemPublication(succeeded, nil, nil, ""); decision.action != leaveRequest {
		t.Errorf("succeeded landing: decision = %#v, want it left alone", decision)
	}

	running := ended
	running.Status = runstate.StatusRunning
	running.CompletedAt = nil
	if closedItemCandidate(running) {
		t.Error("a header landing still going is a candidate")
	}
}
