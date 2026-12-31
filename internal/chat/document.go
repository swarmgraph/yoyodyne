package chat

// A document an owning role wrote, confirmed under policy, and written by the
// harness under that role's authority.
//
// The path a drafted document took to the repository used to leave the harness
// entirely: fenced Markdown in a reply, a "yes" in prose, and then a person or
// an operator's agent working out the path, writing the frontmatter, and
// committing it. Everything in that step is something the harness already knows
// how to do and nothing in it is judgement, which is why it is worth closing:
// the drafted content was never the part that went wrong.
//
// So it runs exactly as a proposal does, and for the same reasons. The role
// emits a typed action carrying what it decided; the harness refuses what the
// role may not write and saves what survives durably. Automatic policy
// confirms it and opens a reviewed run carrying the exact saved content. Other
// policies put it to the operator, and a document they approve opens the same
// reviewed run, their approval recorded in it; only where no run can land a
// document is it written into the checkout (approvedDocumentRoute). Every route
// uses the store's Authorize and records the approval against the revision the
// document carries.
//
// What the role never gets is a way past its own boundary. It cannot write a
// kind it does not own or file a document anywhere but its kind's home. A role that owns no
// document is refused before any of this, and proposing a change to the owner
// remains its only move.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/console"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/documentcheck"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/intervention"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// documentKinds is the part of the document store that says what kind a
// recorded document is, so a revision, which names no kind, is recorded with
// the kind of the document it changes. It is satisfied by artifact.Store.
type documentKinds interface {
	KindOf(id string) (artifact.Kind, bool)
}

// Documents is the narrow capability a conversation writes a canonical document
// through. It is satisfied by artifact.Store, and it is deliberately a list of
// named operations rather than a filesystem: the only writes a conversation can
// make are these, every one of them goes through the store's ownership
// boundary, and there is nothing here that writes a document without recording
// who wrote it and why.
type Documents interface {
	// CheckWrite refuses a write before anything is done about it: its shape, the
	// role's authority over the document it names, and whether the directory is
	// the one its kind is filed in.
	CheckWrite(role domain.AgentRole, write artifact.Write) error
	// SectionDocument is the document a revision naming a section would leave,
	// below its frontmatter, and the line its new text begins on; see
	// artifact.Store.SectionDocument.
	SectionDocument(write artifact.Write) (string, int, error)
	// WritePath is the repository-relative file a write lands in, which is what
	// the document is checked as before it is recorded.
	WritePath(write artifact.Write) (string, error)
	// Filing is where each kind this role owns is filed, which is what the role
	// has to be told before it can name a directory — and it is per role rather
	// than a list of every home, because an example naming the wrong one steers
	// the document into another role's directory.
	Filing(role domain.AgentRole) ([]artifact.KindHome, error)
	Create(role domain.AgentRole, draft artifact.Draft, now time.Time) (artifact.Artifact, error)
	Amend(role domain.AgentRole, id string, amendment artifact.Amendment, now time.Time) (artifact.Artifact, error)
	// Approve records the operator's approval of a document as it now stands. It
	// is not a role's operation and does not go through the ownership boundary:
	// the operator is not one of the roles, and an approval an owning role could
	// record would be that role approving its own document.
	Approve(id, reason string, now time.Time) (artifact.Artifact, error)
	// Checkout is the repository the writes land in, named when the operator is
	// told the document is now an uncommitted change there.
	Checkout() string
	// PendingCommit is the sentence that tells the operator so, which differs
	// where the repository is the project's companion intent repository.
	PendingCommit(path string) string
}

// documentRetirer is the documents' retire, which moves a document into the
// history folder where no reviewed run carries the operator's approval
// (artifact.Store.Retire).
type documentRetirer interface {
	Retire(role domain.AgentRole, id, reason string, now time.Time) (artifact.Artifact, error)
}

// PendingWrite is one document awaiting confirmation or publication, together with
// the turn it was written in, so a document that reaches the repository traces
// back to the conversation that produced it.
type PendingWrite struct {
	// ID identifies the write within its conversation as document-turn.position,
	// so an operator can name one and the record says which turn wrote it. It is
	// deliberately unlike a proposal's bare turn.position: the two are decided by
	// the same words, and an identifier that could mean either would let an
	// approval land on the wrong thing.
	ID             string `json:"id"`
	ConversationID string `json:"conversation_id"`
	Turn           int    `json:"turn"`
	// WrittenAt is when the role wrote it; see runstate.PendingWrite.
	WrittenAt time.Time `json:"written_at,omitzero"`
	// RevisedPath is the file the document a revision replaces is read from,
	// recorded with the write so its record names the document by path as well as
	// by identifier.
	RevisedPath string                        `json:"revised_path,omitempty"`
	Write       artifact.Write                `json:"write"`
	Publication *runstate.DocumentPublication `json:"publication,omitempty"`
	// DocumentKind and WaitsBehind are what runstate.PendingWrite records of
	// them: the kind of the document a revision changes, and the copy of the
	// document ahead of it that the harness holds it back behind.
	DocumentKind string `json:"document_kind,omitempty"`
	WaitsBehind  string `json:"waits_behind,omitempty"`
	// ReturnsHold and ReturnedFindings are runstate.PendingWrite's.
	ReturnsHold      *runstate.DocumentReturnsHold `json:"returns_hold,omitempty"`
	ReturnedFindings string                        `json:"returned_findings,omitempty"`
	ReturnedRuns     []runstate.ReturnedRun        `json:"returned_runs,omitempty"`
	// WaitsForRoom is a document kept until there is room among the waiting
	// documents; see runstate.PendingWrite.WaitsForRoom and keptForRoom.
	WaitsForRoom bool `json:"waits_for_room,omitempty"`
	// AwaitsPlacement is where a confirmed document waits for a person to put
	// it; see runstate.PendingWrite.AwaitsPlacement.
	AwaitsPlacement *runstate.DocumentPlacement `json:"awaits_placement,omitempty"`
	// Covering are the members of an open epic whose code the document covers;
	// see runstate.PendingWrite.Covering.
	Covering []string `json:"covering,omitempty"`
	// ForPerson says a person's own command asked for this write; see
	// runstate.PendingWrite.ForPerson.
	ForPerson bool `json:"for_person,omitempty"`
	// ForChildLinks are the children this revision adds links to, where epic
	// mode let it through for them; see runstate.PendingWrite.ForChildLinks.
	ForChildLinks []string `json:"for_child_links,omitempty"`
	// InMergeQueue and OnEpicMode are what the last offer for publication found
	// the confirmed document waiting on; see runstate.PendingWrite.InMergeQueue.
	InMergeQueue bool `json:"in_merge_queue,omitempty"`
	OnEpicMode   bool `json:"on_epic_mode,omitempty"`
}

// writeRecord is one written document and whether confirmation and delivery finished
// with it.
type writeRecord struct {
	pending PendingWrite
	decided bool
	// lapsed is a confirmation the publisher refused because it no longer holds;
	// the document is put to the operator in its place, and is not confirmed by
	// policy again in this process.
	lapsed bool
	// failure is the last publication failure the owning role was told about in
	// this process, so a cause that persists is said once rather than at every
	// message.
	failure string
	// holdLifted is a hold on sending this process saw lifted, so the document
	// goes on to confirmation and publication as any other does.
	holdLifted bool
	// overruledTold is the owning role told in this process why the document,
	// marked consistent with intent, waits for the operator all the same.
	overruledTold bool
	// landingFailure is the last failure to read the repository for this
	// document the owning role was told about in this process.
	landingFailure string
	// unanswered is a write recorded and not yet answered to its owning role;
	// see runstate.PendingWrite.Unanswered.
	unanswered bool
	// waitsFor is why an unconfirmed document waits, where this process found it
	// waiting for something other than its next confirmation: the operator's
	// decision, for one whose kind's setting asks him.
	waitsFor string
}

// WriteOutcome is what became of one document the operator decided. It is what
// a decision made outside a conversation is reported by, where there is no
// prompt to print underneath.
type WriteOutcome struct {
	WriteID  string `json:"write_id"`
	Artifact string `json:"artifact"`
	Approved bool   `json:"approved"`
	// Path is where the document landed, empty on a decline and on an approval
	// the store would not carry out.
	Path string `json:"path,omitempty"`
	// Approval says the operator's approval was recorded in the document's own
	// frontmatter. A write that landed and an approval that could not be recorded
	// beside it are different situations, and the second is the one that would
	// otherwise be invisible: the document is in the repository saying nobody
	// approved it.
	Approval bool `json:"approval,omitempty"`
	// Settled says the write only recorded what became of open edits, which
	// changes neither the document's text nor its approval, so Approval is unset.
	Settled bool `json:"settled,omitempty"`
	// PendingCommit is where a document that was written now sits — uncommitted,
	// in the checkout named, holding up every run over that checkout until the
	// operator commits it — in the words `yoyo artifact approve` uses for the same
	// fact. It is set whenever a document was written, approval recorded or not.
	PendingCommit string `json:"pending_commit,omitempty"`
	// Publishing says the approved document is being landed through a reviewed
	// run rather than written into the checkout, naming the run. It is set
	// instead of PendingCommit, never beside it.
	Publishing string `json:"publishing,omitempty"`
	// Reason is why a declined document was turned down, in the operator's own
	// words where they gave any.
	Reason string `json:"reason,omitempty"`
	// Problem is what stopped the decision landing whole, and Undecided says
	// nothing was written at all, so the document is still awaiting a decision
	// and can be approved again once whatever refused it answers.
	Problem   string `json:"problem,omitempty"`
	Undecided bool   `json:"undecided,omitempty"`
}

