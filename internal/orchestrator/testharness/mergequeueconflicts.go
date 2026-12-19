package testharness

import (
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// HoldWork pauses the operator's harness activity, so a pass builds its head
// candidate and then waits with nothing checked, reviewed or landed.
func (f *PromotionFixture) HoldWork() {
	f.T.Helper()
	if _, err := f.Worker.Pipeline.Holds.(*runstate.OperatorHoldStore).Hold(time.Now()); err != nil {
		f.T.Fatal(err)
	}
}

// LandOnTarget commits content to file on main.
func (f *PromotionFixture) LandOnTarget(file, content string) {
	f.T.Helper()
	WriteQueueFile(f.T, f.Repository, file, content)
	RunPipelineGit(f.T, f.Repository, "add", file)
	RunPipelineGit(f.T, f.Repository, "commit", "-m", "somebody else's "+file)
}

func (f *PromotionFixture) HandbackOf(entry runstate.MergeQueueEntry) *runstate.MergeQueueHandback {
	f.T.Helper()
	landing, _, err := f.Queue.Landing(QueueKey, entry.EntryID)
	if err != nil {
		f.T.Fatal(err)
	}
	return landing.Handback
}
