package orchestrator

// A failed code candidate of several entries halved until the entry at fault
// is found, through the queue's own worker, recovery and promotion: sections 6.2,
// "When a candidate fails", and 6.3, "The order while a split runs, and a
// restart", in docs/designs/merge-queue-design.md.

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// splitBatch is codeBatch's three entries with the project's one check made
// to run line, committed on the target, so the target passes it at every base
// and a candidate fails it only for what it carries; every run can take a
// repair.
func splitBatch(t *testing.T, line string) (*promotionFixture, []runstate.MergeQueueEntry, *recordingRepair) {
	t.Helper()
	f, entries := codeBatch(t, 4)
	writeQueueFile(t, f.repository, "scripts/check.sh", "#!/bin/sh\nset -e\n"+line+"\n")
	runPipelineGit(t, f.repository, "add", "scripts/check.sh")
	runPipelineGit(t, f.repository, "commit", "-m", "the check is the split's")
	f.worker.Pipeline.Config.Checks = []string{"sh ./scripts/check.sh"}
	runs := f.run.admittedRun
	runs.state.Branch = "change"
	for _, entry := range entries[1:] {
		state := runs.others[entry.RunID]
		state.Branch = strings.TrimPrefix(entry.WorkItemID, "yoyodyne-")
		runs.others[entry.RunID] = state
	}
	f.worker.Pipeline.Config.Execution.RepairAttemptsBeforeReplan = 2
	repair := &recordingRepair{}
	f.promoter.Repair = repair
	return f, entries, repair
}

// failAndSplit works the next candidate, which must fail, and recovers it.
func (f *promotionFixture) failAndRecover(want []string) MergeQueueRecovery {
	f.t.Helper()
	verification, err := f.work()
	if err != nil || verification.Verified {
		f.t.Fatalf("Work() = verified %v, refusal %q, %v; want the candidate of %v to fail", verification.Verified, verification.Refusal, err, want)
	}
	if got := entryIDs(verification.Generation.Entries); !slices.Equal(got, want) {
		f.t.Fatalf("the failing candidate carried %v, want %v", got, want)
	}
	recovered, err := f.recover()
	if err != nil {
		f.t.Fatalf("Recover() = %v", err)
	}
	return recovered
}

// landNext works the next candidate, which must carry want and pass, and lands
// it.
func (f *promotionFixture) landNext(want []string) runstate.MergeQueueGeneration {
	f.t.Helper()
	generation := f.verify()
	if got := entryIDs(generation.Entries); !slices.Equal(got, want) {
		f.t.Fatalf("the candidate verified carried %v, want %v", got, want)
	}
	if promotion, err := f.promote(); err != nil || !promotion.Landed {
		f.t.Fatalf("Promote() = %#v, %v; want the candidate of %v landed", promotion, err, want)
	}
	return generation
}

// splitOf is the split written on the newest generation of entry.
func (f *promotionFixture) splitOf(entry runstate.MergeQueueEntry) runstate.MergeQueueSplit {
	f.t.Helper()
	generations := f.generationsOf(entry)
	newest := generations[len(generations)-1]
	if newest.Split == nil || newest.Invalidated == nil {
		f.t.Fatalf("entry %s's newest candidate = invalidated %#v, split %#v; want it split", entry.EntryID, newest.Invalidated, newest.Split)
	}
	return *newest.Split
}

