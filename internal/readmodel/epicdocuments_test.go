package readmodel

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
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
	rulingPath     = "docs/designs/blocked-list-groups.md"
	rulingWrite    = "document-5.1"
)

// The repository the harness wires is asked which commit first added a document.
var _ DocumentFirstLandings = (*gitworktree.Manager)(nil)

// documentHistory is the target branch as the repository answers for it, with
// the commit that first added each document's file and which commits are in
// which others' history.
type documentHistory struct {
	targetBranch
	added    map[string]string
	ancestry map[[2]string]bool
}

func (h documentHistory) FirstAdded(_ context.Context, _, path string) (string, error) {
	return h.added[path], nil
}

func (h documentHistory) CommitDescendsFrom(_ context.Context, ancestor, descendant string) (bool, error) {
	return ancestor == descendant || h.ancestry[[2]string{ancestor, descendant}], nil
}

// firstAddedBy is main holding mergeCommit, where the ruling's file was first
// added by the commit given, which the commit the document run was cut from
// holds where before is set.
func firstAddedBy(commit string, before bool) documentHistory {
	return documentHistory{targetBranch: targetBranch{mergeCommit: true}, added: map[string]string{rulingPath: commit},
		ancestry: map[[2]string]bool{{commit, cutFrom}: before}}
}