// Render describes one decision for an operator reading what their message did.
// The approved outcomes are said apart because they are different things to do
// next: nothing while a reviewed run lands it, try again later, take it up with
// whoever owns the document, or commit what is now in the working tree of a
// project no run lands a document in.
func (o WriteOutcome) Render() string {
	switch {
	case !o.Approved:
		return fmt.Sprintf("[%s] declined: %s\n", o.WriteID, o.Artifact) + indent("because: "+o.Reason)
	case o.Undecided:
		return fmt.Sprintf("[%s] not written: %s\n", o.WriteID, o.Artifact) +
			indent(o.Problem) +
			indent("it is still awaiting a decision; approve it again once whatever refused it answers, or decline it")
	case o.Path == "":
		// A refusal rather than a failure: the store answered about the document,
		// and the answer will not change. Saying it is still waiting would send the
		// operator back to a prompt that can only refuse them again.
		return fmt.Sprintf("[%s] refused: %s\n", o.WriteID, o.Artifact) +
			indent(o.Problem) +
			indent("nothing was written and it is not waiting on you; the role has to write a document it owns")
	case o.Settled && o.Publishing != "":
		return fmt.Sprintf("[%s] approved recording what became of open edits of %s, for %s; the document's text and its approval are unchanged\n", o.WriteID, o.Artifact, o.Path) +
			indent(o.Publishing)
	case o.Publishing != "":
		return fmt.Sprintf("[%s] approved %s, with your approval recorded in it, for %s\n", o.WriteID, o.Artifact, o.Path) +
			indent(o.Publishing)
	case o.Problem != "":
		return fmt.Sprintf("[%s] wrote %s to %s\n", o.WriteID, o.Artifact, o.Path) +
			indent("the record is incomplete: "+o.Problem) +
			indent(o.PendingCommit)
	case o.Settled:
		return fmt.Sprintf("[%s] recorded what became of open edits of %s in %s; the document's text and its approval are unchanged\n", o.WriteID, o.Artifact, o.Path) +
			indent(o.PendingCommit)
	case !o.Approval:
		// An invariant, whose file records no approvals: the approval is in this
		// conversation's record instead.
		return fmt.Sprintf("[%s] wrote %s to %s; an invariant's file records no approvals, so your approval is kept in this conversation's record\n", o.WriteID, o.Artifact, o.Path) +
			indent(o.PendingCommit)
	default:
		return fmt.Sprintf("[%s] wrote %s to %s, with your approval recorded in it\n", o.WriteID, o.Artifact, o.Path) +
			// Said every time, at the moment of the write, because the write stops
			// at the working tree by design and the price is a checkout every run
			// refuses to start over until the operator commits it. Met later, that
			// is an unexplained refusal from whatever they ran next.
			indent(o.PendingCommit)
	}
}

// DocumentError reports that a turn carried a document the harness will not
// write. Like the errors beside it this is not a broken conversation: the turn
// completed, the answer is real, and nothing was written or recorded — the
// refusal happened at the action layer, before the operator was asked and before
// anything touched the filesystem.
type DocumentError struct {
	Role domain.AgentRole
	Err  error
}

func (e *DocumentError) Error() string {
	return fmt.Sprintf("the %s wrote a document the harness will not record: %s", RoleTitle(e.Role), e.Err.Error())
}

func (e *DocumentError) Unwrap() error { return e.Err }

// artifactFiling is where this role's own kinds of document are filed, which is
// what the write contract has to name before the role can name a directory. A
// conversation with no artifact store behind it has none, and so does a store
// that cannot say where a kind goes or whose homes will not resolve: the role is
// not told it can write a document, which is the truthful answer in every one of
// those cases, rather than being told to guess where one goes.
func (s *Session) artifactFiling() []artifact.KindHome {
	if s.options.Documents == nil {
		return nil
	}
	filing, err := s.options.Documents.Filing(s.state.Role)
	if err != nil {
		return nil
	}
	return filing
}

// Writes returns the documents from this conversation the operator has not
// decided on yet.
func (s *Session) Writes() []PendingWrite {
	pending := make([]PendingWrite, 0, len(s.writes))
	for _, record := range s.writes {
		// A document held for sending is its owner's to release, not the
		// operator's to decide, until the work item its hold names closes.
		// Nor is one the harness holds back behind another copy of itself still
		// publishing, or one kept until there is room among the waiting documents:
		// each wait ends by itself, and nobody is asked to end it.
		// One held after returned runs is the development manager's to decide.
		if !record.decided && record.pending.Publication == nil && record.pending.ReturnsHold == nil && !record.heldForSending() && record.pending.WaitsBehind == "" && !record.keptForRoom() {
			pending = append(pending, record.pending)
		}
	}
	return pending
}

// refuseWrites is the action layer's own gate: everything about a written
// document that can be refused without doing anything is refused here, before
// the operator is asked and before the filesystem is touched. One refused
// document refuses the whole block, the way an unreadable one already does — a
// block is one request, and half-carrying it out would leave the repository in a
// state nobody asked for.
func (s *Session) refuseWrites(ctx context.Context, writes []artifact.Write) error {
	// What the check below finds in a held document's links is said with the
	// answer to its write, so nothing found for an earlier block is kept.
	// The target branch's document tree is read afresh for each block too.
	s.heldLinks, s.targetTree = nil, nil
	if len(writes) == 0 {
		return nil
	}
	// Ownership is enforced here even without a configured artifact store.
	// Its refusal belongs to the document action, just like a filing refusal.
	authority := s.authority()
	for _, write := range writes {
		if err := write.Authorize(authority.Role); err != nil {
			return &AuthorityError{
				Role:    authority.Role,
				Refused: "a document to be written",
				Reason:  err.Error(),
			}
		}
	}
	if s.options.Documents == nil {
		return errors.New("no artifact store is configured, so no document can be written from this conversation")
	}
	if err := s.refuseCopies(writes); err != nil {
		return err
	}
	if err := refuseMaskedValues(writes); err != nil {
		return err
	}
	// A settle joined to a waiting revision leaves that revision's account as
	// it was checked when it was written.
	settles := map[int]bool{}
	for index, write := range writes {
		settles[index] = write.Action == artifact.WriteSettle
	}
	if err := s.joinSettles(writes); err != nil {
		return err
	}
	if err := refuseWrittenLines(writes); err != nil {
		return err
	}
	// Refused before anything is checked, so a role whose document is outside
	// every open epic spends no check on it (epicdocuments.go).
	if err := s.refuseOutsideEpics(ctx, writes); err != nil {
		return err
	}
	// What is counted is what is still waiting. A document the operator has
	// already decided costs the record nothing, and a new revision of a document
	// already waiting takes that document's place rather than another.
	places := make([]revisionPlace, 0, len(writes))
	for _, write := range writes {
		places = append(places, s.placeRevision(write))
	}
	if err := s.refuseWriteCount(writes, places); err != nil {
		return err
	}
	for _, write := range writes {
		if err := s.options.Documents.CheckWrite(s.state.Role, write); err != nil {
			return err
		}
	}
	if err := s.refuseCarries(writes); err != nil {
		return err
	}
	if err := s.refuseUnnamedMarks(writes); err != nil {
		return err
	}
	for _, write := range writes {
		if err := s.checkDocument(write); err != nil {
			return err
		}
	}
	if err := s.refuseWorkItemReferences(ctx, writes); err != nil {
		return err
	}
	if err := s.refuseUnfoundEvidence(ctx, writes); err != nil {
		return err
	}
	// Last, so what an account answers for is of passages already matched and
	// outcomes already checked.
	for index := range writes {
		if settles[index] {
			continue
		}
		if err := s.accountForImpact(ctx, &writes[index]); err != nil {
			return err
		}
	}
	return nil
}

