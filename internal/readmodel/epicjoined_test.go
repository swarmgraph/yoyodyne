package readmodel

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
)

// fill records as many joined pieces as may join the epic.
func (b *stateBench) fill() {
	for at := len(b.entry.Joined); at < 12; at++ {
		b.entry.Joined = append(b.entry.Joined, epicprogress.Joined{WorkItemID: fmt.Sprintf("yoyodyne-ep.1.%d", at+1), From: stateOne, Judgment: "judgment: it is asked for", Session: "session", At: hours(1)})
	}
}

// noRoom is a piece a reviewer judged inside and the limit alone turned away.
func (b *stateBench) noRoom(piece epicprogress.Piece) epicprogress.Piece {
	piece.Digest = epicprogress.TextDigest(b.items[piece.WorkItemID])
	piece.Outcome = &epicprogress.Outcome{At: hours(1), Answer: epicprogress.AnswerLimit, Why: "12 pieces have joined, which is the most that may", Session: "session-3"}
	return piece
}

// askedForRoom is the operator asked the one question about room in the epic.
func (b *stateBench) askedForRoom(question string) {
	b.entry.RoomQuestions = []epicprogress.RoomQuestion{{Report: question, At: hours(1)}}
}

// roomAsked is the operator's own decisions about room in an epic.
func roomAsked(standing Standing) []Attention {
	var asked []Attention
	for _, waiting := range standing.NeedsHuman {
		if waiting.WorkItemID == stateEpic && waiting.OperatorAction != nil {
			asked = append(asked, waiting)
		}
	}
	return asked
}

const (
	foundIn      = "report-3f2ac1904e6b48d0b5e7c2a10d9f4a77"
	roomQuestion = "report-0000000000000000000000000000000a"
)

// needRoom is a split piece, a finding and a build piece that wait for room.
func (b *stateBench) needRoom() {
	b.status(statePiece, "open")
	b.status(stateOther, "open")
	b.items["yoyodyne-built"] = beads.WorkItem{ID: "yoyodyne-built", Title: "Title yoyodyne-built", Description: "Text", Status: "open"}
	b.entry.Pieces = []epicprogress.Piece{
		b.noRoom(epicprogress.Piece{WorkItemID: statePiece, From: stateOne, Judgment: "judgment-1", At: hours(1), WithSource: true}),
		b.noRoom(epicprogress.Piece{WorkItemID: stateOther, From: epicprogress.FromFinding(foundIn), Finding: foundIn, Judgment: "judgment-2", At: hours(2), WithSource: true}),
		b.noRoom(epicprogress.Piece{WorkItemID: "yoyodyne-built", From: stateOne, Judgment: "judgment-3", At: hours(3), WithSource: true,
			Build: &epicprogress.BuildPiece{Member: stateOne, Document: "retry-design", Path: "docs/designs/retry-design.md", Commit: "4a94b9fc33c7979a152b0f4f811a79a53115bd65", Name: "Add a retry dashboard"}}),
	}
	b.fill()
}

