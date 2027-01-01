package chat

// The sentence a role gives with a creation or an edit, "epic_why", saying why the
// piece is inside the epic. A piece one of the five acts makes joins on it in that
// act, and a piece that joined keeps its place on it when its text is edited.
// docs/decisions/roles-decide-what-joins-an-epic.md, points 1 to 3 and 6, states
// the rule, and every check is the epics' progress's own
// (epicprogress.Store.DecidePiece).

import (
	"context"
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
)

// epicWhyClause is what the two roles that decide what joins are told of it, with
// leadWhyClause and managerWhyClause naming the creations that are each one's.
const (
	leadWhyClause    = `"epic_why" on a "create" or an "update" is one sentence saying why the piece is inside an open epic: what the epic, or what the piece was made from, already asks that it gives. A finding and a build piece need it, and nothing else you create does. `
	managerWhyClause = `"epic_why" on a "create" or an "update" is one sentence saying why the piece is inside an open epic: what the epic, or what the piece was made from, already asks that it gives. A piece you create under a member, or under a piece that joined, needs it, and so does a correcting piece. `
	epicWhyClause    = `The piece joins on that sentence as it is created, and no reviewer session is asked. Give it only where it is true: create a piece that asks for more where it belongs, outside the epic. Where the epic is not open, what the piece was made from is not in it, the operator took the piece out, or open work outside the epic could block it, the item is created and does not join, and the result says which of these stopped it; once that is cleared, let it in with "epic-piece". Where as many pieces have joined as may, your decision is recorded and the piece waits for room: it joins by itself once there is some, the one that has waited longest first, and the harness asks the operator one question for the epic, so neither report it nor ask him. An "update" that changes the title or the description of a piece that joined needs the sentence too, whichever of you and the other deciding role let it in. Without it, either is refused and nothing is created or changed: send the same action again with the sentence. A new text that arrives any other way starts nothing until the Lead Product Manager decides it with "epic-piece".`
)

// epicWhyExample is the field as a refusal shows it, so the role can send the
// action again in the same reply.
const epicWhyExample = `"epic_why":"The member asks for a retry limit, and this piece adds it."`

func (a TrackerAction) epicWhyProblems() []error {
	return []error{boundTrackerText("epic_why", a.EpicWhy, maxTrackerTextBytes, false)}
}

// decidesPieces reports a role that decides what joins an epic.
func (s *Session) decidesPieces() bool {
	return s.state.Role == domain.RoleProductManager || s.state.Role == domain.RoleDevelopmentManager
}

// missingEpicWhy is why a creation one of the five acts makes is refused before
// anything is created, where it does not say why the piece is inside the epic.
func (s *Session) missingEpicWhy(action TrackerAction) string {
	if strings.TrimSpace(action.EpicWhy) != "" {
		if !s.decidesPieces() {
			return `only the Lead Product Manager and the development manager say why a piece is inside an epic, so "epic_why" is not yours to give; nothing was created`
		}
		return ""
	}
	if !action.namesEpicAct() && !s.splitsInsideEpic(action) {
		return ""
	}
	return `refused, and nothing was created: this creation makes a piece of an open epic, so say in "epic_why", in one sentence, why it is inside that epic. Send the same creation again with, for example, ` + epicWhyExample
}

// namesEpicAct reports a creation that names a correction, a finding or a build
// piece of an epic.
func (a TrackerAction) namesEpicAct() bool {
	return strings.TrimSpace(a.EpicCheck) != "" || strings.TrimSpace(a.EpicComment) != "" || strings.TrimSpace(a.EpicFinding) != "" || a.EpicBuildPiece != nil
}

// letCreatedIn lets a created item into the epic on the sentence its creation gave,
// and says how that went in the words reported for the creation. Every check is made
// after the item exists, because what it waits on is read from the tracker, so one
// that stops it leaves the item created and outside.
func (s *Session) letCreatedIn(ctx context.Context, action TrackerAction, item beads.WorkItem) string {
	if strings.TrimSpace(action.EpicWhy) == "" {
		return ""
	}
	if item.CreatedAt.IsZero() {
		item.CreatedAt = s.options.clock().Now().UTC()
	}
	settled, err := s.decidePiece(ctx, item, action.EpicWhy, false)
	if err != nil {
		return fmt.Sprintf(", and it did NOT join an epic, so nothing starts on it as an epic's work: %s. Once that is cleared, let it in with \"epic-piece\"", singleLine(err.Error(), maxTrackerFailureBytes))
	}
	if settled.Waits != "" {
		return fmt.Sprintf(", and it is decided to be in epic %s, made from %s, and waits for room, so it starts nothing yet: %s. It joins by itself once there is room, and the harness asks the operator, so there is nothing more for you to do about it", settled.Epic, settled.From, settled.Waits)
	}
	return fmt.Sprintf(", and it joined epic %s, made from %s, because: %s", settled.Epic, settled.From, singleLine(settled.Standing.Why, maxTrackerFailureBytes))
}

func (s *Session) decidePiece(ctx context.Context, item beads.WorkItem, why string, edit bool) (epicprogress.Settled, error) {
	if s.options.EpicPieces == nil {
		return epicprogress.Settled{}, fmt.Errorf("no record of the epics' progress is wired to this conversation, so nothing was decided about %s", item.ID)
	}
	return s.options.EpicPieces.DecidePiece(ctx, epicprogress.Decision{Item: item, Role: s.state.Role, In: true, Why: why, Edit: edit,
		Session: s.decidingTurn(), SplitFrom: SplitByDevelopmentManager})
}

