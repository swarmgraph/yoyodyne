package orchestrator

// Closing the pull requests earlier runs left open once their work is over.
//
// The sweep in supersession.go closes a run's pull request when another run of
// the same item landed, on the harness's own record of that landing. Three
// kinds of request it does not reach stayed open for weeks, each one an
// approved change somebody could merge over its replacement by accident:
//
//   - the request of a run retired after its item merged (runretirement.go),
//     which keeps its branch and checkout and was never revisited;
//   - the request of a run whose item was closed or retired in the tracker
//     with no landing the harness recorded for it;
//   - a request whose change reached the target branch through another pull
//     request, a different commit with the same content.
//
// This step reads every ended run holding an open request and decides each one
// from three facts: whether the change is already on the target branch, and
// through which pull request (gitworktree's ChangeLanded); whether the item is
// open, closed, or retired; and whether a replacement is on record (the
// retirement's confirmed merge, or a later run of the item that landed).
//
//   - A change already on the target through another pull request is closed
//     naming that pull request, whatever the item's state.
//   - An open item's request is otherwise never touched: it may be waiting in a
//     merge queue, held for the development manager, or about to be repaired.
//   - A closed item's request is closed where its change is on the target or a
//     replacement is on record, and kept otherwise — the request, its branch
//     and its checkout — with the reason on the item and a finding the
//     development manager is shown, because an item can be closed while its
//     work never reached the target, and that request is then the only copy.
//   - A retired item's request with neither is closed only once that finding
//     has been shown, saying the item was retired; its branches are kept.
//
// A request kept for a closed item is not kept for ever. Following the design
// for clearing leftovers of finished work
// (docs/designs/clearing-leftovers-of-finished-work.md, section 1), it is
// closed with its branch and checkout kept, at the first sweep where one of
// these holds:
//
//   - the item's closing names a commit on the target branch, or another item
//     that has landed;
//   - the development manager recorded "retire-kept-change" on the run;
//   - the item has been closed more than a week and no run is going on it.
//
// The same holds for a closed item's run whose change was promoted and whose
// merge the forge dropped or was never asked to make, which the harness owes
// nothing further (keptChangeCandidate). Every one of those facts is read
// again on each sweep, so a sweep stopped after deciding and before closing
// decides the same at the next one, and a request already closed on the forge
// is closed again without a second comment.
//
// A closed request's remote branch, local branch and checkout are let go where
// the work landed or was replaced: the checkout's uncommitted work is kept on a
// run-scoped ref first, and each branch is deleted only at the exact commit the
// request carried, which the forge keeps on the closed request.
//
// A document run that stopped is left to documentsupersession.go. A document
// run whose change was promoted and whose merge the forge dropped, or was never
// asked to make, is a kept change like a code run's, with two differences. Its
// record holds its own run identifier where a work item belongs, so its item is
// the one the run records (runstate.State.DocumentItemSays): the item filed for
// it, or the one its revision names, and none where neither exists. And a later
// run of the same document that landed a revision written no earlier replaces
// it whatever its item says, or where it has no item, because the document's
// owner has written the copy on the target since (documentReplacement).
//
// A weekly header landing is the harness's own run and has no work item: its
// record holds its own run identifier where an item belongs, and the tracker
// holds no such item, so nothing here looks one up or notes one under the
// run's name (publicationItem). Once such a run has ended without landing,
// nothing can land it, because a header landing is never run again within its
// week (docs/designs/design-document-upkeep.md, section 5). So its request is
// closed at the first sweep after it ended, with a comment saying the landing
// ended and every header stays as it was, its branch is deleted, its checkout
// removed, and the close recorded on the run (endedHeaderLanding). That holds
// whether or not the development manager has decided the stop yet: a `wait`
// leaves nothing to merge, and a later `retire` finds the request already
// closed. A header landing still going, one that succeeded, and one whose
// change was promoted are left alone, as any run's are.
//
// A request the earlier sweep in the same pass already acted on is left to it,
// so no request is closed twice.

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// LandedChanges is the repository access this step needs beyond the sweep's:
// reading whether a change is on its target, and letting a replaced branch go.
// It is satisfied by gitworktree.Manager.
type LandedChanges interface {
	ChangeLanded(ctx context.Context, targetBranch, head string) (gitworktree.ChangeLanding, error)
	ReleaseReplacedBranch(ctx context.Context, branch, commit string) (bool, error)
}

// retiredWithoutBeingDone is how the tracker's close reason begins on an item
// the Lead Product Manager retired, as chat's tracker writes it.
const retiredWithoutBeingDone = "Retired from the backlog without being done"

