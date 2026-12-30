package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/artifacthome"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/repowrite"
	"github.com/mason-bryant/yoyodyne/internal/review"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// PublishesDocuments reports whether a confirmed document could land: a
// reviewed run integrates only where the project integrates automatically.
//
// A project that keeps its intent in a companion intent repository is answered
// the same way, so a document its automatic policy confirms stays confirmed by
// that policy rather than being put to the operator: confirming a design is not
// a decision only a person can make. PublishDocument lands it in that
// repository (intentroute.go), or holds it where this pipeline was built without
// access to it — see ErrCompanionPublicationNotBuilt.
func (p Pipeline) PublishesDocuments() bool { return p.automatic() }

// LandsApprovedDocuments reports whether a document the operator approves can
// go through a reviewed run, rather than being written into the checkout: the
// project keeps its intent in its own repository and has an independent
// reviewer configured. Where the project integrates automatically the run lands
// it; where it does not, the run checks and reviews it and leaves it on its
// branch for the operator to merge, as every change there is (reviewDocument).
//
// A project whose intent is in a companion intent repository is answered yes
// only where this pipeline has access to that repository, because the run lands
// the document there: a write into the companion checkout would be uncommitted,
// and runs read the repository at its target branch's commit, not its checkout.
// A project with no reviewer to run is answered no, because the run could only
// stop for want of one.
func (p Pipeline) LandsApprovedDocuments() bool {
	return (!p.Config.Product.HasIntentRepository() || p.IntentWorktrees != nil) && p.validateReviewPolicy() == nil
}

// PublishStandingApproval lands the operator's approval of a document as it now
// stands, given with `yoyo artifact approve`, through a reviewed run that
// changes only that file, rather than writing it into the checkout. The
// document's text is what its owner last recorded; the run adds the approval,
// and the handoff is the owning role's, so the same ownership, filing, checks,
// and independent review hold as for a document that role wrote. Where
// LandsApprovedDocuments says no run can carry it, the caller writes the
// approval into the working tree instead.
//
// Each approval is its own handoff, named by the document, the revision
// approved, and the file it would land, so giving the approval again after a
// run that did not land it starts a fresh run rather than colliding with it.
func (p Pipeline) PublishStandingApproval(ctx context.Context, id, reason string, now time.Time) (runstate.DocumentPublication, runstate.DocumentDelivery, error) {
	candidate, err := artifact.StoreFor(p.Repository, p.Config.Product).PrepareStandingApproval(id, reason, now)
	if err != nil {
		return runstate.DocumentPublication{}, runstate.DocumentDelivery{}, err
	}
	owner, owned := artifact.Owner(candidate.Artifact.Kind)
	if !owned {
		return runstate.DocumentPublication{}, runstate.DocumentDelivery{}, fmt.Errorf("no role owns a %s artifact, so no run can land an approval of %s", candidate.Artifact.Kind, candidate.Artifact.ID)
	}
	publication := runstate.DocumentPublication{
		Candidate: candidate,
		Owner:     owner,
		WriteID:   fmt.Sprintf("%s%s.%d-%s", runstate.StandingApprovalPrefix, candidate.Artifact.ID, candidate.Artifact.RevisionNumber(), artifact.DocumentIdentity([]byte(candidate.Content))[:12]),
	}
	delivery, err := p.PublishDocument(ctx, publication)
	return publication, delivery, err
}

// ErrCompanionPublicationNotBuilt is why a confirmed document of a project that
// keeps its intent in a companion intent repository is held rather than landed:
// this pipeline was built without access to that repository
// (Pipeline.IntentWorktrees), so it has nowhere to cut the run that lands the
// document. Running this project's own checks over the project's repository, or
// landing the document there, would each be wrong, and asking the operator to
// confirm it again would route a routine confirmation to a person. So the
// document stays confirmed and saved in its conversation, the owning role is
// told once what holds it, and it is offered again at every later message,
// which is what lands it once a pipeline with access to the repository offers
// it. Meanwhile the one step left is a person's: putting the finished document
// in that repository, or making the repository reachable. PublishDocument
// returns this inside a runstate.DocumentPlacementError naming the repository
// and the file, so the status lists that step as the operator's, and the entry
// clears once the document is found there.
var ErrCompanionPublicationNotBuilt = errors.New("this project keeps its intent in a companion intent repository, and this session has no access to it to cut the reviewed run that lands a document there; the document stays confirmed and saved in this conversation and is tried again at each later message, and until then it waits for a person to put it in that repository, which the status lists as the operator's step")

// PublishDocument enters the ordinary delivery gates with an already written
// candidate. Only the owning conversation, or the operator's approval of a
// document as it stands (PublishStandingApproval), can supply this handoff;
// there is no developer invocation or repair of its content inside a
// publication run.
//
// One handoff may take more than one run. A run that stops for a cause that
// judged nothing about the document — a check stopped by a time limit, the
// forge or the network failing, the machine or the harness stopping — is
// followed by another run of the same stored text, up to MaxDocumentAttempts,
// at most one run per call; see runstate.State.DocumentJudged for what judges a
// document. Only a run that judged it is handed back to its owner. Where the
// attempts are spent, the last run is handed to the development manager instead.
//
// No run starts while a run of another handoff of the same document is still
// publishing its copy, from this conversation or any other, the scheduler, a
// retry or a standing approval: the handoff waits behind it (waitBehind).
func (p Pipeline) PublishDocument(ctx context.Context, document runstate.DocumentPublication) (runstate.DocumentDelivery, error) {
	if err := document.Validate(); err != nil {
		return p.refuseDocument(document, err)
	}
	// Told to both roles before anything decides whether the document can land,
	// so a document that is held still says what it contradicts. It changes
	// nothing about the publication.
	p.flagDesignConflicts(ctx, document)
	// A document the operator approved answers to no approval setting: a person
	// decided it, and only the harness's own confirmation is bounded by the
	// setting it was given under. Nor does one the Lead Product Manager approved
	// as a change consistent with intent, which is a decision the operator
	// delegated to her; the candidate's own validation holds her approval to the
	// revision that claim is on.
	confirmed := "approved by the operator"
	if document.Candidate.ProductManagerApproved() {
		confirmed = "approved by the " + domain.RoleProductManager.Title() + " as consistent with intent"
	}
	if document.Candidate.Settle != nil {
		confirmed = "recorded by the " + document.Owner.Title() + ", whose it is to say what became of its document's open edits"
	}
	if !document.Candidate.Decided() {
		policy := artifact.Policy{Brief: p.Config.Approvals.Brief, Goals: p.Config.Approvals.Goals, Designs: p.Config.Approvals.Designs, SpecificationsHome: p.Config.Product.Specifications}
		name, mode, governed := policy.SettingFor(document.Candidate.Artifact)
		approval, _ := document.Candidate.Artifact.LatestApproval()
		if !governed || mode != domain.ApprovalAutomatic || approval.Policy != name {
			return p.refuseDocument(document, errors.New("the document's automatic confirmation policy no longer applies"))
		}
		confirmed = "confirmed under " + name
	}
	filing, err := artifact.StoreFor(p.Repository, p.Config.Product).Filing(document.Owner)
	if err != nil {
		return runstate.DocumentDelivery{}, err
	}
	// A retire is judged by the file it moves from, which is where its kind is
	// filed, and lands in the history folder (artifact/history.go).
	filed := false
	for _, home := range filing {
		if home.Kind == document.Candidate.Artifact.Kind && strings.HasPrefix(document.Candidate.Source(), home.Directory+"/") {
			filed = true
		}
	}
	if !filed {
		return p.refuseDocument(document, errors.New("confirmed document is outside its kind's configured home"))
	}
	if document.Candidate.From != "" && !strings.HasPrefix(document.Candidate.Artifact.Path, p.Config.Product.HistoryHome()+"/") {
		return p.refuseDocument(document, errors.New("a retired document moves only into the history folder"))
	}
	if err := documentRouteRefusal(p.Config, document.Candidate.Changes()); err != nil {
		return p.refuseDocument(document, err)
	}
	// A document the operator or the Lead Product Manager approved goes through
	// a reviewed run whatever the integration setting, and is left for the
	// operator to merge where it is not automatic; the harness's own confirmation
	// lands only where the run can.
	if !p.automatic() && !document.Candidate.Decided() {
		return p.refuseDocument(document, errors.New("reviewed document publication requires automatic integration"))
	}
	if !p.automatic() {
		if err := p.validateReviewPolicy(); err != nil {
			return p.refuseDocument(document, err)
		}
	}
	if p.Config.Product.HasIntentRepository() {
		if p.IntentWorktrees == nil {
			return runstate.DocumentDelivery{}, &runstate.DocumentPlacementError{Repository: p.Config.Product.IntentRepository, Path: document.Candidate.Artifact.Path, Err: ErrCompanionPublicationNotBuilt}
		}
		p = p.intentRoute()
	}
	// The tracker and docket below are replaced for the run itself, which is
	// recorded under a bookkeeping item of its own; the real ones are kept for
	// what a document run does write there — the start, stops and end of each
	// run, on the work item its document's revision names or the one filed for
	// the publication (documentItemRecorder), and a run handed to the
	// development manager.
	record := newDocumentItemRecorder(p, document)
	docket := p.Docket
	p.Docket, p.Prices = nil, nil
	p.Selection = runstate.Selection{By: runstate.SelectedByConversation, Reason: fmt.Sprintf("Document %s was supplied, %s, and %s; publish its exact content through independent review.", document.WriteID, document.Origin(), confirmed)}
	if retried := document.Retried; retried != nil {
		p.Selection.Reason += " " + oneline.Fold(fmt.Sprintf("It retries run %s, as decided by %s at %s: %s", retried.FromRun, retried.DecidedBy, retried.DecidedAt.Local().Format("2006-01-02 15:04 MST"), retried.Reason), 1024)
	}
	p.Tracker = &documentTracker{item: documentItem(document, 0)}
	if err := p.validateDispatch(); err != nil {
		return runstate.DocumentDelivery{}, err
	}
	if hold, held, err := p.operatorHold(); err != nil || held {
		if err != nil {
			return runstate.DocumentDelivery{}, err
		}
		return runstate.DocumentDelivery{RunID: document.RunID(), Detail: fmt.Sprint(hold)}, nil
	}
	attempt, previous, err := p.documentAttempt(document)
	if err != nil {
		return runstate.DocumentDelivery{}, err
	}
	record.carry(previous)
	if attempt == runstate.MaxDocumentAttempts {
		// Every attempt is spent, so no slot will start another.
		p.clearDocumentWait(document)
		return p.handOverDocument(ctx, docket, record, *previous)
	}
	if _, err := p.Store.Load(document.RunIDFor(attempt)); errors.Is(err, os.ErrNotExist) {
		// No run of this attempt exists yet, so nothing has been spent on the text.
		// If a document it links to changed while it waited, it goes back to its
		// author instead of to a run and a review.
		revised, err := artifact.StoreFor(p.Repository, p.Config.Product).LinkedRevisionsSince(document.Candidate)
		if err != nil {
			return runstate.DocumentDelivery{}, fmt.Errorf("check the documents %s links to for revisions since it was confirmed: %w", document.Candidate.Artifact.ID, err)
		}
		if len(revised) > 0 {
			refusal := &runstate.DocumentLinksRevisedError{ConfirmedAt: document.Candidate.ConfirmedAt()}
			for _, r := range revised {
				refusal.Revised = append(refusal.Revised, runstate.DocumentLinkRevised{ID: r.ID, Path: r.Path, RevisedAt: r.RevisedAt})
			}
			if document.Retried != nil || document.StandingApproval() {
				// No conversation holds a retry the development manager decided, so
				// the refusal is put to the author's conversation here. Where that
				// cannot be done the wait is kept and the scheduler tries again,
				// rather than the document being dropped unsaid.
				return p.tellAuthorLinksRevised(ctx, document, refusal, record)
			}
			p.clearDocumentWait(document)
			return runstate.DocumentDelivery{}, refusal
		}
		// One publication of a document at a time: a run of another handoff of the
		// same document still going, or still waiting in a merge queue, keeps this
		// one from starting until that copy lands or is handed back.
		ahead, found, err := p.DocumentPublishingAhead(document)
		if err != nil {
			return runstate.DocumentDelivery{}, err
		}
		if found {
			return p.waitBehind(ctx, document, attempt, ahead)
		}
	}
	if previous != nil {
		if _, err := p.Store.Load(document.RunIDFor(attempt)); errors.Is(err, os.ErrNotExist) {
			waited := documentRetryWaited(*previous)
			p.Selection.Reason += fmt.Sprintf(" Attempt %d of %d: run %s stopped without judging the document (%s); %s.", attempt+1, runstate.MaxDocumentAttempts, previous.RunID, documentStopSays(*previous), waited)
			if err := p.recordDocumentRetry(ctx, previous.RunID, func(retry *runstate.DocumentRetry) {
				retry.WaitedFor, retry.Next = waited, document.RunIDFor(attempt)
			}); err != nil {
				return runstate.DocumentDelivery{}, err
			}
		} else if err != nil {
			return runstate.DocumentDelivery{}, err
		}
	}
	p.Tracker = &documentTracker{item: documentItem(document, attempt)}
	saved, ran, err := p.publishDocumentAttempt(ctx, document, attempt, confirmed, record)
	var held documentHeld
	if errors.As(err, &held) {
		return runstate.DocumentDelivery{RunID: held.runID, Detail: held.summary, Retrying: fmt.Sprintf("Document %s (%s) is confirmed, and its run has not started: %s. %s\n", document.WriteID, document.Candidate.Artifact.Title, held.summary, triedAgain(document))}, nil
	}
	var outside *OutsideNamedEpicsError
	if errors.As(err, &outside) {
		return p.waitOutsideEpics(ctx, document, attempt, outside)
	}
	var waiting documentWaiting
	if errors.As(err, &waiting) {
		return p.waitForSlot(ctx, document, waiting)
	}
	var inFlight documentInFlight
	if errors.As(err, &inFlight) {
		return runstate.DocumentDelivery{RunID: inFlight.runID}, nil
	}
	var restarting documentHeldForRestart
	if errors.As(err, &restarting) {
		return runstate.DocumentDelivery{RunID: restarting.runID, Retrying: fmt.Sprintf("Document %s (%s) is confirmed, and its run has not started: %s. It does not need writing again.\n", document.WriteID, document.Candidate.Artifact.Title, restarting.Error())}, nil
	}
	if !ran || !saved.Status.Terminal() {
		// A pause retains the confirmed handoff in the conversation. A store or
		// infrastructure failure must never be claimed as delivered.
		if saved.RunID == "" {
			return runstate.DocumentDelivery{}, err
		}
		return documentDelivery(saved), err
	}
	if saved.DocumentConflict != nil {
		// Nothing starts this text again, so it is not waiting for a slot either.
		p.clearDocumentWait(document)
		return p.handOverDocument(ctx, docket, record, saved)
	}
	if !retryable(saved) {
		return documentDelivery(saved), nil
	}
	if attempt+1 >= runstate.MaxDocumentAttempts {
		saved, err = p.Store.Load(saved.RunID)
		if err != nil {
			return runstate.DocumentDelivery{}, err
		}
		return p.handOverDocument(ctx, docket, record, saved)
	}
	if document.StandingApproval() {
		return runstate.DocumentDelivery{RunID: saved.RunID, Retrying: fmt.Sprintf("Document %s (%s) is confirmed, and run %s stopped without judging it: %s. Nothing about the document was found wrong. %s\n", document.WriteID, document.Candidate.Artifact.Title, saved.RunID, documentStopSays(saved), triedAgain(document))}, nil
	}
	if document.Retried != nil {
		// A retry the development manager decided has no conversation holding it to
		// offer it again, so its next attempt is put where the scheduler starts it.
		if waits, ok := p.Store.(DocumentWaits); ok {
			if _, _, err := waits.WaitForSlot(ctx, document, attempt+1, p.clock().Now()); err != nil {
				return runstate.DocumentDelivery{RunID: saved.RunID}, fmt.Errorf("record the next attempt at retried document %s for the scheduler: %w", document.WriteID, err)
			}
		}
		return runstate.DocumentDelivery{RunID: saved.RunID, Retrying: fmt.Sprintf("Document %s (%s), retried by the development manager, stopped in run %s without being judged: %s. The harness starts attempt %d of %d itself as a document landing frees.\n", document.WriteID, document.Candidate.Artifact.Title, saved.RunID, documentStopSays(saved), attempt+2, runstate.MaxDocumentAttempts)}, nil
	}
	return runstate.DocumentDelivery{RunID: saved.RunID, Retrying: fmt.Sprintf("Document %s (%s) is confirmed, and run %s stopped without judging it: %s. Nothing about the document was found wrong, so the harness runs the same text again (attempt %d of %d); it does not need writing again, and nothing is counted against it.\n", document.WriteID, document.Candidate.Artifact.Title, saved.RunID, documentStopSays(saved), attempt+2, runstate.MaxDocumentAttempts)}, nil
}

