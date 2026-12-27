package doctree

import (
	"reflect"
	"testing"
)

// A tree built from texts a reader already holds is held to the same rules as
// one read from the files: a parent missing its link down is found and names
// its child, a parent the tree does not hold and a document with no parent are
// found, and a parent whose text could not be read is never said to miss a
// link.
func TestATreeFromTextsIsHeldToTheSameRules(t *testing.T) {
	t.Parallel()

	tree := FromSources(t.TempDir(), []Source{
		{ID: "overview", Kind: "overview", Path: "docs/overview.md", Body: "# O\n\n[Queue](designs/queue.md)\n"},
		{ID: "queue", Kind: "design", Path: "docs/designs/queue.md", Parent: "overview", Body: "# Q\n\nPart of: overview\n\nNo links.\n"},
		{ID: "order", Kind: "design", Path: "docs/designs/order.md", Parent: "queue", Body: "# R\n\nPart of: overview > queue\n"},
		{ID: "unread", Kind: "design", Path: "docs/designs/unread.md", Parent: "overview", Unread: true},
		{ID: "under-unread", Kind: "design", Path: "docs/designs/under.md", Parent: "unread", Body: "# U\n"},
		{ID: "stray", Kind: "design", Path: "docs/designs/stray.md", Parent: "gone", Body: "# S\n"},
		{ID: "loose", Kind: "design", Path: "docs/designs/loose.md", Body: "# L\n"},
	})
	report := Check(tree, nil, History{})
	if !reflect.DeepEqual(report.Unplaced, []string{"loose"}) {
		t.Fatalf("unplaced = %v", report.Unplaced)
	}
	var links, parents []Finding
	for _, finding := range report.Findings {
		switch finding.Rule {
		case RuleChildLink:
			links = append(links, finding)
		case RuleParent:
			parents = append(parents, finding)
		}
	}
	if len(links) != 2 || links[0].Path != "docs/designs/queue.md" || links[0].Child != "order" ||
		links[1].Path != "docs/overview.md" || links[1].Child != "unread" {
		t.Fatalf("missing links = %#v, want queue to order and overview to unread, and none from the unread parent", links)
	}
	if len(parents) != 1 || parents[0].Path != "docs/designs/stray.md" {
		t.Fatalf("parents = %#v", parents)
	}
}
