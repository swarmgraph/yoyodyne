package testharness

import (
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// PassAgain is a pass asked for again by the session that comes back, retried
// for a bounded while where it waits on a stage an earlier start may still
// hold, for the reason QueueFixture.restart gives.
func (f *PromotionFixture) PassAgain(key runstate.MergeQueueKey) runstate.MergeQueuePass {
	f.T.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		pass := f.Pass(key)
		if pass.Outcome != runstate.MergeQueuePassWaiting || !strings.Contains(pass.Says, "may still be running from an earlier start") || time.Now().After(deadline) {
			return pass
		}
		time.Sleep(50 * time.Millisecond)
	}
}
