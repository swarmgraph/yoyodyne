package maintain

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The item moves step: every unfinished work item's state compared with the one
// the last pass read, and a move the list of moves does not have reported to
// the architect (docs/designs/every-work-item-and-its-state.md, under "The state
// diagram, and keeping it true"). What counts as a move is
// readmodel.UnlistedMoves.
//
// One report is filed for a move, whichever items make it, until that report is
// handled. The last states are replaced only after what they showed is filed,
// so a pass that could not file tries the same comparison again.

// StepItemMoves is the item moves step's name, as the sweep record carries it.
const StepItemMoves = "item-moves"

// itemMoveRunPrefix begins the run id of every report the step files; the two
// states follow it.
const itemMoveRunPrefix = "work-item-move:"

// ItemStates is where the last states are kept. It is satisfied by
// *runstate.WorkItemStatesStore.
type ItemStates interface {
	Read() (runstate.WorkItemStatesRead, bool, error)
	Record(readAt time.Time, items []runstate.WorkItemStateWas) error
	Path() string
}

// ItemRuns is the run records an item's states are read from. It is satisfied
// by *runstate.Store.
type ItemRuns interface {
	RunOutlines() ([]runstate.RunOutline, error)
	Read(runID string) (runstate.State, error)
}

// HandledReports is a report pile that says which of its reports were handled.
// It is satisfied by *runstate.ReportStore.
type HandledReports interface {
	ReportList
	Handlings() ([]report.Handling, error)
}

// checkItemMoves runs off the supervisor's goroutine and touches nothing of the
// supervisor's.
func (p *Pass) checkItemMoves(ctx context.Context) runstate.SweepStep {
	step := runstate.SweepStep{Name: StepItemMoves}
	end := func(outcome runstate.SweepStepOutcome, detail string, args ...any) runstate.SweepStep {
		step.Outcome, step.Detail = outcome, fmt.Sprintf(detail, args...)
		return step
	}
	if p.WorkItems == nil || p.ItemRuns == nil || p.ItemStates == nil {
		return end(runstate.StepSkipped, "no reading of the work items is wired, so how they moved is not compared")
	}
	list := p.WorkItems(ctx)
	if list == nil {
		return end(runstate.StepFailed, "the work items could not be read, so how they moved is compared by the next pass")
	}
	if list.Problem != "" {
		return end(runstate.StepFailed, "the work items could not be read, so how they moved is compared by the next pass: %s", list.Problem)
	}
	before, found, err := p.ItemStates.Read()
	if err != nil || !found {
		why := "no earlier states are kept"
		if err != nil {
			why = fmt.Sprintf("the states the last pass kept at %s could not be read (%v)", p.ItemStates.Path(), err)
		}
		if err := p.ItemStates.Record(list.ObservedAt, list.StatesRead()); err != nil {
			return end(runstate.StepFailed, "%s, and the states read now could not be kept: %v", why, err)
		}
		return end(runstate.StepRan, "%s, so nothing was compared; the next pass compares with the states read now", why)
	}
	unlisted, err := readmodel.UnlistedMoves(before, *list, p.ItemRuns)
	if err != nil {
		return end(runstate.StepFailed, "how the work items moved could not be compared, and the next pass tries again: %v", err)
	}
	said := "every move the work items made since " + local(before.ReadAt) + " is in the list of moves"
	if len(unlisted) > 0 {
		filed, err := p.fileItemMoves(unlisted)
		named := make([]string, 0, len(unlisted))
		for _, move := range unlisted {
			named = append(named, fmt.Sprintf("%s went from %s to %s", move.Item, move.From, move.To))
		}
		said = "MOVES THE LIST DOES NOT HAVE: " + strings.Join(named, "; ")
		if err != nil {
			return end(runstate.StepFailed, "%s; they could not all be reported, and the next pass tries again: %v", said, err)
		}
		said += fmt.Sprintf("; %d reported now, and any other is in a report nobody has handled yet", filed)
	}
	if err := p.ItemStates.Record(list.ObservedAt, list.StatesRead()); err != nil {
		return end(runstate.StepFailed, "%s; the states read now could not be kept: %v", said, err)
	}
	return end(runstate.StepRan, "%s", said)
}

// fileItemMoves files one report for each pair of states that has none
// unhandled, and says how many it filed.
func (p *Pass) fileItemMoves(unlisted []readmodel.UnlistedMove) (int, error) {
	pile, ok := p.Reports.(HandledReports)
	if !ok {
		return 0, fmt.Errorf("no report pile that can be read back is wired")
	}
	reports, err := pile.List()
	if err != nil {
		return 0, err
	}
	handlings, err := pile.Handlings()
	if err != nil {
		return 0, err
	}
	handled, standing := report.Handled(handlings), map[string]bool{}
	for _, earlier := range reports {
		if _, done := handled[earlier.ID]; !done {
			standing[earlier.RunID] = true
		}
	}
	filed := 0
	for _, move := range unlisted {
		runID := itemMoveRunPrefix + move.Pair
		if standing[runID] {
			continue
		}
		message := fmt.Sprintf("Work item %s went from %s to %s at %s, and the list of moves a work item may make does not have that move. "+
			"Either the list and the picture behind What the states mean need it, or the harness put the item in the wrong state. "+
			"Other items making the same move are not reported while this report is open.",
			move.Item, move.From, move.To, local(move.At))
		collected, err := report.Collect([]report.Entry{{
			Severity: report.SeverityWarning,
			Message:  oneline.Fold(message, report.MaxMessageBytes-len(oneline.Marker)),
			For:      domain.RoleArchitect,
		}}, report.Attribution{
			Role:         report.HarnessReporter,
			RunID:        runID,
			Build:        p.Build,
			ProductID:    p.Product,
			RepositoryID: p.RepositoryID,
		}, p.now())
		if err != nil {
			return filed, err
		}
		if err := p.Reports.Append(collected[0]); err != nil {
			return filed, err
		}
		standing[runID] = true
		filed++
	}
	return filed, nil
}
