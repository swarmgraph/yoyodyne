package epicjoin

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/report"
)

// Pieces decided inside that wait because as many have joined as may: the one
// question that asks the operator for room, and their joining once there is some.
// docs/decisions/roles-decide-what-joins-an-epic.md, point 7.

// splitPiece is a piece the development manager splits once as many have joined as may.
const splitPiece = "yoyodyne-ep.1.50"

// fill has as many pieces join the epic as may with its two members.
func (b *bench) fill() {
	b.t.Helper()
	b.fillFrom(member)
}

func (b *bench) fillFrom(from string) {
	b.t.Helper()
	for at := range epicprogress.LeastMayJoin {
		id := fmt.Sprintf("%s.%d", from, at+1)
		b.split(id, from)
		b.judged(id, epicprogress.AnswerInside)
	}
	if joined := len(b.entry().Joined); joined != epicprogress.LeastMayJoin {
		b.t.Fatalf("%d pieces joined, want %d", joined, epicprogress.LeastMayJoin)
	}
}

// members has the operator put in items until the epic has this many members.
func (b *bench) members(want int) {
	b.t.Helper()
	for at := len(b.recordEpic().Members); at < want; at++ {
		_, err := b.operator().Add(epic, fmt.Sprintf("yoyodyne-more.%d", at), b.now)
		b.must(err)
	}
}

// answeredByRereading is what the Lead Product Manager's pass is shown beside each
// question about scope that is already answered.
func (b *bench) answeredByRereading() map[string]string {
	b.t.Helper()
	store, err := b.store()
	b.must(err)
	answered, err := store.AnsweredByRereading()
	b.must(err)
	return answered
}

// failingAppend stops the process between writing a question's identifier and
// filing it.
type failingAppend struct{ Reports }

func (failingAppend) Append(report.Report) error { return errors.New("the process stopped") }

func (b *bench) take(id string) {
	b.t.Helper()
	_, err := b.operator().Remove(epic, id, "not needed", b.now)
	b.must(err)
}

// turnedAway records a piece a reviewer judged inside when there was no room.
func (b *bench) turnedAway(id string) {
	b.t.Helper()
	b.judged(id, epicprogress.AnswerInside)
	b.wants(id, epicprogress.AnswerLimit, false)
}

func TestPiecesWaitingForRoomJoinOldestFirstWithNoCall(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.fill()
	late := []string{"yoyodyne-ep.1.30", "yoyodyne-ep.1.29", "yoyodyne-ep.1.28"}
	for _, id := range late {
		b.now = b.now.Add(time.Minute)
		b.split(id, member)
		b.turnedAway(id)
	}
	// The tracker lists the newest first, so the order is the records' own.
	slices.Reverse(b.items)
	b.members(6)
	b.rounds() // asks the operator for room
	if owed, err := b.joiner().Owed(t.Context()); err != nil || owed {
		t.Fatalf("with six members and no room, something is owed: %t, %v", owed, err)
	}
	// Seven members make room for two of the three.
	b.members(7)
	b.must(b.joiner().Round(t.Context()))
	joined := b.wants(late[0], epicprogress.AnswerInside, true)
	b.wants(late[1], epicprogress.AnswerInside, true)
	b.wants(late[2], epicprogress.AnswerLimit, false)
	if len(b.requests) != 0 || joined.Outcome.Role != "" || joined.Outcome.Session != "session-"+late[0] || len(joined.Earlier) != 1 {
		t.Errorf("%d calls were made, and the first to join is kept as %+v by %+v", len(b.requests), joined, joined.Outcome)
	}
}

