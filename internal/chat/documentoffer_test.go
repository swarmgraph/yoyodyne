package chat

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// heldBehindDesign is the architect's conversation holding a revision of a
// design behind its earlier revision, whose run is still publishing, saved as
// the message that wrote it left it. It returns the conversation's options, so
// a later process can open it, the publisher, and the held revision's id.
func heldBehindDesign(t *testing.T) (Options, *sendingPublisher, string) {
	t.Helper()
	provider := &fakeBackend{}
	options, _ := documentOptions(t, provider)
	options.Role, options.Agent = domain.RoleArchitect, string(domain.RoleArchitect)
	options.DocumentPolicy = artifact.Policy{Designs: domain.ApprovalAutomatic}
	publisher := &sendingPublisher{standingPublisher: &standingPublisher{standings: map[string]runstate.DocumentStanding{
		"document-0.1": running("run-1"),
	}}}
	options.DocumentPublisher = publisher
	session := openTestSession(t, options)
	design := func(body string) artifact.Write {
		return artifact.Write{Action: artifact.WriteCreate, ID: "recovery-design", Kind: artifact.KindDesign, Title: "Recovery design", Directory: "docs/designs", Body: body, Reason: "how a stopped run is recovered"}
	}
	first := design("# Recovery design\n\nWhat happens to a stopped run.\n")
	candidate, automatic, err := options.Documents.(confirmationPreparer).PrepareConfirmation(domain.RoleArchitect, first, options.DocumentPolicy, "confirmed under policy", fixedClock{}.Now())
	if err != nil || !automatic {
		t.Fatalf("PrepareConfirmation() = %v, %v", automatic, err)
	}
	session.writes = append(session.writes, &writeRecord{pending: PendingWrite{
		ID: "document-0.1", ConversationID: session.state.ConversationID, Turn: 1, Write: first,
		Publication: &runstate.DocumentPublication{
			Candidate: candidate, WriteID: "document-0.1", ConversationID: session.state.ConversationID, Turn: 1, Owner: domain.RoleArchitect,
			AuthorBackend: string(domain.BackendClaudeCode), AuthorModel: "opus",
		},
	}})
	if err := session.record(); err != nil {
		t.Fatal(err)
	}
	// The role writes the revision in a message of its own, whose document step
	// holds it back behind run-1.
	block, err := json.Marshal(map[string][]artifact.Write{"documents": {design("# Recovery design\n\nWhat happens to a stopped run, revised.\n")}})
	if err != nil {
		t.Fatal(err)
	}
	provider.results = []backendapi.RunResult{{SessionID: "session-1", ResolvedModel: "opus", FinalText: "Here is the revision.\n\n" + artifact.WriteFence + "\n" + string(block) + "\n```\n"}}
	if _, err := session.Send(context.Background(), "Revise the recovery design."); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	held := latestRecord(session)
	if held.pending.Publication != nil || held.pending.WaitsBehind == "" {
		t.Fatalf("revision = %+v, want it held back behind run-1; the role was told %q", held.pending, session.state.PendingTrackerResults)
	}
	revision := held.pending.ID
	return options, publisher, revision
}

// offerWithNoTurn opens the conversation in a later process on a provider that
// fails any call, runs the document step a message starts with, and opens it
// again to read back what was saved. It fails the test if the provider was
// asked anything.
func offerWithNoTurn(t *testing.T, options Options) *Session {
	t.Helper()
	provider := &fakeBackend{}
	options.Backend = provider
	if err := openTestSession(t, options).PublishDocuments(context.Background()); err != nil {
		t.Fatalf("PublishDocuments() error = %v", err)
	}
	if len(provider.requests) != 0 {
		t.Fatalf("the offer asked the provider %d times, want none", len(provider.requests))
	}
	return openTestSession(t, options)
}

func savedWrite(t *testing.T, session *Session, id string) PendingWrite {
	t.Helper()
	for _, record := range session.writes {
		if record.pending.ID == id {
			return record.pending
		}
	}
	t.Fatalf("the saved conversation holds no write %s", id)
	return PendingWrite{}
}

// Once the run ahead of it lands, a revision whose kind the approval settings
// give to the harness is confirmed and sent by the document step alone, with
// no turn of its writer and no call to the provider, and the conversation is
// saved saying so.
func TestAnAutomaticRevisionHeldBehindARunIsConfirmedAndSentWithNoTurnOnceThatRunEnds(t *testing.T) {
	t.Parallel()

	options, publisher, revision := heldBehindDesign(t)
	publisher.standings["document-0.1"] = runstate.DocumentStanding{RunID: "run-1", Started: true, Delivery: runstate.DocumentDelivery{RunID: "run-1", Settled: true, Landed: true, Passed: true, Detail: "landed\n"}}

	saved := savedWrite(t, offerWithNoTurn(t, options), revision)
	if saved.Publication == nil || saved.WaitsBehind != "" {
		t.Fatalf("saved revision = %+v, want it confirmed and no longer held back", saved)
	}
	sent := false
	for _, document := range publisher.sent {
		sent = sent || document.WriteID == revision
	}
	if !sent {
		t.Fatalf("sent %d documents and not %s, want its reviewed run asked for", len(publisher.sent), revision)
	}
}

// A revision whose kind needs a person is not confirmed by the step, whatever
// held it back: it is left for the operator, unsent, exactly as a message
// leaves it.
func TestARevisionThatNeedsAPersonIsLeftForTheOperatorWithNoTurn(t *testing.T) {
	t.Parallel()

	options, publisher, revision := heldBehindDesign(t)
	publisher.standings["document-0.1"] = runstate.DocumentStanding{RunID: "run-1", Started: true, Delivery: runstate.DocumentDelivery{RunID: "run-1", Settled: true, Landed: true, Passed: true, Detail: "landed\n"}}
	options.DocumentPolicy = artifact.Policy{Designs: domain.ApprovalHuman}

	saved := savedWrite(t, offerWithNoTurn(t, options), revision)
	if saved.Publication != nil || !saved.recorded().AwaitsDecision() {
		t.Fatalf("saved revision = %+v, want it unconfirmed and waiting for the operator", saved)
	}
	for _, document := range publisher.sent {
		if document.WriteID == revision {
			t.Fatalf("the revision that needs a person was sent: %+v", document)
		}
	}
}

// While the run ahead of it is still going, the step leaves the revision held
// back and sends nothing.
func TestARevisionStillBehindARunIsLeftHeldBackWithNoTurn(t *testing.T) {
	t.Parallel()

	options, publisher, revision := heldBehindDesign(t)
	before := len(publisher.sent)

	saved := savedWrite(t, offerWithNoTurn(t, options), revision)
	if saved.Publication != nil || saved.WaitsBehind == "" {
		t.Fatalf("saved revision = %+v, want it still held back behind run-1", saved)
	}
	for _, document := range publisher.sent[before:] {
		if document.WriteID == revision {
			t.Fatalf("the revision still behind a running run was sent")
		}
	}
}
