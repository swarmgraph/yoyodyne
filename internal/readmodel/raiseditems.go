package readmodel

// Items the operator raised on purpose, as `yoyo status` and the dashboard
// carry them (docs/designs/unmet-goal-review.md, section 6, "Kept visible").
//
// The section stands whether or not a review of unmet goals is running: one
// line for every unfinished item carrying the raised-by-operator label, giving
// its title, when he raised it, his words, what it stands ahead of now, and how
// long since his last word on it. It is read from the label and the note in its
// fixed form through backlog.Raised, which the daily review reads too, and keeps
// no list of its own. Like the operator's interventions it is information
// rather than attention: a raised item waits on nobody.

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backlog"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// maxRaisedAheadNamed is how many of the items a raised item stands ahead of
// its line names; the rest are counted.
const maxRaisedAheadNamed = 5

// RaisedItems is every unfinished item the operator raised on purpose, in the
// backlog's order, and Problem says why the tracker could not be read.
type RaisedItems struct {
	Items   []RaisedItem `json:"items"`
	Problem string       `json:"problem,omitempty"`
}

// RaisedItem is one raised item, with its line in the words every surface
// shows it in.
type RaisedItem struct {
	WorkItemID string `json:"work_item_id"`
	Title      string `json:"title"`
	Status     string `json:"status"`
	Priority   int    `json:"priority"`
	// RaisedAt is when he said the words the latest note quotes, and nil where
	// no note in the fixed form could be read.
	RaisedAt     *time.Time `json:"raised_at,omitempty"`
	Words        string     `json:"words,omitempty"`
	Conversation string     `json:"conversation,omitempty"`
	AfterTurn    int        `json:"after_turn,omitempty"`
	// Ahead names the admitted items it stands ahead of now, up to the first
	// twenty, and AheadCount counts all of them.
	Ahead      []string `json:"ahead,omitempty"`
	AheadCount int      `json:"ahead_count"`
	// LastWord is when he last said anything about the item or acted on it,
	// as its record holds it (backlog.RaisedItem.LastWord), and Silent how long
	// before this reading that was.
	LastWord *time.Time    `json:"last_word,omitempty"`
	Silent   time.Duration `json:"silent,omitempty"`
	// Says is the item's whole line, with every time in local time with its
	// zone named.
	Says string `json:"says"`
}

// ReadRaisedItems reads the admitted and the claimed work and returns every
// item among it carrying the raised-by-operator label, from the same status listings the queue and its coverage are read
// from.
func ReadRaisedItems(ctx context.Context, sources Sources, now time.Time) RaisedItems {
	// Nothing wired to read the work items says nothing here: the four lines
	// already say the queue could not be read.
	if sources.Tracker == nil {
		return RaisedItems{}
	}
	var items []beads.WorkItem
	for _, status := range append(backlog.AdmittedStatuses(), backlog.StatusClaimed) {
		listed, err := sources.list(ctx, status)
		if err != nil {
			return RaisedItems{Problem: fmt.Sprintf("the items the operator raised could not be read: %v", err)}
		}
		items = append(items, listed...)
	}
	return RaisedItemsOf(backlog.Raised(items), now)
}

// RaisedItemsOf is the section over items backlog.Raised read.
func RaisedItemsOf(raised []backlog.RaisedItem, now time.Time) RaisedItems {
	section := RaisedItems{Items: make([]RaisedItem, 0, len(raised))}
	for _, item := range raised {
		line := RaisedItem{
			WorkItemID: item.ID,
			Title:      oneLineText(item.Title),
			Status:     strings.TrimSpace(item.Status),
			Priority:   item.Priority,
			Ahead:      append([]string(nil), item.Ahead...),
			AheadCount: item.AheadCount(),
		}
		if item.NoteRead {
			at := item.Raising.At
			line.RaisedAt = &at
			line.Words = item.Raising.Words
			line.Conversation = item.Raising.Conversation
			line.AfterTurn = item.Raising.AfterTurn
		}
		if last := item.LastWord(); !last.IsZero() {
			line.LastWord = &last
			line.Silent = max(now.Sub(last), 0)
		}
		line.Says = line.says(now)
		section.Items = append(section.Items, line)
	}
	return section
}

// says is the item's one line.
func (r RaisedItem) says(now time.Time) string {
	var line strings.Builder
	fmt.Fprintf(&line, "%s (P%d, %s)", r.WorkItemID, r.Priority, r.Status)
	if r.Title != "" {
		line.WriteString(" " + r.Title)
	}
	if r.RaisedAt == nil {
		fmt.Fprintf(&line, "; it carries the %s label but no note saying when he raised it or in what words could be read", domain.RaisedByOperatorLabel)
	} else {
		fmt.Fprintf(&line, "; raised by him at %s, saying \"%s\"", localMoment(*r.RaisedAt), r.Words)
	}
	switch {
	case r.AheadCount == 0:
		line.WriteString("; ahead of nothing in the queue now")
	default:
		named := r.Ahead
		if len(named) > maxRaisedAheadNamed {
			named = named[:maxRaisedAheadNamed]
		}
		fmt.Fprintf(&line, "; ahead of %s now: %s", count(r.AheadCount, "item"), strings.Join(named, ", "))
		if more := r.AheadCount - len(named); more > 0 {
			fmt.Fprintf(&line, " and %d more", more)
		}
	}
	if r.LastWord != nil {
		line.WriteString("; his last word on it was " + agoSaid(now.Sub(*r.LastWord)))
	}
	return line.String()
}

// oneLineText folds text onto one line.
func oneLineText(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

// RenderRaisedItems is the section `yoyo status` prints under the four lines,
// only where an item carries the label or the work items could not be read.
func (s Standing) RenderRaisedItems() string {
	section := s.RaisedItems
	if len(section.Items) == 0 && section.Problem == "" {
		return ""
	}
	var rendered strings.Builder
	fmt.Fprintf(&rendered, "Items the operator raised on purpose (%d), left where he put them:\n", len(section.Items))
	for _, item := range section.Items {
		rendered.WriteString("  " + item.Says + "\n")
	}
	if section.Problem != "" {
		rendered.WriteString(partialRead + section.Problem + "\n")
	}
	return rendered.String()
}
