package epicjoin

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
)

// pieceStep is one thing the round does about one piece, with no provider call.
type pieceStep struct {
	naming epicprogress.Naming
	piece  epicprogress.Piece
	digest string
	act    pieceAct
}

// The acts, in the order a round does them.
type pieceAct int

const (
	// recordPiece writes a piece an act made and no role decided into the epic's
	// progress, where the Lead Product Manager's step is read from.
	recordPiece pieceAct = iota
	// joinForRoom lets in a piece judged inside that waited only for room.
	joinForRoom
	// askForRoom files the operator's question about a finding or a build piece
	// that waits only for room.
	askForRoom
)

// pieceSteps is everything owed about the pieces of the open epics. Among those
// waiting for room, the one that has waited longest comes first.
func (j Joiner) pieceSteps(ctx context.Context) ([]pieceStep, error) {
	view, err := j.read()
	if err != nil || !view.Record.On() {
		return nil, err
	}
	listed, err := j.Items(ctx)
	if err != nil {
		return nil, fmt.Errorf("list the work items: %w", err)
	}
	var steps []pieceStep
	pile := &pile{reports: j.Evidence.Reports}
	for _, epic := range view.Record.OpenEpics() {
		naming := epicprogress.Of(epic)
		if view.Unreadable(naming) != "" {
			continue
		}
		entry, _ := view.Entry(naming)
		for _, item := range listed {
			if item.Status == "closed" || epic.TakenOut(item.ID) {
				continue
			}
			digest := epicprogress.TextDigest(item)
			piece, asked := entry.Asked(item.ID)
			switch {
			case !asked:
				if age := j.Now().Sub(item.CreatedAt); age >= 0 && age < SettlesWithin {
					continue
				}
				if made, _, may := view.MadeFrom(epic, item, j.SplitFrom); may {
					steps = append(steps, pieceStep{naming, made, digest, recordPiece})
				}
			case view.LeadDecides(epic, item):
			case view.HasRoomAgain(epic, piece):
				steps = append(steps, pieceStep{naming, piece, digest, joinForRoom})
			case entry.AsksOperator(piece) && len(view.Holders(item.ID)) == 0 && j.Evidence.Reports != nil:
				filed, err := pile.filed(piece.Question)
				if err != nil {
					return nil, err
				}
				if !filed {
					steps = append(steps, pieceStep{naming, piece, digest, askForRoom})
				}
			}
		}
	}
	slices.SortStableFunc(steps, func(a, b pieceStep) int {
		if a.act != b.act {
			return int(a.act - b.act)
		}
		return a.piece.At.Compare(b.piece.At)
	})
	return steps, nil
}

func (j Joiner) settlePieces(ctx context.Context) error {
	steps, err := j.pieceSteps(ctx)
	if err != nil {
		return err
	}
	var problems []error
	for _, step := range steps {
		if err := j.settlePiece(step); err != nil {
			problems = append(problems, fmt.Errorf("%s, made from %s: %w", step.piece.WorkItemID, step.piece.From, err))
		}
	}
	return errors.Join(problems...)
}

func (j Joiner) settlePiece(step pieceStep) error {
	switch step.act {
	case recordPiece:
		// The record names a judgment for every piece, and a build from before roles
		// decided would reserve one under it.
		id, err := j.NewID()
		if err != nil {
			return err
		}
		step.piece.Judgment, step.piece.WithSource = id, true
		return j.Progress.Ask(step.naming, step.piece)
	case joinForRoom:
		// One let in just before may have taken the last place, and this one then
		// waits as it did.
		_, err := j.Progress.JoinForRoom(step.naming, step.piece.WorkItemID, step.digest)
		return err
	default:
		return j.askFindingOperator(step.naming, step.piece)
	}
}