func TestOneFailingEntryOfABatchIsHandedBackAloneAndTheOthersLandUncharged(t *testing.T) {
	t.Parallel()

	f, entries, repair := splitBatch(t, "test ! -f second.txt")
	a, b, c := entries[0].EntryID, entries[1].EntryID, entries[2].EntryID

	// The batch fails, and is cut in two in its order, the first part the
	// larger half; nobody is handed back or charged.
	if recovered := f.failAndRecover([]string{a, b, c}); recovered.Handback != nil || repair.count() != 0 {
		t.Fatalf("Recover() handed back %#v (%d repairs), want the batch split with nothing charged", recovered.Handback, repair.count())
	}
	first := f.splitOf(entries[0])
	if first.Kind != runstate.MergeQueueSplitCheck || first.Check != "sh ./scripts/check.sh" || len(first.Parts) != 2 ||
		!slices.Equal(first.Parts[0], []string{a, b}) || !slices.Equal(first.Parts[1], []string{c}) {
		t.Fatalf("split = %#v, want the failing check named and parts [%s %s] and [%s]", first, a, b, c)
	}
	for _, entry := range entries {
		if mark := f.landingOf(entry).Split; mark == nil || mark.EntryID != a {
			t.Fatalf("entry %s's mark = %#v, want it marked as in a part of the split", entry.EntryID, mark)
		}
	}
	// Status says, for each entry, the candidate its part came from, why that
	// one was split, and the parts still to try.
	shown := queueEntriesShown(t, f)
	if split := shown[c].Split; split == nil || split.Part != 2 || split.FromEntry != a || !slices.Equal(split.PartsLeft, []int{1, 2}) ||
		!strings.Contains(split.Says, "the check sh ./scripts/check.sh failed on it") {
		t.Fatalf("the third entry's split = %#v, want part 2 of the split of the first entry's candidate, with both parts still to try", split)
	}
	if rendered := (readmodel.Standing{MergeQueues: queueStandings(t, f)}).RenderMergeQueues(); !strings.Contains(rendered, "split: in part 1 of 2") {
		t.Fatalf("status = %q, want each entry's split shown", rendered)
	}

	// The first part fails too, and is cut again.
	f.failAndRecover([]string{a, b})
	second := f.splitOf(entries[0])
	if second.From == nil || second.From.EntryID != a || !slices.Equal(second.Parts[0], []string{a}) || !slices.Equal(second.Parts[1], []string{b}) {
		t.Fatalf("second split = %#v, want [%s] and [%s], from the first split", second, a, b)
	}

	// The first entry passes on its own and lands; the second fails on its own
	// and is handed back with a repair; the third lands.
	f.landNext([]string{a})
	recovered := f.failAndRecover([]string{b})
	if recovered.Handback == nil || recovered.Entry.EntryID != b || recovered.Handback.Continuation != runstate.MergeQueueContinueRepair {
		t.Fatalf("Recover() = entry %s handed back %#v, want the second entry handed back for a repair", recovered.Entry.EntryID, recovered.Handback)
	}
	f.landNext([]string{c})
	for _, entry := range []runstate.MergeQueueEntry{entries[0], entries[2]} {
		if landing := f.landingOf(entry); landing.Handback != nil || landing.Completion == nil {
			t.Fatalf("entry %s = handed back %#v, completion %#v; want it landed with nothing charged", entry.EntryID, landing.Handback, landing.Completion)
		}
	}
	if handed := repair.count(); handed != 1 {
		t.Fatalf("runs handed a repair = %d, want only the second entry's", handed)
	}
}

func TestAFailureThatDoesNotRepeatLandsEveryEntryAndIsRecorded(t *testing.T) {
	t.Parallel()

	marker := filepath.Join(t.TempDir(), "fail-once")
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	f, entries, repair := splitBatch(t, "test ! -f '"+marker+"'")
	// The check fails once on the batch, and passes on the target's base and
	// on every part after.
	f.checks.finished = func(_ int, result checks.Result) {
		if !result.Passed {
			_ = os.Remove(marker)
		}
	}
	a, b, c := entries[0].EntryID, entries[1].EntryID, entries[2].EntryID
	f.failAndRecover([]string{a, b, c})
	f.landNext([]string{a, b})
	f.landNext([]string{c})
	if repair.count() != 0 {
		t.Fatalf("runs handed a repair = %d, want none", repair.count())
	}

	standings, problem := readmodel.ReadMergeQueuesAt(f.queue, time.Now(), 0)
	if problem != "" || len(standings) != 1 || standings[0].Figures == nil {
		t.Fatalf("ReadMergeQueuesAt() = %#v, %q; want the queue's figures", standings, problem)
	}
	if shown := queueEntriesShown(t, f); shown[b].State != readmodel.QueueEntryLanded || !strings.Contains(shown[a].Why, "with 1 other change in") {
		t.Fatalf("status = %q for the second entry and %q for the first, want both shown landed together", shown[b].Why, shown[a].Why)
	}
	figures := standings[0].Figures
	if figures.Candidates != 2 || figures.Entries != 3 || figures.Splits != 1 || figures.NotRepeated != 1 ||
		len(figures.NotRepeatedSays) != 1 || !strings.Contains(figures.NotRepeatedSays[0], "sh ./scripts/check.sh") || !strings.Contains(figures.Says, "did not repeat") {
		t.Fatalf("figures = %#v, want two candidates landing three entries, one split whose failure on the check did not repeat", figures)
	}
}

