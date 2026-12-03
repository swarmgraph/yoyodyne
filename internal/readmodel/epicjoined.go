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
// (docs/designs/epic-mode-second-part.md, "A finding admitted while epic mode is
// on", points 6 and 10).

// EpicJoined is one item that joined without the operator: what it came from, by
// which act, and the reviewer's reason.
type EpicJoined struct {
	WorkItemID string    `json:"work_item_id"`
	Act        string    `json:"act"`
	Reason     string    `json:"reason"`
	At         time.Time `json:"at"`
}

// EpicFindingQuestion is a finding admitted naming the epic that did not join, and
// the question the harness put to the operator about it. Nothing waits on it.
type EpicFindingQuestion struct {
	WorkItemID string `json:"work_item_id"`
	Report     string `json:"report"`
	Question   string `json:"question"`
	Why        string `json:"why"`
	Add        string `json:"add"`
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
			Why: singleLine(piece.Outcome.FindingWhy(), maxEpicReasonBytes), Add: piece.AddCommand(epic.WorkItemID)})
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
	return fmt.Sprintf("Asked you in %s: %s, a finding admitted from %s, did not join, because %s. It starts nothing and the epic carries on; `%s` puts it in.",
		f.Question, f.WorkItemID, f.Report, f.Why, f.Add)
}

// findingAttention is each such question as the operator's own decision, for
// the reason of lifting a hold he placed. It is said as the question it is,
// because it takes two answers and offers a command for one: yes is the add,
// and nothing records no. A question offering fewer answers than it takes is
// a fault in the harness rather than a step he can take, so the Blocked list
// puts it in the group for those (blockedgroups.go, writtenStep).
func (e *Epics) findingAttention() []Attention {
	if e == nil {
		return nil
	}
	var needs []Attention
	for _, open := range e.Open {
		for _, finding := range open.Findings {
			needs = append(needs, operatorActionAttention(OperatorAction{
				Key: operatorActionKey(finding.Question), Subject: finding.WorkItemID, ReportID: finding.Question, WorkItemID: finding.WorkItemID,
				Needs:  fmt.Sprintf("does %s belong in epic %s? It did not join, because %s; `%s` puts it in, and no command answers no", finding.WorkItemID, open.WorkItemID, finding.Why, finding.Add),
				Reason: ownership.OperatorOwnHold, RecordedIn: "report " + finding.Question, FoundBy: "the harness, judging a finding the Lead Product Manager admitted",
				Ends: "adding it to the epic, or its being closed, ends it",
			}))
		}
	}
	return needs
}
