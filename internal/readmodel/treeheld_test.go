package readmodel

import "testing"

// Each document in the tree counts the held documents at it and below, as the
// page draws the tree: under the overview, in the branch of documents not
// placed yet, and with a loop of parents drawn once, so no held document is
// counted on two branches (docs/designs/documents-pass.md, decision 17).
func TestEachBranchCountsTheHeldDocumentsAtItAndBelow(t *testing.T) {
	t.Parallel()
	tree := []TreeDocument{
		{ID: "overview"},
		{ID: "part", Parent: "overview"},
		{ID: "design", Parent: "part"},
		{ID: "detail", Parent: "design"},
		{ID: "other", Parent: "overview"},
		{ID: "loose"},
		{ID: "under-loose", Parent: "loose"},
		{ID: "names-nothing", Parent: "gone"},
		{ID: "loop-a", Parent: "loop-b"},
		{ID: "loop-b", Parent: "loop-a"},
	}
	held := map[string]bool{"design": true, "detail": true, "other": true, "under-loose": true, "names-nothing": true, "loop-a": true}
	unplaced := countHeldBelow(tree, "overview", held)
	got := map[string]int{}
	for _, line := range tree {
		got[line.ID] = line.HeldBelow
	}
	for id, want := range map[string]int{
		"overview": 3, "part": 2, "design": 2, "detail": 1, "other": 1,
		"loose": 1, "under-loose": 1, "names-nothing": 1,
	} {
		if got[id] != want {
			t.Fatalf("%s holds %d held documents at it and below, want %d: %v", id, got[id], want, got)
		}
	}
	// The loop is drawn once, from loop-a, which comes first, with loop-b
	// under it, and its one held document is counted once.
	if got["loop-a"] != 1 || got["loop-b"] != 0 {
		t.Fatalf("the loop of parents counted %d and %d", got["loop-a"], got["loop-b"])
	}
	if unplaced != 3 {
		t.Fatalf("the branch of documents not placed yet holds %d held documents, want 3 (under-loose, names-nothing, loop-a)", unplaced)
	}
}
