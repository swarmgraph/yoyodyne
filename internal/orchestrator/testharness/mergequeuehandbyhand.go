package testharness

import (
	"context"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// RunPullRequestForge answers about the run's own pull request as a test says,
// and asks the forge it wraps about every other branch.
type RunPullRequestForge struct {
	orchestrator.PullRequests
	Branch string
	Answer publish.PullRequest
}

func (f *RunPullRequestForge) State(ctx context.Context, head string) (publish.PullRequest, error) {
	if head == f.Branch {
		return f.Answer, nil
	}
	return f.PullRequests.State(ctx, head)
}

// RunPullRequestReads gives a queue stopped on its entry a run whose own pull request
// the forge answers about as answer, and a repair that records what it is
// given.
func (f *PromotionFixture) RunPullRequestReads(answer publish.PullRequest) *RecordingRepair {
	f.T.Helper()
	f.Run.AdmittedRun.State.Branch = "change"
	f.Run.AdmittedRun.State.PullRequest = &runstate.PullRequest{Branch: "change", Number: 1926, URL: "https://forge.example/pull/1926", HeadCommit: f.Head}
	pipeline := *f.Promoter.Pipeline
	pipeline.Publisher = &RunPullRequestForge{PullRequests: pipeline.Publisher, Branch: "change", Answer: answer}
	f.Promoter.Pipeline = &pipeline
	repair := &RecordingRepair{}
	f.Promoter.Repair = repair
	return repair
}

func (f *PromotionFixture) HandBackByHand(reason string) orchestrator.MergeQueuePromotion {
	f.T.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	handed, err := f.Promoter.HandBack(ctx, QueueKey, f.Entry.EntryID, reason)
	if err != nil {
		f.T.Fatalf("HandBack() error = %v", err)
	}
	return handed
}
