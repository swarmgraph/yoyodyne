package testharness

import (
	"context"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
)

const ReleasedBy = "the development manager in conversation chat-1, turn 4"

func (f *PromotionFixture) Release(release orchestrator.MergeQueueRelease) (orchestrator.MergeQueuePromotion, error) {
	f.T.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if release.By == "" {
		release.By = ReleasedBy
	}
	return f.Promoter.ReleaseHead(ctx, QueueKey, release)
}

// MergeOutsideTheQueue puts the entry's approved commit on the target the way
// a person merging its pull request by hand does.
func (f *PromotionFixture) MergeOutsideTheQueue() {
	f.T.Helper()
	GitLine(f.T, f.Repository, "-c", "user.name=A person", "-c", "user.email=person@example.com",
		"merge", "--no-ff", "--no-edit", f.Entry.ApprovedHead)
}

func (f *PromotionFixture) Readmit(readmit orchestrator.MergeQueueReadmission) (orchestrator.MergeQueueReadmitted, error) {
	f.T.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if readmit.By == "" {
		readmit.By = ReleasedBy
	}
	return f.Promoter.ReadmitSetAside(ctx, QueueKey, readmit)
}
