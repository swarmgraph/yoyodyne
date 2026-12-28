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

// A file two parts of one branch of the tree cover is handed both, the closest
// first, and before every guide. Which part the file belongs to stays the
// closest alone.
func TestForPathsHandsThePartsAboveTheClosestOne(t *testing.T) {
	t.Parallel()

	const file = "internal/dashboard/assets/page.js"
	documents := []Document{
		{ID: "overview", Kind: "overview"},
		{ID: "dashboard", Kind: kindPart, Parent: "overview", Covers: []string{"internal/dashboard"}},
		{ID: "styles", Kind: kindPart, Parent: "dashboard", Covers: []string{"internal/dashboard/assets"}},
		// Under the same parent, and covering another file.
		{ID: "tokens", Kind: kindPart, Parent: "dashboard", Covers: []string{"internal/dashboard/token.go"}},
		// Covers the file less closely, and is not above the closest part.
		{ID: "beside", Kind: kindPart, Parent: "overview", Covers: []string{"internal"}},
		{ID: "page-guide", Kind: kindGuide, Covers: []string{file}},
	}
	if got := ids(ForPaths(documents, []string{file})); got != "styles,dashboard,page-guide" {
		t.Fatalf("ForPaths(file) = %s, want the closest part, the one above it, then the guide", got)
	}
	if got := ids(CoveringParts(documents, file)); got != "styles" {
		t.Fatalf("CoveringParts(file) = %s, want the closest part alone", got)
	}
	// A folder holding what the lower part covers is handed both as well.
	if got := ids(ForPaths(documents, []string{"internal/dashboard/assets"})); got != "styles,dashboard,page-guide" {
		t.Fatalf("ForPaths(folder) = %s", got)
	}
	// A closest part for any path comes before a part that is only above, even
	// one whose entry is more specific, so lack of room leaves out the latter.
	deeper := []Document{
		{ID: "above", Kind: kindPart, Covers: []string{"internal/a/b"}},
		{ID: "below", Kind: kindPart, Parent: "above", Covers: []string{"internal/a/b/c"}},
		{ID: "shallow", Kind: kindPart, Covers: []string{"cmd"}},
	}
	if got := ids(ForPaths(deeper, []string{"internal/a/b/c/x.go", "cmd/main.go"})); got != "below,shallow,above" {
		t.Fatalf("ForPaths(two paths) = %s", got)
	}
}

// A part above that does not cover the file is not handed for being above it,
// one further up that does is, and parents that run in a loop end the walk.
func TestForPathsLeavesOutAPartAboveThatDoesNotCoverTheFile(t *testing.T) {
	t.Parallel()

	documents := []Document{
		{ID: "top", Kind: kindPart, Parent: "below", Covers: []string{"internal"}},
		{ID: "middle", Kind: kindPart, Parent: "top", Covers: []string{"internal/slack"}},
		{ID: "below", Kind: kindPart, Parent: "middle", Covers: []string{"internal/queue"}},
	}
	if got := ids(ForPaths(documents, []string{"internal/queue/queue.go"})); got != "below,top" {
		t.Fatalf("ForPaths() = %s, want the part above that does not cover the file left out", got)
	}
	if got := ids(CoveringParts(documents, "internal/queue/queue.go")); got != "below" {
		t.Fatalf("CoveringParts() = %s", got)
	}
}
