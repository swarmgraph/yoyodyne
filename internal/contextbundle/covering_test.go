package contextbundle

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/beads"
)

// The documents covering the code the work touches are carried under one
// heading naming them, in the order given rather than sorted, before what the
// item names, and each only once. One the repository does not hold is dropped.
func TestAssembleCarriesTheCoveringDocumentsInTheirOrder(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writeFile(t, filepath.Join(root, "docs", "parts", "queue.md"), "how the queue works now\n")
	writeFile(t, filepath.Join(root, "docs", "designs", "a-queue.md"), "why the queue was built\n")
	writeFile(t, filepath.Join(root, "docs", "guide.md"), "the guide\n")
	item := beads.WorkItem{ID: "yoyodyne-1", Title: "Change the queue", Status: "in_progress",
		Description: "Change internal/queue. Read docs/guide.md and docs/designs/a-queue.md."}
	bundle, err := Assemble(Request{RepositoryRoot: root, WorkItem: item,
		Covering: []string{"docs/parts/queue.md", "docs/designs/a-queue.md", "docs/parts/not-yet.md"}})
	if err != nil {
		t.Fatalf("Assemble() error = %v", err)
	}
	text := bundle.Text
	intro := strings.Index(text, "## Documents covering the code this work touches")
	part := strings.Index(text, "## Referenced file: docs/parts/queue.md")
	design := strings.Index(text, "## Referenced file: docs/designs/a-queue.md")
	guide := strings.Index(text, "## Referenced file: docs/guide.md")
	if intro < 0 || part < intro || design < part || guide < design {
		t.Fatalf("covering documents are not carried first, part descriptions before designs:\n%s", text)
	}
	if strings.Count(text, "## Referenced file: docs/designs/a-queue.md") != 1 {
		t.Fatalf("a covering document the item also names was carried twice:\n%s", text)
	}
	if strings.Contains(text, "not-yet.md") {
		t.Fatalf("a covering document the repository does not hold was named:\n%s", text)
	}
	if !strings.Contains(text, "- docs/parts/queue.md\n- docs/designs/a-queue.md\n") {
		t.Fatalf("the heading does not list the covering documents:\n%s", text)
	}

	none, err := Assemble(Request{RepositoryRoot: root, WorkItem: item})
	if err != nil {
		t.Fatalf("Assemble() error = %v", err)
	}
	if strings.Contains(none.Text, "Documents covering the code") {
		t.Fatalf("a run handed no covering documents was told of some:\n%s", none.Text)
	}
}

// A covering document that does not fit is named as left out rather than
// silently dropped.
func TestAssembleNamesACoveringDocumentThatDoesNotFit(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writeFile(t, filepath.Join(root, "docs", "parts", "huge.md"), strings.Repeat("unrelated words here\n", 4000))
	item := beads.WorkItem{ID: "yoyodyne-1", Title: "Task", Status: "in_progress"}
	bundle, err := Assemble(Request{RepositoryRoot: root, WorkItem: item, MaxBytes: 4096, Covering: []string{"docs/parts/huge.md"}})
	if err != nil {
		t.Fatalf("Assemble() error = %v", err)
	}
	if !strings.Contains(bundle.Text, "docs/parts/huge.md (omitted)") && !strings.Contains(bundle.Text, "docs/parts/huge.md (excerpt)") {
		t.Fatalf("a covering document that did not fit was not named:\n%s", bundle.Text)
	}
	if bundle.Bytes > 4096 {
		t.Fatalf("bundle is %d bytes, over its limit", bundle.Bytes)
	}
}

// A covering document found to contradict another document in the tree has
// both passages quoted under it, and a contradiction about a document not
// covering this work is not said.
func TestAssembleQuotesTheContradictionsOfACoveringDocument(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writeFile(t, filepath.Join(root, "docs", "parts", "queue.md"), "how the queue works now\n")
	item := beads.WorkItem{ID: "yoyodyne-1", Title: "Change the queue", Status: "in_progress", Description: "Change internal/queue."}
	bundle, err := Assemble(Request{RepositoryRoot: root, WorkItem: item, Covering: []string{"docs/parts/queue.md"},
		Contradictions: map[string][]string{
			"docs/parts/queue.md": {`queue contradicts queue-design at abc: queue says "No queue.", where queue-design says "Every run is queued."`},
			"docs/parts/other.md": {"other contradicts something"},
		}})
	if err != nil {
		t.Fatalf("Assemble() error = %v", err)
	}
	if !strings.Contains(bundle.Text, "- docs/parts/queue.md\n  - Needs update, nothing refused for it: queue contradicts queue-design at abc: queue says \"No queue.\", where queue-design says \"Every run is queued.\"\n") {
		t.Fatalf("the contradiction is not quoted under its document:\n%s", bundle.Text)
	}
	if strings.Contains(bundle.Text, "other contradicts") {
		t.Fatalf("a contradiction of a document not covering this work was said:\n%s", bundle.Text)
	}
}
