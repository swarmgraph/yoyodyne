package orchestrator

// The review of a candidate of three entries, through the queue's worker and
// its recovery: the reviewer is given every entry with its own work item, and
// what follows each of its three verdicts — the candidate approved, the second
// entry refused by name, the candidate refused as a whole — is exactly that
// verdict's: only the second entry's run is handed the second's refusal, and a
// refusal of the whole splits the candidate and hands nothing to any run.

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/review"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// threeEntryCandidate is a fixture whose first entry was verified alone, and
// whose queue then holds two more entries for items of their own, with a
// candidate of all three recorded for the first entry: checked and passed, and
// not yet reviewed. The first entry's own candidate is set aside because the
// target is to be read as having moved.
//
// A selection given is recorded as the choice that built the candidate of
// three, such as a document candidate's.
func threeEntryCandidate(t *testing.T, selection ...*runstate.MergeQueueSelection) (*promotionFixture, []runstate.MergeQueueEntry, runstate.MergeQueueGeneration) {
	t.Helper()
	f := newPromotionFixture(t, landLocally)
	f.worker.Pipeline.Config.Execution.RepairAttemptsBeforeReplan = 2
	f.run.admittedRun.state.Branch = "change"
	alone := f.verify()
	second := f.admitAnotherFor(queueKey, "yoyodyne-second", "second", "second.txt", "second\n")
	third := f.admitAnotherFor(queueKey, "yoyodyne-third", "third", "third.txt", "third\n")
	f.tracker.HoldsItem(beads.WorkItem{ID: "yoyodyne-second", Title: "The second change", Description: "Add second.txt.", Status: "in_progress"})
	f.tracker.HoldsItem(beads.WorkItem{ID: "yoyodyne-third", Title: "The third change", Description: "Add third.txt.", Status: "in_progress"})
	entries := []runstate.MergeQueueEntry{f.entry, second, third}

	ctx := context.Background()
	worker, held, err := f.queue.LeaseWorker(ctx, queueKey)
	if err != nil || !held {
		t.Fatalf("LeaseWorker() = %t, %v", held, err)
	}
	defer func() { _ = worker.Release() }()
	set := alone
	set.Invalidated = &runstate.MergeQueueInvalidation{Reason: runstate.MergeQueueTargetMoved, ObservedTarget: alone.TargetBase, At: time.Now().UTC()}
	if err := f.queue.RecordGeneration(worker, queueKey, set); err != nil {
		t.Fatalf("set the first entry's own candidate aside: %v", err)
	}
	generation := alone
	generation.Number, generation.Review, generation.Invalidated, generation.Interruptions = alone.Number+1, nil, nil, nil
	generation.ShadowReview, generation.ReviewRouting = nil, nil
	generation.Heads, generation.Entries = nil, nil
	for _, entry := range entries {
		generation.Heads = append(generation.Heads, entry.Head())
		generation.Entries = append(generation.Entries, runstate.NewMergeQueueCandidateEntry(entry, entry.Head()))
	}
	binding := generation.Binding()
	checked := *alone.CheckRun
	checked.Binding = binding
	generation.CheckRun = &checked
	if alone.Paths != nil {
		paths := *alone.Paths
		paths.Binding = binding
		generation.Paths = &paths
	}
	generation.BaseCheck = nil
	if len(selection) > 0 {
		generation.Selection = selection[0]
	}
	if err := f.queue.RecordGeneration(worker, queueKey, generation); err != nil {
		t.Fatalf("record the candidate of three entries: %v", err)
	}
	return f, entries, generation
}

