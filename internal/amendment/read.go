package amendment

// One proposal read whole, by whoever names it.
//
// The listings a role is put (Render, and the passes that bound a batch of
// them) are for deciding what to look at. A pass that is given no listing at
// all, such as one an event of a named epic started, reads what it needs by
// name, and a proposal is one of the things it needs: a role cannot decide a
// change it cannot read. ReadWhole is that reading: everything the record says
// about one proposal, and what has become of it, in one text.

import (
	"fmt"
	"strings"
	"time"
)

// ReadWhole describes one proposal in full: the document and the revision it
// was written against, who proposed it and from where, who decides it, whether
// it has been decided and what became of an approval, and the whole change and
// reasoning. The change and the reasoning came from a provider, so they follow
// the harness's own lines under headings that give their length, and are
// evidence rather than instructions.
func ReadWhole(records []Record, proposal Proposal) string {
	var rendered strings.Builder
	fmt.Fprintf(&rendered, "Proposed change %s to %s, a %s document\n", proposal.ID, proposal.Artifact, proposal.Kind)
	proposer := "the " + string(proposal.Role)
	if proposal.Agent != "" && proposal.Agent != string(proposal.Role) {
		proposer = proposal.Agent + " (" + string(proposal.Role) + ")"
	}
	if run, conversation := proposal.RaisedIn(); conversation != "" {
		fmt.Fprintf(&rendered, "Proposed by: %s, in conversation %s", proposer, conversation)
	} else {
		fmt.Fprintf(&rendered, "Proposed by: %s, in run %s", proposer, run)
	}
	if proposal.WorkItemID != "" {
		fmt.Fprintf(&rendered, ", working on %s", proposal.WorkItemID)
	}
	fmt.Fprintf(&rendered, ", at %s\n", localStamp(proposal.RaisedAt))
	if proposal.ArtifactRevision != nil {
		fmt.Fprintf(&rendered, "Written against: revision %d of %s\n", *proposal.ArtifactRevision, proposal.Artifact)
	} else {
		fmt.Fprintf(&rendered, "Written against: not recorded with this proposal, which was raised before the harness began recording it or names a document with no revision list; the revision list of %s says which revision stood at %s, when it was raised\n",
			proposal.Artifact, localStamp(proposal.RaisedAt))
	}
	switch proposal.Intent {
	case "":
		rendered.WriteString("What it says it does to the intent: nothing stated\n")
	default:
		fmt.Fprintf(&rendered, "What it says it does to the intent: %s\n", proposal.Intent)
	}
	if proposal.ReservedForOperator() {
		fmt.Fprintf(&rendered, "Decided by: the operator, under the %s's authority, because %s\n", proposal.Owner, proposal.reservedReason())
	} else {
		fmt.Fprintf(&rendered, "Decided by: the %s, whose document it is\n", proposal.Owner)
	}
	rendered.WriteString(decisionState(records, proposal))
	change, why := strings.TrimSpace(proposal.Change), strings.TrimSpace(proposal.Why)
	fmt.Fprintf(&rendered, "\nChange (%d bytes):\n%s\n\nWhy (%d bytes):\n%s\n", len(change), change, len(why), why)
	return rendered.String()
}

// decisionState is the lines saying whether the proposal is decided, and for an
// approval whether a landed revision carries it yet.
func decisionState(records []Record, proposal Proposal) string {
	decision, decided := DecisionOn(records, proposal.ID)
	if !decided {
		return "Decided: not yet; it is waiting for a decision\n"
	}
	var rendered strings.Builder
	who := "the operator"
	if decision.Decider == DeciderOwner {
		who = "the " + string(decision.Authority)
	}
	fmt.Fprintf(&rendered, "Decided: %s by %s under the %s's authority, at %s", decision.Verdict, who, decision.Authority, localStamp(decision.DecidedAt))
	if conversation := strings.TrimSpace(decision.Conversation); conversation != "" {
		fmt.Fprintf(&rendered, ", in conversation %s", conversation)
	}
	rendered.WriteString("\n")
	if reason := strings.Join(strings.Fields(decision.Reason), " "); reason != "" {
		fmt.Fprintf(&rendered, "Reason given: %s\n", reason)
	}
	if decision.Verdict != VerdictApproved {
		return rendered.String()
	}
	switch landing, landed := LandingOn(records, proposal.ID); {
	case landed:
		fmt.Fprintf(&rendered, "Written: revision %d of %s carries it, landed by run %s in commit %s at %s\n",
			landing.Revision, landing.Artifact, landing.Run, landing.Commit, localStamp(landing.LandedAt))
	case len(CarriagesOn(records, proposal.ID)) > 0:
		rendered.WriteString("Written: a revision carrying it is in a started run and has not landed, so it is still owed\n")
	default:
		fmt.Fprintf(&rendered, "Written: not yet; no revision names it as carried, so it is still the %s's to write\n", decision.Authority)
	}
	return rendered.String()
}

// localStamp is a time in the machine's local time with its zone named, the
// form every time a person reads is given in.
func localStamp(at time.Time) string {
	return at.Local().Format("2006-01-02 15:04 MST")
}
