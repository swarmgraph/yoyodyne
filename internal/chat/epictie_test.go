package chat

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
)

const (
	tiedEpic   = "yoyodyne-lssw"
	tiedMember = "yoyodyne-9f8d.43"
	delivering = "yoyodyne-y7r2"
)

// itemLandings answers each item's own landed change from a table, standing in
// for the reading epic status makes (readmodel.ItemLandings).
type itemLandings map[string]readmodel.EpicLandedCommit

func (l itemLandings) LandedChange(_ context.Context, item beads.WorkItem) (readmodel.EpicLandedCommit, bool, error) {
	found, landed := l[item.ID]
	return found, landed, nil
}

// recordedTies keeps each tie it is asked to write, and refuses with refusal
// where one is set, as the progress store refuses a member in no open epic.
type recordedTies struct {
	ties    []epicprogress.Tie
	refusal error
}

func (r *recordedTies) Tie(tie epicprogress.Tie) error {
	if r.refusal != nil {
		return r.refusal
	}
	r.ties = append(r.ties, tie)
	return nil
}

// closeWith has the Lead Product Manager give one close naming the item that
// delivered the member, and answers the action's outcome.
func closeWith(t *testing.T, tracker *fakeTracker, ties EpicTies, landings ItemLandings, action string) TrackerOutcome {
	t.Helper()
	provider := &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "session-1", FinalText: trackerReply("Closing the split.", action)},
		{SessionID: "session-1", FinalText: "Done."},
	}}
	options := testOptions(t, provider)
	options.Tracker, options.EpicTies, options.ItemLandings = tracker, ties, landings
	reply, err := openTestSession(t, options).Send(context.Background(), "Close the waiting-guide split.")
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if len(reply.Actions) != 1 {
		t.Fatalf("actions = %+v, want one", reply.Actions)
	}
	return reply.Actions[0]
}

func tieTracker(memberStatus, deliveringStatus string) *fakeTracker {
	return &fakeTracker{items: map[string]beads.WorkItem{
		tiedMember: {ID: tiedMember, Title: "Split the guide on waiting", Status: memberStatus},
		delivering: {ID: delivering, Title: "Split the guide on waiting out a provider", Status: deliveringStatus},
	}}
}

const closeDeliveredBy = `{"action":"close","id":"` + tiedMember + `","delivered_by":"` + delivering + `","reason":"its guide split reached main under ` + delivering + `"}`

var onMain = itemLandings{delivering: {WorkItemID: delivering, RunID: "run-y7r2", Commit: "4c7ef195", Branch: "main"}}

// A close naming an item whose own change is on main records the tie first and
// then closes the member, naming that change.
func TestACloseNamingTheItemThatDeliveredItRecordsTheTieAndCloses(t *testing.T) {
	t.Parallel()
	tracker, ties := tieTracker("open", "closed"), &recordedTies{}
	outcome := closeWith(t, tracker, ties, onMain, closeDeliveredBy)
	if outcome.Failure != "" || len(tracker.closed) != 1 || len(ties.ties) != 1 {
		t.Fatalf("outcome %+v, closed %v, ties %+v; want the tie recorded and the member closed", outcome, tracker.closed, ties.ties)
	}
	tie := ties.ties[0]
	if tie.Member != tiedMember || tie.DeliveredBy != delivering || tie.Commit != "4c7ef195" || tie.Branch != "main" ||
		tie.Conversation == "" || !strings.Contains(tie.Reason, "reached main") {
		t.Errorf("the tie written is %+v", tie)
	}
	if !strings.Contains(tracker.closed[0][1], "Closed as delivered by "+delivering) {
		t.Errorf("the closure recorded %q", tracker.closed[0][1])
	}
	if !strings.Contains(outcome.Summary, "closed "+tiedMember+" as delivered by "+delivering+", whose own change is commit 4c7ef195 on main") {
		t.Errorf("summary = %q", outcome.Summary)
	}
}

// On a member already closed the tie is recorded and nothing is closed again.
func TestACloseNamingTheItemThatDeliveredAClosedMemberRecordsTheTieAlone(t *testing.T) {
	t.Parallel()
	tracker, ties := tieTracker("closed", "closed"), &recordedTies{}
	outcome := closeWith(t, tracker, ties, onMain, closeDeliveredBy)
	if outcome.Failure != "" || len(tracker.closed) != 0 || len(ties.ties) != 1 {
		t.Fatalf("outcome %+v, closed %v, ties %+v; want the tie recorded and no second close", outcome, tracker.closed, ties.ties)
	}
	if !strings.Contains(outcome.Summary, "already closed") || !strings.Contains(outcome.Summary, "nothing was closed again") {
		t.Errorf("summary = %q", outcome.Summary)
	}
}

