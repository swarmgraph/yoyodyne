package artifact

// The typed action an owning role writes one of its own documents with, and the
// gate that refuses one before anything reaches disk.
//
// A drafted document used to cross from a conversation to the repository by
// hand: fenced Markdown in a reply, an approval in prose, and then a person or
// an operator's agent transcribing the path, the frontmatter, the commit. The
// transcription is the seam, and it is where a governance error lives — the
// drafted content is right, and whatever places it invents a shape the store
// would have refused. Nothing about that step needs a human transcriber, and
// every part of it the harness does itself is a part that cannot be invented.
//
// So a document is emitted the way a proposed work item and a proposed
// amendment already are: as a typed action in a fenced block, carrying what the
// role decided and nothing about how it is stored. The harness does the rest —
// it refuses what the role may not write, generates the frontmatter, and
// records confirmation under the configured policy. Automatic confirmation
// opens a reviewed publication run; human confirmation retains the operator's
// write into the checkout. Both act under the owning role's authority.
//
// What this is not is a way past ownership. Every write goes through the same
// Authorize the rest of this package's mutations go through, so the action layer
// can only ever refuse earlier than the store would: a role that emits an action
// for a kind it does not own is refused here, and would be refused again by the
// store if it were not. A role that owns no document at all cannot use this
// mechanism, and a proposal to the owner remains its only move.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/fenced"
)

// WriteFence opens the one block a reply may write a document in. It is a
// distinct language tag rather than plain Markdown so a drafted document can
// never be confused with Markdown an agent happens to be discussing, and a
// distinct one from the proposal and amendment fences because it asks for
// something neither of those does: a change to the repository.
const WriteFence = "```yoyodyne-artifact"

// Bounds on one write. A reply carries one document because a document is what
// an operator reads before approving it, and two in one reply is a reply nobody
// reads to the end. The body is a whole document and is bounded well under the
// file limit the store enforces, so a document that decodes here is one that
// can also be written; the block is bounded a little above the body, which is
// the only part of it that is large.
//
// maxWritesPerReplyText is the same bound as the contract states it; a test
// keeps the number an agent is told equal to the one enforced here.
const (
	MaxWritesPerReply     = 1
	maxWritesPerReplyText = "one"
	MaxWriteBodyBytes     = 128 << 10
	MaxWriteBlockBytes    = 2*MaxWriteBodyBytes + (8 << 10)
)

// WriteAction is what one action does to a document: bring it into existence,
// replace what an existing one says, or retire it into the history folder.
// They are the three the store performs under an owning role's authority,
// named as the role thinks of them.
//
// Superseding a document in place is deliberately absent: a document that
// stopped applying is retired into the history folder, naming what replaces it
// in its reason (docs/designs/documents-pass.md, decision 13; history.go).
type WriteAction string

const (
	WriteCreate WriteAction = "create"
	WriteRevise WriteAction = "revise"
	// WriteRetire moves a document into the history folder, clearing what it
	// covers and its parent and recording the reason. It carries an id and a
	// reason and nothing of the document, which is kept as it was.
	WriteRetire WriteAction = "retire"
	// WriteSettle records what became of edits still open, changing no text
	// (outcomes.go). It carries an id, the edits and a reason.
	WriteSettle WriteAction = "settle"
)

func (a WriteAction) Valid() bool {
	return a == WriteCreate || a == WriteRevise || a == WriteRetire || a == WriteSettle
}

// Write is one document exactly as its owning role wrote it: what the document
// is, what it says, and why it is being recorded. Everything the store owns —
// the lifecycle status, the revision log, the frontmatter, the file itself — is
// absent, because that is the half a transcriber used to invent.
type Write struct {
	Intent Intent      `json:"intent,omitempty"`
	Action WriteAction `json:"action"`
	// ID is the document's identity, which is also its file name. It is required
	// on both actions: a creation says what the new document is called, and a
	// revision says which document is being replaced.
	ID string `json:"id"`
	// Kind is what sort of document this is, and decides who may write it. It is
	// required on a creation and refused on a revision — the kind is what decides
	// the document's owner, so changing it would be a mutation that reassigns its
	// own authorization, and the store refuses that too.
	Kind Kind `json:"kind,omitempty"`
	// Title is the document's one-line title, required on a creation and
	// optional on a revision, where leaving it out keeps the title the document
	// already has.
	Title string `json:"title,omitempty"`
	// Supports names the documents upstream of this one. It is optional on both:
	// the brief is the root and a decision record is an account rather than a
	// link in the chain, and on a revision leaving it out keeps what the document
	// already declares.
	Supports []string `json:"supports,omitempty"`
	// Covers names the code the document describes: repository paths, each a
	// file or a folder. A creation that gives it puts it in the header. On a
	// revision, leaving it out keeps what the header already covers, and an
	// empty list removes it. The commit the document was last checked against
	// is never written here: the run that publishes the document sets it
	// (ConfirmedDocument.CheckedAgainst).
	Covers *[]string `json:"covers,omitempty"`
	// Built is how much of what a design, specification, decision, part
	// description or guide describes is built: "proposed", "partly built" or
	// "built".
	// On a revision, leaving it out keeps the value the header has.
	Built Built `json:"built,omitempty"`
	// Parent is the id of the one existing document this one sits under in
	// the document tree. On a revision, leaving it out keeps the parent the
	// header names. The harness writes the chain of parents under the title.
	Parent string `json:"parent,omitempty"`
	// Directory is the repository-relative directory a new document lands in: an
	// artifact home, or a directory beneath one. It is required on a creation and
	// refused on a revision, where the document is already somewhere and a
	// revision that moved it would break every reference to the file.
	Directory string `json:"directory,omitempty"`
	// Body is the document itself, everything below the frontmatter. It is
	// required on both actions, including a revision: this mechanism exists to
	// carry a drafted document to disk whole, and a revision that carried only a
	// new title would be a metadata edit wearing a document's clothes.
	Body string `json:"body"`
	// Section, on a revision, names the heading whose section Body replaces,
	// leaving the rest of the document byte for byte as it was. It is how a
	// document longer than a role can read is revised at all; see section.go.
	// Left out, Body is the whole document. It is refused on a creation, which
	// has no sections yet to replace.
	Section string `json:"section,omitempty"`
	// Reason is why this document is being recorded, kept as the revision. It is
	// required for the reason every revision's is: a change nobody explained is
	// one nobody can evaluate later.
	Reason string `json:"reason"`
	// Answers names the work items this document is the design or ruling for.
	// The harness writes the document into each one's notes when the document is
	// written, so a developer can start from it before it is published.
	Answers []string `json:"answers,omitempty"`
	// Hold delays sending the document for publication, and nothing else: the
	// document is written, kept, and noted on the items it answers as any other
	// is, and it is sent once the work item the hold names closes.
	Hold *SendingHold `json:"hold,omitempty"`
	// EstablishedBy and Scope are an invariant's own fields: the work items or
	// designs the constraint came from, and the repository paths it constrains.
	// Both are refused on any other kind. A creation requires EstablishedBy and
	// leaving Scope out makes the invariant repository-wide; on a revision,
	// leaving either out keeps what the invariant records, and an empty scope
	// makes it repository-wide.
	EstablishedBy []string  `json:"established_by,omitempty"`
	Scope         *[]string `json:"scope,omitempty"`
	// Carries names, by whole id, the approved proposed changes this revision
	// writes into the document. Each one has to be an approved proposal against
	// this same document that has not landed; the conversation refuses the write
	// otherwise, before anybody is asked about it. Once the revision's
	// publishing run has started, and again when it lands, the amendment log
	// records it against each proposal named, and only the landing takes an
	// approved change off its owner's list. It is refused on a creation, which no
	// proposal can name.
	Carries []string `json:"carries,omitempty"`
	// Passages is what the role says about the agreed passages of the new
	// text, where the harness cannot match them with certainty to the ones
	// before (passagematch.go): which earlier passage one continues, that one
	// is new, or that one no agreed heading covers is agreed. Left out, every
	// certain match keeps its identity and nothing is marked.
	Passages []PassageClaim `json:"passages,omitempty"`
	// Outcomes is what became of each agreed passage a revision changes, adds
	// or removes, exactly one entry for each, naming the passage by its
	// identity or, for one it adds, by its address (outcomes.go).
	Outcomes []PassageOutcome `json:"outcomes,omitempty"`
	// Settle is the outcomes of edits still open: all a settle carries, and
	// on a revision, what it records beside its text.
	Settle []SettledEdit `json:"settle,omitempty"`
	// MadeAt is when the harness took the write from its role, never the
	// role's to give. An edit with no outcome yet opens then rather than when
	// the document is confirmed, which can be messages later, so work admitted
	// in between is work created after the edit.
	MadeAt time.Time `json:"-"`
	// Impact is the write's account of what it affects (Impact), recorded on
	// the revision beside its outcomes.
	Impact *Impact `json:"impact,omitempty"`
	// Evidence is the entries the write adds to the header's evidence or takes
	// out of it (evidence.go). Left out, a revision keeps the header's as it is.
	Evidence []EvidenceChange `json:"evidence,omitempty"`
}

