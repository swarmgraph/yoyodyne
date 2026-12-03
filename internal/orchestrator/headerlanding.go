package orchestrator

// The weekly header landing (docs/designs/design-document-upkeep.md, section
// 5): one run of the harness's own that moves checked_at in the header of
// every document the record of document checks found still true at a later
// commit, and changes nothing else. internal/doccheck decides when it is made
// and what it moves (headers.go there); this lands it.
//
// It goes the way a document landing goes, without being one role's document:
// it is reserved against execution.document_landings and never a developer
// slot, its change lies wholly inside the artifact homes so the merge queue
// orders it and checks it as a document, it runs the declared document checks,
// and it is reviewed independently through reviewDocument. No conversation
// holds it, nothing is confirmed, and no document's revision log gains an
// entry. Before any check runs, gateHeaders refuses a change that does
// anything to a file but move its checked_at line, and the reviewer is told to
// refuse the same. A run handed back leaves every header on the target branch
// as it was; the next week's landing works its moves out afresh.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/repowrite"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// maxHeaderFileBytes bounds a document file the landing reads.
const maxHeaderFileBytes = artifact.MaxFileBytes

// headerReview is what the reviewer of a weekly header landing is told to
// check, in the bookkeeping item and in place of a developer's account.
const headerReview = "Only the checked_at line in each file's header may change, to the commit named for that file. Refuse the landing if anything else changed: any other line, any file not named, or a checked_at moved to any other commit."

// LandDocumentHeaders lands the week's header moves through a run of the
// harness's own, and returns the run's record as it stands when this returns,
// with false where no run was started: the landing has nothing to land here,
// is held, or waits for a document landing to free. A run of the same week
// already recorded is continued, or read back where it ended.
func (p Pipeline) LandDocumentHeaders(ctx context.Context, landing runstate.HeaderLanding) (runstate.State, bool, error) {
	if err := landing.Validate(); err != nil {
		return runstate.State{}, false, err
	}
	switch {
	case p.Config.Product.HasIntentRepository():
		return runstate.State{}, false, errors.New("this project keeps its documents in a companion intent repository, where the weekly header landing is not made")
	case !p.automatic():
		return runstate.State{}, false, errors.New("the weekly header landing is made only where the project integrates automatically")
	}
	if err := p.validateReviewPolicy(); err != nil {
		return runstate.State{}, false, err
	}
	p.Docket, p.Prices = nil, nil
	item := headerItem(landing)
	p.Tracker = &documentTracker{item: item}
	p.Selection = runstate.Selection{By: runstate.SelectedByScheduler, Reason: fmt.Sprintf("The first scheduled document pass of the week of %s found %d document(s) still true at a later commit than their header records; move checked_at in each, and nothing else, through a reviewed run of the harness's own.", landing.Week.Format("January 2, 2006"), len(landing.Moves))}
	if err := p.validateDispatch(); err != nil {
		return runstate.State{}, false, err
	}
	if _, held, err := p.operatorHold(); err != nil || held {
		return runstate.State{}, false, err
	}
	if existing, err := p.Store.Load(landing.RunID()); err == nil {
		return p.continueHeaders(ctx, existing)
	} else if !errors.Is(err, os.ErrNotExist) {
		return runstate.State{}, false, err
	}
	if _, held, err := p.holdIntake(item.ID); err != nil || held {
		return runstate.State{}, false, err
	}
	if err := p.Worktrees.ValidateReady(ctx); err != nil {
		return runstate.State{}, false, err
	}
	target, err := p.Worktrees.CurrentBranch(ctx)
	if err != nil {
		return runstate.State{}, false, err
	}
	state := runstate.State{SchemaVersion: runstate.StateSchemaVersion, RunID: landing.RunID(), ProductID: p.Config.Product.ID, RepositoryID: string(p.Config.Product.RepositoryID), WorkItemID: item.ID, WorkItemTitle: item.Title, Backend: p.reviewer().Backend, ConfigRevision: p.Config.Revision(), Build: p.Build, Status: runstate.StatusPending, Headers: &landing, TargetBranch: target}
	state, lease, err := p.reserveRun(ctx, state)
	var capacity runstate.CapacityError
	var existing runstate.ExistingWorkItemError
	switch {
	case errors.As(err, &capacity), errors.As(err, &existing):
		// Every document landing is taken, or another process reserved it; the
		// next scheduled pass tries again.
		return runstate.State{}, false, nil
	case err != nil:
		return runstate.State{}, false, err
	}
	defer lease.Release()
	a, err := p.headerRun(ctx, state, item)
	if err != nil {
		return runstate.State{}, true, err
	}
	worktree, err := a.cutOwnCheckout(ctx, gitworktree.CreateRequest{ResumeCreation: true, RunID: state.RunID, WorkItemID: item.ID, BaseRef: state.TargetBranch, TargetBranch: state.TargetBranch})
	if err != nil {
		_, err = a.fail(stoppedBy(runstate.StopHarness, fmt.Errorf("cut the checkout for the weekly header landing: %w", err)), runstate.StatusFailed)
		return p.headersSettled(state.RunID, err)
	}
	if err := a.startHarnessChange(worktree); err != nil {
		return runstate.State{}, true, err
	}
	if err := a.writeHeaders(ctx); err != nil {
		_, err = a.fail(err, runstate.StatusFailed)
		return p.headersSettled(state.RunID, err)
	}
	a.observe(ctx, deliveryDevelop, "produced")
	_, err = a.verifyReviewAndFinish(ctx)
	return p.headersSettled(state.RunID, err)
}

