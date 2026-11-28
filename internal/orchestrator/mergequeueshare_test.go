package orchestrator

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// shareEntry is a waiting entry for a choice that may share its candidate.
type shareEntry struct {
	orderEntry
	// bytes is the size of the entry's change in the reviewer's copy; tooLarge
	// is a change whose copy alone keeps a source file out.
	bytes    int
	tooLarge bool
	// unreadable is an entry whose files cannot be read.
	unreadable bool
	// heldFor names the returned change the entry is held for.
	heldFor string
}

// shareChoice chooses from entries with execution.merge_queue_code_batch at
// batch and the reviewer's limit on a change at diffKiB (zero for the
// default).
func shareChoice(t *testing.T, batch, diffKiB int, entries ...shareEntry) MergeQueueChoice {
	t.Helper()
	items, paths, sizes := map[string]beads.WorkItem{}, map[string][]string{}, map[string]shareEntry{}
	var waiting []runstate.MergeQueueEntry
	for i, e := range entries {
		waiting = append(waiting, runstate.MergeQueueEntry{
			EntryID: e.id, Order: uint64(i + 1), WorkItemID: "item-" + e.id, RunID: e.id, ApprovedHead: e.id,
			AdmittedAt: orderNow.Add(-e.age),
		})
		paths[e.id], sizes[e.id] = e.paths, e
		item := beads.WorkItem{ID: "item-" + e.id, Priority: e.priority}
		if e.blocker != "" {
			item.Dependencies = []beads.Dependency{{ID: "item-" + e.blocker, Type: beads.BlocksDependency, Status: "open"}}
		}
		items["item-"+e.id] = item
	}
	var cfg config.Config
	cfg.Product.Specifications, cfg.Product.Designs, cfg.Product.Decisions, cfg.Product.Invariants = "docs/product", "docs/designs", "docs/decisions", "docs/decisions/invariants"
	cfg.Execution.MergeQueueCodeBatch = batch
	cfg.ReviewLimits.DiffKiB = diffKiB
	o := queueOrder{
		pipeline: &Pipeline{Config: cfg, Store: orderRuns{}, Tracker: orderTracker{items: items}},
		paths: func(ctx context.Context, base, head string) ([]string, error) {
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
				change.Changes.OmittedFiles = []gitworktree.OmittedFile{{Path: "internal/huge.go", Class: gitworktree.FileClassSource, Reason: gitworktree.OmittedTooLarge}}
			}
			return change, nil
		},
		heldFor: func(entry runstate.MergeQueueEntry) string { return sizes[entry.EntryID].heldFor },
		now:     orderNow,
	}
	return chosenOnly(o.choose(context.Background(), waiting, map[string]bool{}))
}

func sharedIDs(choice MergeQueueChoice) []string {
	var ids []string
	for _, entry := range choice.SharedWith {
		ids = append(ids, entry.EntryID)
	}
	return ids
}

func notSharedReason(choice MergeQueueChoice, id string) string {
	for _, passed := range choice.NotShared {
		if passed.EntryID == id {
			return passed.Reason
		}
	}
	return ""
}

func codeEntry(id string, priority int, files ...string) shareEntry {
	return shareEntry{orderEntry: orderEntry{id: id, priority: priority, paths: files}, bytes: 1000}
}

func TestThreeCodeEntriesChangingDifferentFilesAreChosenTogether(t *testing.T) {
	got := shareChoice(t, 4, 0, codeEntry("a", 1, "internal/a.go"), codeEntry("b", 1, "internal/b.go"), codeEntry("c", 2, "internal/c.go"))
	if got.Entry.EntryID != "a" || got.Rule != MergeQueueRulePriority {
		t.Fatalf("first = %s by %q, want a by the priority rule", got.Entry.EntryID, got.Rule)
	}
	if ids := sharedIDs(got); !slices.Equal(ids, []string{"b", "c"}) {
		t.Fatalf("shared with = %v, want b and c in the order the rules choose them", ids)
	}
	selection := got.Selection()
	if !slices.Equal(selection.SharedWith, []string{"b", "c"}) || len(selection.NotShared) != 0 {
		t.Fatalf("recorded selection = %+v, want b and c named and nothing passed over", selection)
	}
	if !strings.Contains(selection.Why, "2 further code entries (b, c) could share its candidate, but for now it is built, checked and landed alone, and those entries each wait for a candidate of its own") {
		t.Fatalf("recorded why = %q, want it to name the entries sharing the candidate", selection.Why)
	}
}

func TestTheSharedEntriesFollowTheOrderNotAdmission(t *testing.T) {
	got := shareChoice(t, 4, 0, codeEntry("low", 3, "internal/a.go"), codeEntry("first", 1, "internal/b.go"), codeEntry("next", 2, "internal/c.go"))
	if got.Entry.EntryID != "first" || !slices.Equal(sharedIDs(got), []string{"next", "low"}) {
		t.Fatalf("first = %s shared with %v, want first then next then low", got.Entry.EntryID, sharedIDs(got))
	}
}

