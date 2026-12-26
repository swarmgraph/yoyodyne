package cli

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// landedDocuments is the repository's documents as a test sets them.
type landedDocuments struct {
	set artifact.Set
	err error
}

func (l *landedDocuments) Load() (artifact.Set, error) { return l.set, l.err }

// A revision handed back to the architect's conversation is listed as
// unpublished while nothing has landed since it was written, and no longer once
// the repository's document holds a revision recorded after it, though the
// conversation's record still holds it. Documents that will not load leave it
// listed.
func TestAnUnpublishedRevisionIsNoLongerListedOnceItHasLanded(t *testing.T) {
	t.Parallel()

	store, err := runstate.NewConversationStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 19, 18, 0, 0, 0, time.UTC)
	conversation := runstate.Conversation{
		SchemaVersion: runstate.ConversationSchemaVersion, ConversationID: "chat-0123456789abcdef0123456789abcdef",
		ProductID: "yoyodyne", RepositoryID: "yoyodyne", Role: domain.RoleArchitect, Backend: domain.BackendClaudeCode,
		ProviderModel: "opus", Turns: 6, StartedAt: at.Add(-time.Hour), UpdatedAt: at,
	}
	design := func(revisions int) artifact.Artifact {
		document := artifact.Artifact{ID: "stopped-runs-design", Kind: artifact.KindDesign, Title: "Stopped runs", Status: artifact.StatusActive}
		for i := range revisions {
			action := artifact.ActionAmended
			if i == 0 {
				action = artifact.ActionCreated
			}
			document.Revisions = append(document.Revisions, artifact.Revision{Action: action, By: domain.RoleArchitect, At: at.Add(time.Duration(i) * time.Minute), Reason: "revised"})
		}
		return document
	}
	// The revision was handed back by its run between the fifth revision landing
	// and the sixth, which a later revision of the architect's landed.
	written := runstate.PendingWrite{ID: "document-6.1", Turn: 6, Artifact: "stopped-runs-design", Action: "revise", Body: "# Stopped runs\n", Reason: "sixth revision", WrittenAt: at.Add(4*time.Minute + 30*time.Second)}
	conversation.HandedBack = []runstate.HandedBackDocument{runstate.HandedBackFrom(written, "run-1", "the review refused it", at.Add(5*time.Minute))}
	if err := store.Save(conversation); err != nil {
		t.Fatal(err)
	}

	landed := &landedDocuments{set: artifact.Set{Artifacts: []artifact.Artifact{design(5)}}}
	documents := unpublishedDocuments{store: store, landed: landed}
	listed := func() []string {
		t.Helper()
		writes, err := documents.Unpublished()
		if err != nil {
			t.Fatalf("Unpublished() error = %v", err)
		}
		var ids []string
		for _, write := range writes {
			ids = append(ids, write.ID)
		}
		return ids
	}

	if got := listed(); !slices.Equal(got, []string{"document-6.1"}) {
		t.Fatalf("before it lands, Unpublished() = %v, want the waiting revision", got)
	}
	landed.set = artifact.Set{Artifacts: []artifact.Artifact{design(6)}}
	if got := listed(); len(got) != 0 {
		t.Fatalf("after it lands, Unpublished() = %v, want nothing", got)
	}
	landed.err = errors.New("a header will not read")
	if got := listed(); !slices.Equal(got, []string{"document-6.1"}) {
		t.Fatalf("with documents that will not load, Unpublished() = %v, want the recorded revision", got)
	}
}