// continueHeaders takes up the week's run that is already recorded: one that
// ended is read back, one another process holds is left to it, and one in
// flight with nobody behind it is continued from its record where its change
// was committed, and otherwise ended.
func (p Pipeline) continueHeaders(ctx context.Context, existing runstate.State) (runstate.State, bool, error) {
	if existing.Status.Terminal() {
		return existing, true, nil
	}
	state, lease, err := p.Store.AdoptRun(ctx, existing.RunID)
	if errors.Is(err, runstate.ErrRunHeld) {
		return existing, true, nil
	}
	if err != nil {
		return runstate.State{}, true, err
	}
	defer lease.Release()
	if state.Headers == nil {
		return runstate.State{}, true, fmt.Errorf("run %s is not a weekly header landing", state.RunID)
	}
	item := headerItem(*state.Headers)
	item.Status = "in_progress"
	p.Tracker = &documentTracker{item: item}
	a, err := p.headerRun(ctx, state, item)
	if err != nil {
		return runstate.State{}, true, err
	}
	a.resumeDeliveryTrial()
	a.carryReviewEvidence()
	switch {
	case state.Integration != nil:
		a.outcome.Integration = &gitworktree.Integration{Branch: state.Branch, TargetBranch: state.Integration.TargetBranch, SourceCommit: state.Integration.SourceCommit, TargetCommit: state.Integration.TargetCommit, PreviousTargetCommit: state.Integration.PreviousTargetCommit, ThroughPullRequest: state.Integration.ThroughPullRequest}
		_, err = a.finish(ctx)
	case state.Phase == runstate.PhaseIntegrating:
		if err = a.recoverDocumentIntegration(ctx); err == nil {
			if a.state.Integration != nil {
				_, err = a.finish(ctx)
			} else {
				_, err = a.verifyReviewAndFinish(ctx)
			}
		}
	case state.HarnessCommit != "" && state.WorktreePath != "":
		_, err = a.verifyReviewAndFinish(ctx)
	default:
		_, err = a.fail(stoppedBy(runstate.StopOutside, errors.New("the run stopped before its header moves were committed, so it ends and next week's landing works them out again")), runstate.StatusFailed)
	}
	return p.headersSettled(state.RunID, err)
}

// headersSettled reads back the run's record after a step that may have
// ended it.
func (p Pipeline) headersSettled(runID string, err error) (runstate.State, bool, error) {
	saved, loadErr := p.Store.Load(runID)
	if loadErr != nil {
		return runstate.State{}, true, errors.Join(err, loadErr)
	}
	if saved.Status.Terminal() {
		// The run's ending is on its record, which is what the weekly pass reads.
		return saved, true, nil
	}
	return saved, true, err
}

// headerRun is the active run the weekly header landing is carried by.
func (p Pipeline) headerRun(ctx context.Context, state runstate.State, item beads.WorkItem) (*activeRun, error) {
	publishing, skipped, err := p.resolvePublishing(ctx)
	if err != nil {
		return nil, err
	}
	invariants, err := p.loadInvariants()
	if err != nil {
		return nil, err
	}
	a := &activeRun{pipeline: p, state: state, item: item, claimed: true, publishing: publishing, invariants: invariants,
		context: headerAccount(*state.Headers),
		outcome: Outcome{RunID: state.RunID, WorkItemID: state.WorkItemID, Status: state.Status, Phase: state.Phase, PublishSkipped: skipped, Summary: "Move checked_at in the headers of documents found still true.", PullRequest: state.PullRequest}}
	a.worktree = gitworktree.Worktree{RunID: state.RunID, WorkItemID: state.WorkItemID, Path: state.WorktreePath, Branch: state.Branch, BaseCommit: state.BaseCommit, TargetBranch: state.TargetBranch, HarnessCommit: state.HarnessCommit}
	a.outcome.Branch, a.outcome.WorktreePath, a.outcome.BaseCommit = state.Branch, state.WorktreePath, state.BaseCommit
	if err := a.claim(ctx); err != nil {
		return nil, err
	}
	if state.WorktreePath == "" {
		if err := a.beginDeliveryTrial(); err != nil {
			return nil, err
		}
		a.observe(ctx, deliveryClaim, "claimed")
	}
	return a, nil
}

