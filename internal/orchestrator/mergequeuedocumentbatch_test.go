package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/review"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// batchRecords answers the landing records and generations the order reads
// of document entries; its list of entries cannot be read, so no returned
// change holds anything and no code entry is given a conflict turn.
type batchRecords struct {
	landings    map[string]runstate.MergeQueueLanding
	generations map[string][]runstate.MergeQueueGeneration
}

func (r batchRecords) Entries(runstate.MergeQueueKey) ([]runstate.MergeQueueEntry, error) {
	return nil, errors.New("not read here")
}

func (r batchRecords) Generations(_ runstate.MergeQueueKey, entryID string) ([]runstate.MergeQueueGeneration, error) {
	return r.generations[entryID], nil
}

func (r batchRecords) Landing(_ runstate.MergeQueueKey, entryID string) (runstate.MergeQueueLanding, bool, error) {
	landing, found := r.landings[entryID]
	return landing, found, nil
}

// documentEntry is a waiting document entry changing files, of bytes in the
// reviewer's copy.
func documentEntry(id string, files ...string) shareEntry {
	return shareEntry{orderEntry: orderEntry{id: id, priority: 2, paths: files}, bytes: 1000}
}

// documentChoice chooses from entries with the reviewer's limit on a change at
// diffKiB (zero for the default), reading records for what was marked to be
// tried alone.
func documentChoice(t *testing.T, diffKiB int, records batchRecords, entries ...shareEntry) MergeQueueChoice {
	t.Helper()
	items, paths, sizes := map[string]beads.WorkItem{}, map[string][]string{}, map[string]shareEntry{}
	var waiting []runstate.MergeQueueEntry
	for i, e := range entries {
		waiting = append(waiting, runstate.MergeQueueEntry{
			EntryID: e.id, Order: uint64(i + 1), WorkItemID: "item-" + e.id, RunID: e.id, ApprovedHead: e.id,
			AdmittedAt: orderNow.Add(-e.age), Repository: "yoyodyne", TargetBranch: "main",
		})
		paths[e.id], sizes[e.id] = e.paths, e
		item := beads.WorkItem{ID: "item-" + e.id, Priority: e.priority}
		if e.blocker != "" {
			item.Dependencies = []beads.Dependency{{ID: "item-" + e.blocker, Type: beads.BlocksDependency, Status: "open"}}
		}
		if e.placedAgo != 0 {
			item.Placement = &beads.Placement{By: domain.RoleProductManager, At: orderNow.Add(-e.placedAgo), Priority: e.priority, Reason: "promised first"}
		}
		items["item-"+e.id] = item
	}
	var cfg config.Config
	cfg.Product.Specifications, cfg.Product.Designs, cfg.Product.Decisions, cfg.Product.Invariants = "docs/product", "docs/designs", "docs/decisions", "docs/decisions/invariants"
	cfg.ReviewLimits.DiffKiB = diffKiB
	o := queueOrder{
		pipeline: &Pipeline{Config: cfg, Store: orderRuns{}, Tracker: orderTracker{items: items}},
		paths: func(_ context.Context, _, head string) ([]string, error) {
			if sizes[head].unreadable {
				return nil, errors.New("git could not list the change")
			}
			return paths[head], nil
		},
		sizes: func(_ context.Context, base, head string, _ gitworktree.DiffLimits) (gitworktree.BranchChange, error) {
			e := sizes[head]
			change := gitworktree.BranchChange{BaseCommit: base, HeadCommit: head}
			change.Changes.Patch = strings.Repeat("+", e.bytes)
			if e.tooLarge {
				change.Changes.OmittedFiles = []gitworktree.OmittedFile{{Path: "docs/designs/huge.md", Class: gitworktree.FileClassSource, Reason: gitworktree.OmittedTooLarge}}
			}
			return change, nil
		},
		heldFor: func(entry runstate.MergeQueueEntry) string { return sizes[entry.EntryID].heldFor },
		records: records,
		now:     orderNow,
	}
	return chosenOnly(o.choose(context.Background(), waiting, map[string]bool{}))
}

