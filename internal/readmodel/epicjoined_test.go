package readmodel

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
)

// Status shows for each epic which items joined without the operator, by which
// act and from what, the reviewer's reason and how many have joined and how many may;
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
		"`yoyo epic add "+stateEpic+" "+stateOther+"` puts it in",
		"`yoyo epic remove "+stateEpic+" "+stateOther+" --words \"<why>\"` keeps it out")
	if slices.ContainsFunc(epic.Waits, func(wait EpicWait) bool { return wait.WorkItemID == stateOther }) {
		t.Errorf("the epic waits on the finding that did not join: %+v", epic.Waits)
	}
	at := slices.IndexFunc(standing.NeedsHuman, func(waiting Attention) bool { return waiting.WorkItemID == stateOther })
	if at < 0 || !standing.NeedsHuman[at].Mover.IsOperator() || !strings.Contains(standing.NeedsHuman[at].OperatorAction.Needs, "`yoyo epic add "+stateEpic+" "+stateOther+"`") {
		t.Fatalf("what needs the operator is %+v", standing.NeedsHuman)
	}
	if step, ok := standing.NeedsHuman[at].OperatorStep(); !ok || len(step.Answers) != 2 ||
		step.Answers[1].Command != "yoyo epic remove "+stateEpic+" "+stateOther+" --words \"<why>\"" {
		t.Fatalf("the question offers %+v (%t), want yes and no", step, ok)
	}
	// Once he adds it, or it is closed, nothing is asked of him.
	b.status(stateOther, "closed")
	if standing := b.standing(); slices.ContainsFunc(standing.NeedsHuman, func(waiting Attention) bool { return waiting.WorkItemID == stateOther }) ||
		len(standing.Epics.Open[0].Findings) != 0 {
		t.Errorf("a closed finding is still asked about")
	}
}

// His no keeps the finding out of the epic with his words, and the question
// leaves what needs him, the Blocked list, the epic's lines and yoyo status.
func TestAFindingTheOperatorKeepsOutLeavesEveryList(t *testing.T) {
	t.Parallel()
	const (
		found    = "report-3f2ac1904e6b48d0b5e7c2a10d9f4a77"
		question = "report-0000000000000000000000000000000a"
	)
	b := newStateBench(t)
	b.status(stateOther, "open")
	b.entry.Pieces = []epicprogress.Piece{
		{WorkItemID: stateOther, From: epicprogress.FromFinding(found), Finding: found, Judgment: "judgment-3", At: hours(1), WithSource: true, Question: question,
			Outcome: &epicprogress.Outcome{At: hours(1), Answer: epicprogress.AnswerOutside, Why: "nothing in it asks for a new dashboard", Session: "session-3"}},
	}
	asks := func(standing Standing) bool {
		for _, group := range standing.BlockedGroups {
			for _, entry := range group.Entries {
				if strings.Contains(entry.Identity, question) {
					return true
				}
			}
		}
		return slices.ContainsFunc(standing.NeedsHuman, func(waiting Attention) bool { return waiting.WorkItemID == stateOther }) ||
			len(standing.Epics.Open[0].Findings) != 0 || strings.Contains(standing.RenderLines()+standing.RenderBlocked(true), question)
	}
	if !asks(b.standing()) {
		t.Fatal("the question is not asked before he answers")
	}
	b.remove(stateOther, hours(2))
	if standing := b.standing(); asks(standing) {
		t.Errorf("after his no the question is still listed:\n%s%s", standing.RenderLines(), standing.RenderBlocked(true))
	}
}

