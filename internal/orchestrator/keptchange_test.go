package orchestrator

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// closedFor is the closed item a kept change belongs to, closed that long ago
// with the given closing.
func closedFor(age time.Duration, reason string) beads.WorkItem {
	return beads.WorkItem{ID: "yoyodyne-task", Title: "Task", Status: "closed", CloseReason: reason, ClosedAt: time.Now().UTC().Add(-age)}
}

// Which of the three ways a kept change clears applies, decided from what was
// read: what the closing names, the development manager's decision, and a week.
func TestClearingAKeptChange(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	retired := &runstate.TriageDecision{Decision: runstate.TriageDecisionRetireKeptChange, RunID: earlierRun(5).RunID, Reason: "superseded by the rewrite",
		DecidedBy: "development manager", Conversation: "chat-1", Turn: 3, DecidedAt: now}
	eightDays, twoDays := closedFor(8*24*time.Hour, "done"), closedFor(2*24*time.Hour, "done")
	cases := []struct {
		name     string
		item     *beads.WorkItem
		clearing keptChangeClearing
		clear    bool
		says     []string
	}{
		{name: "closed eight days ago", item: &eightDays, clearing: keptChangeClearing{now: now}, clear: true, says: []string{"more than a week"}},
		{name: "closed two days ago", item: &twoDays, clearing: keptChangeClearing{now: now}},
		{name: "closed eight days ago with a run going on it", item: &eightDays, clearing: keptChangeClearing{now: now, runGoing: true}},
		{name: "closed two days ago and retired by the development manager", item: &twoDays, clearing: keptChangeClearing{now: now, retired: retired},
			clear: true, says: []string{"development manager retired", "superseded by the rewrite", "chat-1"}},
		{name: "closed two days ago naming its replacement", item: &twoDays, clearing: keptChangeClearing{now: now, named: "work item yoyodyne-other, which has landed"},
			clear: true, says: []string{"yoyodyne-other"}},
		{name: "an open item", item: nil, clearing: keptChangeClearing{now: now, retired: retired}},
		{name: "closed with no time recorded", item: closedItem("done"), clearing: keptChangeClearing{now: now}},
	}
	for _, c := range cases {
		decision, clear := clearKeptChange(earlierRun(5), c.item, c.clearing)
		if clear != c.clear {
			t.Errorf("%s: cleared = %v, want %v", c.name, clear, c.clear)
			continue
		}
		if !clear {
			continue
		}
		if decision.action != closeRequest || decision.release || !decision.clearing {
			t.Errorf("%s: decision = %#v, want the request closed and nothing let go", c.name, decision)
		}
		if !strings.Contains(closedVehicle(decision), "yoyodyne-other") && !strings.Contains(closedVehicle(decision), "kept on branch yoyodyne/task/11112222") {
			t.Errorf("%s: the run records %q, which names neither the replacement nor the branch keeping the change", c.name, closedVehicle(decision))
		}
		for _, said := range c.says {
			if !strings.Contains(decision.why+" "+decision.replacedBy, said) {
				t.Errorf("%s: %q does not say %q", c.name, decision.why, said)
			}
		}
	}
}

// A promoted run whose merge the forge dropped, or was never asked to make, can
// be cleared; one whose merge the forge still holds, or that the harness still
// owes a step, cannot.
func TestKeptChangeCandidatesAmongPromotedRuns(t *testing.T) {
	t.Parallel()
	if keptChangeCandidate(earlierRun(5)) {
		t.Error("a run that promoted nothing is a kept change candidate; it is closedItemCandidate's")
	}
	if !keptChangeCandidate(promotedAndDropped(earlierRun(5))) {
		t.Error("a promoted run whose merge the forge dropped is not a candidate")
	}
	queued := promotedAndDropped(earlierRun(5))
	queued.MergeDrop, queued.PullRequest.MergeQueued = nil, true
	if keptChangeCandidate(queued) {
		t.Error("a merge the forge still holds is a candidate")
	}
	unsettled := promotedAndDropped(earlierRun(5))
	unsettled.MergeDrop.Unsettled = true
	if keptChangeCandidate(unsettled) {
		t.Error("a drop the harness has still to settle is a candidate")
	}
}

