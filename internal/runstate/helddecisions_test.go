package runstate

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func keptDecision(write string, at time.Time) KeptDocumentDecision {
	return KeptDocumentDecision{Conversation: "chat-" + strings.Repeat("a", 32), Write: write, Artifact: "held-design", Decision: DocumentReturnsDecision{
		Decision: DocumentReturnsRelease, Reason: "it answers the findings", DecidedBy: "the development manager", DecidedAt: at,
	}}
}

var keptAt = time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC)

var decider = ConversationIdentity{Agent: "development-manager", Role: "development-manager"}

// One agent's kept decisions are saved in a file of its own, read back whole,
// read with every other agent's earliest first, and the file is removed once it
// keeps none.
func TestKeptDecisionsAreKeptInAFileOfTheDecidersOwn(t *testing.T) {
	t.Parallel()

	store := newConversationStore(t, t.TempDir())
	if kept, err := store.KeptDecisions(decider); err != nil || len(kept) != 0 {
		t.Fatalf("KeptDecisions() with no file = %+v, %v; want none", kept, err)
	}
	later, earlier := keptDecision("document-4.1", keptAt.Add(time.Hour)), keptDecision("document-5.1", keptAt)
	if err := store.SaveKeptDecisions(decider, []KeptDocumentDecision{later}); err != nil {
		t.Fatal(err)
	}
	other := ConversationIdentity{Agent: "program-manager", Role: "program-manager"}
	if err := store.SaveKeptDecisions(other, []KeptDocumentDecision{earlier}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(store.Root(), "development-manager.held-decisions")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("her file is not %s: %v", path, err)
	}
	kept, err := store.KeptDecisions(decider)
	if err != nil || len(kept) != 1 || kept[0].Reference() != later.Reference() || !kept[0].Decision.DecidedAt.Equal(later.Decision.DecidedAt) {
		t.Fatalf("KeptDecisions() = %+v, %v; want her one decision", kept, err)
	}
	all, err := store.AllKeptDecisions()
	if err != nil || len(all) != 2 || all[0].Write != "document-5.1" {
		t.Fatalf("AllKeptDecisions() = %+v, %v; want both, earliest first", all, err)
	}
	if err := store.SaveKeptDecisions(decider, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("her file is still there once it keeps nothing: %v", err)
	}
}

// A file keeps at most MaxKeptDocumentDecisions, each naming a held document
// and a decision that can be carried out.
func TestKeptDecisionsAreBoundedAndNameTheirDocument(t *testing.T) {
	t.Parallel()

	store := newConversationStore(t, t.TempDir())
	var many []KeptDocumentDecision
	for i := 0; i <= MaxKeptDocumentDecisions; i++ {
		many = append(many, keptDecision("document-4.1", keptAt))
	}
	if err := store.SaveKeptDecisions(decider, many); err == nil || !strings.Contains(err.Error(), "limit is") {
		t.Errorf("SaveKeptDecisions() with %d = %v, want the bound refused", len(many), err)
	}
	bad := keptDecision("4.1", keptAt)
	if err := bad.Validate(); err == nil {
		t.Error("a kept decision naming no write validated")
	}
	bad = keptDecision("document-4.1", keptAt)
	bad.Decision.Decision = "retry"
	if err := store.SaveKeptDecisions(decider, []KeptDocumentDecision{bad}); err == nil {
		t.Error("a kept decision that is not release or decline was saved")
	}
}

// Where two files keep a decision on one revision, the earlier one is the one
// found.
func TestTheEarlierKeptDecisionOnARevisionIsTheOneFound(t *testing.T) {
	t.Parallel()

	later, earlier := keptDecision("document-4.1", keptAt.Add(time.Hour)), keptDecision("document-4.1", keptAt)
	earlier.Decision.Decision = DocumentReturnsDecline
	found, ok := KeptDecisionOn([]KeptDocumentDecision{later, earlier}, later.Conversation, "document-4.1")
	if !ok || found.Decision.Decision != DocumentReturnsDecline {
		t.Fatalf("found = %+v, %v; want the earlier decline", found, ok)
	}
	if _, ok := KeptDecisionOn([]KeptDocumentDecision{later}, later.Conversation, "document-5.1"); ok {
		t.Error("a decision was found for a revision nobody decided")
	}
}

// A file of kept decisions, and the temporary file a save of one writes, are
// passed by every reader of the conversation folder: each returns what it
// returns without them.
func TestEveryReaderOfTheConversationFolderPassesAFileOfKeptDecisionsBy(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	store := newConversationStore(t, root)
	conversation := testConversation(t)
	if err := store.Save(conversation); err != nil {
		t.Fatal(err)
	}
	streams := newStreamStore(t, root)
	read := func() []any {
		t.Helper()
		recorded, err := store.Recorded()
		if err != nil {
			t.Fatalf("Recorded() error = %v", err)
		}
		readable, unreadable, err := store.RecordedReadable()
		if err != nil {
			t.Fatalf("RecordedReadable() error = %v", err)
		}
		logged, err := store.LoggedConversations()
		if err != nil {
			t.Fatalf("LoggedConversations() error = %v", err)
		}
		waiting, err := store.WaitingTurns()
		if err != nil {
			t.Fatalf("WaitingTurns() error = %v", err)
		}
		current, err := streams.currentConversations()
		if err != nil {
			t.Fatalf("currentConversations() error = %v", err)
		}
		return []any{len(recorded), len(readable), len(unreadable), logged, len(waiting), current}
	}
	before := read()
	if err := store.SaveKeptDecisions(decider, []KeptDocumentDecision{keptDecision("document-4.1", keptAt)}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(store.Root(), ".held-decisions-1234.tmp"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if after := read(); !reflect.DeepEqual(before, after) {
		t.Fatalf("with a file of kept decisions the folder reads %+v, want %+v", after, before)
	}
}