// Every refusal leaves nothing closed and nothing recorded.
func TestACloseNamingAnItemThatCannotHaveDeliveredItIsRefused(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		tracker  *fakeTracker
		ties     EpicTies
		landings ItemLandings
		action   string
		says     string
	}{
		"its change never reached main": {tieTracker("open", "closed"), &recordedTies{}, itemLandings{}, closeDeliveredBy,
			"has no landed change of its own on its target branch"},
		// An item done only by a tie of its own, its children or an approved run
		// with no change has no landed change of its own (readmodel's
		// TestTheLandedChangeOfAnItemIsItsOwn), so it is refused the same way.
		"the item named is done only by a tie": {tieTracker("open", "closed"), &recordedTies{}, itemLandings{}, closeDeliveredBy,
			"done only by a tie of its own"},
		"the item named is still open": {tieTracker("open", "open"), &recordedTies{}, onMain, closeDeliveredBy, "is not closed"},
		"the item named does not exist": {&fakeTracker{items: map[string]beads.WorkItem{tiedMember: {ID: tiedMember, Status: "open"}}},
			&recordedTies{}, onMain, closeDeliveredBy, "could not be read"},
		"the member is in no open epic": {tieTracker("open", "closed"), &recordedTies{refusal: errors.New(tiedMember + " is in no epic the operator has not ended")},
			onMain, closeDeliveredBy, "in no epic the operator has not ended"},
		"no record of the epics is wired": {tieTracker("open", "closed"), nil, onMain, closeDeliveredBy, "no tie can be written"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			outcome := closeWith(t, test.tracker, test.ties, test.landings, test.action)
			if !strings.Contains(outcome.Failure, test.says) || len(test.tracker.closed) != 0 {
				t.Errorf("outcome %+v, closed %v; want a refusal saying %q and nothing closed", outcome, test.tracker.closed, test.says)
			}
			if recorded, ok := test.ties.(*recordedTies); ok && len(recorded.ties) != 0 {
				t.Errorf("a refused close recorded %+v", recorded.ties)
			}
		})
	}
}

// A delivered_by naming the member itself or no item is refused with the block,
// before anything is read.
func TestADeliveredByThatCannotNameAnotherItemIsRefused(t *testing.T) {
	t.Parallel()
	for by, says := range map[string]string{tiedMember: "cannot be delivered by itself", "not an id": "is not a work item's identifier"} {
		problems := errors.Join(TrackerAction{Action: actionClose, ID: tiedMember, DeliveredBy: by, Reason: "x"}.validateArguments()...)
		if problems == nil || !strings.Contains(problems.Error(), says) {
			t.Errorf("delivered_by %q is refused with %v, want %q", by, problems, says)
		}
	}
	if problems := errors.Join(TrackerAction{Action: actionClose, ID: tiedMember, Reason: "x"}.validateArguments()...); problems != nil {
		t.Errorf("a close without delivered_by is refused with %v", problems)
	}
}

// Through the progress store itself: a member of an epic the operator ended is
// refused and nothing is closed, and a member of an open one is tied and closed.
func TestACloseNamingTheItemThatDeliveredItWritesThroughTheProgressStore(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	operator, err := epicscope.ForOperator(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	named := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	if _, err := operator.Start(epicscope.Naming{Epic: tiedEpic, From: "terminal", Members: []string{tiedMember}}, named); err != nil {
		t.Fatal(err)
	}
	store, err := epicprogress.Open(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	tracker := tieTracker("open", "closed")
	if outcome := closeWith(t, tracker, store, onMain, closeDeliveredBy); outcome.Failure != "" || len(tracker.closed) != 1 {
		t.Fatalf("outcome %+v, closed %v", outcome, tracker.closed)
	}
	record, err := epicscope.Read(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	view, err := epicprogress.Read(root, "yoyodyne", record)
	if err != nil {
		t.Fatal(err)
	}
	if tie, tied := view.Tie(tiedMember); !tied || tie.DeliveredBy != delivering {
		t.Fatalf("the tie kept is %+v, %t", tie, tied)
	}

	if _, err := operator.End(tiedEpic, "", named.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	ended := tieTracker("open", "closed")
	if outcome := closeWith(t, ended, store, onMain, closeDeliveredBy); !strings.Contains(outcome.Failure, "in no epic the operator has not ended") || len(ended.closed) != 0 {
		t.Errorf("outcome %+v, closed %v; want the tie refused and nothing closed", outcome, ended.closed)
	}
}
