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
	if err := OnlyCheckedAtMoved([]byte(headerDocument), moved, headerFrom, headerTo); err != nil {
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
		if err := OnlyCheckedAtMoved([]byte(headerDocument), []byte(after), headerFrom, headerTo); err == nil {
			t.Errorf("%s: not refused", name)
		}
	}
}
