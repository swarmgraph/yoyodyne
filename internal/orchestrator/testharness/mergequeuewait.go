package testharness

import (
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
)

func (r *QueueRun) Reconciler(store orchestrator.ReconcileStore, queues orchestrator.ReconcileMergeQueues) orchestrator.Reconciler {
	return orchestrator.Reconciler{Tracker: r.Tracker, Worktrees: r.Pipeline.Worktrees.(*gitworktree.Manager), Store: store, MergeQueues: queues}
}

// QueueRepository is the repository the fixture's queue is keyed by, read off
// the one queue it holds.
func (r *QueueRun) QueueRepository(t *testing.T) string {
	t.Helper()
	keys, err := r.Queue.Keys()
	if err != nil || len(keys) != 1 {
		t.Fatalf("queues = %#v, %v", keys, err)
	}
	return keys[0].Repository
}