// SendingHold is what an owning role puts on sending one finished document:
// the work item whose closing lifts it, and why it should wait for that. It
// names a condition the harness can see met, so the document is sent at the
// first message after that item closes without anybody acting by hand.
type SendingHold struct {
	UntilClosed string `json:"until_closed"`
	Reason      string `json:"reason"`
}

// MaxWriteAnswers bounds the work items one document says it answers.
const MaxWriteAnswers = 10

// MaxWriteCarries bounds the approved changes one revision names as carried.
const MaxWriteCarries = 10

// maxCarriedReferenceBytes bounds one proposal id a write names. The shape of
// a proposal id is the amendment package's, which is above this one; this
// refuses only what could never be one.
const maxCarriedReferenceBytes = 64

// maxWorkItemReferenceBytes bounds one work item identifier a write names. The
// tracker's own rule for an identifier is the conversation's to apply, because
// this package is below the tracker's.
const maxWorkItemReferenceBytes = 128

// Validate reports every contract violation in the write at once, so a block
// that is wrong in three ways is corrected once rather than three times.
//
// It judges the shape of the action alone. Whether the role may write this kind
// is Authorize, and whether the directory is one this project files documents
// in needs the configured homes, which one action does not carry.
func (w Write) Validate() error {
	var problems []error
	if w.Intent != "" && !w.Intent.Valid() {
		problems = append(problems, fmt.Errorf("intent %q must be %q or %q, or left out", w.Intent, IntentConsistent, IntentFundamental))
	}
	if !w.Action.Valid() {
		problems = append(problems, fmt.Errorf("action %q must be %q, %q, %q or %q", w.Action, WriteCreate, WriteRevise, WriteRetire, WriteSettle))
	}
	if err := domain.ValidateIdentifier("id", strings.TrimSpace(w.ID)); err != nil {
		problems = append(problems, err)
	}
	problems = append(problems, w.perActionProblems()...)
	switch body := strings.TrimSpace(w.Body); {
	case w.Action == WriteRetire || w.Action == WriteSettle:
		// Both keep the document's text exactly as it was; the refusal of a
		// body is perActionProblems'.
	case body == "":
		problems = append(problems, errors.New("body is required; an artifact is an identity attached to a document, and there is nothing to identify without one"))
	case len(body) > MaxWriteBodyBytes:
		problems = append(problems, fmt.Errorf("body is %d bytes, limit is %d", len(body), MaxWriteBodyBytes))
	}
	switch reason := strings.TrimSpace(w.Reason); {
	case reason == "":
		problems = append(problems, errors.New("reason is required, saying why this document is being recorded"))
	case len(reason) > MaxReasonBytes:
		problems = append(problems, fmt.Errorf("reason is %d bytes, limit is %d", len(reason), MaxReasonBytes))
	}
	if len(w.Supports) > MaxSupportsCount {
		problems = append(problems, fmt.Errorf("supports names %d artifacts, limit is %d", len(w.Supports), MaxSupportsCount))
	}
	for index, reference := range w.Supports {
		if err := domain.ValidateIdentifier(fmt.Sprintf("supports[%d]", index), strings.TrimSpace(reference)); err != nil {
			problems = append(problems, err)
		}
	}
	if w.Covers != nil {
		problems = append(problems, coverPathProblems(*w.Covers)...)
	}
	if w.Built != "" && !w.Built.Valid() {
		problems = append(problems, builtValueProblem(w.Built))
	}
	if w.Action == WriteCreate && w.Built != "" && w.Kind.Valid() && !CarriesBuilt(w.Kind) {
		problems = append(problems, fmt.Errorf("built is recorded on designs, specifications, decisions, part descriptions and guides, and is refused on a %s", w.Kind))
	}
	if w.Action == WriteCreate && w.Kind == KindOverview {
		// The overview links down to the part descriptions, which cover the
		// code, and is the top of the tree; the store refuses both again.
		if w.Covers != nil && len(trimmedList(*w.Covers)) > 0 {
			problems = append(problems, errors.New("covers is refused on the overview, which describes the parts rather than covering code"))
		}
		if strings.TrimSpace(w.Parent) != "" {
			problems = append(problems, errors.New("parent is refused on the overview, which is the top of the document tree"))
		}
	}
	if parent := strings.TrimSpace(w.Parent); parent != "" {
		if err := domain.ValidateIdentifier("parent", parent); err != nil {
			problems = append(problems, err)
		} else if parent == strings.TrimSpace(w.ID) {
			problems = append(problems, errors.New("parent names this document itself; a document is never its own parent"))
		}
	}
	if len(w.EstablishedBy) > MaxSupportsCount {
		problems = append(problems, fmt.Errorf("established_by names %d entries, limit is %d", len(w.EstablishedBy), MaxSupportsCount))
	}
	if len(w.Answers) > MaxWriteAnswers {
		problems = append(problems, fmt.Errorf("answers names %d work items, limit is %d", len(w.Answers), MaxWriteAnswers))
	}
	for index, item := range w.Answers {
		if err := workItemReference(fmt.Sprintf("answers[%d]", index), item); err != nil {
			problems = append(problems, err)
		}
	}
	if len(w.Carries) > MaxWriteCarries {
		problems = append(problems, fmt.Errorf("carries names %d proposed changes, limit is %d", len(w.Carries), MaxWriteCarries))
	}
	if w.Action == WriteCreate && len(w.Carries) > 0 {
		problems = append(problems, errors.New("carries is refused on a creation; a proposed change names a document that already exists, and only a revision or a retire of it carries the change"))
	}
	if w.Action == WriteSettle && len(w.Carries) > 0 {
		problems = append(problems, errors.New("carries is refused on a settle, which changes no text"))
	}
	carried := map[string]bool{}
	for index, id := range w.Carries {
		switch trimmed := strings.TrimSpace(id); {
		case trimmed == "":
			problems = append(problems, fmt.Errorf("carries[%d] names no proposed change", index))
		case len(trimmed) > maxCarriedReferenceBytes || strings.ContainsFunc(trimmed, unicode.IsSpace):
			problems = append(problems, fmt.Errorf("carries[%d] %q is not one proposed change's id", index, trimmed))
		case carried[trimmed]:
			problems = append(problems, fmt.Errorf("carries names %s twice", trimmed))
		default:
			carried[trimmed] = true
		}
	}
	problems = append(problems, passageClaimProblems(w.Passages)...)
	problems = append(problems, writtenOutcomeProblems(w.Outcomes, w.Settle)...)
	problems = append(problems, w.Impact.WrittenProblems(w.Intent)...)
	problems = append(problems, writtenEvidenceProblems(w.Evidence)...)
	if w.Hold != nil {
		if err := workItemReference("hold.until_closed", w.Hold.UntilClosed); err != nil {
			problems = append(problems, err)
		}
		switch reason := strings.TrimSpace(w.Hold.Reason); {
		case reason == "":
			problems = append(problems, errors.New("hold.reason is required, saying why sending waits for that work item to close"))
		case len(reason) > MaxReasonBytes:
			problems = append(problems, fmt.Errorf("hold.reason is %d bytes, limit is %d", len(reason), MaxReasonBytes))
		}
	}
	if err := errors.Join(problems...); err != nil {
		return fmt.Errorf("invalid artifact write: %w", err)
	}
	return nil
}