func TestThreeWaitingDocumentsAreChosenAsOneCandidate(t *testing.T) {
	got := documentChoice(t, 0, batchRecords{},
		documentEntry("a", "docs/designs/a.md"), documentEntry("b", "docs/designs/b.md"), documentEntry("c", "docs/decisions/c.md"))
	if got.Entry.EntryID != "a" || got.Rule != MergeQueueRuleDocument || !got.Document {
		t.Fatalf("first = %s by %q (document %t), want a by the document rule", got.Entry.EntryID, got.Rule, got.Document)
	}
	if ids := sharedIDs(got); !slices.Equal(ids, []string{"b", "c"}) || len(got.NotShared) != 0 {
		t.Fatalf("shared with = %v, passed over %v; want b and c and nothing passed over", ids, got.NotShared)
	}
	selection := got.Selection()
	if !selection.Document || !slices.Equal(selection.SharedWith, []string{"b", "c"}) {
		t.Fatalf("recorded selection = %+v, want a document choice naming b and c", selection)
	}
	if !strings.Contains(selection.Why, "its candidate carries 2 further document entries with it (b, c), which are checked, reviewed and landed together") {
		t.Fatalf("recorded why = %q, want the entries carried with it named", selection.Why)
	}
}

func TestANinthDocumentWaitsForTheNextCandidate(t *testing.T) {
	var entries []shareEntry
	for i := 1; i <= 9; i++ {
		entries = append(entries, documentEntry(fmt.Sprintf("d%d", i), fmt.Sprintf("docs/designs/d%d.md", i)))
	}
	got := documentChoice(t, 0, batchRecords{}, entries...)
	if ids := sharedIDs(got); len(ids) != 7 || ids[0] != "d2" || ids[6] != "d8" {
		t.Fatalf("shared with = %v, want d2 to d8 so the candidate carries eight", ids)
	}
	if reason := notSharedReason(got, "d9"); reason != "the candidate already carries 8 entries, the most a document candidate carries" {
		t.Fatalf("d9's reason = %q, want it left for the next candidate because eight are carried", reason)
	}
}

func TestAnOversizedDocumentAndOneSharingAFileEachWait(t *testing.T) {
	// The smallest limit a project may set is 64 KiB.
	big := documentEntry("big", "docs/designs/big.md")
	big.bytes = 40 << 10
	tooLarge := documentEntry("huge", "docs/designs/huge.md")
	tooLarge.tooLarge = true
	first := documentEntry("first", "docs/designs/a.md")
	first.bytes = 30 << 10
	got := documentChoice(t, 64, batchRecords{},
		first, documentEntry("same", "docs/designs/a.md"), big, tooLarge, documentEntry("small", "docs/designs/s.md"))
	if got.Entry.EntryID != "first" || !slices.Equal(sharedIDs(got), []string{"small"}) {
		t.Fatalf("first = %s shared with %v, want first with small alone", got.Entry.EntryID, sharedIDs(got))
	}
	if reason := notSharedReason(got, "same"); reason != "it changes docs/designs/a.md, which an entry already in the candidate changes" {
		t.Fatalf("same's reason = %q, want the shared file named", reason)
	}
	if reason := notSharedReason(got, "big"); !strings.Contains(reason, "would take the candidate past the reviewer's limit of 65536 bytes") {
		t.Fatalf("big's reason = %q, want the size limit named", reason)
	}
	if reason := notSharedReason(got, "huge"); !strings.Contains(reason, "alone is past the reviewer's limit") {
		t.Fatalf("huge's reason = %q, want it named as too large alone", reason)
	}
	if why := got.Selection().Why; !strings.Contains(why, "left for the next document candidate: same because it changes docs/designs/a.md") {
		t.Fatalf("why = %q, want the entries left waiting named with their reasons", why)
	}
}

func TestPlacedDocumentsGoFirstThenAdmissionOrder(t *testing.T) {
	early := documentEntry("placed-early", "docs/designs/e.md")
	early.placedAgo = 2 * time.Hour
	late := documentEntry("placed-late", "docs/designs/l.md")
	late.placedAgo = time.Hour
	got := documentChoice(t, 0, batchRecords{},
		documentEntry("old", "docs/designs/o.md"), late, early, documentEntry("new", "docs/designs/n.md"))
	if got.Entry.EntryID != "placed-early" || !got.PlacedFirst {
		t.Fatalf("first = %s (placed first %t), want the earliest placed", got.Entry.EntryID, got.PlacedFirst)
	}
	if ids := sharedIDs(got); !slices.Equal(ids, []string{"placed-late", "old", "new"}) {
		t.Fatalf("shared with = %v, want the other placed entry, then old and new in admission order", ids)
	}
}

