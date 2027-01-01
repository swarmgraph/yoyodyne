package runstate

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// MergeQueueHandbackAnswer is one of the things that can become of a change the
// merge queue sent back. The list is closed.
type MergeQueueHandbackAnswer string

const (
	// HandbackToDeveloper is a change put back in its run for the developer to
	// bring it up to date with its target branch.
	HandbackToDeveloper MergeQueueHandbackAnswer = "developer"
	// HandbackToDevelopmentManager is a change on the development manager's
	// list, for a decision.
	HandbackToDevelopmentManager MergeQueueHandbackAnswer = "development-manager"
	// HandbackToDocumentOwner is a document its owner has to revise.
	HandbackToDocumentOwner MergeQueueHandbackAnswer = "document-owner"
	// HandbackBackInQueue is a change that merges again as it is and is back in
	// the queue.
	HandbackBackInQueue MergeQueueHandbackAnswer = "back-in-queue"
	// HandbackTakenUpByHarness is a change nothing judged, or one whose run has
	// no developer, which the harness takes up or makes again by itself.
	HandbackTakenUpByHarness MergeQueueHandbackAnswer = "harness"
	// HandbackItemClosed is a change given to nobody, because its work item was
	// already closed.
	HandbackItemClosed MergeQueueHandbackAnswer = "item-closed"
)

// MergeQueueHandbackAnswers is every thing that can become of such a change.
func MergeQueueHandbackAnswers() []MergeQueueHandbackAnswer {
	return []MergeQueueHandbackAnswer{HandbackToDeveloper, HandbackToDevelopmentManager, HandbackToDocumentOwner, HandbackBackInQueue, HandbackTakenUpByHarness, HandbackItemClosed}
}

func (a MergeQueueHandbackAnswer) valid() bool {
	return slices.Contains(MergeQueueHandbackAnswers(), a)
}

// MergeQueueHandbackBecame is what became of a change the merge queue sent
// back. A build that does not know the field leaves who was given the change
// unsaid and otherwise treats the entry as it would without it, so the landing
// record keeps its version.
type MergeQueueHandbackBecame struct {
	Answer MergeQueueHandbackAnswer `json:"answer"`
	// Owner is the role that owns the document, and is set only beside
	// HandbackToDocumentOwner.
	Owner domain.AgentRole `json:"owner,omitempty"`
}

// GivenAt is when the queue finished giving the handback to whoever has it, and
// nil until it has. A set-aside the queue made itself is recorded only once it
// is on the development manager's list.
func (h MergeQueueHandback) GivenAt() *time.Time {
	switch {
	case h.DecidedSetAside():
		return h.DocketedAt
	case h.IsSetAside():
		return h.SetAsideAt
	case h.Continuation.Reported():
		return h.ReportedAt
	}
	return h.HandedBackAt
}

func (h MergeQueueHandback) validateBecame() error {
	became := h.Became
	switch {
	case became == nil:
		return nil
	case !became.Answer.valid():
		return fmt.Errorf("what became of the change is %q, which is not one this build knows", became.Answer)
	case h.GivenAt() == nil || h.Continuation == MergeQueueLandedOutside:
		return errors.New("what became of a change is recorded only with when it was given back")
	case h.AwaitsDevelopmentManager() && became.Answer != HandbackToDevelopmentManager:
		return fmt.Errorf("a change on the development manager's list is recorded as given to them, not %q", became.Answer)
	case (became.Answer == HandbackToDocumentOwner) != became.Owner.Valid():
		return fmt.Errorf("a change given to the owner of a document names the role that owns it, and no other does (%q)", became.Owner)
	}
	return nil
}

func sameBecame(a, b *MergeQueueHandbackBecame) bool {
	return a == b || (a != nil && b != nil && *a == *b)
}
