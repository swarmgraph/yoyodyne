package orchestrator

// A candidate of three entries that landed: the landing is recorded on its
// first entry's record naming the other two, each other entry's turn in the
// queue ends, every run is told the merge commit and the two entries landed
// with it, every work item is confirmed, and a process that stops part way
// leaves a record the next call finishes from without telling any run twice.

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// tellingCompletion records what each run and work item was told, and
// refuses one run once where a test asks.
type tellingCompletion struct {
	runs     map[string][]runstate.MergeQueueCompletion
	items    map[string]int
	notes    map[string]string
	failRun  string
	refusals int
}

func (c *tellingCompletion) RecordRun(_ context.Context, entry runstate.MergeQueueEntry, completion runstate.MergeQueueCompletion, _ *runstate.MergeQueueReviewEvidence) error {
	if entry.RunID == c.failRun && c.refusals > 0 {
		c.refusals--
		return errStopped
	}
	c.runs[entry.RunID] = append(c.runs[entry.RunID], completion)
	return nil
}

func (c *tellingCompletion) RecordWorkItem(_ context.Context, entry runstate.MergeQueueEntry, completion runstate.MergeQueueCompletion) error {
	c.items[entry.WorkItemID]++
	c.notes[entry.WorkItemID] = landedWithSentence(completion.With)
	return nil
}

func TestAThreeEntryCandidateLandsAndIsConfirmedOnAllThreeRuns(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	at := time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)
	key := runstate.MergeQueueKey{Repository: "yoyodyne", TargetBranch: "main"}
	queue, err := runstate.NewMergeQueueStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	var entries []runstate.MergeQueueEntry
	for index, letter := range []string{"a", "b", "c"} {
		runID, err := runstate.NewRunID()
		if err != nil {
			t.Fatal(err)
		}
		entry, _, err := queue.Admit(ctx, runstate.MergeQueueAdmission{
			Key: key, WorkItemID: "yoyodyne-item-" + letter, WorkItemTitle: "The change named " + letter, RunID: runID,
			ApprovedHead: strings.Repeat(string(rune('1'+index)), 40), IntegrationPolicy: "local", Mode: runstate.MergeQueueHarness,
			ModeEvidence: runstate.MergeQueueModeEvidence{Forge: "none", ObservedAt: at, Explanation: "the target is local"},
			At:           at.Add(time.Duration(index) * time.Minute),
		})
		if err != nil {
			t.Fatalf("Admit() = %v", err)
		}
		entries = append(entries, entry)
	}
	worker, held, err := queue.LeaseWorker(ctx, key)
	if err != nil || !held {
		t.Fatalf("LeaseWorker() = %t, %v", held, err)
	}
	t.Cleanup(func() { _ = worker.Release() })

	generation := runstate.MergeQueueGeneration{
		Number: 1, EntryID: entries[0].EntryID, EntryOrder: entries[0].Order, TargetBranch: "main",
		TargetBase: strings.Repeat("b", 40), Candidate: strings.Repeat("e", 40), Content: strings.Repeat("f", 40),
		Checks: runstate.NewMergeQueueCheckConfiguration([]string{"make test"}), AuthorSession: "session-author", CreatedAt: at,
	}
	for _, entry := range entries {
		generation.Heads = append(generation.Heads, entry.Head())
		generation.Entries = append(generation.Entries, runstate.NewMergeQueueCandidateEntry(entry, entry.Head()))
	}
	if err := queue.RecordGeneration(worker, key, generation); err != nil {
		t.Fatalf("RecordGeneration() = %v", err)
	}
	attempt := runstate.MergeQueuePromotionAttempt{
		Number: 1, Path: runstate.MergeQueueLandLocally, Generation: 1, Binding: generation.Binding(),
		TargetBase: generation.TargetBase, Candidate: generation.Candidate, IntendedAt: at,
	}
	attempt.Key = runstate.MergeQueuePromotionKey(entries[0].EntryID, 1, attempt.Path, attempt.Binding, attempt.Candidate)
	attempt.Mutations = []runstate.MergeQueueMutationRecord{{
		Mutation: runstate.MergeQueueMoveTarget, Key: attempt.MutationKey(runstate.MergeQueueMoveTarget), Commit: generation.Candidate,
		Expected: generation.TargetBase, RequestedAt: at, Settled: &runstate.MergeQueueSettlement{Result: runstate.MergeQueueMutationDone, At: at},
	}}
	attempt.Landed = &runstate.MergeQueueLanded{Commit: generation.Candidate, ConfirmedAt: at}
	landing := runstate.NewMergeQueueLanding(entries[0])
	landing.Attempts = []runstate.MergeQueuePromotionAttempt{attempt}
	if err := queue.RecordLanding(worker, key, landing); err != nil {
		t.Fatalf("RecordLanding() = %v", err)
	}

	told := &tellingCompletion{runs: map[string][]runstate.MergeQueueCompletion{}, items: map[string]int{}, notes: map[string]string{}, failRun: entries[1].RunID, refusals: 1}
	promoter := MergeQueuePromoter{Pipeline: &Pipeline{}, Queue: queue, Completion: told}
	complete := func() error {
		read, _, err := queue.Landing(key, entries[0].EntryID)
		if err != nil {
			t.Fatal(err)
		}
		q := &queuePromotion{p: promoter, worker: worker, key: key, entry: entries[0], landing: read}
		return q.recordCompletion(ctx)
	}

	// The second entry's run refuses, as a process stopping there would leave
	// it: the landing is on the first entry's record naming the other two, and
	// neither of the others is waiting in the queue any more.
	if err := complete(); !errors.Is(err, errStopped) {
		t.Fatalf("recordCompletion() = %v, want the run's refusal", err)
	}
	partial, _, err := queue.Landing(key, entries[0].EntryID)
	if err != nil || partial.Completion == nil || partial.Completion.Whole() || len(partial.Completion.With) != 2 {
		t.Fatalf("completion after the refusal = %#v, %v; want it recorded naming the other two and not yet whole", partial.Completion, err)
	}
	for _, other := range entries[1:] {
		theirs, _, err := queue.Landing(key, other.EntryID)
		if err != nil || theirs.Waiting() || theirs.LandedWith == nil || theirs.LandedWith.EntryID != entries[0].EntryID || theirs.LandedWith.Landed != generation.Candidate {
			t.Fatalf("landing of entry %d = %#v, %v; want it landed with entry %d's candidate", other.Order, theirs.LandedWith, err, entries[0].Order)
		}
	}

	// The next call finishes only what is missing.
	if err := complete(); err != nil {
		t.Fatalf("recordCompletion() after the restart = %v", err)
	}
	done, _, err := queue.Landing(key, entries[0].EntryID)
	if err != nil || done.Completion == nil || !done.Completion.Whole() || !done.Completion.QueueAt.Equal(partial.Completion.QueueAt) {
		t.Fatalf("completion = %#v, %v; want the first record made whole", done.Completion, err)
	}
	for _, entry := range entries {
		got := told.runs[entry.RunID]
		if len(got) != 1 {
			t.Fatalf("run %s was told %d times, want once", entry.RunID, len(got))
		}
		if got[0].Landed != generation.Candidate {
			t.Fatalf("run %s was told %s landed, want the candidate %s", entry.RunID, got[0].Landed, generation.Candidate)
		}
		var named []string
		for _, other := range got[0].With {
			named = append(named, other.EntryID)
		}
		var want []string
		for _, other := range entries {
			if other.EntryID != entry.EntryID {
				want = append(want, other.EntryID)
			}
		}
		if !slices.Equal(named, want) {
			t.Fatalf("run %s was told it landed with %v, want %v", entry.RunID, named, want)
		}
		if told.items[entry.WorkItemID] != 1 {
			t.Fatalf("work item %s was confirmed %d times, want once", entry.WorkItemID, told.items[entry.WorkItemID])
		}
		// The item's note names each other item by its title, then its id.
		for _, other := range entries {
			if other.EntryID == entry.EntryID {
				continue
			}
			if want := `"` + other.WorkItemTitle + `" (` + other.WorkItemID + ","; !strings.Contains(told.notes[entry.WorkItemID], want) {
				t.Fatalf("note on %s = %q, want it to name %s", entry.WorkItemID, told.notes[entry.WorkItemID], want)
			}
		}
	}
	// Asked again, nothing is told twice and nothing is landed again.
	if err := complete(); err != nil {
		t.Fatalf("recordCompletion() once whole = %v", err)
	}
	for _, entry := range entries {
		if len(told.runs[entry.RunID]) != 1 {
			t.Fatalf("run %s was told again once the completion was whole", entry.RunID)
		}
	}
}

