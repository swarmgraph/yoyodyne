package readmodel

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// overviewWaiting is the first version of the overview the architect wrote in
// her conversation long ago, answering the member given, which its kind keeps
// waiting for the operator's approval whatever the setting for designs says.
func overviewWaiting(answers string, age time.Duration) runstate.PendingWrite {
	return runstate.PendingWrite{
		ID: "document-5441.1", Turn: 5441, WrittenAt: moment.Add(-age), Action: "create", Artifact: "overview", Kind: "overview",
		Title: "Yoyodyne: what it is", Directory: "docs", Body: strings.Repeat("The overview. ", 100),
		Reason: "first version of the overview", Answers: []string{answers},
	}
}

// architectsConversation is the architect's conversation holding the writes.
func architectsConversation(writes ...runstate.PendingWrite) runstate.Conversation {
	return runstate.Conversation{ConversationID: "chat-arch", Agent: "architect", Role: domain.RoleArchitect, PendingWrites: writes}
}

// A document the architect wrote weeks ago that waits only on the operator's
// approval is put in front of him while epic mode is on, though it names no
// work item and no pass of hers is woken for it: in his group of the Blocked
// list with the approve and decline it takes, in the summary's "Needs your
// decision", and on the needs-a-human line under the decisions that need his
// hand, never counted outside the open epics. Its line names the write, the
// document, how long it has waited, and how much of the conversation's room
// for waiting documents the ones waiting on him take. The member it answers is
// held by nothing else, so it is said to wait on the operator rather than on
// the architect, and wakes no role.
func TestAnOldArchitectDocumentWaitingOnApprovalIsPutToTheOperator(t *testing.T) {
	t.Parallel()
	b := newStateBench(t)
	b.landed(stateOne)
	b.set(stateTwo, func(item *beads.WorkItem) { item.Labels = []string{domain.NeedsDesignLabel} })
	conversations := b.sources.Conversations.(loggedConversations)
	conversations.recorded = append(conversations.recorded, architectsConversation(overviewWaiting(stateTwo, 30*24*time.Hour)))
	b.sources.Conversations = conversations

	standing := b.standing()
	var document *Attention
	for at, entry := range standing.NeedsHuman {
		if entry.Kind == AttentionDocumentApproval {
			document = &standing.NeedsHuman[at]
		}
	}
	if document == nil {
		t.Fatalf("needs a human = %+v, want the waiting overview", standing.NeedsHuman)
	}
	if document.Mover != MoverArchitect || !document.Ownership.NeedsHand() || document.Ownership.Hand.Need != ownership.HandDocumentConfirmation {
		t.Fatalf("the overview resolves to %s with %+v, want the architect's decision needing the operator's hand", document.Mover, document.Ownership)
	}
	if document.OutsideEpics {
		t.Fatal("the overview is marked outside the open epics, so the line leaves it out")
	}
	what := document.What()
	for _, want := range []string{"document-5441.1", "a new overview document overview", "the design or ruling for " + stateTwo, localMoment(moment.Add(-30 * 24 * time.Hour)), "ago",
		"the documents waiting on a person take 1 of its 8 places for waiting documents, 1 taken in all, and 2 KB of the 512 KB it may keep, 2 KB in all"} {
		if !strings.Contains(what, want) {
			t.Errorf("what = %q, want it to say %q", what, want)
		}
	}
	if room := document.DocumentApproval.Room; room == nil || room.Places != 1 || room.Limit != runstate.MaxPendingWrites || room.Bytes != 1400 || room.LimitBytes != runstate.MaxPendingWriteStoredBytes {
		t.Errorf("room = %+v, want the one document's place and bytes against the conversation's limits", room)
	}

	// His group of the Blocked list carries it with both answers, and the group
	// outside the open epics does not.
	identity := string(ProblemBlocked) + ":" + attentionIdentity(*document)
	yours := groupOf(t, standing.BlockedGroups, BlockedYours)
	found := false
	for _, entry := range yours.Entries {
		if entry.Identity == identity {
			found = true
			if entry.Step == nil || len(entry.Step.Answers) != 2 || !strings.Contains(entry.Step.Answers[0].Command, `yoyo agent chat architect --message "approve document-5441.1"`) {
				t.Errorf("step = %+v, want approving and declining it in the architect's conversation", entry.Step)
			}
		}
	}
	if !found {
		t.Errorf("his group = %+v, want the overview in it", yours)
	}
	for _, group := range standing.BlockedGroups {
		for _, entry := range group.Entries {
			if group.Key != BlockedYours && entry.Identity == identity {
				t.Errorf("the overview is also in %s", group.Key)
			}
		}
	}

	// The summary's "Needs your decision" names it, which is the dashboard's
	// first section too.
	_, decisions := summarizeWaiting(SummaryInputs{Standing: &standing}, moment, summaryNames{})
	named := false
	for _, entry := range decisions.Entries {
		named = named || strings.Contains(entry.Says, "document-5441.1")
	}
	if !named {
		t.Errorf("needs your decision = %+v, want the overview", decisions.Entries)
	}
	if rendered := standing.renderNeedsHuman(); !strings.Contains(rendered[strings.Index(rendered, NeedsYourHand):], "document-5441.1") {
		t.Errorf("the line:\n%s\nwant the overview under %q", rendered, NeedsYourHand)
	}

	// The member it answers waits on the operator, not on the architect.
	if waits := designWaitsIn(standing.FactoryProblems); len(waits) != 0 {
		t.Errorf("factory problems waiting on design = %+v, want the member whose design is written left off", waits)
	}
	if holds := designHoldsIn(standing); len(holds) != 0 {
		t.Errorf("not startable for want of design = %v, want the member whose design is written left out", holds)
	}
	epic := b.wants(EpicWaitsOnOperator, "Waiting on the operator: Title "+stateTwo+" ("+stateTwo+") has its design or ruling written: document-5441.1")
	for _, wait := range epic.Waits {
		if !wait.Owner.IsOperator() {
			t.Errorf("wait %+v is not the operator's", wait)
		}
	}
	for _, event := range EpicWakeEvents(standing.Epics, standing.Epics.record, standing.Epics.view, nil, nil) {
		if event.Item() == stateTwo {
			t.Errorf("event %+v wakes a role for a member only the operator can move", event)
		}
	}
}

// Room counts only the documents waiting on a person against the
// conversation's limits, beside everything the conversation keeps: a document
// the harness confirms by itself takes a place and bytes in all, and none of
// the operator's.
func TestRoomCountsWhatWaitsOnAPersonBesideEverythingWaiting(t *testing.T) {
	t.Parallel()
	mine := overviewWaiting("yoyodyne-x", time.Hour)
	harness := waitingDesign("document-7.1", time.Hour)
	confirms := func(write runstate.PendingWrite) bool { return write.ID == harness.ID }
	room := roomOf([]runstate.PendingWrite{mine, harness}, confirms)
	if room.Places != 1 || room.Taken != 2 || room.Bytes != len(mine.Body) || room.TakenBytes != len(mine.Body)+len(harness.Body) {
		t.Fatalf("room = %+v, want one place and its body of two", room)
	}
	if said := room.says(); !strings.Contains(said, "take 1 of its 8 places for waiting documents, 2 taken in all") {
		t.Fatalf("says %q", said)
	}
}
