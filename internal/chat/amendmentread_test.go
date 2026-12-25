package chat

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/amendment"
	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// A pass an event of a named epic started is given none of the proposals
// waiting on the architect, and she reads the one she is asked to decide by
// its id: its whole change and reasoning, who proposed it, the revision it was
// written against, and that it is undecided.
func TestAnEpicEventPassOfTheArchitectReadsAProposalsWholeText(t *testing.T) {
	t.Parallel()
	proposal := testDesignProposal("amendment-366e9e20000000000000000000000001")
	proposal.Artifact = "stopped-runs-design"
	proposal.Agent = "developer-2"
	revision := 4
	proposal.ArtifactRevision = &revision
	proposal.Change = "the stopped-runs design says what the director's watch reads when a run stops, " + strings.Repeat("in full detail, ", 60) + "and ends here"
	proposal.Why = "the watch-and-alert piece needs it before it can be built"
	log := &fakeAmendmentLog{records: []amendment.Record{{Proposal: ptr(proposal)}}}
	provider := &sizedConversationBackend{speakingBackend: &speakingBackend{results: []backendapi.RunResult{
		{SessionID: "pass-1", FinalText: trackerReply("Reading the proposal the event names.", `{"action":"read","amendment":"366e9e20"}`)},
		{SessionID: "pass-1", FinalText: "Read it."},
	}}}
	options := testOptions(t, provider)
	options.Role = domain.RoleArchitect
	options.Agent = string(domain.RoleArchitect)
	options.Amendments = log
	session := openTestSession(t, options)

	session.ForEventPass("architect-pass#1")
	if _, err := session.Send(context.Background(), "An event of epic yoyodyne-ep waits on you: decide amendment 366e9e20."); err != nil {
		t.Fatal(err)
	}
	if err := session.EndPass(); err != nil {
		t.Fatal(err)
	}
	if len(provider.requests) < 2 {
		t.Fatalf("the read was not answered in a second round; requests = %d", len(provider.requests))
	}
	if !strings.Contains(provider.requests[0].SystemPrompt, amendmentReadClause) {
		t.Fatal("the architect was not told how to read a proposal")
	}
	// The pass was not given the proposal, which is why she has to read it.
	if strings.Contains(provider.requests[0].Prompt, "ends here") {
		t.Fatal("the event's pass was given the proposal's text; this test would prove nothing")
	}
	results := provider.requests[1].Prompt
	for _, want := range []string{
		"read proposed change " + proposal.ID + " to stopped-runs-design",
		proposal.Change,
		proposal.Why,
		"Proposed by: developer-2 (developer), in run " + proposal.RunID + ", working on " + proposal.WorkItemID,
		"Written against: revision 4 of stopped-runs-design",
		"Decided by: the architect, whose document it is",
		"Decided: not yet",
	} {
		if !strings.Contains(results, want) {
			t.Errorf("the read did not return %q:\n%s", want, results)
		}
	}
	if _, decided := amendment.DecisionOn(log.records, proposal.ID); decided {
		t.Fatal("reading a proposal decided it")
	}
}

// A read says what became of a decided proposal, and a proposal raised before
// the revision was recorded says so rather than naming one.
func TestReadingADecidedProposalSaysWhatWasDecided(t *testing.T) {
	t.Parallel()
	proposal := testDesignProposal("amendment-aaaaaaaa000000000000000000000003")
	decision := amendment.Decision{SchemaVersion: amendment.SchemaVersion, ProposalID: proposal.ID, Verdict: amendment.VerdictDeclined,
		Authority: domain.RoleArchitect, Decider: amendment.DeciderOwner, Reason: "the design already says this",
		Conversation: "chat-1", DecidedAt: time.Date(2026, 12, 21, 18, 0, 0, 0, time.UTC)}
	log := &fakeAmendmentLog{records: []amendment.Record{{Proposal: ptr(proposal)}, {Decision: &decision}}}
	_, provider := decidingConversation(t, domain.RoleArchitect, log, `{"action":"read","amendment":"`+proposal.ID+`"}`)
	results := provider.requests[1].Prompt
	for _, want := range []string{"Decided: declined by the architect", "Reason given: the design already says this", "Written against: not recorded with this proposal"} {
		if !strings.Contains(results, want) {
			t.Errorf("the read did not return %q:\n%s", want, results)
		}
	}
}

// A read returns at most 8 KiB, and says where it was cut.
func TestAProposalReadIsBoundedAndSaysItWasCut(t *testing.T) {
	t.Parallel()
	proposal := testDesignProposal("amendment-cccccccc000000000000000000000004")
	proposal.Change = strings.Repeat("c", amendment.MaxTextBytes)
	proposal.Why = strings.Repeat("w", amendment.MaxTextBytes)
	log := &fakeAmendmentLog{records: []amendment.Record{{Proposal: ptr(proposal)}}}
	session, _ := decidingConversation(t, domain.RoleArchitect, log)
	outcome := &TrackerOutcome{Action: TrackerAction{Action: actionRead, Amendment: proposal.ID}}
	session.readAmendment(outcome)
	if !outcome.Applied {
		t.Fatalf("the read was not applied: %s", outcome.Failure)
	}
	if len(outcome.Detail) > maxTrackerItemBytes {
		t.Fatalf("the read returned %d bytes, more than %d", len(outcome.Detail), maxTrackerItemBytes)
	}
	if !strings.Contains(outcome.Detail, "[cut at ") {
		t.Fatalf("the read was cut without saying so:\n%s", outcome.Detail[len(outcome.Detail)-200:])
	}
}

// A read names exactly one proposal or one item, and a name that matches no
// proposal is refused with the reason.
func TestAProposalReadNamesOneThing(t *testing.T) {
	t.Parallel()
	for _, action := range []TrackerAction{
		{Action: actionRead, ID: "yoyodyne-1", Amendment: "amendment-aaaaaaaa000000000000000000000001"},
		{Action: actionRead, Report: "report-0123456789abcdef0123456789abcdef", Amendment: "aaaaaaaa"},
	} {
		if err := action.validateSubject(); err == nil {
			t.Errorf("%+v was accepted", action)
		}
	}
	log := &fakeAmendmentLog{}
	session, _ := decidingConversation(t, domain.RoleArchitect, log)
	outcome := &TrackerOutcome{Action: TrackerAction{Action: actionRead, Amendment: "dddddddd"}}
	session.readAmendment(outcome)
	if outcome.Applied || !strings.Contains(outcome.Failure, "no proposed change") {
		t.Fatalf("a read of a proposal nobody raised = applied %v, %q", outcome.Applied, outcome.Failure)
	}
}
