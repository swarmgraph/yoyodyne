package readmodel

import (
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
)

// What joined an epic without the operator, by any of the four acts, and each
// finding admitted naming it that did not join, which the harness asked him about
// (docs/designs/epic-mode-design.md, section 5, "A finding admitted while epic
// mode is on").

// EpicJoined is one item that joined without the operator: what it came from, by
// which act, and the reviewer's reason.
type EpicJoined struct {
	WorkItemID string    `json:"work_item_id"`
	Act        string    `json:"act"`
	Reason     string    `json:"reason"`
	At         time.Time `json:"at"`
	// Title is the item's title, as the epic card names it.
	Title string `json:"title,omitempty"`
}

// EpicFindingQuestion is a finding admitted naming the epic that did not join, and
// the question the harness put to the operator about it. Nothing waits on it.
type EpicFindingQuestion struct {
	WorkItemID string `json:"work_item_id"`
	Report     string `json:"report"`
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
		joined = append(joined, EpicJoined{WorkItemID: piece.WorkItemID, Act: joinedAct(entry, piece, asked), Reason: singleLine(piece.Reason(), maxEpicReasonBytes), At: piece.At})
	}
	var findings []EpicFindingQuestion
	for _, piece := range entry.Pieces {
		id := piece.WorkItemID
		if !entry.AsksOperator(piece) || piece.Question == "" || s.done(id) || s.gone(id) || s.inside(id) || epic.TakenOut(id) {
			continue
		}
		findings = append(findings, EpicFindingQuestion{WorkItemID: id, Report: piece.Finding, Question: piece.Question,
			Why: singleLine(piece.Outcome.FindingWhy(), maxEpicReasonBytes), Add: piece.AddCommand(epic.WorkItemID),
			KeepOut: epicprogress.KeepOutCommand(epic.WorkItemID, id)})
	}
	return joined, findings
}

// joinedAct says which of the four acts made a joined piece and what it came from.
func joinedAct(entry epicprogress.Entry, joined epicprogress.Joined, piece epicprogress.Piece) string {
	switch from := joined.From; {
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
		fmt.Fprintf(rendered, "    Joined without you: %d of the %d that may\n", len(s.Joined), epicprogress.MaxJoined)
	}
	for _, joined := range s.Joined {
		fmt.Fprintf(rendered, "      %s, %s, joined at %s: %s\n", joined.WorkItemID, joined.Act, localMoment(joined.At), joined.Reason)
	}
	for _, finding := range s.Findings {
		fmt.Fprintf(rendered, "    %s\n", finding.Line())
	}
}

// Line is what status says of a finding that did not join.
func (f EpicFindingQuestion) Line() string {
	return fmt.Sprintf("Asked you in %s: %s, a finding admitted from %s, did not join, because %s. It starts nothing and the epic carries on; `%s` puts it in, and `%s` keeps it out.",
		f.Question, f.WorkItemID, f.Report, f.Why, f.Add, f.KeepOut)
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
				Reason: ownership.OperatorOwnHold, RecordedIn: "report " + finding.Question, FoundBy: "the harness, judging a finding the Lead Product Manager admitted",
				Ends: "adding it to the epic, keeping it out, or its being closed, ends it",
			}))
		}
	}
	return needs
}
