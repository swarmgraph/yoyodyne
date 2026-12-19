package readmodel

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// The standing carries one line for every item the operator raised, whether
// or not any review is running, read from the label and its note: its title,
// when he raised it in local time with the zone named, his words, what it
// stands ahead of now, and how long since his last word on it. `yoyo status`
// prints it under the four lines, and the JSON the dashboard reads carries the
// same line.
func TestTheStandingListsEveryItemTheOperatorRaisedWithHisWords(t *testing.T) {
	t.Parallel()

	raisedAt := moment.Add(-9*24*time.Hour - 3*time.Hour)
	note := domain.OperatorRaising{Words: "speed up the MCP\n pieces", Conversation: "chat-91", AfterTurn: 5464, At: raisedAt, Above: []string{"yoyodyne-old"}}
	label := []string{domain.RaisedByOperatorLabel}
	created := moment.Add(-30 * 24 * time.Hour)
	open := []beads.WorkItem{
		{ID: "yoyodyne-raised", Title: "MCP calls\nthrough the harness", Status: "open", Priority: 1, CreatedAt: created, Labels: label, Notes: "Goal served: x\n\n" + note.Render(time.UTC)},
		{ID: "yoyodyne-behind", Title: "Behind", Status: "open", Priority: 2, CreatedAt: created},
		{ID: "yoyodyne-ahead", Title: "Ahead", Status: "open", Priority: 0, CreatedAt: created},
	}
	claimed := []beads.WorkItem{{ID: "yoyodyne-carried", Title: "Carried", Status: "in_progress", Priority: 3, CreatedAt: created, Labels: label}}
	sources := quietSources()
	sources.Tracker = statusTracker{fakeTracker{byStatus: map[string][]beads.WorkItem{"open": open, "in_progress": claimed}, ready: open}}

	standing := ReadStanding(context.Background(), sources)
	section := standing.RaisedItems
	if section.Problem != "" || len(section.Items) != 2 {
		t.Fatalf("raised items = %+v, want the two labelled items and no problem", section)
	}
	raised := section.Items[0]
	if raised.WorkItemID != "yoyodyne-raised" || raised.Words != "speed up the MCP pieces" || raised.AfterTurn != 5464 || raised.AheadCount != 1 || raised.Ahead[0] != "yoyodyne-behind" {
		t.Fatalf("first = %+v, want the raised item with his words, his turn, and the one item behind it now", raised)
	}
	if raised.LastWord == nil || !raised.LastWord.Equal(raisedAt) || raised.Silent != moment.Sub(raisedAt) {
		t.Fatalf("last word = %v, silent %v; want his words' time and the time since", raised.LastWord, raised.Silent)
	}
	wantMoment := raisedAt.Local().Format("2006-01-02 15:04 MST")
	for _, want := range []string{
		"(P1, raised-by-operator) MCP calls through the harness (yoyodyne-raised); raised by him at",
		"raised by him at " + wantMoment,
		`saying "speed up the MCP pieces"`,
		"it stands ahead of 1 item waiting in the queue now",
		"his last word on it was 9 days ago",
	} {
		if !strings.Contains(raised.Says, want) {
			t.Errorf("line = %q, want %q", raised.Says, want)
		}
	}
	if carried := section.Items[1]; !strings.HasPrefix(carried.Says, "(P3, raised-by-operator) Carried (yoyodyne-carried), being worked on; it carries the raised-by-operator label but no note") ||
		!strings.Contains(carried.Says, "it stands ahead of nothing waiting in the queue now") || strings.Contains(carried.Says, "in_progress") || carried.LastWord != nil {
		t.Fatalf("carried = %+v, want it listed saying its note could not be read and that it is ahead of nothing", carried)
	}

	rendered := standing.RenderRaisedItems()
	if !strings.HasPrefix(rendered, "Items the operator raised on purpose (2), left where he put them:\n  (P1, raised-by-operator) MCP calls") {
		t.Fatalf("rendered = %q, want the heading and one line per item", rendered)
	}
	if strings.Count(rendered, "\n") != 3 {
		t.Fatalf("rendered = %q, want the heading and exactly one line for each item", rendered)
	}
	encoded, err := json.Marshal(standing)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"raised_items":{"items":[{"work_item_id":"yoyodyne-raised"`) {
		t.Fatalf("the standing's JSON does not carry the raised items for the dashboard: %s", encoded)
	}
}

// With nothing raised the section says nothing; a tracker that cannot be read
// is said as that rather than as nothing raised.
func TestTheRaisedSectionIsQuietWithNothingRaisedAndSaysWhenItCouldNotRead(t *testing.T) {
	t.Parallel()

	sources := quietSources()
	sources.Tracker = statusTracker{fakeTracker{byStatus: map[string][]beads.WorkItem{"open": {{ID: "plain", Status: "open"}}}}}
	if rendered := ReadStanding(context.Background(), sources).RenderRaisedItems(); rendered != "" {
		t.Fatalf("rendered = %q, want nothing with no item raised", rendered)
	}

	section := ReadRaisedItems(context.Background(), Sources{Tracker: statusTracker{fakeTracker{fail: errors.New("bd timed out")}}}, moment)
	if !strings.Contains(section.Problem, "the items the operator raised could not be read") || !strings.Contains(section.Problem, "bd timed out") {
		t.Fatalf("problem = %q, want the failed read said", section.Problem)
	}
	rendered := Standing{RaisedItems: section}.RenderRaisedItems()
	if !strings.Contains(rendered, "(0)") || !strings.Contains(rendered, partialRead+"the items the operator raised could not be read") {
		t.Fatalf("rendered = %q, want the failed read said under the heading", rendered)
	}
}
