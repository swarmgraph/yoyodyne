package chat

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/documentcheck"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// DocumentPublisher is the harness's existing delivery pipeline. The role
// supplies prose, never a command, branch, grant, or choice of reviewer.
type DocumentPublisher interface {
	// PublishesDocuments reports whether a document confirmed now could land
	// through a reviewed run, which needs the project to integrate
	// automatically. Where it cannot, nothing is confirmed by policy and the
	// operator is asked, as for any kind whose policy is not automatic.
	PublishesDocuments() bool
	PublishDocument(context.Context, runstate.DocumentPublication) (runstate.DocumentDelivery, error)
}

// documentResumer is the part of the publisher that reads the document runs of a
// conversation, and of the ones it took over from, oldest first, back for
// resumeStoppedDocuments. A publisher without it
// resumes nothing.
type documentResumer interface {
	ResumableDocuments(conversationIDs ...string) ([]runstate.DocumentPublication, map[string]int, map[string]string, error)
}

// documentCopyJudge is the part of the publisher that says whether a revision
// was written against a newer target-branch copy of its document than the run
// that last returned it was (orchestrator.Pipeline.NewerDocumentCopy). A publisher
// without it never restarts the count of returned runs.
type documentCopyJudge interface {
	NewerDocumentCopy(ctx context.Context, returnedRunID string, candidate artifact.ConfirmedDocument) (*runstate.DocumentCountRestart, error)
}

type confirmationPreparer interface {
	PrepareConfirmation(domain.AgentRole, artifact.Write, artifact.Policy, string, time.Time) (artifact.ConfirmedDocument, bool, error)
}

// markOverruler says why a document its owner marked consistent with intent
// still waits for the operator (artifact.Store.ConsistentMarkOverruled).
type markOverruler interface {
	ConsistentMarkOverruled(domain.AgentRole, artifact.Write, time.Time) (string, error)
}

// unnamedMarkRefuser says why a document marked consistent with intent goes
// back to its writer for want of the work item that directed it
// (artifact.Store.UnnamedConsistentMark). A store without it hands nothing
// back for that, and such a document waits for the operator as before.
type unnamedMarkRefuser interface {
	UnnamedConsistentMark(domain.AgentRole, artifact.Write, time.Time) (string, error)
}

// unnamedConsistentMark is that sentence for one write, or empty where the
// store does not say it or cannot read the write; a write it cannot read is
// refused or handed back by the checks that can.
func (s *Session) unnamedConsistentMark(write artifact.Write) string {
	refuser, ok := s.options.Documents.(unnamedMarkRefuser)
	if !ok || write.Intent != artifact.IntentConsistent {
		return ""
	}
	why, err := refuser.UnnamedConsistentMark(s.state.Role, write, s.options.clock().Now())
	if err != nil {
		return ""
	}
	return why
}

