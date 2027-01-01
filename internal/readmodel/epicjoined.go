package readmodel

import (
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
)

// What joined an epic without the operator, by any of the five acts, and each
// finding or build piece admitted naming it that was judged inside and waits only
// for room, which the harness asked him about. One that did not join for another
// reason is the Lead Product Manager's to decide (piecesAsked).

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

// EpicFindingQuestion is a finding or a build piece admitted naming the epic that
// waits only for room, and the question the harness put to the operator about it.
// Nothing waits on it.
type EpicFindingQuestion struct {
	WorkItemID string `json:"work_item_id"`
	// Report is the report a finding was admitted from; a build piece has none.
	Report string `json:"report"`
	// BuildPiece names the build piece, its document and member, for one admitted
	// to carry out a build piece of a member's design.
	BuildPiece string `json:"build_piece,omitempty"`
	Question   string `json:"question"`
	Why        string `json:"why"`
	Add        string `json:"add"`
	// KeepOut is the command that answers no: it keeps the finding out of the
	// epic with the operator's words, and the question leaves every list.
	KeepOut string `json:"keep_out"`
	// Says is the line status prints for it (Line), which the dashboard's epic
	// card lists in the epic's history.
	Says string `json:"says,omitempty"`
}

// joinedOf is each item that joined the naming without the operator, and the
// findings whose question to him stands.
func (s *epicStandings) joinedOf(epic epicscope.Epic, entry epicprogress.Entry) ([]EpicJoined, []EpicFindingQuestion) {
	var joined []EpicJoined
	for _, piece := range entry.Joined {
		asked, _ := entry.Asked(piece.WorkItemID)
		one := EpicJoined{WorkItemID: piece.WorkItemID, Act: joinedAct(entry, piece, asked), Reason: singleLine(piece.Reason(), maxEpicReasonBytes), At: piece.At}.decidedBy(asked)
		one.Stopped = entry.LeftOut(piece.WorkItemID) && !epic.Has(piece.WorkItemID)
		joined = append(joined, one)
	}
	var findings []EpicFindingQuestion
	for _, piece := range entry.Pieces {
		id := piece.WorkItemID
		if !entry.AsksOperator(piece) || s.view.LeadDecides(epic, s.items[id]) || s.view.HasRoomAgain(epic, piece) || piece.Question == "" || s.done(id) || s.gone(id) || s.inside(id) || epic.TakenOut(id) {
			continue
		}
		question := EpicFindingQuestion{WorkItemID: id, Report: piece.Finding, Question: piece.Question,
			Why: singleLine(s.view.WhyNotJoined(epic, piece), maxEpicReasonBytes), Add: piece.AddCommand(epic.WorkItemID),
			KeepOut: epicprogress.KeepOutCommand(epic.WorkItemID, id)}
		if piece.Build != nil {
			question.BuildPiece = singleLine(piece.Build.Describe(), maxEpicReasonBytes)
		}
		findings = append(findings, question)
	}
	return joined, findings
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
	for _, finding := range s.Findings {
		fmt.Fprintf(rendered, "    %s\n", finding.Line())
	}
}

// Line is what status says of a finding or a build piece that did not join.
func (f EpicFindingQuestion) Line() string {
	return fmt.Sprintf("Asked you in %s: %s, %s, did not join, because %s. It starts nothing and the epic carries on; `%s` puts it in, and `%s` keeps it out.",
		f.Question, f.WorkItemID, f.admitted(), f.Why, f.Add, f.KeepOut)
}

// admitted is what the item was admitted as.
func (f EpicFindingQuestion) admitted() string {
	if f.BuildPiece != "" {
		return "admitted to carry out " + f.BuildPiece
	}
	return "a finding admitted from " + f.Report
}

// foundBy is who found the question.
func (f EpicFindingQuestion) foundBy() string {
	if f.BuildPiece != "" {
		return "the harness, finding no room in the epic for a build piece of a member's design the Lead Product Manager admitted"
	}
	return "the harness, finding no room in the epic for a finding the Lead Product Manager admitted"
}

// The two answers a finding's question takes, and what each causes.
const (
	findingAddCauses     = "puts it in the epic, so it starts as the epic's work"
	findingKeepOutCauses = "keeps it out of the epic, records your answer and your words, and takes this question off every list; `yoyo epic add` can still put it in later"
)

// findingAttention is each such question as the operator's own decision, for
// the reason of lifting a hold he placed. It is said as the question it is,
// with both answers it takes: yes is the add, and no is the remove, which keeps
// it out with his words. Once he has given either, the finding is inside the
// epic or taken out of it, and joinedOf lists it no more.
func (e *Epics) findingAttention() []Attention {
	if e == nil {
		return nil
	}
	var needs []Attention
	for _, open := range e.Open {
		for _, finding := range open.Findings {
			keepOut := epicprogress.KeepOutCommand(open.WorkItemID, finding.WorkItemID)
			needs = append(needs, operatorActionAttention(OperatorAction{
				Key: operatorActionKey(finding.Question), Subject: finding.WorkItemID, ReportID: finding.Question, WorkItemID: finding.WorkItemID,
				Needs: fmt.Sprintf("does %s belong in epic %s? It did not join, because %s; `%s` %s, and `%s` %s",
					finding.WorkItemID, open.WorkItemID, finding.Why, finding.Add, findingAddCauses, keepOut, findingKeepOutCauses),
				Step: &OperatorStep{
					Question: fmt.Sprintf("Does %s belong in epic %s? It did not join, because %s.", finding.WorkItemID, open.WorkItemID, finding.Why),
					Answers: []StepAnswer{
						{Answer: "yes", Command: finding.Add, Causes: findingAddCauses},
						{Answer: "no", Command: keepOut, Causes: findingKeepOutCauses},
					},
				},
				Reason: ownership.OperatorOwnHold, RecordedIn: "report " + finding.Question, FoundBy: finding.foundBy(),
				Ends: "adding it to the epic, keeping it out, or its being closed, ends it",
			}))
		}
	}
	return needs
}