func TestAnEntrySharingAFileWithTheCandidateWaits(t *testing.T) {
	got := shareChoice(t, 4, 0, codeEntry("a", 1, "internal/a.go", "internal/x.go"), codeEntry("b", 1, "internal/x.go"), codeEntry("c", 1, "internal/c.go"))
	if ids := sharedIDs(got); !slices.Equal(ids, []string{"c"}) {
		t.Fatalf("shared with = %v, want only c", ids)
	}
	if reason := notSharedReason(got, "b"); reason != "it changes internal/x.go, which an entry already in the candidate changes" {
		t.Fatalf("b's reason = %q, want the shared file named", reason)
	}
	if !strings.Contains(got.Selection().Why, "b because it changes internal/x.go") {
		t.Fatalf("why = %q, want b passed over with its reason", got.Selection().Why)
	}
}

func TestAFileSharedWithAnEntryAddedLaterAlsoWaits(t *testing.T) {
	got := shareChoice(t, 4, 0, codeEntry("a", 1, "internal/a.go"), codeEntry("b", 1, "internal/b.go"), codeEntry("c", 1, "internal/b.go"))
	if ids := sharedIDs(got); !slices.Equal(ids, []string{"b"}) || notSharedReason(got, "c") == "" {
		t.Fatalf("shared with = %v and c's reason %q, want b shared and c passed over", ids, notSharedReason(got, "c"))
	}
}

func TestPriorityZeroCodeIsNotMixedWithOtherCode(t *testing.T) {
	got := shareChoice(t, 4, 0, codeEntry("p1", 1, "internal/a.go"), codeEntry("urgent", 0, "internal/b.go"), codeEntry("urgent2", 0, "internal/c.go"))
	if got.Entry.EntryID != "urgent" || got.Rule != MergeQueueRuleUrgent {
		t.Fatalf("first = %s by %q, want urgent as priority 0 code", got.Entry.EntryID, got.Rule)
	}
	if ids := sharedIDs(got); !slices.Equal(ids, []string{"urgent2"}) {
		t.Fatalf("shared with = %v, want only the other priority 0 entry", ids)
	}
	if reason := notSharedReason(got, "p1"); !strings.Contains(reason, "priority 0") {
		t.Fatalf("p1's reason = %q, want priority 0 named", reason)
	}
}

func TestADependentEntryWaits(t *testing.T) {
	dependent := codeEntry("dep", 1, "internal/b.go")
	dependent.blocker = "a"
	got := shareChoice(t, 4, 0, codeEntry("a", 1, "internal/a.go"), dependent, codeEntry("c", 1, "internal/c.go"))
	if got.Entry.EntryID != "a" || !slices.Equal(sharedIDs(got), []string{"c"}) {
		t.Fatalf("first = %s shared with %v, want a with c", got.Entry.EntryID, sharedIDs(got))
	}
	if reason := notSharedReason(got, "dep"); reason != "its work item depends on the work item of an entry not yet landed" {
		t.Fatalf("dep's reason = %q", reason)
	}
}

func TestTheReviewersSizeLimitStopsTheCandidate(t *testing.T) {
	// The smallest limit a project may set is 64 KiB.
	big := func(id, file string) shareEntry {
		e := codeEntry(id, 1, file)
		e.bytes = 30 << 10
		return e
	}
	tooLarge := codeEntry("huge", 1, "internal/h.go")
	tooLarge.tooLarge = true
	got := shareChoice(t, 4, 64, big("a", "internal/a.go"), big("b", "internal/b.go"), big("c", "internal/c.go"), tooLarge, codeEntry("small", 1, "internal/s.go"))
	if ids := sharedIDs(got); !slices.Equal(ids, []string{"b", "small"}) {
		t.Fatalf("shared with = %v, want b and small: c would take the candidate past 64 KiB", ids)
	}
	if reason := notSharedReason(got, "c"); !strings.Contains(reason, "past the reviewer's limit of 65536 bytes") {
		t.Fatalf("c's reason = %q, want the size limit named", reason)
	}
	if reason := notSharedReason(got, "huge"); !strings.Contains(reason, "alone is past the reviewer's limit") {
		t.Fatalf("huge's reason = %q, want it named as too large alone", reason)
	}
}

func TestTheSettingBoundsHowManyEntriesShare(t *testing.T) {
	got := shareChoice(t, 2, 0, codeEntry("a", 1, "internal/a.go"), codeEntry("b", 1, "internal/b.go"), codeEntry("c", 1, "internal/c.go"))
	if ids := sharedIDs(got); !slices.Equal(ids, []string{"b"}) || len(got.NotShared) != 0 {
		t.Fatalf("shared with = %v and passed over %v, want b alone and nothing passed over once the candidate is full", ids, got.NotShared)
	}
}