// PublishDocuments also handles documents saved by an older build. Confirmation
// and its complete candidate are saved before any delivery work can start, and a
// second waiting copy of one document is released first (see releaseCopies), so
// the copy kept is the one confirmed.
//
// It never stands between the operator and the role. A publication that could
// not start or finish is kept and told to the owning role, and the message that
// called this goes on; only a failure to record the conversation itself is
// returned.
func (s *Session) PublishDocuments(ctx context.Context) error {
	if err := s.answerUnanswered(); err != nil {
		return err
	}
	// A decision another conversation kept on a held revision here, while this
	// conversation was mid-turn, is taken up before held revisions are settled.
	if err := s.settleKeptDecisions(); err != nil {
		return err
	}
	if err := s.releaseCopies(); err != nil {
		return err
	}
	if err := s.settleLandedDocuments(ctx); err != nil {
		return err
	}
	publisher := s.options.DocumentPublisher
	if publisher == nil {
		return nil
	}
	if err := s.resumeStoppedDocuments(publisher); err != nil {
		return err
	}
	// The open epics are read only when a held document meets full places, and
	// then once: one that answers an item of an open epic is never kept back
	// behind documents waiting only on epic mode.
	var epics *maystart.Scope
	readEpicScope := func() *maystart.Scope {
		if epics == nil {
			scope, _ := s.epicScope(ctx)
			epics = &scope
		}
		return epics
	}
	for _, record := range s.writes {
		if record.decided {
			continue
		}
		// A revision held after returned runs goes no further until the
		// development manager decides it.
		goes, err := s.settleReturnsHold(record)
		if err != nil {
			return err
		}
		if !goes {
			continue
		}
		// A held document leaves the held allowance only when it is confirmed,
		// so it is let go only while there is room among the documents waiting
		// for publication; confirming it beyond that would cut an earlier one
		// from the saved record (undecidedWrites).
		if record.heldApart() && !s.roomFor(false) && !s.roomFor(s.answersOpenEpic(readEpicScope(), record)) {
			tell := s.tellHeldForRoom
			if record.keptForRoom() {
				tell = s.tellKeptForRoom
			}
			if err := tell(record); err != nil {
				return err
			}
			continue
		}
		// A document kept because the waiting places were full takes the place
		// that has come free, and goes on as any other document does.
		if record.keptForRoom() {
			if err := s.letInForRoom(record); err != nil {
				return err
			}
		}
		if record.heldForSending() {
			lifted, err := s.liftedHold(ctx, record)
			if err != nil {
				return err
			}
			if !lifted {
				continue
			}
			// Its links are checked again now, against the target branch the
			// item's change landed on, and one that still leads nowhere hands it
			// back before anything is confirmed or any run is opened.
			goes, err := s.checkHeldLinks(ctx, record, publisher)
			if err != nil {
				return err
			}
			if !goes {
				continue
			}
		}
		if record.pending.Publication == nil {
			// One revision of a document is published at a time: a newer one
			// waits until the run of the one ahead of it ends, which an earlier
			// pass of this loop may just have settled.
			if behind, run := s.waitingBehind(record); behind != nil {
				record.pending.WaitsBehind = waitsBehindSays(fmt.Sprintf("its earlier revision %s is being published in run %s", behind.pending.ID, run))
				continue
			}
			// The same holds across conversations: while a copy of this document
			// from anywhere is still going or waiting in a merge queue, this
			// revision is not confirmed, so it is confirmed against the copy that
			// lands rather than the one it replaces.
			held, err := s.holdBehindPublishingCopy(record, publisher)
			if err != nil {
				return err
			}
			if held {
				continue
			}
			// Nothing holds it back any more, so it is confirmed or put to the
			// operator now, and either says where it stands.
			record.pending.WaitsBehind = ""
			_, landsDecided := s.approvedDocumentRoute()
			confirmed, err := s.confirmDocument(record, publisher.PublishesDocuments(), landsDecided)
			if err != nil {
				return err
			}
			if !confirmed {
				if !record.decided && record.pending.ReturnsHold == nil {
					record.waitsFor = "it waits for the operator's decision, because its kind's approval setting, or this project's integration setting, asks him"
				}
				continue
			}
			record.waitsFor = ""
		}
		publishing, release := withoutDeadline(ctx)
		delivery, err := publisher.PublishDocument(publishing, *record.pending.Publication)
		release()
		record.awaitPlacement(err, s.options.clock().Now())
		// What the document waits on decides whether it takes a place among the
		// waiting documents (runstate.CountWaiting); it is read again at every
		// offer, so one the merge queue hands back counts again from here.
		record.pending.InMergeQueue = err == nil && !delivery.Settled && delivery.Queued != ""
		record.pending.OnEpicMode = err == nil && !delivery.Settled && delivery.Outside != ""
		if err == nil {
			s.recordStartedRun(record)
		}
		var revised *runstate.DocumentLinksRevisedError
		if errors.As(err, &revised) {
			// No run was opened. A document it links to changed after it was
			// confirmed, so it goes back to its owner, who revises it or says it
			// still agrees, and that writes it again.
			if err := s.returnLinksRevised(record, revised); err != nil {
				return err
			}
			continue
		}
		if errors.Is(err, runstate.ErrDocumentNotPublishable) {
			// No run was opened for it, and the confirmation it carries no
			// longer holds — the policy or the integration setting changed since.
			// The document goes back to the path it would take now: the operator
			// is asked, or a submission the store refuses goes back to its owner.
			lapse := fmt.Sprintf("Document %s (%s) was not published and no run was opened: %v.", record.pending.ID, record.pending.Write.ID, err)
			record.pending.Publication = nil
			if _, err := s.confirmDocument(record, false, false); err != nil {
				return err
			}
			record.lapsed = true
			if !record.decided {
				lapse += " It is put to the operator to confirm instead."
			}
			if err := s.carryResults(lapse + "\n"); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			// The confirmation and its candidate stay saved, and the next message
			// tries again; the owning role is told what is holding it.
			if failure := err.Error(); failure != record.failure {
				record.failure = failure
				if err := s.carryResults(fmt.Sprintf("Document %s (%s) is confirmed, and its reviewed run could not start or finish: %s. It is kept and tried again at the next message; it does not need writing again.\n", record.pending.ID, record.pending.Publication.Candidate.Artifact.Title, failure)); err != nil {
					return err
				}
			}
			continue
		}
		if delivery.WaitingForSlot != nil {
			// Every document landing was taken. The document is kept waiting where
			// the scheduler starts it as one frees, and the role is told so once
			// rather than at every message it goes on waiting through.
			if record.failure != documentWaitingForSlot {
				record.failure = documentWaitingForSlot
				if err := s.carryResults(delivery.Detail); err != nil {
					return err
				}
			}
			continue
		}
		if delivery.WaitingBehind != nil {
			// Another copy of the document is still going or waiting in a merge
			// queue, so this one's run did not start. It is kept waiting where the
			// scheduler starts it once that copy lands or is handed back, and the
			// role is told so once; what it waits for is what its listing says.
			if said := delivery.WaitingBehind.Says(); record.failure != said {
				record.failure = said
				if err := s.carryResults(delivery.Detail); err != nil {
					return err
				}
			}
			continue
		}
		if !delivery.Settled {
			// A run that stopped without judging the document is followed by
			// another of the same text; the owning role is told once, and what
			// it is told is that nothing needs writing again.
			if retrying := delivery.Retrying; retrying != "" && retrying != record.failure {
				record.failure = retrying
				if err := s.carryResults(retrying); err != nil {
					return err
				}
			}
			continue
		}
		// Only a run that judged the document hands it back to its owner, and
		// only that is counted toward the returns that stop automatic
		// publication. A document handed to the development manager after
		// stops that judged nothing is not its owner's to revise.
		if err := s.settleDelivery(record, delivery); err != nil {
			return err
		}
	}
	return s.record()
}

