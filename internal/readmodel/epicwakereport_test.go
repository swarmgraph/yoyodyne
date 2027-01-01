package readmodel

import (
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicwake"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/report"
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

// A piece no role decided is the Lead Product Manager's step: it starts her pass
// once, names the piece by title and identifier and the report that asked about it,
// and ends with her decision, in or out.
func TestAPieceNoRoleDecidedStartsTheLeadProductManagersPassUntilSheDecides(t *testing.T) {
	t.Parallel()
	for _, answer := range []epicprogress.Answer{epicprogress.AnswerInside, epicprogress.AnswerOutside} {
		b := newStateBench(t)
		b.entry.Pieces = []epicprogress.Piece{{WorkItemID: statePiece, From: stateOne, Judgment: "review-1", At: hours(1),
			Outcome: &epicprogress.Outcome{At: hours(1), Answer: epicprogress.AnswerOutside, Why: "it adds a page"}, Question: askingReport}}

		event := b.eventFor("decides it in or out with the `epic-piece` action")
		if event.Role != domain.RoleProductManager || event.Report != askingReport || !strings.Contains(event.Says, "Title "+statePiece+" ("+statePiece+")") {
			t.Errorf("event = %+v, want the Lead Product Manager's, naming the piece and giving %s", event, askingReport)
		}
		b.set(statePiece, func(item *beads.WorkItem) { item.Description = "rewritten before she decided" })
		if again := b.eventFor("decides it in or out"); again.Key != event.Key {
			t.Errorf("a rewrite starts her pass again: %q then %q", event.Key, again.Key)
		}

		b.entry.Pieces[0].Outcome = &epicprogress.Outcome{At: hours(2), Answer: answer, Why: "decided", Role: domain.RoleProductManager, Session: "conversation chat-1, turn 2"}
		b.entry.Pieces[0].Digest, b.entry.Pieces[0].Question = epicprogress.TextDigest(b.items[statePiece]), ""
		if answer == epicprogress.AnswerInside {
			b.join(statePiece, stateOne, hours(2))
		}
		events, standing := b.events()
		for _, event := range events {
			if event.Role == domain.RoleProductManager && strings.Contains(event.Says, "epic-piece") {
				t.Errorf("decided %s, her pass is still started for %+v (waits %+v)", answer, event, standing.Waits)
			}
		}
	}
}

// What a question once asked the operator about a piece is hers now, so nothing
// about it is listed as his, nor is her own handling that named him.
func TestAQuestionAboutOnePieceIsTheOperatorsNoMore(t *testing.T) {
	t.Parallel()
	found := epicprogress.Piece{WorkItemID: stateOther, From: epicprogress.FromFinding("report-3f2ac1904e6b48d0b5e7c2a10d9f4a77"), Finding: "report-3f2ac1904e6b48d0b5e7c2a10d9f4a77", Judgment: "review-2", At: hours(1), WithSource: true, Question: "report-0000000000000000000000000000000a",
		Outcome: &epicprogress.Outcome{At: hours(1), Answer: epicprogress.AnswerOutside, Why: "it adds a page", Session: "s"}}
	split := epicprogress.Piece{WorkItemID: statePiece, From: stateOne, Judgment: "review-1", At: hours(1), Question: askingReport,
		Outcome:  &epicprogress.Outcome{At: hours(1), Answer: epicprogress.AnswerOutside, Why: "it adds a page", Session: "s"},
		Answered: &epicprogress.ScopeAnswer{At: hours(2), Operator: ownership.OperatorOwnHold, Says: "needed", Asked: &epicprogress.OperatorQuestion{Report: "report-0000000000000000000000000000000b", At: hours(2)}}}
	b := newStateBench(t)
	b.entry.Pieces = []epicprogress.Piece{found, split}
	standing := b.standing()
	for _, waiting := range standing.NeedsHuman {
		if waiting.WorkItemID == statePiece || waiting.WorkItemID == stateOther {
			t.Errorf("the operator is still asked: %+v", waiting)
		}
	}
	for _, id := range []string{statePiece, stateOther} {
		b.eventFor("Title " + id + " (" + id + "), made from")
	}
	if moved := standing.Epics.view.LeadDecidesNow(); moved["report-0000000000000000000000000000000b"] != statePiece || moved["report-0000000000000000000000000000000a"] != stateOther || len(moved) != 2 {
		t.Errorf("the questions that moved to her are %v", moved)
	}

	scope := report.Report{ID: askingReport, Role: report.HarnessReporter, RunID: report.ScopeQuestionRun + "review-1", WorkItemID: statePiece}
	handling := report.Handling{ReportID: askingReport, Role: domain.RoleProductManager, RunID: "turn-1", Reason: "needed", NeedsOperator: true, OperatorReason: ownership.OperatorOwnHold, RecordedAt: hours(2)}
	if actions := reportFindings([]report.Report{scope}, []report.Handling{handling}, StepRecheck{Now: hours(3)}); len(actions) != 0 {
		t.Errorf("her handling still names the operator: %+v", actions)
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
