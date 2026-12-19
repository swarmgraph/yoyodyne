package testharness

import (
	"context"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func (f *PromotionFixture) PassNow() runstate.MergeQueuePass {
	f.T.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	return f.Driver().Pass(ctx, QueueKey)
}