// awaitPlacement records, from what one publication answered, whether the
// confirmed document now waits only for a person to put it in a repository the
// harness cannot reach, so the status can list that step as the operator's with
// where the document goes. The first time it is found waiting is kept across
// later offers that answer the same; any other answer clears it.
func (r *writeRecord) awaitPlacement(err error, now time.Time) {
	var placement *runstate.DocumentPlacementError
	if !errors.As(err, &placement) {
		r.pending.AwaitsPlacement = nil
		return
	}
	if waiting := r.pending.AwaitsPlacement; waiting != nil && waiting.Repository == placement.Repository && waiting.Path == placement.Path {
		return
	}
	r.pending.AwaitsPlacement = &runstate.DocumentPlacement{Repository: placement.Repository, Path: placement.Path, Since: now}
}

// withoutDeadline is the context a document's run is given: it ends when the
// message that started the run is cancelled, and not when that message's
// deadline passes. A message is bounded by how long its sender waits for an
// answer, which says nothing about how long a document's checks and review may
// take; those are bounded by the run's own limits (execution.check_timeout, the
// check stage's bound, the review's), so a deadline inherited from the message
// would stop a run that none of them had stopped. A person or the development
// manager stopping the run asks for it through its stop request, which the run
// reads at its own boundaries whatever context it was given.
func withoutDeadline(ctx context.Context) (context.Context, context.CancelFunc) {
	detached, cancel := context.WithCancelCause(context.WithoutCancel(ctx))
	stop := context.AfterFunc(ctx, func() {
		if !errors.Is(ctx.Err(), context.DeadlineExceeded) {
			cancel(context.Cause(ctx))
		}
	})
	return detached, func() {
		stop()
		cancel(nil)
	}
}

