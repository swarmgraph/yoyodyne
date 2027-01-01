package chat

// The Lead Product Manager or the development manager deciding whether a piece
// that exists, made by one of the five acts that may let one join a named epic, is
// in the epic or out of it. The rules are the epics' progress's own
// (epicprogress.Store.DecidePiece), and every refusal is handed back in its words.
// docs/decisions/roles-decide-what-joins-an-epic.md states them.

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
)

// The two decisions an "epic-piece" takes.
const (
	pieceIn  = "in"
	pieceOut = "out"
)

// epicPieceExample is the action as both roles' contracts show it, and
// epicPieceClause what both are told of it, with leadPieceClause and
// managerPieceClause saying which pieces each decides.
const (
	epicPieceExample   = `{"action":"epic-piece","id":"beads-id","decision":"in|out","reason":"why the piece is in its epic or out of it"}`
	epicPieceClause    = `"epic-piece" decides whether a piece that exists is in the epic it was made in, while epic mode is on: name the piece, "in" or "out", and the reason, which yoyo status shows with your role. A piece you create joins on the sentence its creation gives, so this is for a piece that could not join then, a new text nobody decided, and a decision you change. No reviewer session decides it, and your decision stands over any an earlier one made. Let a piece in only where it asks for nothing beyond what it was made from. It is refused, with the rule that stopped it, where the piece was not made by a split, a correction, a finding or a build piece of an open epic, where the operator took it out or put it in himself, where what it was made from is no longer in the epic, or where open work outside the epic could block it. Where as many pieces have joined as may, a piece you let in waits for room on that decision: it joins by itself once there is some, the one that has waited longest first, and the harness asks the operator one question for the epic. "out" on a piece that joined stops it: it starts no further session, a run of it waits with its work kept, and the epic can be delivered without it, while it still counts toward how many may join. Stopping is refused once its change has landed or is in the merge queue. Deciding again what is already recorded changes nothing and says so.`
	leadPieceClause    = ` You may decide any piece, and one that no role decided is a step you owe: yoyo status names it, it starts nothing until you decide it, and you decide it once. Where there is no room for a piece that belongs, decide it in all the same: it waits for room, and you report nothing and ask the operator nothing about it. Where you decide that one is out, the development manager cannot let it back in, and you may later. Your decision also answers a question about scope filed about the piece; record that by handling its report.`
	managerPieceClause = ` You may decide only your own pieces: one you split from a member or wrote in its place, and a correction. A finding or a build piece is the Lead Product Manager's to decide, and a piece the Lead Product Manager decided is out stays out until the Lead Product Manager lets it in.`
)

// EpicPieces records a role's decision about one piece. It is satisfied by the
// harness from the epics' progress, with the tracker asked what the piece waits on
// and the runs whether its change is past stopping.
type EpicPieces interface {
	DecidePiece(ctx context.Context, decision epicprogress.Decision) (epicprogress.Settled, error)
	// LetIn is the open epic the item joined, and empty where it joined none or the
	// operator put it in.
	LetIn(item string) (epic string, err error)
	// ToList is each piece the development manager let in that no turn of the Lead
	// Product Manager's has listed, and Listed takes them off.
	ToList() ([]epicprogress.ToList, error)
	Listed([]epicprogress.ToList) error
}

func (a TrackerAction) epicPieceProblems() []error {
	if decision := strings.TrimSpace(a.Decision); decision != pieceIn && decision != pieceOut {
		return []error{fmt.Errorf("decision %q is not one an \"epic-piece\" takes; say %q or %q", decision, pieceIn, pieceOut)}
	}
	return nil
}

// decideEpicPiece carries out one decision and notes it on the piece. The record is
// written first, and carries the reason whether or not the note lands.
func (s *Session) decideEpicPiece(ctx context.Context, outcome *TrackerOutcome) {
	action := outcome.Action
	id, in := strings.TrimSpace(action.ID), strings.TrimSpace(action.Decision) == pieceIn
	if s.options.EpicPieces == nil {
		outcome.fail(errors.New("no record of the epics' progress is wired to this conversation, so nothing was decided about " + id))
		return
	}
	if outcome.target == nil {
		outcome.fail(fmt.Errorf("%s could not be read, so nothing was decided about it", id))
		return
	}
	item := *outcome.target
	name := fmt.Sprintf("%s (%s)", singleLine(item.Title, maxTrackerTitleBytes), id)
	settled, err := s.options.EpicPieces.DecidePiece(ctx, epicprogress.Decision{Item: item, Role: s.state.Role, In: in, Why: action.Reason,
		Session: s.decidingTurn(), SplitFrom: SplitByDevelopmentManager})
	if err != nil {
		outcome.refused(fmt.Errorf("refused, and nothing was changed: %w", err))
		return
	}
	if settled.Unchanged {
		waits := ""
		if settled.Waits != "" {
			waits = ". It still waits for room, and joins by itself once there is some: " + settled.Waits
		}
		outcome.applied("nothing was changed: whether %s is in epic %s was already %s: %s%s", name, settled.Epic, settled.Standing.Says(), settled.Standing.Why, waits)
		return
	}
	says, noted := "is in epic "+settled.Epic+", so it starts as the epic's work", "Decided to be in epic "+settled.Epic
	switch {
	case settled.Waits != "":
		says = "is decided to be in epic " + settled.Epic + " and waits for room, so it starts nothing yet: " + settled.Waits + ". It joins by itself once there is room, and the harness asks the operator"
		noted += ", where it waits for room"
	case in:
	case settled.Joined:
		says, noted = "is stopped: it starts nothing more, a run of it waits with its work kept, and epic "+settled.Epic+" can be delivered without it. It still counts toward how many pieces may join", "Stopped, as out of epic "+settled.Epic
	default:
		says, noted = "stays out of epic "+settled.Epic+" and starts nothing", "Decided to be out of epic "+settled.Epic
	}
	outcome.noteLanded("the decision that %s %s is recorded in the epic's progress", name, says)
	note := s.trackerProvenance(noted, action.Reason)
	if _, err := s.options.Tracker.Update(ctx, id, beads.WorkItemChange{AppendNotes: note}); err != nil {
		outcome.fail(err)
		s.settleTrackerNote(ctx, outcome, id, note, "the note saying what was decided")
		return
	}
	outcome.applied("%s, made from %s, %s", name, settled.From, says)
}
