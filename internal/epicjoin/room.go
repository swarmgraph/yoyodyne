package epicjoin

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/report"
)

// The one question the operator is asked about an epic that pieces wait to join
// because as many have joined as may (internal/epicprogress, room.go).

// maxPieceTitleBytes bounds each title the question names a piece by.
const maxPieceTitleBytes = 120

// roomStep is the question of one open epic that is to be filed, or is over.
type roomStep struct {
	epic   epicscope.Epic
	full   string
	pieces []epicprogress.Piece
	titles map[string]string
}

// roomSteps is what is owed about the questions of the open epics: one to file where
// a piece needs room and none stands, or the one that stands is not in the pile, and
// one to end where none needs room.
func (j Joiner) roomSteps(ctx context.Context) ([]roomStep, error) {
	view, err := j.read()
	if err != nil || !view.Record.On() {
		return nil, err
	}
	listed, err := j.Items(ctx)
	if err != nil {
		return nil, fmt.Errorf("list the work items: %w", err)
	}
	titles := map[string]string{}
	item := func(id string) (beads.WorkItem, bool) {
		at := slices.IndexFunc(listed, func(item beads.WorkItem) bool { return item.ID == id })
		if at < 0 {
			return beads.WorkItem{}, false
		}
		titles[id] = oneline.Fold(listed[at].Title, maxPieceTitleBytes)
		return listed[at], true
	}
	var steps []roomStep
	pile := &pile{reports: j.Evidence.Reports}
	for _, epic := range view.Record.OpenEpics() {
		naming := epicprogress.Of(epic)
		if view.Unreadable(naming) != "" {
			continue
		}
		entry, _ := view.Entry(naming)
		asked, stands := entry.RoomAsked()
		step := roomStep{epic: epic, full: entry.Full(epic), pieces: view.NeedRoom(epic, item), titles: titles}
		switch {
		case len(step.pieces) == 0 && !stands, len(step.pieces) > 0 && j.Evidence.Reports == nil:
			continue
		case len(step.pieces) > 0:
			if filed, err := pile.filed(asked.Report); err != nil {
				return nil, err
			} else if filed {
				continue
			}
		}
		steps = append(steps, step)
	}
	return steps, nil
}

// askRoom files and ends the questions. It is done after the pieces there is room
// for have joined, so none of them is asked about.
func (j Joiner) askRoom(ctx context.Context) error {
	steps, err := j.roomSteps(ctx)
	if err != nil {
		return err
	}
	var problems []error
	for _, step := range steps {
		if len(step.pieces) == 0 {
			problems = append(problems, j.Progress.RoomEnded(epicprogress.Of(step.epic)))
			continue
		}
		if err := j.askRoomFor(step); err != nil {
			problems = append(problems, fmt.Errorf("ask the operator about room in epic %s: %w", step.epic.WorkItemID, err))
		}
	}
	return errors.Join(problems...)
}

// askRoomFor files one question. Its identifier is written into the epic's progress
// first, so a stop between the two writes files that same question at the next round.
func (j Joiner) askRoomFor(step roomStep) error {
	id, err := report.NewID()
	if err != nil {
		return err
	}
	if id, err = j.Progress.RoomQuestioned(epicprogress.Of(step.epic), id); err != nil {
		return err
	}
	epic := step.epic.WorkItemID
	named := make([]string, 0, len(step.pieces))
	for _, piece := range step.pieces {
		named = append(named, fmt.Sprintf("%s (%s)", step.titles[piece.WorkItemID], piece.WorkItemID))
	}
	// The command comes before the titles, which are what a message too long loses.
	message := fmt.Sprintf("A question for the operator about room in epic %s, for the reason %s: do the pieces that need room go in now? "+
		"%s. `%s` puts every piece named here in the epic, so they start as its work. "+
		"Left alone, each starts nothing until there is room, and then joins by itself, the one that has waited longest first. "+
		"`yoyo status` shows this question with every piece that needs room at the time, and no second one is sent while it stands. "+
		"Needing room now: %s.",
		epic, ownership.OperatorOwnHold, step.full, epicprogress.AddAllCommand(epic, step.pieces), strings.Join(named, "; "))
	return j.Evidence.Reports.Append(report.Report{
		SchemaVersion: report.SchemaVersion, ID: id, Role: report.HarnessReporter, RunID: report.RoomOperatorQuestionRun + epic,
		WorkItemID: epic, DuringEpic: epic, Build: j.Evidence.Build, ProductID: j.Product, RepositoryID: j.Evidence.RepositoryID,
		Severity: report.SeverityWarning, For: domain.RoleProductManager,
		Message: oneline.Fold(message, report.MaxMessageBytes-len(oneline.Marker)), RecordedAt: j.Now().UTC(),
	})
}