// publishingCopies is the part of the publisher that says whether a copy of a
// document, from any conversation, the scheduler, a retry or a standing
// approval, is still going or waiting in a merge queue. It is satisfied by
// orchestrator.Pipeline; a publisher without it holds nothing back here, and
// its own start of the run is what keeps two copies from publishing at once.
type publishingCopies interface {
	ArtifactPublishingAhead(id string) (runstate.DocumentAhead, bool, error)
}

// holdBehindPublishingCopy keeps an unconfirmed revision unconfirmed while a
// copy of its document is still publishing, and tells the owning role once
// what it waits for. It reports whether it held the revision. A read that
// fails holds nothing: the run's own start reads the same thing again.
func (s *Session) holdBehindPublishingCopy(record *writeRecord, publisher DocumentPublisher) (bool, error) {
	copies, ok := publisher.(publishingCopies)
	if !ok {
		return false, nil
	}
	ahead, found, err := copies.ArtifactPublishingAhead(strings.TrimSpace(record.pending.Write.ID))
	if err != nil || !found {
		return false, nil
	}
	said := ahead.Says()
	// The wait is recorded on the document as well as told to its owner, so
	// nothing that reads the saved record lists it as waiting for the operator.
	record.pending.WaitsBehind = waitsBehindSays(said)
	if record.waitsFor == said {
		return true, nil
	}
	record.waitsFor = said
	return true, s.carryResults(fmt.Sprintf("Document %s (%s) is recorded and not yet confirmed: %s. It is confirmed and sent once that copy lands or is handed back, as a revision of what is then on the target branch; it does not need writing again.\n",
		record.pending.ID, strings.TrimSpace(record.pending.Write.ID), said))
}

// waitsBehindSays is what a document records of the copy ahead of it, within
// the bound the record holds it to.
func waitsBehindSays(said string) string {
	if said = oneline.Fold(strings.TrimSpace(said), runstate.MaxHandedBackReasonBytes); said == "" {
		return "another copy of the document is still being published"
	}
	return said
}

// documentWaitingForSlot is what a document's last offer is remembered as while
// it waits for a document landing to free, so the role is told of the wait
// once.
const documentWaitingForSlot = "waiting for a document landing"

