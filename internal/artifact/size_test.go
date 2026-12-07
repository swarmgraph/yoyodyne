package artifact

import (
	"strings"
	"testing"
)

// Each level has its limit, and a document's level comes from its kind and the
// chain above it.
func TestADocumentsLevelAndLimit(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		content string
		level   int
		limit   int
		chain   string
	}{
		{"---\nid: overview\nkind: design\n---\n# Overview\n", 0, 12 << 10, ""},
		{"---\nid: documents\nkind: part\nparent: overview\n---\n# Documents\n\nPart of: overview\n", 1, 16 << 10, "overview"},
		{"---\nid: v1-goals\nkind: goals\nparent: brief\n---\n# Goals\n\nPart of: overview > brief\n", 1, 16 << 10, "overview > brief"},
		{"---\nid: documents-pass\nkind: design\nparent: documents\n---\n# Pass\n\nPart of: overview > documents\n", 2, 60 << 10, "overview > documents"},
		{"---\nid: detail\nkind: design\nparent: documents-pass\n---\n# Detail\n\nPart of: overview > documents > documents-pass\n", 3, 60 << 10, "overview > documents > documents-pass"},
		// A line naming another parent than the header is not trusted.
		{"---\nid: moved\nkind: guide\nparent: cost\n---\n# Moved\n\nPart of: overview > documents\n", 2, 60 << 10, "cost"},
		{"---\nid: unplaced\nkind: decision\n---\n# Unplaced\n", 2, 60 << 10, ""},
	} {
		size, ok := SizeOfDocument(test.content)
		if !ok || size.Level != test.level || size.Limit != test.limit || strings.Join(size.Chain, " > ") != test.chain {
			t.Errorf("SizeOfDocument(%q) = %+v, %v; want level %d, limit %d, chain %q", test.content, size, ok, test.level, test.limit, test.chain)
		}
	}
	for _, content := range []string{"# A readme\n", "---\nkind: design\n---\nno id\n", "---\nid: x\nkind: invariant\n---\n"} {
		if line := DocumentSizeLine(content); line != "" {
			t.Errorf("DocumentSizeLine(%q) = %q, want nothing for what is not a document in the tree", content, line)
		}
	}
}

// The line says the size below the header against the limit, the room left
// and the chain, and adds "split rather than add" only within a tenth of the
// limit, over it included.
func TestTheSizeLineSaysSplitRatherThanAddWithinATenthOfTheLimit(t *testing.T) {
	t.Parallel()

	header := "---\nid: cost\nkind: part\nparent: overview\n---\n"
	roomy := DocumentSizeLine(header + strings.Repeat("a", 1000) + "\n")
	if want := "Size of cost: level 1, 1,000 of its 16,384 byte limit below the header, 15,384 bytes left. Above it: overview."; roomy != want {
		t.Errorf("line = %q, want %q", roomy, want)
	}
	edge := DocumentSizeLine(header + strings.Repeat("a", 16384-1639) + "\n")
	if strings.Contains(edge, "split rather than add") {
		t.Errorf("a document with just over a tenth left was told to split: %q", edge)
	}
	crowded := DocumentSizeLine(header + strings.Repeat("a", 16384-1638) + "\n")
	if !strings.HasSuffix(crowded, "1,638 bytes left. Above it: overview. Less than a tenth of the limit is left: split rather than add.") {
		t.Errorf("a document within a tenth of its limit = %q", crowded)
	}
	over := DocumentSizeLine("---\nid: loose\nkind: guide\n---\n" + strings.Repeat("a", 70000))
	if !strings.Contains(over, "8,560 bytes over the limit, so nothing is left. It is not placed in the document tree yet") || !strings.Contains(over, "split rather than add") {
		t.Errorf("a document over its limit = %q", over)
	}
}