// ClosedItemPublication is one earlier run's open pull request and what this
// step did with it.
type ClosedItemPublication struct {
	Finding        *readmodel.Attention `json:"finding,omitempty"`
	FindingProblem string               `json:"finding_problem,omitempty"`
	RunID          string               `json:"run_id"`
	WorkItemID     string               `json:"work_item_id"`
	WorkItemTitle  string               `json:"work_item_title,omitempty"`
	Number         int                  `json:"number"`
	URL            string               `json:"url,omitempty"`
	// Why is the reason it was closed or kept, in the words the comment and the
	// item's note use.
	Why string `json:"why"`
	// ReplacedBy is what replaced the request, where something did.
	ReplacedBy    string `json:"replaced_by,omitempty"`
	Closed        bool   `json:"closed"`
	Kept          bool   `json:"kept,omitempty"`
	BranchDeleted bool   `json:"branch_deleted,omitempty"`
	// Released lists what of the run's own copy was let go: its checkout, its
	// local branch. ReleaseKept says why something was not.
	Released    []string `json:"released,omitempty"`
	ReleaseKept string   `json:"release_kept,omitempty"`
	// KeptOn is the branch that keeps the change of a request closed without
	// letting anything go.
	KeptOn        string `json:"kept_on,omitempty"`
	PreservedWork string `json:"preserved_work,omitempty"`
	Failure       string `json:"failure,omitempty"`
	ItemProblem   string `json:"item_problem,omitempty"`
}

// closedItemAction is what to do with one request.
type closedItemAction int

const (
	leaveRequest closedItemAction = iota
	closeRequest
	keepRequest
)

// requestDecision is the decision about one request, made from what was
// read and nothing else, so it can be tested apart from the forge and Git.
type requestDecision struct {
	action closedItemAction
	// why says in a sentence why the request is closed or kept.
	why string
	// replacedBy names the vehicle, where one replaced the request.
	replacedBy string
	// release says the run's branches and checkout may be let go.
	release bool
	// vehicle is what the run's record keeps as what ended the request, where
	// that is not replacedBy.
	vehicle string
	// clearing says the request is a closed item's kept change being cleared,
	// which a forge that already merged it leaves nothing to say about.
	clearing bool
}

// closedItemCandidate reports a run holding a pull request this step may
// decide about: harness-opened by being on a run record, open as far as the
// record says, not merged, queued, handed back or already retired by anything,
// and from a run that has ended. A run that integrated is its own request's
// landing, and a run admitted to the harness's merge queue has that queue close
// its request (mergequeueretire.go), so neither is decided here. A run that
// succeeded and waits for a person to merge is a candidate like any other: the
// decision leaves it alone while its item is open and its change has not
// landed through another pull request. A document's request is the document
// clean-up's.
func closedItemCandidate(state runstate.State) bool {
	published := state.PullRequest
	if published == nil || state.Document != nil {
		return false
	}
	if published.Merged || published.MergeQueued || published.HandedBack != nil || strings.TrimSpace(published.Superseded) != "" || !stillOpen(*published) {
		return false
	}
	if !state.Status.Terminal() {
		return false
	}
	if state.Retirement == nil && (state.Integration != nil || state.MergeQueue != nil) {
		return false
	}
	return true
}

// keptChangeCandidate reports a run closedItemCandidate leaves out whose
// request this step may still clear once its item is closed: a run whose change
// was promoted and whose merge the forge dropped, or was never asked to make,
// and which the harness owes nothing further. A merge the forge still holds is
// left to the sweeps that read its checks, and a run in the harness's merge
// queue to that queue. A document run is one too: its request is decided by its
// recorded item (publicationItem) and by later landings of its document.
func keptChangeCandidate(state runstate.State) bool {
	published := state.PullRequest
	if published == nil || state.Retirement != nil || state.MergeQueue != nil || state.Integration == nil {
		return false
	}
	if published.Merged || published.MergeQueued || published.HandedBack != nil || strings.TrimSpace(published.Superseded) != "" || !stillOpen(*published) {
		return false
	}
	return state.Status.Terminal() && !state.Outstanding() && !state.WaitingForPersonMerge()
}

// publicationItem is the work item a run's request belongs to. A document run
// records its own run identifier where a work item belongs, so its item is the
// one the run records for its publication, and empty where it records none. A
// weekly header landing records its own run identifier too and has no item at
// all, so its is empty.
func publicationItem(state runstate.State) string {
	if state.Headers != nil {
		return ""
	}
	if state.Document != nil {
		return state.DocumentItemSays()
	}
	return state.WorkItemID
}

