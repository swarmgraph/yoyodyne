package runstate

import (
	"strings"
	"testing"
	"time"
)

func keptDecision(write string, at time.Time) KeptDocumentDecision {
	return KeptDocumentDecision{Conversation: "chat-" + strings.Repeat("a", 32), Write: write, Artifact: "held-design", Decision: DocumentReturnsDecision{
		Decision: DocumentReturnsRelease, Reason: "it answers the findings", DecidedBy: "the development manager", DecidedAt: at,
	}}
}

// The decisions a conversation keeps for writers that were mid-turn, and the
// time a writer took one up, are saved and read back whole by this build.
func TestKeptDecisionsAndTheirAdoptionSurviveASaveAndALoad(t *testing.T) {
	t.Parallel()

	store := newConversationStore(t, t.TempDir())
	conversation := testConversation(t)
	at := time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC)
	kept := keptDecision("document-4.1", at)
	kept.Decision.AdoptedAt = at.Add(time.Minute)
	conversation.HeldDocumentDecisions = []KeptDocumentDecision{kept}
	if err := store.Save(conversation); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.Load(conversation.Identity())
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.HeldDocumentDecisions) != 1 || loaded.HeldDocumentDecisions[0].Reference() != kept.Reference() || !loaded.HeldDocumentDecisions[0].Decision.AdoptedAt.Equal(kept.Decision.AdoptedAt) {
		t.Fatalf("loaded = %+v, want %+v", loaded.HeldDocumentDecisions, kept)
	}
}

// A record keeps at most MaxKeptDocumentDecisions, each naming a held document
// and a decision that can be carried out.
func TestKeptDecisionsAreBoundedAndNameTheirDocument(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC)
	conversation := testConversation(t)
	for i := 0; i <= MaxKeptDocumentDecisions; i++ {
		conversation.HeldDocumentDecisions = append(conversation.HeldDocumentDecisions, keptDecision("document-4.1", at))
	}
	if err := conversation.Validate(); err == nil || !strings.Contains(err.Error(), "kept decisions") {
		t.Errorf("Validate() with %d kept = %v, want the bound refused", len(conversation.HeldDocumentDecisions), err)
	}
	bad := keptDecision("4.1", at)
	if err := bad.Validate(); err == nil {
		t.Error("a kept decision naming no write validated")
	}
	bad = keptDecision("document-4.1", at)
	bad.Decision.Decision = "retry"
	if err := bad.Validate(); err == nil {
		t.Error("a kept decision that is not release or decline validated")
	}
}

// Where two conversations keep a decision on one revision, the earlier one is
// the one carried out.
func TestTheEarlierKeptDecisionOnARevisionIsTheOneFound(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC)
	later, earlier := keptDecision("document-4.1", at.Add(time.Hour)), keptDecision("document-4.1", at)
	earlier.Decision.Decision = DocumentReturnsDecline
	found, ok := KeptDecisionOn([]Conversation{{HeldDocumentDecisions: []KeptDocumentDecision{later}}, {HeldDocumentDecisions: []KeptDocumentDecision{earlier}}}, later.Conversation, "document-4.1")
	if !ok || found.Decision.Decision != DocumentReturnsDecline {
		t.Fatalf("found = %+v, %v; want the earlier decline", found, ok)
	}
	if _, ok := KeptDecisionOn([]Conversation{{HeldDocumentDecisions: []KeptDocumentDecision{later}}}, later.Conversation, "document-5.1"); ok {
		t.Error("a decision was found for a revision nobody decided")
	}
}
