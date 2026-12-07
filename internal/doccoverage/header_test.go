package doccoverage

import (
	"strings"
	"testing"
)

const (
	headerFrom = "1111111111111111111111111111111111111111"
	headerTo   = "2222222222222222222222222222222222222222"
)

var headerDocument = "---\nid: queue\nkind: design\ncovers:\n    - internal/queue\nchecked_at: " + headerFrom + "\nrevisions:\n    - action: created\n---\n# The queue\n\nchecked_at: " + headerFrom + " in the body stays.\n"

// Moving checked_at rewrites the one header line and no other byte; a header
// recording another commit, or none, is refused.
func TestMovingCheckedAtChangesOnlyItsHeaderLine(t *testing.T) {
	t.Parallel()

	moved, err := MoveCheckedAt([]byte(headerDocument), headerFrom, headerTo)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(headerDocument, "checked_at: "+headerFrom+"\n", "checked_at: "+headerTo+"\n", 1)
	if string(moved) != want {
		t.Fatalf("moved =\n%s\nwant\n%s", moved, want)
	}
	if _, err := MoveCheckedAt([]byte(headerDocument), headerTo, headerFrom); err == nil {
		t.Fatal("a header recording another commit was moved")
	}
	if _, err := MoveCheckedAt([]byte("---\nid: queue\n---\nchecked_at: "+headerFrom+"\n"), headerFrom, headerTo); err == nil {
		t.Fatal("a checked_at outside the header was moved")
	}
	if err := OnlyHeaderEdited([]byte(headerDocument), moved, HeaderEdit{From: headerFrom, To: headerTo}); err != nil {
		t.Fatalf("the move alone was refused: %v", err)
	}
}

// Anything beside the move is refused: another line changed, a line added, or
// checked_at moved to another commit.
func TestAChangeBesideTheCheckedAtMoveIsRefused(t *testing.T) {
	t.Parallel()

	moved, err := MoveCheckedAt([]byte(headerDocument), headerFrom, headerTo)
	if err != nil {
		t.Fatal(err)
	}
	for name, after := range map[string]string{
		"a body line":     strings.Replace(string(moved), "# The queue", "# The queue, revised", 1),
		"a header line":   strings.Replace(string(moved), "kind: design", "kind: decision", 1),
		"a line added":    string(moved) + "One more line.\n",
		"another commit":  strings.Replace(headerDocument, "checked_at: "+headerFrom+"\nrev", "checked_at: 3333333333333333333333333333333333333333\nrev", 1),
		"nothing changed": headerDocument,
	} {
		if err := OnlyHeaderEdited([]byte(headerDocument), []byte(after), HeaderEdit{From: headerFrom, To: headerTo}); err == nil {
			t.Errorf("%s: not refused", name)
		}
	}
}

var placedDocument = "---\nid: queue\nkind: design\ncovers:\n    - internal/queue\nchecked_at: " + headerFrom + "\nstatus: active\n---\n# The queue\n\nPart of: overview\n\nIt orders by age.\n"

// The landing's edit writes built under checked_at and rewrites the Part of
// line under the title, beside moving checked_at, and changes no other byte.
func TestEditingAHeaderWritesBuiltAndThePartOfLineAndNothingElse(t *testing.T) {
	t.Parallel()

	edit := HeaderEdit{From: headerFrom, To: headerTo, Built: "partly built", PartOf: []string{"overview", "queue-part"}, RewritePartOf: true}
	edited, err := EditHeader([]byte(placedDocument), edit)
	if err != nil {
		t.Fatal(err)
	}
	want := "---\nid: queue\nkind: design\ncovers:\n    - internal/queue\nchecked_at: " + headerTo + "\nbuilt: partly built\nstatus: active\n---\n# The queue\n\nPart of: overview > queue-part\n\nIt orders by age.\n"
	if string(edited) != want {
		t.Fatalf("edited =\n%s\nwant\n%s", edited, want)
	}
	if err := OnlyHeaderEdited([]byte(placedDocument), edited, edit); err != nil {
		t.Fatalf("the edit alone was refused: %v", err)
	}

	// built alone, with checked_at left where it is.
	builtOnly, err := EditHeader([]byte(placedDocument), HeaderEdit{From: headerFrom, To: headerFrom, Built: "built"})
	if err != nil || string(builtOnly) != strings.Replace(placedDocument, "status: active", "built: built\nstatus: active", 1) {
		t.Fatalf("built alone = %q, %v", builtOnly, err)
	}
	// A Part of line removed where the document has no parent.
	removed, err := EditHeader([]byte(placedDocument), HeaderEdit{From: headerFrom, To: headerFrom, RewritePartOf: true})
	if err != nil || strings.Contains(string(removed), "Part of") || !strings.Contains(string(removed), "# The queue\n\nIt orders by age.\n") {
		t.Fatalf("removed = %q, %v", removed, err)
	}
}

// The landing writes built only into a header that has none: a header that
// records built refuses the edit, and a change to a built line already there
// is refused whatever else the landing does.
func TestABuiltLineAlreadyPresentIsNeverChanged(t *testing.T) {
	t.Parallel()

	built := strings.Replace(placedDocument, "status: active", "built: proposed\nstatus: active", 1)
	if _, err := EditHeader([]byte(built), HeaderEdit{From: headerFrom, To: headerFrom, Built: "built"}); err == nil {
		t.Fatal("built was written over a value the header already records")
	}
	move := HeaderEdit{From: headerFrom, To: headerTo}
	moved, err := EditHeader([]byte(built), move)
	if err != nil {
		t.Fatal(err)
	}
	for name, after := range map[string]string{
		"built changed":       strings.Replace(string(moved), "built: proposed", "built: built", 1),
		"built removed":       strings.Replace(string(moved), "built: proposed\n", "", 1),
		"Part of rewritten":   strings.Replace(string(moved), "Part of: overview", "Part of: other", 1),
		"built not asked for": strings.Replace(string(moved), "status: active", "built: built\nstatus: active", 1),
	} {
		if err := OnlyHeaderEdited([]byte(built), []byte(after), move); err == nil {
			t.Errorf("%s: not refused", name)
		}
	}
}

// A Part of line is stale where it names another chain, where the document
// has no parent, or where it is missing for a document that has one.
func TestAPartOfLineIsStaleWhereItNoLongerMatchesTheChain(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		content string
		chain   []string
		stale   bool
	}{
		"matches":            {placedDocument, []string{"overview"}, false},
		"another chain":      {placedDocument, []string{"overview", "queue-part"}, true},
		"no parent":          {placedDocument, nil, true},
		"missing":            {headerDocument, []string{"overview"}, true},
		"none and no parent": {headerDocument, nil, false},
	} {
		stale, err := PartOfStale([]byte(test.content), test.chain)
		if err != nil || stale != test.stale {
			t.Errorf("%s: stale = %v, %v, want %v", name, stale, err, test.stale)
		}
	}
}