// promotedAndDropped is state promoted through its pull request and finished, with
// the merge the forge was asked for dropped.
func promotedAndDropped(state runstate.State) runstate.State {
	state.Status = runstate.StatusSucceeded
	state.Phase = runstate.PhaseCleaningUp
	state.Failure = ""
	state.ProviderSessionID, state.ReviewSessionID = "developer-session", "reviewer-session"
	state.ProviderModel, state.ReviewModel = "developer-model", "reviewer-model"
	state.ReviewDecision = runstate.ReviewApprove
	state.Integration = &runstate.Integration{TargetBranch: "main", SourceCommit: state.PullRequest.HeadCommit, TargetCommit: state.PullRequest.HeadCommit,
		PreviousTargetCommit: state.BaseCommit, ThroughPullRequest: true}
	state.MergeDrop = &runstate.MergeDrop{At: *state.CompletedAt, Reason: "the forge removed it from the merge queue"}
	return state
}

// clearedAndKept checks a kept change was cleared: its pull request closed
// with a comment saying so, its branch kept here and on the forge, and the run
// and the item each saying what happened and which branch keeps the change.
func clearedAndKept(t *testing.T, fixture queuedFixture, earlier runstate.State, result ClosedItemPublication, says string) {
	t.Helper()
	if !result.Closed || result.Failure != "" || result.KeptOn != earlier.Branch || len(result.Released) != 0 || result.BranchDeleted {
		t.Fatalf("result = %#v, want the request closed and its branch kept", result)
	}
	if !strings.Contains(result.Why, says) {
		t.Errorf("why = %q, want it to say %q", result.Why, says)
	}
	closed := fixture.forge.ClosedRequests()
	if len(closed) != 1 || closed[0].Number != earlier.PullRequest.Number || !strings.Contains(closed[0].Comment, "is kept") {
		t.Fatalf("closed = %#v, want #%d closed saying its branch is kept", closed, earlier.PullRequest.Number)
	}
	if commit := publishedCommit(t, fixture.repository, earlier.Branch); commit != earlier.PullRequest.HeadCommit {
		t.Errorf("local branch at %q, want it kept", commit)
	}
	if commit := publishedCommit(t, fixture.remote, earlier.Branch); commit != earlier.PullRequest.HeadCommit {
		t.Errorf("remote branch at %q, want it kept", commit)
	}
	recorded, err := fixture.store.Load(earlier.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if recorded.PullRequest.State != "CLOSED" || recorded.PullRequest.Superseded == "" || recorded.AwaitingForge() {
		t.Errorf("record = %#v, want the clearing written on the run", recorded.PullRequest)
	}
	for _, finding := range recorded.ReconcileFindings {
		if finding.Step == runstate.ReconcileSuperseded && !finding.Resolved {
			t.Errorf("finding %#v still stands on the development manager's list", finding)
		}
	}
	notes := fixture.tracker.Record().Notes
	if !strings.Contains(notes, "Yoyodyne closed pull request #") || !strings.Contains(notes, "kept on branch "+earlier.Branch) {
		t.Errorf("item notes = %q, want the clearing and the branch keeping the change recorded on the item", notes)
	}
}

// Run not finished: a closed item's kept request, closed more than a week ago,
// is cleared at the next pass; one closed two days ago is still kept.
func TestConvergeClearsAKeptChangeAWeekAfterItsItemClosed(t *testing.T) {
	t.Parallel()

	fixture := newQueuedFixture(t)
	earlier := fixture.publishedRun(t, "yoyodyne-task", "run-11112222333344445555666677778888", 863, "job.txt")

	recent := fixture.convergeWithClosed(t, closedWork{closedFor(2*24*time.Hour, "Closed as done by the Lead Product Manager")})
	if result := onlyClosedItem(t, recent); !result.Kept || result.Closed {
		t.Fatalf("result = %#v, want the request of an item closed two days ago kept", result)
	}
	if kept, err := fixture.store.Load(earlier.RunID); err != nil {
		t.Fatalf("Load() error = %v", err)
	} else if entry := readmodel.ReconcileFindingAttention(kept); entry.Label() != "run not finished" || !strings.Contains(entry.Whose(), "retire-kept-change") || strings.Contains(entry.Whose(), "on the forge") {
		t.Errorf("entry = %q / %q, want a run not finished whose guidance names how it clears", entry.Label(), entry.Whose())
	}

	result := onlyClosedItem(t, fixture.convergeWithClosed(t, closedWork{closedFor(8*24*time.Hour, "Closed as done by the Lead Product Manager")}))
	clearedAndKept(t, fixture, earlier, result, "more than a week")

	if again := fixture.convergeWithClosed(t, closedWork{closedFor(8*24*time.Hour, "Closed as done")}); len(again.ClosedItems) != 0 || len(fixture.forge.ClosedRequests()) != 1 {
		t.Errorf("second pass = %#v, want nothing more", again.ClosedItems)
	}
}

// A closing that names another item that has landed clears the kept change at
// once, and so does one naming a commit on the target branch.
func TestConvergeClearsAKeptChangeWhoseClosingNamesItsReplacement(t *testing.T) {
	t.Parallel()

	t.Run("an item", func(t *testing.T) {
		t.Parallel()
		fixture := newQueuedFixture(t)
		earlier := fixture.publishedRun(t, "yoyodyne-task", "run-11112222333344445555666677778888", 863, "job.txt")
		closed := closedWork{
			closedFor(time.Hour, "Superseded by yoyodyne-other, which did the same work"),
			{ID: "yoyodyne-other", Title: "Other", Status: "closed", CloseReason: "Reviewed and integrated"},
		}
		result := onlyClosedItem(t, fixture.convergeWithClosed(t, closed))
		clearedAndKept(t, fixture, earlier, result, "yoyodyne-other")
	})
	t.Run("a commit on the target", func(t *testing.T) {
		t.Parallel()
		fixture := newQueuedFixture(t)
		earlier := fixture.publishedRun(t, "yoyodyne-task", "run-11112222333344445555666677778888", 863, "job.txt")
		main := strings.TrimSpace(gitOutput(t, fixture.repository, "rev-parse", "refs/heads/main"))
		result := onlyClosedItem(t, fixture.convergeWithClosed(t, closedWork{closedFor(time.Hour, "Done by hand in "+main)}))
		clearedAndKept(t, fixture, earlier, result, main)
	})
	t.Run("a retired item names nothing", func(t *testing.T) {
		t.Parallel()
		fixture := newQueuedFixture(t)
		fixture.publishedRun(t, "yoyodyne-task", "run-11112222333344445555666677778888", 863, "job.txt")
		closed := closedWork{
			closedFor(time.Hour, "Superseded by yoyodyne-other"),
			{ID: "yoyodyne-other", Title: "Other", Status: "closed", CloseReason: retiredWithoutBeingDone + " by the Lead Product Manager"},
		}
		if result := onlyClosedItem(t, fixture.convergeWithClosed(t, closed)); !result.Kept {
			t.Fatalf("result = %#v, want the request kept: a retired item replaced nothing", result)
		}
	})
}

// The development manager's decision clears a kept change before the week is
// out.
func TestConvergeClearsAKeptChangeTheDevelopmentManagerRetired(t *testing.T) {
	t.Parallel()

	fixture := newQueuedFixture(t)
	earlier := fixture.publishedRun(t, "yoyodyne-task", "run-11112222333344445555666677778888", 863, "job.txt")
	if _, err := fixture.store.Triage().RecordDecision(context.Background(), "yoyodyne-task", runstate.TriageDecision{
		Decision: runstate.TriageDecisionRetireKeptChange, RunID: earlier.RunID, Reason: "the rewrite made this change moot",
		DecidedBy: "development manager", Conversation: "chat-1", Turn: 4,
	}, time.Now()); err != nil {
		t.Fatalf("RecordDecision() error = %v", err)
	}
	result := onlyClosedItem(t, fixture.convergeWithClosed(t, closedWork{closedFor(2*24*time.Hour, "done")}))
	clearedAndKept(t, fixture, earlier, result, "the rewrite made this change moot")
}

// Merge stuck and merge waiting: a promoted run whose merge the forge dropped,
// and one nothing asked the forge to merge, are cleared once their item has
// been closed a week, and leave the list.
func TestConvergeClearsAPromotedKeptChangeOnAClosedItem(t *testing.T) {
	t.Parallel()

	for name, shape := range map[string]func(runstate.State) runstate.State{
		"merge stuck": promotedAndDropped,
		"merge waiting": func(state runstate.State) runstate.State {
			state = promotedAndDropped(state)
			state.MergeDrop = nil
			return state
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			fixture := newQueuedFixture(t)
			earlier := shape(fixture.publishedRun(t, "yoyodyne-task", "run-11112222333344445555666677778888", 863, "job.txt"))
			if err := fixture.store.Save(earlier); err != nil {
				t.Fatalf("Save() error = %v", err)
			}
			if !earlier.AwaitingForge() {
				t.Fatal("the fixture is not a publication on the development manager's list")
			}
			if again := fixture.convergeWithClosed(t, closedWork{closedFor(2*24*time.Hour, "done")}); len(again.ClosedItems) != 0 {
				t.Fatalf("pass two days after closing = %#v, want nothing cleared", again.ClosedItems)
			}
			result := onlyClosedItem(t, fixture.convergeWithClosed(t, closedWork{closedFor(8*24*time.Hour, "done")}))
			clearedAndKept(t, fixture, earlier, result, "more than a week")
		})
	}
}