// workItemReference refuses a work item identifier that is blank, spans more
// than one word, or runs too long to be one.
func workItemReference(field, value string) error {
	trimmed := strings.TrimSpace(value)
	switch {
	case trimmed == "":
		return fmt.Errorf("%s names no work item", field)
	case len(trimmed) > maxWorkItemReferenceBytes:
		return fmt.Errorf("%s is %d bytes, limit is %d", field, len(trimmed), maxWorkItemReferenceBytes)
	case strings.ContainsFunc(trimmed, unicode.IsSpace):
		return fmt.Errorf("%s %q is not one work item identifier", field, trimmed)
	}
	return nil
}

// perActionProblems reports what one action requires and what it refuses. The
// two actions take different arguments, and an argument that means nothing for
// the action it was sent with is refused rather than ignored: a revision
// carrying a kind is a role that believes it is changing one.
func (w Write) perActionProblems() []error {
	var problems []error
	title := strings.TrimSpace(w.Title)
	if len(title) > MaxTitleBytes {
		problems = append(problems, fmt.Errorf("title is %d bytes, limit is %d", len(title), MaxTitleBytes))
	}
	switch w.Action {
	case WriteCreate:
		if !w.Kind.Valid() {
			problems = append(problems, fmt.Errorf("kind %q must be one of %s", w.Kind, renderKinds()))
		}
		if title == "" {
			problems = append(problems, errors.New("title is required on a creation"))
		}
		if strings.TrimSpace(w.Directory) == "" {
			problems = append(problems, errors.New("directory is required on a creation, naming the artifact home the document is filed in"))
		}
		if strings.TrimSpace(w.Section) != "" {
			problems = append(problems, errors.New("section is refused on a creation; a new document is written whole"))
		}
		if len(w.Settle) > 0 {
			problems = append(problems, errors.New("settle is refused on a creation; a new document has no edit still open"))
		}
		if w.Kind == KindInvariant {
			if len(w.EstablishedBy) == 0 {
				problems = append(problems, errors.New("established_by is required on an invariant, naming the work items or designs the constraint came from"))
			}
			if len(w.Supports) > 0 {
				problems = append(problems, errors.New("supports is refused on an invariant; what established it is established_by"))
			}
			if w.Covers != nil {
				problems = append(problems, errors.New("covers is refused on an invariant; the paths it constrains are its scope"))
			}
		} else if len(w.EstablishedBy) > 0 || w.Scope != nil {
			problems = append(problems, fmt.Errorf("established_by and scope are an invariant's, and are refused on a %s", w.Kind))
		}
	case WriteRevise:
		if strings.TrimSpace(string(w.Kind)) != "" {
			problems = append(problems, errors.New("kind is not revisable; it decides who owns the document, so changing it would be a mutation that reassigns its own authorization"))
		}
		if strings.TrimSpace(w.Directory) != "" {
			problems = append(problems, errors.New("directory is not revisable; the document is already filed, and moving it would break every reference to the file"))
		}
		switch section := strings.TrimSpace(w.Section); {
		case len(section) > MaxSectionHeadingBytes:
			problems = append(problems, fmt.Errorf("section is %d bytes, limit is %d", len(section), MaxSectionHeadingBytes))
		case strings.ContainsAny(section, "\r\n"):
			problems = append(problems, errors.New("section names one heading, on one line"))
		}
	case WriteRetire, WriteSettle:
		if w.Action == WriteSettle && len(w.Settle) == 0 {
			problems = append(problems, errors.New("settle names no edit; list each one's revision, passage, outcome and what it names"))
		}
		// A settle keeps the document's text and everything else its header
		// says, so it refuses what a retire does.
		//
		// A retire names the document and why, and the harness does the rest:
		// it moves the file, clears what it covers and its parent, and keeps
		// every word of it. Anything else would be a revision made on the way
		// out, which the history folder never takes.
		var carried []string
		for _, field := range []struct {
			name string
			set  bool
		}{
			{"intent", w.Intent != ""},
			{"kind", strings.TrimSpace(string(w.Kind)) != ""},
			{"title", title != ""},
			{"supports", len(w.Supports) > 0},
			{"covers", w.Covers != nil},
			{"built", w.Built != ""},
			{"parent", strings.TrimSpace(w.Parent) != ""},
			{"directory", strings.TrimSpace(w.Directory) != ""},
			{"body", strings.TrimSpace(w.Body) != ""},
			{"section", strings.TrimSpace(w.Section) != ""},
			{"established_by", len(w.EstablishedBy) > 0},
			{"scope", w.Scope != nil},
			{"passages", len(w.Passages) > 0},
			{"outcomes", len(w.Outcomes) > 0},
			{"settle", w.Action == WriteRetire && len(w.Settle) > 0},
			{"impact", w.Impact != nil},
			{"evidence", len(w.Evidence) > 0},
		} {
			if field.set {
				carried = append(carried, field.name)
			}
		}
		if len(carried) > 0 {
			carries := "the id and the reason"
			if w.Action == WriteSettle {
				carries = "the id, the edits it settles and the reason"
			}
			problems = append(problems, fmt.Errorf("a %s carries only %s, and refuses %s: the document is kept exactly as it was", w.Action, carries, strings.Join(carried, ", ")))
		}
	}
	return problems
}

// Authorize refuses a write the role may not make, from the action alone.
//
// A creation names its kind, so the boundary is the same Authorize every other
// mutation goes through. A revision does not — the kind is the document's, and
// what the action names is an id — so what is judged here is that the role owns
// some document at all, and which document it named is judged by CheckWrite,
// which can read the set the id resolves against. Both refuse before anything is
// written, and both consult the one ownership table rather than a second one.
func (w Write) Authorize(role domain.AgentRole) error {
	if w.Action == WriteCreate {
		return Authorize(role, w.Kind)
	}
	if len(Owned(role)) == 0 {
		return fmt.Errorf("%w; the %s owns no document, and proposes a change to one instead", ErrUnauthorized, roleName(role))
	}
	return nil
}

// Owned returns the kinds a role may write, in the order the kinds are
// declared. It is the ownership table read the other way round — Owner answers
// "who may write this", and this answers "what may this role write" — derived
// from the same table rather than restated beside it, so a kind that changed
// hands cannot be owned by one role and writable by another.
func Owned(role domain.AgentRole) []Kind {
	owned := make([]Kind, 0, len(Kinds()))
	for _, kind := range Kinds() {
		if owner, known := Owner(kind); known && owner == role {
			owned = append(owned, kind)
		}
	}
	if len(owned) == 0 {
		return nil
	}
	return owned
}

// ExtractWrites splits a reply into what the agent said and the document it
// wrote. A document comes only from the fenced block: Markdown in prose is
// something the agent is showing the operator, and treating it as a document to
// file is exactly the transcription this exists to end.
//
// What the agent said comes back without the block whichever way that goes, for
// the same reason a report's does: the reply is the role's actual output, and a
// block the harness could not read must not cost the operator the answer.
func ExtractWrites(reply string) (string, []Write, error) {
	rest, block, err := ExtractDocumentBlock(reply)
	return rest, block.Writes, err
}

// ExtractDocumentBlock is ExtractWrites for the whole of what the block may ask:
// documents to write, the role's own waiting documents to withdraw, and a list
// of them to be shown.
func ExtractDocumentBlock(reply string) (string, DocumentBlock, error) {
	block, err := fenced.Split(reply, WriteFence, "artifact")
	if err != nil {
		return block.Before, DocumentBlock{}, err
	}
	if !block.Found {
		return block.Before, DocumentBlock{}, nil
	}
	decoded, err := DecodeDocumentBlock(block.Payload)
	if err != nil {
		return block.Before, DocumentBlock{}, err
	}
	return block.Rest, decoded, nil
}

// writeDocument is the payload shape of the fenced block. It carries a list
// even though only one is accepted, so the block reads as the others do and a
// role that sends two is told the bound rather than silently having one written.
//
// Withdraw, Tie and List are the block's other requests, all about the role's
// own documents still waiting in its conversation: withdraw takes back one whose
// run has not started, tie names what a confirmed one kept waiting for the epics
// serves, and list asks for every one of them and where it stands.
type writeDocument struct {
	Documents []Write      `json:"documents,omitempty"`
	Withdraw  []Withdrawal `json:"withdraw,omitempty"`
	Tie       []Tie        `json:"tie,omitempty"`
	List      bool         `json:"list,omitempty"`
}

// Tie is a role naming the open epic, or the member of one, that one of its own
// confirmed documents serves, where the document has been kept waiting since
// epic mode began because it named none (docs/designs/design-document-upkeep.md,
// section 7). Answers are added to what the document answers, and the document
// then lands as it was confirmed. The reason is required, because it is what the
// operator reads.
type Tie struct {
	Write   string   `json:"write"`
	Answers []string `json:"answers"`
	Reason  string   `json:"reason"`
}

