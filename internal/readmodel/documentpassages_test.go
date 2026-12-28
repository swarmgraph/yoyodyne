package readmodel

import (
	"context"
	"encoding/json"
	"strings"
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

// The page for a document whose header records what became of its edits
// returns the outcomes, the open edits and the settled ones, and leaves each
// out of its answer where the header records none.
func TestTheDocumentPageReturnsWhatBecameOfEachEdit(t *testing.T) {
	t.Parallel()

	const outcomes = "    outcomes:\n        - passage: p3.1\n          outcome: new-work\n          names: yoyodyne-abc1\n"
	const edits = "open_edits:\n    - revision: 2\n      passage: p0.1\n      next: architect\n      opened: 2026-08-16T09:30:00Z\n" +
		"settled:\n    - revision: 1\n      passage: p0.2\n      outcome: declined\n      names: The lender decides.\n"
	reading := DesignDocuments{Commit: "abc", Tree: []TreeDocument{{ID: "lending", Kind: "goals", Title: "Lending goals", Path: "docs/product/goals/lending.md"}}}
	answer := func(edits, outcomes string) string {
		t.Helper()
		content := "---\nid: lending\nkind: goals\ntitle: Lending goals\n" + edits +
			"status: active\nrevision: 3\nchanged:\n    action: amended\n    by: product-manager\n    at: 2026-08-17T12:00:00Z\n    reason: r\n" + outcomes + "---\n# Lending goals\n"
		page, err := ReadDocumentPage(context.Background(), reading, "lending", func(context.Context, string, string) ([]byte, error) { return []byte(content), nil })
		if err != nil {
			t.Fatal(err)
		}
		page.Header = "" // the header's own text names the fields too
		encoded, err := json.Marshal(page)
		if err != nil {
			t.Fatal(err)
		}
		return string(encoded)
	}
	carried, without := answer(edits, outcomes), answer("", "")
	for field, want := range map[string]string{
		"outcomes":   `"outcomes":[{"passage":"p3.1","outcome":"new-work","names":"yoyodyne-abc1"}]`,
		"open_edits": `"open_edits":[{"revision":2,"passage":"p0.1","next":"architect","opened":"2026-08-16T09:30:00Z","moves":"architect"}]`,
		"settled":    `"settled":[{"revision":1,"passage":"p0.2","outcome":"declined","names":"The lender decides."}]`,
	} {
		if !strings.Contains(carried, want) {
			t.Errorf("the page does not return %s:\n%s", want, carried)
		}
		if strings.Contains(without, `"`+field+`"`) {
			t.Errorf("the page returns %s the header does not record:\n%s", field, without)
		}
	}
}