// refuseUnnamedMarks refuses a revision of the product's intent marked
// consistent with it whose reason opens with no work item, where that is all
// that keeps it from being approved as the Lead Product Manager's
// (artifact.Store.UnnamedConsistentMark). Recorded, it would wait for the
// operator to approve a change that was hers, and nobody would be told why; the
// gap is in her record, so it goes back to her in this reply instead.
func (s *Session) refuseUnnamedMarks(writes []artifact.Write) error {
	var problems []error
	for _, write := range writes {
		if why := s.unnamedConsistentMark(write); why != "" {
			problems = append(problems, fmt.Errorf("document %s is not recorded: %s", strings.TrimSpace(write.ID), why))
		}
	}
	return errors.Join(problems...)
}

// refuseMaskedValues refuses a document whose title, reason, outcomes, evidence or body
// carries the marker secret masking leaves where it removed a value. A role's reply is
// masked by shape on its way to the harness (execution.Redactor.
// WithSecretShapes), so a value in a document that looked like a credential
// arrives as the marker, and recording it would publish the document differing
// from what its author wrote. The harness never saw the removed value, so it
// names the lines, and the role writes them again: a real credential left out,
// or a value that is not one written so it no longer looks like one. Example
// placeholders such as `xoxb-...` or `<token>` are not masked, so a document
// showing one is recorded as written (execution's placeholder).
func refuseMaskedValues(writes []artifact.Write) error {
	var problems []error
	for _, write := range writes {
		var found []string
		if strings.Contains(write.Title, execution.RedactedMarker) {
			found = append(found, "the title")
		}
		if strings.Contains(write.Reason, execution.RedactedMarker) {
			found = append(found, "the reason")
		}
		for _, entry := range write.Outcomes {
			if strings.Contains(entry.Names, execution.RedactedMarker) {
				found = append(found, fmt.Sprintf("what outcomes names for %s", entry.Passage))
			}
		}
		for _, edit := range write.Settle {
			if strings.Contains(edit.Names, execution.RedactedMarker) {
				found = append(found, fmt.Sprintf("what settle names for %s", edit.Passage))
			}
		}
		for _, change := range write.Evidence {
			if strings.Contains(change.Name+"\n"+change.Names+"\n"+change.Test, execution.RedactedMarker) {
				found = append(found, fmt.Sprintf("the evidence %q", change.Name))
			}
		}
		write.Impact.EachText(func(_, place string, text *string) {
			if strings.Contains(*text, execution.RedactedMarker) {
				found = append(found, "impact "+place)
			}
		})
		for number, line := range strings.Split(write.Body, "\n") {
			if strings.Contains(line, execution.RedactedMarker) {
				found = append(found, fmt.Sprintf("body line %d: %s", number+1, strings.TrimSpace(line)))
			}
		}
		if len(found) == 0 {
			continue
		}
		problems = append(problems, fmt.Errorf(
			"document %s is not recorded: it carries %s where secret masking removed a value it took for a credential, so it would be published with the marker rather than what you wrote, in %s. A real credential never belongs in a document, so leave it out. A value that is not a credential is written so it no longer looks like one, such as a placeholder like <token> or a prefix and an ellipsis like xoxb-...; if you meant the marker itself, describe it in words",
			strings.TrimSpace(write.ID), execution.RedactedMarker, strings.Join(found, "; ")))
	}
	return errors.Join(problems...)
}

// refuseCopies refuses a block that writes one document twice: both copies
// would be the same next revision of it, and only one could ever be confirmed.
// A new revision of a document already waiting is not a copy: it replaces the
// waiting revision or waits behind its run (placeRevision).
func (s *Session) refuseCopies(writes []artifact.Write) error {
	inBlock := map[string]bool{}
	for _, write := range writes {
		id := strings.TrimSpace(write.ID)
		if inBlock[id] {
			return fmt.Errorf("document %s is written twice in one block, and both copies would record the same revision of it; neither is recorded, and it is written once", id)
		}
		inBlock[id] = true
	}
	return nil
}

// checkDocument holds a written document to the coined-words and link rules
// the run landing it would hold it to, so a role learns of a word or a link
// those checks refuse in the turn it wrote it rather than a run later; see
// internal/documentcheck. Only a finding refuses the document. A check that
// could not be run lets it through with a notice, because the run landing it
// still runs every check and refusing for want of one would stop a role
// writing anything at all.
//
// A document held until a work item closes is not refused for a link: it may
// link to what that item lands, which is what holding it is for. Each such link
// is kept for the answer to its write (heldLinksSaid), and its links are
// checked again against the target branch when the hold lifts
// (checkHeldLinks). A coined word still refuses it.
func (s *Session) checkDocument(write artifact.Write) error {
	refused := s.documentFindings(write)
	if refused == nil {
		return nil
	}
	if write.Hold == nil {
		return refused
	}
	others, links := refused.Split()
	if links != nil {
		if s.heldLinks == nil {
			s.heldLinks = map[string]*documentcheck.Refusal{}
		}
		s.heldLinks[strings.TrimSpace(write.ID)] = links
	}
	if others != nil {
		return others
	}
	return nil
}

// checkBeforeConfirming is the check confirmDocument repeats on a waiting
// document. A held document's links are left out of it: they were checked
// against the target branch when its hold lifted, and the checkout this reads
// may not have caught up with that branch.
func (s *Session) checkBeforeConfirming(write artifact.Write) *documentcheck.Refusal {
	refused := s.documentFindings(write)
	if refused != nil && write.Hold != nil {
		refused, _ = refused.Split()
	}
	return refused
}

// documentSet is the documents' loading of every document the checkout holds,
// which the tree check reads the confirmed document against
// (artifact.Store.Load).
type documentSet interface {
	Load() (artifact.Set, error)
}

// checkTreeBeforeConfirming holds the confirmed candidate to the document tree
// check as the checkout holds the other documents and Git its tracked files,
// and returns what the candidate's landing would newly break, or nil for
// nothing (documentcheck.CheckTree). Without it, a document whose text passed
// every check but whose header broke the tree — over its level's size, covering
// code its parent does not, or covering a file another part description covers
// — was found only by `make doccheck` in the run landing it. A check that could
// not be run is told as a notice and finds nothing, as documentFindings does.
func (s *Session) checkTreeBeforeConfirming(candidate artifact.ConfirmedDocument) *documentcheck.Refusal {
	if candidate.Artifact.Kind == artifact.KindInvariant {
		return nil
	}
	documents, ok := s.options.Documents.(documentSet)
	if !ok {
		return nil
	}
	root := s.options.Documents.Checkout()
	err := func() error {
		set, err := documents.Load()
		if err != nil {
			return err
		}
		// A checkout Git cannot read a commit in has no tracked files to tell,
		// so only the rule on two part descriptions covering one file goes
		// unchecked; the landing run still checks it.
		var tracked []string
		git := doccoverage.Git{Process: execution.OSProcessRunner{}, Directory: root}
		ctx := context.Background()
		if head, err := git.Head(ctx); err == nil {
			if tracked, err = git.TrackedFiles(ctx, head); err != nil {
				return err
			}
		}
		return documentcheck.CheckTree(root, set, tracked, candidate)
	}()
	var refused *documentcheck.Refusal
	if errors.As(err, &refused) {
		return refused
	}
	if err != nil {
		s.notice("the document %s could not be held to the document tree check before it was confirmed, and the run landing it will check it instead: %v",
			candidate.Artifact.ID, err)
	}
	return nil
}

// documentFindings is what the document checks find in a written document as
// the checkout holds the rest of the repository, or nil for nothing found. A
// check that could not be run is told as a notice and finds nothing.
func (s *Session) documentFindings(write artifact.Write) *documentcheck.Refusal {
	// A retire and a settle carry no text: the document's stays as it stands,
	// and what refuses either is CheckWrite's.
	if write.Action == artifact.WriteRetire || write.Action == artifact.WriteSettle {
		return nil
	}
	root := s.options.Documents.Checkout()
	documentPath, err := s.options.Documents.WritePath(write)
	if err == nil {
		err = s.checkText(documentPath, write, func(body string) error {
			return documentcheck.Check(root, documentPath, body)
		})
	}
	var refused *documentcheck.Refusal
	if errors.As(err, &refused) {
		return refused
	}
	if err != nil {
		s.notice("the document %s could not be checked for coined words and links before it was recorded, and the run landing it will check it instead: %v",
			strings.TrimSpace(write.ID), err)
	}
	return nil
}

// checkText runs check over the text a write leaves at documentPath: its body,
// trimmed as the store files it so a line named in a refusal is the line it
// lands on below the frontmatter, or for a section revision the whole document
// it leaves (checkSection).
func (s *Session) checkText(documentPath string, write artifact.Write, check func(body string) error) error {
	if strings.TrimSpace(write.Section) != "" {
		return s.checkSection(write, check)
	}
	return check(strings.TrimSpace(write.Body))
}