// EpicModeRule is the rule every role writing documents is given, in the words
// the architect's instructions carry it in
// (docs/designs/design-document-upkeep.md, section 7).
const EpicModeRule = `While epic mode is on, every document you write names what it serves: put the open epic, or the member of one that it serves, in "answers", or list in "covers" code such a member changes. A document that does neither is refused when you write it, with the members you can name, so write it again in the same reply naming one of them. A document written before epic mode began and kept waiting since is tied to the member it serves with "tie", and then lands as written.`

// MaxTiesPerReply bounds one block's ties, as its withdrawals are bounded.
const MaxTiesPerReply = MaxWaitingDocuments

// Withdrawal is a role taking back one of its own waiting documents: which
// write, by the identifier the harness gave it (document-turn.position), and
// why. The reason is required, because it is what the operator reads.
type Withdrawal struct {
	Write  string `json:"write"`
	Reason string `json:"reason"`
}

// MaxWaitingDocuments is how many documents one role may keep waiting, under
// the ruling on the route documents land by
// (docs/designs/document-landing-route.md, rule 5); runstate.MaxPendingWrites
// is the same number, where the conversation's record enforces it.
// MaxWithdrawalsPerReply bounds one block's withdrawals at that number, so one
// block can clear all of them.
const (
	MaxWaitingDocuments    = 8
	MaxWithdrawalsPerReply = MaxWaitingDocuments
)

// MaxHeldDocuments is how many documents one role may keep beside the waiting
// ones, held for sending or kept until there is room; runstate.MaxHeldWrites is
// the same number, where the conversation's record enforces it.
const MaxHeldDocuments = 4

// DocumentBlock is one decoded artifact block.
type DocumentBlock struct {
	Writes   []Write
	Withdraw []Withdrawal
	Tie      []Tie
	List     bool
}

// Empty reports a block that asks for nothing, which is the same as no block.
func (b DocumentBlock) Empty() bool {
	return len(b.Writes) == 0 && len(b.Withdraw) == 0 && len(b.Tie) == 0 && !b.List
}

// DecodeDocumentBlock strictly decodes the block payload, as DecodeWrites does,
// and accepts a block carrying no document where it withdraws or lists instead.
func DecodeDocumentBlock(payload string) (DocumentBlock, error) {
	decoded, err := decodeWriteDocument(payload)
	if err != nil {
		return DocumentBlock{}, err
	}
	if len(decoded.Withdraw) > MaxWithdrawalsPerReply {
		return DocumentBlock{}, fmt.Errorf("decode artifact writes: %d withdrawals in one reply, limit is %d", len(decoded.Withdraw), MaxWithdrawalsPerReply)
	}
	var problems []error
	for index, withdrawal := range decoded.Withdraw {
		if strings.TrimSpace(withdrawal.Write) == "" {
			problems = append(problems, fmt.Errorf("withdraw[%d]: write is required, as the document's identifier in this conversation (document-turn.position)", index))
		}
		if strings.TrimSpace(withdrawal.Reason) == "" {
			problems = append(problems, fmt.Errorf("withdraw[%d]: reason is required", index))
		}
	}
	if len(problems) > 0 {
		return DocumentBlock{}, fmt.Errorf("invalid artifact withdrawals: %w", errors.Join(problems...))
	}
	if err := tieProblems(decoded.Tie); err != nil {
		return DocumentBlock{}, err
	}
	block := DocumentBlock{Withdraw: decoded.Withdraw, Tie: decoded.Tie, List: decoded.List}
	if len(decoded.Documents) == 0 && !block.Empty() {
		return block, nil
	}
	block.Writes, err = checkWrites(decoded)
	return block, err
}

// tieProblems refuses ties that cannot be carried out as written: each names
// the write, at least one work item and at most MaxWriteAnswers, and a reason.
func tieProblems(ties []Tie) error {
	if len(ties) > MaxTiesPerReply {
		return fmt.Errorf("decode artifact writes: %d ties in one reply, limit is %d", len(ties), MaxTiesPerReply)
	}
	var problems []error
	for index, tie := range ties {
		if strings.TrimSpace(tie.Write) == "" {
			problems = append(problems, fmt.Errorf("tie[%d]: write is required, as the document's identifier in this conversation (document-turn.position)", index))
		}
		switch {
		case len(tie.Answers) == 0:
			problems = append(problems, fmt.Errorf("tie[%d]: answers is required, naming the open epic or the member of one the document serves", index))
		case len(tie.Answers) > MaxWriteAnswers:
			problems = append(problems, fmt.Errorf("tie[%d]: answers names %d work items, limit is %d", index, len(tie.Answers), MaxWriteAnswers))
		}
		for at, item := range tie.Answers {
			if err := workItemReference(fmt.Sprintf("tie[%d].answers[%d]", index, at), item); err != nil {
				problems = append(problems, err)
			}
		}
		switch reason := strings.TrimSpace(tie.Reason); {
		case reason == "":
			problems = append(problems, fmt.Errorf("tie[%d]: reason is required", index))
		case len(reason) > MaxReasonBytes:
			problems = append(problems, fmt.Errorf("tie[%d]: reason is %d bytes, limit is %d", index, len(reason), MaxReasonBytes))
		}
	}
	if len(problems) > 0 {
		return fmt.Errorf("invalid artifact ties: %w", errors.Join(problems...))
	}
	return nil
}

// DecodeWrites strictly decodes the block payload. Unknown fields, trailing
// content, and oversized input are refused rather than tolerated: what the
// operator is asked to approve, and what is then written into the repository,
// has to be exactly what the role wrote.
func DecodeWrites(payload string) ([]Write, error) {
	decoded, err := decodeWriteDocument(payload)
	if err != nil {
		return nil, err
	}
	if len(decoded.Withdraw) > 0 || len(decoded.Tie) > 0 || decoded.List {
		return nil, errors.New("decode artifact writes: this block may carry only documents")
	}
	return checkWrites(decoded)
}

// decodeWriteDocument is the strict decoding both readers of the block share.
func decodeWriteDocument(payload string) (writeDocument, error) {
	trimmed := strings.TrimSpace(payload)
	if trimmed == "" {
		return writeDocument{}, errors.New("decode artifact writes: the artifact block is empty")
	}
	if len(trimmed) > MaxWriteBlockBytes {
		return writeDocument{}, fmt.Errorf("decode artifact writes: block is %d bytes, limit is %d", len(trimmed), MaxWriteBlockBytes)
	}
	decoder := json.NewDecoder(bytes.NewReader([]byte(trimmed)))
	decoder.DisallowUnknownFields()
	var decoded writeDocument
	if err := OneQuestion(decoder.Decode(&decoded)); err != nil {
		return writeDocument{}, fmt.Errorf("decode artifact writes: %w", err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return writeDocument{}, errors.New("decode artifact writes: unexpected trailing content after the documents")
	}
	return decoded, nil
}

// checkWrites holds a decoded block's documents to the bound on one reply and
// to each document's own shape.
func checkWrites(decoded writeDocument) ([]Write, error) {
	if len(decoded.Documents) == 0 {
		return nil, errors.New("decode artifact writes: an artifact block must carry at least one document, or a withdrawal or a list of your waiting documents")
	}
	if len(decoded.Documents) > MaxWritesPerReply {
		return nil, fmt.Errorf("decode artifact writes: %d documents in one reply, limit is %d",
			len(decoded.Documents), MaxWritesPerReply)
	}
	var problems []error
	for index, write := range decoded.Documents {
		if err := write.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("documents[%d]: %w", index, err))
		}
	}
	if len(problems) > 0 {
		return nil, fmt.Errorf("invalid artifact writes: %w", errors.Join(problems...))
	}
	return decoded.Documents, nil
}

// Describe says what one write would do, in the words the operator reads before
// approving it. It is the action and the document rather than the document's
// prose, which is shown beside it.
func (w Write) Describe() string {
	switch w.Action {
	case WriteCreate:
		return fmt.Sprintf("create %s (%s) in %s", strings.TrimSpace(w.ID), w.Kind, strings.TrimSpace(w.Directory))
	case WriteRetire:
		return "retire " + strings.TrimSpace(w.ID) + " into the history folder"
	case WriteSettle:
		return fmt.Sprintf("record what became of %d open edit(s) of %s", len(w.Settle), strings.TrimSpace(w.ID))
	default:
		if section := strings.TrimSpace(w.Section); section != "" {
			return fmt.Sprintf("revise %s, replacing the section %q", strings.TrimSpace(w.ID), section)
		}
		return "revise " + strings.TrimSpace(w.ID)
	}
}

