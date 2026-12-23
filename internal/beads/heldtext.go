package beads

// An item's long text, held undecoded until somebody reads it.
//
// The saved tracker reading every status reading shares holds every closed item
// the tracker has, and their descriptions, designs, acceptance criteria and
// notes are most of its bytes; almost nothing in a status reading reads them.
// So a reading taken from the saved summary of it (internal/runstate,
// savedtrackerreading.go) carries closed items with those five fields empty and
// Held set, and the text is decoded only for the items a reader asks for
// (docs/decisions/kept-run-records-are-bounded-by-work-in-flight.md, rules 10
// and 11).
//
// WithText is that asking. A reader of an item's long text reads it from the
// item WithText returns; on an item whose text is already in its fields, which
// is every item the tracker itself answered and every item a reading decoded
// from its JSON, it returns the item as it is.

// LongText is the five fields of an item WithText fills: what a summary holds
// undecoded.
type LongText struct {
	Description        string
	Design             string
	AcceptanceCriteria string
	Notes              string
	FramedNotes        string
}

// HeldText is an item's long text, decoded when LongText is called. The same
// text is returned however often it is called.
type HeldText interface {
	LongText() LongText
}

// WithText is the item with its long text in its fields and nothing held.
func (w WorkItem) WithText() WorkItem {
	if w.Held == nil {
		return w
	}
	text := w.Held.LongText()
	w.Description, w.Design, w.AcceptanceCriteria = text.Description, text.Design, text.AcceptanceCriteria
	w.Notes, w.FramedNotes = text.Notes, text.FramedNotes
	w.Held = nil
	return w
}
