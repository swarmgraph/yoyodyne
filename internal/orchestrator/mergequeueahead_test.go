package orchestrator

// Checking the next merge queue candidate while the current one is still being
// checked (mergequeueahead.go): a candidate checked ahead lands only once the
// candidate before it landed as exactly the commit it was built on, and is
// thrown away and built again on the real target, with nothing charged to its
// change, when the one before it fails, is withdrawn, or lands as another
// commit. The project's checks here are shell commands over its own files.

import (
	"context"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func (f *promotionFixture) generationsOf(entry runstate.MergeQueueEntry) []runstate.MergeQueueGeneration {
	f.t.Helper()
	generations, err := f.queue.Generations(queueKey, entry.EntryID)
	if err != nil {
		f.t.Fatalf("Generations() error = %v", err)
	}
	return generations
}

func (f *promotionFixture) landingOf(entry runstate.MergeQueueEntry) runstate.MergeQueueLanding {
	f.t.Helper()
	landing, _, err := f.queue.Landing(queueKey, entry.EntryID)
	if err != nil {
		f.t.Fatalf("Landing() error = %v", err)
	}
	return landing
}

// assertRebuiltUncharged checks the entry's candidate checked ahead was thrown
// away as a base that did not land, a candidate built on the real target
// landed in its place, and nothing about it was handed back or charged.
func (f *promotionFixture) assertRebuiltUncharged(entry runstate.MergeQueueEntry, ahead string) {
	f.t.Helper()
	generations := f.generationsOf(entry)
	if len(generations) != 2 {
		f.t.Fatalf("generations of the entry behind = %d, want the one checked ahead and its rebuild", len(generations))
	}
	first, second := generations[0], generations[1]
	if first.BuiltAhead == nil || first.TargetBase != ahead || first.Invalidated == nil || first.Invalidated.Reason != runstate.MergeQueueBaseNotLanded {
		f.t.Fatalf("generation 1 = built ahead %#v on %s, invalidated %#v; want it built on %s and thrown away because that did not land", first.BuiltAhead, first.TargetBase, first.Invalidated, ahead)
	}
	if second.BuiltAhead != nil || second.TargetBase == ahead {
		f.t.Fatalf("generation 2 = built ahead %#v on %s, want it built on the real target", second.BuiltAhead, second.TargetBase)
	}
	landing := f.landingOf(entry)
	if landing.Handback != nil {
		f.t.Fatalf("handback = %#v, want nothing handed back for a base that did not land", landing.Handback)
	}
	if landing.Completion == nil || !landing.Completion.Whole() || landing.Completion.Landed != second.Candidate || landing.Completion.TargetBase != second.TargetBase {
		f.t.Fatalf("completion = %#v, want the rebuilt candidate landed", landing.Completion)
	}
	if run := f.run.admittedRun.others[entry.RunID]; run.RepairAttempts != 0 {
		f.t.Fatalf("the run behind spent %d repair attempts, want none", run.RepairAttempts)
	}
}

// priorityFixture is a queue landing locally whose first change is priority 0
// code, with a priority 2 change admitted behind it, checked ahead by a check
// every candidate passes.
func priorityFixture(t *testing.T) (*promotionFixture, runstate.MergeQueueEntry) {
	t.Helper()
	f := newPromotionFixture(t, landLocally)
	f.worker.CheckAhead = true
	f.worker.Pipeline.Config.Checks = []string{"true"}
	f.tracker.Item.Priority = 0
	f.tracker.HoldsItem(beads.WorkItem{ID: "yoyodyne-older", Title: "Older work", Status: "open", Priority: 2})
	f.tracker.HoldsItem(beads.WorkItem{ID: "yoyodyne-urgent", Title: "Urgent work", Status: "open", Priority: 0})
	older := f.admitAnotherFor(queueKey, "yoyodyne-older", "older", "older.txt", "priority 2 code\n")
	return f, older
}

// A candidate checked ahead on an entry that then never landed as that
// candidate does not count as already being checked: it can never land, so it
// does not go ahead of priority 0 code the order puts first.
func TestACandidateCheckedAheadOfAnEntryThatNeverLandedDoesNotJumpTheOrder(t *testing.T) {
	t.Parallel()

	f, older := priorityFixture(t)
	verification, err := f.work()
	if err != nil || !verification.Verified || verification.Ahead == nil || verification.Ahead.Entry.EntryID != older.EntryID || !verification.Ahead.Verified {
		t.Fatalf("Work() = %#v (ahead %#v), %v; want the first verified and the priority 2 entry verified ahead of it", verification, verification.Ahead, err)
	}
	if withdrawn, err := f.promoter.Withdraw(context.Background(), queueKey, f.entry.EntryID, "its head is to be rewritten"); err != nil || !withdrawn.Withdrawn {
		t.Fatalf("Withdraw() = %#v, %v; want the first entry withdrawn", withdrawn, err)
	}
	urgent := f.admitAnotherFor(queueKey, "yoyodyne-urgent", "urgent", "urgent.txt", "priority 0 code\n")
	choice, found, err := f.worker.next(context.Background(), queueKey)
	if err != nil || !found {
		t.Fatalf("next() found %v, %v; want an entry", found, err)
	}
	if choice.Entry.EntryID != urgent.EntryID || choice.Rule != MergeQueueRuleUrgent {
		t.Fatalf("chose entry %d by %q, want the priority 0 entry %d by %q ahead of the priority 2 entry %d checked ahead of a withdrawn one", choice.Entry.Order, choice.Rule, urgent.Order, MergeQueueRuleUrgent, older.Order)
	}
}