// documentReplacement names the latest later run of the same document, onto the
// same target branch, that landed a revision written no earlier than this run's,
// and is empty where there is none. That landing replaced this run's copy: the
// copy on the target is the newer one, and merging this request would put the
// older text back over it. A promotion through a pull request counts only once
// the forge merged it.
func documentReplacement(state runstate.State, recorded []runstate.State) string {
	if state.Document == nil {
		return ""
	}
	mine := state.Document.Candidate.Artifact
	var latest runstate.State
	for _, other := range recorded {
		if other.RunID == state.RunID || other.Document == nil || other.Integration == nil || handedBack(other) {
			continue
		}
		theirs := other.Document.Candidate.Artifact
		if theirs.ID != mine.ID || theirs.Kind != mine.Kind || other.Integration.TargetBranch != state.TargetBranch {
			continue
		}
		if other.Integration.ThroughPullRequest && (other.PullRequest == nil || !other.PullRequest.Merged) {
			continue
		}
		if documentWrittenAt(other).Before(documentWrittenAt(state)) || !landedAfter(other, state.StartedAt) {
			continue
		}
		if latest.RunID == "" || laterLanding(other, latest) {
			latest = other
		}
	}
	if latest.RunID == "" {
		return ""
	}
	return supersessionOf(latest).Vehicle()
}

// keptChangeWeek is how long a closed item's kept change is left for somebody
// to want it before the harness clears it by itself.
const keptChangeWeek = 7 * 24 * time.Hour

// keptChangeClearing is what decides whether a closed item's kept change is
// cleared: read by the sweep, and decided by clearKeptChange apart from the
// forge and Git.
type keptChangeClearing struct {
	// named is what the item's closing names as having replaced the change,
	// checked: a commit on the target branch, or another item that has landed.
	named string
	// retired is the development manager's decision to retire the kept change.
	retired *runstate.TriageDecision
	// runGoing says some run of the item has not ended.
	runGoing bool
	now      time.Time
}

// clearKeptChange decides whether a closed item's kept change is cleared, and
// if it is, closes the request and keeps its branch and checkout. A replacement
// the closing names comes first, then the development manager's decision, then
// the week.
func clearKeptChange(state runstate.State, item *beads.WorkItem, clearing keptChangeClearing) (requestDecision, bool) {
	if item == nil || item.Status != "closed" {
		return requestDecision{}, false
	}
	kept := "its change is kept on branch " + state.PullRequest.Branch
	switch {
	case clearing.named != "":
		return requestDecision{
			action:     closeRequest,
			why:        "the work item is closed and its closing names what replaced this change, " + clearing.named + ", so this pull request will not be merged",
			replacedBy: clearing.named,
			clearing:   true,
		}, true
	case clearing.retired != nil:
		return requestDecision{
			action:   closeRequest,
			why:      fmt.Sprintf("the work item is closed and the development manager retired this kept change, %s: %s", clearing.retired.Cite(), singleLine(clearing.retired.Reason, 400)),
			vehicle:  "retired by the development manager's decision; " + kept,
			clearing: true,
		}, true
	case !clearing.runGoing && !item.ClosedAt.IsZero() && clearing.now.Sub(item.ClosedAt) > keptChangeWeek:
		return requestDecision{
			action:   closeRequest,
			why:      fmt.Sprintf("the work item has been closed since %s, more than a week, and no run is going on it, so this pull request will not be merged", item.ClosedAt.UTC().Format(time.RFC3339)),
			vehicle:  "cleared by the harness a week after its work item closed; " + kept,
			clearing: true,
		}, true
	}
	return requestDecision{}, false
}

// clearReplacedDocument decides a document run's kept change that a later
// landing of its document replaced (documentReplacement): the request is closed
// naming that landing, and its branch and checkout are kept as for any kept
// change.
func clearReplacedDocument(state runstate.State, recorded []runstate.State) (requestDecision, bool) {
	named := documentReplacement(state, recorded)
	if named == "" {
		return requestDecision{}, false
	}
	return requestDecision{
		action:     closeRequest,
		why:        "a later run landed a newer copy of document " + state.Document.Candidate.Artifact.ID + ", by " + named + ", so this pull request will not be merged",
		replacedBy: named,
		clearing:   true,
	}, true
}

// closingCommit and closingItem find what an item's closing may name as having
// replaced its change: a full commit identifier, and a work item identifier.
var (
	closingCommit = regexp.MustCompile(`\b[0-9a-f]{40}\b`)
	closingItem   = regexp.MustCompile(`\b[a-z][a-z0-9]*-[a-z0-9]+(?:\.[0-9]+)*\b`)
)

// TargetCommits is the repository read naming a replacement needs: whether a
// commit is on the target branch. It is satisfied by gitworktree.Manager.
type TargetCommits interface {
	ContainsCommit(ctx context.Context, commit, branch string) (bool, error)
}

// namedReplacement is what the item's closing names as having replaced the
// run's change, where what it names holds: a commit the target branch carries,
// or another work item that is closed and was not retired without being done.
// It is empty where the closing names nothing that holds.
func (r Reconciler) namedReplacement(ctx context.Context, state runstate.State, item beads.WorkItem, closed map[string]beads.WorkItem) string {
	reason := item.CloseReason
	if commits, ok := r.Worktrees.(TargetCommits); ok && state.TargetBranch != "" {
		for _, commit := range closingCommit.FindAllString(reason, -1) {
			if on, err := commits.ContainsCommit(ctx, commit, state.TargetBranch); err == nil && on {
				return fmt.Sprintf("commit %s on %s", commit, state.TargetBranch)
			}
		}
	}
	for _, id := range closingItem.FindAllString(reason, -1) {
		other, found := closed[id]
		if !found || id == publicationItem(state) || strings.HasPrefix(strings.TrimSpace(other.CloseReason), retiredWithoutBeingDone) {
			continue
		}
		return "work item " + id + ", which has landed"
	}
	return ""
}