func TestDocumentsNotAbleToShareAreLeftWithTheirReasons(t *testing.T) {
	held := documentEntry("held", "docs/designs/h.md")
	held.heldFor = "mqe-returned"
	unreadable := documentEntry("unread", "docs/designs/u.md")
	unreadable.unreadable = true
	dependent := documentEntry("dep", "docs/designs/d.md")
	dependent.blocker = "a"
	got := documentChoice(t, 0, batchRecords{},
		documentEntry("a", "docs/designs/a.md"), held, dependent, documentEntry("b", "docs/designs/b.md"), codeEntry("code", 1, "internal/c.go"), documentEntry("late", "docs/designs/l.md"))
	if got.Entry.EntryID != "a" || !slices.Equal(sharedIDs(got), []string{"b"}) {
		t.Fatalf("first = %s shared with %v, want a with b", got.Entry.EntryID, sharedIDs(got))
	}
	for id, want := range map[string]string{
		"held": "held for the returned change mqe-returned",
		"dep":  "depends on the work item of an entry not yet landed",
		"late": "a document never starts ahead of code already waiting",
	} {
		if reason := notSharedReason(got, id); !strings.Contains(reason, want) {
			t.Fatalf("%s's reason = %q, want %q", id, reason, want)
		}
	}
	if notSharedReason(got, "code") != "" {
		t.Fatalf("the code entry was considered for the document candidate: %q", notSharedReason(got, "code"))
	}
}

// splitMarks are the records of a document candidate of a, b and c, held on
// a's record as generation 4, that failed and was split at splitAt.
func splitMarks(splitAt time.Time, ids ...string) batchRecords {
	records := batchRecords{landings: map[string]runstate.MergeQueueLanding{}, generations: map[string][]runstate.MergeQueueGeneration{}}
	for index, id := range ids {
		records.landings[id] = runstate.MergeQueueLanding{EntryID: id, TryAlone: &runstate.MergeQueueTryAlone{
			EntryID: ids[0], EntryOrder: 1, Generation: 4, Index: index, Reason: "the candidate failed", At: splitAt,
		}}
	}
	records.generations[ids[0]] = []runstate.MergeQueueGeneration{{Number: 4, EntryID: ids[0], CreatedAt: splitAt.Add(-time.Hour)}}
	return records
}

func TestEachEntryOfAFailedDocumentCandidateIsTriedAloneInOrder(t *testing.T) {
	splitAt := orderNow.Add(-10 * time.Minute)
	records := splitMarks(splitAt, "a", "b", "c")
	newer := documentEntry("newer", "docs/designs/n.md")
	newer.placedAgo = time.Hour
	entries := []shareEntry{documentEntry("a", "docs/designs/a.md"), documentEntry("b", "docs/designs/b.md"), documentEntry("c", "docs/designs/c.md"), newer}

	got := documentChoice(t, 0, records, entries...)
	if got.Entry.EntryID != "a" || len(got.SharedWith) != 0 || got.TriedAlone == nil {
		t.Fatalf("first = %s shared with %v (tried alone %v), want a alone", got.Entry.EntryID, sharedIDs(got), got.TriedAlone)
	}
	if why := got.Selection().Why; !strings.Contains(why, "it was in generation 4 of entry 1's document candidate, which failed, so it is built, checked and reviewed as a candidate of its own") {
		t.Fatalf("why = %q, want it said the entry is tried alone after the failed candidate", why)
	}

	// Once a has a candidate of its own, b is next, alone, even ahead of a
	// placed entry; the entry admitted since waits for b and c.
	records.generations["a"] = append(records.generations["a"], runstate.MergeQueueGeneration{Number: 5, EntryID: "a", CreatedAt: splitAt.Add(time.Minute)})
	got = documentChoice(t, 0, records, entries...)
	if got.Entry.EntryID != "b" || len(got.SharedWith) != 0 {
		t.Fatalf("second choice = %s shared with %v, want b alone", got.Entry.EntryID, sharedIDs(got))
	}

	// Once all three were tried alone, the queue batches again.
	for _, id := range []string{"b", "c"} {
		records.generations[id] = []runstate.MergeQueueGeneration{{Number: 1, EntryID: id, CreatedAt: splitAt.Add(time.Minute)}}
	}
	got = documentChoice(t, 0, records, entries...)
	if got.Entry.EntryID != "newer" || !slices.Equal(sharedIDs(got), []string{"a", "b", "c"}) {
		t.Fatalf("after the split = %s shared with %v, want the placed entry first with the rest", got.Entry.EntryID, sharedIDs(got))
	}
}