// A pass stopped after the forge closed the request and before the run said
// so is finished by the next pass, with no second comment; a request the forge
// already merged is left for the sweep that records merges.
func TestConvergeFinishesAClearingAndLeavesAMergedOne(t *testing.T) {
	t.Parallel()

	t.Run("already closed on the forge", func(t *testing.T) {
		t.Parallel()
		fixture := newQueuedFixture(t)
		earlier := fixture.publishedRun(t, "yoyodyne-task", "run-11112222333344445555666677778888", 863, "job.txt")
		fixture.forge.Hold(earlier.Branch, publish.PullRequest{Number: 863, State: "CLOSED"})
		result := onlyClosedItem(t, fixture.convergeWithClosed(t, closedWork{closedFor(8*24*time.Hour, "done")}))
		if !result.Closed || result.Failure != "" || len(fixture.forge.ClosedRequests()) != 0 {
			t.Fatalf("result = %#v, closed = %#v, want the close recorded without closing again", result, fixture.forge.ClosedRequests())
		}
		if recorded, err := fixture.store.Load(earlier.RunID); err != nil || recorded.PullRequest.Superseded == "" {
			t.Errorf("record = %#v (%v), want the clearing written on the run", recorded.PullRequest, err)
		}
	})
	t.Run("already merged on the forge", func(t *testing.T) {
		t.Parallel()
		fixture := newQueuedFixture(t)
		earlier := fixture.publishedRun(t, "yoyodyne-task", "run-11112222333344445555666677778888", 863, "job.txt")
		fixture.forge.Hold(earlier.Branch, publish.PullRequest{Number: 863, State: "MERGED", Merged: true})
		if again := fixture.convergeWithClosed(t, closedWork{closedFor(8*24*time.Hour, "done")}); len(again.ClosedItems) != 0 {
			t.Fatalf("pass = %#v, want nothing said about a merged request", again.ClosedItems)
		}
	})
}
