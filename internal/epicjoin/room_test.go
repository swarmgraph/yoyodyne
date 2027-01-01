package epicjoin

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/report"
)

// Pieces a reviewer judged inside that were turned away because as many had joined
// as may, and join once there is room, with no further judgment:
// docs/decisions/how-many-pieces-may-join-an-epic.md.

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

// The operator is asked once about a finding judged inside that there is no room
// for, a stop between keeping the question and filing it files that same one, and
// its joining answers it.
func TestAFindingThereIsNoRoomForAsksTheOperatorOnceUntilItJoins(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.fill()
	b.admit(finding)
	b.turnedAway(finding)
	stopped := b.joiner()
	stopped.Evidence.Reports = failingAppend{stopped.Evidence.Reports}
	if stopped.Round(t.Context()) == nil || len(b.findingQuestions()) != 0 {
		t.Fatal("the question was filed")
	}
	kept, _ := b.entry().Asked(finding)
	b.must(b.joiner().Round(t.Context()))
	b.must(b.joiner().Round(t.Context()))
	questions := b.findingQuestions()
	if len(questions) != 1 || questions[0].ID != kept.Question || !strings.Contains(questions[0].Message, "`yoyo epic add "+epic+" "+finding+"` puts it in") {
		t.Fatalf("asked %+v, want %s once", questions, kept.Question)
	}
	b.members(7)
	b.must(b.joiner().Round(t.Context()))
	b.wants(finding, epicprogress.AnswerInside, true)
	if _, answered := b.answeredByRereading()[kept.Question]; !answered || len(b.findingQuestions()) != 1 || len(b.requests) != 0 {
		t.Errorf("its question is answered: %t, with %d questions and %d calls", answered, len(b.findingQuestions()), len(b.requests))
	}
}
