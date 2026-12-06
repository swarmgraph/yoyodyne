package doccoverage

import (
	"strings"
	"testing"
)

func ids(documents []Document) string {
	names := make([]string, 0, len(documents))
	for _, document := range documents {
		names = append(names, document.ID)
	}
	return strings.Join(names, ",")
}

// A run is handed the documents covering what it touches and no others: part
// descriptions first, then the rest nearest the code first, and never an
// invariant, which every run is handed anyway.
func TestForPathsHandsPartDescriptionsFirstAndNothingElse(t *testing.T) {
	t.Parallel()

	documents := []Document{
		{ID: "broad-design", Kind: "design", Covers: []string{"internal"}},
		{ID: "queue-design", Kind: "design", Covers: []string{"internal/queue/queue.go"}},
		{ID: "queue-part", Kind: kindPart, Covers: []string{"internal/queue"}},
		{ID: "slack-part", Kind: kindPart, Covers: []string{"internal/slack"}},
		{ID: "queue-invariant", Kind: KindInvariant, Covers: []string{"internal/queue"}},
		{ID: "process", Kind: "decision"},
	}
	if got := ids(ForPaths(documents, []string{"internal/queue/queue.go"})); got != "queue-part,queue-design,broad-design" {
		t.Fatalf("ForPaths(file) = %s", got)
	}
	// A folder the item names is handed what covers the code inside it.
	if got := ids(ForPaths(documents, []string{"internal/slack", "internal/queue"})); got != "queue-part,slack-part,queue-design,broad-design" {
		t.Fatalf("ForPaths(folders) = %s", got)
	}
	if got := ids(ForPaths(documents, []string{"cmd/yoyo/main.go"})); got != "" {
		t.Fatalf("ForPaths(uncovered) = %s, want none", got)
	}
}

// A guide covering what a run touches is handed after the part descriptions
// and before the designs, whatever its nearness to the code, so the limit on
// what a run is handed leaves designs out before guides.
func TestForPathsHandsGuidesAfterPartDescriptionsAndBeforeDesigns(t *testing.T) {
	t.Parallel()

	documents := []Document{
		{ID: "queue-design", Kind: "design", Covers: []string{"internal/queue/queue.go"}},
		{ID: "running-guide", Kind: kindGuide, Covers: []string{"internal"}},
		{ID: "queue-guide", Kind: kindGuide, Covers: []string{"internal/queue"}},
		{ID: "queue-part", Kind: kindPart, Covers: []string{"internal"}},
		{ID: "slack-guide", Kind: kindGuide, Covers: []string{"internal/slack"}},
	}
	if got := ids(ForPaths(documents, []string{"internal/queue/queue.go"})); got != "queue-part,queue-guide,running-guide,queue-design" {
		t.Fatalf("ForPaths() = %s", got)
	}
}

// The code an item touches before it has a change is the paths its text names
// that exist, and the code covered by a document it names by path or by an id
// of more than one word.
func TestNamedPathsReadsPathsAndTheDocumentsAnItemNames(t *testing.T) {
	t.Parallel()

	documents := []Document{
		{ID: "merge-queue", Kind: "design", Path: "docs/designs/merge-queue.md", Covers: []string{"internal/queue"}},
		{ID: "slack", Kind: "design", Path: "docs/designs/slack.md", Covers: []string{"internal/slack"}},
		{ID: "dashboard-page", Kind: kindPart, Path: "docs/parts/dashboard-page.md", Covers: []string{"internal/dashboard"}},
		{ID: "budget-rule", Kind: KindInvariant, Path: "docs/decisions/invariants/budget-rule.md", Covers: []string{"internal/budget"}},
	}
	exists := func(relative string) bool {
		return relative == "internal/cli/document.go" || relative == "internal/doccoverage"
	}
	texts := []string{
		"Change internal/cli/document.go and the map in internal/doccoverage/. Leave internal/missing.go alone.",
		"Design written as merge-queue (the merge-queue design). Slack is not named by its one-word id. See docs/parts/dashboard-page.md.",
		"The budget-rule invariant holds.",
	}
	got := strings.Join(NamedPaths(texts, documents, exists), ",")
	if got != "internal/cli/document.go,internal/doccoverage,internal/queue,internal/dashboard" {
		t.Fatalf("NamedPaths() = %s", got)
	}
	// An id inside a longer one is not the document.
	if got := NamedPaths([]string{"the merge-queue-worker"}, documents, exists); len(got) != 0 {
		t.Fatalf("NamedPaths() = %v, want none", got)
	}
}
