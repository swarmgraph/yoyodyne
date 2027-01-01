package readmodel

// The steps a role owes an open epic that are read from records of their own
// rather than from the members' runs: docs/designs/epic-mode-design.md,
// section 9, "The steps that needed a record". Each is a step status names, so what wakes a
// role while epic mode is on is what status shows (epicwake.go). An event is
// built only from a record, never from the words of an item or a note: a path a
// member names is matched as an identifier is, and its meaning is not judged.

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/amendment"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/followup"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// EpicFollowUps is the follow-ups, read for the ones that name a member of an
// open epic and have fallen due. It is an optional capability of EpicRecords; a
// reading without it names none.
type EpicFollowUps interface {
	FollowUps() ([]followup.FollowUp, error)
}

func (e epicRecords) FollowUps() ([]followup.FollowUp, error) {
	store, err := runstate.NewFollowUpStore(e.stateRoot, e.product)
	if err != nil {
		return nil, err
	}
	return store.List()
}

// stepRecords is what the recorded steps are read from, each read once for the
// whole reading.
type stepRecords struct {
	now       time.Time
	followUps []followup.FollowUp
	proposals []amendment.Proposal
	returned  []runstate.HandedBackDocument
	problem   string
}

func readStepRecords(sources Sources) stepRecords {
	records := stepRecords{now: sources.now()}
	var problems []error
	if read, readable := sources.Epics.(EpicFollowUps); readable {
		listed, err := read.FollowUps()
		if err != nil {
			problems = append(problems, fmt.Errorf("the follow-ups could not be read: %w", err))
		}
		records.followUps = listed
	}
	if sources.Amendments != nil {
		listed, err := sources.Amendments.List()
		if err != nil {
			problems = append(problems, fmt.Errorf("the proposed changes could not be read: %w", err))
		}
		records.proposals = amendment.PendingFor(listed, domain.RoleArchitect)
	}
	if sources.Conversations != nil {
		recorded, err := sources.Conversations.Recorded()
		if err != nil {
			problems = append(problems, fmt.Errorf("the documents handed back could not be read: %w", err))
		}
		for _, conversation := range recorded {
			if conversation.Role == domain.RoleArchitect {
				records.returned = append(records.returned, conversation.HandedBack...)
			}
		}
	}
	if err := errors.Join(problems...); err != nil {
		records.problem = singleLine(err.Error(), maxEpicReasonBytes)
	}
	return records
}

