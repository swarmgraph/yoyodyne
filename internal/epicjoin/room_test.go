package epicjoin

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
)

// Pieces turned away because as many had joined as may, and judged once there is
// room: docs/decisions/how-many-pieces-may-join-an-epic.md.

// fill has as many pieces join the epic as may with its two members.
func (b *bench) fill() {
	b.t.Helper()
	for at := range epicprogress.LeastMayJoin {
		b.split(fmt.Sprintf("yoyodyne-ep.1.%d", at+1), member)
	}
	b.round()
	if joined := len(b.entry().Joined); joined != epicprogress.LeastMayJoin {
		b.t.Fatalf("%d pieces joined, want %d", joined, epicprogress.LeastMayJoin)
	}
	b.requests = nil
}

// members has the operator put in items until the epic has this many members.
func (b *bench) members(want int) {
	b.t.Helper()
	for at := len(b.recordEpic().Members); at < want; at++ {
		_, err := b.operator().Add(epic, fmt.Sprintf("yoyodyne-more.%d", at), b.now)
		b.must(err)
	}
}

func (b *bench) take(id string) {
	b.t.Helper()
	_, err := b.operator().Remove(epic, id, "not needed", b.now)
	b.must(err)
}

func TestPiecesTurnedAwayAreJudgedOldestFirstOnceThereIsRoom(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.fill()
	late := []string{"yoyodyne-ep.1.30", "yoyodyne-ep.1.29", "yoyodyne-ep.1.28"}
	for _, id := range late {
		b.now = b.now.Add(time.Minute)
		b.split(id, member)
		b.round()
		b.wants(id, epicprogress.AnswerLimit, false)
	}
	// The tracker lists the newest first, so the order is the records' own.
	slices.Reverse(b.items)
	b.members(6)
	b.round()
	if owed, err := b.joiner().Owed(context.Background()); err != nil || owed || len(b.requests) != 0 {
		t.Fatalf("with six members and no room, %d judgments were made and one is owed: %t, %v", len(b.requests), owed, err)
	}
	// Seven members make room for two of the three, and a piece made now waits
	// behind them.
	b.members(7)
	b.split("yoyodyne-ep.1.31", member)
	b.round()
	b.wants(late[0], epicprogress.AnswerInside, true)
	b.wants(late[1], epicprogress.AnswerInside, true)
	last := b.wants(late[2], epicprogress.AnswerLimit, false)
	b.wants("yoyodyne-ep.1.31", epicprogress.AnswerLimit, false)
	if len(b.requests) != 2 || !strings.Contains(b.requests[0].Prompt, late[0]) || len(last.Earlier) != 0 {
		t.Errorf("%d judgments were made, and the one left out is kept as %+v", len(b.requests), last)
	}
	judged, _ := b.entry().Asked(late[0])
	if len(judged.Earlier) != 1 || judged.Earlier[0].Judgment == judged.Judgment || judged.Earlier[0].Outcome.Answer != epicprogress.AnswerLimit {
		t.Errorf("it was not judged under a new reservation: %+v", judged)
	}
	b.round()
	if len(b.requests) != 2 {
		t.Errorf("a further round made %d more judgments", len(b.requests)-2)
	}
}

func TestAPieceTurnedAwayThatTheOperatorKeptOutIsNotJudgedAgain(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.fill()
	b.admit(finding)
	b.round()
	b.wants(finding, epicprogress.AnswerLimit, false)
	b.take(finding)
	b.members(8)
	b.round()
	if len(b.requests) != 0 || b.entry().Has(finding) || b.starts(finding) {
		t.Errorf("%d judgments were made of a finding he kept out", len(b.requests))
	}
}

func TestAPieceTurnedAwayWhoseMemberWasTakenOutIsNotJudgedAgain(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.fill()
	b.split("yoyodyne-ep.2.1", "yoyodyne-ep.2")
	b.round()
	b.take("yoyodyne-ep.2")
	b.members(8)
	b.round()
	b.wants("yoyodyne-ep.2.1", epicprogress.AnswerLimit, false)
	if len(b.requests) != 0 {
		t.Errorf("%d judgments were made", len(b.requests))
	}
}

