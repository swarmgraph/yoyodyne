package epicprogress

import (
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
)

// When as many pieces have joined as may, a piece decided inside waits for room, and
// the operator, who alone can make it, is asked one question for the epic. The
// question holds no list of its own: the pieces it names are worked out at each
// reading (View.NeedRoom), so one turned away while it stands is shown in it, and it
// is over once none needs room.
// docs/decisions/roles-decide-what-joins-an-epic.md, point 7, states the rule.

// RoomQuestion is one such question: the report it was filed as, written here before
// it is filed, and when it ended.
type RoomQuestion struct {
	Report string     `json:"report"`
	At     time.Time  `json:"at"`
	Ended  *time.Time `json:"ended,omitempty"`
}

// RecordKey is the report (recordjson.Keyed).
func (q RoomQuestion) RecordKey() string { return q.Report }

// RoomAsked is the question about room that stands, where one does.
func (e Entry) RoomAsked() (RoomQuestion, bool) {
	if last := len(e.RoomQuestions) - 1; last >= 0 && e.RoomQuestions[last].Ended == nil {
		return e.RoomQuestions[last], true
	}
	return RoomQuestion{}, false
}

// NeedRoom is each open piece decided inside that there is no room for in the open
// epic, the one that has waited longest first. Those there is room for join by
// themselves at the next round, so they are not in it. item reads one from the
// tracker, and answers false for one it does not hold or that is done.
func (v View) NeedRoom(epic epicscope.Epic, item func(id string) (beads.WorkItem, bool)) []Piece {
	entry, _ := v.Entry(Of(epic))
	var waiting []Piece
	for _, piece := range entry.Pieces {
		id := piece.WorkItemID
		if !piece.InsideWithoutRoom() || entry.Has(id) || epic.TakenOut(id) || len(v.Holders(id)) > 0 {
			continue
		}
		if read, found := item(id); found && read.Status != "closed" && !v.LeadDecides(epic, read) {
			waiting = append(waiting, piece)
		}
	}
	slices.SortStableFunc(waiting, func(a, b Piece) int { return a.At.Compare(b.At) })
	room := max(0, MayJoin(epic)-len(entry.Joined))
	return waiting[min(room, len(waiting)):]
}

// AddAllCommand is the one command that puts every piece in the epic.
func AddAllCommand(epic string, pieces []Piece) string {
	words := []string{"yoyo epic add", epic}
	for _, piece := range pieces {
		words = append(words, piece.WorkItemID)
	}
	return strings.Join(words, " ")
}

// RoomQuestioned writes that a question about room is put to the operator, before it
// is filed, and answers the identifier that stands: one standing already keeps its
// own, so a stop between the two writes files that same question and no second one.
func (s *Store) RoomQuestioned(naming Naming, report string) (string, error) {
	standing := report
	err := s.change(naming, func(entry *Entry) error {
		if asked, stands := entry.RoomAsked(); stands {
			standing = asked.Report
			return errUnchanged
		}
		entry.RoomQuestions = append(entry.RoomQuestions, RoomQuestion{Report: report, At: s.now().UTC()})
		return nil
	})
	return standing, err
}

// RoomEnded writes that the question that stands is over, because no piece needs
// room.
func (s *Store) RoomEnded(naming Naming) error {
	return s.change(naming, func(entry *Entry) error {
		if _, stands := entry.RoomAsked(); !stands {
			return errUnchanged
		}
		now := s.now().UTC()
		entry.RoomQuestions[len(entry.RoomQuestions)-1].Ended = &now
		return nil
	})
}

// RoomOver is a question about room that is over: of which epic, when, and why.
type RoomOver struct {
	Epic, Why string
	At        time.Time
}

// RoomQuestionsOver is each question about room that is over, by report identifier.
// One still standing when its epic ended is over with the epic.
func (v View) RoomQuestionsOver() map[string]RoomOver {
	over := map[string]RoomOver{}
	for _, epic := range v.Record.Epics {
		entry, _ := v.Entry(Of(epic))
		for _, question := range entry.RoomQuestions {
			switch {
			case question.Ended != nil:
				over[question.Report] = RoomOver{Epic: epic.WorkItemID, Why: "no piece needs room in the epic any more", At: *question.Ended}
			case epic.Ended != nil:
				over[question.Report] = RoomOver{Epic: epic.WorkItemID, Why: "the epic has ended", At: epic.Ended.At}
			}
		}
	}
	return over
}