// Draft is what a creation asks the store for.
func (w Write) Draft() Draft {
	return Draft{
		ID:        strings.TrimSpace(w.ID),
		Kind:      w.Kind,
		Title:     strings.TrimSpace(w.Title),
		Supports:  trimmedList(w.Supports),
		Covers:    coveredList(w.Covers),
		Built:     w.Built,
		Parent:    strings.TrimSpace(w.Parent),
		Directory: strings.TrimSpace(w.Directory),
		Body:      strings.TrimSpace(w.Body),
		Reason:    strings.TrimSpace(w.Reason),
		Intent:    w.Intent,
		Passages:  w.Passages,
		Outcomes:  w.Outcomes,
		Impact:    w.Impact,
		Evidence:  w.Evidence,
		MadeAt:    w.MadeAt,
	}
}

// Amendment is what a revision asks the store for. The title and what the
// document supports are sent only where the role named them, so a revision that
// mentions neither keeps both rather than replacing them with nothing.
func (w Write) Amendment() Amendment {
	body := strings.TrimSpace(w.Body)
	amendment := Amendment{Body: &body, Section: strings.TrimSpace(w.Section), Reason: strings.TrimSpace(w.Reason), Intent: w.Intent, Passages: w.Passages, Outcomes: w.Outcomes, Settle: w.Settle, Impact: w.Impact, Evidence: w.Evidence, MadeAt: w.MadeAt}
	if title := strings.TrimSpace(w.Title); title != "" {
		amendment.Title = &title
	}
	if len(w.Supports) > 0 {
		supports := trimmedList(w.Supports)
		amendment.Supports = &supports
	}
	if w.Covers != nil {
		covers := coveredList(w.Covers)
		amendment.Covers = &covers
	}
	if w.Built != "" {
		built := w.Built
		amendment.Built = &built
	}
	if parent := strings.TrimSpace(w.Parent); parent != "" {
		amendment.Parent = &parent
	}
	return amendment
}

// CheckWrite refuses everything about a write that a refusal now would spare
// somebody later: its shape, the role's authority over the document it names,
// whether the directory a new document lands in is one this project files
// documents in, and whether the document a revision names is one that can be
// revised at all.
//
// It writes nothing, which is the point of it existing beside the store's own
// mutations rather than only inside them: the refusal happens before the
// operator is asked, so nobody is ever asked to approve a document the harness
// was always going to refuse, and no half-written state has to be undone. The
// store repeats each of these when it writes, because a check that holds only
// where a caller remembered to make it is not one.
//
// It reads the set, because the id is the only thing a revision names and the
// kind that decides its owner lives in the document. Refusing these here rather
// than at the write is what keeps a permanent refusal from being asked about: a
// role cannot revise a document it does not own, an id one document already
// answers to is not a second document's, and nothing an operator does at a
// prompt would ever change either answer. What that leaves for the write to
// refuse is a race — the document changing under the decision — which is the
// only refusal there that is worth telling somebody to try again after.
func (s Store) CheckWrite(role domain.AgentRole, write Write) error {
	if err := write.Validate(); err != nil {
		return err
	}
	if err := write.Authorize(role); err != nil {
		return err
	}
	// An invariant is checked by the invariants directory's own rules, which
	// refuse everything here would and what that directory's scheme refuses
	// besides; see invariantwrite.go.
	if isInvariant, err := s.writesInvariant(write); err != nil {
		return err
	} else if isInvariant {
		if write.Action == WriteRetire {
			return fmt.Errorf("invariant %q is retired in the invariants folder's own form, which this block does not write", strings.TrimSpace(write.ID))
		}
		if len(write.Outcomes) > 0 || len(write.Settle) > 0 || write.Impact != nil || len(write.Evidence) > 0 {
			return fmt.Errorf("outcomes, settle, impact and evidence are refused on invariant %q, whose passages carry no identities", strings.TrimSpace(write.ID))
		}
		_, err := s.prepareInvariant(role, write, time.Now())
		return err
	}
	// A pattern in covers that matches no file is refused before anybody is
	// asked, since the answer is the repository's and asking changes nothing.
	if write.Covers != nil {
		if err := s.checkCoverPatterns(*write.Covers); err != nil {
			return err
		}
	}
	id := strings.TrimSpace(write.ID)
	if write.Action == WriteCreate {
		if err := s.checkFiling(write.Kind, write.Directory); err != nil {
			return err
		}
		if _, relative, err := s.path(id, write.Directory); err != nil {
			return err
		} else if err := s.overviewFiling(write.Kind, relative); err != nil {
			return err
		}
	}
	set, err := s.Load()
	if err != nil {
		return err
	}
	found, exists := set.Find(id)
	if write.Action == WriteCreate {
		// One id names one artifact, so a creation over a document that already
		// answers to the id is refused — here rather than at the write, because it
		// is another answer that will not change however often it is asked.
		if exists {
			return fmt.Errorf("artifact %q already exists at %s; revise it instead", id, found.Path)
		}
		if recorded, isInvariant, err := s.findInvariant(id); err != nil {
			return err
		} else if isInvariant {
			return fmt.Errorf("invariant %q already exists at %s, and one id names one document; the %s needs an id of its own", id, recorded.Path, write.Kind)
		}
		if err := requireParent(set, write.Kind, id, write.Parent); err != nil {
			return err
		}
		// What the body states is the answer it is whenever it is asked, so a
		// body its kind refuses is refused here rather than once it is confirmed
		// (bodycheck.go).
		if err := checkBody(write.Kind, write.Body); err != nil {
			return fmt.Errorf("artifact %q: %w", id, err)
		}
		if err := checkParent(set, Artifact{ID: id, Parent: write.Parent}); err != nil {
			return err
		}
		// The document is prepared here as when it is recorded, so a passage
		// claim or an outcome naming nothing, and a file past its limit, are
		// refused in the same message.
		created, body, err := s.prepareCreate(role, write.Draft(), time.Now())
		if err != nil {
			return err
		}
		_, err = s.renderCandidate(created, body, "")
		return err
	}
	if !exists {
		return fmt.Errorf("no artifact %q is recorded in %s; a document that does not exist yet is created rather than revised",
			id, strings.Join(set.Homes, ", "))
	}
	if err := Authorize(role, found.Kind); err != nil {
		return err
	}
	if write.Action == WriteRetire {
		// Every refusal a retire meets — the document already ended or already
		// in the history folder, the overview, and files still linking to it —
		// is one that will not change by being asked again.
		_, _, _, err := s.prepareRetire(role, id, write.Reason, time.Now())
		return err
	}
	if write.Action == WriteSettle {
		settled, body, err := s.prepareSettle(role, id, write.Settle, write.Reason, time.Now())
		if err != nil {
			return err
		}
		_, err = s.renderCandidate(settled, body, "")
		return err
	}
	if len(write.EstablishedBy) > 0 || write.Scope != nil {
		return fmt.Errorf("established_by and scope are an invariant's, and %q is a %s", id, found.Kind)
	}
	if write.Built != "" && !CarriesBuilt(found.Kind) {
		return fmt.Errorf("built is recorded on designs, specifications, decisions, part descriptions and guides, and %q is a %s", id, found.Kind)
	}
	if strings.TrimSpace(write.Parent) != "" {
		if err := checkParent(set, Artifact{ID: id, Parent: write.Parent}); err != nil {
			return err
		}
	}
	// Reviving replaced intent by editing it is not a decision anybody made, and
	// the store refuses it too. It is refused here for the same reason the
	// ownership is: the answer will be the same whenever it is asked.
	if ended, hasEnding := found.Ended(); hasEnding {
		return fmt.Errorf("artifact %q was %s on %s and is not revised back into force: %s",
			id, ended.Action, ended.At.UTC().Format(time.RFC3339), ended.Reason)
	}
	// A section the document does not have, or has twice, is another answer
	// that will not change, so it is refused before anybody is asked.
	body := write.Body
	_, current, err := s.loadOne(id)
	if err != nil {
		return err
	}
	if section := strings.TrimSpace(write.Section); section != "" {
		spliced, err := ReplaceSection(current, section, write.Body)
		if err != nil {
			return fmt.Errorf("artifact %q: %w", id, err)
		}
		body = spliced
	}
	// The body the revision would leave is held to its kind here for the
	// reason a creation's is (bodycheck.go). A revision carrying no body keeps
	// the document's, which this does not judge again.
	if strings.TrimSpace(write.Body) != "" {
		if err := checkBody(found.Kind, body); err != nil {
			return fmt.Errorf("artifact %q: %w", id, err)
		}
		// Whether the agreed passages can be matched, whether each one changed
		// has its outcome, and whether the file fits its limit are the same
		// answers whenever they are asked, so the revision is prepared here as
		// it is when recorded and refused back to the role in the same message
		// (passagematch.go, outcomes.go).
		amended, text, err := s.prepareAmend(role, id, write.Amendment(), time.Now())
		if err != nil {
			return err
		}
		if _, err := s.renderCandidate(amended, text, ""); err != nil {
			return err
		}
	}
	return nil
}

