package readmodel

import (
	"errors"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// publication is a confirmed revision of id numbered revision, as a
// conversation's record keeps it once it is approved for publication.
func publication(id string, revision int) *runstate.DocumentPublication {
	return &runstate.DocumentPublication{Candidate: artifact.ConfirmedDocument{
		Artifact: artifact.Artifact{ID: id, Revisions: make([]artifact.Revision, revision+1)}}}
}

// Each document's stage is read from the revisions the conversations keep
// waiting, and said in words: a draft held back or handed back, one waiting for
// approval, one approved and not landed, one in the merge queue, and merged
// where nothing waits. Every stage but merged says the revision is not what
// the main branch says. A document with revisions in two conversations is at
// the furthest along of them, and one the branch has already taken is merged.
func TestEachDocumentIsShownAtItsStage(t *testing.T) {
	t.Parallel()

	conversations := []runstate.Conversation{
		{ConversationID: "chat-a", Role: domain.RoleArchitect, PendingWrites: []runstate.PendingWrite{
			{ID: "document-1.1", Artifact: "held", Hold: &artifact.SendingHold{UntilClosed: "x-1", Reason: "wait"}},
			{ID: "document-1.2", Artifact: "asked"},
			{ID: "document-1.3", Artifact: "approved", Publication: publication("approved", 4)},
			{ID: "document-1.4", Artifact: "queued", Publication: publication("queued", 2), InMergeQueue: true},
			{ID: "document-1.5", Artifact: "both"},
			{ID: "document-1.6", Artifact: "landed", Publication: publication("landed", 1)},
		}, HandedBack: []runstate.HandedBackDocument{{ID: "document-1.7", Artifact: "returned"}}},
		{ConversationID: "chat-b", Role: domain.RoleProductManager, PendingWrites: []runstate.PendingWrite{
			{ID: "document-2.1", Artifact: "both", Publication: publication("both", 3)},
		}},
	}
	landed := func(id string) (artifact.Artifact, bool) {
		if id == "landed" {
			return artifact.Artifact{ID: id, Revisions: make([]artifact.Revision, 2)}, true
		}
		return artifact.Artifact{}, false
	}
	var tree []TreeDocument
	for _, id := range []string{"held", "returned", "asked", "approved", "queued", "both", "landed", "quiet"} {
		tree = append(tree, TreeDocument{ID: id})
	}
	stageTree(tree, "0123456789abcdef", DesignDocumentSources{Conversations: func() ([]runstate.Conversation, error) { return conversations, nil }, Landed: landed})
	want := map[string]struct{ stage, says string }{
		"held":     {StageDraft, "its author is holding it back from sending"},
		"returned": {StageDraft, "handed back without landing"},
		"asked":    {StageWaitingForApproval, "A revision the architect wrote waits for approval."},
		"approved": {StageApprovedNotLanded, "Revision 4 is approved and has not landed yet."},
		"queued":   {StageInMergeQueue, "Revision 2 is approved, passed its checks and review, and waits in the merge queue."},
		"both":     {StageApprovedNotLanded, "Revision 3 is approved"},
		"landed":   {StageMerged, "at commit 0123456789ab"},
		"quiet":    {StageMerged, "no revision of it waits to land"},
	}
	for _, line := range tree {
		expected := want[line.ID]
		if line.Stage.Stage != expected.stage || !strings.Contains(line.Stage.Says, expected.says) {
			t.Fatalf("%s is at %#v, want %q saying %q", line.ID, line.Stage, expected.stage, expected.says)
		}
		notOnMain := expected.stage != StageMerged
		if line.Stage.NotOnMain != notOnMain || strings.Contains(line.Stage.Says, "It is not what the main branch says") != notOnMain {
			t.Fatalf("%s says %q, whether it is what the main branch says is wrong", line.ID, line.Stage.Says)
		}
	}

	// Records that cannot be read say the stage is not known, never merged.
	stageTree(tree, "0123456789abcdef", DesignDocumentSources{Conversations: func() ([]runstate.Conversation, error) { return nil, errors.New("the folder is gone") }})
	if tree[0].Stage.Stage != "" || !strings.Contains(tree[0].Stage.Says, "not known") || !strings.Contains(tree[0].Stage.Says, "the folder is gone") {
		t.Fatalf("an unreadable record gives %#v", tree[0].Stage)
	}
}
