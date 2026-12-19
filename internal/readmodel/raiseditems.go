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
	// Ahead is the ids of the admitted items it stands ahead of now, up to the
	// first twenty, and AheadCount counts all of them. The line says only the
	// count, because a list of twenty items is no longer one line.
	Ahead      []string `json:"ahead,omitempty"`
	AheadCount int      `json:"ahead_count"`
	// LastWord is when he last said anything about the item or acted on it,
	// as its record holds it (backlog.RaisedItem.LastWord), and Silent how long
	// before this reading that was.
	LastWord *time.Time    `json:"last_word,omitempty"`
	Silent   time.Duration `json:"silent,omitempty"`
	// Says is the item's whole line: the item in the operator's form
	// (WorkItemTitles.Name), and every time in local time with its zone named.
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
	return RaisedItemsOf(backlog.Raised(items), NewWorkItemTitles(items), now)
}

// RaisedItemsOf is the section over items backlog.Raised read, each named as
// names names it.
func RaisedItemsOf(raised []backlog.RaisedItem, names *WorkItemTitles, now time.Time) RaisedItems {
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
		line.Says = line.says(names, now)
		section.Items = append(section.Items, line)
	}
	return section
}

// says is the item's one line.
func (r RaisedItem) says(names *WorkItemTitles, now time.Time) string {
	var line strings.Builder
	named := names.Name(r.WorkItemID)
	if names == nil {
		named = fmt.Sprintf("(P%d) %s (%s)", r.Priority, r.Title, r.WorkItemID)
	}
	line.WriteString(named)
	if status := statusSaid(r.Status); status != "" {
		line.WriteString(", " + status)
	}
	if r.RaisedAt == nil {
		fmt.Fprintf(&line, "; it carries the %s label but no note saying when he raised it or in what words could be read", domain.RaisedByOperatorLabel)
	} else {
		fmt.Fprintf(&line, "; raised by him at %s, saying \"%s\"", localMoment(*r.RaisedAt), r.Words)
	}
	if r.AheadCount == 0 {
		line.WriteString("; it stands ahead of nothing waiting in the queue now")
	} else {
		fmt.Fprintf(&line, "; it stands ahead of %s waiting in the queue now", count(r.AheadCount, "item"))
	}
	if r.LastWord != nil {
		line.WriteString("; his last word on it was " + agoSaid(now.Sub(*r.LastWord)))
	}
	return line.String()
}

// statusSaid is a raised item's tracker status in ordinary words, and nothing
// for work waiting in the queue, which is what a raised item ordinarily is.
func statusSaid(status string) string {
	switch status {
	case "open":
		return ""
	case "in_progress":
		return "being worked on"
	case "blocked":
		return "blocked"
	}
	return fmt.Sprintf("in a state the harness has no words for (%q)", status)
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