// heldLinksSaid is what the answer to a held document's write says of the links
// the check at writing found leading nowhere: each one and its line, and that
// they are checked again against the target branch when the document is sent.
func (s *Session) heldLinksSaid(record *writeRecord) string {
	id := strings.TrimSpace(record.pending.Write.ID)
	links := s.heldLinks[id]
	delete(s.heldLinks, id)
	if links == nil || record.pending.Write.Hold == nil {
		return ""
	}
	var said strings.Builder
	fmt.Fprintf(&said, "Document %s (%s) is held until %s closes, and these links in it do not lead anywhere in the repository as it stands; lines are counted in the body you wrote:", record.pending.ID, id, strings.TrimSpace(record.pending.Write.Hold.UntilClosed))
	for _, problem := range links.Problems {
		fmt.Fprintf(&said, "\n- line %d: %s", problem.Line, problem.Reason)
	}
	said.WriteString("\nThey do not refuse it, because a held document may link to what that item lands. Its links are checked again against the target branch when the hold lifts, before it is sent, and a link that still leads nowhere then hands it back to you. Mend now any of these that is a mistake rather than something the item will make.\n")
	return said.String()
}

// checkSection checks a section revision as the whole document it leaves, so a
// link from the new text to a heading elsewhere in the document resolves. Only
// what the new text holds refuses it, numbered by the lines of that text as the
// role wrote it, trimmed: the rest of the document is not the role's to answer
// for in this revision, and the run landing it judges the whole file anyway.
func (s *Session) checkSection(write artifact.Write, check func(document string) error) error {
	document, start, err := s.options.Documents.SectionDocument(write)
	if err != nil {
		return err
	}
	err = check(document)
	var refused *documentcheck.Refusal
	if !errors.As(err, &refused) {
		return err
	}
	end := start + strings.Count(strings.TrimSpace(write.Body), "\n")
	var own []documentcheck.Problem
	for _, problem := range refused.Problems {
		if problem.Line >= start && problem.Line <= end {
			problem.Line -= start - 1
			own = append(own, problem)
		}
	}
	if len(own) == 0 {
		return nil
	}
	return &documentcheck.Refusal{Path: refused.Path, Problems: own}
}

// releaseCopies settles every waiting revision a newer one of the same
// document has replaced, where a conversation kept both from before a new
// revision replaced the one waiting (placeRevision). Every revision whose
// publication has started is kept, because a run may be carrying it, and so is
// the latest of the rest, which waits behind it; any earlier one that has not
// started is released. A released copy's text stays in the conversation's
// account, where it was saved when it was written, and the owning role is told
// which revision was kept.
func (s *Session) releaseCopies() error {
	latest := map[string]*writeRecord{}
	for _, record := range s.writes {
		id := strings.TrimSpace(record.pending.Write.ID)
		if !record.decided && id != "" && record.pending.Publication == nil {
			latest[id] = record
		}
	}
	var told strings.Builder
	for _, record := range s.writes {
		id := strings.TrimSpace(record.pending.Write.ID)
		if record.decided || id == "" || latest[id] == record || record.pending.Publication != nil {
			continue
		}
		record.decided = true
		fmt.Fprintf(&told, "Document %s (%s) was an earlier revision of %s, and the newer revision %s replaces it, so its place for waiting documents is given back. %s goes on as it stands.\n",
			record.pending.ID, id, id, latest[id].pending.ID, latest[id].pending.ID)
	}
	if told.Len() == 0 {
		return nil
	}
	return s.carryResults(told.String())
}

// renderDocumentRefusal names what was refused and what is still waiting.
// It grants no confirmation and leaves every pending document untouched.
func (s *Session) renderDocumentRefusal(problem error) string {
	var out strings.Builder
	fmt.Fprintf(&out, "# Document submission refused\n\n%s\n\nNothing in the document block was recorded. Other actions in the reply continue.\n", problem)
	for _, pending := range s.Writes() {
		fmt.Fprintf(&out, "- %s: %s (%s)\n", pending.ID, pending.Write.Title, pending.Write.ID)
	}
	return out.String() + "\n"
}

// recordWrites gives each document an identity within the conversation and makes
// it durable before the operator is asked about it. A document that lived only
// in the process that wrote it was undecidable the moment that process exited,
// which for a single message is immediately — and the operator's approval then
// arrived at a conversation that had never heard of what they were approving,
// which is the failure that put the transcription back in a person's hands.
func (s *Session) recordWritesWithoutToolAudit(writes []artifact.Write) ([]PendingWrite, error) {
	pending := make([]PendingWrite, 0, len(writes))
	now := s.options.clock().Now().UTC()
	var answers strings.Builder
	var answered []*writeRecord
	for index, write := range writes {
		// A settle joined to a waiting revision keeps the time that revision's
		// edits were made (joinSettles).
		if write.MadeAt.IsZero() {
			write.MadeAt = now
		}
		record := &writeRecord{unanswered: true, pending: PendingWrite{
			ID:             unusedID("document-", s.state.Turns, index+1, s.holdsWrite),
			ConversationID: s.state.ConversationID,
			Turn:           s.state.Turns,
			WrittenAt:      now,
			Write:          write,
			Covering:       s.epicCovering[strings.TrimSpace(write.ID)],
			ForPerson:      s.forPersonsCommand(write),
			ForChildLinks:  s.epicChildLinks[strings.TrimSpace(write.ID)],
		}}
		if (write.Action == artifact.WriteRevise || write.Action == artifact.WriteSettle) && s.options.Documents != nil {
			// A path the store cannot name is left out: the record still names the
			// document by identifier, and the confirmed copy gives the path later.
			if path, err := s.options.Documents.WritePath(write); err == nil {
				record.pending.RevisedPath = path
			}
			if kinds, ok := s.options.Documents.(documentKinds); ok {
				if kind, found := kinds.KindOf(write.ID); found {
					record.pending.DocumentKind = string(kind)
				}
			}
		}
		// What the new revision frees is settled first, so the revision it
		// replaces is never sent beside it.
		place := s.placeRevision(write)
		settled, err := s.takePlace(&place, record.pending.ID)
		if err != nil {
			return pending, err
		}
		record.pending.ReturnedFindings = s.returnedFindings(strings.TrimSpace(write.ID))
		record.pending.ReturnedRuns = s.returnedRuns(strings.TrimSpace(write.ID))
		// A document written while every waiting place is taken is kept until one
		// is settled, rather than refused (refuseWriteCount): one already waiting
		// under this identifier holds its place for it.
		if write.Hold == nil && !s.documentWaiting(strings.TrimSpace(write.ID)) && !s.roomFor(s.epicInside[strings.TrimSpace(write.ID)]) {
			record.pending.WaitsForRoom = true
		}
		if err := s.emit(execution.EventDocumentDrafted, record.pending); err != nil {
			return pending, fmt.Errorf("record a written document: %w", err)
		}
		s.state.HandedBack = s.forgetHandedBack(strings.TrimSpace(write.ID))
		s.writes = append(s.writes, record)
		pending = append(pending, record.pending)
		answers.WriteString(s.answerWrite(record, settled, place))
		answers.WriteString(s.heldLinksSaid(record))
		answers.WriteString(s.joinedSettles[strings.TrimSpace(write.ID)])
		answers.WriteString(coveringNotice(record.pending))
		answers.WriteString(childLinksNotice(record.pending))
		answered = append(answered, record)
	}
	if len(pending) == 0 {
		return pending, nil
	}
	// The write is saved as owed an answer before the answer is given, so a
	// process that stops between the two leaves a write the next one reports
	// (answerUnanswered) rather than one nobody knows was never answered.
	if err := s.record(); err != nil {
		return pending, err
	}
	for _, record := range answered {
		record.unanswered = false
	}
	return pending, s.carryResults(answers.String())
}

// documentWaiting reports whether a revision of the document already holds a
// waiting place.
func (s *Session) documentWaiting(artifactID string) bool {
	for _, record := range s.writes {
		if !record.decided && !record.heldApart() && strings.TrimSpace(record.pending.Write.ID) == artifactID {
			return true
		}
	}
	return false
}