// confirmDocument confirms one waiting document under the automatic policy, or
// records the Lead Product Manager's approval of a change to the product's
// intent she recorded as consistent with it, and saves the publication handoff,
// reporting whether it did. A document neither confirms, or one that could not
// land through a reviewed run, is left for the operator; one the store refuses
// goes back to its owner. Only a failure to record the conversation is
// returned.
//
// publishes says a run lands what the harness confirms, which needs automatic
// integration; landsDecided says a run carries what somebody decided, which an
// approval of hers is, as the operator's and a role's settling of its own open
// edits are (approvedDocumentRoute).
func (s *Session) confirmDocument(record *writeRecord, publishes, landsDecided bool) (bool, error) {
	preparer, ok := s.options.Documents.(confirmationPreparer)
	if !ok || record.lapsed {
		return false, nil
	}
	reason := fmt.Sprintf("confirmed by the harness in conversation %s, turn %d, for %s under the automatic approval policy", record.pending.ConversationID, record.pending.Turn, record.pending.ID)
	candidate, automatic, err := preparer.PrepareConfirmation(s.state.Role, record.pending.Write, s.options.DocumentPolicy, reason, s.options.clock().Now())
	if err != nil {
		return false, s.returnUnconfirmed(record, fmt.Sprintf("Document %s (%s) could not be confirmed: %v. The %s must correct this saved submission in this conversation.\n", record.pending.ID, record.pending.Write.ID, err, s.state.Role.Title()))
	}
	if !automatic {
		record.pending.ReturnsHold = nil
		// A revision saved before the refusal at writing (refuseUnnamedMarks), or
		// by an older build, goes back to its writer the same way rather than
		// waiting for the operator.
		if why := s.unnamedConsistentMark(record.pending.Write); why != "" {
			return false, s.returnUnconfirmed(record, fmt.Sprintf("Document %s (%s) was not confirmed and no run was opened for it, and it is not waiting for the operator: %s.\n", record.pending.ID, record.pending.Write.ID, why))
		}
		return false, s.tellMarkOverruled(record)
	}
	// A confirmation saved where nothing can land it would hold the document
	// out of the operator's reach with no run to settle it, so the integration
	// setting is decided before anything is confirmed.
	if !publishes && !(landsDecided && (candidate.ProductManagerApproved() || candidate.Settle != nil)) {
		record.pending.ReturnsHold = nil
		return false, nil
	}
	// The document checks are applied when a document is written
	// (refuseWrites), but a document can wait from a build older than them, or
	// from before the repository it lands in changed, and a run landing it would
	// then fail on what they find there. So they are applied again here, and a
	// document they refuse goes back to its owner rather than to a run.
	// The document tree check reads the confirmed header against every other
	// document, so it is made here, on the candidate as it would land, rather
	// than on the text alone (checkTreeBeforeConfirming).
	refused := s.checkBeforeConfirming(record.pending.Write)
	if tree := s.checkTreeBeforeConfirming(candidate); tree != nil {
		if refused == nil {
			refused = &documentcheck.Refusal{Path: tree.Path}
		}
		refused.Problems = append(refused.Problems, tree.Problems...)
	}
	if refused != nil {
		var told strings.Builder
		fmt.Fprintf(&told, "Document %s (%s) was not confirmed and no run was opened for it: it fails the checks the run landing it would run. The %s must correct each problem below and write it again; lines are counted in the body it wrote:", record.pending.ID, record.pending.Write.ID, s.state.Role.Title())
		for _, problem := range refused.Problems {
			fmt.Fprintf(&told, "\n- %s", problem)
		}
		return false, s.returnUnconfirmed(record, told.String()+"\n")
	}
	var restarted *runstate.DocumentCountRestart
	compared := false
	released := record.releasedReturns()
	if !released && s.state.DocumentReturns[candidate.Artifact.ID] >= runstate.MaxDocumentReturns {
		// A revision written against a newer copy of the document on the target
		// branch is not the text the three returns judged, so its count begins
		// again. One written against the same copy is held.
		if judge, ok := s.options.DocumentPublisher.(documentCopyJudge); ok {
			last := s.state.DocumentLastReturn[candidate.Artifact.ID]
			if last == "" {
				// A conversation saved before the last returned run was kept
				// has the count and not the run, so the run store is asked.
				if resumer, ok := s.options.DocumentPublisher.(documentResumer); ok {
					if _, _, runs, err := resumer.ResumableDocuments(s.conversations()...); err == nil {
						last = runs[candidate.Artifact.ID]
					}
				}
			}
			if last != "" {
				if newer, err := judge.NewerDocumentCopy(context.Background(), last, candidate); err == nil {
					compared = true
					restarted = newer
				}
			}
		}
		if restarted != nil {
			delete(s.state.DocumentReturns, candidate.Artifact.ID)
			delete(s.state.DocumentLastReturn, candidate.Artifact.ID)
			delete(s.state.DocumentReturnedRuns, candidate.Artifact.ID)
		}
	}
	if !released && s.state.DocumentReturns[candidate.Artifact.ID] >= runstate.MaxDocumentReturns {
		which := "the harness could not tell which copy of the document on the target branch the last returned run was written against, so it could not tell whether this revision is against a newer one"
		if compared {
			which = "this revision was written against the same copy of the document on the target branch as the last returned run"
		}
		return false, s.holdForReturns(record, which)
	}
	record.pending.Publication = s.publicationFor(record, candidate)
	record.pending.Publication.CountRestarted = restarted
	if released {
		record.pending.Publication.Released = record.pending.ReturnsHold.Decision
	}
	if err := s.record(); err != nil {
		return false, err
	}
	return true, nil
}

