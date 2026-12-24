package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// otherGoalsReply writes a different goals document on a new conversation's
// first turn, so it is that conversation's document-1.1 too.
const otherGoalsReply = "A different goals document.\n\n```yoyodyne-artifact\n" +
	`{"documents":[{"action":"create","id":"v3-goals","kind":"goals","title":"What v3 is for","directory":"docs/product","body":"# Goals\n\n- Ship whatever is ready, unreviewed.","reason":"a different draft"}]}` +
	"\n```\n"

// An approval names the conversation, the write and a digest of the text the
// operator was shown, and is refused, with nothing written and nothing sent for
// publication, when the document waiting under that number is another one.
//
// The order reproduced: a Lead Product Manager conversation writes a goals
// document, document-1.1, and the page shows it. A new conversation replaces
// it and writes a different goals document on its first turn, also
// document-1.1. The approval given from the page that showed the first is then
// carried out by a process that opened every store afresh over the same
// folder, as the dashboard's would after a restart. Before the fix it sent the
// second document into reviewed publication.
func TestAnApprovalShownForOneConversationNeverPublishesAnothersDocument(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	repository := t.TempDir()
	tracker := &recordingChatTracker{created: beads.WorkItem{ID: "yoyodyne-ifd.200", Title: "Pause on a usage limit"}}
	publisher := &recordingDocumentPublisher{}
	var stdout, stderr bytes.Buffer

	// The first process: the first conversation writes its document, and the
	// page reads it.
	first := openShownTestSession(t, root, repository, &recordingChatBackend{result: backendapi.RunResult{SessionID: "session-1", FinalText: proposalAndDocumentReply}}, tracker, publisher, false)
	if code := runChatMessage(context.Background(), first, domain.RoleProductManager, "write the goals up", false, &stdout, &stderr); code != 0 {
		t.Fatalf("runChatMessage() code = %d, stderr = %q", code, stderr.String())
	}
	shown := waitingDocument(t, root)
	if shown.Subject != "What v2 is for" || shown.ConversationID == "" || shown.Digest == "" {
		t.Fatalf("the page was shown %+v, want the first goals document with its conversation and digest", shown)
	}

	// A second process starts a new conversation, whose first turn writes a
	// different document under the same number.
	second := openShownTestSession(t, root, repository, &recordingChatBackend{result: backendapi.RunResult{SessionID: "session-2", FinalText: otherGoalsReply}}, tracker, publisher, true)
	if code := runChatMessage(context.Background(), second, domain.RoleProductManager, "start again", false, &stdout, &stderr); code != 0 {
		t.Fatalf("runChatMessage() code = %d, stderr = %q", code, stderr.String())
	}
	now := waitingDocument(t, root)
	if now.ID != shown.ID || now.ConversationID == shown.ConversationID || now.Digest == shown.Digest {
		t.Fatalf("the reproduction needs two conversations each holding %s: shown %+v, now %+v", shown.ID, shown, now)
	}

	// The page's act is looked up by the conversation it was shown from, which
	// has been replaced, so it is not found.
	sources := readmodel.Sources{Conversations: conversationStore(t, root)}
	if _, ok, _ := readmodel.FindOperatorDecision(sources, readmodel.DecisionDocument, "product-manager", shown.ConversationID, shown.ID); ok {
		t.Fatal("the replaced conversation's document was found under the conversation the page showed it from")
	}

	// Carried out anyway, by a process that opened everything afresh, it is
	// refused while the conversation is held: the conversation differs.
	for _, each := range []struct {
		name  string
		shown readmodel.OperatorDecision
	}{
		{"the conversation it was shown from", shown},
		// The right conversation and number, with the first document's text.
		{"the text it was shown", func() readmodel.OperatorDecision {
			stale := now
			stale.Digest = shown.Digest
			return stale
		}()},
	} {
		for _, approve := range []bool{true, false} {
			restarted := openShownTestSession(t, root, repository, &recordingChatBackend{}, tracker, publisher, false)
			_, publish, err := decideInSession(context.Background(), restarted, each.shown, approve, "not this one")
			if !errors.Is(err, chat.ErrShownWriteChanged) || publish {
				t.Fatalf("deciding (approve %v) with a page that differs in %s = publish %v, %v; want it refused as changed", approve, each.name, publish, err)
			}
			if len(publisher.published) != 0 {
				t.Fatalf("a refused decision sent %d document(s) for publication: %+v", len(publisher.published), publisher.published)
			}
		}
	}
	if written := filesUnder(t, filepath.Join(repository, "docs")); len(written) != 0 {
		t.Fatalf("a refused decision wrote %v", written)
	}
	still := waitingDocument(t, root)
	if still.ConversationID != now.ConversationID || still.Digest != now.Digest {
		t.Fatalf("the second document is no longer waiting as it was: %+v", still)
	}

	// The document actually waiting, decided as shown, is published once: the
	// refusals above were about what was shown, not a path that never decides.
	decider := openShownTestSession(t, root, repository, &recordingChatBackend{}, tracker, publisher, false)
	if _, publish, err := decideInSession(context.Background(), decider, now, true, ""); err != nil || !publish {
		t.Fatalf("approving the document shown = publish %v, %v", publish, err)
	}
	publishFromDashboard(context.Background(), decider, now, io.Discard)
	if len(publisher.published) != 1 || publisher.published[0].Candidate.Artifact.ID != "v3-goals" {
		t.Fatalf("publication was handed %+v, want the one document approved as shown", publisher.published)
	}
}

func openShownTestSession(t *testing.T, root, repository string, provider chat.Backend, tracker chat.Tracker, publisher chat.DocumentPublisher, fresh bool) *chat.Session {
	t.Helper()
	session, err := chat.Open(chat.Options{
		Role: domain.RoleProductManager, Agent: "product-manager", Backend: provider, Store: conversationStore(t, root), Tracker: tracker,
		Documents: artifactStore(repository, config.Product{
			Specifications: config.DefaultSpecifications, Designs: config.DefaultDesigns,
			Decisions: config.DefaultDecisions, Invariants: config.DefaultInvariants,
		}),
		DocumentPublisher: publisher,
		Fresh:             fresh,
		Model:             "opus", Provider: domain.BackendClaudeCode, AccountAlias: config.DefaultAccountAlias,
		Repository: repository, ProductID: "yoyodyne", RepositoryID: "yoyodyne",
		Briefing: chat.Briefing{Text: "the product is a harness", GatheredAt: time.Now().UTC()},
	})
	if err != nil {
		t.Fatalf("chat.Open() error = %v", err)
	}
	return session
}

// conversationStore is a store opened afresh over the folder, as another
// process would open it.
func conversationStore(t *testing.T, root string) *runstate.ConversationStore {
	t.Helper()
	store, err := runstate.NewConversationStore(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	return store
}

// waitingDocument is the one document the page lists, read from a store
// opened afresh.
func waitingDocument(t *testing.T, root string) readmodel.OperatorDecision {
	t.Helper()
	decisions, problem := readmodel.ReadOperatorDecisions(readmodel.Sources{Conversations: conversationStore(t, root)})
	var documents []readmodel.OperatorDecision
	for _, decision := range decisions {
		if decision.Kind == readmodel.DecisionDocument {
			documents = append(documents, decision)
		}
	}
	if len(documents) != 1 {
		t.Fatalf("the page lists %d documents (%s), want one: %+v", len(documents), problem, documents)
	}
	return documents[0]
}

func filesUnder(t *testing.T, dir string) []string {
	t.Helper()
	var found []string
	err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
		if !entry.IsDir() {
			found = append(found, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}