// ApproveWrite carries out the operator's approval of a document, under the
// authority of the role that wrote it, and records their approval in the
// document itself. Wherever a reviewed run can land the document, the approved
// document is handed to one (approvedDocumentRoute); otherwise it is written
// into the checkout as follows.
//
// The order is what makes the record honest. The approval is emitted before
// anything is written, so a write that failed still shows the operator decided;
// the document is then written through the store, which judges the role's
// ownership again against the document it is actually changing; and the approval
// in the frontmatter is recorded last, against the revision that write produced,
// because until the revision exists there is nothing for it to name.
func (s *Session) ApproveWrite(writeID string) (WriteOutcome, error) {
	record, err := s.awaitingWriteDecision(writeID)
	if err != nil {
		return WriteOutcome{}, err
	}
	write := record.pending.Write
	outcome := WriteOutcome{WriteID: record.pending.ID, Artifact: strings.TrimSpace(write.ID), Approved: true, Settled: write.Action == artifact.WriteSettle}
	if s.options.Documents == nil {
		outcome.Problem = "no artifact store is configured; the document cannot be written"
		outcome.Undecided = true
		return outcome, errors.New(outcome.Problem)
	}
	if err := s.emit(execution.EventDocumentApproved, record.pending.recordedSummary()); err != nil {
		return outcome, fmt.Errorf("record document approval: %w", err)
	}
	now := s.options.clock().Now()
	if preparer, lands := s.approvedDocumentRoute(); lands {
		return s.approveForPublication(record, preparer, outcome, now)
	}
	var written artifact.Artifact
	wroteInvariant := false
	if recorder, ok := s.options.Documents.(invariantRecorder); ok {
		written, wroteInvariant, err = recorder.RecordInvariant(s.state.Role, write, now)
	}
	switch {
	case wroteInvariant:
	case write.Action == artifact.WriteCreate:
		written, err = s.options.Documents.Create(s.state.Role, write.Draft(), now)
	case write.Action == artifact.WriteRetire:
		retirer, ok := s.options.Documents.(documentRetirer)
		if !ok {
			err = errors.New("this conversation's documents cannot retire one into the history folder")
			break
		}
		written, err = retirer.Retire(s.state.Role, strings.TrimSpace(write.ID), strings.TrimSpace(write.Reason), now)
	case write.Action == artifact.WriteSettle:
		settler, ok := s.options.Documents.(documentSettler)
		if !ok {
			err = errors.New("this conversation's documents cannot settle an open edit")
			break
		}
		written, err = settler.Settle(s.state.Role, strings.TrimSpace(write.ID), write.Settle, strings.TrimSpace(write.Reason), now)
	default:
		written, err = s.options.Documents.Amend(s.state.Role, strings.TrimSpace(write.ID), write.Amendment(), now)
	}
	if err != nil {
		return s.unwrittenApproval(record, outcome, err)
	}
	record.decided = true
	s.documentEnded(record)
	s.noteHandStep(intervention.KindApprove, nil, "", written.ID,
		fmt.Sprintf("approved document %s, which wrote %s", record.pending.ID, written.ID))
	outcome.Path = written.Path
	outcome.PendingCommit = s.options.Documents.PendingCommit(written.Path)
	s.notice("the operator approved document %s, and the harness wrote %s to %s under the %s's authority",
		record.pending.ID, written.ID, written.Path, s.state.Role)
	if err := s.emit(execution.EventDocumentWritten, map[string]any{
		"write_id": record.pending.ID,
		"turn":     record.pending.Turn,
		"artifact": written.ID,
		"kind":     string(written.Kind),
		"path":     written.Path,
		"action":   string(write.Action),
	}); err != nil {
		return outcome, fmt.Errorf("record written document %s: %w", written.ID, err)
	}
	// An invariant's file has no place for an approval (see the artifact
	// package's invariantwrite.go), so the operator's is the one this
	// conversation's record already holds. Nor does a settle take one: it
	// changed no text, and an approval recorded there would read as one of the
	// text (artifact.ConfirmedDocument.Settle).
	if wroteInvariant || write.Action == artifact.WriteSettle {
		return outcome, nil
	}
	// The operator's approval goes into the document's own frontmatter, against
	// the revision this write just recorded. It is the last step because it is the
	// only one that needs the revision to exist, and it is a separate failure
	// because a document in the repository saying nobody approved it is a
	// different thing to be told than a document that was never written.
	approved, err := s.options.Documents.Approve(written.ID, s.approvalReason(record.pending), now)
	if err != nil {
		outcome.Problem = fmt.Sprintf("your approval could not be recorded in the document: %v", err)
		return outcome, fmt.Errorf("record the operator's approval of %s: %w", written.ID, err)
	}
	outcome.Approval = true
	outcome.Path = approved.Path
	return outcome, nil
}

// unwrittenApproval is an approval the store would not carry out, said back.
//
// An ownership refusal is the store answering about the document rather than
// failing at it, and the answer will be the same however often it is asked. So
// it decides the write rather than parking it: a document left waiting on an
// approval that can never succeed would hold a pending slot the role needs for a
// document it may actually write, and it would tell the operator to try again at
// something that will never work. The action layer refuses this before the
// operator is ever asked; this is what happens if the document changed hands
// between the two.
//
// Anything else is the store failing rather than answering, so nothing was
// written and the document is still awaiting a decision: approving it again
// asks for the same document rather than losing it to a store that refused this
// once.
func (s *Session) unwrittenApproval(record *writeRecord, outcome WriteOutcome, err error) (WriteOutcome, error) {
	id := strings.TrimSpace(record.pending.Write.ID)
	outcome.Problem = err.Error()
	if errors.Is(err, artifact.ErrUnauthorized) {
		record.decided = true
		s.documentEnded(record)
		s.notice("the operator approved document %s, and the harness refused it: %v", record.pending.ID, err)
		s.noteHandStep(intervention.KindApprove, nil, "", id,
			fmt.Sprintf("approved document %s, which the harness then refused to write", record.pending.ID))
		return outcome, fmt.Errorf("write document %s: %w", id, err)
	}
	outcome.Undecided = true
	return outcome, fmt.Errorf("write document %s: %w", id, err)
}

// invariantRecorder is the part of the store that writes an invariant into the
// checkout, in its own directory's form, and reports whether the write was one.
type invariantRecorder interface {
	RecordInvariant(domain.AgentRole, artifact.Write, time.Time) (artifact.Artifact, bool, error)
}

// approvalPreparer is the part of the store that renders an approved document
// for a reviewed run rather than writing it into the checkout.
type approvalPreparer interface {
	PrepareApproval(domain.AgentRole, artifact.Write, string, time.Time) (artifact.ConfirmedDocument, error)
}

// approvedDocumentLander is the part of the publisher that says whether a
// document the operator approves can land through a reviewed run in the
// project's own repository.
type approvedDocumentLander interface {
	LandsApprovedDocuments() bool
}

// approvedDocumentRoute reports whether a document the operator approves is
// published through a reviewed run, and the store that renders it if so.
//
// That is the route wherever a run can carry it: the operator's approval decides
// the document, and the run is how it reaches the target branch with its own
// checks, an independent review, and the protected merge, exactly as a document
// the harness confirms does — or, where the project does not integrate
// automatically, how it reaches a branch the operator merges, as every change
// there is. Writing it into the checkout instead left a change nobody committed,
// which every run over that checkout refuses to start over. The write into the
// working tree is kept only where no run can carry a document: a project with no
// independent reviewer configured, and one that keeps its intent in a companion
// intent repository, which no run starts from.
func (s *Session) approvedDocumentRoute() (approvalPreparer, bool) {
	preparer, ok := s.options.Documents.(approvalPreparer)
	if !ok {
		return nil, false
	}
	lander, ok := s.options.DocumentPublisher.(approvedDocumentLander)
	if !ok || !lander.LandsApprovedDocuments() {
		return nil, false
	}
	return preparer, true
}

// approveForPublication records the operator's approval in the document the
// role wrote and hands it to a reviewed run, writing nothing into the checkout.
// The approval is recorded against the revision the document will carry, so the
// file the run lands is the one the operator approved, approval included. The
// run starts at the next publication of this conversation's documents, which
// whoever took the decision asks for straight after (PublishApproved).
func (s *Session) approveForPublication(record *writeRecord, preparer approvalPreparer, outcome WriteOutcome, now time.Time) (WriteOutcome, error) {
	candidate, err := preparer.PrepareApproval(s.state.Role, record.pending.Write, s.approvalReason(record.pending), now)
	if err != nil {
		return s.unwrittenApproval(record, outcome, err)
	}
	record.pending.Publication = s.publicationFor(record, candidate)
	if err := s.record(); err != nil {
		record.pending.Publication = nil
		outcome.Undecided = true
		outcome.Problem = err.Error()
		return outcome, err
	}
	runID := record.pending.Publication.RunID()
	s.noteHandStep(intervention.KindApprove, nil, "", candidate.Artifact.ID,
		fmt.Sprintf("approved document %s, which is published through reviewed run %s", record.pending.ID, runID))
	s.notice("the operator approved document %s, and the harness is publishing %s through reviewed run %s with its own checks and an independent review; nothing was written to the checkout",
		record.pending.ID, candidate.Artifact.ID, runID)
	outcome.Path = candidate.Artifact.Path
	outcome.Approval = !outcome.Settled
	outcome.Publishing = fmt.Sprintf("it is not written to your checkout and nothing is yours to commit: run %s takes it through its own checks and an independent review to the target branch, by the protected merge through its pull request, or where this project's integration is not automatic by your merge, as for every change. Until it merges, yoyo status shows the run, and the %s is told how it goes.",
		runID, RoleTitle(s.state.Role))
	return outcome, nil
}