// writeHeaders moves checked_at in each file the landing names through the
// confined writer, and commits and publishes the change. A header that no
// longer records the commit the move starts from stops the run without
// judging anything: the target branch moved on, and next week's landing works
// the moves out again.
func (a *activeRun) writeHeaders(ctx context.Context) error {
	landing := a.state.Headers
	root, err := repowrite.NewRoot(a.worktree.Path)
	if err != nil {
		return err
	}
	read := worktreeReader(root)
	for _, move := range landing.Moves {
		current, present, err := read(move.Path, maxHeaderFileBytes)
		if err != nil {
			return err
		}
		if !present {
			return stoppedBy(runstate.StopOutside, fmt.Errorf("%s is no longer on the target branch, so this landing stops and next week's works its moves out again", move.Path))
		}
		moved, err := doccoverage.MoveCheckedAt(current, move.From, move.To)
		if err != nil {
			return stoppedBy(runstate.StopOutside, fmt.Errorf("%s changed after the landing was worked out (%v), so this landing stops and next week's works its moves out again", move.Path, err))
		}
		if _, err := root.WriteFile(move.Path, moved); err != nil {
			return err
		}
	}
	return a.commitHarnessChange(ctx)
}

// gateHeaders refuses a weekly header landing whose change is anything but
// its moves: a path outside the artifact homes, a file it names no move for,
// or a named file whose content differs from the target's in more than its
// checked_at line moved to the named commit. It is settled before any check
// runs, and again at the promotion.
func (a *activeRun) gateHeaders(ctx context.Context, changed []string) error {
	if err := documentRouteRefusal(a.pipeline.Config, changed); err != nil {
		return err
	}
	root, err := repowrite.NewRoot(a.worktree.Path)
	if err != nil {
		return err
	}
	read := worktreeReader(root)
	return headerChangeRefusal(*a.state.Headers, changed, func(path string) ([]byte, []byte, error) {
		before, err := a.pipeline.Worktrees.FileAtCommit(ctx, a.worktree.BaseCommit, path, maxHeaderFileBytes)
		if err != nil {
			return nil, nil, err
		}
		after, _, err := read(path, maxHeaderFileBytes)
		return before.Content, after, err
	})
}

// headerChangeRefusal is gateHeaders' judgement over the changed paths, with
// read giving each file as the target holds it and as the change leaves it.
func headerChangeRefusal(landing runstate.HeaderLanding, changed []string, read func(path string) (before, after []byte, err error)) error {
	if len(changed) == 0 {
		return errors.New("the weekly header landing changed no file")
	}
	var refused []string
	for _, path := range changed {
		move, named := landing.Move(path)
		if !named {
			refused = append(refused, path+": the landing names no move for it")
			continue
		}
		before, after, err := read(path)
		if err != nil {
			return fmt.Errorf("read %s to compare it with the target: %w", path, err)
		}
		if err := doccoverage.OnlyCheckedAtMoved(before, after, move.From, move.To); err != nil {
			refused = append(refused, fmt.Sprintf("%s: %v", path, err))
		}
	}
	if len(refused) > 0 {
		return fmt.Errorf("the weekly header landing may only move checked_at in the files it names: %s", strings.Join(refused, "; "))
	}
	return nil
}

// headerItem is the bookkeeping item the weekly header landing is recorded
// under. Its grant names the files it may change and nothing else.
func headerItem(landing runstate.HeaderLanding) beads.WorkItem {
	description := headerAccount(landing)
	for _, path := range landing.Paths() {
		description += "\nprotected-path grant: " + path
	}
	return beads.WorkItem{ID: landing.WorkItemID(), Title: fmt.Sprintf("Moving checked_at in %d document header(s) for the week of %s", len(landing.Moves), landing.Week.Format("January 2, 2006")), Status: "open", Description: description}
}

// headerAccount is what the reviewer is told in place of a developer's
// account: each move, and what it is to refuse.
func headerAccount(landing runstate.HeaderLanding) string {
	var account strings.Builder
	fmt.Fprintf(&account, "The harness's weekly header landing. The record of document checks found each document below still true at a later commit than its header records, so the harness moves checked_at in its header to that commit. No role wrote this change, no document's revision log gains an entry, and nothing else may change.\n\n%s\n\n", headerReview)
	for _, move := range landing.Moves {
		fmt.Fprintf(&account, "- %s (%s): checked_at %s becomes %s\n", move.Path, move.DocumentID, move.From, move.To)
	}
	return account.String()
}

// headerGrants is what gateProtectedPaths grants the weekly header landing:
// the files it names, and nothing else.
func headerGrants(landing runstate.HeaderLanding) []string {
	return slices.Clone(landing.Paths())
}