func TestARunToldOfOtherEntriesRecordsThemOnItsIntegration(t *testing.T) {
	t.Parallel()

	runID, _ := runstate.NewRunID()
	otherRun, _ := runstate.NewRunID()
	run := &recordingRun{admittedRun: &admittedRun{state: runstate.State{RunID: runID, WorkItemID: "yoyodyne-task"}}}
	entry := runstate.MergeQueueEntry{RunID: runID, WorkItemID: "yoyodyne-task", TargetBranch: "main", ApprovedHead: strings.Repeat("a", 40)}
	landed := runstate.MergeQueueCompletion{Path: runstate.MergeQueueLandLocally, TargetBase: strings.Repeat("b", 40), Landed: strings.Repeat("c", 40),
		With: []runstate.MergeQueueLandedEntry{{EntryID: "mqe-" + strings.Repeat("1", 32), RunID: otherRun, WorkItemID: "yoyodyne-other", WorkItemTitle: "Count the other thing"}}}
	if err := (MergeQueueRunCompletion{Store: run}).RecordRun(context.Background(), entry, landed, nil); err != nil {
		t.Fatal(err)
	}
	want := []runstate.IntegrationLandedWith{{EntryID: "mqe-" + strings.Repeat("1", 32), RunID: otherRun, WorkItemID: "yoyodyne-other"}}
	if integration := run.latest().Integration; integration == nil || !slices.Equal(integration.LandedWith, want) {
		t.Fatalf("integration = %#v, want it to name the entry landed with it", integration)
	}
	if sentence := landedWithSentence(landed.With); !strings.Contains(sentence, `"Count the other thing" (yoyodyne-other, run `+otherRun+")") {
		t.Fatalf("landedWithSentence() = %q, want the other item and run named", sentence)
	}
}
