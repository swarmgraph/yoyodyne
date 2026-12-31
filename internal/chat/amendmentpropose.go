package chat

// A role proposing, from its conversation, a change to a document another role
// owns, with the block a developer's run proposes one with (internal/amendment).
//
// The proposal goes on the same log a run's does, and its owner decides it the
// same way. One thing is a conversation's own: the operator may ask for one edit
// twice, once in the conversation and once on the document's page. A proposal
// that asks for what one of the role's own undecided proposals already asks for
// is not recorded a second time. The role is told which one it joined while the
// message is still being answered, so where it meant something different it sends
// the proposal again naming the waiting one, and both are kept.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/amendment"
	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// maxAmendmentHandBacks is how many times one message hands back proposals that
// were not recorded as sent, so a role sending the same one again and again
// cannot go round for ever. Past it the result waits for the next turn.
const maxAmendmentHandBacks = 2

// amendmentRecorder keeps a proposed change. The log a conversation decides
// proposals in satisfies it; one that does not can decide and not propose.
type amendmentRecorder interface {
	Append(proposal amendment.Proposal) error
}

// ProposedAmendment is what became of one change a reply proposed: recorded,
// joined to the undecided proposal that already asks for it, or neither, with
// why.
type ProposedAmendment struct {
	Artifact string `json:"artifact"`
	Change   string `json:"change"`
	// ID is the proposal as recorded, or the one it joined.
	ID       string `json:"id,omitempty"`
	Recorded bool   `json:"recorded"`
	Joined   bool   `json:"joined,omitempty"`
	// Waiting is the change the proposal it joined asks for.
	Waiting string `json:"waiting,omitempty"`
	Failure string `json:"failure,omitempty"`
}

// AmendmentProposalError reports an amendment block the harness could not read.
// Nothing in it was proposed to anybody.
type AmendmentProposalError struct {
	Err error
}

func (e *AmendmentProposalError) Error() string {
	return "the reply carried a proposed change to a document that the harness cannot read: " + e.Err.Error()
}

func (e *AmendmentProposalError) Unwrap() error { return e.Err }

// proposeAmendmentsWithoutToolAudit records each change a reply proposed. A
// refusal is an outcome the role is told, and never a failed turn.
func (s *Session) proposeAmendmentsWithoutToolAudit(ctx context.Context, entries []amendment.Entry) []ProposedAmendment {
	outcomes := make([]ProposedAmendment, 0, len(entries))
	waiting, unread := s.waitingAmendments()
	for _, entry := range entries {
		outcome := ProposedAmendment{Artifact: strings.TrimSpace(entry.Artifact), Change: strings.TrimSpace(entry.Change)}
		if err := unread; err != nil {
			outcome.Failure = singleLine(err.Error(), maxTrackerFailureBytes)
		} else if err := s.proposeAmendment(ctx, entry, waiting, &outcome); err != nil {
			outcome.Failure = singleLine(err.Error(), maxTrackerFailureBytes)
		}
		outcomes = append(outcomes, outcome)
	}
	return outcomes
}

func (s *Session) proposeAmendment(ctx context.Context, entry amendment.Entry, waiting []amendment.Proposal, outcome *ProposedAmendment) error {
	documents, ok := s.options.Documents.(editedDocuments)
	if !ok {
		return errors.New("this conversation has no documents to find the one it names in")
	}
	set, err := documents.Load()
	if err != nil {
		return fmt.Errorf("load the recorded documents: %w", err)
	}
	collected, err := amendment.Collect([]amendment.Entry{entry}, amendment.Attribution{
		Role:  s.state.Role,
		Agent: s.options.Agent,
		// A conversation has no run, so its own identifier is what the proposal
		// leads back to, as a report's does.
		RunID:        s.state.ConversationID,
		ProductID:    s.options.ProductID,
		RepositoryID: s.options.RepositoryID,
	}, set, func(entry amendment.Entry) error { return s.accountForProposal(ctx, documents, set, entry) }, s.options.clock().Now())
	if err != nil {
		return err
	}
	proposal := collected[0]
	outcome.Artifact = proposal.Artifact
	if joined, found := joinedProposal(waiting, proposal); found {
		outcome.ID, outcome.Joined, outcome.Waiting = joined.ID, true, joined.Change
		return nil
	}
	if err := s.options.Amendments.(amendmentRecorder).Append(proposal); err != nil {
		return err
	}
	outcome.ID, outcome.Recorded = proposal.ID, true
	return nil
}

// waitingAmendments is what this role has proposed that nobody has decided, or
// why nothing can be proposed from this conversation: a log that cannot be read
// cannot say what a new proposal would repeat.
func (s *Session) waitingAmendments() ([]amendment.Proposal, error) {
	if _, records := s.options.Amendments.(amendmentRecorder); !records {
		return nil, errors.New("nothing records proposed changes for this conversation")
	}
	records, err := s.options.Amendments.List()
	if err != nil {
		return nil, fmt.Errorf("read the changes already proposed: %w", err)
	}
	var mine []amendment.Proposal
	for _, proposal := range amendment.Pending(records) {
		if proposal.Role == s.state.Role {
			mine = append(mine, proposal)
		}
	}
	return mine, nil
}