// DocumentAuthors is how a refusal reaches the owning role's conversation for a
// handoff no conversation holds. It is satisfied by *runstate.ConversationStore.
type DocumentAuthors interface {
	TellDocumentAuthor(conversationID, text string) error
	TellDocumentOwner(role domain.AgentRole, text string) error
}

// tellAuthorLinksRevised answers a retried document or a standing approval whose
// linked documents were revised after it was confirmed: no conversation holds
// either, so the author's conversation (for a standing approval, every
// conversation of the owning role) is told what changed and what to do, the
// wait is cleared, and the work item the document names gets a note. A failure
// to tell anyone is returned with the wait kept.
func (p Pipeline) tellAuthorLinksRevised(ctx context.Context, document runstate.DocumentPublication, refusal *runstate.DocumentLinksRevisedError, record documentItemRecorder) (runstate.DocumentDelivery, error) {
	if p.Authors == nil {
		return runstate.DocumentDelivery{}, fmt.Errorf("no conversation record is wired to tell the %s that document %s is out of date: %w", document.Owner.Title(), document.WriteID, refusal)
	}
	var told strings.Builder
	standing := document.StandingApproval()
	if standing {
		fmt.Fprintf(&told, "The operator's approval of document %s (%s) as it stood was not published, and no run was opened for it: it was confirmed at %s, and since then", document.Candidate.Artifact.ID, document.Candidate.Artifact.Title, refusal.ConfirmedAt.Local().Format("2006-01-02 15:04 MST"))
	} else {
		fmt.Fprintf(&told, "Document %s (%s) was retried by the development manager and was not published, and no run was opened for it: it was confirmed at %s, and since then", document.WriteID, document.Candidate.Artifact.Title, refusal.ConfirmedAt.Local().Format("2006-01-02 15:04 MST"))
	}
	for _, r := range refusal.Revised {
		fmt.Fprintf(&told, "\n- %s (%s) was revised at %s", r.ID, r.Path, r.RevisedAt.Local().Format("2006-01-02 15:04 MST"))
	}
	var err error
	if standing {
		fmt.Fprintf(&told, "\nThe %s must read what changed and revise document %s, or confirm it still agrees; the operator's approval is a step only they can take, so it is given again with yoyo artifact approve once the document stands as the %s wants it.\n", document.Owner.Title(), document.Candidate.Artifact.ID, document.Owner.Title())
		err = p.Authors.TellDocumentOwner(document.Owner, told.String())
	} else {
		fmt.Fprintf(&told, "\nThe %s must read what changed and write document %s again: revised where it no longer agrees, or with its text as it is and a reason saying it still agrees with the revised documents. It is then published.\n", document.Owner.Title(), document.Candidate.Artifact.ID)
		err = p.Authors.TellDocumentAuthor(document.ConversationID, told.String())
	}
	if err != nil {
		return runstate.DocumentDelivery{}, fmt.Errorf("tell the %s that document %s is out of date: %w", document.Owner.Title(), document.WriteID, err)
	}
	p.clearDocumentWait(document)
	record.note(ctx, fmt.Sprintf("Yoyodyne did not publish document %s (%s) from %s: %s. The %s was told to revise it or say it still agrees.", document.WriteID, document.Candidate.Artifact.Title, document.Origin(), refusal.Error(), document.Owner.Title()))
	return runstate.DocumentDelivery{Detail: told.String()}, nil
}

// ResumableDocuments reads from the run store the document runs of one
// conversation and of the ones it took over from, named oldest first, and
// answers two things about them. Judged is, for each document, how many of
// its handoffs ended on a run that judged it, which is the only kind of return
// MaxDocumentReturns counts. Resumable is, for each document, its latest handoff
// where that handoff's last run stopped without judging it and was not handed
// to the development manager: a document a build that returned every stop to
// its owner may have stopped publishing over nothing, and which PublishDocument
// continues from its stored text.
func (p Pipeline) ResumableDocuments(conversationIDs ...string) ([]runstate.DocumentPublication, map[string]int, map[string]string, error) {
	recorded, err := p.Store.Recorded()
	if err != nil {
		return nil, nil, nil, err
	}
	last := documentHandoffEnds(recorded, func(state runstate.State) bool {
		return slices.Contains(conversationIDs, state.Document.ConversationID)
	})
	// Turns count from the start again in each conversation, so the later
	// conversation decides which run is the later one before the turn does.
	later := func(a, b runstate.State) bool {
		if x, y := slices.Index(conversationIDs, a.Document.ConversationID), slices.Index(conversationIDs, b.Document.ConversationID); x != y {
			return x > y
		}
		return a.Document.Turn > b.Document.Turn || a.Document.Turn == b.Document.Turn && a.Document.WriteID > b.Document.WriteID
	}
	judged := map[string]int{}
	latestJudged := map[string]runstate.State{}
	for _, state := range last {
		if state.Status.Terminal() && state.Status != runstate.StatusSucceeded && state.DocumentJudged() {
			id := state.Document.Candidate.Artifact.ID
			judged[id]++
			if seen, ok := latestJudged[id]; !ok || later(state, seen) {
				latestJudged[id] = state
			}
		}
	}
	lastReturn := map[string]string{}
	for id, state := range latestJudged {
		lastReturn[id] = state.RunID
	}
	latest := map[string]runstate.State{}
	for _, state := range latestDocumentHandoffs(last) {
		id := state.Document.Candidate.Artifact.ID
		if seen, ok := latest[id]; !ok || later(state, seen) {
			latest[id] = state
		}
	}
	var resumable []runstate.DocumentPublication
	for _, state := range latest {
		// A run the development manager decided is hers: a retry already put the
		// same text into a handoff of its own, and a retirement withdrew it.
		if retryable(state) && !documentHandedOver(state) && state.DocumentDecision == nil {
			resumable = append(resumable, *state.Document)
		}
	}
	slices.SortFunc(resumable, func(a, b runstate.DocumentPublication) int { return strings.Compare(a.WriteID, b.WriteID) })
	return resumable, judged, lastReturn, nil
}