// documentRun is the run that published a ruling answering the second member,
// cut from cutFrom, and landed it on main as mergeCommit, as the change given
// leaves it.
func (b *stateBench) documentRun(change func(*runstate.State)) {
	publication := runstate.DocumentPublication{
		Candidate:      artifact.ConfirmedDocument{Artifact: artifact.Artifact{ID: rulingDocument, Path: rulingPath}},
		ConversationID: "chat-architect", WriteID: rulingWrite, Answers: []string{stateTwo},
	}
	run := runstate.State{RunID: "run-document", WorkItemID: "run-document", Status: runstate.StatusSucceeded, StartedAt: hours(1), TargetBranch: "main", BaseCommit: cutFrom,
		Document: &publication, Integration: &runstate.Integration{TargetBranch: "main", TargetCommit: mergeCommit, PreviousTargetCommit: cutFrom}}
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

// drafted is the ruling as its conversation logged it when it was written as a
// new document.
func (b *stateBench) drafted(answers ...string) {
	b.draftedAs(artifact.WriteCreate, answers...)
}

// draftedAs is the ruling as its conversation logged it when it was written
// with the action given.
func (b *stateBench) draftedAs(action artifact.WriteAction, answers ...string) {
	b.logged(execution.EventDocumentDrafted, hours(1), map[string]any{"id": rulingWrite, "write": map[string]any{"action": action, "answers": answers, "reason": "the ruling"}})
}

// landedByHand is the conversation's record of the ruling landing with no run.
func (b *stateBench) landedByHand(at time.Time) {
	b.logged(execution.EventDocumentLanded, at, map[string]any{"write_id": rulingWrite, "artifact": rulingDocument, "branch": "main", "commit": mergeCommit, "by": "harness"})
}

// A closed ruling member is done when a document answering it has first landed,
// through its publishing run or as its conversation recorded with no run, and
// status names the document and the commit. A revision of a document already on
// main, a document written and not landed, one that only covers the member's
// code, and no document at all leave it with the Lead Product Manager as now.
func TestAClosedRulingMemberIsDoneWhenADocumentAnsweringItHasLanded(t *testing.T) {
	t.Parallel()
	member := "Title " + stateTwo + " (" + stateTwo + ")"
	byRun := member + " is done: its document " + rulingDocument + " landed on main as commit " + shortCommit(mergeCommit) + ", published by run run-document"
	byConversation := member + " is done: its document " + rulingDocument + " landed on main as commit " + shortCommit(mergeCommit) + ", as conversation chat-1 recorded it"
	notLanded := "Waiting on the Lead Product Manager: " + member + " was closed without its change having landed"
	for name, test := range map[string]struct {
		given  func(*stateBench)
		branch Remains
		want   EpicState
		says   []string
	}{
		"its ruling first landed through its publishing run": {func(b *stateBench) { b.documentRun(func(*runstate.State) {}) },
			firstAddedBy(approvedHead, false), EpicIntegrated, []string{byRun}},
		"its ruling first landed through a run that recorded no commit it started from": {func(b *stateBench) {
			b.documentRun(func(run *runstate.State) { run.BaseCommit, run.Integration.PreviousTargetCommit = "", "" })
		}, firstAddedBy(mergeCommit, false), EpicIntegrated, []string{byRun}},
		"a revision of a document already on main names it": {func(b *stateBench) { b.documentRun(func(*runstate.State) {}) },
			firstAddedBy(squashCommit, true), EpicWorking, []string{notLanded}},
		"a revision names it through a run that recorded no commit it started from": {func(b *stateBench) {
			b.documentRun(func(run *runstate.State) { run.BaseCommit, run.Integration.PreviousTargetCommit = "", "" })
		}, firstAddedBy(squashCommit, false), EpicWorking, []string{notLanded}},
		"the document was first added by another change after the run began": {func(b *stateBench) {
			b.documentRun(func(run *runstate.State) { run.Integration.PreviousTargetCommit = rebasedTip })
		}, documentHistory{targetBranch: targetBranch{mergeCommit: true}, added: map[string]string{rulingPath: squashCommit},
			ancestry: map[[2]string]bool{{squashCommit, rebasedTip}: true}}, EpicWorking, []string{notLanded}},
		"a retire of the document names it": {func(b *stateBench) {
			b.documentRun(func(run *runstate.State) { run.Document.Candidate.From = "docs/designs/old.md" })
		}, firstAddedBy(approvedHead, false), EpicWorking, []string{notLanded}},
		"the repository cannot say which commit first added its ruling": {func(b *stateBench) { b.documentRun(func(*runstate.State) {}) },
			targetBranch{mergeCommit: true}, EpicWorking, []string{notLanded}},
		"its ruling landed with no run of its own": {func(b *stateBench) { b.drafted(stateTwo); b.landedByHand(hours(1)) },
			targetBranch{}, EpicIntegrated, []string{byConversation}},
		"a revision landed with no run of its own names it": {func(b *stateBench) {
			b.draftedAs(artifact.WriteRevise, stateTwo)
			b.landedByHand(hours(1))
		}, targetBranch{}, EpicWorking, []string{notLanded}},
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
		}, firstAddedBy(approvedHead, false), EpicWorking, []string{notLanded, "its document written and not landed yet: " + rulingDocument + " (" + rulingWrite + ")"}},
		"its ruling's recorded landing commit is not on main": {func(b *stateBench) { b.documentRun(func(*runstate.State) {}) },
			documentHistory{targetBranch: targetBranch{}, added: map[string]string{rulingPath: approvedHead}}, EpicWorking, []string{notLanded}},
		"its ruling first landed in the companion intent repository": {func(b *stateBench) {
			b.documentRun(func(run *runstate.State) { run.Repository = runstate.RepositoryIntent })
		}, targetBranch{}, EpicIntegrated, []string{byRun}},
		"a revision landed in the companion intent repository names it": {func(b *stateBench) {
			b.documentRun(func(run *runstate.State) {
				run.Repository, run.Document.Candidate.Before = runstate.RepositoryIntent, "the identity of the copy it revised"
			})
		}, targetBranch{}, EpicWorking, []string{notLanded}},
		"the landed document only covers its code": {func(b *stateBench) {
			b.documentRun(func(run *runstate.State) { run.Document.Answers, run.Document.Covering = nil, []string{stateTwo} })
		}, firstAddedBy(approvedHead, false), EpicWorking, []string{notLanded}},
		"the landed document answers only the epic": {func(b *stateBench) {
			b.documentRun(func(run *runstate.State) { run.Document.Answers = []string{stateEpic} })
		}, firstAddedBy(approvedHead, false), EpicWorking, []string{notLanded}},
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

// approvedWith is a write of the Lead Product Manager's that only approved a
// document already on main, as the brief's placement did: what it answers names
// the epic, its short header's changed line names an earlier revision's item,
// and the approval it recorded, newer than that revision, has the reason given.
func approvedWith(reason string) func(*runstate.State) {
	return func(run *runstate.State) {
		run.Document.Owner, run.Document.Answers = domain.RoleProductManager, []string{stateEpic}
		run.Document.Candidate.Before = "the identity of the copy it approved"
		run.Document.Candidate.Artifact.Base = &artifact.Summary{Revision: 5,
			Changed:  artifact.Revision{Action: artifact.ActionAmended, By: domain.RoleProductManager, At: hours(-1), Reason: "yoyodyne-other: an earlier revision"},
			Approved: &artifact.Approval{Revision: 5, By: artifact.ApproverProductManager, At: hours(1), Reason: reason}}
	}
}

// A member a role's conversation carries is finished by any landed write of
// that role answering it, a revision included, whether the member was closed
// before or after the write landed. A write answers it where its owner named
// it, or where the write's reason, or an approval the write recorded, opens
// with it, and not where a reason only mentions it later (yoyodyne-cm05). A
// write of another role still has to be a first landing, a write not landed
// finishes nothing, and a developer's member stays under the first-landing rule
// whole (yoyodyne-0qni).
func TestAMemberAConversationCarriesIsDoneWhenARevisionOfItsRoleLands(t *testing.T) {
	t.Parallel()
	member := "Title " + stateTwo + " (" + stateTwo + ")"
	byRun := member + " is done: its revision of document " + rulingDocument + " landed on main as commit " + shortCommit(mergeCommit) + ", published by run run-document"
	byConversation := member + " is done: its revision of document " + rulingDocument + " landed on main as commit " + shortCommit(mergeCommit) + ", as conversation chat-1 recorded it"
	notLanded := "Waiting on the Lead Product Manager: " + member + " was closed without its change having landed"
	revisedBy := func(owner domain.AgentRole) func(*runstate.State) {
		return func(run *runstate.State) {
			run.Document.Owner, run.Document.Candidate.Before = owner, "the identity of the copy it revised"
		}
	}
	revision := firstAddedBy(squashCommit, true)
	for name, test := range map[string]struct {
		executor domain.WorkItemExecutor
		closedAt time.Time
		given    func(*stateBench)
		want     EpicState
		says     []string
	}{
		"closed after its role's revision landed": {domain.ConversationWith(domain.RoleArchitect), hours(2),
			func(b *stateBench) { b.documentRun(revisedBy(domain.RoleArchitect)) }, EpicIntegrated, []string{byRun}},
		"closed before its role's revision landed": {domain.ConversationWith(domain.RoleArchitect), hours(0),
			func(b *stateBench) { b.documentRun(revisedBy(domain.RoleArchitect)) }, EpicIntegrated, []string{byRun}},
		"carried in a conversation whose marker names no role": {domain.WorkItemExecutorConversation, hours(2),
			func(b *stateBench) { b.documentRun(revisedBy(domain.RoleArchitect)) }, EpicIntegrated, []string{byRun}},
		"its role's revision is written and not landed": {domain.ConversationWith(domain.RoleArchitect), hours(2), func(b *stateBench) {
			b.documentRun(func(run *runstate.State) { revisedBy(domain.RoleArchitect)(run); run.Integration = nil })
			saved := b.sources.Conversations.(loggedConversations)
			saved.recorded[0].PendingWrites = append(saved.recorded[0].PendingWrites,
				runstate.PendingWrite{ID: rulingWrite, Artifact: rulingDocument, Answers: []string{stateTwo}, Reason: "the ruling"})
			b.sources.Conversations = saved
		}, EpicWorking, []string{notLanded, "its document written and not landed yet: " + rulingDocument + " (" + rulingWrite + ")"}},
		"the only landed write answering it is another role's revision": {domain.ConversationWith(domain.RoleArchitect), hours(2),
			func(b *stateBench) { b.documentRun(revisedBy(domain.RoleProductManager)) }, EpicWorking, []string{notLanded}},
		"a developer's member named by a landed revision of the architect's": {"", hours(2),
			func(b *stateBench) { b.documentRun(revisedBy(domain.RoleArchitect)) }, EpicWorking, []string{notLanded}},
		"its role's revision landed with no run of its own": {domain.ConversationWith(domain.RoleProductManager), hours(2), func(b *stateBench) {
			b.draftedAs(artifact.WriteRevise, stateTwo)
			b.landedByHand(hours(1))
		}, EpicIntegrated, []string{byConversation}},
		"another role's revision landed with no run of its own": {domain.ConversationWith(domain.RoleArchitect), hours(2), func(b *stateBench) {
			b.draftedAs(artifact.WriteRevise, stateTwo)
			b.landedByHand(hours(1))
		}, EpicWorking, []string{notLanded}},
		// The brief's placement item (yoyodyne-sd2t): its only landed write added an
		// approval whose reason opens with it, while the brief's changed line still
		// names the earlier revision's item (yoyodyne-cm05).
		"its role's approval opening with it landed": {domain.ConversationWith(domain.RoleProductManager), hours(2),
			func(b *stateBench) { b.documentRun(approvedWith(stateTwo + " - approved by the Lead Product Manager")) }, EpicIntegrated, []string{byRun}},
		"its role's approval names it only later in its reason": {domain.ConversationWith(domain.RoleProductManager), hours(2),
			func(b *stateBench) {
				b.documentRun(approvedWith("approved by the Lead Product Manager for " + stateTwo))
			}, EpicWorking, []string{notLanded}},
		"an approval opening with it was recorded before the revision that landed": {domain.ConversationWith(domain.RoleProductManager), hours(2),
			func(b *stateBench) {
				b.documentRun(func(run *runstate.State) {
					approvedWith(stateTwo + " - approved by the Lead Product Manager")(run)
					run.Document.Candidate.Artifact.Base.Approved.At = hours(-2)
				})
			}, EpicWorking, []string{notLanded}},
		"its role's revision landed with no run, its reason opening with it": {domain.ConversationWith(domain.RoleProductManager), hours(2), func(b *stateBench) {
			b.logged(execution.EventDocumentDrafted, hours(1), map[string]any{"id": rulingWrite,
				"write": map[string]any{"action": artifact.WriteRevise, "reason": stateTwo + ": places the brief"}})
			b.landedByHand(hours(1))
		}, EpicIntegrated, []string{byConversation}},
		"its role's revision landed with no run, its reason naming it only later": {domain.ConversationWith(domain.RoleProductManager), hours(2), func(b *stateBench) {
			b.logged(execution.EventDocumentDrafted, hours(1), map[string]any{"id": rulingWrite,
				"write": map[string]any{"action": artifact.WriteRevise, "reason": "places the brief for " + stateTwo}})
			b.landedByHand(hours(1))
		}, EpicWorking, []string{notLanded}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newStateBench(t)
			b.sources.Remains = revision
			b.landed(stateOne)
			b.status(stateTwo, "closed")
			b.set(stateTwo, func(item *beads.WorkItem) { item.Executor, item.ClosedAt = test.executor, test.closedAt })
			test.given(b)
			b.check(epicprogress.FoundAllMet, hours(3))
			standing := b.wants(test.want, test.says...)
			if done := test.want == EpicIntegrated; done != (len(standing.Landed) == 1 && standing.Landed[0].Revision) {
				t.Errorf("the members named done by a landed change are %+v, want one revision only where it is done", standing.Landed)
			}
		})
	}
}
