package orchestrator

// The merge queue's driver: one pass of a queue takes an admitted change from
// candidate to landing by itself, only the candidate's own checks and review
// land it, one process works a queue at a time while another target's queue
// moves beside it, what was admitted drains after the switch is turned off and
// across a restart, and the failures a candidate meets are charged to the
// change only where they are the change's. The project's checks here are shell
// commands over its own files, nothing to do with Go.

import (
	"context"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/review"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func (f *promotionFixture) driver() MergeQueueDriver {
	return MergeQueueDriver{Worker: f.worker, Promoter: f.promoter, Queues: f.queue}
}

func (f *promotionFixture) pass(key runstate.MergeQueueKey) runstate.MergeQueuePass {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	return f.driver().Pass(ctx, key)
}

// admitAnother commits a change of its own on a branch off target and admits
// it behind whatever the queue holds, for a run of its own.
func (f *promotionFixture) admitAnother(key runstate.MergeQueueKey, branch, file, content string) runstate.MergeQueueEntry {
	f.t.Helper()
	return f.admitAnotherFor(key, "yoyodyne-task", branch, file, content)
}

// admitAnotherFor is admitAnother for a change made for workItem.
func (f *promotionFixture) admitAnotherFor(key runstate.MergeQueueKey, workItem, branch, file, content string) runstate.MergeQueueEntry {
	f.t.Helper()
	runPipelineGit(f.t, f.repository, "switch", "-c", branch, key.TargetBranch)
	writeQueueFile(f.t, f.repository, file, content)
	runPipelineGit(f.t, f.repository, "add", file)
	runPipelineGit(f.t, f.repository, "commit", "-m", "the change on "+branch)
	head := gitLine(f.t, f.repository, "rev-parse", "HEAD")
	runPipelineGit(f.t, f.repository, "switch", "main")
	runID, err := runstate.NewRunID()
	if err != nil {
		f.t.Fatal(err)
	}
	if f.run.admittedRun.others == nil {
		f.run.admittedRun.others = map[string]runstate.State{}
	}
	f.run.admittedRun.others[runID] = runstate.State{
		RunID: runID, WorkItemID: workItem, ProviderSessionID: "developer-session-" + branch, Branch: branch,
		ReviewDecision: string(review.DecisionApprove), ReviewSessionID: "earlier-reviewer-session", ReviewHeadCommit: head,
	}
	entry, _, err := f.queue.Admit(context.Background(), runstate.MergeQueueAdmission{
		Key: key, WorkItemID: workItem, WorkItemTitle: "The change on " + branch, RunID: runID,
		ApprovedHead: head, IntegrationPolicy: "automatic", Mode: runstate.MergeQueueHarness, ModeEvidence: harnessModeEvidence(),
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return entry
}

func (f *promotionFixture) pending() []runstate.MergeQueueKey {
	f.t.Helper()
	pending, err := f.driver().Pending()
	if err != nil {
		f.t.Fatalf("Pending() error = %v", err)
	}
	return pending
}

// aheadClock is the wall clock moved on by a fixed span, so a test can stand
// at a later moment without waiting for it.
type aheadClock struct{ by time.Duration }

func (c aheadClock) Now() time.Time { return time.Now().Add(c.by) }
