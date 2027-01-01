package cli

import (
	"context"
	"fmt"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/buildinfo"
	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicjoin"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// epicJoins makes the round over the pieces that may join a named epic
// (internal/epicjoin), which calls no provider.
type epicJoins struct{ parts components }

// epicJoinsFrom is nil where no reviewer is configured, because no epic can be
// checked whole and delivered there (epicChecksFrom).
func epicJoinsFrom(parts components) orchestrator.ScheduleEpicJoins {
	if parts.config.AgentNameForRole(domain.RoleReviewer) == "" {
		return nil
	}
	return epicJoins{parts}
}

// Owed answers no while the operator has paused what the harness spends.
func (e epicJoins) Owed(ctx context.Context) (bool, error) {
	if paused, err := e.paused(); err != nil || paused {
		return false, err
	}
	joiner, err := e.joiner()
	if err != nil {
		return false, err
	}
	return joiner.Owed(ctx)
}

func (e epicJoins) paused() (bool, error) {
	_, held, err := e.parts.holds.Held()
	return held, err
}

func (e epicJoins) Round(ctx context.Context) error {
	joiner, err := e.joiner()
	if err != nil {
		return err
	}
	return joiner.Round(ctx)
}

func (e epicJoins) joiner() (epicjoin.Joiner, error) {
	store, err := e.parts.epicProgress()
	if err != nil {
		return epicjoin.Joiner{}, err
	}
	// The questions about evidence and room go in the collected reports; without
	// them nothing is asked.
	evidence := epicjoin.Evidence{Build: buildinfo.Commit(), RepositoryID: string(e.parts.config.Product.RepositoryID)}
	if e.parts.reports != nil {
		evidence.Reports = e.parts.reports
	}
	return epicjoin.Joiner{
		Evidence:  evidence,
		StateRoot: e.parts.stateRoot,
		Product:   e.parts.config.Product.ID,
		Progress:  store,
		NewID:     runstate.NewBranchReviewID,
		SplitFrom: chat.SplitByDevelopmentManager,
		Note: func(ctx context.Context, item, note string) error {
			_, err := e.parts.tracker().Update(ctx, item, beads.WorkItemChange{AppendNotes: note})
			return err
		},
		Items: func(ctx context.Context) ([]beads.WorkItem, error) {
			if err := e.parts.tracker().RefreshExportIfDue(ctx); err != nil {
				return nil, fmt.Errorf("refresh the tracker's item export: %w", err)
			}
			return beads.ReadExport(e.parts.repository, nil)
		},
		Now: time.Now,
	}, nil
}
