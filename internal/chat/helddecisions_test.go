package chat

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// midTurnDecider is the development manager's conversation over a real store
// holding a writer's conversation, with one revision held for her, that is in
// the middle of a turn.
type midTurnDecider struct {
	store    *runstate.ConversationStore
	provider *fakeBackend
	options  Options
	writer   runstate.ConversationIdentity
	held     string
	hold     *runstate.ConversationHold
}

func newMidTurnDecider(t *testing.T, replies ...string) *midTurnDecider {
	t.Helper()
	provider := &fakeBackend{}
	for _, reply := range replies {
		provider.results = append(provider.results, backendapi.RunResult{SessionID: "session-1", FinalText: reply})
	}
	options := testOptions(t, provider)
	options.Role = domain.RoleDevelopmentManager
	options.Agent = string(domain.RoleDevelopmentManager)
	options.Tracker = &fakeTracker{items: map[string]beads.WorkItem{}}
	options.Reports = &fakeReports{}
	store := options.Store.(*runstate.ConversationStore)
	options.ReturnedDocuments = store
	options.HeldConversations = store.Recorded
	// Opening saves her record, whose header the writer's record copies.
	openTestSession(t, options)
	own, err := store.Load(options.identity())
	if err != nil {
		t.Fatal(err)
	}
	writer := heldConversation()
	writer.SchemaVersion, writer.ProductID, writer.RepositoryID, writer.Backend = own.SchemaVersion, own.ProductID, own.RepositoryID, own.Backend
	writer.ConversationID, writer.Agent = "chat-"+strings.Repeat("a", 32), "architect"
	writer.StartedAt, writer.UpdatedAt = own.StartedAt, own.UpdatedAt
	if err := store.Save(writer); err != nil {
		t.Fatal(err)
	}
	hold, err := store.TryClaim(writer.Identity())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { hold.Release() })
	return &midTurnDecider{store: store, provider: provider, options: options, writer: writer.Identity(), held: writer.ConversationID + "/document-4.1", hold: hold}
}

func (d *midTurnDecider) send(t *testing.T, message string) Reply {
	t.Helper()
	reply, err := openTestSession(t, d.options).Send(context.Background(), message)
	if err != nil {
		t.Fatalf("Send(%q) error = %v", message, err)
	}
	return reply
}

// kept is what her file keeps. Both conversation records are loaded too,
// which reads them strictly: neither may have changed shape.
func (d *midTurnDecider) kept(t *testing.T) []runstate.KeptDocumentDecision {
	t.Helper()
	for _, identity := range []runstate.ConversationIdentity{d.options.identity(), d.writer} {
		if _, err := d.store.Load(identity); err != nil {
			t.Fatalf("the %s's record no longer reads strictly: %v", identity, err)
		}
	}
	kept, err := d.store.KeptDecisions(d.options.identity())
	if err != nil {
		t.Fatal(err)
	}
	return kept
}

// writerDoes changes the writer's record as its own session would once its
// turn ended, and lets its conversation go.
func (d *midTurnDecider) writerDoes(t *testing.T, change func(*runstate.Conversation)) {
	t.Helper()
	d.hold.Release()
	writer, err := d.store.Load(d.writer)
	if err != nil {
		t.Fatal(err)
	}
	change(&writer)
	if err := d.store.Save(writer); err != nil {
		t.Fatal(err)
	}
}

func heldDocumentAction(reference, decision string) string {
	return trackerReply("Deciding it.", `{"action":"held_document","document":"`+reference+`","decision":"`+decision+`","reason":"it answers the missing decision"}`)
}

