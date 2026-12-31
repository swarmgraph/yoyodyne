package readmodel

// Each document's stage, as the document page says it
// (docs/designs/document-tree-as-the-specification.md, section 7): draft,
// waiting for approval, approved and not landed, in the merge queue, or
// merged. It is read from the revisions the roles' conversations keep waiting
// (runstate.PendingWrite) and those handed back without landing, less any the
// target branch has already taken (runstate.StillUnpublished).

import (
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The five stages, in the order a revision moves through them.
const (
	StageDraft              = "draft"
	StageWaitingForApproval = "waiting for approval"
	StageApprovedNotLanded  = "approved and not landed"
	StageInMergeQueue       = "in the merge queue"
	StageMerged             = "merged"
)

// DocumentStage is where a document stands on its way to the target branch.
// Stage is one of the five above, or empty where the records it is read from
// could not be read, and Says is the stage in a sentence. NotOnMain says the
// revision the stage is about is not what the target branch holds, so the
// text the page shows is not it.
type DocumentStage struct {
	Stage     string `json:"stage"`
	Says      string `json:"says"`
	NotOnMain bool   `json:"not_on_main,omitempty"`
	// Yours says a revision of it waits for the operator to approve it.
	Yours bool `json:"yours,omitempty"`
}

// newVersionSteps is the step a new version is at, as its label says it, by
// the stage; a merged document has none on its way.
var newVersionSteps = map[string]string{
	StageDraft:              "being written",
	StageWaitingForApproval: "in review",
	StageApprovedNotLanded:  "approved and not landed",
	StageInMergeQueue:       "in the merge queue",
}

// recordedConversations is conversations already read, as readDocumentApprovals
// takes them.
type recordedConversations []runstate.Conversation

func (r recordedConversations) Recorded() ([]runstate.Conversation, error) { return r, nil }

func (r recordedConversations) InFlight(runstate.ConversationIdentity) (bool, error) {
	return false, nil
}

// documentsToApprove is each document, by id, with a revision what waits on
// the operator lists as his to approve. One already approved, waiting to be put
// in place by hand, is not.
func documentsToApprove(conversations []runstate.Conversation, confirmations DocumentConfirmations) map[string]bool {
	waiting, _ := readDocumentApprovals(Sources{Conversations: recordedConversations(conversations), DocumentConfirmations: confirmations})
	yours := map[string]bool{}
	for _, each := range waiting {
		if each.Mover.IsOperator() && each.DocumentApproval != nil && each.DocumentApproval.Placement == nil {
			yours[each.DocumentApproval.Document] = true
		}
	}
	return yours
}

// stageRank orders the stages a waiting revision can be in, the furthest
// along highest, so a document with revisions in two conversations is said to
// be at the furthest along of them.
var stageRank = map[string]int{StageDraft: 1, StageWaitingForApproval: 2, StageApprovedNotLanded: 3, StageInMergeQueue: 4}

// documentStages is the stage of each document some conversation holds an
// unpublished revision of, by id. landed is the target branch's copy of a
// document, so a revision it has already taken is not counted.
func documentStages(conversations []runstate.Conversation, landed runstate.LandedDocument) map[string]DocumentStage {
	stages := map[string]DocumentStage{}
	for _, conversation := range conversations {
		waiting := map[string]bool{}
		for _, write := range conversation.PendingWrites {
			waiting[write.ID+"\x00"+write.Artifact] = true
		}
		for _, write := range runstate.StillUnpublished([]runstate.Conversation{conversation}, landed) {
			id := strings.TrimSpace(write.Artifact)
			if id == "" {
				continue
			}
			stage := stageOf(write, !waiting[write.ID+"\x00"+write.Artifact], conversation)
			if stageRank[stage.Stage] > stageRank[stages[id].Stage] {
				stages[id] = stage
			}
		}
	}
	return stages
}

// stageOf is the stage of one unpublished revision; handedBack says it is a
// revision a reviewed run handed back without landing, which its author has
// not revised since.
func stageOf(write runstate.PendingWrite, handedBack bool, conversation runstate.Conversation) DocumentStage {
	writer := "A revision the " + conversation.Role.Title() + " wrote"
	if conversation.Role.Title() == "" {
		writer = "A revision written in a conversation"
	}
	if !write.WrittenAt.IsZero() {
		writer += " on " + write.WrittenAt.Local().Format("Jan 2, 15:04 MST")
	}
	notOnMain := " It is not what the main branch says: the text below is what the target branch holds."
	revision := "Its approved revision"
	if write.Publication != nil {
		if number := write.Publication.Candidate.Artifact.RevisionNumber(); number >= 0 {
			revision = fmt.Sprintf("Revision %d", number)
		}
	}
	switch {
	case handedBack:
		return DocumentStage{Stage: StageDraft, NotOnMain: true,
			Says: writer + " was handed back without landing, and stays a draft until its author revises it." + notOnMain}
	case write.Publication != nil && write.InMergeQueue:
		return DocumentStage{Stage: StageInMergeQueue, NotOnMain: true,
			Says: revision + " is approved, passed its checks and review, and waits in the merge queue." + notOnMain}
	case write.Publication != nil && write.AwaitsPlacement != nil:
		return DocumentStage{Stage: StageApprovedNotLanded, NotOnMain: true,
			Says: revision + " is approved and has not landed: it waits for a person to put it in the repository it is kept in." + notOnMain}
	case write.Publication != nil:
		return DocumentStage{Stage: StageApprovedNotLanded, NotOnMain: true,
			Says: revision + " is approved and has not landed yet." + notOnMain}
	case write.AwaitsDecision():
		return DocumentStage{Stage: StageWaitingForApproval, NotOnMain: true,
			Says: writer + " waits for approval." + notOnMain}
	}
	why := "it is not yet put to approval"
	switch {
	case write.ReturnsHold != nil:
		why = "it is held for the development manager after its runs were handed back"
	case strings.TrimSpace(write.WaitsBehind) != "":
		why = "it waits behind another copy of the same document that is still being published"
	case write.WaitsForRoom:
		why = "it waits for a place among its conversation's waiting documents"
	case write.Hold != nil:
		why = "its author is holding it back from sending"
	}
	return DocumentStage{Stage: StageDraft, NotOnMain: true, Says: writer + " is a draft: " + why + "." + notOnMain}
}

// mergedStage is the stage of a document no conversation holds a revision
// of: what the target branch holds at commit is all there is.
func mergedStage(commit string) DocumentStage {
	return DocumentStage{Stage: StageMerged,
		Says: "The text below is what the target branch holds at commit " + shortCommit(commit) + ", and no revision of it waits to land."}
}

// unknownStage is a document's stage where the conversations' records could
// not be read, which problem says.
func unknownStage(commit, problem string) DocumentStage {
	return DocumentStage{
		Says: "Its stage is not known, because the conversations' records of waiting revisions could not be read (" + problem +
			"). The text below is what the target branch holds at commit " + shortCommit(commit) + "."}
}
