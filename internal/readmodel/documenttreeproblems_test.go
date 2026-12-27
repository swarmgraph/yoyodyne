package readmodel

import (
	"context"
	"reflect"
	"testing"
)

// The tree's problems the document page shows, each in words with who fixes
// it: a document with no parent, or naming one the tree does not hold, is the
// Lead Product Manager's to place or retire; a parent that does not link to a
// child naming it is said on both, and is the parent's owner's to fix. The
// overview has no parent and that is no problem, and a parent whose text could
// not be read is not said to miss a link.
func TestTheTreeSaysItsProblemsAndWhoFixesEach(t *testing.T) {
	t.Parallel()

	tree := []TreeDocument{
		{ID: "overview", Title: "Yoyodyne", Kind: "overview", Path: "docs/overview.md"},
		{ID: "queue", Title: "The queue", Kind: "part", Path: "docs/parts/queue.md", Parent: "overview"},
		{ID: "order", Title: "The order", Kind: "design", Path: "docs/designs/order.md", Parent: "queue"},
		{ID: "lease", Title: "The lease", Kind: "design", Path: "docs/designs/lease.md"},
		{ID: "stray", Title: "A stray", Kind: "design", Path: "docs/designs/stray.md", Parent: "gone"},
		{ID: "unread", Title: "Unread", Kind: "design", Path: "docs/designs/unread.md", Parent: "lease-unread"},
		{ID: "lease-unread", Title: "", Kind: "design", Path: "docs/designs/lease-unread.md", Parent: "overview"},
	}
	links := map[string]map[string]bool{
		"overview": {"docs/parts/queue.md": true, "docs/designs/lease-unread.md": true},
		"queue":    {},
	}
	treeProblems(tree, "overview", links)
	byID := map[string][]TreeProblem{}
	for _, line := range tree {
		byID[line.ID] = line.Problems
	}
	placer := "The Lead Product Manager places it under a parent, or retires it."
	for id, want := range map[string][]TreeProblem{
		"overview": nil,
		"queue":    {{Says: "It does not link to its child The order.", FixedBy: "This document's owner adds the link."}},
		"order":    {{Says: "Its parent, The queue, does not link to it, so a reader of the parent cannot find it.", FixedBy: "The owner of The queue adds the link."}},
		"lease":    {{Says: "It records no parent, so it is not placed in the document tree.", FixedBy: placer}},
		"stray":    {{Says: "It records gone as its parent, and no document in the tree has that id.", FixedBy: placer}},
		"unread":   nil,
	} {
		if got := byID[id]; !reflect.DeepEqual(got, want) {
			t.Fatalf("%s's problems = %#v, want %#v", id, got, want)
		}
	}

	// The page for one document carries its line's problems, and an empty list
	// rather than none where it has no problem.
	reading := DesignDocuments{Commit: "abc", Overview: "overview", Tree: tree}
	read := func(context.Context, string, string) ([]byte, error) { return []byte("---\nid: x\n---\n# X\n"), nil }
	page, err := ReadDocumentPage(context.Background(), reading, "order", read)
	if err != nil || !reflect.DeepEqual(page.Problems, byID["order"]) {
		t.Fatalf("the page for order carries %#v, %v", page.Problems, err)
	}
	if page, err := ReadDocumentPage(context.Background(), reading, "overview", read); err != nil || page.Problems == nil || len(page.Problems) != 0 {
		t.Fatalf("the overview's page carries %#v, %v", page.Problems, err)
	}
}

// How much is unsettled at each document and below it is worked out here, not
// on the page: a document due a review or an update counts one, each of its
// tree problems counts one, and a branch adds up everything under it. A
// document hung from the branch of documents not placed yet counts only what
// is under it, and a current document with no problem counts nothing.
func TestTheTreeCountsWhatIsUnsettledUnderEachBranch(t *testing.T) {
	t.Parallel()

	tree := []TreeDocument{
		{ID: "overview", Kind: "overview"},
		{ID: "queue", Parent: "overview", Problems: []TreeProblem{{Says: "a"}}},
		{ID: "order", Parent: "queue"},
		{ID: "lease", Parent: "queue", Problems: []TreeProblem{{Says: "b"}, {Says: "c"}}},
		{ID: "quiet", Parent: "overview"},
		{ID: "loose"},
		{ID: "under-loose", Parent: "loose"},
	}
	due := map[string]bool{"queue": true, "order": true, "under-loose": true}
	countUnsettledBelow(tree, "overview", due)
	got := map[string]int{}
	for _, line := range tree {
		got[line.ID] = line.UnsettledBelow
	}
	want := map[string]int{"overview": 5, "queue": 5, "order": 1, "lease": 2, "quiet": 0, "loose": 1, "under-loose": 1}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unsettled below = %v, want %v", got, want)
	}
}