// A piece that waited for room and was rewritten meanwhile is the Lead Product
// Manager's to decide, and one the operator kept out stays out.
func TestAPieceRewrittenOrKeptOutWhileItWaitedDoesNotJoin(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.fill()
	const rewritten, keptOut = "yoyodyne-ep.1.30", finding
	b.split(rewritten, member)
	b.admit(keptOut)
	b.turnedAway(rewritten)
	b.turnedAway(keptOut)
	b.rounds() // asks him about the finding
	b.edit(rewritten, func(item *beads.WorkItem) { item.Description = "wider" })
	b.take(keptOut)
	b.members(8)
	b.must(b.joiner().Round(t.Context()))
	if b.starts(rewritten) || b.starts(keptOut) || len(b.requests) != 0 || !b.leadDecides(rewritten) || b.leadDecides(keptOut) {
		t.Errorf("starts %t and %t after %d calls; she decides %t and %t", b.starts(rewritten), b.starts(keptOut), len(b.requests), b.leadDecides(rewritten), b.leadDecides(keptOut))
	}
}

// roomQuestions is each question filed about room in an epic. It fails where a
// question about one finding or build piece was filed.
func (b *bench) roomQuestions() []report.Report {
	b.t.Helper()
	listed, err := b.reports().List()
	b.must(err)
	var questions []report.Report
	for _, reported := range listed {
		switch {
		case strings.HasPrefix(reported.RunID, report.RoomOperatorQuestionRun):
			questions = append(questions, reported)
		case reported.Role == report.HarnessReporter:
			b.t.Fatalf("a question about one piece was filed: %+v", reported)
		}
	}
	return questions
}

// needing is the pieces the standing question names as the epic stands now.
func (b *bench) needing() []string {
	b.t.Helper()
	view, named := b.view()
	var ids []string
	for _, piece := range view.NeedRoom(named, func(id string) (beads.WorkItem, bool) {
		at := slices.IndexFunc(b.items, func(item beads.WorkItem) bool { return item.ID == id })
		if at < 0 {
			return beads.WorkItem{}, false
		}
		return b.items[at], true
	}) {
		ids = append(ids, piece.WorkItemID)
	}
	return ids
}

// turnAwayThree has the roles decide three pieces in while there is no room: a split
// splitPiece, a finding and a build splitPiece, a minute apart.
func (b *bench) turnAwayThree() []string {
	b.t.Helper()
	b.split(splitPiece, member)
	b.decides(domain.RoleDevelopmentManager, true, splitPiece)
	b.now = b.now.Add(time.Minute)
	b.admit(finding)
	b.decides(domain.RoleProductManager, true, finding)
	b.now = b.now.Add(time.Minute)
	b.admitBuildPiece(buildPiece, "Bound the retry loop")
	b.decides(domain.RoleProductManager, true, buildPiece)
	return []string{splitPiece, finding, buildPiece}
}

// Three pieces turned away make one question naming all three with one command that
// adds them, and a stop between keeping the question and filing it files that same
// one. A fourth is shown in it and files no second.
func TestPiecesTurnedAwayMakeOneQuestionNamingEveryOne(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.fill()
	three := b.turnAwayThree()
	stopped := b.joiner()
	stopped.Evidence.Reports = failingAppend{stopped.Evidence.Reports}
	if stopped.Round(t.Context()) == nil || len(b.roomQuestions()) != 0 {
		t.Fatal("the question was filed")
	}
	kept, _ := b.entry().RoomAsked()
	b.rounds()
	questions := b.roomQuestions()
	if len(questions) != 1 || questions[0].ID != kept.Report || questions[0].WorkItemID != epic {
		t.Fatalf("asked %+v, want %s once", questions, kept.Report)
	}
	says := []string{"12 pieces have joined", "12 is the most that may", "`yoyo epic add " + epic + " " + strings.Join(three, " ") + "`"}
	for _, id := range three {
		says = append(says, "Title "+id+" ("+id+")")
		b.wants(id, epicprogress.AnswerLimit, false)
	}
	for _, want := range says {
		if !strings.Contains(questions[0].Message, want) {
			t.Errorf("the question lacks %q:\n%s", want, questions[0].Message)
		}
	}
	const fourth = "yoyodyne-ep.1.40"
	b.now = b.now.Add(time.Minute)
	b.split(fourth, member)
	b.decides(domain.RoleDevelopmentManager, true, fourth)
	b.rounds()
	if got, want := b.needing(), append(three, fourth); !slices.Equal(got, want) || len(b.roomQuestions()) != 1 {
		t.Errorf("the question names %v, want %v, with %d filed", got, want, len(b.roomQuestions()))
	}
	// The command it gives puts every one of them in, and the question is over.
	_, err := b.operator().Add(epic, three[0], b.now)
	b.must(err)
	for _, id := range append(three[1:], fourth) {
		_, err := b.operator().Add(epic, id, b.now)
		b.must(err)
	}
	b.rounds()
	if _, stands := b.entry().RoomAsked(); stands || !b.starts(splitPiece) || !b.starts(finding) || !b.starts(buildPiece) || !b.starts(fourth) {
		t.Errorf("after his add the question stands: %t", stands)
	}
}

