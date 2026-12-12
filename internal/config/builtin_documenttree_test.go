package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The shipped architect instructions carry the section decision 1 of the
// design for a document tree for every project gives, word for word, after
// "Designing for health and finishing"; the shipped Lead Product Manager
// instructions carry the rule for the documents she owns. These are the
// template every new project's personas are copied from, so a project in any
// language starts with both roles told to keep the tree.
func TestTheShippedInstructionsTellBothOwnersToKeepTheDocumentTree(t *testing.T) {
	t.Parallel()

	design, err := os.ReadFile(filepath.Join("..", "..", "docs", "designs", "document-tree-for-every-project.md"))
	if err != nil {
		t.Fatalf("read the design: %v", err)
	}
	section := quotedSection(t, string(design), "## Keeping the document tree")

	architect, err := builtinFiles.ReadFile(builtinRoot + "/v1/personas/architect.md")
	if err != nil {
		t.Fatalf("read the shipped architect instructions: %v", err)
	}
	text := string(architect)
	at := strings.Index(text, section+"\n\n## ")
	if at < 0 {
		t.Fatalf("the shipped architect instructions do not carry decision 1's section word for word:\n%s", section)
	}
	if previous := strings.LastIndex(text[:at], "\n## "); previous < 0 || !strings.HasPrefix(text[previous+1:], "## Designing for health and finishing\n") {
		t.Fatal("the section does not follow \"Designing for health and finishing\"")
	}

	manager, err := builtinFiles.ReadFile(builtinRoot + "/v1/personas/product-manager.md")
	if err != nil {
		t.Fatalf("read the shipped Lead Product Manager instructions: %v", err)
	}
	rule := strings.Join(strings.Fields(string(manager)), " ")
	for _, want := range []string{
		"The brief names the overview as its parent",
		"every other goals, non-goals or rules document names the brief",
		"the brief links down to each of them",
	} {
		if !strings.Contains(rule, want) {
			t.Errorf("the shipped Lead Product Manager instructions do not say %q", want)
		}
	}
}

// quotedSection is the block quoted in a Markdown document that opens with
// heading, with the quote marks taken off.
func quotedSection(t *testing.T, document, heading string) string {
	t.Helper()
	var lines []string
	inside := false
	for _, line := range strings.Split(document, "\n") {
		quoted, isQuote := strings.CutPrefix(line, ">")
		quoted = strings.TrimPrefix(quoted, " ")
		switch {
		case !inside && isQuote && quoted == heading:
			inside = true
			lines = append(lines, quoted)
		case inside && isQuote:
			lines = append(lines, quoted)
		case inside:
			return strings.Join(lines, "\n")
		}
	}
	if !inside {
		t.Fatalf("the design quotes no section %q", heading)
	}
	return strings.Join(lines, "\n")
}
