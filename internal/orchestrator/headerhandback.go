package orchestrator

// Reading a weekly header landing's run as the merge queue left it. The queue
// ordinarily writes a hand-back onto the run it hands back
// (MergeQueueRunHandback.HandBack). Where it could not, because the build
// working the queue could not read the run's record or the record would not
// take the write, only the queue's own record says so, and the run goes on
// reading as passed and waiting. No person and no developer takes such a
// landing up, so the harness writes the hand-back onto the run itself the next
// time it reads it, by the same steps, and from then on the run says it was
// handed back, can be retired, and is made again where the reason was only that
// it no longer merges (runstate/headerweek.go).

import (
	"context"
	"fmt"

	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// HeaderHandbackQueue is the merge queue's own record of what became of an
// entry. It is satisfied by *runstate.MergeQueueStore.
type HeaderHandbackQueue interface {
	Entries(key runstate.MergeQueueKey) ([]runstate.MergeQueueEntry, error)
	Landing(key runstate.MergeQueueKey, entryID string) (runstate.MergeQueueLanding, bool, error)
}

// HeaderHandbacks reads a weekly header landing's run, writing onto it first a
// hand-back only the queue's record holds. Queue is nil where the project has
// no merge queue.
type HeaderHandbacks struct {
	Runs  *runstate.Store
	Queue HeaderHandbackQueue
}

// Read is the run's record. A run nobody recorded is fs.ErrNotExist.
func (h HeaderHandbacks) Read(ctx context.Context, runID string) (runstate.State, error) {
	state, err := h.Runs.Load(runID)
	if err != nil || h.Queue == nil || state.Headers == nil || !state.AwaitingMergeQueue() {
		return state, err
	}
	key, entryID := state.MergeQueue.Key(), state.MergeQueue.EntryID
	landing, found, err := h.Queue.Landing(key, entryID)
	if err != nil {
		return state, fmt.Errorf("read what the merge queue did with run %s: %w", runID, err)
	}
	if !found || landing.Handback == nil || landing.Completion != nil || landing.LandedWith != nil {
		return state, nil
	}
	handback := *landing.Handback
	if handbackOwed(handback) || handback.Continuation == runstate.MergeQueueLandedOutside || handback.TransferTo != "" {
		// The queue has still to give it to the run, or has not handed it back.
		return state, nil
	}
	entries, err := h.Queue.Entries(key)
	if err != nil {
		return state, fmt.Errorf("read the merge queue's entry for run %s: %w", runID, err)
	}
	for _, entry := range entries {
		if entry.EntryID != entryID {
			continue
		}
		if conflict := handback.Conflict; conflict != nil {
			// The queue's reason goes on to say why it could not write to the run,
			// which no longer holds once this has.
			handback.Reason = conflictReason(entry, conflict.TargetBase, conflict.Paths, conflict.Omitted)
		}
		handback.Continuation, handback.Mover = runstate.MergeQueueContinueRepair, ownership.MoverHarness
		repair := MergeQueueRunHandback{Store: h.Runs, Tracker: HarnessRunItems{Runs: h.Runs}}
		if _, err := repair.HandBack(ctx, entry, handback); err != nil {
			return state, fmt.Errorf("write the merge queue's hand-back onto run %s: %w", runID, err)
		}
		return h.Runs.Load(runID)
	}
	return state, nil
}
