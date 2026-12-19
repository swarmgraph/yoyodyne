package testharness

import (
	"context"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// PassAt runs a pass whose driver reads the time as now plus ahead, with the
// limit on a held merge's wait set to an hour.
func (f *PromotionFixture) PassAt(ahead time.Duration) runstate.MergeQueuePass {
	f.T.Helper()
	f.Worker.Pipeline.Config.Triage.StuckMergeAge = config.Duration(time.Hour)
	driver := f.Driver()
	driver.Now = func() time.Time { return time.Now().Add(ahead) }
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	return driver.Pass(ctx, QueueKey)
}

func (f *PromotionFixture) ForgeReading() runstate.MergeQueueForgeReading {
	f.T.Helper()
	reading, found, err := f.Queue.ForgeReading(QueueKey, f.Entry.EntryID)
	if err != nil || !found {
		f.T.Fatalf("ForgeReading() = %t, %v; want the latest reading kept on the entry", found, err)
	}
	return reading
}