// keptChangeRetired is the development manager's standing decision to retire
// the run's kept change, and nil where she recorded none or it cannot be read.
func (r Reconciler) keptChangeRetired(state runstate.State) *runstate.TriageDecision {
	if r.Store == nil {
		return nil
	}
	ledger := r.Store.Triage()
	if ledger == nil {
		return nil
	}
	counters, err := ledger.Counters(state.WorkItemID)
	if err != nil {
		return nil
	}
	standing, found := runstate.StandingAboutRunIn(state, counters, r.clock().Now())
	decision := standing.TriageDecision()
	if !found || decision.Decision != runstate.TriageDecisionRetireKeptChange {
		return nil
	}
	return &decision
}

// keptChangeClearingOf reads what clearKeptChange decides from.
func (r Reconciler) keptChangeClearingOf(ctx context.Context, state runstate.State, item beads.WorkItem, closed map[string]beads.WorkItem, recorded []runstate.State) keptChangeClearing {
	clearing := keptChangeClearing{
		named:   r.namedReplacement(ctx, state, item, closed),
		retired: r.keptChangeRetired(state),
		now:     r.clock().Now(),
	}
	belongs := publicationItem(state)
	for _, other := range recorded {
		if belongs != "" && publicationItem(other) == belongs && !other.Status.Terminal() {
			clearing.runGoing = true
			break
		}
	}
	return clearing
}

// decideClosedItemPublication decides one request. item is nil where the
// tracker's closed work could not be read or does not include the item, which
// is read as open; landing is nil where it could not be read.
func decideClosedItemPublication(state runstate.State, item *beads.WorkItem, landing *gitworktree.ChangeLanding, replacement string) requestDecision {
	if state.Headers != nil {
		return endedHeaderLanding(state)
	}
	target := state.TargetBranch
	if landing != nil && landing.Landed && landing.Number > 0 && landing.Number != state.PullRequest.Number {
		return requestDecision{
			action:     closeRequest,
			why:        fmt.Sprintf("its change is already on %s: it landed through pull request #%d (commit %s), so merging this one would add nothing", target, landing.Number, shortCommit(landing.Commit)),
			replacedBy: fmt.Sprintf("pull request #%d, commit %s on %s", landing.Number, landing.Commit, target),
			release:    true,
		}
	}
	if item == nil || item.Status != "closed" {
		return requestDecision{action: leaveRequest}
	}
	if landing != nil && landing.Landed {
		return requestDecision{
			action:     closeRequest,
			why:        fmt.Sprintf("the work item is closed and its change is already on %s, brought in by commit %s", target, shortCommit(landing.Commit)),
			replacedBy: fmt.Sprintf("commit %s on %s", landing.Commit, target),
			release:    true,
		}
	}
	if replacement != "" {
		return requestDecision{
			action:     closeRequest,
			why:        "the work item is closed and its work landed through " + replacement + ", so this earlier pull request will not be merged",
			replacedBy: replacement,
			release:    true,
		}
	}
	if strings.HasPrefix(strings.TrimSpace(item.CloseReason), retiredWithoutBeingDone) {
		if retiredRequestShown(state) {
			return requestDecision{
				action: closeRequest,
				why:    "the work item was retired without being done, and the development manager has been shown this pull request, so it will not be merged",
			}
		}
		return requestDecision{
			action: keepRequest,
			why: fmt.Sprintf("the work item was retired without being done, and nothing shows its change on %s or names what replaced it; pull request #%d %s, and is closed at a later sweep once it has been shown",
				target, state.PullRequest.Number, ownership.PublicationKeptForDecision),
		}
	}
	return requestDecision{
		action: keepRequest,
		why: fmt.Sprintf("the work item is closed, but nothing shows its change on %s or names what replaced it, so this may be the only copy of the work; pull request #%d %s to decide",
			target, state.PullRequest.Number, ownership.PublicationKeptForDecision),
	}
}