// reviewWith has the worker review the candidate, the reviewer answering with
// verdict, and returns the generation as it was recorded.
func reviewWith(t *testing.T, f *promotionFixture, generation runstate.MergeQueueGeneration, verdict review.Verdict) runstate.MergeQueueGeneration {
	t.Helper()
	_, model := f.worker.Pipeline.reviewerForChange(false)
	f.reviewer.instead = func(int) (review.Result, error, bool) {
		return review.Result{Verdict: verdict, Decision: verdict.Decision, RequestedModel: model, SessionID: "candidate-reviewer-session"}, nil, true
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	worker, held, err := f.queue.LeaseWorker(ctx, queueKey)
	if err != nil || !held {
		t.Fatalf("LeaseWorker() = %t, %v", held, err)
	}
	defer func() { _ = worker.Release() }()
	run, err := f.run.Load(f.entry.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.worker.review(ctx, worker, queueKey, f.entry, run, generation); err != nil {
		t.Fatalf("review() = %v", err)
	}
	generations := f.generationsOf(f.entry)
	return generations[len(generations)-1]
}

func TestTheReviewOfAThreeEntryCandidateIsGivenEachEntryWithItsOwnItem(t *testing.T) {
	t.Parallel()

	f, entries, generation := threeEntryCandidate(t)
	reviewed := reviewWith(t, f, generation, review.Verdict{Decision: review.DecisionApprove, Approves: review.ApprovesImplementation, Summary: "all three are sound"})
	if len(f.reviewer.requests) == 0 {
		t.Fatal("the candidate was not reviewed")
	}
	request := f.reviewer.requests[len(f.reviewer.requests)-1]
	if len(request.CandidateEntries) != 3 {
		t.Fatalf("the reviewer was told of %d entries, want 3: %#v", len(request.CandidateEntries), request.CandidateEntries)
	}
	for index, want := range []struct{ item, title, description string }{
		{"yoyodyne-task", "Add the feature", "Add feature.txt."},
		{"yoyodyne-second", "The second change", "Add second.txt."},
		{"yoyodyne-third", "The third change", "Add third.txt."},
	} {
		told := request.CandidateEntries[index]
		if told.EntryID != entries[index].EntryID || told.RunID != entries[index].RunID || told.WorkItemID != want.item || told.Title != want.title {
			t.Fatalf("entry %d told = %#v, want %s for %s", index+1, told, entries[index].EntryID, want.item)
		}
		heading := "entry id `" + entries[index].EntryID + "`: " + want.item + ", " + want.title
		at := strings.Index(request.Context, heading)
		if at < 0 || !strings.Contains(request.Context[at:], want.description) {
			t.Fatalf("context = %q, want %q under its own heading", request.Context, want.description)
		}
	}
	// The approval is bound to the candidate and its list of entries, and lands
	// the candidate.
	if reviewed.Review == nil || reviewed.Review.Decision != "approve" || reviewed.Review.Binding != reviewed.Binding() || len(reviewed.Review.RefusedEntries) != 0 {
		t.Fatalf("review = %#v, want an approval bound to the candidate", reviewed.Review)
	}
	if err := reviewed.Gate(f.configured()); err != nil {
		t.Fatalf("Gate() = %v, want the approved candidate able to land", err)
	}
}

func TestARefusalOfTheSecondOfThreeEntriesHandsBackOnlyThatEntrysRun(t *testing.T) {
	t.Parallel()

	f, entries, generation := threeEntryCandidate(t)
	repair := &recordingRepair{}
	f.promoter.Repair = repair
	reviewed := reviewWith(t, f, generation, review.Verdict{
		Decision: review.DecisionRepair, Summary: "the second change does not do what its item asks", Refuses: []string{entries[1].EntryID},
		Findings: []review.Finding{{Severity: review.SeverityMajor, Message: entries[1].EntryID + ": second.txt is never read"}},
	})
	if reviewed.Review == nil || !slices.Equal(reviewed.Review.RefusedEntries, []string{entries[1].EntryID}) {
		t.Fatalf("review = %#v, want the second entry refused by name", reviewed.Review)
	}

	recovered, err := f.recover()
	if err != nil || recovered.Failure.Class != runstate.MergeQueueCandidateDefect || len(recovered.Failure.RefusedEntries) != 1 {
		t.Fatalf("Recover() = %#v, %v; want the refusal of the second entry read as its defect", recovered, err)
	}
	if repair.count() != 1 || repair.entity != entries[1].RunID {
		t.Fatalf("handed back %d times, to run %s; want once, to the second entry's run %s", repair.count(), repair.entity, entries[1].RunID)
	}
	handback := f.landingOf(entries[1]).Handback
	if handback == nil || handback.Continuation != runstate.MergeQueueContinueRepair || handback.HandedBackAt == nil ||
		handback.Review == nil || len(handback.Review.Findings) != 1 || handback.Generation != reviewed.Number ||
		!strings.Contains(handback.Reason, "refused this change (yoyodyne-second") {
		t.Fatalf("second entry's handback = %#v, want a repair for its own run naming the refusal", handback)
	}
	for _, kept := range []runstate.MergeQueueEntry{entries[0], entries[2]} {
		if landing := f.landingOf(kept); landing.Handback != nil {
			t.Fatalf("entry %d was handed back (%#v), and its change was not refused", kept.Order, landing.Handback)
		}
	}
	// The candidate is set aside, so the first entry is built again without the
	// refused one, and charged nothing.
	newest := f.generationsOf(entries[0])
	if set := newest[len(newest)-1]; set.Invalidated == nil || set.Invalidated.Reason != runstate.MergeQueueEntriesRefused {
		t.Fatalf("candidate = %#v, want it set aside for its refused entry", set.Invalidated)
	}
	// The two changes nobody refused are one part, built again together next.
	if split := f.splitOf(entries[0]); split.Kind != runstate.MergeQueueSplitRefusedEntries || len(split.Parts) != 1 ||
		!slices.Equal(split.Parts[0], []string{entries[0].EntryID, entries[2].EntryID}) {
		t.Fatalf("split = %#v, want the first and third entries as one part", split)
	}
	if again, err := f.recover(); err != nil || repair.count() != 1 || again.Handback != nil {
		t.Fatalf("Recover() again = %#v, %v; want nothing handed back twice", again, err)
	}
}

func TestARefusalOfAThreeEntryCandidateAsAWholeSplitsIt(t *testing.T) {
	t.Parallel()

	f, entries, generation := threeEntryCandidate(t)
	repair := &recordingRepair{}
	f.promoter.Repair = repair
	reviewWith(t, f, generation, review.Verdict{
		Decision: review.DecisionRepair, Summary: "the first and third rename the same function",
		Findings: []review.Finding{{Severity: review.SeverityMajor, Message: "the changes break each other"}},
	})
	recovered, err := f.recover()
	if err != nil || recovered.Failure.Class != runstate.MergeQueueCandidateDefect || recovered.Failure.Attributed || len(recovered.Failure.RefusedEntries) != 0 {
		t.Fatalf("Recover() = %#v, %v; want a defect of the candidate no one entry answers for", recovered, err)
	}
	// Nothing names the change at fault, so the candidate is cut into parts and
	// nobody is handed back or charged.
	if recovered.Handback != nil || repair.count() != 0 {
		t.Fatalf("handback = %#v, handed to a run %d times; want the candidate split and nothing charged", recovered.Handback, repair.count())
	}
	split := f.splitOf(entries[0])
	if split.Kind != runstate.MergeQueueSplitReview || !strings.Contains(split.Why, "the first and third rename the same function") {
		t.Fatalf("split = %#v, want it split for the review's refusal", split)
	}
	for _, entry := range entries {
		if landing := f.landingOf(entry); landing.Handback != nil || landing.Split == nil {
			t.Fatalf("entry %s = handed back %#v, mark %#v; want it waiting in a part of the split", entry.EntryID, landing.Handback, landing.Split)
		}
	}
}
