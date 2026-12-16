package readmodel

// A closed member whose work is a design or a ruling has a document as its
// change, and it is done when the document that answers it has first landed:
// the first way to be done, not a fourth
// (docs/designs/epic-mode-design.md, section 4, "When a member is done").
//
// What ties the document to the member is a record the harness wrote, never
// the document's text or the item's close reason:
//
//   - the run that published the document, which records each item its
//     document answers (runstate.DocumentPublication.AnsweredItems), counted
//     where a commit it recorded is on its target branch by the same test as a
//     member's own run, or, for a run in the companion intent repository the
//     read model cannot read, where it recorded its landing; or
//   - where the document landed with no run of its own, because the harness
//     found it already on the target branch or the operator recorded it as
//     landed by hand, the owning conversation's log: the write as it was
//     drafted, the items tied to it since, and the landing naming the write and
//     the commit. The harness read the file at that commit when it recorded the
//     landing, so the recorded landing stands.
//
// Only the write that first brought the document to the branch finishes a
// member. A later revision of a document already there finishes nothing,
// whatever it names: the architect's upkeep of a document is frequent, and a
// revision that had to name an open member to be published would otherwise
// count that member done (the architect's ruling on yoyodyne-o95i). For a run
// in this repository that is read from Git: the commit that first added the
// document's file, in the history of the commit the run landed, has to be
// the run's own, so it is not in the history of the commit the run started
// from or of the branch as the run found it when it landed (firstLanding).
// Where Git cannot be read, it is read from the harness's record of the write
// alone: a write recorded as creating the document, which the harness confirms
// only where no copy of the document is there.
//
// A member a role's conversation carries is the exception
// (docs/designs/epic-mode-design.md, section 4,
// yoyodyne-0qni). Its executor, set in
// the tracker when the Lead Product Manager admitted it, names that role's
// conversation, so its work can only be documents that role writes, and a
// revision, a placement or a retire is often the whole of it. Such a member is
// finished by any landed write answering it whose owner is that role: for a
// run, the owner its publication record holds; for a landing with no run, the
// role of the conversation whose log holds it. The bare executor written before
// markers named a role accepts a write of any management role. firstLanding is
// not asked of such a write. A write of another role still has to be a first
// landing, and a developer's member, which names no conversation, stays under
// the first-landing rule whole, so a revision of the architect's naming it
// still finishes nothing.
//
// A write answers an item where its owner named it, or where the item opens the
// write's reason: its revision's reason, or, for a write that only placed or
// approved a document already there, the reason of the approval it recorded
// (runstate.ApprovalAnswers, yoyodyne-cm05). An item a reason mentions only
// later is not answered.
//
// A document that only lists the member as code it covers answers nothing, and
// a revision written and not landed finishes nothing; the member is then put to
// the Lead Product Manager as now, with the waiting document named beside it.

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// documentRunsAnswering lists the document runs whose document answers one
// work item, newest first. It is an optional capability of Runs, satisfied by
// *runstate.Store.
type documentRunsAnswering interface {
	DocumentRunsAnswering(workItemID string) ([]runstate.State, error)
}

// DocumentFirstLandings is the repository asked which commit first brought a
// document's file into a commit's history, and whether one commit is in
// another's. It is an optional capability of Remains, satisfied by
// *gitworktree.Manager, and reads that repository only. A reading without it
// counts a document run of this repository as finishing nothing, because it
// cannot tell the document's first landing from a revision of it.
type DocumentFirstLandings interface {
	FirstAdded(ctx context.Context, commit, path string) (string, error)
	CommitDescendsFrom(ctx context.Context, ancestor, descendant string) (bool, error)
}

// documentLanding is one landing of a document a conversation recorded with no
// run of its own, the role of that conversation, the items the write it landed
// answers, and whether that write was recorded as creating the document rather
// than revising or retiring it.
type documentLanding struct {
	conversation, document, commit, branch string
	role                                   domain.AgentRole
	at                                     time.Time
	answers                                []string
	creates                                bool
}

// managementRoles are the roles whose conversations write documents, which the
// bare conversation executor accepts a write of.
var managementRoles = []domain.AgentRole{domain.RoleProductManager, domain.RoleArchitect, domain.RoleDevelopmentManager, domain.RoleProgramManager}

// carriedWriter reports whether a write owned by the role given finishes a
// member with the executor given whatever the write did to its document: the
// member is carried in that role's conversation, or carried in a conversation
// whose marker names no role and the writer is a management role. It is false
// for every developer's member and for a marker the harness does not recognise.
func carriedWriter(executor domain.WorkItemExecutor, owner domain.AgentRole) bool {
	if owner == "" {
		return false
	}
	if role := executor.Role(); role != "" {
		return owner == role
	}
	return domain.WorkItemExecutor(strings.TrimSpace(string(executor))) == domain.WorkItemExecutorConversation && slices.Contains(managementRoles, owner)
}