// DocumentTargetCommit names the commit a document held until a work item
// closes has its links checked against when its hold lifts
// (docs/designs/document-landing-route.md, rule 8): the target branch a
// document run would be cut from, never older than the commit the held item's
// change landed on. That is the local target branch where it holds the item's
// landing, and otherwise the last copy fetched from GitHub where that holds it;
// where none does yet, ready is false and the document waits for a later
// message rather than being checked against a branch that is behind. An item
// with no recorded landing, such as one closed without a change, is checked
// against the local target branch as it stands.
//
// A project that keeps its intent in a companion repository, a worktree
// manager that cannot name a branch's commit, or run records that cannot be
// read are an error, which the conversation reads as a check it could not run.
func (p Pipeline) DocumentTargetCommit(ctx context.Context, heldUntil string) (string, bool, error) {
	if p.Config.Product.HasIntentRepository() {
		return "", false, errors.New("this project keeps its documents in a companion intent repository, whose target branch the harness does not read links from")
	}
	if p.Worktrees == nil {
		return "", false, errors.New("no worktree manager is configured to read the target branch")
	}
	commits, ok := p.Worktrees.(targetCommits)
	if !ok {
		return "", false, errors.New("the worktree manager cannot name the commit a branch holds")
	}
	target, err := p.Worktrees.CurrentBranch(ctx)
	if err != nil {
		return "", false, fmt.Errorf("read the target branch: %w", err)
	}
	landed, err := p.itemLanding(heldUntil, target)
	if err != nil {
		return "", false, err
	}
	if landed == "" {
		commit, err := commits.TargetCommit(ctx, target)
		if err != nil {
			return "", false, fmt.Errorf("read the commit %s holds: %w", target, err)
		}
		return commit, true, nil
	}
	holders, ok := p.Worktrees.(targetHolders)
	if !ok {
		return "", false, errors.New("the worktree manager cannot say which copy of the target branch holds a commit")
	}
	return holders.TargetHolding(ctx, target, landed)
}

// targetHolders is the part of a worktree manager that names the newest copy of
// a target branch holding a commit (gitworktree.Manager.TargetHolding).
type targetHolders interface {
	TargetHolding(ctx context.Context, branch, commit string) (string, bool, error)
}

// itemRuns is the part of the run store that lists one item's runs, newest
// first (runstate.Store.Runs).
type itemRuns interface {
	Runs(workItemID string) ([]runstate.State, error)
}

// itemLanding is the commit the newest run of an item to land its change onto
// target recorded landing it on, and empty where no run recorded one.
func (p Pipeline) itemLanding(item, target string) (string, error) {
	runs, ok := p.Store.(itemRuns)
	if !ok || strings.TrimSpace(item) == "" {
		return "", nil
	}
	states, err := runs.Runs(item)
	if err != nil {
		return "", fmt.Errorf("read the runs of %s for the commit its change landed on: %w", item, err)
	}
	for _, state := range states {
		if landing := state.Integration; landing != nil && landing.TargetBranch == target && landing.TargetCommit != "" {
			return landing.TargetCommit, nil
		}
	}
	return "", nil
}

// NewerDocumentCopy says whether a revision of a document is written against a
// newer copy of it on the target branch than the copy the run that last
// returned the document was written against. The copies are told apart by the
// text each revision was written against; the commits that made them are looked
// for in the document's recent history, and a commit that cannot be found is
// left out of the record rather than losing it. It answers nil where that run
// did not end without landing the document, or where both revisions were
// written against the same copy, which is the same refusal as before.
func (p Pipeline) NewerDocumentCopy(ctx context.Context, returnedRunID string, candidate artifact.ConfirmedDocument) (*runstate.DocumentCountRestart, error) {
	returned, err := p.Store.Load(returnedRunID)
	if err != nil {
		return nil, err
	}
	if returned.Document == nil || returned.Document.Candidate.Artifact.ID != candidate.Artifact.ID || !returned.Status.Terminal() || returned.Status == runstate.StatusSucceeded {
		return nil, nil
	}
	if returned.Document.Candidate.Before == candidate.Before {
		return nil, nil
	}
	restart := &runstate.DocumentCountRestart{}
	if returned.BaseCommit != "" {
		restart.PreviousCommit = p.copyCommit(ctx, returned.BaseCommit, returned.Document.Candidate.Source(), returned.Document.Candidate.Before)
	}
	if target, err := p.Worktrees.CurrentBranch(ctx); err == nil {
		restart.NewCommit = p.copyCommit(ctx, target, candidate.Source(), candidate.Before)
	}
	return restart, nil
}

// copyCommit is the commit, among the recent changes of a document reachable
// from a ref, that made the copy whose identity is given; empty where there is
// none, the copy was never there, or the history cannot be read.
func (p Pipeline) copyCommit(ctx context.Context, ref, path, identity string) string {
	if identity == "" {
		return ""
	}
	commits, err := p.Worktrees.CommitsChanging(ctx, ref, path, maxDocumentHistory)
	if err != nil {
		return ""
	}
	for _, commit := range commits {
		copied, err := p.Worktrees.FileAtCommit(ctx, commit, path, maxDocumentHistoryBytes)
		if err == nil && copied.Content != nil && artifact.DocumentIdentity(copied.Content) == identity {
			return commit
		}
	}
	return ""
}

// DocumentStanding reads where one handoff's runs stand without starting or
// continuing any of them: no run recorded, the latest run still going, or the
// latest run ended and how. Its owning conversation reads it to decide whether
// a new revision replaces the handoff, waits behind it, or opens a fresh run,
// and to tell its role where each of its documents stands.
func (p Pipeline) DocumentStanding(document runstate.DocumentPublication) (runstate.DocumentStanding, error) {
	var latest *runstate.State
	for attempt := 0; attempt < runstate.MaxDocumentAttempts; attempt++ {
		state, err := p.Store.Load(document.RunIDFor(attempt))
		if errors.Is(err, os.ErrNotExist) {
			break
		}
		if err != nil {
			return runstate.DocumentStanding{}, err
		}
		latest = &state
		if !retryable(state) {
			break
		}
	}
	if latest == nil {
		return runstate.DocumentStanding{}, nil
	}
	return runstate.DocumentStanding{RunID: latest.RunID, Started: true, Delivery: documentDelivery(*latest)}, nil
}

// WithdrawDocument takes a handoff off the wait for a document landing, so the
// scheduler starts no run of it, where its run has not started or its last run
// was handed back without landing it. It refuses one whose run is still going
// or has passed. The wait is cleared before the run store is read again, so a
// run the scheduler reserved in between is found and named rather than left
// publishing a document its owner withdrew. It leaves the refusal of the
// document as it stands, because a newer revision may be taking this one's
// place; a caller that withdraws the document altogether ends it with
// DocumentEnded.
func (p Pipeline) WithdrawDocument(document runstate.DocumentPublication) error {
	p.clearRecordedWait(document)
	standing, err := p.DocumentStanding(document)
	if err != nil {
		return err
	}
	if standing.Running() {
		return fmt.Errorf("run %s has started publishing it and has not ended", standing.RunID)
	}
	if standing.Finished() && !standing.HandedBack() {
		return fmt.Errorf("run %s has already passed it", standing.RunID)
	}
	return nil
}

// DocumentRunLister is the run store's listing of one document's runs, by the
// document's id. It is an optional capability of the pipeline's StateStore,
// satisfied by *runstate.Store; a store without it lists none, and no handoff
// is then held behind another copy of its document.
type DocumentRunLister interface {
	DocumentRuns(id string) ([]runstate.State, error)
}

// DocumentPublishingAhead reads whether a run of another handoff of the same
// document is still publishing its copy — going, or passed and waiting in a
// merge queue — and names it where one is (runstate.PublishingAhead).
// PublishDocument reads it before starting a run.
func (p Pipeline) DocumentPublishingAhead(document runstate.DocumentPublication) (runstate.DocumentAhead, bool, error) {
	runs, err := p.documentRuns(document.Candidate.Artifact.ID)
	if err != nil {
		return runstate.DocumentAhead{}, false, err
	}
	ahead, found := runstate.PublishingAhead(document, runs)
	return ahead, found, nil
}

// ArtifactPublishingAhead reads whether any run of the document with the given
// id is still publishing its copy, for a revision its owning conversation has
// not confirmed yet (runstate.PublishingCopyOf). The conversation holds the
// revision unconfirmed while one is, so it is confirmed against the copy that
// lands.
func (p Pipeline) ArtifactPublishingAhead(id string) (runstate.DocumentAhead, bool, error) {
	runs, err := p.documentRuns(id)
	if err != nil {
		return runstate.DocumentAhead{}, false, err
	}
	ahead, found := runstate.PublishingCopyOf(id, runs)
	return ahead, found, nil
}

// documentRuns lists one document's runs, or none where the store cannot.
func (p Pipeline) documentRuns(id string) ([]runstate.State, error) {
	lister, ok := p.Store.(DocumentRunLister)
	if !ok {
		return nil, nil
	}
	runs, err := lister.DocumentRuns(id)
	if err != nil {
		return nil, fmt.Errorf("read whether another copy of document %s is still publishing: %w", id, err)
	}
	return runs, nil
}

// waitBehind keeps a handoff from starting its run beside another handoff's run
// of the same document that is still publishing its copy. It is written down as
// waiting where the scheduler starts it, which passes it over until that copy
// lands or is handed back and then starts it without a message from its
// conversation; the conversation is told what it waits for. Nothing about it is
// a failure, and nothing is counted against the document.
func (p Pipeline) waitBehind(ctx context.Context, document runstate.DocumentPublication, attempt int, ahead runstate.DocumentAhead) (runstate.DocumentDelivery, error) {
	delivery := runstate.DocumentDelivery{RunID: document.RunIDFor(attempt), WaitingBehind: &ahead}
	next := triedAgain(document)
	if waits, ok := p.Store.(DocumentWaits); ok {
		if _, waiting, err := waits.WaitForSlot(ctx, document, attempt, p.clock().Now()); err != nil {
			return runstate.DocumentDelivery{}, fmt.Errorf("record document %s as waiting behind run %s: %w", document.WriteID, ahead.RunID, err)
		} else if !waiting {
			// Another process reserved its run under the same lock just now.
			return runstate.DocumentDelivery{RunID: delivery.RunID}, nil
		}
		next = "The harness starts its reviewed run itself once that copy lands or is handed back, without waiting for a message here; it does not need writing again."
	}
	delivery.Detail = fmt.Sprintf("Document %s (%s) is confirmed and its run has not started: %s. %s\n", document.WriteID, document.Candidate.Artifact.Title, ahead.Says(), next)
	return delivery, nil
}

// waitOutsideEpics keeps a document the named epics refused where the scheduler
// starts it, which passes it over until the decision allows it. Nothing is
// counted against the document.
func (p Pipeline) waitOutsideEpics(ctx context.Context, document runstate.DocumentPublication, attempt int, refused *OutsideNamedEpicsError) (runstate.DocumentDelivery, error) {
	delivery := runstate.DocumentDelivery{RunID: document.RunIDFor(attempt), Outside: refused.Error()}
	next := triedAgain(document)
	if waits, ok := p.Store.(DocumentWaits); ok {
		if _, waiting, err := waits.WaitForSlot(ctx, document, attempt, p.clock().Now()); err != nil {
			return runstate.DocumentDelivery{}, fmt.Errorf("record document %s as waiting for the named epics: %w", document.WriteID, err)
		} else if !waiting {
			// Another process reserved its run under the same lock just now.
			return runstate.DocumentDelivery{RunID: delivery.RunID}, nil
		}
		next = "The harness starts it itself then, without waiting for a message here. Nothing is counted against it."
	}
	delivery.Retrying = fmt.Sprintf("Document %s (%s) is confirmed and waiting: %s. %s\n", document.WriteID, document.Candidate.Artifact.Title, refused.Error(), next)
	return delivery, nil
}

