package chat

import (
	"context"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// unnamedMarkGoals is an approved goals document a test revises, and the
// rewording of it each revision carries.
const (
	unnamedMarkGoals    = "# Goals\n\n## Goals\n\n- Ship the thing.\n"
	unnamedMarkReworded = `# Goals\n\n## Goals\n\n- Ship the thing, plainly.`
)

// reviseGoalsReply is a turn revising the goals with the mark and reason given;
// an empty intent leaves the mark out.
func reviseGoalsReply(intent, reason string) string {
	block := `{"documents":[{"action":"revise","id":"v2-goals","body":"` + unnamedMarkReworded + `","reason":"` + reason + `","outcomes":[{"passage":"p0.1","outcome":"wording-only"}]`
	if intent != "" {
		block += `,"intent":"` + intent + `"`
	}
	block += `}]}`
	return "Here is the revision.\n\n" + artifact.WriteFence + "\n" + block + "\n```\n"
}

// unnamedMarkSession is a Lead Product Manager's conversation over an approved
// goals document, whose one turn replies as given.
func unnamedMarkSession(t *testing.T, reply string) (*Session, *fakeBackend) {
	t.Helper()
	provider := &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "session-1", ResolvedModel: "claude-opus-5", FinalText: reply},
		{SessionID: "session-1", ResolvedModel: "claude-opus-5", FinalText: "I will name the item."},
	}}
	options, _ := documentOptions(t, provider)
	store := options.Documents.(artifact.Store)
	if _, err := store.Create(domain.RoleProductManager, artifact.Draft{ID: "v2-goals", Kind: artifact.KindGoals, Title: "V2 goals", Directory: "docs/product", Body: unnamedMarkGoals, Reason: "owner decision"}, fixedClock{}.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Approve("v2-goals", "approved by the operator in conversation", fixedClock{}.Now()); err != nil {
		t.Fatal(err)
	}
	return openTestSession(t, options), provider
}

// A revision marked consistent whose reason names no work item is handed back
// to the Lead Product Manager in the reply that wrote it, saying the reason must
// open with the item, and nothing is left waiting for the operator.
func TestAConsistentRevisionNamingNoItemIsHandedBackToItsWriter(t *testing.T) {
	t.Parallel()

	session, provider := unnamedMarkSession(t, reviseGoalsReply("consistent", "reworded for clarity"))
	reply, err := session.Send(context.Background(), "Reword the goals.")
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if len(reply.DocumentRefusals) != 1 || !strings.Contains(reply.DocumentRefusals[0], "must open with the identifier of the work item that directed it") {
		t.Fatalf("the revision was not handed back saying what it lacks: %q", reply.DocumentRefusals)
	}
	if told := provider.requests[len(provider.requests)-1].Prompt; len(provider.requests) < 2 || !strings.Contains(told, "must open with the identifier of the work item that directed it") {
		t.Fatalf("the Lead Product Manager was not told in the same reply:\n%s", told)
	}
	if waiting := session.Writes(); len(waiting) != 0 {
		t.Fatalf("a revision handed back to its writer is waiting for the operator: %#v", waiting)
	}
}

// A revision marked fundamental, or not marked, is the operator's to approve,
// and still waits for him exactly as before, whatever its reason names.
func TestAFundamentalOrUnmarkedRevisionStillWaitsForTheOperator(t *testing.T) {
	t.Parallel()

	for _, intent := range []string{"fundamental", ""} {
		session, _ := unnamedMarkSession(t, reviseGoalsReply(intent, "reworded for clarity"))
		reply, err := session.Send(context.Background(), "Reword the goals.")
		if err != nil {
			t.Fatalf("%q: Send() error = %v", intent, err)
		}
		if len(reply.DocumentRefusals) != 0 {
			t.Fatalf("%q: the revision was refused: %q", intent, reply.DocumentRefusals)
		}
		if waiting := session.Writes(); len(waiting) != 1 {
			t.Fatalf("%q: %d documents wait for the operator, want 1", intent, len(waiting))
		}
	}
}

// A revision of this kind saved before the refusal at writing, as an older build
// saved it, goes back to its writer at the next message rather than waiting for
// the operator.
func TestASavedConsistentRevisionNamingNoItemIsHandedBackAtTheNextMessage(t *testing.T) {
	t.Parallel()

	write := landedWrite("rules", "# Rules\n\n- Notes are append-only.")
	write.Reason = "rules already given"
	record := &writeRecord{pending: PendingWrite{ID: "document-1.1", Turn: 1, Write: write}}
	session, _ := heldSession(t, nil, record)
	if err := session.PublishDocuments(context.Background()); err != nil {
		t.Fatalf("PublishDocuments() error = %v", err)
	}
	if !record.decided || len(session.Writes()) != 0 {
		t.Fatalf("the saved revision still waits for the operator: decided %v, waiting %#v", record.decided, session.Writes())
	}
	if told := session.state.PendingTrackerResults; !strings.Contains(told, "it is not waiting for the operator") || !strings.Contains(told, "must open with the identifier of the work item that directed it") {
		t.Fatalf("the writer was not told what the record lacks: %q", told)
	}
}
