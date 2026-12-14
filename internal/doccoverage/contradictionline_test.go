package doccoverage

import (
	"strings"
	"testing"
)

func contradictedFor(id, upper string, covers []string, held bool) ContradictedDocument {
	return ContradictedDocument{
		Document:       Document{ID: id, Covers: covers},
		Contradictions: []Contradiction{{Lower: id, Upper: upper}},
		Held:           held,
	}
}

// With nothing held, the count says the upkeep run revises every document it
// counts and names those covering code, as it did before epic mode was read.
func TestTheContradictionLineWithNothingHeld(t *testing.T) {
	t.Parallel()

	line := ContradictionLine([]ContradictedDocument{
		contradictedFor("queue", "overview", []string{"internal/queue"}, false),
		contradictedFor("brief-notes", "brief", nil, false),
	})
	for _, want := range []string{
		"Documents contradicting another document in the document tree: 2, each marked needs update; nothing is refused for them, and the document upkeep run revises them.",
		"Those covering code: queue (against overview).",
	} {
		if !strings.Contains(line, want) {
			t.Fatalf("the line does not say %q:\n%s", want, line)
		}
	}
	if strings.Contains(line, HeldLabel) {
		t.Fatalf("the line speaks of held documents where none is held:\n%s", line)
	}
}

// The documents held until epic mode ends are named apart from the ones the
// upkeep run revises, whether or not they cover code, each with what it
// contradicts, with why they are held and how each is released
// (docs/designs/documents-pass.md, decision 16).
func TestTheContradictionLineNamesHeldDocumentsApart(t *testing.T) {
	t.Parallel()

	line := ContradictionLine([]ContradictedDocument{
		contradictedFor("queue", "overview", []string{"internal/queue"}, false),
		contradictedFor("lease", "overview", []string{"internal/lease"}, true),
		contradictedFor("guide", "lease", nil, true),
	})
	for _, want := range []string{
		"Documents contradicting another document in the document tree: 3, each marked needs update; nothing is refused for them.",
		"The document upkeep run revises 1 of them. Those it revises that cover code: queue (against overview).",
		"2 of them are held until epic mode ends and are not revised until then, because no open epic covers them: lease (against overview); guide (against lease).",
		"Each is released when the operator runs `yoyo document update <name>` for it, or when an epic covering its code is named or extended.",
	} {
		if !strings.Contains(line, want) {
			t.Fatalf("the line does not say %q:\n%s", want, line)
		}
	}
	if strings.Count(line, "lease (against overview)") != 1 {
		t.Fatalf("a held document is named among the ones the upkeep run revises too:\n%s", line)
	}
}

// Every contradicted document held, and more of them than the line names: the
// upkeep run revises none, and the rest are counted.
func TestTheContradictionLineWithEveryDocumentHeld(t *testing.T) {
	t.Parallel()

	var found []ContradictedDocument
	for _, id := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l"} {
		found = append(found, contradictedFor(id, "overview", []string{"internal/" + id}, true))
	}
	line := ContradictionLine(found)
	for _, want := range []string{
		"The document upkeep run revises 0 of them. 12 of them are held",
		"j (against overview), and 2 more.",
	} {
		if !strings.Contains(line, want) {
			t.Fatalf("the line does not say %q:\n%s", want, line)
		}
	}
	if strings.Contains(line, "Those it revises") || strings.Contains(line, "None of those it revises") {
		t.Fatalf("the line lists documents the upkeep run revises where it revises none:\n%s", line)
	}

	single := ContradictionLine(found[:1])
	if want := "1 of them is held until epic mode ends and is not revised until then, because no open epic covers it: a (against overview). It is released when the operator runs"; !strings.Contains(single, want) {
		t.Fatalf("the line does not say %q:\n%s", want, single)
	}
}