// DocumentBehindError is a waiting document the scheduler started whose run did
// not start, because another copy of the same document is still publishing; the
// scheduler records it as declined rather than failed, and passes it over until
// that copy lands or is handed back.
type DocumentBehindError struct {
	Ahead runstate.DocumentAhead
}

func (e DocumentBehindError) Error() string { return e.Ahead.Says() }

// documentHeld is an attempt the intake hold kept from starting, carrying the
// hold's own reason so the owning conversation is told why.
type documentHeld struct {
	runID, summary string
}

func (h documentHeld) Error() string { return h.summary }

// documentWaiting is an attempt every document landing being taken kept from
// starting; PublishDocument records the document as waiting for one to free.
type documentWaiting struct {
	runID    string
	attempt  int
	capacity runstate.CapacityError
}

func (w documentWaiting) Error() string { return w.capacity.Error() }

// documentHeldForRestart is an attempt a watch session about to restart onto a
// new build kept from starting, because a run it started now would be one the
// restart has to wait for. The document is left waiting where the scheduler
// starts it, so the session that comes back lands it without a message from
// its conversation.
type documentHeldForRestart struct {
	runID string
}

func (h documentHeldForRestart) Error() string {
	return "the watch session running this pass is about to restart onto a new build, so the run publishing this document starts in the session that comes back"
}

// holdDocumentForRestart leaves a document whose attempt a restart kept from
// starting waiting for a document landing, which the next session's first
// pull starts (scheduledocuments.go). A store that keeps nothing waiting
// leaves it to its conversation's next message instead.
func (p Pipeline) holdDocumentForRestart(ctx context.Context, document runstate.DocumentPublication, attempt int) error {
	held := documentHeldForRestart{runID: document.RunIDFor(attempt)}
	waits, ok := p.Store.(DocumentWaits)
	if !ok {
		return held
	}
	if _, _, err := waits.WaitForSlot(ctx, document, attempt, p.clock().Now()); err != nil {
		return fmt.Errorf("record document %s as waiting for the session that comes back after a restart: %w", document.WriteID, err)
	}
	return held
}

// documentInFlight is an attempt whose run another process holds: the
// scheduler, or another message of the conversation, is running it now, and its
// ending is read back at a later offer.
type documentInFlight struct {
	runID string
}

func (f documentInFlight) Error() string {
	return "run " + f.runID + " is already publishing this document"
}

// triedAgain says what starts a document's run again after one that did not
// start or finish. A conversation offers its document again at its next
// message; an approval given with `yoyo artifact approve` has no conversation
// to do that, so it is given again.
func triedAgain(document runstate.DocumentPublication) string {
	if document.StandingApproval() {
		return "Nothing was written to the checkout; give the approval again with yoyo artifact approve to start a fresh run."
	}
	return "It is tried again at the next message in its conversation and does not need writing again."
}

// documentItem is the bookkeeping item one attempt's run is recorded under. Its
// description is the work-item context the reviewer judges the document
// against, so what the reviewer of a document run is told to check beyond the
// document's own words is said there (consistentMarkReview, childLinksReview).
func documentItem(document runstate.DocumentPublication, attempt int) beads.WorkItem {
	return beads.WorkItem{ID: document.RunIDFor(attempt), Title: "Publishing " + document.Candidate.Artifact.Title, Status: "open", Description: "Publish exactly the document confirmed in its owning conversation." + invariantReview(document) + settleReview(document.Candidate) + consistentMarkReview(document.Candidate) + childLinksReview(document) + "\nprotected-path grant: " + strings.Join(document.Candidate.Changes(), ", ")}
}

// architectInvariant is the path of the architect's own invariant a run
// publishes, read from its record, or empty for any other run. It is what the
// reviewer is told in place of the rule that a change to an invariant is a
// finding (review.Request.ArchitectInvariant), so it is set only for a
// publication the harness built from the architect's conversation or her
// standing approval, owned by her and of the invariant kind.
func architectInvariant(state runstate.State) string {
	document := state.Document
	if document == nil || document.Owner != domain.RoleArchitect || document.Candidate.Artifact.Kind != artifact.KindInvariant {
		return ""
	}
	return document.Candidate.Artifact.Path
}

// invariantReview says, in the work item a publication run is recorded under,
// that the document is the architect's own invariant and how it was
// confirmed. It is empty for any other document.
func invariantReview(document runstate.DocumentPublication) string {
	if document.Owner != domain.RoleArchitect || document.Candidate.Artifact.Kind != artifact.KindInvariant {
		return ""
	}
	confirmed := "approved by the operator"
	if approval, ok := document.Candidate.Artifact.LatestApproval(); ok && approval.By == artifact.ApproverHarness {
		confirmed = "confirmed by the harness under " + approval.Policy
	}
	return fmt.Sprintf(" It is the %s's own architectural invariant %s, written in her conversation and %s; changing that file is how she lands it.",
		document.Owner.Title(), document.Candidate.Artifact.ID, confirmed)
}

// settleReview tells the reviewer of a revision that only settles open edits
// what it changes and why it carries no approval of its own. It is empty for
// any other document.
func settleReview(candidate artifact.ConfirmedDocument) string {
	if candidate.Settle == nil {
		return ""
	}
	return fmt.Sprintf(" It changes no text: it records what became of %d edit(s) of the document that were still open, moving each from open_edits to settled in the header and raising the revision number. What became of an edit is the owning role's to say, so it needs no approval, and the changed and approved lines rightly stay as they were. The reason given: %s",
		len(candidate.Settle.Edits), oneline.Fold(candidate.Settle.Revision.Reason, 1024))
}

// consistentMarkReview tells the reviewer of a document of the product's intent
// whose last revision is marked consistent with intent, and which the operator
// did not approve himself, to test the mark. The mark is the Lead Product
// Manager's claim that the goals admit and refuse exactly the work they did
// before, it is why the operator was not asked, and this review is the only
// check on it besides the one the harness makes for a goal added or removed
// (artifact.GoalChange): a goal reworded so it covers more or less is a change
// only a reader can find. It is empty for any other document.
func consistentMarkReview(candidate artifact.ConfirmedDocument) string {
	recorded := candidate.Artifact
	last, ok := candidate.WrittenRevision()
	if !artifact.IntentKind(recorded.Kind) || !ok || candidate.OperatorApproved() {
		return ""
	}
	if last.Intent != artifact.IntentConsistent {
		return ""
	}
	return fmt.Sprintf("\n\nThis document states the product's intent, and its last revision is marked consistent with intent: the %s's claim that, after it, the goals admit and refuse exactly the work they did before. The operator was not asked to approve it because of that mark, so test the mark against the change. A change after which the goals would admit work they refused before, or refuse work they admitted, is a change of fundamental intent, which only the operator approves: adding or removing a goal always is one, and so is rewording a goal, a non-goal, or a statement of what the product is for so that it covers more or less than it did. Where the mark is wrong, refuse the change, with a finding at major severity or higher that names the statement and says what work it newly admits or refuses; the document then goes back to the %s, to be marked fundamental and put to the operator.",
		domain.RoleProductManager.Title(), domain.RoleProductManager.Title())
}

// childLinksReview tells the reviewer of a revision let through epic mode for the
// links it adds down to its children why it was, and to refuse one that does
// more. It is empty for any other document.
func childLinksReview(document runstate.DocumentPublication) string {
	if len(document.ForChildLinks) == 0 {
		return ""
	}
	return fmt.Sprintf("\n\nThis revision belongs to none of the epics the operator named, which are the only work that may start now. It was let through because all it does is add links from this document down to its children that it was missing: %s. The harness compared it line by line with the copy on the target branch when it was written. Check that against the change: leaving out the header and the \"Part of\" line, which the harness writes, it may only add lines, and each added line that is not blank links to one of those documents and says what that document covers. Where it adds, changes or removes anything else, refuse it with a finding at major severity or higher naming the line; other changes to this document wait for the epics as any document does.",
		strings.Join(document.ForChildLinks, ", "))
}

// retryable reports a document run that ended without landing and without
// judging its document: the one ending that is followed by another attempt. A
// run that found the target's copy of its document changed is not one, because
// another run of the same text meets the same copy; it goes to the development
// manager instead (see handOverDocument).
func retryable(state runstate.State) bool {
	return state.Status.Terminal() && state.Status != runstate.StatusSucceeded && !state.DocumentJudged() && state.DocumentConflict == nil
}

// documentAttempt finds where a handoff's runs stand: the attempt to start or
// continue now, and the run before it that stopped without judging the
// document. An attempt equal to MaxDocumentAttempts means every attempt
// stopped that way, and previous is the last of them.
func (p Pipeline) documentAttempt(document runstate.DocumentPublication) (int, *runstate.State, error) {
	var previous *runstate.State
	for attempt := 0; attempt < runstate.MaxDocumentAttempts; attempt++ {
		state, err := p.Store.Load(document.RunIDFor(attempt))
		if errors.Is(err, os.ErrNotExist) {
			return attempt, previous, nil
		}
		if err != nil {
			return 0, nil, err
		}
		if !retryable(state) {
			return attempt, previous, nil
		}
		previous = &state
	}
	return runstate.MaxDocumentAttempts, previous, nil
}

// documentRetryWaited says what the attempt after a stopped run waited for
// before it started. It waits for nothing but a free document landing, which
// ReserveDocumentLanding counts against execution.document_landings when the
// attempt is reserved, and never for developer runs, even after a check time
// limit: a document run holds no developer slot, and developer runs are nearly
// always going, so a retry that waited for fewer of them could wait
// indefinitely.
func documentRetryWaited(previous runstate.State) string {
	if previous.DocumentStoppedOnTime() {
		return "started once a document landing was free after its checks ran out of time; how many developer runs are going is not waited on"
	}
	return "started once a document landing was free, because nothing about the stop depends on how busy the machine is"
}

// recordDocumentRetry writes what one document run says about the attempt
// after it, under that run's lease.
func (p Pipeline) recordDocumentRetry(ctx context.Context, runID string, change func(*runstate.DocumentRetry)) error {
	state, lease, err := p.Store.AdoptRun(ctx, runID)
	if err != nil {
		return err
	}
	defer lease.Release()
	if state.DocumentRetry == nil {
		state.DocumentRetry = &runstate.DocumentRetry{}
	}
	change(state.DocumentRetry)
	return p.Store.Save(state)
}