// joinedProposal is the waiting proposal that already asks for what a new one
// does, the likeliest where several do. A new one whose reasons name the waiting
// one has said it is a different change, and joins nothing.
func joinedProposal(waiting []amendment.Proposal, proposed amendment.Proposal) (amendment.Proposal, bool) {
	var joined amendment.Proposal
	best := 0.0
	for _, recorded := range waiting {
		if strings.Contains(proposed.Why, recorded.ID) {
			continue
		}
		if likeness := amendment.Likeness(recorded, proposed); likeness >= amendment.RestatementLikeness && likeness > best {
			joined, best = recorded, likeness
		}
	}
	return joined, best > 0
}

// accountForProposal holds a proposal's account of what its change affects to
// what the harness finds depends on the passages it names, as a run's is held.
func (s *Session) accountForProposal(ctx context.Context, documents editedDocuments, set artifact.Set, entry amendment.Entry) error {
	document, _ := set.Find(strings.TrimSpace(entry.Artifact))
	var work []readmodel.OverlappedWork
	if s.options.OverlappedWork != nil {
		revision := runstate.PendingWrite{Action: string(artifact.WriteRevise), Artifact: document.ID, Body: entry.Change, Reason: entry.Why}
		var err error
		if work, err = s.options.OverlappedWork(ctx, revision.RecordRevisedPath(document.Path)); err != nil {
			return fmt.Errorf("the admitted work the change overlaps could not be read, so its account of what it affects could not be checked: %w", err)
		}
	}
	affected, err := readmodel.AffectedByProposal(documents, document.ID, entry.Impact, work)
	if err != nil {
		return err
	}
	return errors.Join(entry.Impact.AnswerProblems(affected)...)
}

// handBackProposals gives the role what became of its proposals. One that was
// not recorded as sent is handed back within the message, so a different change
// taken for a repeat can be sent again before the message ends.
func (s *Session) handBackProposals(m *messageRounds, r *replyRound, outcomes []ProposedAmendment) error {
	result := renderProposedAmendmentResults(outcomes)
	for _, outcome := range outcomes {
		if !outcome.Recorded && m.amendmentHandBacks < maxAmendmentHandBacks {
			m.amendmentHandBacks++
			r.undelivered += result
			return nil
		}
	}
	return s.handBackOrCarry(r, result)
}

func renderProposedAmendmentResults(outcomes []ProposedAmendment) string {
	var rendered strings.Builder
	rendered.WriteString("# Changes you proposed to documents you do not own\n\n")
	for _, outcome := range outcomes {
		switch {
		case outcome.Recorded:
			fmt.Fprintf(&rendered, "- %s: recorded as %s, waiting for its owner to decide. Nothing in the document has changed.\n", outcome.Artifact, outcome.ID)
		case outcome.Joined:
			fmt.Fprintf(&rendered, "- %s: not recorded a second time. Your proposal %s is undecided and reads as asking for the same change: “%s” Where yours is a different change, send it again with that identifier in its \"why\", saying how it differs, and both are kept. Otherwise there is nothing more to send; tell the operator the change is already waiting.\n", outcome.Artifact, outcome.ID, singleLine(outcome.Waiting, amendment.MaxTextBytes))
		default:
			fmt.Fprintf(&rendered, "- %s: not recorded, and nobody was asked: %s\n", outcome.Artifact, outcome.Failure)
		}
	}
	rendered.WriteString("\n")
	return rendered.String()
}

// reportProposedAmendments tells the operator what the role proposed.
func (s *Session) reportProposedAmendments(out io.Writer, reply Reply) {
	title := RoleTitle(s.state.Role)
	for _, outcome := range reply.ProposedAmendments {
		switch {
		case outcome.Recorded:
			fmt.Fprintf(out, "the %s proposed a change to %s (%s); its owner decides it\n\n", title, outcome.Artifact, outcome.ID)
		case outcome.Joined:
			fmt.Fprintf(out, "the %s's change to %s is already proposed and waiting (%s), so it was not recorded twice\n\n", title, outcome.Artifact, outcome.ID)
		default:
			fmt.Fprintf(out, "the change the %s proposed to %s was not recorded: %s\n\n", title, outcome.Artifact, outcome.Failure)
		}
	}
}

// amendmentProposalContract is what a role holding amendment.propose is told
// about proposing a change from its conversation.
const amendmentProposalContract = `# Proposing a change to a document you do not own

The designs, the specifications and the decision records are the architect's, and the brief, the goals and the rest of the product home are the Lead Product Manager's. Where the operator asks you for an edit to a document that is not yours, or you believe one is wrong, propose the change to its owner, by ending your reply with at most one block of this shape, before any report block:

` + "```" + `yoyodyne-amendment
{"proposals":[{"artifact":"artifact-id","change":"what should become true of the document, naming the passage it is to","why":"what makes the case for it"}]}
` + "```" + `

One block carries at most three proposals. "artifact" is the document's identifier. In "change", name the passage it is to by its identity, such as p12.3, or its address where it has none, with the words the operator asked for where he gave them, so the document's page can show him that a change to that passage waits. "intent" is optional and matters only on the brief and the goals. "impact" is optional and has the same shape as on a revision; leave it out where the change is wording only.

Proposing changes no document: the owner decides it, and makes the change where it approves it. The harness records each proposal and tells you its identifier, or why it was refused; until it has, do not say one was made. A change that one of your undecided proposals already asks for is not recorded twice. You are told which one it joined, and where yours is a different change you send it again with that identifier in "why".`