// With room again the pieces join oldest first on what the roles decided, with no
// call; the question ends once none needs room, and a later lack of room asks anew.
func TestPiecesARoleDecidedJoinWhenThereIsRoomAndEndTheQuestion(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.fill()
	three := b.turnAwayThree()
	b.rounds()
	asked, _ := b.entry().RoomAsked()
	b.members(7) // makes room for two of the three
	b.rounds()
	b.wants(three[2], epicprogress.AnswerLimit, false)
	if standing, stands := b.entry().RoomAsked(); !stands || standing.Report != asked.Report || !slices.Equal(b.needing(), three[2:]) {
		t.Fatalf("with one left to join, %+v stands: %t, naming %v", standing, stands, b.needing())
	}
	b.members(8)
	b.rounds()
	for at, id := range three {
		role := domain.RoleProductManager
		if at == 0 {
			role = domain.RoleDevelopmentManager
		}
		if joined := b.wants(id, epicprogress.AnswerInside, true); joined.Outcome.Role != role || joined.Outcome.Why != "a role's reason" || joined.Outcome.Session != "conversation chat-1, turn 2" {
			t.Errorf("%s joined on %+v, want the %s's decision", id, joined.Outcome, role)
		}
	}
	if _, stands := b.entry().RoomAsked(); stands || b.answeredByRereading()[asked.Report] == "" || len(b.requests) != 0 {
		t.Errorf("the question stands: %t, is answered as %q, and %d calls were made", stands, b.answeredByRereading()[asked.Report], len(b.requests))
	}
	store, err := b.store()
	b.must(err)
	if list, err := store.ToList(); err != nil || len(list) != 1 {
		t.Errorf("the Lead Product Manager is told of %+v, %v; want only what the development manager decided", list, err)
	}
	b.split("yoyodyne-ep.1.41", member)
	b.split("yoyodyne-ep.1.42", member)
	b.split("yoyodyne-ep.1.43", member)
	for _, id := range []string{"yoyodyne-ep.1.41", "yoyodyne-ep.1.42", "yoyodyne-ep.1.43"} {
		b.decides(domain.RoleDevelopmentManager, true, id)
	}
	b.rounds()
	if again, stands := b.entry().RoomAsked(); !stands || again.Report == asked.Report || len(b.roomQuestions()) != 2 {
		t.Errorf("a later lack of room asks %+v (%t), with %d questions", again, stands, len(b.roomQuestions()))
	}
}

// A piece that closes while it waits needs no room, so the question ends, and a
// tracker that cannot be read ends nothing.
func TestTheQuestionEndsWhenWhatItNamesIsClosed(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.fill()
	for _, id := range b.turnAwayThree() {
		b.rounds()
		b.edit(id, func(item *beads.WorkItem) { item.Status = "closed" })
	}
	unread := b.joiner()
	unread.Items = func(context.Context) ([]beads.WorkItem, error) { return nil, errors.New("the tracker is locked") }
	if _, stands := b.entry().RoomAsked(); unread.Round(t.Context()) == nil || !stands {
		t.Error("the question ended with the tracker unread")
	}
	b.rounds()
	if _, stands := b.entry().RoomAsked(); stands || len(b.roomQuestions()) != 1 {
		t.Errorf("the question stands: %t, with %d filed", stands, len(b.roomQuestions()))
	}
}