func TestARestartBetweenPartsGoesOnFromTheNextPart(t *testing.T) {
	t.Parallel()

	f, entries, _ := splitBatch(t, "test ! -f third.txt")
	a, b, c := entries[0].EntryID, entries[1].EntryID, entries[2].EntryID
	f.failAndRecover([]string{a, b, c})
	f.landNext([]string{a, b})
	// A new code entry of priority 1 joins the queue while the split runs; only
	// priority 0 code would go ahead of a part.
	fourth := f.admitAnotherFor(queueKey, "yoyodyne-fourth", "fourth", "fourth.txt", "fourth\n")
	f.tracker.HoldsItem(beads.WorkItem{ID: "yoyodyne-fourth", Title: "The fourth change", Description: "Add fourth.txt.", Status: "in_progress", Priority: 1})
	state := f.run.admittedRun.others[fourth.RunID]
	state.BaseCommit = gitLine(t, f.repository, "merge-base", "main", fourth.Head())
	f.run.admittedRun.others[fourth.RunID] = state

	// A new process reads only what the records hold.
	pipeline := *f.worker.Pipeline
	pipeline.QueueReadings = &QueueReadings{}
	restarted := MergeQueueWorker{Pipeline: &pipeline, Queue: f.records, Candidates: f.worker.Candidates, Events: f.events.record, Waiting: f.worker.Waiting}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	choice, found, err := restarted.next(ctx, queueKey)
	if err != nil || !found || choice.Entry.EntryID != c || choice.Rule != MergeQueueRuleSplit || choice.SplitPart == nil || choice.SplitPart.part != 1 || len(choice.SharedWith) != 0 {
		t.Fatalf("next() = %s by %q (part %#v, shared with %v), %t, %v; want the second part taken next, ahead of the new entry and without it", choice.Entry.EntryID, choice.Rule, choice.SplitPart, choice.SharedWith, found, err)
	}
	if !strings.Contains(choice.Why(), "part 2 of 2") {
		t.Fatalf("why = %q, want it to name the part", choice.Why())
	}

	// The split's own record cannot be read: the entry waits in the order as
	// any entry does, the choice says so, and nothing is charged.
	order := queueOrder{pipeline: &pipeline, paths: f.worker.Candidates.CandidatePaths, now: time.Now().UTC(), records: unreadableSplit{f.queue, a}}
	waiting := []runstate.MergeQueueEntry{entries[2], fourth}
	choice, found = order.choose(ctx, waiting, map[string]bool{})
	if !found || choice.Rule == MergeQueueRuleSplit || len(choice.SplitUnread) != 1 || !strings.Contains(choice.Why(), "could not be read") {
		t.Fatalf("choose() = %q, unread %v, %t; want an entry chosen in the order and the unreadable split named", choice.Rule, choice.SplitUnread, found)
	}
	if landing := f.landingOf(entries[2]); landing.Handback != nil {
		t.Fatalf("the entry whose split could not be read was handed back: %#v", landing.Handback)
	}
}

// unreadableSplit is the queue's records with one entry's candidates
// unreadable.
type unreadableSplit struct {
	*runstate.MergeQueueStore
	entry string
}

func (u unreadableSplit) Generations(key runstate.MergeQueueKey, entryID string) ([]runstate.MergeQueueGeneration, error) {
	if entryID == u.entry {
		return nil, errors.New("the record is damaged")
	}
	return u.MergeQueueStore.Generations(key, entryID)
}

func TestACandidateWhoseSecondEntryIsWithdrawnLandsOnlyTheOtherTwo(t *testing.T) {
	t.Parallel()

	f, entries := codeBatch(t, 4)
	a, b, c := entries[0].EntryID, entries[1].EntryID, entries[2].EntryID
	verified := f.verify()
	if got := entryIDs(verified.Entries); !slices.Equal(got, []string{a, b, c}) {
		t.Fatalf("the candidate carried %v, want all three", got)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if _, err := f.promoter.Withdraw(ctx, queueKey, b, "its change is to be rewritten"); err != nil {
		t.Fatalf("Withdraw() = %v", err)
	}
	// The verified candidate is not landed with the withdrawn entry: the
	// landing sets it aside, and the candidate built next carries the others.
	if promotion, err := f.promote(); err != nil || promotion.Landed || !promotion.Drift {
		t.Fatalf("Promote() = %#v, %v; want the candidate set aside and nothing landed", promotion, err)
	}
	set := f.generationsOf(entries[0])[verified.Number-1]
	if set.Invalidated == nil || !slices.Equal(set.Invalidated.Left, []string{b}) {
		t.Fatalf("the candidate's invalidation = %#v, want it naming the withdrawn entry", set.Invalidated)
	}
	f.landNext([]string{a, c})
	if landing := f.landingOf(entries[1]); landing.LandedWith != nil || landing.Completion != nil {
		t.Fatalf("the withdrawn entry = %#v, want it not landed", landing)
	}
}

// queueStandings is the queues as status reads them now.
func queueStandings(t *testing.T, f *promotionFixture) []readmodel.MergeQueueStanding {
	t.Helper()
	standings, problem := readmodel.ReadMergeQueuesAt(f.queue, time.Now(), 0)
	if problem != "" {
		t.Fatalf("ReadMergeQueuesAt() problem = %q", problem)
	}
	return standings
}

// queueEntriesShown is every entry status shows, by entry id.
func queueEntriesShown(t *testing.T, f *promotionFixture) map[string]readmodel.QueueEntryStanding {
	t.Helper()
	shown := map[string]readmodel.QueueEntryStanding{}
	for _, standing := range queueStandings(t, f) {
		for _, entry := range standing.Entries {
			shown[entry.EntryID] = entry
		}
	}
	return shown
}
