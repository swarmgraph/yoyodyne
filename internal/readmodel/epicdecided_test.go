package readmodel

import (
	"context"
	"errors"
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
		"working":                            {func(run *runstate.State) { run.Status = runstate.StatusRunning }, ""},
		"merge queue":                        {queued(runstate.StatusSucceeded, "entry"), "is in the merge queue"},
		"admitted, its run still ending":     {queued(runstate.StatusRunning, "entry"), "is in the merge queue"},
		"handed back, its run working again": {queued(runstate.StatusRunning, handedBackEntry), ""},
		"handed back, its run not yet told":  {queued(runstate.StatusSucceeded, handedBackEntry), ""},
		"landed":                             {func(run *runstate.State) { run.Integration = &runstate.Integration{} }, "has landed"},
		"landed here, its merge dropped": {func(run *runstate.State) {
			run.Integration, run.PullRequest, run.MergeDrop = &runstate.Integration{}, &runstate.PullRequest{Number: 7}, &runstate.MergeDrop{}
		}, "has landed"},
		"GitHub has it queued": {throughPullRequest(runstate.PullRequest{MergeQueued: true}), "is waiting for GitHub to merge it"},
		"GitHub merged it":     {throughPullRequest(runstate.PullRequest{Merged: true}), "has landed"},
		"being landed": {func(run *runstate.State) {
			throughPullRequest(runstate.PullRequest{})(run)
			run.Status = runstate.StatusRunning
		}, "is being landed"},
		"handed back for a fresh run": {throughPullRequest(runstate.PullRequest{HandedBack: &runstate.PublicationHandBack{At: hours(1)}}), ""},
		"its merge was dropped": {func(run *runstate.State) {
			throughPullRequest(runstate.PullRequest{})(run)
			run.MergeDrop = &runstate.MergeDrop{}
		}, ""},
		"nothing asked for its merge": {throughPullRequest(runstate.PullRequest{}), ""},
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

// A pull request handed back gives the item to a fresh run, and that run's own
// place in the merge queue is what then refuses the stopping.
func TestAFreshRunOfAHandedBackChangeAnswersForIt(t *testing.T) {
	t.Parallel()
	b := newStateBench(t)
	b.sources.Remains = targetBranch{}
	b.run(statePiece, 1, throughPullRequest(runstate.PullRequest{HandedBack: &runstate.PublicationHandBack{At: hours(1)}}))
	b.run(statePiece, 2, queued(runstate.StatusSucceeded, "entry"))
	b.standing()
	sources := b.sources
	said, err := ItemLandings{Sources: func() Sources { return sources }}.PastStopping(context.Background(), b.items[statePiece])
	if err != nil || !strings.Contains(said, "is in the merge queue") {
		t.Errorf("%q, %v", said, err)
	}
}

// A merge queue that cannot be read refuses the stopping rather than allowing it.
func TestAnUnreadableMergeQueueStopsNothing(t *testing.T) {
	t.Parallel()
	b := newStateBench(t)
	b.sources.Remains = targetBranch{}
	b.run(statePiece, 1, queued(runstate.StatusRunning, unreadEntry))
	b.standing()
	sources := b.sources
	if said, err := (ItemLandings{Sources: func() Sources { return sources }}).PastStopping(context.Background(), b.items[statePiece]); err == nil {
		t.Errorf("%q, and no error", said)
	}
}

const handedBackEntry, unreadEntry = "handed-back", "unread"

// queued is a run that records its admission as the entry named.
func queued(status runstate.Status, entry string) func(*runstate.State) {
	return func(run *runstate.State) {
		run.Status, run.MergeQueue = status, &runstate.MergeQueueAdmissionRecord{EntryID: entry}
	}
}

// MergeQueueHolds answers for the entries queued names.
func (r runsOfItems) MergeQueueHolds(admitted runstate.MergeQueueAdmissionRecord, _ string) (bool, error) {
	if admitted.EntryID == unreadEntry {
		return false, errors.New("the queue's record is damaged")
	}
	return admitted.EntryID != handedBackEntry, nil
}

// throughPullRequest is a run whose change lands only by GitHub merging its pull
// request, which stands as given.
func throughPullRequest(published runstate.PullRequest) func(*runstate.State) {
	return func(run *runstate.State) {
		published.Number = 7
		run.Integration, run.PullRequest = &runstate.Integration{ThroughPullRequest: true}, &published
	}
}