func TestEntriesThatCannotShareArePassedOverWithTheirReasons(t *testing.T) {
	document := shareEntry{orderEntry: orderEntry{id: "doc", priority: 1, paths: []string{"docs/designs/a.md"}}}
	unreadable := codeEntry("unread", 1, "internal/u.go")
	unreadable.unreadable = true
	held := codeEntry("held", 1, "internal/h.go")
	held.heldFor = "mqe-returned"
	got := shareChoice(t, 4, 0, codeEntry("a", 1, "internal/a.go"), unreadable, held, codeEntry("b", 1, "internal/b.go"))
	if got.Entry.EntryID != "a" || !slices.Equal(sharedIDs(got), []string{"b"}) {
		t.Fatalf("first = %s shared with %v, want a with b", got.Entry.EntryID, sharedIDs(got))
	}
	for id, want := range map[string]string{
		"unread": "its files could not be read",
		"held":   "it is held for the returned change mqe-returned",
	} {
		if reason := notSharedReason(got, id); reason != want {
			t.Fatalf("%s's reason = %q, want %q", id, reason, want)
		}
	}
	// A document is passed over for the code candidate. Documents go ahead of
	// ordinary code, so it is chosen after priority 0 code here.
	withDocument := shareChoice(t, 4, 0, codeEntry("u", 0, "internal/a.go"), document, codeEntry("u2", 0, "internal/b.go"))
	if !slices.Equal(sharedIDs(withDocument), []string{"u2"}) || !strings.Contains(notSharedReason(withDocument, "doc"), "document") {
		t.Fatalf("shared with = %v and doc's reason %q, want u2 shared and the document passed over", sharedIDs(withDocument), notSharedReason(withDocument, "doc"))
	}
	// A document chosen first shares nothing with code.
	if alone := shareChoice(t, 4, 0, document, codeEntry("b", 1, "internal/b.go")); alone.Entry.EntryID != "doc" || len(alone.SharedWith)+len(alone.NotShared) != 0 {
		t.Fatalf("a document chosen first shared with %v and passed over %v, want nothing considered", alone.SharedWith, alone.NotShared)
	}
}

func TestACodeEntryBroughtUpToDateAfterAConflictStillGoesAlone(t *testing.T) {
	ranked := rankedEntry{entry: runstate.MergeQueueEntry{EntryID: "back", ApprovedHead: "back"}, pathsRead: true, paths: []string{"internal/a.go"}, base: "base", returnedAt: orderNow}
	other := rankedEntry{entry: runstate.MergeQueueEntry{EntryID: "b", ApprovedHead: "b"}, pathsRead: true, paths: []string{"internal/b.go"}, base: "base", readable: true, priority: 1}
	var cfg config.Config
	cfg.Execution.MergeQueueCodeBatch = 4
	o := queueOrder{pipeline: &Pipeline{Config: cfg}, sizes: func(context.Context, string, string, gitworktree.DiffLimits) (gitworktree.BranchChange, error) {
		return gitworktree.BranchChange{}, nil
	}}
	shared, passed := o.share(context.Background(), ranked, MergeQueueRuleReturned, []rankedEntry{ranked, other}, []string{"back", "b"}, nil)
	if len(shared)+len(passed) != 0 {
		t.Fatalf("a returned change shared with %v and passed over %v, want it alone with nothing considered", shared, passed)
	}
	// And a returned change waiting behind another entry is not added to it.
	shared, passed = o.share(context.Background(), other, MergeQueueRulePriority, []rankedEntry{other, ranked}, []string{"b", "back"}, nil)
	if len(shared) != 0 || len(passed) != 1 || !strings.Contains(passed[0].Reason, "brought up to date after a conflict") {
		t.Fatalf("shared %v and passed over %v, want the returned change passed over", shared, passed)
	}
}

func TestWithTheSettingAtOneTheQueueChoosesExactlyAsBefore(t *testing.T) {
	entries := []shareEntry{codeEntry("a", 2, "internal/a.go"), codeEntry("b", 1, "internal/b.go"), codeEntry("c", 0, "internal/c.go")}
	one := shareChoice(t, 1, 0, entries...)
	if len(one.SharedWith)+len(one.NotShared) != 0 {
		t.Fatalf("with one at a time the choice shared %v and passed over %v, want nothing considered", one.SharedWith, one.NotShared)
	}
	selection := one.Selection()
	if selection.SharedWith != nil || selection.NotShared != nil || strings.Contains(selection.Why, "share") {
		t.Fatalf("recorded selection = %+v, want exactly the record made before the setting existed", selection)
	}
	// A configuration assembled without the key takes the default of four, so
	// the other entries are considered, and wait because the first is priority 0.
	if unset := shareChoice(t, 0, 0, entries...); len(unset.SharedWith) != 0 || len(unset.NotShared) != 2 {
		t.Fatalf("with the setting left out the choice shared %v and passed over %v, want both others passed over", unset.SharedWith, unset.NotShared)
	}
	// The same choice as with no way to measure a change, which is how every
	// choice was made before the setting existed.
	var plain []orderEntry
	for _, e := range entries {
		plain = append(plain, e.orderEntry)
	}
	before := chooseFrom(t, true, plain...)
	if one.Entry.EntryID != before.Entry.EntryID || one.Rule != before.Rule || one.Why() != before.Why() || !slices.Equal(one.Order, before.Order) {
		t.Fatalf("at 1 the choice is %s by %q (%q), want %s by %q (%q)", one.Entry.EntryID, one.Rule, one.Why(), before.Entry.EntryID, before.Rule, before.Why())
	}
}
