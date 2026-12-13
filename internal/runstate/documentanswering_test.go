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

// An index in the format before it kept the item an approval names is rebuilt
// from the records, so a write that only approved its document, with a reason
// opening with the item, is found for that item (yoyodyne-cm05).
func TestAnIndexBeforeApprovalsAnsweredIsRebuiltSoAnApprovingWriteIsFound(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	// A design as a write that only placed it left it, as the brief's placement
	// did: a short header whose changed line names the earlier revision's item,
	// and the approval that write recorded opening with the item that directed
	// it.
	content := `---
id: blocked-list-groups
kind: design
title: The Blocked list in groups
parent: overview
status: active
revision: 5
changed:
    action: amended
    by: architect
    at: 2026-12-08T15:32:04Z
    reason: 'yoyodyne-ja9v: the ruling.'
approved:
    policy: approvals.designs
    revision: 5
    by: harness
    at: 2026-12-12T07:20:14Z
    reason: yoyodyne-sd2t - confirmed by the harness for this placement
---
# The Blocked list in groups
`
	parsed, err := artifact.ParseDocument([]byte(content))
	if err != nil {
		t.Fatalf("ParseDocument() error = %v", err)
	}
	parsed.Path = "docs/designs/blocked-list-groups.md"
	candidate := artifact.ConfirmedDocument{Artifact: parsed, Content: content, Before: artifact.DocumentIdentity([]byte("the copy it placed"))}
	approving := createDocumentRun(t, store, "document-1.1", candidate, []string{"yoyodyne-lssw"}, nil)

	// The index as a build of format 11 left it: the run answering only what its
	// owner named and its revision names.
	encoded, err := os.ReadFile(store.runIndexPath())
	if err != nil {
		t.Fatal(err)
	}
	var earlier map[string]any
	if err := json.Unmarshal(encoded, &earlier); err != nil {
		t.Fatal(err)
	}
	earlier["version"] = 11
	for _, entry := range earlier["runs"].(map[string]any) {
		entry.(map[string]any)["answers"] = []string{"yoyodyne-lssw", "yoyodyne-ja9v"}
	}
	if encoded, err = json.Marshal(earlier); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store.runIndexPath(), encoded, 0o600); err != nil {
		t.Fatal(err)
	}

	answering, err := store.DocumentRunsAnswering("yoyodyne-sd2t")
	if err != nil || len(answering) != 1 || answering[0].RunID != approving.RunID {
		t.Fatalf("DocumentRunsAnswering() = %d runs, %v; want the approving write found once the index is rebuilt", len(answering), err)
	}
}
