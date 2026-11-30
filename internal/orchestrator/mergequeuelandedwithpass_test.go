package orchestrator

// The pass after a candidate of two code entries landed. The second entry's
// own pull request shows as merged on the forge once the candidate carrying
// its head lands, and its head is on the target, which is exactly what the
// look for a change landed outside the queue (mergequeueoutside.go) reads. The
// entry landed inside the candidate, so the pass must leave it as landed with
// that candidate and go on to the entry behind it, whether its record already
// said so or the process stopped before writing it.

import (
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// twoEntryCandidate is the codeBatch fixture sharing candidates two at a time,
// with its first candidate built and checked: the first two entries are in it
// and the third waits behind it.
func twoEntryCandidate(t *testing.T) (*promotionFixture, []runstate.MergeQueueEntry, runstate.MergeQueueGeneration, *tellingCompletion) {
	t.Helper()
	f, entries := codeBatch(t, 2)
	told := &tellingCompletion{runs: map[string][]runstate.MergeQueueCompletion{}, items: map[string]int{}, notes: map[string]string{}}
	f.promoter.Completion = told
	generation := f.verify()
	listed, err := generation.CandidateEntries()
	if err != nil || len(listed) != 2 || listed[0].EntryID != entries[0].EntryID || listed[1].EntryID != entries[1].EntryID {
		t.Fatalf("the candidate carries %v (%v), want the first two entries", entryIDs(listed), err)
	}
	return f, entries, generation, told
}

// secondMergedOnTheForge gives the second entry's run a pull request the forge
// answers is merged, by the candidate's merge commit, as GitHub answers once a
// candidate carrying the request's head lands.
func secondMergedOnTheForge(f *promotionFixture, second runstate.MergeQueueEntry, merged string) {
	f.t.Helper()
	state := f.run.admittedRun.others[second.RunID]
	state.PullRequest = &runstate.PullRequest{Branch: state.Branch, Number: 3414, URL: "https://forge.example/pull/3414", HeadCommit: second.Head()}
	f.run.admittedRun.others[second.RunID] = state
	pipeline := *f.promoter.Pipeline
	pipeline.Publisher = &handActedForge{answer: publish.PullRequest{Number: 3414, State: "closed", Merged: true, MergeCommit: merged}}
	f.promoter.Pipeline = &pipeline
}

// assertQueueMovedOn checks the pass after the landing went on and landed the
// third entry, with the second entry recorded as landed with the first's
// candidate and with no turn in the queue of its own.
func assertQueueMovedOn(t *testing.T, f *promotionFixture, entries []runstate.MergeQueueEntry, generation runstate.MergeQueueGeneration, told *tellingCompletion, pass runstate.MergeQueuePass) {
	t.Helper()
	if pass.Outcome == runstate.MergeQueuePassStopped {
		t.Fatalf("the pass after the landing stopped: %+v", pass)
	}
	second := f.landingOf(entries[1])
	if second.LandedWith == nil || second.LandedWith.EntryID != entries[0].EntryID || second.LandedWith.Landed != generation.Candidate {
		t.Fatalf("the second entry's landing = %+v, want it landed with the first entry's candidate %s", second.LandedWith, generation.Candidate)
	}
	if second.Handback != nil || second.Completion != nil {
		t.Fatalf("the second entry was given a turn of its own: handback %+v, completion %+v", second.Handback, second.Completion)
	}
	first := f.landingOf(entries[0]).Completion
	if first == nil || !first.Whole() || len(first.With) != 1 || first.With[0].RunAt == nil || first.With[0].WorkItemAt == nil {
		t.Fatalf("the first entry's completion = %+v, want it whole with the second entry's run and item told", first)
	}
	if third := f.landingOf(entries[2]).Completion; third == nil || !third.Whole() {
		t.Fatalf("the third entry's completion = %+v, want the queue to have gone on and landed it", third)
	}
	// The second entry's run and item are told once, of the candidate's merge
	// commit and the entry it landed with, as any landed entry's are.
	got := told.runs[entries[1].RunID]
	if len(got) != 1 || got[0].Landed != generation.Candidate || len(got[0].With) != 1 || got[0].With[0].EntryID != entries[0].EntryID {
		t.Fatalf("the second entry's run was told %+v, want the merge %s with the first entry, once", got, generation.Candidate)
	}
	if told.items[entries[1].WorkItemID] != 1 || !strings.Contains(told.notes[entries[1].WorkItemID], "It landed in the same merge as") {
		t.Fatalf("the second entry's item was settled %d times with %q, want once naming the merge it shared", told.items[entries[1].WorkItemID], told.notes[entries[1].WorkItemID])
	}
}

func TestThePassAfterATwoEntryCandidateLandsGoesOnToTheNextEntry(t *testing.T) {
	t.Parallel()

	f, entries, generation, told := twoEntryCandidate(t)
	promotion, err := f.promote()
	if err != nil || !promotion.Landed || !promotion.Completed {
		t.Fatalf("Promote() = %#v, %v; want the candidate landed and its completion whole", promotion, err)
	}
	if second := f.landingOf(entries[1]); second.LandedWith == nil {
		t.Fatalf("the second entry's landing = %+v, want it recorded as landed in the same step", second)
	}
	secondMergedOnTheForge(f, entries[1], generation.Candidate)

	assertQueueMovedOn(t, f, entries, generation, told, f.pass(queueKey))
}

func TestAnEntryLandedInACandidateButNotYetRecordedIsRecordedByTheNextPass(t *testing.T) {
	t.Parallel()

	f, entries, generation, told := twoEntryCandidate(t)
	// The process stops after the first entry's completion is written and
	// before the second entry's record says it landed with it.
	stopped := false
	f.landings.fail = func(landing runstate.MergeQueueLanding) (bool, error) {
		if landing.EntryID == entries[1].EntryID && landing.LandedWith != nil && !stopped {
			stopped = true
			return false, errStopped
		}
		return false, nil
	}
	if _, err := f.promote(); err == nil || !strings.Contains(err.Error(), errStopped.Error()) {
		t.Fatalf("Promote() = %v, want the stop before the second entry was recorded", err)
	}
	if second := f.landingOf(entries[1]); !second.Waiting() {
		t.Fatalf("the second entry's landing = %+v, want it still unrecorded", second)
	}
	if first := f.landingOf(entries[0]).Completion; first == nil || first.Whole() {
		t.Fatalf("the first entry's completion = %+v, want it written and not yet whole", first)
	}
	secondMergedOnTheForge(f, entries[1], generation.Candidate)

	assertQueueMovedOn(t, f, entries, generation, told, f.pass(queueKey))
}