// documentLanded is the landed document that is a closed member's change, as
// status names it, and whether there is one. A moment that is not zero is an
// ended epic's end: only what was started or recorded by then counts.
func (s *epicStandings) documentLanded(id string, by time.Time) (EpicLandedCommit, bool, error) {
	executor := s.items[id].Executor
	if lister, can := s.runs.(documentRunsAnswering); can {
		runs, err := lister.DocumentRunsAnswering(id)
		if err != nil {
			return EpicLandedCommit{}, false, fmt.Errorf("the documents answering %s could not be read: %w", id, err)
		}
		for _, run := range runs {
			if run.Document == nil || !by.IsZero() && run.StartedAt.After(by) {
				continue
			}
			commit, err := s.documentOnTarget(run)
			if err != nil {
				return EpicLandedCommit{}, false, err
			}
			if commit == "" {
				continue
			}
			found := EpicLandedCommit{WorkItemID: id, RunID: run.RunID, Commit: commit, Branch: run.TargetBranch, Document: run.Document.Candidate.Artifact.ID}
			if carriedWriter(executor, run.Document.Owner) {
				candidate := run.Document.Candidate
				found.Revision = candidate.Before != "" || candidate.From != ""
				return found, true, nil
			}
			first, err := s.firstLanding(run, commit)
			if err != nil {
				return EpicLandedCommit{}, false, err
			}
			if first {
				return found, true, nil
			}
		}
	}
	for _, landing := range s.documentLandings() {
		if !slices.Contains(landing.answers, id) || !by.IsZero() && landing.at.After(by) {
			continue
		}
		if landing.creates || carriedWriter(executor, landing.role) {
			return EpicLandedCommit{WorkItemID: id, Commit: landing.commit, Branch: landing.branch, Document: landing.document, Conversation: landing.conversation, Revision: !landing.creates}, true, nil
		}
	}
	return EpicLandedCommit{}, false, nil
}

// documentOnTarget is the commit a document run recorded that is on its target
// branch, by the same test as a member's own run (onTarget), with the commit
// its landing recorded tried first; for a run in the companion intent
// repository, which the read model cannot read, it is the commit its recorded
// landing names. Empty where neither holds.
func (s *epicStandings) documentOnTarget(run runstate.State) (string, error) {
	var landing string
	if run.Integration != nil {
		landing = run.Integration.TargetCommit
	}
	if run.Repository == runstate.RepositoryIntent {
		if run.RecordedAsMerged() && landing != "" {
			return landing, nil
		}
		return "", nil
	}
	commits := recordedCommits(run)
	if run.Integration != nil {
		commits = append([]string{run.Integration.TargetCommit, run.Integration.SourceCommit}, commits...)
	}
	return s.firstOnTarget(run, commits)
}

// firstLanding reports whether a document run whose commit landed is on its
// target branch is the write that first brought its document there, rather
// than a revision of a document already there, or a retire.
//
// For a run in this repository it asks Git for the commit that first added the
// document's file in landed's history. That commit is the run's own where it
// is in the history of none of the commits that stood before the run's change:
// the commit the run was cut from, the base its review was given, and the
// branch as the run's landing found it. A run that recorded none of those
// counts only where that commit is one it recorded. For a run in the companion
// intent repository, which the read model cannot read, it is the harness's
// record of the write: confirmed with no copy of the document there before it.
func (s *epicStandings) firstLanding(run runstate.State, landed string) (bool, error) {
	candidate := run.Document.Candidate
	if candidate.From != "" {
		return false, nil
	}
	if run.Repository == runstate.RepositoryIntent {
		return candidate.Before == "", nil
	}
	path := candidate.Artifact.Path
	if s.firsts == nil || strings.TrimSpace(path) == "" {
		return false, nil
	}
	added, err := s.firsts.FirstAdded(s.ctx, landed, path)
	if err != nil {
		return false, fmt.Errorf("the commit that first added %s could not be read: %w", path, err)
	}
	if added == "" {
		return false, nil
	}
	var before []string
	for _, commit := range []string{run.BaseCommit, run.ReviewBaseCommit} {
		if strings.TrimSpace(commit) != "" {
			before = append(before, commit)
		}
	}
	if run.Integration != nil && strings.TrimSpace(run.Integration.PreviousTargetCommit) != "" {
		before = append(before, run.Integration.PreviousTargetCommit)
	}
	if len(before) == 0 {
		own := append(recordedCommits(run), landed)
		if run.Integration != nil {
			own = append(own, run.Integration.SourceCommit, run.Integration.TargetCommit)
		}
		return slices.Contains(own, added), nil
	}
	for _, commit := range before {
		already, err := s.firsts.CommitDescendsFrom(s.ctx, added, commit)
		if err != nil {
			return false, fmt.Errorf("whether %s was on %s before %s could not be read: %w", path, run.TargetBranch, run.RunID, err)
		}
		if already {
			return false, nil
		}
	}
	return true, nil
}