// Status shows for each epic which items joined without the operator, by which act
// and from what, the reason and how many have joined and how many may; and every
// piece that needs room as one decision of the operator's, with one command that
// puts them all in.
func TestStatusShowsWhatJoinedAnEpicAndTheOneQuestionAboutRoom(t *testing.T) {
	t.Parallel()
	b := newStateBench(t)
	b.items["yoyodyne-joined"] = beads.WorkItem{ID: "yoyodyne-joined", Title: "Title yoyodyne-joined", Description: "Text", Status: "open"}
	b.entry.Joined = []epicprogress.Joined{
		{WorkItemID: "yoyodyne-joined", From: epicprogress.FromFinding(foundIn), Judgment: "judgment-1: the epic asks for bounded retries", Session: "session-1", At: hours(1)},
		{WorkItemID: "yoyodyne-ep.1.1", From: stateOne, Judgment: "judgment-2: it carries out part of its member", Session: "session-2", At: hours(1)},
	}
	b.needRoom()
	b.entry.Pieces = append(b.entry.Pieces, epicprogress.Piece{WorkItemID: "yoyodyne-joined", From: epicprogress.FromFinding(foundIn), Finding: foundIn, Judgment: "judgment-1", At: hours(1), WithSource: true,
		Outcome: &epicprogress.Outcome{At: hours(1), Answer: epicprogress.AnswerInside, Why: "the epic asks for bounded retries", Session: "session-1"}})
	// Until the question is filed, it is the harness's to ask, and nothing of his.
	before := b.standing()
	if epic := before.Epics.Open[0].EpicStanding; epic.Room != nil || len(roomAsked(before)) != 0 || !slices.ContainsFunc(epic.Waits, func(wait EpicWait) bool { return wait.WorkItemID == statePiece && wait.Owner == MoverHarness }) {
		t.Errorf("before he is asked the epic shows %+v, waiting on %+v", epic.Room, epic.Waits)
	}
	b.askedForRoom(roomQuestion)
	standing := b.standing()
	epic := standing.Epics.Open[0].EpicStanding
	add := "`yoyo epic add " + stateEpic + " " + statePiece + " " + stateOther + " yoyodyne-built`"
	wantSaid(t, epic.render(),
		"Joined without you: 12 of the 12 that may",
		"yoyodyne-joined, a finding the Lead Product Manager admitted from "+foundIn,
		"the epic asks for bounded retries",
		"yoyodyne-ep.1.1, split by the development manager from "+stateOne,
		"Asked you in "+roomQuestion+": do the pieces that need room in epic "+stateEpic+" go in now? 12 pieces have joined it without you, and 12 is the most that may",
		"("+statePiece+"); ", "("+stateOther+"); ", "(yoyodyne-built). "+add+" puts every one of them in")
	// The split piece is part of a member, so the epic waits on him for it, and it
	// is delivered without the finding and the build piece.
	for _, wait := range epic.Waits {
		if wait.WorkItemID == statePiece && !wait.Owner.IsOperator() || wait.WorkItemID == stateOther || wait.WorkItemID == "yoyodyne-built" {
			t.Errorf("the epic waits on %+v", wait)
		}
	}
	asked := roomAsked(standing)
	if len(asked) != 1 || !asked[0].Mover.IsOperator() || !strings.Contains(asked[0].OperatorAction.Needs, add) {
		t.Fatalf("what needs the operator is %+v", standing.NeedsHuman)
	}
	if step, ok := asked[0].OperatorStep(); !ok || len(step.Answers) != 1 || "`"+step.Answers[0].Command+"`" != add {
		t.Fatalf("the question offers %+v (%t), want the one command", step, ok)
	}
	// A piece closed or kept out leaves it, and with none left nothing is asked.
	b.status(stateOther, "closed")
	b.remove("yoyodyne-built", hours(4))
	if room := b.standing().Epics.Open[0].Room; room == nil || len(room.Pieces) != 1 || room.Pieces[0].WorkItemID != statePiece {
		t.Errorf("the question now names %+v, want %s alone", room, statePiece)
	}
	b.status(statePiece, "closed")
	if standing := b.standing(); standing.Epics.Open[0].Room != nil || len(roomAsked(standing)) != 0 ||
		strings.Contains(standing.RenderLines()+standing.RenderBlocked(true), roomQuestion) {
		t.Error("with no piece needing room the question is still listed")
	}
}

// How many have joined and how many may are said for the epic as it stands: beside
// what joined, and in the question about room, which names no piece there is room for.
func TestStatusSaysHowManyMayJoinTheEpicAsItStands(t *testing.T) {
	t.Parallel()
	b := newStateBench(t)
	b.needRoom()
	b.askedForRoom(roomQuestion)
	add := func(from, to int) {
		for at := from; at < to; at++ {
			_, err := operatorOf(t, b.root).Add(stateEpic, fmt.Sprintf("yoyodyne-more.%d", at), hours(1))
			b.must(err)
		}
	}
	room := b.standing().Epics.Open[0].Room
	if room == nil || room.Joined != 12 || room.May != 12 || len(room.Pieces) != 3 {
		t.Fatalf("he is asked %+v", room)
	}
	add(2, 7) // room for two of the three
	standing := b.standing().Epics.Open[0]
	wantSaid(t, standing.render(), "Joined without you: 12 of the 14 that may", "joins at the next pass")
	if room := standing.Room; room == nil || room.May != 14 || len(room.Pieces) != 1 || room.Pieces[0].WorkItemID != "yoyodyne-built" {
		t.Errorf("he is asked %+v, want the newest piece alone", room)
	}
	add(7, 8)
	if asked := roomAsked(b.standing()); len(asked) != 0 {
		t.Errorf("he is asked %+v while there is room", asked)
	}
}
