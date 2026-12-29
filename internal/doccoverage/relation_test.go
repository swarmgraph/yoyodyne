package doccoverage

import (
	"slices"
	"strings"
	"testing"
)

func TestALandedDocumentIsComparedWithWhatItNamesAndNeverWithWhatNamesIt(t *testing.T) {
	t.Parallel()

	documents := []Document{
		{ID: "overview", Kind: "overview", Path: "docs/overview.md"},
		{ID: "part", Kind: "part", Path: "docs/parts/part.md", Parent: "overview"},
		{ID: "queue", Kind: "design", Path: "docs/designs/queue.md", Parent: "part", Supports: []string{"goals", "part", "retired", "queue"}},
		{ID: "child", Kind: "design", Path: "docs/designs/child.md", Parent: "queue"},
		{ID: "goals", Kind: "goals", Path: "docs/product/goals.md"},
		{ID: "linked", Kind: "design", Path: "docs/designs/linked.md"},
		{ID: "serves", Kind: "design", Path: "docs/designs/serves.md", Supports: []string{"queue"}},
		{ID: "one-owner", Kind: KindInvariant, Path: "docs/decisions/invariants/one-owner.md"},
		{ID: "names-it", Kind: "design", Path: "docs/designs/names-it.md", Supports: []string{"queue"}},
	}
	links := []string{"internal/queue/main.go", "docs/designs/linked.md", "docs/product/goals.md", "docs/designs/queue.md", "docs/designs/linked.md",
		"docs/designs/README.md", "docs/decisions/invariants/one-owner.md", "docs/designs/serves.md"}

	var got []string
	for _, each := range RelatedTo(documents, documents[2], links) {
		got = append(got, each.Document.ID+": "+string(each.Relation))
	}
	want := []string{
		"part: above it in the tree",
		"overview: above it in the tree",
		"child: below it in the tree",
		"goals: it names the other as supporting it",
		"linked: it links to the other",
		"one-owner: it links to the other",
		"serves: the other names it as supporting it",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("RelatedTo() =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if related := RelatedTo(documents, documents[4], nil); len(related) != 0 {
		t.Fatalf("the goals are compared with %+v, which only name them", related)
	}
}

func TestWhichOfTwoDocumentsIsMarked(t *testing.T) {
	t.Parallel()

	const none = ""
	for _, tc := range []struct {
		name         string
		landed, with string
		relation     Relation
		marked       string
		joined       Relation
	}{
		{"a design and the goals it supports", "design", "goals", RelationSupports, "design", RelationSupports},
		{"a guide supporting a guide", "guide", "guide", RelationSupports, "landed", RelationSupports},
		{"a linked document that supports the landed one", "design", "decision", RelationSupportedBy, "decision", RelationSupports},
		{"a design linking to a decision", "design", "decision", RelationLinks, "design", RelationLinks},
		{"a decision linking to a design", "decision", "design", RelationLinks, "design", RelationLinkedBy},
		{"an invariant linking to a decision", "invariant", "decision", RelationLinks, "decision", RelationLinkedBy},
		{"a part linking to a guide", "part", "guide", RelationLinks, "guide", RelationLinkedBy},
		{"a design linking to the overview", "design", "overview", RelationLinks, "overview", RelationLinkedBy},
		{"a design linking to a part, of the same rank", "design", "part", RelationLinks, "design", RelationLinks},
		{"two designs, of the same rank", "design", "design", RelationLinks, "landed", RelationLinks},
		{"goals linking to a design", "goals", "design", RelationLinks, "design", RelationLinkedBy},
		{"rules linking to an invariant", "rules", "invariant", RelationLinks, "invariant", RelationLinkedBy},
		{"goals supporting a design", "goals", "design", RelationSupports, "design", RelationSupportedBy},
		{"a design under the brief", "brief", "design", RelationBelow, "design", RelationAbove},
		{"the brief under the overview", "brief", "overview", RelationAbove, "overview", RelationBelow},
		{"the brief under a part", "brief", "part", RelationAbove, "part", RelationBelow},
		{"goals under the brief", "goals", "brief", RelationAbove, none, none},
		{"non-goals supporting goals", "non-goals", "goals", RelationSupports, none, none},
		{"rules linking to the brief", "rules", "brief", RelationLinks, none, none},
	} {
		landed, with := Document{ID: "landed", Kind: tc.landed}, Document{ID: "with", Kind: tc.with}
		marked, other, relation, placed := Place(landed, Related{Document: with, Relation: tc.relation})
		if placed && ProductKind(marked.Kind) {
			t.Errorf("%s: a %s is marked", tc.name, marked.Kind)
		}
		if placed != (tc.marked != none) {
			t.Errorf("%s: placed = %v", tc.name, placed)
			continue
		}
		// Of two product documents, the two are as the other rules put them.
		if !placed && (marked.ID != "landed" || relation != tc.relation) {
			t.Errorf("%s: %s is first, %q", tc.name, marked.ID, relation)
		}
		if placed && (marked.Kind != tc.marked && marked.ID != tc.marked || marked.ID == other.ID || relation != tc.joined) {
			t.Errorf("%s: marked %s (%s), %q; want %s, %q", tc.name, marked.ID, marked.Kind, relation, tc.marked, tc.joined)
		}
	}
}

func TestAFindingSaysHowTheTwoAreJoinedOnlyOutsideTheTree(t *testing.T) {
	t.Parallel()

	found := Contradiction{Lower: "queue", Upper: "goals", LowerPassage: "No queue.", UpperPassage: "A queue.", Commit: "abc"}
	plain := `queue contradicts goals at abc: queue says "No queue.", where goals says "A queue."`
	for relation, want := range map[Relation]string{
		"":                  plain,
		RelationAbove:       plain,
		RelationBelow:       plain,
		RelationSupports:    plain + "; queue says in its header that it supports goals",
		RelationSupportedBy: plain + "; goals says in its header that it supports queue",
		RelationLinks:       plain + "; queue links to goals",
		RelationLinkedBy:    plain + "; goals links to queue",
	} {
		found.Related = relation
		if got := found.Says(); got != want {
			t.Errorf("Says() with %q = %q, want %q", relation, got, want)
		}
		if relation.Turned().Turned() != relation {
			t.Errorf("%q turned twice is %q", relation, relation.Turned().Turned())
		}
	}
}

// Every relation is said with both documents named, and a design is said to
// support its goals from either end, never the reverse.
func TestWhatAPersonReadsOfEachRelation(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		relation  Relation
		it, other string
		want      string
	}{
		{RelationAbove, "queue", "part", "part is above queue in the tree"},
		{RelationBelow, "part", "queue", "queue is below part in the tree"},
		{RelationSupports, "design", "goals", "design says in its header that it supports goals"},
		{RelationSupportedBy, "goals", "design", "design says in its header that it supports goals"},
		{RelationLinks, "queue", "lease", "queue links to lease"},
		{RelationLinkedBy, "lease", "queue", "queue links to lease"},
	} {
		if got := tc.relation.Says(tc.it, tc.other); got != tc.want {
			t.Errorf("%q says %q, want %q", tc.relation, got, tc.want)
		}
		if turned := tc.relation.Turned(); !tc.relation.InTree() && turned.Says(tc.other, tc.it) != tc.want {
			t.Errorf("%q turned says %q, want %q", tc.relation, turned.Says(tc.other, tc.it), tc.want)
		}
	}
}