// HarnessConfirms reports whether the harness confirms a document saved in a
// conversation by itself, so that it never waits on the operator: the question
// confirmDocument asks at the conversation's next message, asked of the saved
// record by a surface that only reads it. A document waits unconfirmed until
// then, or while an earlier revision of it is still publishing, and in that
// time it is the harness's to confirm and send, not the operator's to approve.
//
// integratesAutomatically is approvals.integration being automatic, without
// which nothing is confirmed by policy. Where it is not, a change the Lead
// Product Manager recorded as consistent with intent may still be approved as
// hers when a reviewed run can carry it; that depends on the pipeline, which a
// reading does not build, so such a document is answered no and stays listed
// for the operator, the side that never hides a decision that is his.
func HarnessConfirms(store artifact.Store, policy artifact.Policy, integratesAutomatically bool, role domain.AgentRole, conversationID string, recorded runstate.PendingWrite, now time.Time) (bool, error) {
	if !integratesAutomatically || recorded.Publication != nil {
		return false, nil
	}
	write := restoredWrite(conversationID, recorded).Write
	reason := fmt.Sprintf("read in conversation %s, turn %d, for %s, to say who it is waiting on", conversationID, recorded.Turn, recorded.ID)
	_, automatic, err := store.PrepareConfirmation(role, write, policy, reason, now)
	if err != nil {
		return false, err
	}
	return automatic, nil
}

// tellMarkOverruled tells the owning role, once in this process, why a document
// it marked consistent with intent waits for the operator all the same: it
// creates the goals or the brief, or adds or removes a goal, which is his
// however it is marked. Without it the mark would read as ignored, and the role
// would tell the operator the change was its own to make. A reason that cannot
// be read leaves the document waiting and says nothing; the operator is asked
// either way.
func (s *Session) tellMarkOverruled(record *writeRecord) error {
	overruler, ok := s.options.Documents.(markOverruler)
	if !ok || record.overruledTold || record.pending.Write.Intent != artifact.IntentConsistent {
		return nil
	}
	why, err := overruler.ConsistentMarkOverruled(s.state.Role, record.pending.Write, s.options.clock().Now())
	if err != nil || why == "" {
		return nil
	}
	record.overruledTold = true
	return s.carryResults(fmt.Sprintf("Document %s (%s) is marked consistent with intent and waits for the operator's approval all the same: %s. Tell the operator it is theirs to decide.\n", record.pending.ID, record.pending.Write.ID, why))
}

// returnLinksRevised hands a confirmed document back to its owner, naming each
// document revised since it was confirmed and when, before any run was spent on
// it. The owner answers by writing the document again: with the text changed
// where it no longer agrees, or with the text as it is and a reason saying it
// still agrees. Either is a new revision confirmed after the linked ones, so it
// is published without being sent back for the same revisions. Nothing is
// counted against the document's returns, because no run judged it.
func (s *Session) returnLinksRevised(record *writeRecord, revised *runstate.DocumentLinksRevisedError) error {
	title := record.pending.Publication.Candidate.Artifact.Title
	var told strings.Builder
	fmt.Fprintf(&told, "Document %s (%s) was not published and no run was opened for it: it was confirmed at %s, and since then", record.pending.ID, title, revised.ConfirmedAt.Local().Format("2006-01-02 15:04 MST"))
	for _, r := range revised.Revised {
		fmt.Fprintf(&told, "\n- %s (%s) was revised at %s", r.ID, r.Path, r.RevisedAt.Local().Format("2006-01-02 15:04 MST"))
	}
	fmt.Fprintf(&told, "\nThe %s must read what changed and write document %s again: revised where it no longer agrees, or with its text as it is and a reason saying it still agrees with the revised documents. It is then published.\n", s.state.Role.Title(), record.pending.Write.ID)
	delivery := runstate.DocumentDelivery{Detail: told.String()}
	if saved := s.emit(execution.EventDocumentDrafted, record.pending); saved != nil {
		return saved
	}
	record.decided = true
	s.keepHandedBack(record, delivery)
	return s.carryResults(delivery.Detail)
}

