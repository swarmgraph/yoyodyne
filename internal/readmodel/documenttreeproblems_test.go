package readmodel

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/doctree"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/invariant"
)

// treeDocument is one document's file as the artifact store reads it.
func treeDocument(id, kind, parent, body string) string {
	header := "---\nid: " + id + "\nkind: " + kind + "\ntitle: The " + id + "\n"
	if kind == "design" {
		header += "built: built\n"
	}
	if parent != "" {
		header += "parent: " + parent + "\n"
	}
	return header + "status: active\nrevisions:\n    - action: created\n      by: architect\n      at: 2026-12-01T00:00:00Z\n      reason: write it\n---\n# The " + id + "\n\n" + body
}

// The tree's problems the document page shows, each in words with who fixes
// it, are the tree check's on the same files (internal/doctree): a document
// with no parent, or naming one the tree does not hold, is the Lead Product
// Manager's to place or retire; a parent that does not link to a child naming
// it is said on both, and is the parent's owner's to fix. The overview has no
// parent and that is no problem, and a parent whose text could not be read is
// not said to miss a link.
func TestTheTreeSaysTheTreeChecksProblemsAndWhoFixesEach(t *testing.T) {
	t.Parallel()

	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"docs/overview.md":             treeDocument("overview", "overview", "", "[The queue](designs/queue.md) and [unread](designs/lease-unread.md).\n"),
		"docs/designs/queue.md":        treeDocument("queue", "design", "overview", "Part of: overview\n\nNo links here.\n"),
		"docs/designs/order.md":        treeDocument("order", "design", "queue", "Part of: overview > queue\n\nWords.\n"),
		"docs/designs/lease.md":        treeDocument("lease", "design", "", "Words.\n"),
		"docs/designs/stray.md":        treeDocument("stray", "design", "gone", "Words.\n"),
		"docs/designs/unread.md":       treeDocument("unread", "design", "lease-unread", "Words.\n"),
		"docs/designs/lease-unread.md": treeDocument("lease-unread", "design", "overview", "Words.\n"),
	}
	for relative, content := range files {
		location := filepath.Join(root, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(location), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(location, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	set, err := artifact.Store{RepositoryRoot: root, Homes: []string{"docs/designs"}, Overview: "docs/overview.md", History: "docs/history"}.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	documents := doccoverage.Documents(set, invariant.Set{})
	// The reading copy holds every file but lease-unread's, whose text then
	// cannot be read, because Git holds no repository here either.
	copyFolder := filepath.Join(root, "copy")
	for relative, content := range files {
		if relative == "docs/designs/lease-unread.md" {
			continue
		}
		location := filepath.Join(copyFolder, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(location), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(location, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git := doccoverage.Git{Process: execution.OSProcessRunner{}, Directory: root}
	tree, _, _ := readTree(context.Background(), git, documents, "HEAD", copyFolder)
	byID := map[string][]TreeProblem{}
	for _, line := range tree {
		byID[line.ID] = line.Problems
	}
	placer := "The Lead Product Manager places it under a parent, or retires it."
	for id, want := range map[string][]TreeProblem{
		"overview": nil,
		"queue":    {{Short: "no link to a child", Says: "It does not link to its child The order.", FixedBy: "This document's owner adds the link."}},
		"order":    {{Short: "no link from its parent", Says: "Its parent, The queue, does not link to it, so a reader of the parent cannot find it.", FixedBy: "The owner of The queue adds the link."}},
		"lease":    {{Short: "no parent recorded", Says: "It records no parent, so it is not placed in the document tree.", FixedBy: placer}},
		"stray":    {{Short: "parent not in the tree", Says: "It records gone as its parent, and no document in the tree has that id.", FixedBy: placer}},
		"unread":   nil,
	} {
		if got := byID[id]; !reflect.DeepEqual(got, want) {
			t.Fatalf("%s's problems = %#v, want %#v", id, got, want)
		}
	}

	// The same problems as the tree check finds over the files themselves:
	// each unplaced document, each parent it does not hold, and each missing
	// link down, by document, and nothing else. lease-unread is left out of
	// the copy only, so the check over the files may find its link to unread
	// missing; nothing else differs.
	checked, err := doctree.Read(root, set)
	if err != nil {
		t.Fatal(err)
	}
	report := doctree.Check(checked, nil, doctree.History{})
	wantCount := map[string]int{}
	for _, id := range report.Unplaced {
		wantCount[id]++
	}
	paths := map[string]string{}
	for _, line := range tree {
		paths[line.Path] = line.ID
	}
	for _, finding := range report.Findings {
		switch {
		case finding.Rule == doctree.RuleParent:
			wantCount[paths[finding.Path]]++
		case finding.Rule == doctree.RuleChildLink && paths[finding.Path] != "lease-unread":
			wantCount[paths[finding.Path]]++
			wantCount[finding.Child]++
		}
	}
	gotCount := map[string]int{}
	for id, problems := range byID {
		if len(problems) > 0 {
			gotCount[id] = len(problems)
		}
	}
	if !reflect.DeepEqual(gotCount, wantCount) {
		t.Fatalf("the page shows problems on %v, and the tree check finds them on %v", gotCount, wantCount)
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
// tree problems and of its open edits counts one, and a branch adds up everything under it. A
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
		{ID: "edited", Parent: "quiet", OpenEdits: []OpenPassageEdit{{Moves: "architect"}, {Moves: "architect"}}},
		{ID: "loose"},
		{ID: "under-loose", Parent: "loose"},
	}
	due := map[string]bool{"queue": true, "order": true, "under-loose": true}
	countUnsettledBelow(tree, "overview", due)
	got, own := map[string]int{}, map[string]int{}
	for _, line := range tree {
		got[line.ID], own[line.ID] = line.UnsettledBelow, line.Unsettled
	}
	want := map[string]int{"overview": 7, "queue": 5, "order": 1, "lease": 2, "quiet": 2, "edited": 2, "loose": 1, "under-loose": 1}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unsettled below = %v, want %v", got, want)
	}
	// Each document's own count, which its page shows, adds up nothing below it.
	alone := map[string]int{"overview": 0, "queue": 2, "order": 1, "lease": 2, "quiet": 0, "edited": 2, "loose": 0, "under-loose": 1}
	if !reflect.DeepEqual(own, alone) {
		t.Fatalf("unsettled = %v, want %v", own, alone)
	}
}
