package testharness

import (
	"context"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func (f *PromotionFixture) Transfer(mode runstate.MergeQueueMode) (runstate.MergeQueueEntry, error) {
	f.T.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	return f.Promoter.Transfer(ctx, QueueKey, f.Entry.EntryID, mode)
}
