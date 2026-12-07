package cli

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
)

// placedDocument is a document of kind under parent, its Part of line written
// for chain, holding text below its title.
func placedDocument(id, kind, parent string, covers, chain []string, text string) string {
	header := ""
	if len(covers) > 0 {
		header += "covers:\n"
		for _, cover := range covers {
			header += "    - " + cover + "\n"
		}
	}
	if artifact.CarriesBuilt(artifact.Kind(kind)) {
		header += "built: partly built\n"
	}
	if parent != "" {
		header += "parent: " + parent + "\n"
	}
	rendered := strings.Replace(artifactDocument(id, kind, id, nil), "status: ", header+"status: ", 1)
	return rendered + artifact.PlacePartOf("# "+id+"\n\n"+text, chain)
}

// `yoyo document tree` prints the tree from the overview down, each document
// with its level, its size against its limit, its built value and its state,
// and from any document named; `yoyo document covers` names each covering
// document's chain up to the overview.
func TestDocumentTreePrintsTheTreeAndCoversPrintsTheChain(t *testing.T) {
	t.Parallel()

	// A product of its own, so the binding its state folder records is not
	// another test's working in parallel.
	configPath := writeConfig(t, strings.Replace(validConfig, "id: yoyodyne", "id: document-tree", 1))
	project := filepath.Dir(configPath)
	gitIn(t, project, "init", "-q", "-b", "main")
	writeArtifact(t, project, "internal/queue/order.go", "package queue\n")
	var part strings.Builder
	for _, section := range artifact.PartSections() {
		part.WriteString("## " + section + "\n\nWords.\n\n")
	}
	part.WriteString("[The queue design](../designs/queue.md)\n")
	writeArtifact(t, project, "docs/overview.md", placedDocument("overview", "overview", "", nil, nil, "[The merge queue](parts/merge-queue.md)\n"))
	writeArtifact(t, project, "docs/parts/merge-queue.md", placedDocument("merge-queue", "part", "overview", []string{"internal/queue"}, []string{"overview"}, part.String()))
	writeArtifact(t, project, "docs/designs/queue.md", placedDocument("queue", "design", "merge-queue", []string{"internal/queue/order.go"}, []string{"overview", "merge-queue"}, "Decided.\n"))
	gitIn(t, project, "add", "-A")
	gitIn(t, project, "commit", "-q", "-m", "documents")

	stdout, stderr, code := runCLI(t, "document", "tree", "--config", configPath)
	if code != 0 {
		t.Fatalf("tree code = %d, stderr = %q", code, stderr)
	}
	for _, want := range []string{
		"overview (overview): level 0, ",
		" KB of 12.0 KB, no code to check it against\n",
		"\n  [partly built] merge-queue (part): level 1, ",
		" KB of 16.0 KB, needs review\n",
		"\n    [partly built] queue (design): level 2, ",
		" KB of 60.0 KB, needs review\n",
		"the tree check finds nothing wrong",
		"code files that no part description covers",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("tree stdout lacks %q:\n%s", want, stdout)
		}
	}
	if strings.Contains(stdout, "not placed") {
		t.Errorf("every document is placed, and the tree says otherwise:\n%s", stdout)
	}

	stdout, _, code = runCLI(t, "document", "tree", "merge-queue", "--config", configPath)
	if code != 0 || !strings.HasPrefix(stdout, "Part of: overview\n[partly built] merge-queue (part): level 1") || !strings.Contains(stdout, "\n  [partly built] queue (design)") || strings.Contains(stdout, "overview (overview)") {
		t.Fatalf("tree from a document code = %d, stdout = %q", code, stdout)
	}
	_, stderr, code = runCLI(t, "document", "tree", "nothing", "--config", configPath)
	if code != 1 || !strings.Contains(stderr, `no document in the tree has the id "nothing"`) {
		t.Fatalf("tree of an unknown id code = %d, stderr = %q", code, stderr)
	}

	stdout, _, code = runCLI(t, "document", "covers", "internal/queue/order.go", "--config", configPath)
	if code != 0 || !strings.Contains(stdout, "queue (design): docs/designs/queue.md\n    parents, nearest first: merge-queue, overview\n") ||
		!strings.Contains(stdout, "merge-queue (part): docs/parts/merge-queue.md\n    parents, nearest first: overview\n") {
		t.Fatalf("covers code = %d, stdout = %q", code, stdout)
	}

	// A document not placed is listed apart, and its chain says so.
	writeArtifact(t, project, "docs/designs/loose.md", placedDocument("loose", "design", "", []string{"internal/queue"}, nil, "Loose.\n"))
	stdout, _, code = runCLI(t, "document", "tree", "--config", configPath)
	if code != 0 || !strings.Contains(stdout, "not placed in the tree yet, 1 document:\n  [partly built] loose (design)") {
		t.Fatalf("tree with an unplaced document code = %d, stdout = %q", code, stdout)
	}
	stdout, _, _ = runCLI(t, "document", "covers", "internal/queue/order.go", "--config", configPath)
	if !strings.Contains(stdout, "loose (design): docs/designs/loose.md\n    not placed in the document tree yet\n") {
		t.Fatalf("covers stdout = %q", stdout)
	}
}
