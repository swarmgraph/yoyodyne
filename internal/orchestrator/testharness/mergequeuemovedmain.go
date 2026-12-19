package testharness

import (
	"context"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// AssertChargedNothing checks a moved main wrote nothing to the run and handed
// nothing back, which is where a repair would be charged.
func (f *PromotionFixture) AssertChargedNothing() {
	f.T.Helper()
	if f.Run.SaveCount() != 0 || f.Landing().Handback != nil {
		f.T.Fatal("the moved main wrote to the run or handed the entry back, which is where a repair would be charged")
	}
}

// RecordForgePush writes down that the worker pushed the entry's newest
// candidate to GitHub for its checks, on pull request 1.
func (f *PromotionFixture) RecordForgePush() runstate.MergeQueueGeneration {
	f.T.Helper()
	generations := f.Generations()
	generation := generations[len(generations)-1]
	generation.ForgePush = &runstate.MergeQueueForgePush{Binding: generation.Binding(), Branch: runstate.MergeQueueCandidateBranch(f.Entry.EntryID),
		Commit: generation.Candidate, PushedAt: time.Now().UTC(), PullRequest: 1}
	worker, held, err := f.Queue.LeaseWorker(context.Background(), QueueKey)
	if err != nil || !held {
		f.T.Fatalf("LeaseWorker() = %t, %v", held, err)
	}
	defer func() { _ = worker.Release() }()
	if err := f.Queue.RecordGeneration(worker, QueueKey, generation); err != nil {
		f.T.Fatalf("record the worker's push: %v", err)
	}
	return generation
}
