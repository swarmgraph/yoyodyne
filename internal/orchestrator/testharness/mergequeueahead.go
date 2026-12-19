package testharness

import (
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func (f *PromotionFixture) GenerationsOf(entry runstate.MergeQueueEntry) []runstate.MergeQueueGeneration {
	f.T.Helper()
	generations, err := f.Queue.Generations(QueueKey, entry.EntryID)
	if err != nil {
		f.T.Fatalf("Generations() error = %v", err)
	}
	return generations
}

func (f *PromotionFixture) LandingOf(entry runstate.MergeQueueEntry) runstate.MergeQueueLanding {
	f.T.Helper()
	landing, _, err := f.Queue.Landing(QueueKey, entry.EntryID)
	if err != nil {
		f.T.Fatalf("Landing() error = %v", err)
	}
	return landing
}

// AssertRebuiltUncharged checks the entry's candidate checked ahead was thrown
// away as a base that did not land, a candidate built on the real target
// landed in its place, and nothing about it was handed back or charged.
func (f *PromotionFixture) AssertRebuiltUncharged(entry runstate.MergeQueueEntry, ahead string) {
	f.T.Helper()
	generations := f.GenerationsOf(entry)
	if len(generations) != 2 {
		f.T.Fatalf("generations of the entry behind = %d, want the one checked ahead and its rebuild", len(generations))
	}
	first, second := generations[0], generations[1]
	if first.BuiltAhead == nil || first.TargetBase != ahead || first.Invalidated == nil || first.Invalidated.Reason != runstate.MergeQueueBaseNotLanded {
		f.T.Fatalf("generation 1 = built ahead %#v on %s, invalidated %#v; want it built on %s and thrown away because that did not land", first.BuiltAhead, first.TargetBase, first.Invalidated, ahead)
	}
	if second.BuiltAhead != nil || second.TargetBase == ahead {
		f.T.Fatalf("generation 2 = built ahead %#v on %s, want it built on the real target", second.BuiltAhead, second.TargetBase)
	}
	landing := f.LandingOf(entry)
	if landing.Handback != nil {
		f.T.Fatalf("handback = %#v, want nothing handed back for a base that did not land", landing.Handback)
	}
	if landing.Completion == nil || !landing.Completion.Whole() || landing.Completion.Landed != second.Candidate || landing.Completion.TargetBase != second.TargetBase {
		f.T.Fatalf("completion = %#v, want the rebuilt candidate landed", landing.Completion)
	}
	if run := f.Run.AdmittedRun.Others[entry.RunID]; run.RepairAttempts != 0 {
		f.T.Fatalf("the run behind spent %d repair attempts, want none", run.RepairAttempts)
	}
}
