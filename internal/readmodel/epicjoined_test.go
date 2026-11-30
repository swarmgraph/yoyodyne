package readmodel

import (
	"slices"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
)

// Status shows for each epic which items joined without the operator, by which
// act and from what, the reviewer's reason and how many of the twelve are used;
// and each finding admitted naming it that did not join, as the operator's own
// decision under "Needs your decision", which nothing in the epic waits on.
func TestStatusShowsWhatJoinedAnEpicAndTheFindingsItAsksTheOperatorAbout(t *testing.T) {
	t.Parallel()
	const (
		found    = "report-3f2ac1904e6b48d0b5e7c2a10d9f4a77"
		question = "report-0000000000000000000000000000000a"
	)
	b := newStateBench(t)
	b.status(statePiece, "open")
	b.status(stateOther, "open")
	b.entry.Joined = []epicprogress.Joined{
		{WorkItemID: statePiece, From: epicprogress.FromFinding(found), Judgment: "judgment-1: the epic asks for bounded retries", Session: "session-1", At: hours(1)},
		{WorkItemID: "yoyodyne-ep.1.1", From: stateOne, Judgment: "judgment-2: it carries out part of its member", Session: "session-2", At: hours(1)},
	}
	b.entry.Pieces = []epicprogress.Piece{
		{WorkItemID: statePiece, From: epicprogress.FromFinding(found), Finding: found, Judgment: "judgment-1", At: hours(1), WithSource: true,
			Outcome: &epicprogress.Outcome{At: hours(1), Answer: epicprogress.AnswerInside, Why: "the epic asks for bounded retries", Session: "session-1"}},
		{WorkItemID: stateOther, From: epicprogress.FromFinding(found), Finding: found, Judgment: "judgment-3", At: hours(1), WithSource: true, Question: question,
			Outcome: &epicprogress.Outcome{At: hours(1), Answer: epicprogress.AnswerOutside, Why: "nothing in it asks for a new dashboard", Session: "session-3"}},
	}
	standing := b.standing()
	epic := standing.Epics.Open[0].EpicStanding
	wantSaid(t, epic.render(),
		"Joined without you: 2 of the 12 that may",
		statePiece+", a finding the Lead Product Manager admitted from "+found,
		"the epic asks for bounded retries",
		"yoyodyne-ep.1.1, split by the development manager from "+stateOne,
		"Asked you in "+question+": "+stateOther+", a finding admitted from "+found+", did not join",
		"nothing in it asks for a new dashboard",
		"`yoyo epic add "+stateEpic+" "+stateOther+"` puts it in")
	if slices.ContainsFunc(epic.Waits, func(wait EpicWait) bool { return wait.WorkItemID == stateOther }) {
		t.Errorf("the epic waits on the finding that did not join: %+v", epic.Waits)
	}
	at := slices.IndexFunc(standing.NeedsHuman, func(waiting Attention) bool { return waiting.WorkItemID == stateOther })
	if at < 0 || !standing.NeedsHuman[at].Mover.IsOperator() || !strings.Contains(standing.NeedsHuman[at].OperatorAction.Needs, "`yoyo epic add "+stateEpic+" "+stateOther+"`") {
		t.Fatalf("what needs the operator is %+v", standing.NeedsHuman)
	}
	// Once he adds it, or it is closed, nothing is asked of him.
	b.status(stateOther, "closed")
	if standing := b.standing(); slices.ContainsFunc(standing.NeedsHuman, func(waiting Attention) bool { return waiting.WorkItemID == stateOther }) ||
		len(standing.Epics.Open[0].Findings) != 0 {
		t.Errorf("a closed finding is still asked about")
	}
}