// handOverDocument puts the last of a document's runs to the development
// manager once every attempt stopped without judging it, or at once where the
// run found the target's copy of the document changed after the text was
// written, which no further attempt can get past. The confirmed text stays on
// each run's record, so whatever she decides starts from it rather than from
// the owner writing it again; the owner is told so, and nothing is counted
// against the document.
func (p Pipeline) handOverDocument(ctx context.Context, docket *Docketer, record documentItemRecorder, last runstate.State) (runstate.DocumentDelivery, error) {
	d := last.Document
	delivery := documentDelivery(last)
	delivery.HandedOver = true
	why := fmt.Sprintf("%d runs in a row stopped without judging it, the last being run %s (%s)", runstate.MaxDocumentAttempts, last.RunID, documentStopSays(last))
	blocker := fmt.Sprintf("Publishing document %s (%s) from conversation %s stopped %d times without anything judging the document; the last stop: %s. The confirmed text is on this run's record.", d.WriteID, d.Candidate.Artifact.Title, d.ConversationID, runstate.MaxDocumentAttempts, documentStopSays(last))
	noted := fmt.Sprintf("%d runs stopped without anything judging the document, the last being run %s", runstate.MaxDocumentAttempts, last.RunID)
	if conflict := last.DocumentConflict; conflict != nil {
		why = fmt.Sprintf("run %s stopped because %s, so the harness does not start it again", last.RunID, conflict.Says())
		blocker = fmt.Sprintf("Publishing document %s (%s) from conversation %s stopped because %s. The confirmed text is on this run's record; retrying it lands nothing while that copy stands, and retiring it is the other decision.", d.WriteID, d.Candidate.Artifact.Title, d.ConversationID, conflict.Says())
		noted = fmt.Sprintf("run %s found the copy of %s on %s changed after the text was written", last.RunID, conflict.Path, conflict.TargetBranch)
	}
	delivery.Detail = fmt.Sprintf("Document %s (%s) did not land: %s. It is handed to the development manager as a stopped run, with the confirmed text kept on the run's record; the %s does not need to write it again, and nothing is counted against it.\n", d.WriteID, d.Candidate.Artifact.Title, why, d.Owner.Title())
	if last.DocumentRetry != nil && last.DocumentRetry.HandedOver {
		return delivery, nil
	}
	state, lease, err := p.Store.AdoptRun(ctx, last.RunID)
	if err != nil {
		return runstate.DocumentDelivery{}, err
	}
	defer lease.Release()
	if state.DocumentRetry == nil {
		state.DocumentRetry = &runstate.DocumentRetry{}
	}
	state.DocumentRetry.HandedOver = true
	if strings.TrimSpace(state.Blocker) == "" {
		state.Blocker = blocker
	}
	if err := p.Store.Save(state); err != nil {
		return runstate.DocumentDelivery{}, err
	}
	if docket != nil {
		if _, err := docket.RecordStoppedRun(state); err != nil {
			return runstate.DocumentDelivery{}, fmt.Errorf("hand the stopped document run %s to the development manager: %w", state.RunID, err)
		}
	}
	record.note(ctx, fmt.Sprintf("Yoyodyne handed the publishing of document %s (%s) to the development manager: %s. The confirmed text is kept on that run's record.", d.WriteID, d.Candidate.Artifact.Title, noted))
	return delivery, nil
}

// documentStopSays is a stopped document run's reason in one line, never empty.
func documentStopSays(state runstate.State) string {
	return runstate.DocumentStopSays(state)
}

// publishDocumentAttempt starts or continues the run that makes one attempt,
// reporting the record it left and whether a run was entered at all.
func (p Pipeline) publishDocumentAttempt(ctx context.Context, document runstate.DocumentPublication, attempt int, confirmed string, record documentItemRecorder) (runstate.State, bool, error) {
	tracker := p.Tracker.(*documentTracker)
	item := tracker.item
	publishing, skipped, err := p.resolvePublishing(ctx)
	if err != nil {
		return runstate.State{}, false, err
	}
	runID := document.RunIDFor(attempt)
	state, err := p.Store.Load(runID)
	var lease *runstate.Lease
	started := false
	// A run inside a recurring pass of a watch session is counted while it
	// goes, so the session's restart onto a new build waits for it rather than
	// stopping it; past the session's drain bound no new one starts, and the
	// document waits for the session that comes back (passPublications).
	publications := passPublicationsOf(ctx)
	if !publications.begin(err == nil) {
		return runstate.State{}, false, p.holdDocumentForRestart(ctx, document, attempt)
	}
	defer publications.end()
	if err == nil {
		// A run of this attempt is recorded, so it is not waiting for a slot
		// whoever reserved it.
		p.clearDocumentWait(document)
		state, lease, err = p.Store.AdoptRun(ctx, runID)
		if errors.Is(err, runstate.ErrRunHeld) {
			// The scheduler, or another message of the conversation, is running it
			// now. Its ending is read back at a later offer.
			return runstate.State{}, false, documentInFlight{runID: runID}
		}
		if err != nil {
			return runstate.State{}, false, err
		}
		defer lease.Release()
		if state.Document == nil || !state.Document.SameHandoff(document) {
			return runstate.State{}, false, errors.New("the run already records a different document handoff")
		}
		record.carry(&state)
		if state.Status.Terminal() {
			return state, true, nil
		}
	} else {
		if !errors.Is(err, os.ErrNotExist) {
			return runstate.State{}, false, err
		}
		if err := p.Worktrees.ValidateReady(ctx); err != nil {
			return runstate.State{}, false, err
		}
		if outcome, held, err := p.holdIntake(item.ID); err != nil || held {
			if err != nil {
				return runstate.State{}, false, err
			}
			return runstate.State{}, false, documentHeld{runID: runID, summary: nonEmpty(strings.TrimSpace(outcome.Summary), "intake is held, and the hold gave no reason")}
		}
		if refused := p.MayStart.refuseDocument(document); refused != nil {
			return runstate.State{}, false, refused
		}
		target, err := p.Worktrees.CurrentBranch(ctx)
		if err != nil {
			return runstate.State{}, false, err
		}
		state = runstate.State{SchemaVersion: runstate.StateSchemaVersion, RunID: runID, ProductID: p.Config.Product.ID, RepositoryID: string(p.Config.Product.RepositoryID), WorkItemID: item.ID, WorkItemTitle: item.Title, Backend: p.reviewer().Backend, ConfigRevision: p.Config.Revision(), Build: p.Build, Status: runstate.StatusPending, Document: &document, TargetBranch: target, DocumentItem: *record.filed}
		if p.intentLanding {
			// The run is in the companion intent repository, reads the project's
			// intent at that repository's own target commit, and is reviewed beside
			// the project's code at the commit its target branch holds now.
			state.Repository = runstate.RepositoryIntent
			state.ProjectCommit = p.projectCommit(ctx)
			if _, state.IntentCommit, err = p.intentRevision(ctx, ""); err != nil {
				return runstate.State{}, false, err
			}
		}
		state, lease, err = p.reserveRun(ctx, state)
		var capacity runstate.CapacityError
		var existing runstate.ExistingWorkItemError
		switch {
		case errors.As(err, &capacity):
			return runstate.State{}, false, documentWaiting{runID: runID, attempt: attempt, capacity: capacity}
		case errors.As(err, &existing):
			// Another process reserved it between the look above and this one.
			p.clearDocumentWait(document)
			return runstate.State{}, false, documentInFlight{runID: runID}
		case err != nil:
			return runstate.State{}, false, err
		}
		defer lease.Release()
		p.clearDocumentWait(document)
		started = true
		if filed := record.file(ctx, runID); filed != "" {
			state.DocumentItem = filed
			if err := p.Store.Save(state); err != nil {
				return runstate.State{}, false, err
			}
		}
		record.note(ctx, fmt.Sprintf("Yoyodyne started run %s to publish document %s (%s), %s; attempt %d of at most %d.", runID, document.WriteID, document.Candidate.Artifact.Title, document.Origin(), attempt+1, runstate.MaxDocumentAttempts))
	}
	tracker.item.Status = "in_progress"
	invariants, err := p.loadInvariants()
	if err != nil {
		return runstate.State{}, false, err
	}
	a := &activeRun{pipeline: p, state: state, item: tracker.item, claimed: true, publishing: publishing, invariants: invariants, context: fmt.Sprintf("Publish the %s's exact document %s, %s, %s. No developer may rewrite it.\n", document.Owner.Title(), document.Candidate.Artifact.Title, document.Origin(), confirmed), outcome: Outcome{RunID: state.RunID, WorkItemID: state.WorkItemID, Status: state.Status, Phase: state.Phase, PublishSkipped: skipped, Summary: "Publish the owning role's confirmed document without rewriting its content.", PullRequest: state.PullRequest}}
	a.worktree = gitworktree.Worktree{RunID: state.RunID, WorkItemID: state.WorkItemID, Path: state.WorktreePath, Branch: state.Branch, BaseCommit: state.BaseCommit, TargetBranch: state.TargetBranch, HarnessCommit: state.HarnessCommit}
	a.outcome.Branch, a.outcome.WorktreePath, a.outcome.BaseCommit = state.Branch, state.WorktreePath, state.BaseCommit
	if err := a.claim(ctx); err != nil {
		return runstate.State{}, false, err
	}
	if state.WorktreePath == "" {
		if err := a.beginDeliveryTrial(); err != nil {
			return runstate.State{}, false, err
		}
		a.observe(ctx, deliveryClaim, "claimed")
	} else {
		a.resumeDeliveryTrial()
	}
	a.carryReviewEvidence()
	if state.Integration == nil && state.Phase == runstate.PhaseIntegrating {
		if err := a.recoverDocumentIntegration(ctx); err != nil {
			return runstate.State{}, false, err
		}
		state = a.state
	}
	// Integration is idempotent and the worktree manager observes whether its
	// commit already reached the target after an interrupted promotion.
	if state.Integration != nil {
		a.outcome.Integration = &gitworktree.Integration{Branch: state.Branch, TargetBranch: state.Integration.TargetBranch, SourceCommit: state.Integration.SourceCommit, TargetCommit: state.Integration.TargetCommit, PreviousTargetCommit: state.Integration.PreviousTargetCommit, ThroughPullRequest: state.Integration.ThroughPullRequest}
		_, err = a.finish(ctx)
	} else {
		if state.WorktreePath == "" {
			// A checkout that cannot be cut ends this attempt like any other stop
			// that judged nothing, rather than leaving a pending run behind it — once
			// it has been tried a second time where the first failure usually passes.
			worktree, createErr := a.cutOwnCheckout(ctx, gitworktree.CreateRequest{ResumeCreation: true, RunID: state.RunID, WorkItemID: item.ID, BaseRef: state.TargetBranch, TargetBranch: state.TargetBranch})
			if createErr != nil {
				_, err = a.fail(fmt.Errorf("cut the checkout for the document run: %w", createErr), runstate.StatusFailed)
				return p.settledDocumentAttempt(ctx, state.RunID, started, record, err)
			}
			a.recordWorktree(worktree)
			a.state.Status, a.state.Phase = runstate.StatusRunning, runstate.PhaseDeveloping
			if err := p.Store.Save(a.state); err != nil {
				return runstate.State{}, false, err
			}
		}
		if err = a.prepareDocument(ctx); err == nil {
			if state.WorktreePath == "" {
				a.observe(ctx, deliveryDevelop, "produced")
			}
			_, err = a.verifyReviewAndFinish(ctx)
		} else {
			_, err = a.fail(err, runstate.StatusFailed)
		}
	}
	return p.settledDocumentAttempt(ctx, state.RunID, true, record, err)
}

