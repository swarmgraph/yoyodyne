package readmodel

import (
	"context"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func decidedBy(role domain.AgentRole, answer epicprogress.Answer, at int, why string) *epicprogress.Outcome {
	return &epicprogress.Outcome{At: hours(at), Answer: answer, Why: why, Session: "conversation chat-1, turn 7", Role: role}
}

// A piece a role stopped holds the epic no longer, and status names who decided
// each piece and why, and how many have joined with the stopped one counted.
func TestAnEpicIsDeliveredWithoutAStoppedPieceAndStatusSaysWhoStoppedIt(t *testing.T) {
	t.Parallel()
	b := newStateBench(t)
	b.landed(stateOne, stateTwo)
	b.join(statePiece, stateOne, hours(2))
	asked := epicprogress.Piece{WorkItemID: statePiece, From: stateOne, Judgment: "judgment-1", At: hours(1), WithSource: true, Digest: epicprogress.TextDigest(b.items[statePiece]),
		Outcome: decidedBy(domain.RoleDevelopmentManager, epicprogress.AnswerInside, 2, "the member needs it")}
	b.entry.Pieces = []epicprogress.Piece{asked}
	b.check(epicprogress.FoundAllMet, hours(4))
	b.ready = []string{statePiece}
	wantSaid(t, b.wants(EpicWorking).render(), statePiece+", split by the development manager from "+stateOne+", decided in by the development manager in conversation chat-1, turn 7 at ", ": the member needs it")

	asked.Earlier = []epicprogress.EarlierJudgment{{Judgment: asked.Judgment, Digest: asked.Digest, Outcome: *asked.Outcome}}
	asked.Judgment, asked.Outcome = "judgment-2", decidedBy(domain.RoleProductManager, epicprogress.AnswerOutside, 5, "it is not worth a run")
	left := epicprogress.Piece{WorkItemID: stateOther, From: stateOne, Judgment: "judgment-3", At: hours(1), WithSource: true,
		Outcome: decidedBy(domain.RoleProductManager, epicprogress.AnswerOutside, 5, "nothing asks for it")}
	b.entry.Pieces = []epicprogress.Piece{asked, left}
	wantSaid(t, b.wants(EpicIntegrated).render(), "Joined without you: 1 of the 12 that may",
		"stopped, so it starts nothing, the epic is delivered without it and it still counts, decided out by the Lead Product Manager in conversation chat-1, turn 7 at ", ": it is not worth a run",
		"Left out of the epic, so it starts nothing: "+stateOther, ": nothing asks for it")
}

// The correction a stopped or left-out piece was to give is owed by another.
func TestACorrectionARoleLeftOutIsOwedAgain(t *testing.T) {
	t.Parallel()
	entry := epicprogress.Entry{Pieces: []epicprogress.Piece{{WorkItemID: statePiece, Outcome: decidedBy(domain.RoleProductManager, epicprogress.AnswerOutside, 1, "no")}}}
	wait := correctionOwed(entry, epicprogress.Check{ID: "check-1", Owed: &epicprogress.Correction{Missing: "a page", Piece: statePiece}}, open)
	if wait.Owner != MoverDevelopmentManager || !strings.Contains(wait.Says, "in place of "+statePiece+", which a role decided is out of the epic") {
		t.Errorf("wait = %+v", wait)
	}
}

// Stopping asks whether the change is past stopping: landed, being merged, or in
// the merge queue.
func TestAChangeInTheMergeQueueOrLandedIsPastStopping(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		run  func(*runstate.State)
		want string
	}{
		"working":     {func(run *runstate.State) { run.Status = runstate.StatusRunning }, ""},
		"merge queue": {func(run *runstate.State) { run.MergeQueue = &runstate.MergeQueueAdmissionRecord{} }, "is in the merge queue"},
		"landed":      {func(run *runstate.State) { run.Integration = &runstate.Integration{} }, "has landed"},
	} {
		b := newStateBench(t)
		b.sources.Remains = targetBranch{}
		b.run(statePiece, 1, test.run)
		b.standing()
		sources := b.sources
		said, err := ItemLandings{Sources: func() Sources { return sources }}.PastStopping(context.Background(), b.items[statePiece])
		if err != nil || (said == "") != (test.want == "") || !strings.Contains(said, test.want) {
			t.Errorf("%s: %q, %v; want %q", name, said, err, test.want)
		}
	}
}
