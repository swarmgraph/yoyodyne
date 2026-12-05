package readmodel

// A closed member whose work is a design or a ruling has a document as its
// change, and it is done when a revision of a document that answers it has
// landed: the first way to be done, not a fourth
// (docs/designs/epic-mode-second-part.md, "When a member is done").
//
// What ties the document to the member is a record the harness wrote, never
// the document's text or the item's close reason:
//
//   - the run that published the revision, which records each item its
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
// A document that only lists the member as code it covers answers nothing, and
// a revision written and not landed finishes nothing; the member is then put to
// the Lead Product Manager as now, with the waiting document named beside it.

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// documentRunsAnswering lists the document runs whose document answers one
// work item, newest first. It is an optional capability of Runs, satisfied by
// *runstate.Store.
type documentRunsAnswering interface {
	DocumentRunsAnswering(workItemID string) ([]runstate.State, error)
}

// documentLanding is one landing of a document a conversation recorded with no
// run of its own, and the items the write it landed answers.
type documentLanding struct {
	conversation, document, commit, branch string
	at                                     time.Time
	answers                                []string
}

// documentLanded is the landed document that is a closed member's change, as
// status names it, and whether there is one. A moment that is not zero is an
// ended epic's end: only what was started or recorded by then counts.
func (s *epicStandings) documentLanded(id string, by time.Time) (EpicLandedCommit, bool, error) {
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
			if commit != "" {
				return EpicLandedCommit{WorkItemID: id, RunID: run.RunID, Commit: commit, Branch: run.TargetBranch, Document: run.Document.Candidate.Artifact.ID}, true, nil
			}
		}
	}
	for _, landing := range s.documentLandings() {
		if slices.Contains(landing.answers, id) && (by.IsZero() || !landing.at.After(by)) {
			return EpicLandedCommit{WorkItemID: id, Commit: landing.commit, Branch: landing.branch, Document: landing.document, Conversation: landing.conversation}, true, nil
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
	logged, _ := events.LoggedConversations()
	for _, conversation := range logged {
		found, _, err := events.EventsOfType(conversation, execution.EventDocumentDrafted, execution.EventDocumentTied, execution.EventDocumentLanded)
		if err != nil {
			continue
		}
		s.landings = append(s.landings, landingsOf(conversation, found)...)
	}
	return s.landings
}

// landingsOf is each landing one conversation's log records, with what the
// write it landed answers: the items named when it was written, by its
// "answers" or its reason's first word, and those tied to it since.
func landingsOf(conversation string, events []execution.Event) []documentLanding {
	answers := map[string][]string{}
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
					Answers []string `json:"answers"`
					Reason  string   `json:"reason"`
				} `json:"write"`
				Publication *runstate.DocumentPublication `json:"publication"`
			}
			if json.Unmarshal(event.Payload, &drafted) != nil || drafted.ID == "" {
				continue
			}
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
		landed[at].answers = answers[landedWrites[at]]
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