// settledDocumentAttempt reads back what an attempt left, and writes its end
// on the work item the document names where it ended.
func (p Pipeline) settledDocumentAttempt(ctx context.Context, runID string, ran bool, record documentItemRecorder, err error) (runstate.State, bool, error) {
	saved, loadErr := p.Store.Load(runID)
	if loadErr != nil {
		return runstate.State{}, ran, errors.Join(err, loadErr)
	}
	if !saved.Status.Terminal() {
		return saved, ran, err
	}
	d := saved.Document
	switch {
	case saved.MergeQueueSays() != "":
		// The run ended once its change was queued, which is not a stop: the
		// queue lands it or hands it back, and the item is told which then.
		record.note(ctx, fmt.Sprintf("Yoyodyne's run %s did not lose document %s (%s): %s. It is published when the queue merges it, and nothing needs writing again.", saved.RunID, d.WriteID, d.Candidate.Artifact.Title, saved.MergeQueueSays()))
	case saved.Status == runstate.StatusSucceeded && saved.Integration != nil:
		record.note(ctx, fmt.Sprintf("Yoyodyne's run %s published document %s (%s) at %s.", saved.RunID, d.WriteID, d.Candidate.Artifact.Title, d.Candidate.Artifact.Path))
		record.complete(ctx, fmt.Sprintf("Document %s (%s) landed at %s through run %s.", d.WriteID, d.Candidate.Artifact.Title, d.Candidate.Artifact.Path, saved.RunID))
		record.liftDesignHolds(ctx, fmt.Sprintf("on %s as commit %s through run %s", saved.Integration.TargetBranch, saved.Integration.TargetCommit, saved.RunID))
		// A follow-up for each child a parent does not link to, read over the
		// whole tree at the commit that landed (childlinks.go).
		p.ChildLinks.documentLandedNoting(ctx, record.tracker, saved)
	case saved.DocumentJudged():
		record.note(ctx, fmt.Sprintf("Yoyodyne's run %s did not publish document %s (%s), and handed it back to the %s to revise: %s", saved.RunID, d.WriteID, d.Candidate.Artifact.Title, d.Owner.Title(), documentStopSays(saved)))
	default:
		record.note(ctx, fmt.Sprintf("Yoyodyne's run %s stopped publishing document %s (%s) without judging it: %s", saved.RunID, d.WriteID, d.Candidate.Artifact.Title, documentStopSays(saved)))
	}
	// A run that ended is settled whatever error came with ending it; the
	// record says what happened.
	return saved, ran, nil
}

// refuseDocument reports a confirmation that no longer holds. Where no run was
// opened for the document, the refusal is final and its conversation stops
// holding the handoff; where one was, the run's own record governs, so the
// refusal is an ordinary failure and the handoff is kept for it.
func (p Pipeline) refuseDocument(document runstate.DocumentPublication, refusal error) (runstate.DocumentDelivery, error) {
	if _, err := p.Store.Load(document.RunID()); err == nil {
		return runstate.DocumentDelivery{RunID: document.RunID()}, fmt.Errorf("run %s already holds this document: %w", document.RunID(), refusal)
	} else if !errors.Is(err, os.ErrNotExist) {
		return runstate.DocumentDelivery{}, errors.Join(refusal, err)
	}
	// Nothing will ever publish it as it stands, so it is not waiting for a slot
	// either; its conversation meets the same refusal at its next message and
	// takes the document down the path it would take now.
	p.clearDocumentWait(document)
	return runstate.DocumentDelivery{}, fmt.Errorf("%w: %v", runstate.ErrDocumentNotPublishable, refusal)
}

// DocumentWaits is where a confirmed document waits for a document landing to
// free when every one is taken; see runstate.DocumentWait. It is an optional capability
// of the pipeline's StateStore, satisfied by *runstate.Store. A store without it
// keeps nothing waiting, and the document is offered again only at its
// conversation's next message, as it was before the scheduler could start one.
type DocumentWaits interface {
	WaitForSlot(ctx context.Context, document runstate.DocumentPublication, attempt int, at time.Time) (runstate.DocumentWait, bool, error)
	ClearDocumentWait(runID string) error
}

// waitForSlot records a document whose attempt every document landing being
// taken refused, so the scheduler starts it as soon as one frees. Its
// conversation keeps the handoff and is told once that it waits; nothing about
// it is a failure.
func (p Pipeline) waitForSlot(ctx context.Context, document runstate.DocumentPublication, refused documentWaiting) (runstate.DocumentDelivery, error) {
	capacity := refused.capacity
	delivery := runstate.DocumentDelivery{RunID: refused.runID, WaitingForSlot: &capacity}
	waits, ok := p.Store.(DocumentWaits)
	if !ok {
		delivery.Detail = fmt.Sprintf("Document %s (%s) is confirmed and waiting for a document landing to free (%s). %s\n", document.WriteID, document.Candidate.Artifact.Title, capacity.Error(), triedAgain(document))
		return delivery, nil
	}
	if _, waiting, err := waits.WaitForSlot(ctx, document, refused.attempt, p.clock().Now()); err != nil {
		return runstate.DocumentDelivery{}, fmt.Errorf("record document %s as waiting for a document landing: %w", document.WriteID, err)
	} else if !waiting {
		// Another process reserved its run under the same lock just now.
		return runstate.DocumentDelivery{RunID: refused.runID}, nil
	}
	delivery.Detail = fmt.Sprintf("Document %s (%s) is confirmed and waiting for a document landing to free (%s). The harness starts its reviewed run as soon as one does, without waiting for a message here and without taking a developer slot; it does not need writing again.\n", document.WriteID, document.Candidate.Artifact.Title, capacity.Error())
	return delivery, nil
}

// clearDocumentWait takes a document off the slot wait. It is called where a
// run of the document is recorded, or where none ever can be, and a wait it
// could not clear decides nothing: the next offer of it finds the run recorded
// or the confirmation lapsed and clears it then. The refusal of it under the
// named epics ends with the wait.
func (p Pipeline) clearDocumentWait(document runstate.DocumentPublication) {
	p.clearRecordedWait(document)
	p.DocumentEnded(document.Candidate.Artifact.ID)
}

// DocumentEnded takes a document that no longer waits off the record of starts
// the named epics refused.
func (p Pipeline) DocumentEnded(id string) {
	if p.EndRefusedDocument != nil {
		p.EndRefusedDocument(id)
	}
}

func (p Pipeline) clearRecordedWait(document runstate.DocumentPublication) {
	if waits, ok := p.Store.(DocumentWaits); ok {
		_ = waits.ClearDocumentWait(document.RunID())
	}
}

// PublishWaitingDocument is the scheduler starting a document that waited for a
// document landing to free: the same publication its conversation would offer,
// through PublishDocument, answered as the outcome of a run the scheduler
// hosted. A document that lost the landing to another run is answered with the
// capacity error, which the scheduler records as declined rather than failed.
func (p Pipeline) PublishWaitingDocument(ctx context.Context, document runstate.DocumentPublication) (Outcome, error) {
	delivery, err := p.PublishDocument(ctx, document)
	// The run is named only where one is recorded: a document that went on
	// waiting held no slot, and a schedule naming a run would say one freed.
	// The run is the attempt this call made, which a document whose earlier run
	// stopped without judging it gives a run of its own.
	runID := nonEmpty(delivery.RunID, document.RunID())
	outcome := Outcome{WorkItemID: runID, Summary: strings.TrimSpace(nonEmpty(delivery.Detail, delivery.Retrying))}
	if state, loadErr := p.Store.Load(runID); loadErr == nil {
		outcome.RunID, outcome.Status, outcome.Phase = state.RunID, state.Status, state.Phase
	}
	if err == nil && delivery.WaitingForSlot != nil {
		return outcome, *delivery.WaitingForSlot
	}
	if err == nil && delivery.WaitingBehind != nil {
		return outcome, DocumentBehindError{Ahead: *delivery.WaitingBehind}
	}
	if err == nil && delivery.Outside != "" {
		return outcome, &OutsideNamedEpicsError{Document: fmt.Sprintf("document %s (%s)", document.WriteID, document.Candidate.Artifact.Title), Says: delivery.Outside}
	}
	return outcome, err
}

// A process can disappear after the target moved but before its record was
// saved. Observe the existing promotion under the ordinary promotion lease;
// never replay an already landed document into an empty change or promote it
// again. The same revision-bound gates still have to support its record.
func (a *activeRun) recoverDocumentIntegration(ctx context.Context) error {
	lease, err := a.pipeline.Store.LeasePromotion(ctx, a.state.TargetBranch)
	if err != nil {
		return err
	}
	// Held on the run, so a wait for GitHub in publishIntegration can give it
	// back and take it again (forgewait.go).
	a.promotionLease = lease
	defer func() {
		_ = a.promotionLease.Release()
		a.promotionLease = nil
	}()
	observed, err := a.pipeline.Worktrees.Observe(ctx, a.worktree)
	if err != nil || !observed.BranchIntegrated {
		return err
	}
	if observed.BranchCommit != a.state.HarnessCommit {
		return errors.New("the target contains a different document revision than this run recorded")
	}
	if err := a.validateIndependentReview(); err != nil {
		return err
	}
	if err := a.integrationEarned(ctx); err != nil {
		return err
	}
	a.state.Integration = &runstate.Integration{TargetBranch: a.state.TargetBranch, SourceCommit: observed.BranchCommit, TargetCommit: observed.BranchCommit, PreviousTargetCommit: a.state.BaseCommit}
	a.outcome.Integration = &gitworktree.Integration{Branch: a.state.Branch, TargetBranch: a.state.TargetBranch, SourceCommit: observed.BranchCommit, TargetCommit: observed.BranchCommit, PreviousTargetCommit: a.state.BaseCommit}
	if err := a.pipeline.Store.Save(a.state); err != nil {
		return err
	}
	if err := a.publishIntegration(ctx); err != nil {
		return err
	}
	return a.pipeline.Store.Save(a.state)
}

func (a *activeRun) prepareDocument(ctx context.Context) error {
	// Only the harness works in this checkout. An interruption immediately
	// after its commit may leave HEAD ahead of the saved checkpoint. Adopt that
	// commit only after proving it is clean, owned, and exactly the confirmed
	// single file; checks and independent review still follow this checkpoint.
	if a.state.Phase == runstate.PhaseDeveloping {
		observed, err := a.pipeline.Worktrees.Observe(ctx, a.worktree)
		if err != nil {
			return err
		}
		expected := a.worktree.HarnessCommit
		if expected == "" {
			expected = a.worktree.BaseCommit
		}
		if observed.WorktreeHead != expected {
			if observed.WorktreeDirty || observed.WorktreeHead != observed.BranchCommit {
				return errors.New("the interrupted document commit is not a clean owned branch")
			}
			a.worktree.HarnessCommit = observed.WorktreeHead
			if _, err := a.gateProtectedPaths(ctx); err != nil {
				return err
			}
			a.recordHarnessCommit(observed.WorktreeHead)
			if err := a.pipeline.Store.Save(a.state); err != nil {
				return err
			}
		}
	}
	// A document that covers code records the target commit this run started
	// from as the commit it was checked against. It is set here, as the commit
	// is built, and saved before the file is written, so every later step —
	// the checks, the review, and adopting an interrupted commit — compares
	// against the same content.
	stamped, changed, err := a.state.Document.Candidate.CheckedAgainst(a.worktree.BaseCommit)
	if err != nil {
		return err
	}
	if changed {
		a.state.Document.Candidate = stamped
		if err := a.pipeline.Store.Save(a.state); err != nil {
			return err
		}
	}
	candidate := a.state.Document.Candidate
	if candidate.From != "" {
		if err := a.moveDocument(ctx, candidate); err != nil {
			return err
		}
	} else {
		current, err := os.ReadFile(filepath.Join(a.worktree.Path, candidate.Artifact.Path))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if string(current) != candidate.Content {
			if (err == nil && artifact.DocumentIdentity(current) != candidate.Before) || (errors.Is(err, os.ErrNotExist) && candidate.Before != "") {
				conflict := a.documentConflict(ctx)
				a.state.DocumentConflict = &conflict
				return errors.New(conflict.Says())
			}
			root, err := repowrite.NewRoot(a.worktree.Path)
			if err != nil {
				return err
			}
			if _, err := root.WriteFile(candidate.Artifact.Path, []byte(candidate.Content)); err != nil {
				return err
			}
		}
	}
	if err := a.commitAttempt(ctx); err != nil {
		return err
	}
	if err := a.pipeline.Store.Save(a.state); err != nil {
		return err
	}
	summary, err := a.pipeline.Worktrees.SummarizeChanges(ctx, a.worktree)
	if err != nil {
		return err
	}
	a.recordChanges(summary)
	return a.publishAttempt(ctx)
}