// The operator's question about a finding turned away is answered by its joining,
// and stands with the new reason where it is judged outside. No second is filed.
func TestTheQuestionAboutAFindingTurnedAwayIsAnsweredByItsJoiningOrStands(t *testing.T) {
	t.Parallel()
	for _, answer := range []epicprogress.Answer{epicprogress.AnswerInside, epicprogress.AnswerOutside} {
		t.Run(string(answer), func(t *testing.T) {
			t.Parallel()
			b := newBench(t)
			b.fill()
			b.admit(finding)
			b.round()
			question := b.wants(finding, epicprogress.AnswerLimit, false).Question
			b.members(7)
			b.says(string(answer))
			b.round()
			b.round()
			inside := answer == epicprogress.AnswerInside
			judged := b.wants(finding, answer, inside)
			if _, answered := b.answeredByRereading()[question]; question == "" || answered != inside || judged.Reread.Question != question || judged.Reread.Answered != inside {
				t.Errorf("the question %s is answered: %t; kept as %+v", question, answered, judged.Reread)
			}
			if !inside && (judged.Question != question || !strings.Contains(judged.WhyNotJoined(), "because of the text")) {
				t.Errorf("it stands as %s, because %s", judged.Question, judged.WhyNotJoined())
			}
			if len(b.requests) != 1 || len(b.findingQuestions()) != 1 {
				t.Errorf("%d judgments and %d questions, want one of each", len(b.requests), len(b.findingQuestions()))
			}
		})
	}
}

// A split turned away has a question only where it could block its member. An
// unhandled one is answered by the piece's joining, or stands; one she handled was
// answered before the judgment, so an answer of outside files another.
func TestTheQuestionAboutASplitTurnedAwayIsAnsweredStandsOrIsFiled(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		blocks, handled bool
		answer          epicprogress.Answer
		filed           int
	}{
		"joins":                        {blocks: true, answer: epicprogress.AnswerInside, filed: 1},
		"outside":                      {blocks: true, answer: epicprogress.AnswerOutside, filed: 1},
		"outside, handled before":      {blocks: true, handled: true, answer: epicprogress.AnswerOutside, filed: 2},
		"outside, none filed before":   {answer: epicprogress.AnswerOutside, filed: 1},
		"joins, and none filed at all": {answer: epicprogress.AnswerInside},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newBench(t)
			b.fill()
			reports := &fakeReports{}
			const late = "yoyodyne-ep.1.13"
			if test.blocks {
				b.item(member, "")
				b.splitBeneath(late, member)
			} else {
				b.split(late, member)
			}
			b.must(b.asking(reports).Round(context.Background()))
			b.must(b.asking(reports).Round(context.Background()))
			b.wants(late, epicprogress.AnswerLimit, false)
			var question string
			if blocker, asked := b.entry().Blocker(late); asked {
				question = blocker.Report
			}
			if (question != "") != test.blocks {
				t.Fatalf("the question about what could block its member is %q", question)
			}
			if test.handled {
				reports.handle(question, "leave it out", b.now, ownership.OperatorReason(""))
			}
			b.members(7)
			b.says(string(test.answer))
			b.must(b.asking(reports).Round(context.Background()))
			inside := test.answer == epicprogress.AnswerInside
			judged := b.wants(late, test.answer, inside)
			if len(b.requests) != 1 || len(reports.filed) != test.filed {
				t.Errorf("%d judgments and %d reports, want 1 and %d", len(b.requests), len(reports.filed), test.filed)
			}
			if stands := test.blocks && !test.handled; !inside && (judged.Question == "" || (judged.Question == question) != stands) {
				t.Errorf("its question is %q, where %q was filed before", judged.Question, question)
			}
			if _, answered := b.answeredByRereading()[question]; answered != (inside && test.blocks) {
				t.Errorf("the earlier question is marked answered: %t", answered)
			}
		})
	}
}