// recordedSteps is every step of these an open epic owes:
//
//   - a member, not done, whose description and acceptance criteria are both
//     empty as the tracker holds them, for the Lead Product Manager;
//   - a follow-up naming a member, open, whose due time has passed, for the role
//     that owns it where that is one of the three;
//   - a paid call held only in the epic's progress, other than a review
//     comment's or a piece's judgment, which are named with the comment and the
//     piece by the same unknownStep, whose result cannot be known, for the role
//     its report is for;
//   - an undecided proposal to a document the architect owns that a member needs,
//     because it carries the needs-design label or names the document's file;
//   - a document of the architect's that a run handed back and that answered a
//     member when it was written.
//
// A member that is too large for one change is not one of them: its run stops
// with that reason, and it is a stopped member.
func (s *epicStandings) recordedSteps(epic epicscope.Epic, entry epicprogress.Entry) []EpicWait {
	if !epic.Open() {
		return nil
	}
	var waits []EpicWait
	members := s.view.Items(epic)
	open := slices.DeleteFunc(slices.Clone(members), func(id string) bool { return s.done(id) || epic.TakenOut(id) })
	for _, id := range open {
		item, known := s.items[id]
		item = item.WithText()
		if known && strings.TrimSpace(item.Description) == "" && strings.TrimSpace(item.AcceptanceCriteria) == "" {
			waits = append(waits, EpicWait{WorkItemID: id, Owner: MoverProductManager, step: "no-description",
				Says: s.name(id, "") + " has no description or acceptance criteria to build from: give it one, or have it replaced"})
		}
	}
	for _, due := range s.steps.followUps {
		if due.State != followup.StateOpen || due.BackToOwnerAt.IsZero() || s.steps.now.Before(due.BackToOwnerAt) {
			continue
		}
		if _, owes := wakesRole(Mover(due.Owner)); !owes {
			continue
		}
		for _, id := range followUpItems(due) {
			if id == epic.WorkItemID || slices.Contains(open, id) {
				waits = append(waits, EpicWait{WorkItemID: id, Owner: Mover(due.Owner), step: "follow-up:" + due.ID,
					Says: fmt.Sprintf("the follow-up %s about %s fell due at %s", due.ID, id, localMoment(due.BackToOwnerAt))})
				break
			}
		}
	}
	for _, reserved := range entry.Reservations {
		// A review comment's judgment is named with the comment (commentsUnknown), by
		// the same unknownStep. A piece's is nobody's step: a role decides the piece
		// (piecesAsked), and the call is not made again.
		if reserved.HeldBy != "" || reserved.JudgedAPiece() || reserved.Result == nil || !reserved.Result.Unknown ||
			slices.ContainsFunc(entry.Comments, func(comment epicprogress.Comment) bool { return comment.Judgment == reserved.ID }) ||
			slices.ContainsFunc(entry.Pieces, func(piece epicprogress.Piece) bool { return piece.Judgment == reserved.ID }) {
			continue
		}
		owner, says := unknownStep(reserved)
		what := fmt.Sprintf("the result of %s (%s) cannot be known: %s", reserved.ID, singleLine(reserved.For, maxEpicReasonBytes), says)
		if why, refused := reserved.Result.Refusal(); refused {
			what = fmt.Sprintf("the answer to %s (%s) was refused, so nothing of it was kept and it is not sent again on its own (%s): %s",
				reserved.ID, singleLine(reserved.For, maxEpicReasonBytes), singleLine(why, maxEpicReasonBytes), says)
		}
		waits = append(waits, EpicWait{Owner: owner, step: "unknown:" + reserved.ID, Says: what})
	}
	for _, proposal := range s.steps.proposals {
		for _, id := range open {
			if s.needsDocument(id, proposal.Artifact) {
				waits = append(waits, EpicWait{WorkItemID: id, Owner: MoverOf(domain.RoleArchitect), step: "proposal:" + proposal.ID,
					Says: fmt.Sprintf("%s needs %s, and the change %s proposed to it is not decided", s.name(id, ""), proposal.Artifact, proposal.ID)})
				break
			}
		}
	}
	for _, back := range s.steps.returned {
		for _, id := range open {
			if slices.Contains(back.Answers, id) {
				waits = append(waits, EpicWait{WorkItemID: id, Owner: MoverOf(domain.RoleArchitect), step: "returned:" + back.Artifact + ":" + back.ID,
					Says: fmt.Sprintf("the document %s (%s), which answers %s, was handed back%s: write a new revision of it or withdraw it", back.Artifact, back.ID, s.name(id, ""), handedBackBy(back.RunID))})
				break
			}
		}
	}
	return waits
}

// unknownStep is whose step a reservation whose result cannot be known is, and
// what is asked: the role its report is for, once the harness has filed it.
func unknownStep(reserved epicprogress.Reservation) (Mover, string) {
	owner := MoverOf(reserved.UnknownReportFor())
	if reserved.Result.Report == "" {
		return owner, fmt.Sprintf("the harness is filing the %s a report about it", reserved.UnknownReportFor().Title())
	}
	return owner, fmt.Sprintf("decide about it by handling report %s, and the harness makes the call once more", reserved.Result.Report)
}

// needsDocument is whether a member needs a document: it carries the
// needs-design label, or its text names the document's file.
func (s *epicStandings) needsDocument(id, document string) bool {
	item, known := s.items[id]
	if !known || strings.TrimSpace(document) == "" {
		return false
	}
	if slices.Contains(item.Labels, domain.NeedsDesignLabel) {
		return true
	}
	item = item.WithText()
	text := strings.Join([]string{item.Description, item.Design, item.AcceptanceCriteria, item.Notes}, "\n")
	return namesFile(text, document+".md")
}

// namesFile is whether text names a file by its name, as the last part of a
// path or alone, as an identifier is matched: whole, not as part of a longer
// name.
func namesFile(text, file string) bool {
	for at := strings.Index(text, file); at >= 0; {
		before := at == 0 || strings.ContainsRune("/ \t\n([`'\"", rune(text[at-1]))
		end := at + len(file)
		// A dot that ends a sentence ends the name; one followed by more of a
		// name continues it.
		after := end == len(text) || !isNameByte(text[end]) && (text[end] != '.' || end+1 == len(text) || !isNameByte(text[end+1]))
		if before && after {
			return true
		}
		next := strings.Index(text[at+1:], file)
		if next < 0 {
			break
		}
		at += 1 + next
	}
	return false
}

func isNameByte(b byte) bool {
	return b == '_' || b == '-' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

func handedBackBy(runID string) string {
	if runID == "" {
		return ""
	}
	return " by run " + runID
}