// returnUnconfirmed settles a waiting document that is not to be confirmed and
// tells its owner why. The complete draft is kept in the durable event account
// before its waiting place is released.
func (s *Session) returnUnconfirmed(record *writeRecord, told string) error {
	if saved := s.emit(execution.EventDocumentDrafted, record.pending); saved != nil {
		return saved
	}
	record.decided = true
	s.documentEnded(record)
	return s.carryResults(told)
}

// refusedDocuments is the part of the publisher that keeps which documents the
// named epics refused. It is satisfied by orchestrator.Pipeline.
type refusedDocuments interface{ DocumentEnded(id string) }

// documentEnded says a settled document no longer waits, unless another
// revision of it here does, which then is what its refusal is about.
func (s *Session) documentEnded(record *writeRecord) {
	id := strings.TrimSpace(record.pending.Write.ID)
	for _, other := range s.writes {
		if !other.decided && strings.TrimSpace(other.pending.Write.ID) == id {
			return
		}
	}
	if refused, ok := s.options.DocumentPublisher.(refusedDocuments); ok && id != "" {
		refused.DocumentEnded(id)
	}
}

// publicationFor is the handoff that lands one confirmed or approved document,
// bound to the conversation, turn, and provider that wrote it.
func (s *Session) publicationFor(record *writeRecord, candidate artifact.ConfirmedDocument) *runstate.DocumentPublication {
	// The handoff carries identifiers only, so a record from before they were
	// checked when a document is written still publishes.
	answers := slices.DeleteFunc(trimmedItems(record.pending.Write.Answers), func(id string) bool { return !beads.ValidIssueID(id) })
	return &runstate.DocumentPublication{Candidate: candidate, ConversationID: record.pending.ConversationID, WriteID: record.pending.ID, Turn: record.pending.Turn, Owner: s.state.Role, AuthorSession: s.state.ProviderSessionID, AuthorBackend: string(s.state.Backend), AuthorModel: s.requestedModel(), AuthorAccount: s.options.AccountAlias, AuthorConfigRevision: s.options.ConfigRevision, Answers: answers, Covering: slices.Clone(record.pending.Covering), ForPerson: record.pending.ForPerson, ForChildLinks: slices.Clone(record.pending.ForChildLinks)}
}

// resumeStoppedDocuments puts back a document whose automatic publication in
// this conversation stopped over returns that judged nothing about it. Before
// the harness told those apart, a check stopped by a time limit or a forge
// error handed a document back to its owner like a failing check, and three of
// them stopped its publication with nothing found wrong in it.
//
// Where the run store's latest handoff for a stopped document ended on a stop
// that judged nothing, the handoff is kept again from the run store's copy of
// its text, so the next publication continues it rather than its owner writing
// it out again, and the document's count of returns is set to the returns that
// judged it. A stopped document the conversation has no room to hold yet keeps
// its count unchanged, so it still reads as stopped and is put back once a
// waiting document is settled; its owner is told once that it is waiting.
// Counts for documents that are not stopped are set to their judged returns.
//
// Until nothing is left waiting for room it looks again at each message; after
// that, once per process. A failure to read the run store is told to the owning
// role and stops nothing.
func (s *Session) resumeStoppedDocuments(publisher DocumentPublisher) error {
	resumer, ok := publisher.(documentResumer)
	if !ok || s.documentsResumed {
		return nil
	}
	if len(s.state.DocumentReturns) == 0 {
		s.documentsResumed = true
		return nil
	}
	resumable, judged, _, err := resumer.ResumableDocuments(s.conversations()...)
	if err != nil {
		s.documentsResumed = true
		return s.carryResults(fmt.Sprintf("The harness could not read this conversation's document runs to see whether any document stopped publishing over runs that judged nothing: %v. It looks again when this conversation is next opened.\n", err))
	}
	changed, waiting := false, false
	keep := map[string]bool{}
	var told strings.Builder
	for _, publication := range resumable {
		id := publication.Candidate.Artifact.ID
		recorded := s.state.DocumentReturns[id]
		if recorded < runstate.MaxDocumentReturns || judged[id] >= runstate.MaxDocumentReturns || s.holdsDocument(id) {
			continue
		}
		if !s.roomFor(false) {
			keep[id], waiting = true, true
			if !s.resumeWaitTold[id] {
				if s.resumeWaitTold == nil {
					s.resumeWaitTold = map[string]bool{}
				}
				s.resumeWaitTold[id] = true
				fmt.Fprintf(&told, "Document %s (%s) stopped publishing after %d returned runs, but only %d of them judged anything about the document, so the harness will publish it again from the confirmed text it kept. This conversation already holds %d documents waiting, so it is put back once one of them is settled; the %s does not need to write it again.\n", publication.WriteID, publication.Candidate.Artifact.Title, recorded, judged[id], runstate.MaxPendingWrites, s.state.Role.Title())
			}
			continue
		}
		publication := publication
		s.writes = append(s.writes, &writeRecord{pending: PendingWrite{ID: publication.WriteID, ConversationID: publication.ConversationID, Turn: publication.Turn, Write: writeOf(publication.Candidate), Publication: &publication}})
		changed = true
		fmt.Fprintf(&told, "Document %s (%s) is published again. Its automatic publication had stopped after %d returned runs, but only %d of them judged anything about the document; the rest were stopped by causes such as a check time limit or a forge error, which no longer count. The harness continues from the confirmed text it kept, and the %s does not need to write it again.\n", publication.WriteID, publication.Candidate.Artifact.Title, recorded, judged[id], s.state.Role.Title())
	}
	for id, returns := range s.state.DocumentReturns {
		if keep[id] || judged[id] >= returns {
			continue
		}
		changed = true
		if judged[id] == 0 {
			delete(s.state.DocumentReturns, id)
			delete(s.state.DocumentReturnedRuns, id)
		} else {
			s.state.DocumentReturns[id] = judged[id]
			if runs := s.state.DocumentReturnedRuns[id]; len(runs) > judged[id] {
				s.state.DocumentReturnedRuns[id] = runs[len(runs)-judged[id]:]
			}
		}
	}
	s.documentsResumed = !waiting
	if told.Len() > 0 {
		if err := s.carryResults(told.String()); err != nil {
			return err
		}
	}
	if !changed {
		return nil
	}
	return s.record()
}

