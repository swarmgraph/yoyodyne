package runstate

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestHalvingGivesTheFirstPartTheLargerHalfInOrder(t *testing.T) {
	entries := func(ids ...string) []MergeQueueCandidateEntry {
		var listed []MergeQueueCandidateEntry
		for _, id := range ids {
			listed = append(listed, MergeQueueCandidateEntry{EntryID: id})
		}
		return listed
	}
	for _, c := range []struct {
		ids         []string
		first, rest []string
	}{
		{[]string{"a", "b", "c"}, []string{"a", "b"}, []string{"c"}},
		{[]string{"a", "b", "c", "d"}, []string{"a", "b"}, []string{"c", "d"}},
		{[]string{"a", "b"}, []string{"a"}, []string{"b"}},
	} {
		parts := HalveEntries(entries(c.ids...))
		if len(parts) != 2 || !slices.Equal(parts[0], c.first) || !slices.Equal(parts[1], c.rest) {
			t.Fatalf("HalveEntries(%v) = %v, want %v and %v", c.ids, parts, c.first, c.rest)
		}
	}
}

func TestASplitIsWrittenOnlyBesideItsInvalidationAndNeverChanged(t *testing.T) {
	at := time.Date(2026, 11, 29, 9, 0, 0, 0, time.UTC)
	g := MergeQueueGeneration{Number: 2, Entries: []MergeQueueCandidateEntry{{EntryID: "mqe-a"}, {EntryID: "mqe-b"}, {EntryID: "mqe-c"}}}
	split := MergeQueueSplit{Kind: MergeQueueSplitCheck, Check: "make test", Why: "make test failed", Parts: [][]string{{"mqe-a", "mqe-b"}, {"mqe-c"}}, At: at}
	if err := split.validate(g); err == nil || !strings.Contains(err.Error(), "beside the invalidation") {
		t.Fatalf("validate() on a generation still standing = %v, want it refused", err)
	}
	g.Invalidated = &MergeQueueInvalidation{Reason: MergeQueueCandidateSplit, At: at}
	if err := split.validate(g); err != nil {
		t.Fatalf("validate() = %v, want the split accepted", err)
	}
	stray := split
	stray.Parts = [][]string{{"mqe-a"}, {"mqe-z"}}
	if err := stray.validate(g); err == nil {
		t.Fatal("a split naming an entry its candidate did not carry was accepted")
	}
	if split.Says() != "the check make test failed on it" {
		t.Fatalf("Says() = %q, want the failing check named", split.Says())
	}

	recorded := g
	recorded.Split = &split
	changed := recorded
	other := split
	other.Parts = [][]string{{"mqe-a"}, {"mqe-b", "mqe-c"}}
	changed.Split = &other
	if err := revisable(recorded, changed); err == nil {
		t.Fatal("a recorded split was rewritten")
	}
	late := g
	late.Split = &split
	if err := revisable(g, late); err == nil {
		t.Fatal("a split was added to a generation already set aside")
	}
}

func TestASplitMarkIsReplacedOnlyByALaterSplitsAndNeverRemoved(t *testing.T) {
	at := time.Date(2026, 11, 29, 9, 0, 0, 0, time.UTC)
	entry := MergeQueueEntry{EntryID: "mqe-b", ProductID: "yoyodyne", Repository: "yoyodyne", TargetBranch: "main", RunID: "run-0123456789abcdef0123456789abcdef"}
	recorded := NewMergeQueueLanding(entry)
	recorded.Split = &MergeQueueSplitMark{EntryID: "mqe-a", EntryOrder: 1, Generation: 2, At: at}
	later := recorded
	later.Split = &MergeQueueSplitMark{EntryID: "mqe-a", EntryOrder: 1, Generation: 3, At: at.Add(time.Minute)}
	if err := extendsLanding(recorded, later); err != nil {
		t.Fatalf("a later split's mark was refused: %v", err)
	}
	earlier := recorded
	earlier.Split = &MergeQueueSplitMark{EntryID: "mqe-a", EntryOrder: 1, Generation: 1, At: at.Add(-time.Minute)}
	removed := recorded
	removed.Split = nil
	for name, revised := range map[string]MergeQueueLanding{"an earlier split's": earlier, "no": removed} {
		if err := extendsLanding(recorded, revised); err == nil {
			t.Fatalf("the mark was replaced by %s mark", name)
		}
	}
}