// WriteEdits is what a revision a role wrote would record of its edits: the
// agreed passages it changes, each with the outcome the role gave; and its
// account of what they affect, naming each by its identity. There are none for
// a write that revises no text, and none on an invariant. body is the text the
// revision would leave.
func (s Store) WriteEdits(role domain.AgentRole, write Write) (edits WrittenEdits, err error) {
	if isInvariant, err := s.writesInvariant(write); err != nil || isInvariant || write.Action != WriteRevise {
		return WrittenEdits{}, err
	}
	id := strings.TrimSpace(write.ID)
	existing, before, err := s.loadOne(id)
	if err != nil {
		return WrittenEdits{}, err
	}
	recorded, body, err := s.prepareAmend(role, id, write.Amendment(), time.Now())
	if err != nil {
		return WrittenEdits{}, err
	}
	latest := recorded.Revisions[len(recorded.Revisions)-1]
	outcomes := map[string]Outcome{}
	for _, entry := range latest.Outcomes {
		outcomes[entry.Passage] = entry.Outcome
	}
	edits = WrittenEdits{Recorded: recorded, Body: body, Impact: latest.Impact}
	for _, passage := range changedPassages(recorded.Kind, existing.Passages, recorded.Passages, before, body, recorded.RevisionNumber()) {
		if outcomes[passage.ID] != OutcomeWordingOnly {
			edits.Changed = append(edits.Changed, passage)
		}
	}
	return edits, nil
}

// WrittenEdits is what WriteEdits found: the document as the revision would
// leave it, the agreed passages it changes in more than wording, and the
// role's account of what they affect.
type WrittenEdits struct {
	Recorded Artifact
	Body     string
	Changed  []ChangedPassage
	Impact   *Impact
}

// KindOf is the kind of the recorded document an id names, and whether one
// is recorded under it. A store that cannot be read names none.
func (s Store) KindOf(id string) (Kind, bool) {
	set, err := s.Load()
	if err != nil {
		return "", false
	}
	found, ok := set.Find(strings.TrimSpace(id))
	if !ok {
		return "", false
	}
	return found.Kind, true
}

// CoversOf is the code a recorded document's header says it covers, and false
// where the document cannot be found. A revision that leaves "covers" out keeps
// these, so they are what it covers.
func (s Store) CoversOf(id string) ([]string, bool) {
	set, err := s.Load()
	if err != nil {
		return nil, false
	}
	found, ok := set.Find(strings.TrimSpace(id))
	if !ok {
		return nil, false
	}
	return found.Covers, true
}

// WritePath is the repository-relative file a write lands in: the file a
// creation names in its directory, or the file the document a revision names
// is already read from. It is what the document is checked as before it is
// written, since a link is resolved from the directory it is written in.
func (s Store) WritePath(write Write) (string, error) {
	if isInvariant, err := s.writesInvariant(write); err != nil {
		return "", err
	} else if isInvariant {
		return s.invariantWritePath(write)
	}
	id := strings.TrimSpace(write.ID)
	if write.Action == WriteCreate {
		_, relative, err := s.path(id, write.Directory)
		return relative, err
	}
	set, err := s.Load()
	if err != nil {
		return "", err
	}
	found, exists := set.Find(id)
	if !exists {
		return "", fmt.Errorf("no artifact %q is recorded in %s", id, strings.Join(set.Homes, ", "))
	}
	return found.Path, nil
}

// checkFiling refuses a new document filed anywhere but the home its kind
// belongs in. Being inside some artifact home is not enough: three homes in one
// configuration are three different sorts of document, and a design filed under
// the product manager's home is exactly the wrong-home mistake this gate exists
// to catch — it loads, it validates, and it sits in another role's directory
// where nothing but a reader would notice.
//
// A store that was not told where kinds are filed refuses the write rather than
// falling back to any home. The role is not offered the write in the first place
// on such a store, so reaching here means something asked for one anyway, and
// filing it on a guess is the outcome this whole path exists to prevent.
func (s Store) checkFiling(kind Kind, directory string) error {
	if kind == KindOverview {
		// The overview is filed in the folder holding its one file, which is
		// no artifact home; overviewFiling holds it to that file.
		targets, err := resolveDirectories("artifact directory", []string{directory})
		if err != nil {
			return err
		}
		switch {
		case s.Overview == "":
			return s.overviewFiling(kind, "")
		case targets[0] != path.Dir(s.Overview):
			return fmt.Errorf("artifact directory %q is not where the overview is filed; it is one document, at %s", directory, s.Overview)
		}
		return nil
	}
	target, err := s.resolveDirectory(directory)
	if err != nil {
		return err
	}
	home, filed := s.homeFor(kind)
	if !filed {
		return fmt.Errorf("this project does not say where a %s artifact is filed, so there is nowhere to write one", kind)
	}
	expected, err := s.resolveDirectory(home)
	if err != nil {
		return err
	}
	if !within(target, []string{expected}) {
		return fmt.Errorf("artifact directory %q is not where a %s artifact is filed, which is %s", directory, kind, expected)
	}
	return nil
}

// Directories reports the artifact homes this store reads, which is what a
// refusal names when it says where documents live. Where a document is written
// is the narrower question Filing answers, per kind.
func (s Store) Directories() ([]string, error) {
	return resolveDirectories("artifact home", s.Homes)
}

// Checkout is the repository this store writes into, which is what a surface
// names when it says where a write landed: it is the configuration's answer
// rather than wherever the operator happens to be standing, and PendingCommit
// says why that difference matters.
func (s Store) Checkout() string {
	return s.RepositoryRoot
}

// roleName names a role in a refusal, and says something usable about a write
// that named none rather than printing an empty pair of quotes.
func roleName(role domain.AgentRole) string {
	if trimmed := strings.TrimSpace(string(role)); trimmed != "" {
		return trimmed
	}
	return "unnamed role"
}

// invariantContract is what the role that owns the invariants is told about
// writing one, which differs from her other documents in the form of its file.
func invariantContract(directory string) string {
	return `
An architectural invariant is written with the same block: ` + "`" + `{"action":"create","id":"invariant-id","kind":"invariant","title":"one line","directory":"` + directory + `","established_by":["the work items or designs it came from"],"scope":["repository paths it constrains"],"body":"## Must hold\n\nwhat must hold\n\n## Why\n\nwhy it holds","reason":"why you are recording it"}` + "`" + `. It keeps the invariants directory's own form, so its body is exactly those two sections and nothing else, "established_by" is required on a creation, "scope" is left out for a constraint on the whole repository, and "supports" and "section" are refused on one. A revision names the invariant's id and carries both sections whole, with "title", "established_by" and "scope" only where they change; "scope":[] makes it repository-wide again. An invariant is confirmed under the same approval setting as your designs and lands through its own reviewed run like them. Retiring one is not a write this block makes.
`
}