// PublishApproved publishes this conversation's documents straight after the
// operator approved one, and returns what their runs came to in the words the
// owning role is told, so the operator who approved it reads the same account.
func (s *Session) PublishApproved(ctx context.Context) (string, error) {
	var told strings.Builder
	s.told = &told
	defer func() { s.told = nil }()
	err := s.PublishDocuments(ctx)
	return told.String(), err
}

// approvalReason says how the approval was given, which is what the record in
// the document has to carry: an approval nobody can trace back to how a person
// gave it is a claim the harness made on their behalf.
func (s *Session) approvalReason(pending PendingWrite) string {
	return fmt.Sprintf("approved by the operator in conversation %s, turn %d, for the document the %s wrote there (%s)",
		pending.ConversationID, pending.Turn, s.state.Role, pending.ID)
}

// DeclineWrite records that the operator turned a document down. Nothing is
// written, and the document stays in the conversation's record: what was drafted
// and that it was refused are both evidence, and neither is dropped for being
// unwelcome.
func (s *Session) DeclineWrite(writeID, reason string) error {
	record, err := s.awaitingWriteDecision(writeID)
	if err != nil {
		return err
	}
	trimmed := declineReason(reason)
	if len(trimmed) > MaxOperatorMessageBytes {
		return fmt.Errorf("rejection reason is %d bytes, limit is %d", len(trimmed), MaxOperatorMessageBytes)
	}
	summary := record.pending.recordedSummary()
	summary["reason"] = trimmed
	if err := s.emit(execution.EventDocumentDeclined, summary); err != nil {
		return fmt.Errorf("record document rejection: %w", err)
	}
	record.decided = true
	s.documentEnded(record)
	s.notice("the operator declined document %s (%s), because: %s",
		record.pending.ID, strings.TrimSpace(record.pending.Write.ID), trimmed)
	s.noteHandStep(intervention.KindDecline, nil, "", strings.TrimSpace(record.pending.Write.ID),
		fmt.Sprintf("declined document %s", record.pending.ID))
	// A decline of a question is its answer, so it is carried whole beside what
	// the role has not been told, rather than in a notice cut to one line.
	if asked := record.pending.Write.Impact.Asked(); asked != nil {
		told := fmt.Sprintf("# The operator's answer to document %s\n\nYour revision of %s asked the operator a question, and the operator declined it, so nothing of it was recorded and it is yours again.\n\nQuestion:\n%s\nThe operator's reason:\n%s\n",
			record.pending.ID, strings.TrimSpace(record.pending.Write.ID), verbatim(asked.Asks), verbatim(trimmed))
		if err := s.carryResults(told); err != nil {
			return fmt.Errorf("carry the answer to document %s to the %s: %w", record.pending.ID, RoleTitle(s.state.Role), err)
		}
	}
	return nil
}

func (s *Session) awaitingWriteDecision(writeID string) (*writeRecord, error) {
	trimmed := strings.TrimSpace(writeID)
	for _, record := range s.writes {
		if record.pending.ID != trimmed {
			continue
		}
		if record.decided {
			return nil, fmt.Errorf("document %s has already been decided", trimmed)
		}
		if record.pending.Publication != nil {
			return nil, fmt.Errorf("document %s was already confirmed, under policy or as a change the Lead Product Manager approved, and is waiting for its reviewed run; if it has landed by another route, record that with /landed %s <commit>, and to stop offering it use /drop %s <reason>", trimmed, trimmed, trimmed)
		}
		if record.pending.ReturnsHold != nil {
			return nil, fmt.Errorf("document %s is held for the development manager after %d returned runs of it, so it is not awaiting the operator's decision", trimmed, runstate.MaxDocumentReturns)
		}
		return record, nil
	}
	return nil, fmt.Errorf("no document %q is awaiting a decision in this conversation", writeID)
}

// DecideWrites applies one operator answer to the documents this conversation is
// still waiting on, and reports whether the answer was a decision at all.
//
// It is deliberately stricter than the proposal grammar it borrows its verbs
// from: an answer decides a document only when it names one. A bare "y" sent as
// a message names nothing, and a message is not an answer to a question that was
// just asked — it may be hours and several messages after the document was
// written. Reading loose prose as an approval would file a document into the
// repository that nobody meant to approve, which is the one failure this whole
// path exists to prevent.
func (s *Session) DecideWrites(answer string) ([]WriteOutcome, bool, error) {
	trimmed := strings.TrimSpace(answer)
	if len(trimmed) > MaxOperatorMessageBytes {
		return nil, false, nil
	}
	verb, rest := nextWord(trimmed)
	approve := matches(verb, approveWords)
	decline := matches(verb, declineWords)
	if !approve && !decline {
		return nil, false, nil
	}
	named, names := namesAWrite(rest)
	if !names {
		return nil, false, nil
	}
	record, err := s.awaitingWriteDecision(named)
	if err != nil {
		return nil, true, fmt.Errorf("%w. Nothing was decided, and nothing was said to the %s", err, RoleTitle(s.state.Role))
	}
	outcome, err := s.decideWrite(decision{
		proposalID: record.pending.ID,
		approve:    approve,
		reason:     strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(rest), named)),
	})
	saved := s.record()
	if err != nil {
		return []WriteOutcome{outcome}, true, errors.Join(err, saved)
	}
	return []WriteOutcome{outcome}, true, saved
}

// ShownWrite is a waiting document as a surface showed it to the operator: the
// conversation it was written in, its write number, and the digest of the text
// shown (runstate.PendingWrite.ShownDigest). Write numbers are unique only
// among the documents one conversation holds, so the number alone can name a
// different document once the conversation has been replaced.
type ShownWrite struct {
	ConversationID string
	WriteID        string
	Digest         string
}

// ErrShownWriteChanged is a decision refused because the document waiting
// under the write number it names is not the one the operator was shown.
var ErrShownWriteChanged = errors.New("the document waiting now is not the one you were shown")

// DecideShownWrite approves or declines the document the operator was shown,
// and only that one. The caller holds the conversation, so the write checked
// here is the write decided. It refuses, writing nothing and sending nothing
// for publication, where the document was written in neither this conversation
// nor one it took the document over from, or the document waiting under that number differs from the text
// shown. It reports false where no document waits under that number at all.
func (s *Session) DecideShownWrite(shown ShownWrite, approve bool, reason string) (WriteOutcome, bool, error) {
	look := "Nothing was decided and nothing was written; look at the waiting document again before deciding it"
	conversation := strings.TrimSpace(shown.ConversationID)
	writtenThere := func(r *writeRecord) bool {
		return r.pending.ID == strings.TrimSpace(shown.WriteID) && r.pending.ConversationID == conversation
	}
	// A document taken over is still named by the conversation it was written in.
	if conversation != s.state.ConversationID && !slices.ContainsFunc(s.writes, writtenThere) {
		return WriteOutcome{WriteID: shown.WriteID}, true, fmt.Errorf("%w: it was written in conversation %s, and the %s's conversation is now %s. %s",
			ErrShownWriteChanged, conversation, RoleTitle(s.state.Role), s.state.ConversationID, look)
	}
	record, err := s.awaitingWriteDecision(shown.WriteID)
	if err != nil {
		return WriteOutcome{WriteID: shown.WriteID}, false, err
	}
	if !writtenThere(record) {
		return WriteOutcome{WriteID: shown.WriteID}, false, fmt.Errorf("no document %q written in conversation %s is awaiting a decision", shown.WriteID, conversation)
	}
	if digest := record.pending.recorded().ShownDigest(); digest != strings.TrimSpace(shown.Digest) {
		return WriteOutcome{WriteID: record.pending.ID, Artifact: strings.TrimSpace(record.pending.Write.ID)}, true,
			fmt.Errorf("%w: document %s in this conversation now reads differently from the text you were shown. %s", ErrShownWriteChanged, record.pending.ID, look)
	}
	outcome, err := s.decideWrite(decision{proposalID: record.pending.ID, approve: approve, reason: reason})
	saved := s.record()
	if err != nil {
		return outcome, true, errors.Join(err, saved)
	}
	return outcome, true, saved
}

// namesAWrite reports the pending write an answer names, if it names one. The
// identifier is the whole of the rule: a card number would be a position in a
// listing that is no longer on the screen, and "no" on its own is somebody
// talking.
func namesAWrite(text string) (string, bool) {
	for _, word := range strings.Fields(text) {
		for _, part := range splitSelectors(word) {
			if strings.HasPrefix(part, "document-") && len(part) > len("document-") {
				return part, true
			}
		}
	}
	return "", false
}