// endedHeaderLanding decides the request of a weekly header landing that has
// ended: closed, with its branch and checkout let go, since a header landing is
// never run again within its week and nothing can land this one (see the top
// of this file). One that succeeded has landed its moves or is waiting for
// their merge, and is left alone.
func endedHeaderLanding(state runstate.State) requestDecision {
	if state.Headers == nil || state.Status == runstate.StatusSucceeded {
		return requestDecision{action: leaveRequest}
	}
	week := state.Headers.Week.Format("January 2, 2006")
	ended := "ended without landing"
	if retired := state.DocumentDecision; retired != nil {
		ended = fmt.Sprintf("was retired by %s (%s)", retired.DecidedBy, oneline.Fold(retired.Reason, 300))
	} else if failure := strings.TrimSpace(state.Failure); failure != "" {
		ended = fmt.Sprintf("ended without landing (%s)", oneline.Fold(failure, 300))
	}
	return requestDecision{
		action: closeRequest,
		why: fmt.Sprintf("the weekly header landing for the week of %s %s, and a header landing is never run again within its week, so this pull request will not be merged; every header on %s stays as it was, and the next week's landing works the header moves out afresh",
			week, ended, state.TargetBranch),
		vehicle: fmt.Sprintf("nothing: the weekly header landing for the week of %s ended, and a header landing is never run again within its week", week),
		release: true,
	}
}

// retiredRequestShown reports a retired item's kept request having been put in
// front of the development manager: the finding saying so was delivered on an
// earlier sweep.
func retiredRequestShown(state runstate.State) bool {
	for _, finding := range state.ReconcileFindings {
		if finding.Step == runstate.ReconcileSuperseded && !finding.Pending &&
			strings.Contains(finding.Problem, "retired without being done") && strings.Contains(finding.Problem, ownership.PublicationKeptForDecision) {
			return true
		}
	}
	return false
}

// recordedReplacement names a replacement the harness's own records hold for a
// run's request: the confirmed merge its retirement names, or the latest later
// run of the same item that landed.
func recordedReplacement(state runstate.State, recorded []runstate.State) string {
	if retirement := state.Retirement; retirement != nil {
		return fmt.Sprintf("pull request #%d, which the forge merged for run %s at commit %s on %s", retirement.Number, retirement.RunID, retirement.Commit, retirement.TargetBranch)
	}
	var latest runstate.State
	for _, other := range recorded {
		if other.RunID == state.RunID || other.WorkItemID != state.WorkItemID || other.Integration == nil || handedBack(other) || droppedPullRequestMerge(other) || !landedAfter(other, state.StartedAt) {
			continue
		}
		if latest.RunID == "" || laterLanding(other, latest) {
			latest = other
		}
	}
	if latest.RunID == "" {
		return ""
	}
	return supersessionOf(latest).Vehicle()
}

// sweepClosedItemPublications decides every candidate request and acts on it.
// handled names the runs the earlier sweep in this pass already acted on.
func (r Reconciler) sweepClosedItemPublications(ctx context.Context, recorded []runstate.State, handled map[string]bool) ([]ClosedItemPublication, error) {
	results := make([]ClosedItemPublication, 0)
	candidates := make([]runstate.State, 0)
	for _, state := range recorded {
		if !handled[state.RunID] && (closedItemCandidate(state) || keptChangeCandidate(state)) {
			candidates = append(candidates, state)
		}
	}
	if len(candidates) == 0 {
		return results, nil
	}
	closed, listErr := r.closedItemsByID(ctx)
	landings, _ := r.Worktrees.(LandedChanges)
	for _, state := range candidates {
		if ctx.Err() != nil {
			return results, errors.Join(listErr, ctx.Err())
		}
		var item *beads.WorkItem
		if found, ok := closed[publicationItem(state)]; ok {
			item = &found
		}
		// A promoted run whose merge the forge dropped is decided only by the
		// rules for clearing a kept change: its change may be on the local target
		// through its own promotion, which is not a replacement, and nothing about
		// it is let go. A document's later landing comes first, whatever its item.
		if !closedItemCandidate(state) {
			decision, clear := clearReplacedDocument(state, recorded)
			if !clear && item != nil {
				decision, clear = clearKeptChange(state, item, r.keptChangeClearingOf(ctx, state, *item, closed, recorded))
			}
			if !clear {
				continue
			}
			if result, acted := r.actOnClosedItemPublication(ctx, state, item, decision, landings); acted {
				result.Finding, result.FindingProblem = r.recordReconcileFinding(ctx, result.RunID, runstate.ReconcileSuperseded, result.Failure)
				results = append(results, result)
			}
			continue
		}
		var landing *gitworktree.ChangeLanding
		var landingProblem string
		if landings != nil && state.PullRequest.HeadCommit != "" && state.TargetBranch != "" {
			read, err := landings.ChangeLanded(ctx, state.TargetBranch, state.PullRequest.HeadCommit)
			switch {
			case err != nil:
				landingProblem = err.Error()
			case read.Unread != "":
				landingProblem = read.Unread
			default:
				landing = &read
			}
		}
		decision := decideClosedItemPublication(state, item, landing, recordedReplacement(state, recorded))
		if decision.action == leaveRequest {
			continue
		}
		if decision.action == keepRequest {
			if cleared, clear := clearKeptChange(state, item, r.keptChangeClearingOf(ctx, state, *item, closed, recorded)); clear {
				decision = cleared
			}
		}
		if decision.action == keepRequest && landingProblem != "" {
			decision.why += "; whether its change is on " + state.TargetBranch + " could not be read: " + landingProblem
		}
		result, acted := r.actOnClosedItemPublication(ctx, state, item, decision, landings)
		if !acted {
			continue
		}
		problem := result.Failure
		if result.Kept {
			problem = result.Why
		}
		result.Finding, result.FindingProblem = r.recordReconcileFinding(ctx, result.RunID, runstate.ReconcileSuperseded, problem)
		results = append(results, result)
	}
	if listErr != nil {
		listErr = &ClosedItemsUnread{Need: "close the pull requests earlier runs left open for closed and retired work items", Err: listErr}
	}
	return results, listErr
}

