package readmodel

import (
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicwake"
)

const askingReport = "report-0123456789abcdef0123456789abcdef"

// eventFor is the one event the bench's epic owes whose words contain says.
func (b *stateBench) eventFor(says string) epicwake.Event {
	b.t.Helper()
	events, standing := b.events()
	var found []epicwake.Event
	for _, event := range events {
		if strings.Contains(event.Says, says) {
			found = append(found, event)
		}
	}
	if len(found) != 1 {
		b.t.Fatalf("events saying %q = %+v, want one (waits %+v)", says, found, standing.Waits)
	}
	return found[0]
}

// An item outside the epic that could block a member waits on the Lead Product
// Manager's answer to a report. Its event names that report whole and gives it,
// so the pass it wakes is handed the report, however long the items' titles are.
func TestAnOutsideBlockerEventGivesTheReportItWaitsOnWhateverTheTitles(t *testing.T) {
	t.Parallel()
	b := newStateBench(t)
	long := strings.Repeat("a very long work item title ", 200)
	for _, id := range []string{stateTwo, stateOther} {
		b.set(id, func(item *beads.WorkItem) { item.Title = long })
	}
	b.set(stateTwo, func(item *beads.WorkItem) {
		item.Dependencies = []beads.Dependency{{ID: stateOther, Type: beads.BlocksDependency}}
	})
	b.entry.Blockers = []epicprogress.Blocker{{WorkItemID: stateOther, Member: stateTwo, Link: stateTwo + " waits on it", Report: askingReport, At: hours(1)}}

	event := b.eventFor("is open outside the epic")
	if event.Report != askingReport {
		t.Errorf("event.Report = %q, want %q so the pass is handed it", event.Report, askingReport)
	}
	for _, want := range []string{"answer to report " + askingReport + ";", "(" + stateOther + ")", "(" + stateTwo + ")", "`yoyo epic add " + stateEpic + " " + stateOther + "` adds it"} {
		if !strings.Contains(event.Says, want) {
			t.Errorf("event says %q, want it to say %q", event.Says, want)
		}
	}
	if len(event.Says) > epicwake.MaxSaysBytes {
		t.Errorf("event says %d bytes, more than the %d a pass is given", len(event.Says), epicwake.MaxSaysBytes)
	}
}

// A piece judged outside the epic is a question about scope the Lead Product
// Manager answers by handling the report that asks it: the event names that
// report and gives it.
func TestAScopeQuestionEventGivesTheReportThatAsksIt(t *testing.T) {
	t.Parallel()
	b := newStateBench(t)
	b.entry.Pieces = []epicprogress.Piece{{WorkItemID: statePiece, From: stateOne, Judgment: "review-1", At: hours(1),
		Outcome: &epicprogress.Outcome{At: hours(1), Answer: epicprogress.AnswerOutside, Why: "it adds a page"}, Question: askingReport}}

	event := b.eventFor("is a question about scope")
	if event.Report != askingReport || !strings.Contains(event.Says, "report "+askingReport+" asks it") {
		t.Errorf("event = %+v, want it to name and give %s", event, askingReport)
	}
}

// Where an event's words are too long, its titles are shortened first, and its
// identifiers and the rest of what it says are left whole.
func TestFitTitlesShortensTitlesAndKeepsIdentifiers(t *testing.T) {
	t.Parallel()
	first, second := strings.Repeat("first title ", 30), strings.Repeat("second title ", 30)
	first, second = strings.TrimSpace(first), strings.TrimSpace(second)
	says := first + " (item-1) could block " + second + " (item-2), so it waits on the answer to report " + askingReport + "; `yoyo epic add epic-1 item-1` adds it"
	titled := []titledItem{{id: "item-1", title: first}, {id: "item-2", title: second}}
	limit := len(says) - 400

	fitted := fitTitles(says, titled, limit)
	if len(fitted) > limit {
		t.Fatalf("fitted is %d bytes, want at most %d: %q", len(fitted), limit, fitted)
	}
	for _, want := range []string{"(item-1) could block ", "(item-2), so it waits on the answer to report " + askingReport + "; `yoyo epic add epic-1 item-1` adds it", "first title", "second title"} {
		if !strings.Contains(fitted, want) {
			t.Errorf("fitted %q, want it to keep %q", fitted, want)
		}
	}
	if fitted := fitTitles(says, titled, len(says)); fitted != says {
		t.Errorf("a line that fits was changed: %q", fitted)
	}
	// Titles are not cut below their floor; what is still too long is left for
	// the pass's own cut, which says where the rest is.
	if fitted := fitTitles(says, titled, 10); !strings.Contains(fitted, askingReport) || len(fitted) < 2*minFittedTitleBytes {
		t.Errorf("fitted to an impossible bound = %q, want the floor kept and the identifiers whole", fitted)
	}
}
