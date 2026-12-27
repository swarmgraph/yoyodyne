package readmodel

import (
	"context"
	"testing"
)

// The page for a document whose header records identities carries each
// passage's identity, the revision it was last changed in, and, for the
// revision read, which passages were reworded in it, with that revision.
func TestTheDocumentPageCarriesEachPassagesIdentity(t *testing.T) {
	t.Parallel()

	content := "---\nid: lending\nkind: goals\ntitle: Lending goals\nsupports:\n    - brief\npassages:\n" +
		"    - id: p0.1\n      at: goals/1\n      words: A neighbour can borrow\n      changed: 3\n" +
		"    - id: p3.1\n      at: goals/2\n      words: Every loan\n      changed: 3\n" +
		"status: active\nrevision: 3\nchanged:\n    action: amended\n    by: product-manager\n    at: 2026-08-17T12:00:00Z\n    reason: r\n---\n" +
		"# Lending goals\n\n## Goals\n\n- A neighbour can borrow a tool for two weeks.\n- Every loan is written down.\n"
	reading := DesignDocuments{Commit: "abc", Tree: []TreeDocument{{ID: "lending", Kind: "goals", Title: "Lending goals", Path: "docs/product/goals/lending.md"}}}
	page, err := ReadDocumentPage(context.Background(), reading, "lending", func(context.Context, string, string) ([]byte, error) { return []byte(content), nil })
	if err != nil {
		t.Fatal(err)
	}
	if page.Revision != 3 || len(page.Passages) != 2 {
		t.Fatalf("page = revision %d, passages %#v", page.Revision, page.Passages)
	}
	first, second := page.Passages[0], page.Passages[1]
	if first.ID != "p0.1" || first.Reworded != 3 || !first.Agreed || second.ID != "p3.1" || second.Reworded != 0 {
		t.Fatalf("passages = %#v", page.Passages)
	}
}
