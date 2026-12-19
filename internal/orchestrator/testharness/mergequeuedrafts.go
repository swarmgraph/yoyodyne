package testharness

import (
	"context"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// DraftForge keeps the fixture's forge's one pull request a draft the way
// GitHub does: its merge state reads DRAFT, and it refuses to merge a draft.
type DraftForge struct {
	T       *testing.T
	F       *PromotionFixture
	Forge   *orchestratortest.Forge
	Draft   bool
	Drafted int
	// Readied and returned count the requests to mark it ready and to return
	// it to draft; ReadyResets is how many requests to mark it ready drop,
	// and ReadyAppliedThenDropped makes a dropped one take effect anyway.
	Readied, Returned       int
	ReadyResets             int
	ReadyAppliedThenDropped bool
	// PushedAtReturn is what the candidate branch held on the remote each
	// time the request was returned to draft.
	PushedAtReturn []string
	MergedBy       string
}

func (d *DraftForge) EnsureDraft(ctx context.Context, request publish.Request) (publish.PullRequest, error) {
	d.Drafted++
	if len(d.Forge.Opened) == 0 {
		d.Draft = true
		d.Forge.MergeStatus = "DRAFT"
	}
	return d.Forge.Ensure(ctx, request)
}

func (d *DraftForge) DraftState(_ context.Context, number int) (publish.DraftState, error) {
	state := publish.DraftState{Number: number, State: "OPEN", Draft: d.Draft}
	if d.Forge.Merged {
		state.State, state.Merged, state.MergedBy = "MERGED", true, d.MergedBy
	}
	return state, nil
}

func (d *DraftForge) MarkReady(context.Context, int) error {
	d.Readied++
	if d.ReadyResets > 0 {
		d.ReadyResets--
		if d.ReadyAppliedThenDropped {
			d.SetReady()
		}
		return orchestratortest.ConnectionReset("mark pull request 1 ready")
	}
	d.SetReady()
	return nil
}

func (d *DraftForge) SetReady() {
	d.Draft = false
	d.Forge.MergeStatus = "CLEAN"
}

func (d *DraftForge) ReturnToDraft(_ context.Context, head string) error {
	d.Returned++
	held, _ := d.Forge.Git("rev-parse", "refs/heads/"+head)
	d.PushedAtReturn = append(d.PushedAtReturn, held)
	d.Draft = true
	d.Forge.MergeStatus = "DRAFT"
	return nil
}

// DraftWaits answers what GitHub says a draft's merge waits on: the required
// check "test", pending until passed is set.
type DraftWaits struct {
	D      *DraftForge
	Passed bool
}

func (w *DraftWaits) MergeWait(_ context.Context, number int) (publish.MergeWait, error) {
	check := publish.HeldMergeCheck{Name: "test", State: publish.RequiredCheckPending}
	if w.Passed {
		check.State = publish.RequiredCheckPassed
	}
	head := ""
	if opened := w.D.Forge.Opened; len(opened) > 0 {
		head, _ = w.D.Forge.Git("rev-parse", "refs/heads/"+opened[len(opened)-1].Head)
	}
	return publish.MergeWait{Number: number, HeadCommit: head, MergeState: w.D.Forge.MergeStatus, Draft: w.D.Draft, Required: []publish.HeldMergeCheck{check}}, nil
}

func NewDraftFixture(t *testing.T) (*PromotionFixture, *DraftForge, *DraftWaits) {
	t.Helper()
	f := NewPromotionFixture(t, LandProtected)
	d := &DraftForge{T: t, F: f, Forge: f.Forge.Forge}
	d.Forge.OnMerge = func() {
		if d.Draft {
			d.Forge.MergeErr = publish.MergeRefused{Number: 1, Method: publish.MergeCommit, Status: "DRAFT", Reason: "Pull request is still a draft"}
		}
	}
	waits := &DraftWaits{D: d}
	f.Promoter.Mergeable = f.Forge.Forge
	f.Promoter.Drafts = d
	f.Promoter.Waits = waits
	f.Promoter.ReadySettle = time.Millisecond
	return f, d, waits
}

func (f *PromotionFixture) CurrentAttempt() runstate.MergeQueuePromotionAttempt {
	f.T.Helper()
	landing := f.Landing()
	if len(landing.Attempts) == 0 {
		f.T.Fatal("the landing records no attempt")
	}
	return landing.Attempts[len(landing.Attempts)-1]
}
