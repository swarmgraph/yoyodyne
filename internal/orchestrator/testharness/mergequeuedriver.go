package testharness

import (
	"context"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/review"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func (f *PromotionFixture) Driver() orchestrator.MergeQueueDriver {
	return orchestrator.MergeQueueDriver{Worker: f.Worker, Promoter: f.Promoter, Queues: f.Queue}
}

func (f *PromotionFixture) Pass(key runstate.MergeQueueKey) runstate.MergeQueuePass {
	f.T.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	return f.Driver().Pass(ctx, key)
}

// AdmitAnother commits a change of its own on a branch off target and admits
// it behind whatever the queue holds, for a run of its own.
func (f *PromotionFixture) AdmitAnother(key runstate.MergeQueueKey, branch, file, content string) runstate.MergeQueueEntry {
	f.T.Helper()
	return f.AdmitAnotherFor(key, "yoyodyne-task", branch, file, content)
}

// AdmitAnotherFor is AdmitAnother for a change made for workItem.
func (f *PromotionFixture) AdmitAnotherFor(key runstate.MergeQueueKey, workItem, branch, file, content string) runstate.MergeQueueEntry {
	f.T.Helper()
	RunPipelineGit(f.T, f.Repository, "switch", "-c", branch, key.TargetBranch)
	WriteQueueFile(f.T, f.Repository, file, content)
	RunPipelineGit(f.T, f.Repository, "add", file)
	RunPipelineGit(f.T, f.Repository, "commit", "-m", "the change on "+branch)
	head := GitLine(f.T, f.Repository, "rev-parse", "HEAD")
	RunPipelineGit(f.T, f.Repository, "switch", "main")
	runID, err := runstate.NewRunID()
	if err != nil {
		f.T.Fatal(err)
	}
	if f.Run.AdmittedRun.Others == nil {
		f.Run.AdmittedRun.Others = map[string]runstate.State{}
	}
	f.Run.AdmittedRun.Others[runID] = runstate.State{
		RunID: runID, WorkItemID: workItem, ProviderSessionID: "developer-session-" + branch, Branch: branch,
		ReviewDecision: string(review.DecisionApprove), ReviewSessionID: "earlier-reviewer-session", ReviewHeadCommit: head,
	}
	entry, _, err := f.Queue.Admit(context.Background(), runstate.MergeQueueAdmission{
		Key: key, WorkItemID: workItem, WorkItemTitle: "The change on " + branch, RunID: runID,
		ApprovedHead: head, IntegrationPolicy: "automatic", Mode: runstate.MergeQueueHarness, ModeEvidence: HarnessModeEvidence(),
	})
	if err != nil {
		f.T.Fatal(err)
	}
	return entry
}

func (f *PromotionFixture) Pending() []runstate.MergeQueueKey {
	f.T.Helper()
	pending, err := f.Driver().Pending()
	if err != nil {
		f.T.Fatalf("Pending() error = %v", err)
	}
	return pending
}

// AheadClock is the wall clock moved on by a fixed span, so a test can stand
// at a later moment without waiting for it.
type AheadClock struct{ By time.Duration }

func (c AheadClock) Now() time.Time { return time.Now().Add(c.By) }
