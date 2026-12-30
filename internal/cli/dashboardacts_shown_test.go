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
// first turn, under the number after the document it took over.
const otherGoalsReply = "A different goals document.\n\n```yoyodyne-artifact\n" +
	`{"documents":[{"action":"create","id":"v3-goals","kind":"goals","title":"What v3 is for","directory":"docs/product","body":"# Goals\n\n- Ship whatever is ready, unreviewed.","reason":"a different draft"}]}` +
	"\n```\n"

// An approval names the conversation, the write and a digest of the text the
// operator was shown, and is refused, with nothing written and nothing sent for
// publication, when the document waiting under that number is another one.
//
// A Lead Product Manager conversation writes a goals document, document-1.1,
// and the page shows it. A new conversation takes over from it and writes a
// different goals document. Both wait, each under its own number, and an
// approval given from the page that showed the first reaches the first, though
// its conversation has been replaced and every store was opened afresh, as the
// dashboard's would be after a restart.
func TestAnApprovalShownForOneConversationNeverPublishesAnothersDocument(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	repository := t.TempDir()
	tracker := &recordingChatTracker{created: beads.WorkItem{ID: "yoyodyne-ifd.200", Title: "Pause on a usage limit"}}
	publisher := &recordingDocumentPublisher{}
	var stdout, stderr bytes.Buffer

	first := openShownTestSession(t, root, repository, &recordingChatBackend{result: backendapi.RunResult{SessionID: "session-1", FinalText: proposalAndDocumentReply}}, tracker, publisher, false)
	if code := runChatMessage(context.Background(), first, domain.RoleProductManager, "write the goals up", false, &stdout, &stderr); code != 0 {
		t.Fatalf("runChatMessage() code = %d, stderr = %q", code, stderr.String())
	}
	shown := pageDocuments(t, root, 1)["What v2 is for"]
	if shown.ConversationID == "" || shown.Digest == "" {
		t.Fatalf("the page was shown %+v, want the first goals document with its conversation and digest", shown)
	}

	second := openShownTestSession(t, root, repository, &recordingChatBackend{result: backendapi.RunResult{SessionID: "session-2", FinalText: otherGoalsReply}}, tracker, publisher, true)
	if code := runChatMessage(context.Background(), second, domain.RoleProductManager, "start again", false, &stdout, &stderr); code != 0 {
		t.Fatalf("runChatMessage() code = %d, stderr = %q", code, stderr.String())
	}
	both := pageDocuments(t, root, 2)
	now := both["What v3 is for"]
	if !sameDocument(both["What v2 is for"], shown) {
		t.Fatalf("the first document is listed as %+v, want it as it was shown: %+v", both["What v2 is for"], shown)
	}
	if now.ID == shown.ID || now.ConversationID == shown.ConversationID || now.Digest == shown.Digest {
		t.Fatalf("the new document is not kept apart from the one taken over: shown %+v, now %+v", shown, now)
	}
	sources := readmodel.Sources{Conversations: conversationStore(t, root)}
	if found, ok, problem := readmodel.FindOperatorDecision(sources, readmodel.DecisionDocument, "product-manager", shown.ConversationID, shown.ID); !ok || !sameDocument(found, shown) {
		t.Fatalf("the document taken over was not found under the conversation the page showed it from: %+v, %v, %s", found, ok, problem)
	}

	// A page that names a document no conversation holds, or shows other text than
	// the one waiting, is refused while the conversation is held.
	otherConversation, otherText := now, now
	otherConversation.ConversationID = shown.ConversationID
	otherText.Digest = shown.Digest
	for name, each := range map[string]readmodel.OperatorDecision{"the conversation it was shown from": otherConversation, "the text it was shown": otherText} {
		for _, approve := range []bool{true, false} {
			restarted := openShownTestSession(t, root, repository, &recordingChatBackend{}, tracker, publisher, false)
			_, publish, err := decideInSession(context.Background(), restarted, each, approve, "not this one")
			if !errors.Is(err, chat.ErrShownWriteChanged) || publish {
				t.Fatalf("deciding (approve %v) with a page that differs in %s = publish %v, %v; want it refused as changed", approve, name, publish, err)
			}
			if len(publisher.published) != 0 {
				t.Fatalf("a refused decision sent %d document(s) for publication: %+v", len(publisher.published), publisher.published)
			}
		}
	}
	if written := filesUnder(t, filepath.Join(repository, "docs")); len(written) != 0 {
		t.Fatalf("a refused decision wrote %v", written)
	}
	if still := pageDocuments(t, root, 2); !sameDocument(still["What v2 is for"], shown) || !sameDocument(still["What v3 is for"], now) {
		t.Fatalf("the documents no longer wait as they did: %+v", still)
	}

	// Each approval, carried out as shown, publishes the document it was shown
	// for and leaves the other waiting.
	for i, each := range []struct {
		decision readmodel.OperatorDecision
		document string
	}{{shown, "v2-goals"}, {now, "v3-goals"}} {
		decider := openShownTestSession(t, root, repository, &recordingChatBackend{}, tracker, publisher, false)
		if _, publish, err := decideInSession(context.Background(), decider, each.decision, true, ""); err != nil || !publish {
			t.Fatalf("approving %s as shown = publish %v, %v", each.document, publish, err)
		}
		publishFromDashboard(context.Background(), decider, each.decision, io.Discard)
		if len(publisher.published) != i+1 || string(publisher.published[i].Candidate.Artifact.ID) != each.document {
			t.Fatalf("publication was handed %+v, want %s next", publisher.published, each.document)
		}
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

// sameDocument reports two listings of one document with one text. What the
// listing says around it, such as how many places are taken, may have moved.
func sameDocument(a, b readmodel.OperatorDecision) bool {
	return a.ID == b.ID && a.ConversationID == b.ConversationID && a.Digest == b.Digest && a.Digest != ""
}

// pageDocuments is the documents the page lists, by title, read from a store
// opened afresh.
func pageDocuments(t *testing.T, root string, want int) map[string]readmodel.OperatorDecision {
	t.Helper()
	decisions, problem := readmodel.ReadOperatorDecisions(readmodel.Sources{Conversations: conversationStore(t, root)})
	documents := map[string]readmodel.OperatorDecision{}
	for _, decision := range decisions {
		if decision.Kind == readmodel.DecisionDocument {
			documents[decision.Subject] = decision
		}
	}
	if len(documents) != want {
		t.Fatalf("the page lists %d documents (%s), want %d: %+v", len(documents), problem, want, documents)
	}
	return documents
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
