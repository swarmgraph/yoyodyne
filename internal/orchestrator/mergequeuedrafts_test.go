package orchestrator

// A candidate's pull request is a draft until the harness merges it
// (mergequeuedrafts.go): it opens as a draft, is marked ready only in the step
// that merges it once GitHub's required checks passed, waits out GitHub not
// answering, goes back to draft before a new commit is pushed and when its
// entry is withdrawn, and a merge a person makes is recorded as theirs, with a
// critical report where the harness had not marked it ready.

import (
	"context"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// draftForge keeps the fixture's forge's one pull request a draft the way
// GitHub does: its merge state reads DRAFT, and it refuses to merge a draft.
type draftForge struct {
	t       *testing.T
	f       *promotionFixture
	forge   *orchestratortest.Forge
	draft   bool
	drafted int
	// readied and returned count the requests to mark it ready and to return
	// it to draft; readyResets is how many requests to mark it ready drop,
	// and readyAppliedThenDropped makes a dropped one take effect anyway.
	readied, returned       int
	readyResets             int
	readyAppliedThenDropped bool
	// pushedAtReturn is what the candidate branch held on the remote each
	// time the request was returned to draft.
	pushedAtReturn []string
	mergedBy       string
}

func (d *draftForge) EnsureDraft(ctx context.Context, request publish.Request) (publish.PullRequest, error) {
	d.drafted++
	if len(d.forge.Opened) == 0 {
		d.draft = true
		d.forge.MergeStatus = "DRAFT"
	}
	return d.forge.Ensure(ctx, request)
}

func (d *draftForge) DraftState(_ context.Context, number int) (publish.DraftState, error) {
	state := publish.DraftState{Number: number, State: "OPEN", Draft: d.draft}
	if d.forge.Merged {
		state.State, state.Merged, state.MergedBy = "MERGED", true, d.mergedBy
	}
	return state, nil
}

func (d *draftForge) MarkReady(context.Context, int) error {
	d.readied++
	if d.readyResets > 0 {
		d.readyResets--
		if d.readyAppliedThenDropped {
			d.setReady()
		}
		return orchestratortest.ConnectionReset("mark pull request 1 ready")
	}
	d.setReady()
	return nil
}

func (d *draftForge) setReady() {
	d.draft = false
	d.forge.MergeStatus = "CLEAN"
}

func (d *draftForge) ReturnToDraft(_ context.Context, head string) error {
	d.returned++
	held, _ := d.forge.Git("rev-parse", "refs/heads/"+head)
	d.pushedAtReturn = append(d.pushedAtReturn, held)
	d.draft = true
	d.forge.MergeStatus = "DRAFT"
	return nil
}

// draftWaits answers what GitHub says a draft's merge waits on: the required
// check "test", pending until passed is set.
type draftWaits struct {
	d      *draftForge
	passed bool
}

func (w *draftWaits) MergeWait(_ context.Context, number int) (publish.MergeWait, error) {
	check := publish.HeldMergeCheck{Name: "test", State: publish.RequiredCheckPending}
	if w.passed {
		check.State = publish.RequiredCheckPassed
	}
	head := ""
	if opened := w.d.forge.Opened; len(opened) > 0 {
		head, _ = w.d.forge.Git("rev-parse", "refs/heads/"+opened[len(opened)-1].Head)
	}
	return publish.MergeWait{Number: number, HeadCommit: head, MergeState: w.d.forge.MergeStatus, Draft: w.d.draft, Required: []publish.HeldMergeCheck{check}}, nil
}

func newDraftFixture(t *testing.T) (*promotionFixture, *draftForge, *draftWaits) {
	t.Helper()
	f := newPromotionFixture(t, landProtected)
	d := &draftForge{t: t, f: f, forge: f.forge.Forge}
	d.forge.OnMerge = func() {
		if d.draft {
			d.forge.MergeErr = publish.MergeRefused{Number: 1, Method: publish.MergeCommit, Status: "DRAFT", Reason: "Pull request is still a draft"}
		}
	}
	waits := &draftWaits{d: d}
	f.promoter.Mergeable = f.forge.Forge
	f.promoter.Drafts = d
	f.promoter.Waits = waits
	f.promoter.ReadySettle = time.Millisecond
	return f, d, waits
}

func (f *promotionFixture) currentAttempt() runstate.MergeQueuePromotionAttempt {
	f.t.Helper()
	landing := f.landing()
	if len(landing.Attempts) == 0 {
		f.t.Fatal("the landing records no attempt")
	}
	return landing.Attempts[len(landing.Attempts)-1]
}