// closedItemsByID reads the closed work once for this step, from the sweep's
// shared listing where it has one. A listing the tracker cut short is used for
// what it holds.
func (r Reconciler) closedItemsByID(ctx context.Context) (map[string]beads.WorkItem, error) {
	var lister closedItemLister
	switch {
	case r.ClosedListing != nil:
		lister = r.ClosedListing
	default:
		listing, ok := r.Tracker.(closedItemLister)
		if !ok {
			// A sweep wired with a tracker that cannot list reads every item as
			// open, which closes nothing on an item's state: only a change already
			// on its target through another pull request is acted on.
			return map[string]beads.WorkItem{}, nil
		}
		lister = listing
	}
	items, err := lister.List(ctx, "closed")
	var cut *beads.ListingCut
	if errors.As(err, &cut) {
		items, err = cut.Items, nil
	}
	closed := make(map[string]beads.WorkItem, len(items))
	for _, item := range items {
		closed[item.ID] = item
	}
	return closed, err
}

// actOnClosedItemPublication closes or keeps one request under its run's lease,
// and reports whether there is anything to say about it. The record is read
// again under the lease, so a request something else settled since the listing
// is left alone, and a run a live process holds is that process's.
func (r Reconciler) actOnClosedItemPublication(ctx context.Context, recorded runstate.State, item *beads.WorkItem, decision requestDecision, landings LandedChanges) (ClosedItemPublication, bool) {
	result := ClosedItemPublication{
		RunID:         recorded.RunID,
		WorkItemID:    nonEmpty(publicationItem(recorded), recorded.WorkItemID),
		WorkItemTitle: itemTitle(recorded, item),
		Number:        recorded.PullRequest.Number,
		URL:           recorded.PullRequest.URL,
		Why:           decision.why,
		ReplacedBy:    decision.replacedBy,
	}
	if decision.action == keepRequest {
		// Nothing is touched: the finding recorded after this says why, on the
		// item and in front of the development manager.
		if hasKeptFinding(recorded, decision.why) {
			return result, false
		}
		result.Kept = true
		return result, true
	}
	if r.Publisher == nil {
		result.Failure = fmt.Sprintf("pull request #%d %s, because this sweep has no forge access", result.Number, ownership.PublicationNotClosed)
		return result, true
	}
	state, lease, err := r.Store.AdoptRun(ctx, recorded.RunID)
	switch {
	case errors.Is(err, runstate.ErrRunHeld):
		return ClosedItemPublication{}, false
	case err != nil:
		result.Failure = fmt.Sprintf("pull request #%d %s: the record of run %s could not be taken: %v", result.Number, ownership.PublicationNotClosed, recorded.RunID, err)
		return result, true
	}
	defer lease.Release()
	if !closedItemCandidate(state) && !keptChangeCandidate(state) {
		return ClosedItemPublication{}, false
	}
	published := *state.PullRequest
	closure, err := r.Publisher.Close(ctx, publish.CloseRequest{
		Head:    published.Branch,
		Number:  published.Number,
		Comment: renderClosedItemComment(state, result.WorkItemTitle, decision),
		Mark:    forgeMark(ctx, r.Factory, state.ProductID),
	})
	if err != nil {
		result.Failure = closeFailure(published.Number, err)
		return result, true
	}
	if closure.Merged && decision.clearing {
		// Nothing is left to clear: the sweep that refreshes publications records
		// the merge, and that settles the entry.
		return ClosedItemPublication{}, false
	}
	if closure.Merged {
		result.Failure = fmt.Sprintf("pull request #%d %s: the forge says it is merged, so its own work reached the remote; the sweep that refreshes publications records the merge on run %s", published.Number, ownership.PublicationNotClosed, state.RunID)
		return result, true
	}
	result.Closed = true
	updated, err := r.Store.Update(ctx, state.RunID, runstate.PullRequestSuperseded{
		Number: published.Number, Vehicle: closedVehicle(decision), State: "CLOSED", At: r.clock().Now(), Wrote: closeCommentID(closure),
	})
	if err != nil {
		// The forge is settled and the record is not, so the next sweep asks the
		// forge again; Close reports a closed request without a second comment.
		result.Failure = fmt.Sprintf("pull request #%d was closed and run %s's record could not say so: %v", published.Number, state.RunID, err)
		return result, true
	}
	state = updated
	// A run waiting for a person to merge its request stops waiting once the
	// harness has closed that request. Left waiting, the forge check would read
	// the close as somebody declining the change and give the item back.
	if state.WaitingForPersonMerge() && state.PersonMerge.Number == published.Number {
		now := r.clock().Now()
		ended, err := r.Store.Update(ctx, state.RunID, runstate.PersonMergeReturned{
			Number: published.Number, ClosedBy: "Yoyodyne", ClosedAt: now, ForgeState: "CLOSED", At: now,
		})
		if err != nil {
			result.Failure = fmt.Sprintf("pull request #%d was closed and run %s could not be recorded as no longer waiting for a person to merge it: %v", published.Number, state.RunID, err)
			return result, true
		}
		state = ended
	}
	if decision.release {
		r.releaseReplacedRun(ctx, &state, landings, &result)
	} else {
		result.KeptOn = published.Branch
	}
	result.ItemProblem = r.noteClosedItemPublication(ctx, state, result)
	return result, true
}