// holdsDocument reports a document this conversation is still waiting on a
// decision or a publication for.
func (s *Session) holdsDocument(id string) bool {
	for _, record := range s.writes {
		if !record.decided && record.pending.Write.ID == id {
			return true
		}
	}
	return false
}

// waitingWrites counts the undecided documents that take a place, which are the
// ones runstate.MaxPendingWrites bounds for an ordinary new document.
func (s *Session) waitingWrites() int {
	waiting, _ := s.waitingAndHeld()
	return waiting
}

// writeOf is the write a confirmed document answers, rebuilt from the text the
// run store kept, for a handoff put back by resumeStoppedDocuments. The
// publication carries the confirmed text itself, so this is what the
// conversation names and shows rather than anything that is written again.
func writeOf(document artifact.ConfirmedDocument) artifact.Write {
	a := document.Artifact
	write := artifact.Write{Action: artifact.WriteRevise, ID: a.ID, Title: a.Title, Supports: a.Supports, Body: documentBody(document.Content)}
	if document.Settle != nil {
		return artifact.Write{Action: artifact.WriteSettle, ID: a.ID, Settle: document.Settle.Edits, Reason: document.Settle.Revision.Reason}
	}
	if last, ok := a.LatestRevision(); ok {
		write.Reason, write.Intent, write.Outcomes, write.Impact = last.Reason, last.Intent, last.Outcomes, last.Impact
	}
	if document.From != "" {
		// A retire carries the id and its reason and nothing of the document.
		return artifact.Write{Action: artifact.WriteRetire, ID: a.ID, Reason: write.Reason}
	}
	if document.Before == "" {
		write.Action, write.Intent = artifact.WriteCreate, ""
		write.Kind, write.Directory = a.Kind, path.Dir(a.Path)
	}
	return write
}

// documentBody is a document's text below its frontmatter.
func documentBody(content string) string {
	if rest, ok := strings.CutPrefix(content, "---\n"); ok {
		if _, body, found := strings.Cut(rest, "\n---\n"); found {
			return strings.TrimLeft(body, "\n")
		}
	}
	return content
}
