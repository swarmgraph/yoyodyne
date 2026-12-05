package readmodel

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// answeringRuns is a run store that also lists the document runs answering one
// item, as *runstate.Store does from its index: by what each document answers,
// never by the code it covers.
type answeringRuns struct {
	runsOfItems
	documents []runstate.State
}

func (a answeringRuns) DocumentRunsAnswering(workItemID string) ([]runstate.State, error) {
	var answering []runstate.State
	for _, run := range a.documents {
		if run.Document != nil && slices.Contains(run.Document.AnsweredItems(), workItemID) {
			answering = append(answering, run)
		}
	}
	return answering, nil
}

const (
	rulingDocument = "blocked-list-groups"
	rulingWrite    = "document-5.1"
)

// documentRun is the run that published a ruling answering the second member
// and landed it on main as mergeCommit, as the change given leaves it.
func (b *stateBench) documentRun(change func(*runstate.State)) {
	publication := runstate.DocumentPublication{
		Candidate:      artifact.ConfirmedDocument{Artifact: artifact.Artifact{ID: rulingDocument}},
		ConversationID: "chat-architect", WriteID: rulingWrite, Answers: []string{stateTwo},
	}
	run := runstate.State{RunID: "run-document", WorkItemID: "run-document", Status: runstate.StatusSucceeded, StartedAt: hours(1), TargetBranch: "main",
		Document: &publication, Integration: &runstate.Integration{TargetBranch: "main", TargetCommit: mergeCommit}}
	change(&run)
	b.documents = append(b.documents, run)
}

// logged adds a document event to the conversation's log.
func (b *stateBench) logged(kind execution.EventType, at time.Time, payload any) {
	b.t.Helper()
	encoded, err := json.Marshal(payload)
	b.must(err)
	conversations := b.sources.Conversations.(loggedConversations)
	conversations.events = append(conversations.events, execution.Event{Type: kind, Timestamp: at, Payload: encoded})
	b.sources.Conversations = conversations
}

// drafted is the ruling as its conversation logged it when it was written.
func (b *stateBench) drafted(answers ...string) {
	b.logged(execution.EventDocumentDrafted, hours(1), map[string]any{"id": rulingWrite, "write": map[string]any{"answers": answers, "reason": "the ruling"}})
}

// landedByHand is the conversation's record of the ruling landing with no run.
func (b *stateBench) landedByHand(at time.Time) {
	b.logged(execution.EventDocumentLanded, at, map[string]any{"write_id": rulingWrite, "artifact": rulingDocument, "branch": "main", "commit": mergeCommit, "by": "harness"})
}

// A closed ruling member is done when a document answering it has landed, through
// its publishing run or as its conversation recorded with no run, and status
// names the document and the commit. A document written and not landed, one that
// only covers the member's code, and no document at all leave it with the Lead
// Product Manager as now.
func TestAClosedRulingMemberIsDoneWhenADocumentAnsweringItHasLanded(t *testing.T) {
	t.Parallel()
	member := "Title " + stateTwo + " (" + stateTwo + ")"
	byRun := member + " is done: its document " + rulingDocument + " landed on main as commit " + shortCommit(mergeCommit) + ", published by run run-document"
	byConversation := member + " is done: its document " + rulingDocument + " landed on main as commit " + shortCommit(mergeCommit) + ", as conversation chat-1 recorded it"
	notLanded := "Waiting on the Lead Product Manager: " + member + " was closed without its change having landed"
	for name, test := range map[string]struct {
		given  func(*stateBench)
		branch targetBranch
		want   EpicState
		says   []string
	}{
		"its ruling landed through its publishing run": {func(b *stateBench) { b.documentRun(func(*runstate.State) {}) },
			targetBranch{mergeCommit: true}, EpicIntegrated, []string{byRun}},
		"its ruling landed with no run of its own": {func(b *stateBench) { b.drafted(stateTwo); b.landedByHand(hours(1)) },
			targetBranch{}, EpicIntegrated, []string{byConversation}},
		"its ruling was tied to it after it was written, and landed with no run": {func(b *stateBench) {
			b.drafted()
			b.logged(execution.EventDocumentTied, hours(1), map[string]any{"write_id": rulingWrite, "tied_to": []string{stateTwo}})
			b.landedByHand(hours(1))
		}, targetBranch{}, EpicIntegrated, []string{byConversation}},
		"its ruling is written and waits in the merge queue": {func(b *stateBench) {
			b.documentRun(func(run *runstate.State) { run.Integration = nil })
			saved := b.sources.Conversations.(loggedConversations)
			saved.recorded[0].PendingWrites = append(saved.recorded[0].PendingWrites,
				runstate.PendingWrite{ID: rulingWrite, Artifact: rulingDocument, Answers: []string{stateTwo}, Reason: "the ruling"})
			b.sources.Conversations = saved
		}, targetBranch{mergeCommit: true}, EpicWorking, []string{notLanded, "its document written and not landed yet: " + rulingDocument + " (" + rulingWrite + ")"}},
		"its ruling's recorded landing commit is not on main": {func(b *stateBench) { b.documentRun(func(*runstate.State) {}) },
			targetBranch{}, EpicWorking, []string{notLanded}},
		"its ruling landed in the companion intent repository": {func(b *stateBench) {
			b.documentRun(func(run *runstate.State) { run.Repository = runstate.RepositoryIntent })
		}, targetBranch{}, EpicIntegrated, []string{byRun}},
		"the landed document only covers its code": {func(b *stateBench) {
			b.documentRun(func(run *runstate.State) { run.Document.Answers, run.Document.Covering = nil, []string{stateTwo} })
		}, targetBranch{mergeCommit: true}, EpicWorking, []string{notLanded}},
		"the landed document answers only the epic": {func(b *stateBench) {
			b.documentRun(func(run *runstate.State) { run.Document.Answers = []string{stateEpic} })
		}, targetBranch{mergeCommit: true}, EpicWorking, []string{notLanded}},
		"no document answers it, whatever its close reason says": {func(b *stateBench) {
			b.set(stateTwo, func(item *beads.WorkItem) {
				item.CloseReason = "its design blocked-list-groups landed on main at 62439a85"
			})
		}, targetBranch{mergeCommit: true}, EpicWorking, []string{notLanded}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newStateBench(t)
			b.sources.Remains = test.branch
			b.landed(stateOne)
			b.status(stateTwo, "closed")
			test.given(b)
			b.check(epicprogress.FoundAllMet, hours(2))
			standing := b.wants(test.want, test.says...)
			if done := test.want == EpicIntegrated; done != (len(standing.Landed) == 1) {
				t.Errorf("the members named done by a landed change are %+v, want one only where it is done", standing.Landed)
			}
		})
	}
}

// An ended epic counts a document answering a member only where it had landed by
// the time the operator ended the epic.
func TestAnEndedEpicCountsADocumentOnlyWhereItLandedBeforeTheEnd(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		landed time.Time
		want   EpicState
	}{
		"landed before the end": {hours(1), EpicIntegrated},
		"landed after the end":  {hours(4), EpicCancelled},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newStateBench(t)
			b.sources.Remains = targetBranch{}
			b.landed(stateOne)
			b.status(stateTwo, "closed")
			b.set(stateTwo, func(item *beads.WorkItem) { item.ClosedAt = hours(1) })
			b.drafted(stateTwo)
			b.landedByHand(test.landed)
			b.deliver(hours(2))
			b.end(hours(3))
			b.wants(test.want)
		})
	}
}
