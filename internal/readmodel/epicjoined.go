package readmodel

import (
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
)

// What joined an epic without the operator, by any of the five acts, and the one
// question he is asked about every piece that needs room in it. A piece that did not
// join for another reason is the Lead Product Manager's to decide (piecesAsked).

// EpicJoined is one item that joined without the operator: what it came from, by
// which act, and the reviewer's reason.
type EpicJoined struct {
	WorkItemID string    `json:"work_item_id"`
	Act        string    `json:"act"`
	Reason     string    `json:"reason"`
	At         time.Time `json:"at"`
	// Title is the item's title, as the epic card names it.
	Title string `json:"title,omitempty"`
	// DecidedBy is the role that decided it in or out and where, with Reason and At
	// its reason and time, where a role did; empty for a reviewer's judgment.
	DecidedBy string `json:"decided_by,omitempty"`
	// Stopped is a piece that had joined and a role then decided is out. It starts
	// nothing, the epic is delivered without it, and it still counts.
	Stopped bool `json:"stopped,omitempty"`
	// How is the words status and the epic card say all that in (how).
	How string `json:"how,omitempty"`
}

// how says whether the piece joined, was let in or was stopped, and by whom.
func (j EpicJoined) how() string {
	switch {
	case j.Stopped:
		return "stopped, so it starts nothing, the epic is delivered without it and it still counts, " + j.DecidedBy
	case j.DecidedBy != "":
		return j.DecidedBy
	}
	return "joined"
}

// decidedBy puts a role's decision about the piece, where one was made, in place
// of the judgment that let it join.
func (j EpicJoined) decidedBy(piece epicprogress.Piece) EpicJoined {
	if decided, made := piece.Decided(); made {
		j.DecidedBy, j.Reason, j.At = decided.Says(), singleLine(decided.Why, maxEpicReasonBytes), decided.At
	}
	return j
}

// leftOutOf is each piece a role decided is out that never joined. One closed
// since, or that the operator has decided, is no longer said.
func (s *epicStandings) leftOutOf(epic epicscope.Epic, entry epicprogress.Entry) []EpicJoined {
	var left []EpicJoined
	for _, piece := range entry.Pieces {
		id := piece.WorkItemID
		if !entry.LeftOut(id) || entry.Has(id) || epic.Has(id) || epic.TakenOut(id) || s.done(id) || s.gone(id) {
			continue
		}
		left = append(left, EpicJoined{WorkItemID: id, Act: joinedAct(entry, epicprogress.Joined{From: piece.From}, piece)}.decidedBy(piece))
	}
	return left
}

// EpicRoomQuestion is the one question put to the operator about an epic that pieces
// wait to join because as many have joined as may: every piece that needs room as the
// epic stands at this reading, and the one command that puts them all in. It is
// empty once none needs room, whatever the report it was filed as says.
type EpicRoomQuestion struct {
	// Question is the report it was filed as.
	Question string `json:"question"`
	// Joined is how many pieces have joined, and May how many may.
	Joined int         `json:"joined"`
	May    int         `json:"may"`
	Pieces []RoomPiece `json:"pieces"`
	Add    string      `json:"add"`
	// Says is the line status prints for it (Line), which the dashboard's epic
	// card shows in the epic's history.
	Says string `json:"says,omitempty"`
}

// RoomPiece is one piece that needs room, and its title with its identifier after it.
type RoomPiece struct {
	WorkItemID string `json:"work_item_id"`
	Name       string `json:"name"`
}

// roomQuestion is the question that stands about the epic, where one was put and a
// piece still needs room.
func (s *epicStandings) roomQuestion(epic epicscope.Epic, entry epicprogress.Entry) *EpicRoomQuestion {
	asked, stands := entry.RoomAsked()
	if !stands {
		return nil
	}
	pieces := s.view.NeedRoom(epic, func(id string) (beads.WorkItem, bool) {
		item, read := s.items[id]
		return item, read && !s.done(id) && !s.gone(id)
	})
	if len(pieces) == 0 {
		return nil
	}
	question := &EpicRoomQuestion{Question: asked.Report, Joined: len(entry.Joined), May: epicprogress.MayJoin(epic), Add: epicprogress.AddAllCommand(epic.WorkItemID, pieces)}
	for _, piece := range pieces {
		question.Pieces = append(question.Pieces, RoomPiece{WorkItemID: piece.WorkItemID, Name: s.title(piece.WorkItemID, "") + " (" + piece.WorkItemID + ")"})
	}
	return question
}

// joinedOf is each item that joined the naming without the operator.
func (s *epicStandings) joinedOf(epic epicscope.Epic, entry epicprogress.Entry) []EpicJoined {
	var joined []EpicJoined
	for _, piece := range entry.Joined {
		asked, _ := entry.Asked(piece.WorkItemID)
		one := EpicJoined{WorkItemID: piece.WorkItemID, Act: joinedAct(entry, piece, asked), Reason: singleLine(piece.Reason(), maxEpicReasonBytes), At: piece.At}.decidedBy(asked)
		one.Stopped = entry.LeftOut(piece.WorkItemID) && !epic.Has(piece.WorkItemID)
		joined = append(joined, one)
	}
	return joined
}

