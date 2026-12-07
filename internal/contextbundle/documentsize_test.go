package contextbundle

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/beads"
)

// A part description with room, and a design within a tenth of its limit,
// each as a governed document with a header, for the tests below.
var (
	roomyPart     = "---\nid: queue\nkind: part\nparent: overview\n---\n# The queue\n\nPart of: overview\n\nhow the queue works now\n"
	roomyPartAt   = "Size of queue: level 1, 55 of its 16,384 byte limit below the header, 16,329 bytes left. Above it: overview.\n\n---\nid: queue"
	crowdedDesign = "---\nid: a-queue\nkind: design\nparent: queue\n---\n# Why the queue\n\nPart of: overview > queue\n\n" + strings.Repeat("why the queue was built. ", 2400) + "\n"
)

const splitWords = "Less than a tenth of the limit is left: split rather than add."

// A developer's briefing hands every governed document it carries with its
// size line, directly under its heading: the covering documents, the product
// intent and what the item names; a file that is not a governed document has
// none.
func TestADevelopersBriefingHandsEachDocumentWithItsSize(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writeFile(t, filepath.Join(root, "docs", "parts", "queue.md"), roomyPart)
	writeFile(t, filepath.Join(root, "docs", "designs", "a-queue.md"), crowdedDesign)
	writeFile(t, filepath.Join(root, "docs", "product", "brief.md"), "---\nid: brief\nkind: brief\ntitle: Brief\nstatus: active\n---\n# Brief\n\nWhat the product is.\n")
	writeFile(t, filepath.Join(root, "docs", "notes.md"), "plain notes\n")
	item := beads.WorkItem{ID: "yoyodyne-1", Title: "Change the queue", Status: "in_progress", Description: "Change internal/queue. Read docs/notes.md."}
	bundle, err := Assemble(Request{RepositoryRoot: root, WorkItem: item, Specifications: "docs/product",
		Covering: []string{"docs/parts/queue.md", "docs/designs/a-queue.md"}})
	if err != nil {
		t.Fatalf("Assemble() error = %v", err)
	}
	text := bundle.Text
	if !strings.Contains(text, "## Referenced file: docs/parts/queue.md\n\n"+roomyPartAt) {
		t.Errorf("the part description is not handed with its size line under its heading:\n%s", text)
	}
	design := text[strings.Index(text, "## Referenced file: docs/designs/a-queue.md"):]
	if !strings.Contains(design, "Size of a-queue: level 2, 60,043 of its 61,440 byte limit below the header, 1,397 bytes left. Above it: overview > queue. "+splitWords) {
		t.Errorf("the design within a tenth of its limit is not told to split rather than add:\n%.800s", design)
	}
	if strings.Count(text, splitWords) != 1 {
		t.Errorf("only the crowded design should be told to split rather than add:\n%s", text)
	}
	if !strings.Contains(text, "Size of brief: level 1,") {
		t.Errorf("the product intent is not handed with its size line:\n%s", text)
	}
	if !strings.Contains(text, "## Referenced file: docs/notes.md\n\nplain notes") {
		t.Errorf("a file that is not a governed document was given a size line:\n%s", text)
	}
}

// A reviewer's briefing reads each document at the change's base commit, and
// the size line is of that copy.
func TestAReviewersBriefingHandsEachDocumentWithItsSizeAtTheBase(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writeFile(t, filepath.Join(root, "docs", "parts", "queue.md"), roomyPart+strings.Repeat("grown since the base\n", 100))
	revision := revisionOf("base commit 0123", map[string]string{"docs/parts/queue.md": roomyPart})
	item := beads.WorkItem{ID: "yoyodyne-1", Title: "Change the queue", Status: "in_progress"}
	bundle, err := Assemble(Request{RepositoryRoot: root, WorkItem: item, Revision: revision, Covering: []string{"docs/parts/queue.md"}})
	if err != nil {
		t.Fatalf("Assemble() error = %v", err)
	}
	if !strings.Contains(bundle.Text, "which may differ from the file as it stands now.\n\n"+roomyPartAt) {
		t.Errorf("the reviewer is not handed the base's copy with its size line:\n%s", bundle.Text)
	}
}

// A role's conversation is handed its own documents and the product intent
// each with its size line; a directory index, outside the tree, has none.
func TestARolesConversationHandsEachDocumentWithItsSize(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writeProductFile(t, root, "docs/product/runs.md", wellFormed)
	writeProductFile(t, root, "docs/designs/a-queue.md", crowdedDesign)
	writeProductFile(t, root, "docs/designs/README.md", "# docs/designs\n\n**Purpose.** Designs.\n")
	bundle, err := AssembleProduct(ProductRequest{
		RepositoryRoot:          root,
		SpecificationsDirectory: "docs/product",
		RoleDocuments:           []DocumentSet{{Label: "Design", Directory: "docs/designs"}},
	})
	if err != nil {
		t.Fatalf("AssembleProduct() error = %v", err)
	}
	if !strings.Contains(bundle.Text, "## Design: docs/designs/a-queue.md\n\nSize of a-queue: level 2,") || !strings.Contains(bundle.Text, splitWords) {
		t.Errorf("the architect's design is not handed with its size line:\n%.2000s", bundle.Text)
	}
	if strings.Contains(bundle.Text, "## Directory index: docs/designs/README.md\n\nSize of") {
		t.Errorf("a directory index was given a size line:\n%.2000s", bundle.Text)
	}
}