// hasKeptFinding reports the same keep already recorded on the run, which needs
// no second line on every sweep.
func hasKeptFinding(state runstate.State, why string) bool {
	for _, finding := range state.ReconcileFindings {
		if finding.Step == runstate.ReconcileSuperseded && !finding.Pending && finding.Problem == runstate.RecordReconcileProblem(why) {
			return true
		}
	}
	return false
}

// closedVehicle is what the run's record keeps as what ended its request.
func closedVehicle(decision requestDecision) string {
	if decision.vehicle != "" {
		return decision.vehicle
	}
	if decision.replacedBy != "" {
		return decision.replacedBy
	}
	return "its work item was retired without being done"
}

// releaseReplacedRun lets go of the run's remote branch, checkout and local
// branch, in the order that never strands one: the checkout holds the local
// branch, so it goes first, with its uncommitted work kept on a ref. A recovery
// the development manager decided on the run keeps all of it, unless the run
// was retired, which ended any such recovery.
func (r Reconciler) releaseReplacedRun(ctx context.Context, state *runstate.State, landings LandedChanges, result *ClosedItemPublication) {
	published := *state.PullRequest
	worktree := worktreeOf(*state)
	worktree.Branch = published.Branch
	if err := r.Worktrees.DeleteRemoteBranch(ctx, worktree, published.HeadCommit); err != nil {
		result.ReleaseKept = fmt.Sprintf("the branch %s on the forge was not deleted: %v", published.Branch, err)
	} else {
		result.BranchDeleted = true
	}
	if state.Retirement == nil {
		kept, release := r.recoveryNeedsArtifacts(ctx, *state)
		release()
		if kept != "" {
			result.ReleaseKept = joinKept(result.ReleaseKept, kept)
			return
		}
	}
	if state.WorktreePath != "" && !state.WorktreeRemoved {
		removal, err := r.Worktrees.RemovePreservedWorktree(ctx, worktreeOf(*state), gitworktree.CaptureUncommittedWork)
		switch {
		case err != nil:
			result.ReleaseKept = joinKept(result.ReleaseKept, fmt.Sprintf("the checkout %s was not removed: %v", state.WorktreePath, err))
			return
		case removal.Kept != "":
			result.ReleaseKept = joinKept(result.ReleaseKept, removal.Kept)
			return
		case removal.Removed:
			result.Released = append(result.Released, "checkout "+state.WorktreePath)
			result.PreservedWork = removal.PreservedWork
			if problem := r.recordSweptWorktree(state, removal.PreservedWork); problem != "" {
				result.ReleaseKept = joinKept(result.ReleaseKept, problem)
			}
		}
	}
	if landings == nil || state.Branch == "" || state.BranchRemoved {
		return
	}
	// The local branch goes only at the commit the request carried; one that
	// moved past it holds something the request never had.
	if _, err := landings.ReleaseReplacedBranch(ctx, state.Branch, published.HeadCommit); err != nil {
		result.ReleaseKept = joinKept(result.ReleaseKept, fmt.Sprintf("the branch %s was kept: %v", state.Branch, err))
		return
	}
	result.Released = append(result.Released, "branch "+state.Branch)
	if problem := r.recordSweptBranch(*state); problem != "" {
		result.ReleaseKept = joinKept(result.ReleaseKept, problem)
	}
}

func joinKept(kept, more string) string {
	if kept == "" {
		return more
	}
	return kept + "; " + more
}