// decideWrite carries out one decision and says what became of it. It is the one
// place a document is written or turned down, whether the operator answered a
// prompt inside a conversation or sent the decision as a single message.
func (s *Session) decideWrite(made decision) (WriteOutcome, error) {
	if !made.approve {
		outcome := WriteOutcome{WriteID: made.proposalID, Reason: declineReason(made.reason)}
		if record, err := s.awaitingWriteDecision(made.proposalID); err == nil {
			outcome.Artifact = strings.TrimSpace(record.pending.Write.ID)
		}
		if err := s.DeclineWrite(made.proposalID, made.reason); err != nil {
			return outcome, err
		}
		return outcome, nil
	}
	return s.ApproveWrite(made.proposalID)
}

// decideWrites puts the documents this conversation is waiting on to the
// operator, one at a time and in order, each as its own question naming the
// document and what deciding it unblocks (askone.go). They are asked one at a
// time deliberately: a document is read before it is approved, and a batch
// prompt is an invitation to approve what was not read.
//
// An answer decides the one document it was asked about. One the harness does
// not recognise, or an empty one, leaves it waiting and declines nothing; a
// question about it goes to the role that wrote it, and that document and every
// one after it are put again once the role has answered.
func (s *Session) decideWrites(ctx context.Context, writes []PendingWrite, screen console.Console) error {
	var waiting []PendingWrite
	for _, pending := range writes {
		if !s.isWriteDecided(pending.ID) {
			waiting = append(waiting, pending)
		}
	}
	if len(waiting) == 0 {
		return nil
	}
	// Where the operator has just chosen to ask about a proposal, that question is
	// said first and these wait for its answer, so nothing else is put to them in
	// between.
	if s.followUp != "" {
		for _, pending := range waiting {
			s.leaveWaiting(pending.ID)
		}
		return nil
	}
	// Everything below writes to the console as an ordinary writer: on a terminal
	// that puts it above the composing region, and anywhere else it is the stream
	// it always was.
	var out io.Writer = screen
	if s.leaveForTheMove(out) {
		return nil
	}
	role := RoleTitle(s.state.Role)
	publishing := false
	// An approved document's reviewed run starts as soon as the asking stops
	// rather than at whatever the operator says next, and what it came to is said
	// to them as well as to the owning role.
	publish := func() error {
		if !publishing {
			return nil
		}
		published, err := s.PublishApproved(ctx)
		if published != "" {
			fmt.Fprintln(out, published)
		}
		return err
	}
	fmt.Fprint(out, s.theme.Proposal(fmt.Sprintf(
		"The %s wrote %d document(s), asked one at a time. Nothing is written to the repository unless you approve it.\n\n",
		role, len(waiting))))
	for index, pending := range waiting {
		delete(s.putAgain, pending.ID)
		fmt.Fprint(out, s.theme.Proposal(pending.Render(s.theme)))
		fmt.Fprintln(out)
		fmt.Fprintln(out, writeUnblocks(pending))
		line, err := s.ask(ctx, screen, writeDecisionPrompt(pending, index+1, len(waiting), role))
		if errors.Is(err, io.EOF) {
			fmt.Fprintln(out, "input ended before you decided; nothing more was written or declined.")
			return publish()
		}
		if err != nil {
			return fmt.Errorf("read document decision: %w", err)
		}
		// The move may have begun while the prompt waited for its answer. A
		// document approved before it is published after it (putWaiting).
		if s.leaveForTheMove(out) {
			return nil
		}
		answer := readOneAnswer(line)
		switch answer.kind {
		case answerAsk:
			for _, later := range waiting[index:] {
				s.leaveWaiting(later.ID)
			}
			s.followUp = followUpMessage(pending.ID, pending.Write.Describe(), answer.words)
			fmt.Fprint(out, askedFirst(pending.ID, role, len(waiting)-index-1))
			return publish()
		case answerUndecided:
			s.leaveWaiting(pending.ID)
			fmt.Fprint(out, leftWaiting(pending.ID, answer))
			continue
		}
		made := decision{proposalID: pending.ID, approve: answer.kind == answerApprove, reason: answer.words}
		outcome, err := s.decideWrite(made)
		saved := s.record()
		// A store that would not write the document is reported and the
		// conversation carries on, whether it refused permanently or failed once.
		// What ends a conversation is the other kind of error — a decision the
		// harness could not record at all — because after that nothing it says
		// about what is decided can be trusted.
		if err != nil && outcome.Problem == "" {
			return errors.Join(err, saved)
		}
		if saved != nil {
			return saved
		}
		fmt.Fprint(out, outcome.Render())
		fmt.Fprintln(out)
		publishing = publishing || outcome.Publishing != ""
	}
	return publish()
}

func (s *Session) isWriteDecided(writeID string) bool {
	for _, record := range s.writes {
		if record.pending.ID == writeID {
			return record.decided
		}
	}
	return true
}

// writeDecisionPrompt is what the operator decides one document under. It names
// what would happen to the repository rather than asking a bare yes: this is the
// one prompt in a conversation whose answer changes a file.
func writeDecisionPrompt(pending PendingWrite, position, count int, role string) string {
	return oneQuestionPrompt(pending.Write.Describe(), position, count, role)
}

// Render describes one written document as the operator decides on it: what
// would be done, and the document itself, because a document approved unread is
// the transcription problem with an extra step.
func (p PendingWrite) Render(theme console.Theme) string {
	heading := fmt.Sprintf("document %s · %s", p.ID, p.Write.Describe())
	return theme.Card(heading, strings.Join(p.body(), "\n"))
}

// body is what the card says about one document: what it supports, why it is
// being recorded, and the document itself.
func (p PendingWrite) body() []string {
	lines := []string{}
	if title := strings.TrimSpace(p.Write.Title); title != "" {
		lines = append(lines, "title: "+title)
	}
	if len(p.Write.Supports) > 0 {
		lines = append(lines, "supports: "+strings.Join(p.Write.Supports, ", "))
	}
	if len(p.Write.EstablishedBy) > 0 {
		lines = append(lines, "established by: "+strings.Join(p.Write.EstablishedBy, ", "))
	}
	if p.Write.Scope != nil {
		scope := "the whole repository"
		if len(*p.Write.Scope) > 0 {
			scope = strings.Join(*p.Write.Scope, ", ")
		}
		lines = append(lines, "scope: "+scope)
	}
	for _, entry := range p.Write.Outcomes {
		lines = append(lines, "passage "+entry.Passage+": "+outcomeSaid(entry.Outcome, entry.Names))
	}
	for _, edit := range p.Write.Settle {
		lines = append(lines, fmt.Sprintf("open edit of %s in revision %d: %s", edit.Passage, edit.Revision, outcomeSaid(edit.Outcome, edit.Names)))
	}
	for _, change := range p.Write.Evidence {
		lines = append(lines, evidenceSaid(change))
	}
	if asked := p.Write.Impact.Asked(); asked != nil {
		lines = append(lines, "asks you: "+asked.Asks, "yours because: "+asked.Reason.Says(), "answering unblocks: "+asked.Unblocks)
	}
	lines = append(lines, "because: "+strings.TrimSpace(p.Write.Reason), "", strings.TrimSpace(p.Write.Body))
	return lines
}

// recordedSummary is what the conversation's event log keeps about a document
// besides the document itself. The prose is deliberately not repeated into every
// event: it is in the record once, where the write is, and an event log that
// carried a whole Markdown file three times over would be one nobody can read.
func (p PendingWrite) recordedSummary() map[string]any {
	return map[string]any{
		"write_id":  p.ID,
		"turn":      p.Turn,
		"action":    string(p.Write.Action),
		"artifact":  strings.TrimSpace(p.Write.ID),
		"kind":      string(p.Write.Kind),
		"title":     strings.TrimSpace(p.Write.Title),
		"directory": strings.TrimSpace(p.Write.Directory),
		"reason":    strings.TrimSpace(p.Write.Reason),
		"bytes":     len(strings.TrimSpace(p.Write.Body)),
		// Said apart from the size, because a section's few bytes and a whole
		// document's look alike in a byte count.
		"section": strings.TrimSpace(p.Write.Section),
	}
}

