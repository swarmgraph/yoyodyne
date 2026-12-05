package runstate

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// confirmedRuling is a ruling confirmed under the automatic policy, whose
// revision reason names the item it answers by its first word, as every
// publishing run recorded before runs kept "answers" of their own.
func confirmedRuling(t *testing.T, reason string) artifact.ConfirmedDocument {
	t.Helper()
	store := artifact.StoreFor(t.TempDir(), config.Product{Specifications: config.DefaultSpecifications, Designs: config.DefaultDesigns,
		Decisions: config.DefaultDecisions, Invariants: config.DefaultInvariants})
	write := artifact.Write{Action: artifact.WriteCreate, ID: "blocked-list-groups", Kind: artifact.KindDesign, Title: "The Blocked list in groups",
		Directory: "docs/designs", Body: "# The Blocked list in groups", Reason: reason}
	candidate, automatic, err := store.PrepareConfirmation(domain.RoleArchitect, write, artifact.Policy{Designs: domain.ApprovalAutomatic},
		"confirmed under policy", time.Date(2026, 12, 2, 20, 0, 0, 0, time.UTC))
	if err != nil || !automatic {
		t.Fatalf("PrepareConfirmation() = %v, %v", automatic, err)
	}
	return candidate
}

// createDocumentRun records a run that published a ruling and landed it.
func createDocumentRun(t *testing.T, store *Store, writeID string, candidate artifact.ConfirmedDocument, answers, covering []string) State {
	t.Helper()
	publication := DocumentPublication{Candidate: candidate, ConversationID: "chat-architect", WriteID: writeID, Turn: 1, Owner: domain.RoleArchitect,
		AuthorBackend: string(domain.BackendClaudeCode), AuthorModel: "opus", Answers: answers, Covering: covering}
	state := testState(t, StatusSucceeded)
	state.RunID, state.WorkItemID, state.Document = publication.RunID(), publication.RunID(), &publication
	if err := store.Create(state); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	return state
}

// The store finds the document runs answering one item, by what each document
// answers and never by the code it covers, and a document run is never one of
// the item's own runs.
func TestTheDocumentRunsAnsweringAnItemAreFoundByWhatTheyAnswer(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	named := createDocumentRun(t, store, "document-1.1", confirmedRuling(t, "the ruling"), []string{"yoyodyne-sg5o"}, nil)
	byReason := createDocumentRun(t, store, "document-2.1", confirmedRuling(t, "yoyodyne-sg5o: the ruling again"), nil, nil)
	createDocumentRun(t, store, "document-3.1", confirmedRuling(t, "the code it covers"), nil, []string{"yoyodyne-sg5o"})
	createRun(t, store, "yoyodyne-sg5o", StatusSucceeded)

	answering, err := store.DocumentRunsAnswering("yoyodyne-sg5o")
	if err != nil {
		t.Fatalf("DocumentRunsAnswering() error = %v", err)
	}
	found := map[string]bool{}
	for _, run := range answering {
		found[run.RunID] = true
	}
	if len(answering) != 2 || !found[named.RunID] || !found[byReason.RunID] {
		t.Fatalf("DocumentRunsAnswering() = %d runs %v, want the run whose owner named it and the one whose revision names it", len(answering), found)
	}
	if none, err := store.DocumentRunsAnswering("yoyodyne-other"); err != nil || len(none) != 0 {
		t.Fatalf("DocumentRunsAnswering(another item) = %d runs, %v; want none", len(none), err)
	}
}

// An index in the format before it kept what each document run answers is
// rebuilt from the records, so a document that landed before then is found.
func TestAnIndexInTheEarlierFormatIsRebuiltSoALandedDocumentIsFound(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	landed := createDocumentRun(t, store, "document-1.1", confirmedRuling(t, "yoyodyne-sg5o: the ruling"), nil, nil)

	// The index as a build of the earlier format left it: the run named, and
	// nothing said of what its document answers.
	encoded, err := os.ReadFile(store.runIndexPath())
	if err != nil {
		t.Fatal(err)
	}
	var earlier map[string]any
	if err := json.Unmarshal(encoded, &earlier); err != nil {
		t.Fatal(err)
	}
	earlier["version"] = runIndexVersion - 1
	for _, entry := range earlier["runs"].(map[string]any) {
		delete(entry.(map[string]any), "answers")
	}
	if encoded, err = json.Marshal(earlier); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store.runIndexPath(), encoded, 0o600); err != nil {
		t.Fatal(err)
	}

	answering, err := store.DocumentRunsAnswering("yoyodyne-sg5o")
	if err != nil || len(answering) != 1 || answering[0].RunID != landed.RunID {
		t.Fatalf("DocumentRunsAnswering() = %d runs, %v; want the landed document found once the index is rebuilt", len(answering), err)
	}
	index, ok, err := store.readRunIndex()
	if err != nil || !ok || index.Version != runIndexVersion {
		t.Fatalf("the index read after = version %d, %v, %v; want it rebuilt in this build's format", index.Version, ok, err)
	}
}