// A decision made while the writer is mid-turn is kept in her own file and said
// to be, the document leaves her list, a second decision on it is refused as
// decided, and once the writer has carried it out she is told so and the entry
// is dropped, her file with it.
func TestADecisionOnAHeldDocumentMadeMidTurnIsKeptAndReportedOnceCarriedOut(t *testing.T) {
	t.Parallel()

	decider := newMidTurnDecider(t, "", "Noted.", "", "Noted.", "Read.")
	decider.provider.results[0].FinalText = heldDocumentAction(decider.held, "release")
	decider.provider.results[2].FinalText = heldDocumentAction(decider.held, "decline")

	reply := decider.send(t, "Decide the held design.")
	if len(reply.Actions) != 1 || !reply.Actions[0].Applied || !strings.Contains(reply.Actions[0].Summary, "recorded your decision to release document document-4.1") || !strings.Contains(reply.Actions[0].Summary, "carried out when that turn finishes") {
		t.Fatalf("actions = %#v, want the decision recorded and said to wait for the writer's turn", reply.Actions)
	}
	kept := decider.kept(t)
	if len(kept) != 1 || kept[0].Reference() != decider.held || kept[0].Decision.Decision != runstate.DocumentReturnsRelease || kept[0].Artifact != "held-design" {
		t.Fatalf("kept = %+v, want her release in her own file", kept)
	}
	if writer, err := decider.store.Load(decider.writer); err != nil || writer.PendingWrites[0].ReturnsHold.Decision != nil {
		t.Fatalf("the writer's record was written mid-turn: %+v, %v", writer.PendingWrites, err)
	}

	reply = decider.send(t, "Decide it again.")
	if len(reply.Actions) != 1 || reply.Actions[0].Applied || !strings.Contains(reply.Actions[0].Failure, "already decided") {
		t.Fatalf("actions = %#v, want a second decision refused as decided", reply.Actions)
	}
	if prompt := decider.provider.requests[2].Prompt; strings.Contains(prompt, "## Documents held for your decision") {
		t.Errorf("the kept decision's document is offered back to her:\n%s", prompt)
	}

	decider.writerDoes(t, func(writer *runstate.Conversation) {
		decision := kept[0].Decision
		writer.PendingWrites[0].ReturnsHold.Decision = &decision
	})
	decider.send(t, "What is waiting?")
	if prompt := decider.provider.requests[4].Prompt; !strings.Contains(prompt, "Your decision to release document document-4.1 (held-design)") || !strings.Contains(prompt, "was carried out once its writer's conversation finished its turn; it was first found carried out at "+localTime(fixedClock{}.Now())) {
		t.Fatalf("she was not told it was carried out and when:\n%s", prompt)
	}
	if kept := decider.kept(t); len(kept) != 0 {
		t.Fatalf("kept = %+v, want the entry dropped once reported", kept)
	}
	if _, err := os.Stat(filepath.Join(decider.store.Root(), "development-manager.held-decisions")); !os.IsNotExist(err) {
		t.Fatalf("her file is still there once it keeps nothing: %v", err)
	}
}

// A revision the writer replaced during its turn is not decided by her kept
// decision: she is told it was replaced and by what, and the replacement is on
// her list, undecided.
func TestAKeptDecisionOnARevisionReplacedDuringTheTurnIsReportedAndAskedAgain(t *testing.T) {
	t.Parallel()

	decider := newMidTurnDecider(t, "", "Noted.", "Read.")
	decider.provider.results[0].FinalText = heldDocumentAction(decider.held, "decline")
	decider.send(t, "Decide the held design.")

	decider.writerDoes(t, func(writer *runstate.Conversation) {
		writer.PendingWrites[0].ID = "document-5.1"
		writer.PendingWrites[0].Body = "# Held design\n\nThe replacement text."
	})
	decider.send(t, "What is waiting?")
	prompt := decider.provider.requests[2].Prompt
	for _, want := range []string{"Your decision to decline document document-4.1", "was not carried out: its writer replaced it with document-5.1", "on your list of held documents", "## Documents held for your decision", "/document-5.1", "The replacement text."} {
		if !strings.Contains(prompt, want) {
			t.Errorf("her turn does not say %q:\n%s", want, prompt)
		}
	}
	if kept := decider.kept(t); len(kept) != 0 {
		t.Fatalf("kept = %+v, want the entry dropped once reported", kept)
	}
}

// A decision made while the writer's conversation is free is written onto the
// revision directly, and nothing is kept in her file.
func TestADecisionOnAHeldDocumentWhileItsWriterIsFreeIsWrittenDirectly(t *testing.T) {
	t.Parallel()

	decider := newMidTurnDecider(t, "", "Noted.")
	decider.provider.results[0].FinalText = heldDocumentAction(decider.held, "release")
	decider.hold.Release()
	reply := decider.send(t, "Decide the held design.")
	if len(reply.Actions) != 1 || !reply.Actions[0].Applied || !strings.Contains(reply.Actions[0].Summary, "released document document-4.1") {
		t.Fatalf("actions = %#v", reply.Actions)
	}
	if kept := decider.kept(t); len(kept) != 0 {
		t.Fatalf("kept = %+v, want nothing kept", kept)
	}
	writer, err := decider.store.Load(decider.writer)
	if err != nil {
		t.Fatal(err)
	}
	if decided := writer.PendingWrites[0].ReturnsHold.Decision; decided == nil || decided.Decision != runstate.DocumentReturnsRelease {
		t.Fatalf("decision = %+v, want her release written directly", decided)
	}
}