func TestAnEntryStillToBeTriedAloneIsNotTakenIntoAnotherCandidate(t *testing.T) {
	records := splitMarks(orderNow.Add(-10*time.Minute), "x", "a")
	// x, the failed candidate's first entry, has been tried alone and waits
	// no longer; a is still to be tried alone.
	got := documentChoice(t, 0, records, documentEntry("first", "docs/designs/f.md"), documentEntry("a", "docs/designs/a.md"))
	if got.Entry.EntryID != "a" || len(got.SharedWith) != 0 {
		t.Fatalf("first = %s shared with %v, want a tried alone ahead of the other document", got.Entry.EntryID, sharedIDs(got))
	}
}

func TestTheCandidatesPullRequestNamesEachWorkItem(t *testing.T) {
	carried := []runstate.MergeQueueEntry{
		{EntryID: "mqe-a", WorkItemID: "yoyodyne-a", WorkItemTitle: "First design", RunID: "run-a", ApprovedHead: "aaa"},
		{EntryID: "mqe-b", WorkItemID: "yoyodyne-b", WorkItemTitle: "Second design", RunID: "run-b", ApprovedHead: "bbb"},
		{EntryID: "mqe-c", WorkItemID: "yoyodyne-c", WorkItemTitle: "A decision", RunID: "run-c", ApprovedHead: "ccc"},
	}
	if title := candidatePullRequestTitle(carried); title != "3 changes: yoyodyne-a, yoyodyne-b, yoyodyne-c" {
		t.Fatalf("title = %q, want every work item named", title)
	}
	body := candidatePullRequestItems(carried)
	for _, entry := range carried {
		if want := fmt.Sprintf("- %s: %s (entry %s, run %s,", entry.WorkItemID, entry.WorkItemTitle, entry.EntryID, entry.RunID); !strings.Contains(body, want) {
			t.Fatalf("body = %q, want %q", body, want)
		}
	}
	if one := candidatePullRequestTitle(carried[:1]); one != "yoyodyne-a: First design" || candidatePullRequestItems(carried[:1]) != "" {
		t.Fatalf("a candidate of one entry is titled %q, want its title unchanged and no list", one)
	}
}

// threeDesigns is a queue landing locally whose first entry is priority 4
// code with three designs admitted behind it, each changing a file of its own
// and each granted by its work item.
func threeDesigns(t *testing.T, way landingWay) (*promotionFixture, []runstate.MergeQueueEntry) {
	t.Helper()
	f := newPromotionFixture(t, way)
	f.tracker.Item.Priority = 4
	pipeline := f.worker.Pipeline
	pipeline.Config.Checks = []string{"true"}
	pipeline.Config.DocumentChecks = []string{"true"}
	pipeline.Config.Product.Designs = "docs/designs"
	base := gitLine(t, f.repository, "rev-parse", "main")
	admitted := f.runs.(*admittedRun)
	admitted.state.BaseCommit = gitLine(t, f.repository, "merge-base", "main", f.head)
	var designs []runstate.MergeQueueEntry
	for _, name := range []string{"first", "second", "third"} {
		item := "yoyodyne-design-" + name
		f.tracker.HoldsItem(beads.WorkItem{ID: item, Title: "The " + name + " design", Status: "in_progress", Priority: 2,
			Description: "Publish the " + name + " design.\nprotected-path grant: docs/designs/" + name + ".md\n"})
		design := f.admitAnotherFor(queueKey, item, name+"-design", "docs/designs/"+name+".md", "# "+name+"\n")
		admitted.others[design.RunID] = withBase(admitted.others[design.RunID], base)
		designs = append(designs, design)
	}
	// The fixture's own code entry, admitted before the designs, waits on the
	// first design's item, so it is not code already waiting that the
	// designs may not start ahead of.
	f.tracker.Item.Dependencies = []beads.Dependency{{ID: "yoyodyne-design-first", Type: beads.BlocksDependency, Status: "open"}}
	return f, designs
}