// recorded is the write as the durable conversation keeps it, so a later process
// can put it back on the table. Everything the write would do is carried,
// including the document, because a document approved in a later process has to
// be the one the operator was shown in an earlier one.
func (p PendingWrite) recorded() runstate.PendingWrite {
	var madeAt time.Time
	if !p.Write.MadeAt.Equal(p.WrittenAt) {
		madeAt = p.Write.MadeAt
	}
	return runstate.PendingWrite{
		MadeAt:        madeAt,
		Publication:   p.Publication,
		Intent:        string(p.Write.Intent),
		ID:            p.ID,
		Turn:          p.Turn,
		WrittenAt:     p.WrittenAt,
		Action:        string(p.Write.Action),
		Artifact:      strings.TrimSpace(p.Write.ID),
		Kind:          string(p.Write.Kind),
		Title:         strings.TrimSpace(p.Write.Title),
		Supports:      p.Write.Supports,
		Covers:        p.Write.Covers,
		Built:         string(p.Write.Built),
		Parent:        strings.TrimSpace(p.Write.Parent),
		Directory:     strings.TrimSpace(p.Write.Directory),
		Body:          p.Write.Body,
		Section:       strings.TrimSpace(p.Write.Section),
		Reason:        strings.TrimSpace(p.Write.Reason),
		Answers:       p.Write.Answers,
		Hold:          p.Write.Hold,
		Covering:      p.Covering,
		ForPerson:     p.ForPerson,
		ForChildLinks: p.ForChildLinks,
		WaitsForRoom:  p.WaitsForRoom,
		// An invariant's own fields, carried so the invariant approved later is
		// the one written.
		EstablishedBy: p.Write.EstablishedBy,
		Scope:         p.Write.Scope,
		Carries:       p.Write.Carries,
		Passages:      p.Write.Passages,
		Outcomes:      p.Write.Outcomes,
		Settle:        p.Write.Settle,
		Impact:        p.Write.Impact,
		Evidence:      p.Write.Evidence,
		DocumentKind:  p.DocumentKind,
		WaitsBehind:   p.WaitsBehind,

		ReturnsHold:      p.ReturnsHold,
		ReturnedFindings: p.ReturnedFindings,
		ReturnedRuns:     p.ReturnedRuns,
		// Where a confirmed document waits for a person to put it.
		AwaitsPlacement: p.AwaitsPlacement,
		InMergeQueue:    p.InMergeQueue,
		OnEpicMode:      p.OnEpicMode,
	}.RecordRevisedPath(p.RevisedPath)
}

// restoredWrite is one recorded document put back on the table, in the
// conversation it was written in. It is the exact inverse of recorded: what the
// operator approves in a later process has to be the document they were shown in
// an earlier one, down to the reason it was being recorded.
func restoredWrite(conversationID string, recorded runstate.PendingWrite) PendingWrite {
	return PendingWrite{
		Publication:    recorded.Publication,
		ID:             recorded.ID,
		ConversationID: conversationID,
		Turn:           recorded.Turn,
		WrittenAt:      recorded.WrittenAt,
		RevisedPath:    revisedPath(recorded),
		DocumentKind:   recorded.DocumentKind,
		WaitsBehind:    recorded.WaitsBehind,
		WaitsForRoom:   recorded.WaitsForRoom,
		Covering:       recorded.Covering,
		ForPerson:      recorded.ForPerson,
		ForChildLinks:  recorded.ForChildLinks,

		ReturnsHold:      recorded.ReturnsHold,
		ReturnedFindings: recorded.ReturnedFindings,
		ReturnedRuns:     recorded.ReturnedRuns,
		// Where a confirmed document waits for a person to put it.
		AwaitsPlacement: recorded.AwaitsPlacement,
		InMergeQueue:    recorded.InMergeQueue,
		OnEpicMode:      recorded.OnEpicMode,
		Write: artifact.Write{
			Intent:    artifact.Intent(recorded.Intent),
			Action:    artifact.WriteAction(recorded.Action),
			ID:        recorded.Artifact,
			Kind:      artifact.Kind(recorded.Kind),
			Title:     recorded.Title,
			Supports:  recorded.Supports,
			Covers:    recorded.Covers,
			Built:     artifact.Built(recorded.Built),
			Parent:    recorded.Parent,
			Directory: recorded.Directory,
			Body:      recorded.Body,
			Section:   recorded.Section,
			Reason:    recorded.Reason,
			Answers:   recorded.Answers,
			Hold:      recorded.Hold,

			EstablishedBy: recorded.EstablishedBy,
			Scope:         recorded.Scope,
			Carries:       recorded.Carries,
			Passages:      recorded.Passages,
			Outcomes:      recorded.Outcomes,
			Settle:        recorded.Settle,
			Impact:        recorded.Impact,
			Evidence:      recorded.Evidence,
			MadeAt:        recorded.EditsMadeAt(),
		},
	}
}

// undecidedWrites is what a later process may still be asked to carry out. It is
// bounded where it is written as well as where documents are taken from a reply,
// because the two bounds answer different questions: a reply is refused for
// writing too many, and this keeps a record that grew some other way inside what
// a state file may hold. What the bound leaves out is handed back to its writer
// before the record is saved (handBackPastRecordBounds), never dropped unseen.
func (s *Session) undecidedWrites() []runstate.PendingWrite {
	pending, _ := s.recordableWrites()
	return pending
}

// recordableWrites sorts the undecided writes into what the saved record keeps
// and the records past its bounds.
func (s *Session) recordableWrites() ([]runstate.PendingWrite, []*writeRecord) {
	// Held documents are bounded apart from the rest, as refuseWriteCount
	// bounds them, and each count keeps its latest. The documents keep the
	// order they were written in, which is the order PublishDocuments goes
	// through them, so a waiting document settles before a held one behind it
	// asks for its room.
	var all []runstate.PendingWrite
	var records []*writeRecord
	held := 0
	for _, record := range s.writes {
		if record.decided {
			continue
		}
		recorded := s.recordedWrite(record.pending)
		recorded.Unanswered = record.unanswered
		if recorded.Held() {
			held++
		}
		all = append(all, recorded)
		records = append(records, record)
	}
	// Waiting documents are counted as documents, so the latest revisions of the
	// latest documents are kept: a document named among the newest
	// runstate.MaxRecordedWaitingDocuments keeps every revision it has waiting.
	// That is the record's own bound rather than the limit a new document is
	// held to, so a role over the limit, because the merge queue handed one back,
	// keeps every document it has (refuseWriteCount keeps it within the bound).
	keep := map[string]bool{}
	for i := len(all) - 1; i >= 0; i-- {
		if artifactID := all[i].Artifact; !all[i].Held() && len(keep) < runstate.MaxRecordedWaitingDocuments {
			keep[artifactID] = true
		}
	}
	pending := make([]runstate.PendingWrite, 0, len(all))
	var past []*writeRecord
	for index, recorded := range all {
		if recorded.Held() {
			if held > runstate.MaxHeldWrites {
				held--
				past = append(past, records[index])
				continue
			}
		} else if !keep[recorded.Artifact] {
			past = append(past, records[index])
			continue
		}
		pending = append(pending, recorded)
	}
	return pending, past
}

// handBackPastRecordBounds settles every undecided write the saved record has
// no room for, as handed back to its writer, and tells the writer why, before
// the record is saved without it. Left in memory and out of the record, such a
// write would be sent by this process if it lived and be gone without a word
// after a restart; settled here, it is listed among the writer's documents
// handed back, with its text, until a new revision replaces it. Its whole text
// is in the conversation's event log, from when it was written.
//
// It writes the notice into the record directly rather than through
// carryResults, which saves the record and so would come back here.
func (s *Session) handBackPastRecordBounds() {
	_, past := s.recordableWrites()
	for _, record := range past {
		bound, kind := runstate.MaxRecordedWaitingDocuments, "waiting documents"
		if record.pending.recorded().Held() {
			bound, kind = runstate.MaxHeldWrites, "documents held for sending or kept until there is room"
		}
		told := fmt.Sprintf("Document %s (%s), written at turn %d, is not sent and is handed back to you: this conversation's saved record keeps at most %d %s, the newest first, and this one is older than those, so it could not be kept to send later. Write document %s again if it is still wanted; its text is in your list of documents handed back.\n",
			record.pending.ID, strings.TrimSpace(record.pending.Write.ID), record.pending.Turn, bound, kind, strings.TrimSpace(record.pending.Write.ID))
		// A confirmed one may be waiting for a document landing; it is taken off
		// that wait, as a withdrawal takes it, so no run starts for what the
		// record no longer holds.
		if publication := record.pending.Publication; publication != nil {
			if withdrawer, ok := s.options.DocumentPublisher.(documentStandings); ok {
				if err := withdrawer.WithdrawDocument(*publication); err != nil {
					told += fmt.Sprintf("It could not be taken off the wait for its run (%v), so that run, if it starts, still decides whether it lands.\n", err)
				}
			}
		}
		record.decided = true
		s.keepHandedBack(record, runstate.DocumentDelivery{Detail: told})
		s.documentEnded(record)
		if s.told != nil {
			s.told.WriteString(told)
		}
		s.state.PendingTrackerResults = boundText(s.state.PendingTrackerResults+told, maxPendingResultBytes)
	}
}

// revisedPath is the file a recorded revision's document is read from, where the
// record keeps one.
func revisedPath(recorded runstate.PendingWrite) string {
	if revises := recorded.WithRelations().Revises; len(revises) == 1 {
		return revises[0].Path
	}
	return ""
}