// documentLandings is every document a conversation recorded as landed with no
// run, read from the conversations' logs once for a reading and only when a
// member needs it. A log that cannot be read is left out, as for the questions
// to the operator: its member stays named for the Lead Product Manager.
func (s *epicStandings) documentLandings() []documentLanding {
	if s.landingsRead {
		return s.landings
	}
	s.landingsRead = true
	events, can := s.conversations.(ConcernEvents)
	if !can {
		return nil
	}
	// Each conversation's role is read from its record, for a member a role's
	// conversation carries. A record that cannot be read names no role, so its
	// landings count only where they created their document.
	roles := map[string]domain.AgentRole{}
	if recorded, err := s.conversations.Recorded(); err == nil {
		for _, conversation := range recorded {
			roles[conversation.ConversationID] = conversation.Role
		}
	}
	logged, _ := events.LoggedConversations()
	for _, conversation := range logged {
		Step(s.ctx, "reading the documents landed with no run in the log of conversation "+conversation)
		found, _, err := events.EventsOfType(conversation, execution.EventDocumentDrafted, execution.EventDocumentTied, execution.EventDocumentLanded)
		if err != nil {
			continue
		}
		landings := landingsOf(conversation, found)
		for at := range landings {
			landings[at].role = roles[conversation]
		}
		s.landings = append(s.landings, landings...)
	}
	return s.landings
}

// landingsOf is each landing one conversation's log records, with what the
// write it landed answers: the items named when it was written, by its
// "answers" or its reason's first word, and those tied to it since; and whether
// the write was drafted as creating its document, with no copy of it there.
func landingsOf(conversation string, events []execution.Event) []documentLanding {
	answers, creates := map[string][]string{}, map[string]bool{}
	add := func(write string, ids ...string) {
		for _, id := range ids {
			if id = strings.TrimSpace(id); id != "" && !slices.Contains(answers[write], id) {
				answers[write] = append(answers[write], id)
			}
		}
	}
	var landed []documentLanding
	var landedWrites []string
	for _, event := range events {
		switch event.Type {
		case execution.EventDocumentDrafted:
			// chat.PendingWrite, which this package cannot import.
			var drafted struct {
				ID    string `json:"id"`
				Write struct {
					Action  string   `json:"action"`
					Answers []string `json:"answers"`
					Reason  string   `json:"reason"`
				} `json:"write"`
				Publication *runstate.DocumentPublication `json:"publication"`
			}
			if json.Unmarshal(event.Payload, &drafted) != nil || drafted.ID == "" {
				continue
			}
			creates[drafted.ID] = drafted.Write.Action == string(artifact.WriteCreate) &&
				(drafted.Publication == nil || drafted.Publication.Candidate.Before == "" && drafted.Publication.Candidate.From == "")
			add(drafted.ID, drafted.Write.Answers...)
			add(drafted.ID, runstate.ReasonAnswers(drafted.Write.Reason))
			if drafted.Publication != nil {
				add(drafted.ID, drafted.Publication.AnsweredItems()...)
			}
		case execution.EventDocumentTied:
			var tied struct {
				WriteID string   `json:"write_id"`
				TiedTo  []string `json:"tied_to"`
			}
			if json.Unmarshal(event.Payload, &tied) == nil && tied.WriteID != "" {
				add(tied.WriteID, tied.TiedTo...)
			}
		case execution.EventDocumentLanded:
			var landing struct {
				WriteID  string `json:"write_id"`
				Artifact string `json:"artifact"`
				Branch   string `json:"branch"`
				Commit   string `json:"commit"`
			}
			if json.Unmarshal(event.Payload, &landing) != nil || landing.WriteID == "" || strings.TrimSpace(landing.Commit) == "" {
				continue
			}
			landed = append(landed, documentLanding{conversation: conversation, document: landing.Artifact, commit: landing.Commit, branch: landing.Branch, at: event.Timestamp})
			landedWrites = append(landedWrites, landing.WriteID)
		}
	}
	for at := range landed {
		landed[at].answers, landed[at].creates = answers[landedWrites[at]], creates[landedWrites[at]]
	}
	return landed
}

// waitingDocuments names each document written to answer an item that has not
// landed: a write a conversation still holds, waiting for its run or in one,
// or handed back. A conversation that cannot be read names none.
func (s *epicStandings) waitingDocuments(id string) []string {
	if s.conversations == nil {
		return nil
	}
	recorded, err := s.conversations.Recorded()
	if err != nil {
		return nil
	}
	var named []string
	for _, write := range runstate.UnpublishedWrites(recorded) {
		answers := append(slices.Clone(write.Answers), runstate.ReasonAnswers(write.Reason))
		if write.Publication != nil {
			answers = append(answers, write.Publication.AnsweredItems()...)
		}
		if !slices.Contains(answers, id) {
			continue
		}
		if says := fmt.Sprintf("%s (%s)", write.Artifact, write.ID); !slices.Contains(named, says) {
			named = append(named, says)
		}
	}
	return named
}