// impactContract is what a role is told about the account a revision carries of
// what it affects (impact.go).
func impactContract() string {
	return `A revision that changes an agreed passage with any outcome but "wording-only" also says what the change affects, in "impact": ` + "`" + `"impact":{"passages":[{"passage":"p12.3","answers":[{"document":"other-document","passage":"p4.1","why":"it still holds, because..."},{"item":"work-item-id","reason":"dependent-weakened","why":"what it loses"}]}],"follows":["what follows once the change is built"],"question":{"asks":"the one question","reason":"dependent-weakened","unblocks":"what the answer lets go ahead"}}` + "`" + `. "passages" has an entry for each such passage, named as in "outcomes". The harness works out what depends on each: the agreed passages that name it as what they support, link to its section or sit under it, and the admitted work the document overlaps. ` + ImpactReasonsContract + ` Answer for each of them once, under any of the passages, even where several share it. A document that leaves out an entry or an answer is refused back to you naming each one missing and how to name it, so you may write it first and answer what the refusal lists. An account answers for at most ` + fmt.Sprintf("%d", MaxImpactAnswers) + `. Where several passages have more than that between them, split the revision. Where one passage alone has more, answer the first ` + fmt.Sprintf("%d", MaxImpactAnswers) + ` the harness lists and say in "follows" whether any of the four reasons applies to the rest, and why. A creation needs no account, and a retire or a settle carries none.`
}

// ImpactReasonsContract is the four reasons and the one question, as every
// account is told them, a document's and a proposed change's alike.
const ImpactReasonsContract = `Each answer gives one of four words in "reason" where that reason applies, and otherwise leaves "reason" out and says in "why" why none does. "goals-admit": it would change what a goal admits or refuses. "dependent-weakened": it weakens or removes an agreed passage that another agreed passage, or admitted work, depends on. "running-work-changed": it changes a number, limit or exception in a way that would change work already running. "leaves-contradiction": it leaves two agreed passages contradicting each other. Where any reason applies, "question" is required, and the document then waits for the operator's approval whatever its kind's setting says: an approval is go ahead, and a decline comes back to you with the operator's reason. Ask one question, in ordinary words, with its reason and what answering unblocks; a change that raises two decisions is two revisions. A revision with a question is never marked "consistent". Where no reason applies, ask nothing.`

