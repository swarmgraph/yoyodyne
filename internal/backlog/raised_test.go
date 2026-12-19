package backlog

import (
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// Every unfinished item carrying the label is read, in the backlog's order,
// with his words from the latest note in the fixed form and what it stands
// ahead of among the admitted work now; an item a run is carrying is still
// raised, and a closed one is not.
func TestRaisedReadsTheLabelAndItsNoteAndWhatTheItemStandsAheadOfNow(t *testing.T) {
	t.Parallel()

	raisedAt := time.Date(2026, 11, 10, 15, 57, 0, 0, time.UTC)
	first := domain.OperatorRaising{Words: "first words", Conversation: "chat-1", AfterTurn: 3, At: raisedAt.Add(-48 * time.Hour), Above: []string{"stale"}}
	ended := domain.OperatorRaising{Ended: true, Words: "never mind", Conversation: "chat-1", AfterTurn: 4, At: raisedAt.Add(-24 * time.Hour)}
	latest := domain.OperatorRaising{Words: "speed up the MCP pieces", Conversation: "chat-1", AfterTurn: 9, At: raisedAt, Above: []string{"stale"}}
	notes := first.Render(time.UTC) + "\n\n" + ended.Render(time.UTC) + "\n\nsomething else\n\n" + latest.Render(time.UTC)
	label := []string{domain.RaisedByOperatorLabel}
	created := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	items := []beads.WorkItem{
		{ID: "low", Status: "open", Priority: 3, CreatedAt: created},
		{ID: "raised", Title: "MCP calls", Status: "open", Priority: 1, CreatedAt: created.Add(time.Hour), Labels: label, Notes: notes},
		{ID: "higher", Status: "open", Priority: 0, CreatedAt: created},
		{ID: "blocked-low", Status: "blocked", Priority: 2, CreatedAt: created},
		{ID: "claimed", Status: "in_progress", Priority: 2, CreatedAt: created, Labels: label},
		{ID: "claimed-plain", Status: "in_progress", Priority: 4, CreatedAt: created},
		{ID: "gone", Status: "closed", Priority: 0, CreatedAt: created, Labels: label, Notes: latest.Render(time.UTC)},
	}

	raised := Raised(items)
	if len(raised) != 2 || raised[0].ID != "raised" || raised[1].ID != "claimed" {
		t.Fatalf("raised = %+v, want the open raised item then the claimed one, in the order, and not the closed one", raised)
	}
	got := raised[0]
	if !got.NoteRead || got.Raising.Words != "speed up the MCP pieces" || !got.Raising.At.Equal(raisedAt) || got.Raising.AfterTurn != 9 {
		t.Fatalf("raising = %+v, want the latest note's words, turn and time", got)
	}
	if !got.LastWord().Equal(raisedAt) {
		t.Fatalf("last word = %v, want the time of his latest words, %v", got.LastWord(), raisedAt)
	}
	if want := []string{"blocked-low", "low"}; len(got.Ahead) != 2 || got.Ahead[0] != want[0] || got.Ahead[1] != want[1] || got.AheadCount() != 2 {
		t.Fatalf("ahead = %v (%d), want %v: the admitted items behind it now, not the claimed ones nor what the note says", got.Ahead, got.AheadCount(), want)
	}
	if claimed := raised[1]; claimed.NoteRead || !claimed.LastWord().IsZero() || claimed.AheadCount() != 1 || claimed.Ahead[0] != "low" {
		t.Fatalf("claimed = %+v, want it listed with no note read, ahead of the one admitted item of lower priority", claimed)
	}
}

// What an item stands ahead of is counted past the names a note may carry.
func TestRaisedCountsWhatItIsAheadOfPastTheNamedOnes(t *testing.T) {
	t.Parallel()

	items := []beads.WorkItem{{ID: "raised", Status: "open", Priority: 0, Labels: []string{domain.RaisedByOperatorLabel}}}
	for index := range domain.MaxRaisedAboveListed + 3 {
		items = append(items, beads.WorkItem{ID: "behind-" + string(rune('a'+index)), Status: "open", Priority: 2})
	}
	raised := Raised(items)
	if len(raised) != 1 || len(raised[0].Ahead) != domain.MaxRaisedAboveListed || raised[0].AheadMore != 3 || raised[0].AheadCount() != domain.MaxRaisedAboveListed+3 {
		t.Fatalf("raised = %+v, want %d named and 3 more", raised, domain.MaxRaisedAboveListed)
	}
}