// noteClosedItemPublication tells the work item its earlier pull request was
// closed, once: a note already carried is not written again. A document run
// that records no item has nothing to tell; its run keeps the account.
func (r Reconciler) noteClosedItemPublication(ctx context.Context, state runstate.State, result ClosedItemPublication) string {
	id := publicationItem(state)
	if id == "" {
		return ""
	}
	note := renderClosedItemNote(state, result)
	recordCtx, cancel := trackerCallContext(ctx)
	defer cancel()
	item, err := r.Tracker.Show(recordCtx, id)
	if err != nil {
		return fmt.Sprintf("pull request #%d was closed and %s could not be read to be told: %v", result.Number, id, err)
	}
	if strings.Contains(item.Notes, closedItemHeadline(result)) {
		return ""
	}
	if _, err := r.Tracker.RecordOutcome(recordCtx, id, note); err != nil {
		return fmt.Sprintf("pull request #%d was closed and %s could not be told: %v", result.Number, id, err)
	}
	return ""
}

func closedItemHeadline(result ClosedItemPublication) string {
	return fmt.Sprintf("Yoyodyne closed pull request #%d, from run %s, without merging it.", result.Number, result.RunID)
}

// renderClosedItemNote is what the item is told: which request, why, and what
// of the run's own copy was let go.
func renderClosedItemNote(state runstate.State, result ClosedItemPublication) string {
	lines := []string{
		closedItemHeadline(result),
		"Why: " + result.Why + ".",
	}
	if result.ReplacedBy != "" {
		lines = append(lines, "Replaced by: "+result.ReplacedBy)
	}
	if len(result.Released) > 0 {
		lines = append(lines, "Let go: "+strings.Join(result.Released, ", ")+".")
	}
	if result.PreservedWork != "" {
		lines = append(lines, "Uncommitted work from the checkout is kept at "+result.PreservedWork+".")
	}
	if result.ReleaseKept != "" {
		lines = append(lines, "Kept: "+result.ReleaseKept+".")
	}
	if result.KeptOn != "" {
		lines = append(lines, "The change is kept on branch "+result.KeptOn+"; reopening the item does not reopen the pull request, and whoever takes the item next can start from that branch.")
	}
	return strings.Join(lines, "\n")
}

// renderClosedItemComment is what the closed pull request is left carrying. It
// names the work item by its title and identifier and says why in a sentence,
// because a request closed by a machine with no account of why is as unclear as
// one left open.
func renderClosedItemComment(state runstate.State, title string, decision requestDecision) string {
	lines := []string{
		"Yoyodyne closed this pull request without merging it: " + decision.why + ".",
		"",
		closedItemCommentItem(state, title),
		"- This pull request: run `" + state.RunID + "` on branch `" + state.PullRequest.Branch + "`",
	}
	if decision.replacedBy != "" {
		lines = append(lines, "- Replaced by: "+decision.replacedBy)
	}
	lines = append(lines, "")
	if decision.release {
		lines = append(lines, "The branch this pull request carries is being deleted with it; its commits stay readable here.")
	} else {
		lines = append(lines, "The branch this pull request carries is kept, so the change can still be read or picked up again.")
	}
	return strings.Join(lines, "\n")
}

// closedItemCommentItem is the line naming what the request was for: its work
// item, or, for a document run that records none, the document, or, for a
// weekly header landing, which has no item, the landing.
func closedItemCommentItem(state runstate.State, title string) string {
	if state.Headers != nil {
		return fmt.Sprintf("- Weekly header landing for the week of %s: a run of Yoyodyne's own that brings document headers up to date, with no work item", state.Headers.Week.Format("January 2, 2006"))
	}
	if item := publicationItem(state); item != "" {
		return fmt.Sprintf("- Work item: %s (`%s`)", title, item)
	}
	return fmt.Sprintf("- Document: %s (`%s`), whose publication names no work item", state.Document.Candidate.Artifact.Title, state.Document.Candidate.Artifact.ID)
}

// closeFailure says why a close failed, and marks a refusal only somebody with
// rights on the repository can lift so the finding is theirs.
func closeFailure(number int, err error) string {
	failure := fmt.Sprintf("pull request #%d %s: %v", number, ownership.PublicationNotClosed, err)
	said := strings.ToLower(err.Error())
	for _, refusal := range []string{"resource not accessible", "http 403", "must have admin rights", "must have push access", "permission"} {
		if strings.Contains(said, refusal) {
			return failure + "; the forge refused the harness's account, so this " + ownership.PublicationNeedsForgeHand + ": give that account the right to close pull requests, or close #" + fmt.Sprint(number) + " by hand"
		}
	}
	return failure
}

// itemTitle is the work item's title from the tracker where it was read, the
// run's copy where not, and the identifier where neither has one.
func itemTitle(state runstate.State, item *beads.WorkItem) string {
	if item != nil && strings.TrimSpace(item.Title) != "" {
		return item.Title
	}
	if strings.TrimSpace(state.WorkItemTitle) != "" {
		return state.WorkItemTitle
	}
	return state.WorkItemID
}