// Status shows a build piece of a member's landed design that joined among the
// items joined without the operator, with its member, document and build piece;
// and one that did not join as his own decision, naming the same.
func TestStatusShowsABuildPieceThatJoinedAndOneItAsksTheOperatorAbout(t *testing.T) {
	t.Parallel()
	const (
		question = "report-0000000000000000000000000000000b"
		commit   = "4a94b9fc33c7979a152b0f4f811a79a53115bd65"
	)
	built := func(name string) *epicprogress.BuildPiece {
		return &epicprogress.BuildPiece{Member: stateOne, Document: "retry-design", Path: "docs/designs/retry-design.md", Commit: commit, Name: name}
	}
	b := newStateBench(t)
	b.status(statePiece, "open")
	b.status(stateOther, "open")
	b.entry.Joined = []epicprogress.Joined{
		{WorkItemID: statePiece, From: stateOne, Judgment: "judgment-1: the member asks for bounded retries", Session: "session-1", At: hours(1)},
	}
	b.entry.Pieces = []epicprogress.Piece{
		{WorkItemID: statePiece, From: stateOne, Build: built("Bound the retry loop"), Judgment: "judgment-1", At: hours(1), WithSource: true,
			Outcome: &epicprogress.Outcome{At: hours(1), Answer: epicprogress.AnswerInside, Why: "the member asks for bounded retries", Session: "session-1"}},
		{WorkItemID: stateOther, From: stateOne, Build: built("Add a retry dashboard"), Judgment: "judgment-2", At: hours(1), WithSource: true, Question: question,
			Outcome: &epicprogress.Outcome{At: hours(1), Answer: epicprogress.AnswerOutside, Why: "nothing the operator named asks for a dashboard", Session: "session-2"}},
	}
	standing := b.standing()
	epic := standing.Epics.Open[0].EpicStanding
	wantSaid(t, epic.render(),
		"Joined without you: 1 of the 12 that may",
		statePiece+`, the build piece "Bound the retry loop" of retry-design, for member `+stateOne+", read at commit 4a94b9fc33c7, that the Lead Product Manager admitted",
		"the member asks for bounded retries",
		"Asked you in "+question+": "+stateOther+`, admitted to carry out the build piece "Add a retry dashboard" of retry-design, for member `+stateOne+", did not join",
		"a reviewer that wrote neither it nor the document judged that the epic does not ask for it",
		"`yoyo epic add "+stateEpic+" "+stateOther+"` puts it in")
	if slices.ContainsFunc(epic.Waits, func(wait EpicWait) bool { return wait.WorkItemID == stateOther }) {
		t.Errorf("the epic waits on the build piece that did not join: %+v", epic.Waits)
	}
	at := slices.IndexFunc(standing.NeedsHuman, func(waiting Attention) bool { return waiting.WorkItemID == stateOther })
	if at < 0 || !standing.NeedsHuman[at].Mover.IsOperator() || !strings.Contains(standing.NeedsHuman[at].OperatorAction.FoundBy, "build piece") {
		t.Fatalf("what needs the operator is %+v", standing.NeedsHuman)
	}
}

// How many have joined and how many may are said for the epic as it stands: beside
// what joined, and in the question about a finding turned away for the limit, which
// is not asked while there is room for the finding to be judged.
func TestStatusSaysHowManyMayJoinTheEpicAsItStands(t *testing.T) {
	t.Parallel()
	const found, question = "report-3f2ac1904e6b48d0b5e7c2a10d9f4a77", "report-0000000000000000000000000000000a"
	b := newStateBench(t)
	b.status(stateOther, "open")
	add := func(from, to int) {
		for at := from; at < to; at++ {
			_, err := operatorOf(t, b.root).Add(stateEpic, fmt.Sprintf("yoyodyne-more.%d", at), hours(1))
			b.must(err)
		}
	}
	join := func(count int) {
		for at := len(b.entry.Joined); at < count; at++ {
			b.entry.Joined = append(b.entry.Joined, epicprogress.Joined{WorkItemID: fmt.Sprintf("yoyodyne-ep.1.%d", at+1), From: stateOne, Judgment: "judgment: it is asked for", Session: "session", At: hours(1)})
		}
	}
	join(12)
	b.entry.Pieces = []epicprogress.Piece{{WorkItemID: stateOther, From: epicprogress.FromFinding(found), Finding: found, Judgment: "judgment-3", At: hours(1), WithSource: true, Question: question,
		Outcome: &epicprogress.Outcome{At: hours(1), Answer: epicprogress.AnswerLimit, Why: "12 pieces have joined, which is the most that may"}}}
	asked := func() (string, bool) {
		for _, waiting := range b.standing().NeedsHuman {
			if waiting.WorkItemID == stateOther {
				return waiting.OperatorAction.Step.Question, true
			}
		}
		return "", false
	}
	wantSaid(t, b.standing().Epics.Open[0].EpicStanding.render(), "Joined without you: 12 of the 12 that may")
	if says, found := asked(); !found || !strings.Contains(says, "12 pieces have joined the epic without the operator, and 12 is the most that may") {
		t.Errorf("he is asked %q", says)
	}
	add(2, 8)
	wantSaid(t, b.standing().Epics.Open[0].EpicStanding.render(), "Joined without you: 12 of the 16 that may", "waits to be judged")
	if says, found := asked(); found {
		t.Errorf("he is asked %q while there is room", says)
	}
	join(16)
	if says, found := asked(); !found || !strings.Contains(says, "16 pieces have joined the epic without the operator, and 16 is the most that may") {
		t.Errorf("once that room is taken he is asked %q", says)
	}
}
