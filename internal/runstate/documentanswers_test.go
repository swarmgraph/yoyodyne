package runstate

import (
	"slices"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
)

func TestADocumentAnswersWhatItsOwnerListedAndWhatItsRevisionNames(t *testing.T) {
	t.Parallel()
	document := DocumentPublication{Answers: []string{"yoyodyne-a.1", "yoyodyne-b"}}
	document.Candidate.Artifact.Revisions = []artifact.Revision{{Reason: "yoyodyne-c: ruled"}}
	if got := document.AnsweredItems(); !slices.Equal(got, []string{"yoyodyne-a.1", "yoyodyne-b", "yoyodyne-c"}) {
		t.Fatalf("AnsweredItems() = %v", got)
	}
	document.Candidate.Artifact.Revisions[0].Reason = "yoyodyne-b: ruled"
	if got := document.AnsweredItems(); !slices.Equal(got, []string{"yoyodyne-a.1", "yoyodyne-b"}) {
		t.Fatalf("AnsweredItems() = %v, want each once", got)
	}
}

func TestTheSameHandoffMayDifferOnlyInWhatItAnswers(t *testing.T) {
	t.Parallel()
	document := DocumentPublication{ConversationID: "chat-a", WriteID: "document-1.1"}
	other := document
	other.Answers = []string{"yoyodyne-a.1"}
	if !document.SameHandoff(other) {
		t.Error("a handoff that also says what it answers reads as a different one")
	}
	other.WriteID += "-other"
	if document.SameHandoff(other) {
		t.Error("another write reads as the same handoff")
	}
}

func TestADocumentIsInTheEpicsByWhatItAnswersAndTheMembersWhoseCodeItCovers(t *testing.T) {
	t.Parallel()
	document := DocumentPublication{Answers: []string{"yoyodyne-a.1"}, Covering: []string{"yoyodyne-b", "yoyodyne-a.1"}}
	if got := document.EpicItems(); !slices.Equal(got, []string{"yoyodyne-a.1", "yoyodyne-b"}) {
		t.Fatalf("EpicItems() = %v, want each once", got)
	}
	if got := document.AnsweredItems(); !slices.Equal(got, []string{"yoyodyne-a.1"}) {
		t.Fatalf("AnsweredItems() = %v, want a covered member left out of what it answers", got)
	}
	other := document
	other.Covering = nil
	if !document.SameHandoff(other) {
		t.Error("a handoff that also names the members whose code it covers reads as a different one")
	}
	other.ForChildLinks = []string{"retry"}
	if !document.SameHandoff(other) || document.LetThroughEpicMode() || !other.LetThroughEpicMode() {
		t.Error("a handoff marked as adding its child links is the same handoff, let through epic mode")
	}
}

// A write that only approved or placed a document keeps a short header whose
// changed line names an earlier revision's item; the approval it recorded opens
// with the item that directed it, and that is answered too. An approval older
// than the latest revision was carried over from an earlier write and answers
// nothing, and one that names an item only later in its reason answers nothing
// (yoyodyne-cm05).
func TestADocumentAnswersTheItemItsNewApprovalOpensWith(t *testing.T) {
	t.Parallel()
	changed := artifact.Revision{Action: artifact.ActionAmended, At: time.Date(2026, 12, 8, 15, 0, 0, 0, time.UTC), Reason: "yoyodyne-ja9v: intent: consistent."}
	approvedAt := time.Date(2026, 12, 12, 7, 20, 0, 0, time.UTC)
	for name, test := range map[string]struct {
		at     time.Time
		reason string
		want   []string
	}{
		"its approval opens with the item":        {approvedAt, "yoyodyne-sd2t - approved by the Lead Product Manager", []string{"yoyodyne-lssw", "yoyodyne-ja9v", "yoyodyne-sd2t"}},
		"its approval names the item only later":  {approvedAt, "approved by the Lead Product Manager for yoyodyne-sd2t", []string{"yoyodyne-lssw", "yoyodyne-ja9v"}},
		"its approval is older than its revision": {changed.At.Add(-time.Hour), "yoyodyne-sd2t - approved by the Lead Product Manager", []string{"yoyodyne-lssw", "yoyodyne-ja9v"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			document := DocumentPublication{Answers: []string{"yoyodyne-lssw"}}
			document.Candidate.Artifact.Base = &artifact.Summary{Revision: 5, Changed: changed,
				Approved: &artifact.Approval{Revision: 5, By: artifact.ApproverProductManager, At: test.at, Reason: test.reason}}
			if got := document.AnsweredItems(); !slices.Equal(got, test.want) {
				t.Fatalf("AnsweredItems() = %v, want %v", got, test.want)
			}
		})
	}
}