// decidingTurn is the conversation and turn a decision about a piece is kept under.
func (s *Session) decidingTurn() string {
	return fmt.Sprintf("conversation %s, turn %d", s.state.ConversationID, s.state.Turns)
}

// pieceEdit is an update of the text of a piece that joined an open epic: the item
// as it will read, and the epic. Another update has no epic.
type pieceEdit struct {
	epic string
	item beads.WorkItem
}

// pieceEdit is what an update changes of a piece that joined, and why it is refused
// before anything is written, where one of the two roles gives no reason for it. An
// edit by any other role is not refused: the piece then waits for the Lead Product
// Manager, as one edited in the tracker by hand does.
func (s *Session) pieceEdit(outcome *TrackerOutcome, change beads.WorkItemChange) (edit pieceEdit, refusal string) {
	why := strings.TrimSpace(outcome.Action.EpicWhy)
	if !s.decidesPieces() {
		if why != "" {
			return edit, `only the Lead Product Manager and the development manager say why a piece is inside an epic, so "epic_why" is not yours to give; nothing was changed`
		}
		return edit, ""
	}
	if change.Title == "" && change.Description == "" || s.options.EpicPieces == nil {
		return edit, ""
	}
	id := outcome.WorkItemID
	epic, err := s.options.EpicPieces.LetIn(id)
	if err != nil {
		return edit, fmt.Sprintf("refused, and nothing was changed: whether %s is a piece that joined a named epic, whose new text needs a reason, could not be read: %s", id, singleLine(err.Error(), maxTrackerFailureBytes))
	}
	if epic == "" {
		return edit, ""
	}
	if outcome.target == nil {
		return edit, fmt.Sprintf("refused, and nothing was changed: %s joined epic %s, and its text could not be read, so what this changes of it cannot be told", id, epic)
	}
	item := *outcome.target
	if change.Title != "" {
		item.Title = change.Title
	}
	if change.Description != "" {
		item.Description = change.Description
	}
	if epicprogress.TextDigest(item) == epicprogress.TextDigest(*outcome.target) {
		return edit, ""
	}
	if why == "" {
		return edit, fmt.Sprintf(`refused, and nothing was changed: %s (%s) joined epic %s, so a new title or description says in "epic_why", in one sentence, why the piece is still inside that epic. Send the same update again with, for example, %s`,
			singleLine(outcome.target.Title, maxTrackerTitleBytes), id, epic, epicWhyExample)
	}
	return pieceEdit{epic, item}, ""
}

// decideEdit records that the edited piece is still inside its epic, once the edit
// is written, and says so in the words reported for the update.
func (s *Session) decideEdit(ctx context.Context, edit pieceEdit, why string) string {
	if edit.epic == "" {
		if strings.TrimSpace(why) == "" {
			return ""
		}
		return `; "epic_why" decided nothing, because this changed the text of no piece that joined an open epic`
	}
	if _, err := s.decidePiece(ctx, edit.item, why, true); err != nil {
		return fmt.Sprintf("; that it is still inside epic %s was NOT recorded, so it starts nothing until the Lead Product Manager decides it with \"epic-piece\": %s", edit.epic, singleLine(err.Error(), maxTrackerFailureBytes))
	}
	return "; it is still inside epic " + edit.epic + ", because: " + singleLine(why, maxTrackerFailureBytes)
}

// letInHeading names the section wherever it is rendered.
const letInHeading = "# Pieces the development manager let into an epic since your last turn"

// renderPiecesLetIn lists once, for the Lead Product Manager, each piece the
// development manager let in, and says nothing where there is none. They leave the
// list when the turn is served (settlePiecesLetIn). It is information and no step
// of hers, so nothing starts a pass for it.
func (s *Session) renderPiecesLetIn() string {
	s.piecesLetIn = nil
	if s.options.EpicPieces == nil || s.state.Role != domain.RoleProductManager {
		return ""
	}
	pieces, err := s.options.EpicPieces.ToList()
	if err != nil {
		return letInHeading + "\nThey could not be read, so this turn does not say whether there are any: " + singleLine(err.Error(), maxTrackerFailureBytes) + "\n\n"
	}
	if len(pieces) == 0 {
		return ""
	}
	s.piecesLetIn = pieces
	titles := map[string]string{}
	named := func(id string) string {
		if !beads.ValidIssueID(id) {
			return id // a check, a review comment or a report
		}
		if _, read := titles[id]; !read {
			item, err := s.options.Tracker.Show(s.turnContext(), id)
			if titles[id] = id; err == nil && strings.TrimSpace(item.Title) != "" {
				titles[id] = fmt.Sprintf("%s (%s)", singleLine(item.Title, maxSurveyTitleBytes), id)
			}
		}
		return titles[id]
	}
	var rendered strings.Builder
	rendered.WriteString(letInHeading + "\nEach is in its epic and starts as the epic's work. This list is shown once and asks nothing of you. Where a piece asks for more than it was made from, stop it with \"epic-piece\".\n\n")
	for _, piece := range pieces {
		fmt.Fprintf(&rendered, "- %s, in epic %s, made from %s: %s\n", named(piece.Piece.WorkItemID), named(piece.Epic), named(piece.Piece.From), singleLine(piece.Piece.Reason(), maxTrackerItemBytes))
	}
	rendered.WriteString("\n")
	return rendered.String()
}

// settlePiecesLetIn takes what a served turn listed off the list. Where that cannot
// be written the next turn lists it again, which costs a repeat and loses nothing.
func (s *Session) settlePiecesLetIn() {
	if len(s.piecesLetIn) > 0 && s.options.EpicPieces.Listed(s.piecesLetIn) == nil {
		s.piecesLetIn = nil
	}
}