// moveDocument writes a retired document's confirmed content into the history
// folder and removes the file it moves from. The file it moves from has to be
// the copy the retire was confirmed against, or the run stops on a conflict as
// a revision does; a step an interrupted attempt already took is not taken
// again.
func (a *activeRun) moveDocument(ctx context.Context, candidate artifact.ConfirmedDocument) error {
	root, err := repowrite.NewRoot(a.worktree.Path)
	if err != nil {
		return err
	}
	source, err := os.ReadFile(filepath.Join(a.worktree.Path, candidate.From))
	switch {
	case err == nil && artifact.DocumentIdentity(source) != candidate.Before:
		conflict := a.documentConflict(ctx)
		a.state.DocumentConflict = &conflict
		return errors.New(conflict.Says())
	case err != nil && !errors.Is(err, os.ErrNotExist):
		return err
	}
	moved, readErr := os.ReadFile(filepath.Join(a.worktree.Path, candidate.Artifact.Path))
	if readErr != nil && !errors.Is(readErr, os.ErrNotExist) {
		return readErr
	}
	if errors.Is(err, os.ErrNotExist) && string(moved) != candidate.Content {
		// Neither the file it moves from nor the copy it moves to is there:
		// the target no longer holds what was retired.
		conflict := a.documentConflict(ctx)
		a.state.DocumentConflict = &conflict
		return errors.New(conflict.Says())
	}
	if string(moved) != candidate.Content {
		if _, err := root.WriteFile(candidate.Artifact.Path, []byte(candidate.Content)); err != nil {
			return err
		}
	}
	if err == nil {
		if _, err := root.RemoveFile(candidate.From); err != nil {
			return err
		}
	}
	return nil
}

// maxDocumentHistory bounds how many of a document's changes on the target
// branch are read back for the copy its text was written against, and
// maxDocumentHistoryBytes how large a copy is read. A copy older than that is
// recorded as not found rather than searched for without end.
const (
	maxDocumentHistory      = 50
	maxDocumentHistoryBytes = 8 << 20
)

// documentConflict is the record of a document run whose target copy is not
// the copy its text was written against. The commit that made that copy is
// looked for among the document's recent changes on the target branch; a
// history that cannot be read leaves it unnamed rather than losing the stop.
func (a *activeRun) documentConflict(ctx context.Context) runstate.DocumentConflict {
	candidate := a.state.Document.Candidate
	conflict := runstate.DocumentConflict{Path: candidate.Source(), TargetBranch: a.worktree.TargetBranch, TargetCommit: a.worktree.BaseCommit, NewDocument: candidate.Before == "", RecordedAt: a.pipeline.clock().Now().UTC()}
	if conflict.NewDocument {
		return conflict
	}
	commits, err := a.pipeline.Worktrees.CommitsChanging(ctx, a.worktree.BaseCommit, candidate.Source(), maxDocumentHistory)
	if err != nil {
		return conflict
	}
	for _, commit := range commits {
		copied, err := a.pipeline.Worktrees.FileAtCommit(ctx, commit, candidate.Source(), maxDocumentHistoryBytes)
		if err == nil && copied.Content != nil && artifact.DocumentIdentity(copied.Content) == candidate.Before {
			conflict.WrittenAgainst = commit
			break
		}
	}
	return conflict
}

func documentDelivery(state runstate.State) runstate.DocumentDelivery {
	d := state.Document
	result := runstate.DocumentDelivery{RunID: state.RunID, Settled: state.Status.Terminal(), Landed: state.Status == runstate.StatusSucceeded && state.Integration != nil && (state.PullRequest == nil || !state.PullRequest.MergeQueued)}
	if !result.Settled {
		return result
	}
	result.Passed = state.Status == runstate.StatusSucceeded
	result.Judged = !result.Landed && state.DocumentJudged()
	if result.Landed {
		result.Commit = state.Integration.TargetCommit
	}
	// A document waiting in a merge queue — the harness's, or the forge's — has
	// not landed yet, and its conversation keeps it until it has. Its role is
	// told once where it waits, naming the entry and the pull request, so a run
	// that ended once its change was queued is not read as one that lost it. A
	// run that ended any other way is settled whatever its pull request last
	// said: a queued merge left on the record of a run that failed holds
	// nothing, and keeping it unsettled would hold every later revision of the
	// document behind a run that has ended.
	if queued := state.MergeQueueSays(); queued != "" {
		result.Settled = false
		result.Queued = queued
		result.Retrying = fmt.Sprintf("Document %s (%s) is on its way and is not handed back: in run %s %s. It lands when the queue merges it, and you are told then; it does not need writing again.\n", d.WriteID, d.Candidate.Artifact.Title, state.RunID, queued)
		return result
	}
	switch {
	case result.Landed:
		result.Detail = fmt.Sprintf("Document %s (%s) landed through reviewed run %s at %s.\n", d.WriteID, d.Candidate.Artifact.Title, state.RunID, d.Candidate.Artifact.Path)
		if state.Repository == runstate.RepositoryIntent {
			// The path alone would read as a path in the project's repository, so
			// the owning role and `yoyo status` are told which repository holds it.
			result.Detail = fmt.Sprintf("Document %s (%s) landed through reviewed run %s at %s in the companion intent repository's %s branch, at commit %s.\n", d.WriteID, d.Candidate.Artifact.Title, state.RunID, d.Candidate.Artifact.Path, state.Integration.TargetBranch, state.Integration.TargetCommit)
		}
	case state.Status == runstate.StatusSucceeded:
		// A run under an integration setting that is not automatic: the document
		// passed and is waiting for the operator's merge, as every change there is.
		where := "on branch " + state.Branch
		if state.PullRequest != nil && state.PullRequest.URL != "" {
			where += " and pull request " + state.PullRequest.URL
		}
		result.Detail = fmt.Sprintf("Document %s (%s) passed its checks and the independent review in run %s and is %s, for the operator to merge, because this project's integration is not automatic. Nothing is waiting in the checkout.\n", d.WriteID, d.Candidate.Artifact.Title, state.RunID, where)
	default:
		var detail strings.Builder
		next := fmt.Sprintf("The %s must revise the document in this conversation and submit it again; that opens a fresh reviewed run.", d.Owner.Title())
		if d.StandingApproval() {
			next = "Only the operator's approval of it as it stands was being landed; nothing reached the checkout, and once what stopped it is answered the approval is given again with yoyo artifact approve."
		}
		fmt.Fprintf(&detail, "Document %s (%s) did not land in run %s. %s\n%s\n", d.WriteID, d.Candidate.Artifact.Title, state.RunID, next, state.Failure)
		if state.CheckFailure != nil {
			fmt.Fprintf(&detail, "Failing check: %s\n%s\n", state.CheckFailure.Command, state.CheckFailure.Output)
		}
		for _, finding := range state.ReviewFindingDetails {
			fmt.Fprintf(&detail, "Review finding: %s\n", finding.Message)
		}
		if state.ReplayConflict != nil {
			fmt.Fprintf(&detail, "Conflicting paths: %s\n", strings.Join(state.ReplayConflict.Paths, ", "))
		}
		result.Detail = detail.String()
	}
	return result
}

// documentItemRecorder writes a document run's start and end onto the work item
// the run is recorded against, so a reader of that item sees its document being
// published without finding the run. That is the item the document's latest
// revision names (runstate.DocumentAnswers), or, where it names none, an item
// the harness files for the publication when its first run starts (file), so
// every publication is recorded against an item and a stop reaches the item's
// owner like any stopped run's.
//
// The writes are bounded and never stop the run: the run's own record is the
// account, and a tracker too busy to take a note costs the note.
type documentItemRecorder struct {
	tracker  WorkTracker
	filer    WorkFiler
	document runstate.DocumentPublication
	// filed is the item the harness filed for this publication, shared by every
	// copy of the recorder so the item filed when the run starts is the one its
	// end is written to. Empty where the revision names its own item.
	filed *string
}

func newDocumentItemRecorder(p Pipeline, document runstate.DocumentPublication) documentItemRecorder {
	filed := ""
	return documentItemRecorder{tracker: p.Tracker, filer: p.Filer, document: document, filed: &filed}
}

// recordedDocumentItem is the recorder for a document run read back from its
// record, with the item the harness filed for it where it filed one.
func recordedDocumentItem(tracker WorkTracker, state runstate.State) documentItemRecorder {
	filed := state.DocumentItem
	return documentItemRecorder{tracker: tracker, document: *state.Document, filed: &filed}
}

// documentWorkItem is the work item a document's latest revision names, or
// empty where it names none.
func documentWorkItem(document artifact.ConfirmedDocument) string {
	return runstate.DocumentAnswers(document)
}

// item is the work item the publication is recorded against, or empty where
// the revision names none and none was filed.
func (r documentItemRecorder) item() string {
	if id := documentWorkItem(r.document.Candidate); id != "" {
		return id
	}
	if r.filed != nil {
		return *r.filed
	}
	return ""
}

// carry takes up the item an earlier attempt at the same handoff filed.
func (r documentItemRecorder) carry(state *runstate.State) {
	if state != nil && state.DocumentItem != "" && r.filed != nil && *r.filed == "" {
		*r.filed = state.DocumentItem
	}
}

// documentFiledMarker is the line an item the harness filed for a publication
// carries in its notes, naming the handoff, so a reader can tell it from work
// somebody admitted.
func documentFiledMarker(document runstate.DocumentPublication) string {
	return fmt.Sprintf("%s%s from %s", documentFiledPrefix, document.WriteID, nonEmpty(document.ConversationID, "the operator's approval"))
}

const documentFiledPrefix = "Document publication: "

// DocumentFiled is what an item the harness filed for a publication names in
// its marker line (documentFiledMarker): the write it publishes, and the
// conversation that wrote it, empty where an approval of the operator's did.
type DocumentFiled struct {
	Write        string
	Conversation string
}

// DocumentFiledWrite is what the marker line names, and false for an item that
// carries none. The last such line stands.
func DocumentFiledWrite(notes string) (DocumentFiled, bool) {
	var filed DocumentFiled
	for _, line := range strings.Split(notes, "\n") {
		rest, found := strings.CutPrefix(strings.TrimSpace(line), documentFiledPrefix)
		if !found {
			continue
		}
		write, from, _ := strings.Cut(rest, " from ")
		if write = strings.TrimSpace(write); write == "" || strings.ContainsAny(write, " \t") {
			continue
		}
		filed = DocumentFiled{Write: write}
		if from = strings.TrimSpace(from); from != "" && !strings.ContainsAny(from, " \t") {
			filed.Conversation = from
		}
	}
	return filed, filed.Write != ""
}

// file records the work item a publication whose revision names none is
// recorded against, and returns it, or empty where the revision names one,
// one is already filed, no filer is wired, or the tracker refused it. The item
// is marked as the owning role's conversation's work, so no developer run is
// started for it, and it is closed when the document lands; a document handed
// back leaves it open with its owner, who revises or withdraws the document.
func (r documentItemRecorder) file(ctx context.Context, runID string) string {
	if r.filed == nil || *r.filed != "" || documentWorkItem(r.document.Candidate) != "" || r.filer == nil {
		return ""
	}
	executor := domain.ConversationWith(r.document.Owner)
	if !executor.Valid() {
		return ""
	}
	d := r.document
	bounded, cancel := trackerRecordContext(ctx)
	defer cancel()
	created, err := r.filer.Create(bounded, beads.NewWorkItem{
		Title:       fmt.Sprintf("Publish document %s (%s) written by the %s", d.Candidate.Artifact.ID, d.Candidate.Artifact.Title, d.Owner.Title()),
		Description: fmt.Sprintf("The harness is publishing document %s (%s) at %s, %s, through a reviewed run, starting with run %s. The document's revision names no work item, so this item is what the publication is recorded against: its runs, a stop, and a hand-back are written here, and it is closed when the document lands. A document handed back is the %s's to revise or withdraw.", d.WriteID, d.Candidate.Artifact.Title, d.Candidate.Artifact.Path, d.Origin(), runID, d.Owner.Title()),
		Type:        "task",
		Executor:    executor,
		Notes:       fmt.Sprintf("Filed by the harness when run %s started publishing document %s, because the revision names no work item of its own.\n%s", runID, d.WriteID, documentFiledMarker(d)),
		Origin:      domain.WorkItemOrigin{Asker: domain.AskerHarness},
	})
	if err != nil {
		return ""
	}
	*r.filed = created.ID
	return created.ID
}

