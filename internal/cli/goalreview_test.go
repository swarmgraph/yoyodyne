package cli

import (
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/goal"
	"github.com/mason-bryant/yoyodyne/internal/goalreview"
)

// The review reads the goals in force and each item with the goal its
// attribution resolves to, by the goal's identifier.
func TestGoalReviewReadingResolvesEachItemsGoal(t *testing.T) {
	t.Parallel()

	goals := goal.Set{Goals: []goal.Goal{
		{Identity: "nearly-autonomous", Statement: "Run development nearly autonomously.", InForce: true},
		{Identity: "retired", Statement: "Something no longer intended.", InForce: false},
	}}
	items := []beads.WorkItem{
		{ID: "yoyodyne-1", Status: "open", Priority: 1, Notes: "Goal served: [nearly-autonomous] Run development nearly autonomously."},
		{ID: "yoyodyne-2", Status: "open", Labels: []string{"raised-by-operator"}},
	}
	reading := goalReviewReading(goals, items)
	const reference = "[nearly-autonomous] Run development nearly autonomously."
	if len(reading.Goals) != 1 || reading.Goals[0].Reference != reference {
		t.Fatalf("goals = %+v, want the one goal in force", reading.Goals)
	}
	if len(reading.Items) != 2 || reading.Items[0].Serves != reference || reading.Items[1].Serves != "" {
		t.Fatalf("items = %+v, want the first serving the goal and the second serving none", reading.Items)
	}
	if len(reading.Items[1].Labels) != 1 {
		t.Errorf("labels = %v, want the item's label carried", reading.Items[1].Labels)
	}
	if reading.Items[0].Raising != nil {
		t.Errorf("raising = %+v on an item nobody raised, want none", reading.Items[0].Raising)
	}
	if raising := reading.Items[1].Raising; raising == nil || raising.NoteRead || raising.Ahead != 1 || raising.Name != "(P0, raised-by-operator) no title recorded (yoyodyne-2)" {
		t.Errorf("raising = %+v, want the raised item named in the operator's form, ahead of one item, with no note read", raising)
	}
}

// A raised item's note in the fixed form reaches the review: his words and
// when, as backlog.Raised reads them for status and the dashboard too.
func TestGoalReviewReadingCarriesTheOperatorsRaising(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 11, 10, 15, 57, 0, 0, time.UTC)
	note := domain.OperatorRaising{Words: "speed up the MCP pieces", Conversation: "chat-1", AfterTurn: 4, At: at}
	items := []beads.WorkItem{{ID: "yoyodyne-r", Title: "MCP calls", Status: "open", Priority: 1, Labels: []string{domain.RaisedByOperatorLabel}, Notes: note.Render(time.UTC)}}
	reading := goalReviewReading(goal.Set{}, items)
	raising := reading.Items[0].Raising
	if raising == nil || !raising.NoteRead || raising.Words != "speed up the MCP pieces" || !raising.At.Equal(at) || raising.Ahead != 0 ||
		raising.Name != "(P1, raised-by-operator) MCP calls (yoyodyne-r)" {
		t.Fatalf("raising = %+v, want his words and when, ahead of nothing, named in the operator's form", raising)
	}
}

// The review's report is one part of the message that wakes the Lead Product
// Manager, so it leaves most of that message's bound to the rest.
func TestAGoalReviewsReportFitsThePassMessageThatCarriesIt(t *testing.T) {
	t.Parallel()

	if goalreview.MaxReportBytes > chat.MaxPassMessageBytes/4 {
		t.Fatalf("a report may be %d bytes, over a quarter of the %d a pass message may be", goalreview.MaxReportBytes, chat.MaxPassMessageBytes)
	}
}
