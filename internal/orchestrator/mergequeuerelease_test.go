package orchestrator

// The development manager releasing the entry at the head of a merge queue,
// whatever stopped it: recorded as landed outside the queue where its approved
// commit is already on the target, or handed back to its work item, with who
// released it and why on the entry and on the item, and the queue going on.

import (
	"context"
	"time"
)

const releasedBy = "the development manager in conversation chat-1, turn 4"

func (f *promotionFixture) release(release MergeQueueRelease) (MergeQueuePromotion, error) {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if release.By == "" {
		release.By = releasedBy
	}
	return f.promoter.ReleaseHead(ctx, queueKey, release)
}

// mergeOutsideTheQueue puts the entry's approved commit on the target the way
// a person merging its pull request by hand does.
func (f *promotionFixture) mergeOutsideTheQueue() {
	f.t.Helper()
	gitLine(f.t, f.repository, "-c", "user.name=A person", "-c", "user.email=person@example.com",
		"merge", "--no-ff", "--no-edit", f.entry.ApprovedHead)
}

func (f *promotionFixture) readmit(readmit MergeQueueReadmission) (MergeQueueReadmitted, error) {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if readmit.By == "" {
		readmit.By = releasedBy
	}
	return f.promoter.ReadmitSetAside(ctx, queueKey, readmit)
}
