package backlog

// Items the operator raised on purpose, as every view of them reads them
// (docs/designs/unmet-goal-review.md, section 6). The raised-by-operator label
// and the latest note in the fixed form domain.OperatorRaising renders are the
// only record; this reads them off the items the tracker holds and keeps no
// list of its own, so `yoyo status`, the dashboard, and the daily review all
// say the same thing because they all ask this.

import (
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// RaisedItem is one unfinished item carrying the raised-by-operator label.
type RaisedItem struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Status   string `json:"status"`
	Priority int    `json:"priority"`
	// Raising is the latest note in the fixed form on the item, and NoteRead
	// says whether one was found. An item carrying the label with no note that
	// reads back whole is still listed, saying the note could not be read,
	// rather than left out.
	Raising  domain.OperatorRaising `json:"raising"`
	NoteRead bool                   `json:"note_read"`
	// Ahead is the admitted items this one stands ahead of in the order now,
	// in that order, up to domain.MaxRaisedAboveListed, and AheadMore counts
	// the rest. It is read now rather than copied from the note, which says
	// what the item was raised above when he raised it.
	Ahead     []string `json:"ahead,omitempty"`
	AheadMore int      `json:"ahead_more,omitempty"`
}

// LastWord is when the operator last said anything about the item or acted on
// it, as the record holds it: the time of his words in the latest note in the
// fixed form. Recording a raising and ending one are the only acts of his the
// item's record carries, and the notes are append-only, so the latest note is
// his latest word. Zero where no note was read.
func (r RaisedItem) LastWord() time.Time {
	if !r.NoteRead {
		return time.Time{}
	}
	return r.Raising.At
}

// AheadCount is how many admitted items the raised item stands ahead of.
func (r RaisedItem) AheadCount() int { return len(r.Ahead) + r.AheadMore }

// Raised is every unfinished item carrying the raised-by-operator label among
// items, in the order the backlog puts them, each with what it stands ahead of
// among the admitted items in items. A caller hands in every item it read,
// admitted and claimed alike: an item a run is carrying is still raised, and
// stands ahead of whatever it stood ahead of when it was pulled.
func Raised(items []beads.WorkItem) []RaisedItem {
	var admitted, raised []beads.WorkItem
	for _, item := range items {
		switch item.Status {
		case statusOpen, statusBlocked:
			admitted = append(admitted, item)
		}
		if item.Status == "closed" || item.Status == "tombstone" || !domain.RaisedByOperator(item.Labels) {
			continue
		}
		raised = append(raised, item)
	}
	Sort(admitted)
	Sort(raised)
	read := make([]RaisedItem, 0, len(raised))
	for _, item := range raised {
		entry := RaisedItem{ID: item.ID, Title: item.Title, Status: item.Status, Priority: item.Priority}
		entry.Raising, entry.NoteRead = domain.LatestOperatorRaising(item.WithText().Notes)
		for _, other := range admitted {
			if other.ID == item.ID || !Before(item, other) {
				continue
			}
			if len(entry.Ahead) < domain.MaxRaisedAboveListed {
				entry.Ahead = append(entry.Ahead, other.ID)
			} else {
				entry.AheadMore++
			}
		}
		read = append(read, entry)
	}
	return read
}
