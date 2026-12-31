package readmodel

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// Search covers the titles and text of every document in the tree, not only
// the one the page shows: a word only another document's text holds finds that
// document, with the passage quoted. Title matches come first, case is
// ignored, a document whose text cannot be read is searched by title and
// counted, and a text the reading did not keep is read at its commit.
func TestSearchFindsAWordOnlyAnotherDocumentsTextHolds(t *testing.T) {
	t.Parallel()

	reading := DesignDocuments{Commit: "abc", Tree: []TreeDocument{
		{ID: "overview", Title: "Yoyodyne", Kind: "overview", Path: "docs/overview.md", Address: "/documents/overview"},
		{ID: "queue", Title: "The merge queue", Kind: "part", Path: "docs/parts/queue.md", Address: "/documents/queue"},
		{ID: "lease", Title: "The lease", Kind: "design", Path: "docs/designs/lease.md", Address: "/documents/lease"},
		{ID: "gone", Title: "Gone", Kind: "design", Path: "docs/designs/gone.md", Address: "/documents/gone"},
	}, texts: map[string]string{
		"overview": "# Yoyodyne\n\nThe overview says nothing of locks.\n",
		"queue":    "# The merge queue\n\nOne promotion at a time.\n",
	}}
	read := func(_ context.Context, commit, path string) ([]byte, error) {
		if commit == "abc" && path == "docs/designs/lease.md" {
			return []byte("---\nid: lease\n---\n# The lease\n\nThe lease is an advisory\nfile LOCK the system drops.\n\nA second lock passage.\n"), nil
		}
		return nil, errors.New("not there")
	}

	search := SearchDocuments(context.Background(), reading, "Lock", "", read)
	if search.Searched != 4 || search.Unread != 1 || search.Commit != "abc" {
		t.Fatalf("searched %d with %d unread at %q, want 4, 1 and abc", search.Searched, search.Unread, search.Commit)
	}
	if len(search.Found) != 2 || search.Found[0].ID != "lease" || search.Found[1].ID != "overview" {
		t.Fatalf("found %#v, want lease then overview", search.Found)
	}
	lease := search.Found[0]
	if lease.InTitle || lease.Matches != 2 || lease.Address != "/documents/lease" ||
		lease.Passages[0] != "The lease is an advisory file LOCK the system drops." {
		t.Fatalf("the lease is found as %#v", lease)
	}

	// A title match comes ahead of documents whose text alone holds the words.
	search = SearchDocuments(context.Background(), reading, "queue", "", read)
	if len(search.Found) != 1 || !search.Found[0].InTitle || search.Found[0].Matches != 1 {
		t.Fatalf("queue finds %#v", search.Found)
	}

	// No words find nothing, and a long passage is quoted around the words.
	if search := SearchDocuments(context.Background(), reading, "  ", "", read); len(search.Found) != 0 || search.Searched != 0 {
		t.Fatalf("no words find %#v", search)
	}
	long := strings.Repeat("word ", 200) + "needle " + strings.Repeat("word ", 200)
	quoted := quoteAround(long, strings.Index(long, "needle"))
	if !strings.Contains(quoted, "needle") || !strings.HasPrefix(quoted, "…") || !strings.HasSuffix(quoted, "…") || len(quoted) > maxSearchQuotedBytes+2*len("…") {
		t.Fatalf("a long passage is quoted as %q", quoted)
	}
}
