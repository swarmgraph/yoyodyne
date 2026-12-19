package testharness

import (
	"slices"

	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// failAndSplit works the next candidate, which must fail, and recovers it.
func (f *PromotionFixture) FailAndRecover(want []string) orchestrator.MergeQueueRecovery {
	f.T.Helper()
	verification, err := f.Work()
	if err != nil || verification.Verified {
		f.T.Fatalf("Work() = verified %v, refusal %q, %v; want the candidate of %v to fail", verification.Verified, verification.Refusal, err, want)
	}
	if got := EntryIDs(verification.Generation.Entries); !slices.Equal(got, want) {
		f.T.Fatalf("the failing candidate carried %v, want %v", got, want)
	}
	recovered, err := f.Recover()
	if err != nil {
		f.T.Fatalf("Recover() = %v", err)
	}
	return recovered
}

// LandNext works the next candidate, which must carry want and pass, and lands
// it.
func (f *PromotionFixture) LandNext(want []string) runstate.MergeQueueGeneration {
	f.T.Helper()
	generation := f.Verify()
	if got := EntryIDs(generation.Entries); !slices.Equal(got, want) {
		f.T.Fatalf("the candidate verified carried %v, want %v", got, want)
	}
	if promotion, err := f.Promote(); err != nil || !promotion.Landed {
		f.T.Fatalf("Promote() = %#v, %v; want the candidate of %v landed", promotion, err, want)
	}
	return generation
}

// SplitOf is the split written on the newest generation of entry.
func (f *PromotionFixture) SplitOf(entry runstate.MergeQueueEntry) runstate.MergeQueueSplit {
	f.T.Helper()
	generations := f.GenerationsOf(entry)
	newest := generations[len(generations)-1]
	if newest.Split == nil || newest.Invalidated == nil {
		f.T.Fatalf("entry %s's newest candidate = invalidated %#v, split %#v; want it split", entry.EntryID, newest.Invalidated, newest.Split)
	}
	return *newest.Split
}
