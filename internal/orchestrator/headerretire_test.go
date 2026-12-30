package orchestrator

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// retiredCheckouts records each checkout it is asked to remove.
type retiredCheckouts struct {
	removed  []gitworktree.Worktree
	branches []string
}

func (c *retiredCheckouts) ReleaseReplacedBranch(_ context.Context, branch, commit string) (bool, error) {
	c.branches = append(c.branches, branch+" at "+commit)
	return true, nil
}

func (c *retiredCheckouts) RemovePreservedWorktree(_ context.Context, worktree gitworktree.Worktree, _ gitworktree.UncommittedWork) (gitworktree.WorktreeRemoval, error) {
	c.removed = append(c.removed, worktree)
	return gitworktree.WorktreeRemoval{Path: worktree.Path, Registered: true, Removed: true}, nil
}

// stoppedHeaderLanding is the weekly header landing for the week of December
// 21, 2026, still in flight with nobody behind it and pull request #5711 open,
// which is how run c010fbcf was left.
func stoppedHeaderLanding(t *testing.T) (*runstate.Store, *orchestratortest.Forge, runstate.State) {
	t.Helper()
	runs, err := runstate.NewStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	from, to := strings.Repeat("1", 40), strings.Repeat("2", 40)
	landing := runstate.HeaderLanding{Week: time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC), TargetCommit: to,
		Moves: []runstate.HeaderMove{{DocumentID: "queue", Path: "docs/designs/queue.md", From: from, To: to}}}
	started := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	branch := "yoyodyne/headers/2026-12-21"
	state := runstate.State{SchemaVersion: runstate.StateSchemaVersion, RunID: landing.RunID(), ProductID: "yoyodyne", RepositoryID: "yoyodyne",
		WorkItemID: landing.WorkItemID(), WorkItemTitle: "Bringing 1 document header(s) up to date for the week of December 21, 2026",
		Backend: domain.BackendClaudeCode, Status: runstate.StatusRunning, Phase: runstate.PhaseChecking, StartedAt: started, UpdatedAt: started,
		Headers: &landing, TargetBranch: "main", Branch: branch, WorktreePath: "/state/worktrees/headers", BaseCommit: to,
		PullRequest: &runstate.PullRequest{Remote: "origin", Branch: branch, Number: 5711, URL: "https://github.example/yoyodyne/pull/5711", HeadCommit: to, State: "OPEN"}}
	if err := runs.Create(state); err != nil {
		t.Fatal(err)
	}
	forge := &orchestratortest.Forge{}
	forge.Hold(branch, publish.PullRequest{Number: 5711, State: "OPEN", HeadCommit: to})
	return runs, forge, state
}

var retiringTheHeaders = runstate.DocumentDecision{Reason: "a header landing's run is never run again", DecidedBy: "the development manager in conversation chat-dm at turn 9"}

// Retiring a stopped weekly header landing closes its pull request with the
// reason, deletes the branch it carried, removes its checkout, and ends the
// run, which gives back the document landing it held, all recorded on the
// run's own record. A pull request that cannot be closed records nothing, and
// a retry is never accepted.
func TestRetiringAStoppedHeaderLandingClosesItsPullRequestAndGivesBackItsLanding(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	runs, forge, state := stoppedHeaderLanding(t)
	checkouts, branches := &retiredCheckouts{}, &deletedBranches{}
	decider := DocumentDecider{Runs: runs, Publications: forge, Branches: branches, Checkouts: checkouts}

	forge.CloseErr = errors.New("HTTP 502")
	if _, err := decider.RetireDocument(ctx, state.RunID, retiringTheHeaders); err == nil || !strings.Contains(err.Error(), "not recorded") {
		t.Fatalf("retire with the forge failing = %v, want it refused with nothing recorded", err)
	}
	if kept := runByID(t, runs, state.RunID); kept.DocumentDecision != nil || !kept.HoldsDocumentLanding() || len(checkouts.removed) != 0 {
		t.Fatalf("run after a refused retirement = %s, decision %+v, removed %d; want it as it was", kept.Status, kept.DocumentDecision, len(checkouts.removed))
	}

	forge.CloseErr = nil
	said, err := decider.RetireDocument(ctx, state.RunID, retiringTheHeaders)
	if err != nil {
		t.Fatal(err)
	}
	retired := runByID(t, runs, state.RunID)
	if retired.DocumentDecision == nil || retired.DocumentDecision.Decision != runstate.DocumentDecisionRetire || !retired.DocumentDecision.PullRequestClosed {
		t.Fatalf("decision = %+v, want the retirement with its request closed", retired.DocumentDecision)
	}
	if retired.Status != runstate.StatusCancelled || retired.HoldsDocumentLanding() || !strings.Contains(retired.Failure, "never run again") {
		t.Fatalf("run = %s holding a landing %v, failure %q; want it ended, its landing given back", retired.Status, retired.HoldsDocumentLanding(), retired.Failure)
	}
	if !retired.WorktreeRemoved || len(checkouts.removed) != 1 || checkouts.removed[0].Path != state.WorktreePath {
		t.Fatalf("checkouts removed = %+v, record says removed %v; want its checkout removed", checkouts.removed, retired.WorktreeRemoved)
	}
	if want := state.Branch + " at " + state.PullRequest.HeadCommit; !retired.BranchRemoved || len(checkouts.branches) != 1 || checkouts.branches[0] != want {
		t.Fatalf("local branches removed = %v, record says removed %v; want %s", checkouts.branches, retired.BranchRemoved, want)
	}
	if len(branches.deleted) != 1 || branches.deleted[0] != state.Branch {
		t.Fatalf("branches deleted = %v, want %s", branches.deleted, state.Branch)
	}
	closed := forge.ClosedRequests()
	if len(closed) != 1 || closed[0].Number != 5711 || !strings.Contains(closed[0].Comment, "weekly header landing") || !strings.Contains(closed[0].Comment, "never run again") {
		t.Fatalf("closed = %+v, want #5711 closed with the reason", closed)
	}
	if !retired.DocumentDecisionSettles(retired.DocumentDecision.PublicationAt) {
		t.Fatal("the retirement settles none of the run's entries on the list")
	}
	if !strings.Contains(said, "every header stays as it was") || !strings.Contains(said, "given back") {
		t.Fatalf("she was told %q", said)
	}
	if again, err := decider.RetireDocument(ctx, state.RunID, retiringTheHeaders); err != nil || !strings.Contains(again, "already retired") || len(forge.ClosedRequests()) != 1 {
		t.Fatalf("a second retirement = %q, %v; want it answered with nothing more done", again, err)
	}
	if _, err := decider.RetryDocument(ctx, state.RunID, retiringTheHeaders); err == nil || !strings.Contains(err.Error(), "never run again") {
		t.Fatalf("a retry of a header landing = %v, want it refused", err)
	}
}