func TestThreeDocumentsAreCheckedReviewedAndLandedAsOneCandidate(t *testing.T) {
	t.Parallel()

	f, designs := threeDesigns(t, landLocally)
	verification, err := f.work()
	if err != nil || !verification.Verified || verification.Entry.EntryID != designs[0].EntryID {
		t.Fatalf("Work() verified entry %d (verified %v, refusal %q), %v; want the first design verified", verification.Entry.Order, verification.Verified, verification.Refusal, err)
	}
	generation := verification.Generation
	entries, err := generation.CandidateEntries()
	if err != nil || len(entries) != 3 || len(generation.Heads) != 3 {
		t.Fatalf("candidate entries = %#v, %v (heads %v); want all three designs", entries, err, generation.Heads)
	}
	for index, design := range designs {
		if entries[index].EntryID != design.EntryID || entries[index].Head != design.Head() || entries[index].WorkItemID != design.WorkItemID {
			t.Fatalf("entry %d of the candidate = %#v, want design %s in admission order", index+1, entries[index], design.EntryID)
		}
	}
	if !slices.Equal(generation.Checks.Commands, []string{"true"}) || generation.CheckRun == nil || len(generation.CheckRun.Results) != 1 {
		t.Fatalf("checks = %#v ran %#v, want the declared document checks run once", generation.Checks, generation.CheckRun)
	}
	if len(f.reviewer.requests) != 1 || len(f.reviewer.requests[0].CandidateEntries) != 3 {
		t.Fatalf("the reviewer was asked %d times, want once about all three designs", len(f.reviewer.requests))
	}
	if generation.Paths == nil || len(generation.Paths.Refused) != 0 {
		t.Fatalf("protected-path check = %#v, want each design granted by its own item", generation.Paths)
	}
	for _, design := range designs[1:] {
		if !generation.AuthoredBy("developer-session-" + strings.TrimPrefix(design.WorkItemID, "yoyodyne-design-") + "-design") {
			t.Fatalf("authors = %s and %v, want the session that wrote %s among them", generation.AuthorSession, generation.OtherAuthors, design.EntryID)
		}
	}

	promotion, err := f.promote()
	if err != nil {
		t.Fatalf("Promote() error = %v", err)
	}
	completion := f.landingOf(designs[0]).Completion
	if completion == nil {
		t.Fatalf("promotion = %#v, landed nothing", promotion)
	}
	if completion == nil || completion.Landed != generation.Candidate || len(completion.With) != 2 {
		t.Fatalf("completion = %#v, want the candidate landed naming the other two designs", completion)
	}
	for _, design := range designs[1:] {
		if with := f.landingOf(design).LandedWith; with == nil || with.EntryID != designs[0].EntryID || with.Landed != generation.Candidate {
			t.Fatalf("landing of entry %d = %#v, want it landed with the first design's candidate", design.Order, with)
		}
	}
	if f.local("main") != generation.Candidate {
		t.Fatalf("main = %s, want the candidate %s", f.local("main"), generation.Candidate)
	}
}

// documentCandidateRefused is the fixture's candidate of three entries,
// recorded as a document candidate, refused by its reviewer as a whole.
func documentCandidateRefused(t *testing.T) (*promotionFixture, []runstate.MergeQueueEntry, *recordingRepair) {
	t.Helper()
	f, entries, generation := threeEntryCandidate(t, &runstate.MergeQueueSelection{Rule: MergeQueueRuleDocument, Why: "it is a document", Document: true})
	repair := &recordingRepair{}
	f.promoter.Repair = repair
	reviewWith(t, f, generation, review.Verdict{
		Decision: review.DecisionRepair, Summary: "two of these documents contradict each other",
		Findings: []review.Finding{{Severity: review.SeverityMajor, Message: "the documents disagree"}},
	})
	return f, entries, repair
}