// joinedAct says which of the five acts made a joined piece and what it came from.
func joinedAct(entry epicprogress.Entry, joined epicprogress.Joined, piece epicprogress.Piece) string {
	switch from := joined.From; {
	case piece.Build != nil:
		return fmt.Sprintf("%s, read at commit %s, that the Lead Product Manager admitted", piece.Build.Describe(), shortCommit(piece.Build.Commit))
	case piece.Finding != "":
		return "a finding the Lead Product Manager admitted from " + piece.Finding
	case strings.HasPrefix(from, epicprogress.FromCheck("")):
		return "a correction owed by " + from + " of the whole epic"
	case strings.HasPrefix(from, epicprogress.FromComment("")):
		return "a correction owed by " + from
	}
	return "split by the development manager from " + joined.From
}

// renderJoined is the lines status shows for them under the epic.
func (s EpicStanding) renderJoined(rendered *strings.Builder) {
	if len(s.Joined) > 0 {
		fmt.Fprintf(rendered, "    Joined without you: %d of the %d that may\n", len(s.Joined), s.JoinedMay)
	}
	for _, joined := range s.Joined {
		fmt.Fprintf(rendered, "      %s, %s, %s at %s: %s\n", joined.WorkItemID, joined.Act, joined.how(), localMoment(joined.At), joined.Reason)
	}
	for _, left := range s.LeftOut {
		fmt.Fprintf(rendered, "    Left out of the epic, so it starts nothing: %s, %s, %s at %s: %s\n", left.WorkItemID, left.Act, left.DecidedBy, localMoment(left.At), left.Reason)
	}
	if s.Room != nil {
		fmt.Fprintf(rendered, "    %s\n", s.Room.Line(s.epic))
	}
}

// asks is the question and every piece it names.
func (q EpicRoomQuestion) asks(epic string) string {
	names := make([]string, 0, len(q.Pieces))
	for _, piece := range q.Pieces {
		names = append(names, piece.Name)
	}
	return fmt.Sprintf("do the pieces that need room in epic %s go in now? %d pieces have joined it without you, and %d is the most that may. Needing room, the one that has waited longest first: %s",
		epic, q.Joined, q.May, strings.Join(names, "; "))
}

// What the question's command causes, and what happens where it is not answered.
const (
	roomAddCauses = "puts every one of them in the epic, so they start as its work"
	roomLeftAlone = "Left alone, each starts nothing until there is room, and then joins by itself"
)

// otherwise is what happens where the command is not run, and how one is kept out.
func (q EpicRoomQuestion) otherwise(epic string) string {
	return fmt.Sprintf("%s. `%s` keeps one out", roomLeftAlone, epicprogress.KeepOutCommand(epic, "<piece>"))
}

// Line is what status says of the question under its epic.
func (q EpicRoomQuestion) Line(epic string) string {
	return fmt.Sprintf("Asked you in %s: %s. `%s` %s. %s.", q.Question, q.asks(epic), q.Add, roomAddCauses, q.otherwise(epic))
}

// roomAttention is each such question as the operator's own decision, one entry for
// an epic, for the reason of lifting a hold he placed: only his acts make room.
func (e *Epics) roomAttention() []Attention {
	if e == nil {
		return nil
	}
	var needs []Attention
	for _, open := range e.Open {
		asked := open.Room
		if asked == nil {
			continue
		}
		asks := asked.asks(open.WorkItemID)
		needs = append(needs, operatorActionAttention(OperatorAction{
			Key: operatorActionKey(asked.Question), Subject: open.WorkItemID, ReportID: asked.Question, WorkItemID: open.WorkItemID,
			Needs: fmt.Sprintf("%s. `%s` %s", asks, asked.Add, roomAddCauses),
			Step: &OperatorStep{
				Question: strings.ToUpper(asks[:1]) + asks[1:] + ". " + asked.otherwise(open.WorkItemID) + ".",
				Answers:  []StepAnswer{{Answer: "yes", Command: asked.Add, Causes: roomAddCauses}},
			},
			Reason: ownership.OperatorOwnHold, RecordedIn: "report " + asked.Question, FoundBy: "the harness, finding no room in the epic for pieces decided to be in it",
			Ends: "it ends by itself once no piece needs room in the epic",
		}))
	}
	return needs
}

// roomOwner is whose step it is that a piece waits for room: only the operator's own
// acts make any, so he is named through the registry, for the hold his epic mode is.
func roomOwner(epic string) Mover {
	return resolved(Attention{Kind: AttentionOperatorAction, OperatorAction: &OperatorAction{
		Needs: "room in epic " + epic, Reason: ownership.OperatorOwnHold, WorkItemID: epic,
	}}).Ownership.Owner
}
