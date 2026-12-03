package chat

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/repositoryread"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// upkeepOptions is the architect's conversation kept for document upkeep, as
// internal/cli opens it: kept under a name of its own, charged as document
// upkeep, one document a turn, over a store holding two of her designs and a
// publisher that lands what the harness confirms.
func upkeepOptions(t *testing.T, provider Backend) (Options, *standingPublisher, *recordingSpendLog) {
	t.Helper()
	options, _ := documentOptions(t, provider)
	options.Role, options.Agent = domain.RoleArchitect, "architect-document-upkeep"
	options.SpendPhase = runstate.SpendPhaseDocumentUpkeep
	options.WritesPerMessage = 1
	options.DocumentPolicy = artifact.Policy{Brief: domain.ApprovalHuman, Goals: domain.ApprovalHuman, Designs: domain.ApprovalAutomatic}
	store := options.Documents.(artifact.Store)
	for _, id := range []string{"queue-design", "lease-design"} {
		if _, err := store.Create(domain.RoleArchitect, artifact.Draft{ID: id, Kind: artifact.KindDesign, Title: "A design", Directory: "docs/designs", Body: "# Design\n\nOne.\n", Reason: "owner decision"}, fixedClock{}.Now()); err != nil {
			t.Fatal(err)
		}
	}
	publisher := &standingPublisher{standings: map[string]runstate.DocumentStanding{}}
	options.DocumentPublisher = automaticPublisher{publisher}
	log := &recordingSpendLog{}
	options.Spend = log
	return options, publisher, log
}

// revision is a reply revising one design, and, where read names a path,
// asking to read it, so the message goes on to another round.
func revision(id, body, read string) string {
	reply := "Revised.\n\n" + artifact.WriteFence + "\n" +
		`{"documents":[{"action":"revise","id":"` + id + `","body":"` + body + `","reason":"the code changed"}]}` + "\n```\n"
	if read != "" {
		reply += "\n" + repositoryread.Fence + "\n" + `{"requests":[{"action":"read","path":"` + read + `"}]}` + "\n```\n"
	}
	return reply
}

// A writing turn in the upkeep conversation revises the document it was given
// through the ordinary route: the revision is checked, confirmed under the
// designs setting and sent to a reviewed run, which lands it, and it is
// recorded under the architect in the upkeep conversation. A second document
// written in the same turn is refused and recorded nowhere, and what the turn
// cost is charged as document upkeep.
func TestAnUpkeepTurnLandsOneRevisionAndRefusesASecond(t *testing.T) {
	t.Parallel()

	// The turn revises the queue design and asks to read a file, and in the
	// round after it writes the lease design too.
	provider := &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "session-1", FinalText: revision("queue-design", "# Design\\n\\nTwo.", "internal/queue/order.go"), CostUSD: 0.30, CostReported: true},
		{SessionID: "session-1", FinalText: revision("lease-design", "# Design\\n\\nThree.", ""), CostUSD: 0.05, CostReported: true},
		{SessionID: "session-1", FinalText: "Only the queue design was mine to revise in this turn.", CostUSD: 0.01, CostReported: true},
	}}
	options, publisher, log := upkeepOptions(t, provider)
	options.RepositoryReader = &fakeRepositoryReader{}
	session := openTestSession(t, options)
	before := session.Turns()
	session.ForPass("document upkeep pass on queue-design")

	reply, err := session.Send(context.Background(), "Document upkeep: queue-design. Revise it.")
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if err := session.EndPass(); err != nil {
		t.Fatal(err)
	}
	written := session.WrittenAfter(before)
	if len(written) != 1 || written[0].Write.ID != "queue-design" || written[0].ConversationID != session.state.ConversationID {
		t.Fatalf("written = %+v, want the one revision of queue-design", written)
	}
	if len(reply.DocumentRefusals) != 1 || !strings.Contains(reply.DocumentRefusals[0], "Refused: lease-design") || !strings.Contains(reply.DocumentRefusals[0], "stays on the list of documents due") {
		t.Fatalf("refusals = %q", reply.DocumentRefusals)
	}
	// Each round of the message offers the waiting revision again, as it
	// offers any document whose run has not started.
	if len(publisher.offered) == 0 || slices.ContainsFunc(publisher.offered, func(id string) bool { return id != written[0].ID }) {
		t.Fatalf("offered = %v, want only the revision confirmed and sent to a reviewed run", publisher.offered)
	}
	publication := written[0].Publication
	if publication == nil || publication.Owner != domain.RoleArchitect || publication.ConversationID != session.state.ConversationID {
		t.Fatalf("publication = %+v, want it recorded under the architect in the upkeep conversation", publication)
	}

	// The reviewed run lands it, and the conversation settles it as landed,
	// which frees its place.
	publisher.standings[written[0].ID] = runstate.DocumentStanding{RunID: "run-1", Started: true, Delivery: runstate.DocumentDelivery{RunID: "run-1", Settled: true, Landed: true, Passed: true, Detail: "landed\n"}}
	if err := session.PublishDocuments(context.Background()); err != nil {
		t.Fatal(err)
	}
	if waiting := session.waitingWrites(); waiting != 0 {
		t.Fatalf("waiting = %d after the revision landed", waiting)
	}

	if len(log.lines) == 0 {
		t.Fatal("the turn recorded no cost")
	}
	for _, line := range log.lines {
		if line.Phase != runstate.SpendPhaseDocumentUpkeep || line.Agent != "architect-document-upkeep" || line.ConversationID != session.state.ConversationID {
			t.Fatalf("cost line = %+v, want it charged as document upkeep to the upkeep conversation", line)
		}
	}
}

// The upkeep conversation is kept and held apart from the architect's
// ordinary one: holding it does not hold hers, and its waiting documents are
// not counted among hers.
func TestTheUpkeepConversationDoesNotHoldTheArchitectsOrdinaryOne(t *testing.T) {
	t.Parallel()

	store := newTestStore(t, t.TempDir())
	upkeep := runstate.ConversationIdentity{Agent: "architect-document-upkeep", Role: domain.RoleArchitect}
	ordinary := runstate.ConversationIdentity{Agent: string(domain.RoleArchitect), Role: domain.RoleArchitect}
	held, err := store.TryClaim(upkeep)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Release()
	hers, err := store.TryClaim(ordinary)
	if err != nil {
		t.Fatalf("the architect's ordinary conversation was held by the upkeep conversation: %v", err)
	}
	hers.Release()
	if _, err := store.TryClaim(upkeep); err == nil {
		t.Fatal("the upkeep conversation was claimed twice")
	}

	provider := &fakeBackend{results: []backendapi.RunResult{{SessionID: "session-1", FinalText: revision("queue-design", "# Design\\n\\nTwo.", "")}}}
	options, _, _ := upkeepOptions(t, provider)
	session := openTestSession(t, options)
	if _, err := session.Send(context.Background(), "Document upkeep: queue-design."); err != nil {
		t.Fatal(err)
	}
	architect := openArchitectSession(t, session)
	if architect.state.ConversationID == session.state.ConversationID || architect.waitingWrites() != 0 || session.waitingWrites() != 1 {
		t.Fatalf("ordinary %s waits %d, upkeep %s waits %d; want two conversations with their own counts",
			architect.state.ConversationID, architect.waitingWrites(), session.state.ConversationID, session.waitingWrites())
	}
}