func TestAFailedDocumentCandidateIsSplitWithNoRepairCharged(t *testing.T) {
	t.Parallel()

	f, entries, repair := documentCandidateRefused(t)
	recovered, err := f.recover()
	if err != nil || recovered.Failure.Class != runstate.MergeQueueCandidateDefect || recovered.Handback != nil {
		t.Fatalf("Recover() = %#v, %v; want the refusal read as the candidate's and nothing handed back", recovered, err)
	}
	if repair.count() != 0 {
		t.Fatalf("handed back to a run %d times, want none: no entry is charged until it fails alone", repair.count())
	}
	for index, entry := range entries {
		landing := f.landingOf(entry)
		mark := landing.TryAlone
		if landing.Handback != nil || !landing.Waiting() {
			t.Fatalf("entry %d = %#v, want it still waiting and not handed back", entry.Order, landing.Handback)
		}
		if mark == nil || mark.EntryID != entries[0].EntryID || mark.Index != index || !strings.Contains(mark.Reason, "two of these documents contradict each other") {
			t.Fatalf("entry %d's mark = %#v, want it marked to be tried alone at place %d", entry.Order, mark, index)
		}
	}
	newest := f.generationsOf(entries[0])
	if set := newest[len(newest)-1]; set.Invalidated == nil || set.Invalidated.Reason != runstate.MergeQueueCandidateSplit {
		t.Fatalf("candidate = %#v, want it set aside as split", set.Invalidated)
	}
	if again, err := f.recover(); err != nil || repair.count() != 0 || again.Handback != nil {
		t.Fatalf("Recover() again = %#v, %v; want nothing handed back", again, err)
	}
}

func TestOnlyADocumentCandidateOfSeveralIsSplit(t *testing.T) {
	document := &runstate.MergeQueueSelection{Rule: MergeQueueRuleDocument, Document: true}
	several := runstate.MergeQueueGeneration{Selection: document, Entries: make([]runstate.MergeQueueCandidateEntry, 3)}
	failed := MergeQueueFailure{Class: runstate.MergeQueueCandidateDefect, Generation: several, Check: "make docs"}
	if !splitsDocumentCandidate(failed) {
		t.Fatal("a document candidate of three that failed a check is not split")
	}
	named := failed
	named.RefusedEntries = []runstate.MergeQueueCandidateEntry{{EntryID: "mqe-x"}}
	one := failed
	one.Generation.Entries = one.Generation.Entries[:1]
	code := failed
	code.Generation.Selection = &runstate.MergeQueueSelection{Rule: MergeQueueRulePriority}
	drift := failed
	drift.Class = runstate.MergeQueueTargetDrift
	for name, failure := range map[string]MergeQueueFailure{"named entries": named, "one entry": one, "code": code, "drift": drift} {
		if splitsDocumentCandidate(failure) {
			t.Fatalf("a failure with %s is split", name)
		}
	}
}

func TestThreeDocumentsLandThroughOnePullRequestNamingEachItem(t *testing.T) {
	t.Parallel()

	f, designs := threeDesigns(t, landProtected)
	generation := f.verify()
	if len(generation.Entries) != 3 {
		t.Fatalf("candidate carries %d entries, want the three designs", len(generation.Entries))
	}
	landed, err := f.promote()
	for tries := 0; err == nil && !landed.Landed && tries < 3; tries++ {
		landed, err = f.promote()
	}
	if err != nil || !landed.Landed {
		t.Fatalf("Promote() = %#v, %v; want the candidate landed through its pull request", landed, err)
	}
	opened := f.forge.OpenedRequests()
	if len(opened) != 1 {
		t.Fatalf("opened %d pull requests, want one for the candidate of three", len(opened))
	}
	if want := "3 changes: yoyodyne-design-first, yoyodyne-design-second, yoyodyne-design-third"; opened[0].Title != want {
		t.Fatalf("title = %q, want %q", opened[0].Title, want)
	}
	for _, design := range designs {
		if want := "- " + design.WorkItemID + ": " + design.WorkItemTitle + " (entry " + design.EntryID + ", run " + design.RunID; !strings.Contains(opened[0].Body, want) {
			t.Fatalf("body = %q, want %q", opened[0].Body, want)
		}
	}
	for _, design := range designs[1:] {
		if with := f.landingOf(design).LandedWith; with == nil || with.EntryID != designs[0].EntryID {
			t.Fatalf("landing of entry %d = %#v, want it landed with the first design's candidate", design.Order, with)
		}
	}
}