func (r documentItemRecorder) note(ctx context.Context, note string) {
	id := r.item()
	if r.tracker == nil || id == "" {
		return
	}
	bounded, cancel := trackerRecordContext(ctx)
	defer cancel()
	if _, err := r.tracker.Show(bounded, id); err != nil {
		return
	}
	_, _ = r.tracker.RecordOutcome(bounded, id, note)
}

// complete closes the item the harness filed for the publication once its
// document has landed. An item the revision names is its owner's to close and
// is only noted.
func (r documentItemRecorder) complete(ctx context.Context, reason string) {
	if r.tracker == nil || r.filed == nil || *r.filed == "" || documentWorkItem(r.document.Candidate) != "" {
		return
	}
	bounded, cancel := trackerRecordContext(ctx)
	defer cancel()
	_, _ = r.tracker.Complete(bounded, *r.filed, reason)
}

// documentTracker implements the pipeline's bookkeeping for a document run.
// It writes no tracker item: confirmation is already admitted by policy.
type documentTracker struct{ item beads.WorkItem }

func (t *documentTracker) Show(context.Context, string) (beads.WorkItem, error) { return t.item, nil }
func (t *documentTracker) Claim(context.Context, string) (beads.WorkItem, *beads.StaleBlockClear, error) {
	t.item.Status = "in_progress"
	return t.item, nil, nil
}
func (t *documentTracker) RecordOutcome(context.Context, string, string) (beads.WorkItem, error) {
	return t.item, nil
}
func (t *documentTracker) Block(context.Context, string, string) (beads.WorkItem, error) {
	t.item.Status = "blocked"
	return t.item, nil
}
func (t *documentTracker) Release(context.Context, string, string) (beads.WorkItem, error) {
	t.item.Status = "open"
	return t.item, nil
}
func (t *documentTracker) Complete(context.Context, string, string) (beads.WorkItem, error) {
	t.item.Status = "closed"
	return t.item, nil
}
func (t *documentTracker) Reopen(context.Context, string, string, domain.WorkItemParking) (beads.WorkItem, error) {
	return t.item, nil
}
func (t *documentTracker) ReturnForDesign(context.Context, string, string) (beads.WorkItem, error) {
	return beads.WorkItem{}, errors.New("a document publication has no developer to raise a design question")
}
func (t *documentTracker) AddBlocker(context.Context, string, string) error {
	return errors.New("a document publication cannot add a backlog dependency")
}

func (a *activeRun) reviewDocument(ctx context.Context) (Outcome, error) {
	for {
		if err := a.holdForDirective(); err != nil {
			return a.stop(ctx, err)
		}
		if err := a.verify(ctx); err != nil {
			var failing checkFailure
			if errors.As(err, &failing) {
				a.recordCheckFailure(failing)
			}
			return a.stop(ctx, err)
		}
		a.observe(ctx, deliveryCheck, "passed")
		automatic := a.pipeline.automatic()
		verdict, err := a.reviewChange(ctx)
		a.observeReviewEnded(ctx, verdict, err, budgetSpent)
		if err != nil {
			return a.stop(ctx, err)
		}
		if verdict != review.DecisionApprove {
			what := "the document"
			if a.state.OutsideFile != nil {
				what = "the outside file"
			}
			if a.state.Headers != nil {
				what = "the weekly header landing"
			}
			return a.fail(stoppedBy(runstate.StopReview, errors.New("the independent reviewer refused "+what+": "+a.state.ReviewSummary)), runstate.StatusFailed)
		}
		// Where integration is not automatic the reviewed document is left on its
		// branch, and on its pull request where the project publishes, for the
		// operator to merge, exactly as every other change there is. Its pull
		// request was opened when the run published the document, so the
		// definition's publish state has nothing left to do.
		if !automatic {
			a.observe(ctx, deliveryPublish, "published")
			return a.finish(ctx)
		}
		outcome, replayed, err := a.promoteApproved(ctx)
		if !replayed {
			return outcome, err
		}
	}
}

func (a *activeRun) validateIndependentReview() error {
	if a.state.OutsideFile != nil || a.state.Headers != nil {
		if a.outcome.ReviewSessionID == "" || a.outcome.ReviewModel == "" {
			return errors.New("bringing a file in requires a recorded independent reviewer invocation")
		}
		return nil
	}
	if a.state.Document == nil {
		if err := validateIndependentInvocations(a.outcome); err != nil {
			return err
		}
		if a.state.AuthoredBy(a.outcome.ReviewSessionID) {
			return fmt.Errorf("integration requires an independent reviewer, but review session %q wrote part of the change", a.outcome.ReviewSessionID)
		}
		return nil
	}
	document := a.state.Document
	if a.pipeline.reviewer().Role == document.Owner {
		return errors.New("the document owner cannot review its own publication")
	}
	if a.outcome.ReviewSessionID == "" || a.outcome.ReviewModel == "" {
		return errors.New("document integration requires a recorded independent reviewer invocation")
	}
	if document.AuthorSession != "" && document.AuthorSession == a.outcome.ReviewSessionID && document.AuthorBackend == string(a.pipeline.reviewer().Backend) && document.AuthorAccount == a.state.AccountAlias {
		return errors.New("the reviewer reused the document author's provider session")
	}
	return nil
}

func (a *activeRun) gateCandidateVerification(ctx context.Context) error {
	if a.state.HarnessAuthored() {
		return nil
	} // No developer ran anything to record; the configured checks still run.
	return a.gateSelfVerification(ctx)
}

// changeIsDocument is the one test of whether a change is a document: every
// path it changes lies inside an artifact home (documentRouteRefusal), which
// the merge queue's order also asks of an entry's paths.
func changeIsDocument(cfg config.Config, changed []string) bool {
	return documentRouteRefusal(cfg, changed) == nil
}

// documentRouteRefusal is why a change may not take the document landing route,
// or nil where it may: only a change whose every path lies inside one of the
// artifact homes the configuration names — the product specifications with
// their goals, the designs, the decisions, and the invariants, each home's
// directory index included — or inside the parts folder lands as a document.
// Anything else goes the ordinary way, as a developer's work item.
func documentRouteRefusal(cfg config.Config, changed []string) error {
	directories := documentRouteDirectories(cfg)
	var outside []string
	for _, changedPath := range changed {
		// The overview is one file outside every folder a document lands in.
		inside := changedPath == cfg.Product.OverviewPath() || slices.ContainsFunc(directories, func(directory string) bool {
			return strings.HasPrefix(changedPath, directory+"/")
		})
		if !inside {
			outside = append(outside, changedPath)
		}
	}
	if len(changed) == 0 || len(outside) > 0 {
		return fmt.Errorf("only a change wholly inside the artifact homes (%s) lands as a document; %v is not", strings.Join(directories, ", "), outside)
	}
	return nil
}

// documentRouteDirectories are the folders a document may land from: every
// artifact home, the parts folder where part descriptions are filed, the
// guides folder where guides are filed, and the history folder a retired
// document moves into. The overview's one file is the route's too
// (documentRouteRefusal).
//
// The parts and guides folders are added here rather than to
// artifacthome.Homes because
// those homes are also the protected paths a developer's change may not touch,
// and a developer whose change makes a part description untrue corrects it in
// that same change (config.DefaultParts). A part description is the
// architect's document all the same, confirmed under approvals.designs as a
// design is, so it lands through the same reviewed run rather than being put
// to the operator. A guide is the same: the architect's, corrected by a
// developer in the change that makes it untrue (config.DefaultGuides).
func documentRouteDirectories(cfg config.Config) []string {
	homes := artifacthome.Homes(cfg)
	directories := make([]string, 0, len(homes)+2)
	for _, home := range homes {
		directories = append(directories, home.Directory)
	}
	// The history folder is where a retired document moves to.
	for _, folder := range []string{cfg.Product.PartsHome(), cfg.Product.GuidesHome(), cfg.Product.HistoryHome()} {
		if !slices.Contains(directories, folder) {
			directories = append(directories, folder)
		}
	}
	return directories
}

// documentChecks is the list a confirmed document's landing runs in place of
// the configured checks and path checks, and whether the project declared one.
// A project that declared none has its document landings run the configured
// checks, exactly as every other run does. A document landing in the companion
// intent repository runs that repository's own checks (config.IntentChecks)
// and never the project's, because the project's checks are about code that
// repository does not hold.
func (a *activeRun) documentChecks() ([]string, bool) {
	if a.state.Document != nil && a.landsInIntentRepository() {
		return a.pipeline.intentChecks(), true
	}
	if (a.state.Document == nil && a.state.Headers == nil) || len(a.pipeline.Config.DocumentChecks) == 0 {
		return nil, false
	}
	return append([]string(nil), a.pipeline.Config.DocumentChecks...), true
}

// documentCheckSet is the digest of the list of checks a confirmed document's
// landing runs over changed, as verify chooses it: the document checks where the
// project declared any, and the configured checks with the path checks the
// change adds where it declared none.
func (a *activeRun) documentCheckSet(changed []string) string {
	commands, declared := a.documentChecks()
	if !declared {
		commands, _ = withPathChecks(a.pipeline.Config.Checks, pathChecksFor(a.worktree.Path, a.pipeline.Config.PathChecks, changed))
	}
	return config.CheckSetDigest(commands)
}

func (a *activeRun) gateDocument(ctx context.Context, changed []string) error {
	candidate := a.state.Document.Candidate
	// Settled before any check runs, by the gate every round passes first.
	if err := documentRouteRefusal(a.pipeline.Config, changed); err != nil {
		return err
	}
	expected := candidate.Changes()
	sorted := append([]string(nil), changed...)
	slices.Sort(sorted)
	if !slices.Equal(sorted, expected) {
		return fmt.Errorf("document publication may change exactly %s; changed paths: %v", strings.Join(expected, " and "), changed)
	}
	current, err := os.ReadFile(filepath.Join(a.worktree.Path, candidate.Artifact.Path))
	if err != nil {
		return err
	}
	if string(current) != candidate.Content {
		return errors.New("document publication no longer holds the confirmed content")
	}
	if candidate.From != "" {
		if _, err := os.Lstat(filepath.Join(a.worktree.Path, candidate.From)); !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("a retired document's publication removes %s, and it is still there", candidate.From)
		}
	}
	return nil
}

// A document run, and a run that brings a file in, use the same publication
// recovery as other runs, with the durable run record taking the place of
// backlog bookkeeping.
func (r Reconciler) forDocument(state runstate.State) Reconciler {
	if routed, err := r.forRepository(state); err == nil {
		r = routed
	}
	if state.HarnessAuthored() {
		r.Tracker = &documentTracker{item: beads.WorkItem{ID: state.WorkItemID, Title: state.WorkItemTitle, Status: "in_progress"}}
		r.Docket = nil
	}
	return r
}
