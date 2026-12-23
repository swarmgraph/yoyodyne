package beads

import "testing"

type fixedText LongText

func (f fixedText) LongText() LongText { return LongText(f) }

// WithText puts a held item's long text in its fields and holds nothing after,
// and gives an item whose text is already in its fields back as it is.
func TestWithTextFillsHeldTextAndLeavesTheRestAlone(t *testing.T) {
	t.Parallel()
	held := WorkItem{ID: "yoyodyne-1", Title: "title", Held: fixedText{Description: "d", Design: "g", AcceptanceCriteria: "a", Notes: "n", FramedNotes: "f"}}
	got := held.WithText()
	if got.Held != nil || got.Description != "d" || got.Design != "g" || got.AcceptanceCriteria != "a" || got.Notes != "n" || got.FramedNotes != "f" || got.Title != "title" {
		t.Fatalf("WithText() = %+v", got)
	}
	whole := WorkItem{ID: "yoyodyne-2", Description: "already here"}
	if again := whole.WithText(); again.Description != "already here" || again.Held != nil {
		t.Fatalf("WithText() on a whole item = %+v", again)
	}
}