// WriteContract is what a role that owns documents is told about writing one.
// It is generated from the ownership table and this project's own filing rather
// than written out per role, so a role is never told it may write a kind it does
// not own, and never asked to guess where a document of that kind goes.
//
// The filing is the role's own, per kind, rather than a list of every artifact
// home: an example that named the first configured home would hand the architect
// the product manager's directory, and a role that copies its own example would
// file the document in the wrong home — which is the mistake this whole path
// exists to stop, arriving through the instruction rather than around it.
//
// A role that owns nothing gets nothing, and so does a project whose filing is
// unknown: telling a role about a mechanism every one of its attempts would be
// refused by is an invitation to attempt it.
func WriteContract(role domain.AgentRole, filing []KindHome) string {
	if len(Owned(role)) == 0 || len(filing) == 0 {
		return ""
	}
	kinds := make([]string, 0, len(filing))
	directories := make([]string, 0, len(filing))
	for _, filed := range filing {
		kinds = append(kinds, `"`+string(filed.Kind)+`" in `+filed.Directory)
		if !slices.Contains(directories, filed.Directory) {
			directories = append(directories, filed.Directory)
		}
	}
	// What a document of the product's intent answers to is said only to the
	// role that writes one; to any other it is a rule about documents it is
	// refused.
	intent, intentField, invariants, overview := "", "", "", ""
	for _, filed := range filing {
		if filed.Kind == KindInvariant {
			invariants = invariantContract(filed.Directory)
		}
		if filed.Kind == KindOverview {
			overview = ` The overview is one document, filed in ` + filed.Directory + ` with the id "overview"; a second one, or one filed anywhere else, is refused. Its first real version waits for the operator's approval whatever the setting for designs says: the write creating it, or, where the overview is still the starting page setup wrote, your first revision of that page. Every revision after that follows the setting for designs, because it restates the brief and the goals and adds no intent of its own. It names no parent, being the top of the document tree, and covers no code.`
		}
	}
	for _, kind := range Owned(role) {
		if IntentKind(kind) {
			intent = ` A document of the product's intent — anything filed in the product's specification home: the brief, the goals, the non-goals, and the operating rules — answers to no approval setting. Where you record its creation or revision as consistent with intent, with the work item that directed it opening the reason, the harness records the approval as yours, naming you and that item, and does not ask the operator; that is how rules the operator already gave are recorded without going back to him. Where you mark it fundamental, or do not say, it waits for the operator whatever the setting says. Two changes wait for him however you mark them, because they always change what the goals admit: creating a goals document or the brief, and a revision of either that adds or removes a goal under its Goals heading. Rewording a goal in place is still yours, and the reviewer of the run that lands it checks your mark against what the goals admit and refuse.`
			intentField = ` A creation or a revision also records "intent":"consistent" or "intent":"fundamental": consistent where the goals would admit and refuse exactly the work they did before, fundamental where they would not.`
		}
	}
	return `# Writing a document you own

The documents you own are yours to write. You still have no tools: emit the action below and the harness generates the frontmatter and records the revision under your authority. Where the document's approval policy is automatic, the harness confirms it without asking the operator, records that policy, and opens a run with exactly your document. Configured checks and an independent reviewer must approve that file before normal integration. Other policies retain operator confirmation.` + intent + `

To write one, end your reply with exactly one block of this shape:

` + "```" + `yoyodyne-artifact
{"documents":[{"action":"create","id":"artifact-id","kind":"` + string(filing[0].Kind) + `","title":"one line","supports":["upstream-artifact-id"],"directory":"` + filing[0].Directory + `","body":"the whole document, in Markdown, below the frontmatter","reason":"why you are recording it"}]}
` + "```" + `

A revision replaces what an existing document says: ` + "`" + `{"action":"revise","id":"artifact-id","body":"the whole document","reason":"why it is changing"}` + "`" + `.` + intentField + ` It carries the document whole rather than the part that changed, and it takes "title" and "supports" only where those change too. A design, specification or decision that describes code names it in "covers": a list of repository paths, each a file, a folder, or a pattern, such as ` + "`" + `"covers":["internal/publish","cmd/yoyo/main.go","internal/orchestrator/mergequeue*.go"]` + "`" + `. A pattern is a folder followed by a file name holding *, and names the files directly in that folder that match it; one that matches no file is refused. Where two part descriptions both cover a file, the more specific entry decides: a file beats a pattern, a pattern beats a folder, and a deeper folder beats a shallower one. A revision that leaves "covers" out keeps what the document already covers, and "covers":[] removes it. A design, specification, decision, part description or guide says how much of it the code does in "built": "proposed", "partly built" or "built", and no other value; a revision that leaves it out keeps it. "parent" names the id of the one existing document this one sits under; a revision that leaves it out keeps it. Where the project has an overview, a creation naming no parent is refused, the overview itself and an invariant aside, and the refusal names the parent its kind usually takes; a revision of an older document with no parent is not refused. The harness writes the chain of parents under the title as a "Part of" line, so never write that line yourself. The header keeps the latest revision that said something, the latest amendment, the latest approval and the count since it; earlier ones are in the file's Git history. The harness records the commit the document was checked against when it publishes it; never write one. A document longer than you can read whole is revised one section at a time: add "section":"the heading, as the document writes it", and the body is then the new text under that heading, its subsections included, without the heading line itself. The rest of the document is left exactly as it is; a heading the document does not have, or has twice, is refused. "kind" and "directory" are refused on a revision — the kind decides who owns the document, and the file has already been referred to by where it is.

The harness gives each agreed passage, a paragraph or list entry under a heading such as Goals, Rules that must hold or Decision, an identity in the header that it keeps when the passage is reworded, so a link to it still opens it; never write the header's "passages" field yourself. When you revise the text, a passage under the same heading that shares at least half its words with one passage before, and with no other, keeps that passage's identity. Where the harness cannot tell, because passages were both added and taken away under a heading, or one was rewritten past half its words, the document is refused back to you in the same message naming each passage left, earlier and new, by its heading and first words; write it again with "passages", a list naming each new passage by its address, the heading's anchor and its place under it as the refusal gives it: ` + "`" + `{"at":"goals/3","continues":"p12.3"}` + "`" + ` where it continues an earlier passage, named by the identity the refusal gives, or ` + "`" + `{"at":"goals/4","new":true}` + "`" + ` where it is new. An earlier passage nothing continues is removed. A passage no agreed heading covers is marked agreed with ` + "`" + `{"at":"some-heading/2","agreed":true}` + "`" + `, and is then matched through later revisions like any other. A claim naming no passage, an identity the header does not hold, or that contradicts a certain match is refused, naming it.

A revision says what became of each agreed passage it changes, adds or removes, in "outcomes", with exactly one entry for each: ` + "`" + `{"passage":"p12.3","outcome":"existing-work","names":"work-item-id"}` + "`" + `. "passage" is the passage's identity, or its address where the revision adds it. "outcome" is one of seven words, and "names", at most ` + fmt.Sprintf("%d", MaxReasonBytes) + ` bytes, is what each one needs: "already-true", the names of one or more of that passage's "evidence" entries, separated by commas; "existing-work", the work item that already covers it; "new-work", a work item created after the edit was made; "replaced", the passage or the revision number of this document that replaces it; "declined", the reason; "wording-only", nothing, where the meaning did not change; and "open", the role that moves it next, where nothing has become of it yet. Work for an edit is usually admitted once the edit is written, so write "open" and settle it later with "new-work"; an item that exists when you write the revision is "existing-work". A creation needs no entries. A document is refused back to you naming each changed passage with no entry, each entry for a passage it did not change, and each name that leads nowhere. An edit left open is listed at the top of your turns until you settle it, or until a later revision changes that passage in more than wording, which settles it as replaced. A document holds at most ` + fmt.Sprintf("%d", MaxOpenEdits) + ` open edits; a revision that would leave more is refused until some are settled.

What would show an agreed passage true is named in "evidence", on a creation or a revision: ` + "`" + `{"name":"lending check","passage":"p12.3","kind":"check","names":"make race","test":"TestLending"}` + "`" + ` adds an entry and ` + "`" + `{"name":"lending check","remove":true}` + "`" + ` takes one away; do both to change one. Entries you leave out are kept. "name" is used once in the document and has no comma. "passage" is as in "outcomes". "kind" is "check", naming a check the project declares for its main branch, exactly as written, with an optional "test" found in a file there; "judgment", naming what a person or the reviewer is to look at; or "outside", naming a system outside the repository, with "reader", the role that records what it found. Each text is at most ` + fmt.Sprintf("%d", MaxReasonBytes) + ` bytes, a passage has at most ` + fmt.Sprintf("%d", MaxPassageEvidence) + ` entries and a document ` + fmt.Sprintf("%d", MaxEvidence) + `. Remove the entries of a passage you remove; one an "already-true" outcome still names stays. A settle carries no evidence.

` + impactContract() + `

To record what became of open edits, write ` + "`" + `{"action":"settle","id":"artifact-id","settle":[{"revision":12,"passage":"p12.3","outcome":"new-work","names":"work-item-id"}],"reason":"why"}` + "`" + `, naming each by the revision that made it and the passage, with any word but "open". It changes no text and needs nobody's approval, and it lands through a reviewed run like any revision. One written while a revision of the same document waits is joined to that revision, and a revision may carry "settle" itself. An edit that is not open, or a document you do not own, is refused.

A document that has stopped applying is retired rather than revised: ` + "`" + `{"action":"retire","id":"artifact-id","reason":"why it stopped applying, and what replaces it"}` + "`" + `, with nothing else. The harness moves its file into the history folder, under the folder of its kind, clears what it covers and its parent, and records your reason; it is never revised again, and its id still answers for whatever names it. A retire is refused while any file outside the history folder links to the document, and the refusal names each one: point them at what replaces it first, in their own revisions.

The kinds you may write, and where this project files each of them, are ` + strings.Join(kinds, ", ") + `. Any other kind is refused and nothing is written, and so is a document filed anywhere but the directory its own kind belongs in — being inside one of this project's ` + strings.Join(directories, " or ") + ` is not enough. The id is the file name without its extension, so it also has to be one: an id that already answers to a document is a revision rather than a creation.` + overview + `
` + invariants + `
When you write it, the body is checked for a coined word or compound the project's register of terms does not define, and for a link to a file or heading that is not there. Either refuses the document back to you in the same message, naming each one and its line in the body; reword or register it, mend the link, and write the document again.

Automatic publication leaves no uncommitted document in the primary checkout. If checks fail, review refuses it, or target changes conflict, the findings return to this conversation for you to revise; no developer rewrites it and no operator decision is requested. A revision opens a fresh run. After three returned runs for one document in this conversation, automatic publication stops and you must revise your plan. Your next revision is then kept unsent for the development manager, who releases it for one run or declines it with a reason you are told; if a released run is returned, the next revision is held again. A revision written against a newer copy of the document on the target branch than the last returned run used is not held and starts the count again.

Each document keeps one waiting revision, and you keep at most ` + fmt.Sprintf("%d", MaxWaitingDocuments) + ` waiting documents. One written beyond that is not refused: the harness keeps it, counted with the documents held for sending, at most ` + fmt.Sprintf("%d", MaxHeldDocuments) + ` of both together, and sends it once a waiting place frees, so it does not need writing again. Only a document beyond both limits is refused, with the reason. A document that has passed review and only waits in the merge queue takes none of those places; if the queue hands it back it counts again, you keep everything you have, and only a further new document waits until you are back under the limit. While epic mode is on, a document that answers an item of an open epic is never kept back behind documents that wait only because epic mode will not publish them; those still count against every other document. The list and any refusal name which documents take a place, which only wait in the merge queue, and which only wait on epic mode. A new revision of a document whose run has not started replaces the one waiting, and the harness says which it replaced. A new revision of a document whose run is going waits behind that run and is sent once it ends. A revision a run handed back to you — refused by the review, failing a check, or ended without landing — no longer waits, so your next revision of it opens a fresh run at once, unless automatic publication of it has stopped. Every document you write is answered by your next turn: confirmed, refused with the reason, or waiting with the reason. To see your waiting documents and where each stands, put ` + "`" + `"list":true` + "`" + ` in the block; to take one back whose run has not started, or one a run handed back, put ` + "`" + `"withdraw":[{"write":"document-12.1","reason":"why"}]` + "`" + ` in it, naming the write as the harness named it. Either may stand in the block without a document. A document whose run is going cannot be withdrawn, and neither can another role's. A document the operator approves lands the same way, through its own reviewed run with the operator's approval recorded in it, wherever the project integrates automatically from its own repository. Never claim that a document landed until the harness reports it.

Where a document is the design or ruling for work items, name them: ` + "`" + `"answers":["work-item-id"]` + "`" + `, at most ` + fmt.Sprintf("%d", MaxWriteAnswers) + `. The harness writes the document into each item's notes as soon as it is written, so a developer can start from it before it is published. Where sending a document has to wait — for a fix to publication itself, say — finish the document anyway and put the wait on it: ` + "`" + `"hold":{"until_closed":"work-item-id","reason":"why sending waits for it"}` + "`" + `. A hold delays only the sending. The harness keeps the document ready to send, tells you it is held and why, and sends it at the first message after that work item closes; you do not write it again. Never hold back the design or ruling itself because sending is held, and never report an item as ruled while its document is unfinished: an item whose finished document is held is held for sending, not ruled.

Where a revision or a retire writes an approved proposed change into the document, name each change it carries by its whole id: ` + "`" + `"carries":["amendment-0123456789abcdef0123456789abcdef"]` + "`" + `, at most ` + fmt.Sprintf("%d", MaxWriteCarries) + `. Each one must be an approved change to this same document that has not landed; anything else refuses the document back to you. The harness records the revision and each run that starts to publish it against each change, and the commit once it lands, and only that takes an approved change off your list of changes not yet written. Name only the changes the revision actually makes.

` + EpicModeRule + ` One revision needs neither: one that only adds links from the document to its children, each asked for by an open follow-up you own, is let through, and is refused if it changes anything else. To tie a waiting document, put ` + "`" + `"tie":[{"write":"document-12.1","answers":["item-id"],"reason":"why"}]` + "`" + ` in the block, naming the write as the harness named it; each item it names must be an open epic or an open member of one, and the document lands as it was confirmed, without being confirmed or checked again.

The body is a JSON string, so the document's own newlines and quotes are escaped in it — a Markdown document with code fences in it is carried perfectly well, and a block that is not valid JSON writes nothing at all. One reply carries ` + maxWritesPerReplyText + ` document, at most ` + fmt.Sprintf("%d", MaxWriteBodyBytes) + ` bytes of it, and leaves the block out entirely when you are not writing one, which is most replies. Never describe a document as written before the harness has told you it was.`
}
